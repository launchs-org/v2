// Package commands は、CLI の個々のコマンド(認証、プロジェクト、deploy など)を定義する。
package commands

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"launchs/cli/src/cli"
)

// All は、全てのコマンドを返す。
//
// 戻り値:
//   - コマンドの一覧。
func All() []*cli.Command {
	// 分野ごとの定義を、つなげる。
	var all []*cli.Command
	all = append(all, authCommands()...)
	all = append(all, projectCommands()...)
	all = append(all, deployCommands()...)
	all = append(all, envCommands()...)
	all = append(all, networkCommands()...)
	all = append(all, storageCommands()...)
	all = append(all, miscCommands()...)
	all = append(all, apiCommands()...)
	all = append(all, forwardCommands()...)
	all = append(all, guideCommands()...)
	all = append(all, skillsCommands()...)
	return all
}

// object は、JSON の、キーと値の入れ物。
type object = map[string]any

// fetch は、API を 1 回呼んで、応答を JSON のまま返す。
//
// 引数:
//   - ctx: コマンドの文脈。
//   - method: HTTP のメソッド。
//   - path: API のパス。
//   - query: クエリ(nil でよい)。
//   - body: 送る内容(nil でよい)。
//
// 戻り値:
//   - 応答の JSON(空の応答は、nil)。
//   - 失敗したときのエラー。
func fetch(ctx *cli.Context, method string, path string, query url.Values, body any) (json.RawMessage, error) {
	// クライアントを用意して、呼ぶ。
	apiClient, clientError := ctx.Client()
	if clientError != nil {
		return nil, clientError
	}
	var raw json.RawMessage
	if callError := apiClient.Do(ctx.Context, method, path, query, body, &raw); callError != nil {
		return nil, callError
	}
	return raw, nil
}

// decode は、JSON を、構造に読み込む。
//
// 引数:
//   - raw: JSON。
//   - target: 読み込み先。
//
// 戻り値:
//   - 読めなかったときのエラー。
func decode(raw json.RawMessage, target any) error {
	// 空の応答は、何もしない。
	if len(raw) == 0 {
		return nil
	}
	if decodeError := json.Unmarshal(raw, target); decodeError != nil {
		return cli.Failf(cli.ExitFailure, "bad_response", "サーバーの応答を読めませんでした: %v", decodeError)
	}
	return nil
}

// requireArgs は、位置引数の数を確かめる。
//
// 引数:
//   - ctx: コマンドの文脈。
//   - min: 最小の数。
//   - max: 最大の数(-1 なら、上限なし)。
//
// 戻り値:
//   - 数が合わないときの、使い方の間違いのエラー。
func requireArgs(ctx *cli.Context, min int, max int) error {
	// 数を数える。
	count := len(ctx.Args)
	if count < min || (max >= 0 && count > max) {
		return cli.Usagef("引数の数が合いません。使い方: launchs %s %s", ctx.Command.Name(), ctx.Command.Usage)
	}
	return nil
}

// resolveProject は、プロジェクトの名前か ID から、プロジェクトの ID を決める。
//
// 「project-」で始まるものは、ID として、そのまま使う。それ以外は、名前として、一覧から探す(同じ名前は、1 つだけ)。
//
// 引数:
//   - ctx: コマンドの文脈。
//   - reference: プロジェクトの名前か ID。
//
// 戻り値:
//   - プロジェクトの ID。
//   - 見つからないときの、対象が無いエラー。
func resolveProject(ctx *cli.Context, reference string) (string, error) {
	// ID の形なら、そのまま使う。
	if strings.HasPrefix(reference, "project-") {
		return reference, nil
	}
	// 一覧から、名前で探す。
	apiClient, clientError := ctx.Client()
	if clientError != nil {
		return "", clientError
	}
	items, listError := apiClient.ListAll(ctx.Context, "/projects", nil)
	if listError != nil {
		return "", listError
	}
	for _, item := range items {
		var project struct {
			ProjectID string `json:"projectId"`
			Name      string `json:"name"`
		}
		if decode(item, &project) == nil && project.Name == reference {
			return project.ProjectID, nil
		}
	}
	return "", cli.Failf(cli.ExitNotFound, "not_found", "プロジェクト「%s」が見つかりません(`launchs projects ls` で、一覧を見られます)", reference)
}

// projectID は、--project などの指定から、プロジェクトの ID を決める。
//
// 引数:
//   - ctx: コマンドの文脈。
//
// 戻り値:
//   - プロジェクトの ID。
func projectID(ctx *cli.Context) (string, error) {
	// 指定を探して、ID にする。
	reference, referenceError := ctx.Project()
	if referenceError != nil {
		return "", referenceError
	}
	return resolveProject(ctx, reference)
}

// deployStatus は、deploy の詳細から、状態だけを読む。
type deployStatus struct {
	DeployID string `json:"deployId"`
	Status   string `json:"status"`
}

// waitFlags は、--wait に関するオプション(待つ操作のコマンドに、足す)。
func waitFlags() []cli.Flag {
	// 待つかどうかと、待つ時間。
	return []cli.Flag{
		{Name: "wait", Kind: cli.FlagBool, Description: "反映が終わる(稼働中か、失敗)まで待つ。失敗か時間切れは、終了コード 7"},
		{Name: "wait-timeout", Kind: cli.FlagDuration, Default: "10m", Description: "--wait で待つ最長の時間"},
	}
}

// waitDeploy は、deploy が、落ち着く(pending、applying、deleting でなくなる)まで待つ。
//
// 2 秒ごとに状態を見る。failed か delete_failed は、失敗(終了コード 7)。時間切れも、終了コード 7。
//
// 引数:
//   - ctx: コマンドの文脈。
//   - deployID: deploy の ID。
//   - timeout: 待つ最長の時間。
//
// 戻り値:
//   - 最後に読んだ deploy の詳細(JSON)。
//   - 失敗か時間切れのときのエラー。
func waitDeploy(ctx *cli.Context, deployID string, timeout time.Duration) (json.RawMessage, error) {
	// 期限を決めて、繰り返し読む。
	deadline := time.Now().Add(timeout)
	sleep := ctx.Env.Sleep
	if sleep == nil {
		sleep = time.Sleep
	}
	for {
		raw, fetchError := fetch(ctx, http.MethodGet, "/deploy/"+url.PathEscape(deployID), nil, nil)
		if fetchError != nil {
			return nil, fetchError
		}
		var status deployStatus
		if decodeError := decode(raw, &status); decodeError != nil {
			return nil, decodeError
		}
		switch status.Status {
		case "failed", "delete_failed":
			return raw, cli.Failf(cli.ExitWaitFailed, "wait_failed", "deploy %s は、%s になりました(`launchs projects tasks` と `launchs deploys logs` で、理由を確かめてください)", deployID, status.Status)
		case "pending", "applying", "deleting":
			// まだ途中。期限を確かめて、待つ。
		default:
			return raw, nil
		}
		if time.Now().After(deadline) {
			return raw, cli.Failf(cli.ExitWaitFailed, "wait_timeout", "deploy %s が、%s のまま、%s 待っても、終わりませんでした", deployID, status.Status, timeout)
		}
		ctx.Info("待っています…(状態: %s)", status.Status)
		sleep(2 * time.Second)
	}
}

// finishWait は、--wait があれば待ち、結果を出す(待つ操作のコマンドの、最後の処理)。
//
// 引数:
//   - ctx: コマンドの文脈。
//   - deployID: deploy の ID。
//   - fallback: --wait がないときに出す、操作の結果(JSON にできる値)。
//   - message: 人向けの 1 行(--wait がないとき)。
//
// 戻り値:
//   - 失敗したときのエラー。
func finishWait(ctx *cli.Context, deployID string, fallback any, message string) error {
	// --wait がなければ、操作の結果を出す。
	if !ctx.Flags.Bool("wait") {
		return ctx.Result(fallback, func() error {
			_, _ = fmt.Fprintln(ctx.Env.Stdout, message)
			return nil
		})
	}
	// 待って、最後の状態を出す。
	raw, waitError := waitDeploy(ctx, deployID, ctx.Flags.Duration("wait-timeout"))
	if waitError != nil {
		return waitError
	}
	return ctx.Result(json.RawMessage(raw), func() error {
		_, _ = fmt.Fprintf(ctx.Env.Stdout, "%s(完了。状態: %s)\n", message, statusOf(raw))
		return nil
	})
}

// statusOf は、deploy の詳細から、状態の文字列を取り出す。
//
// 引数:
//   - raw: deploy の詳細(JSON)。
//
// 戻り値:
//   - 状態(読めなければ空)。
func statusOf(raw json.RawMessage) string {
	// 状態だけを読む。
	var status deployStatus
	_ = json.Unmarshal(raw, &status)
	return status.Status
}

// text は、JSON の値を、表に出す文字列にする(文字列はそのまま、null は「-」、それ以外は JSON)。
//
// 引数:
//   - value: 値。
//
// 戻り値:
//   - 表に出す文字列。
func text(value any) string {
	// 種類ごとに、文字列にする。
	switch typed := value.(type) {
	case nil:
		return "-"
	case string:
		if typed == "" {
			return "-"
		}
		return typed
	case float64:
		return fmt.Sprintf("%g", typed)
	case bool:
		return fmt.Sprint(typed)
	default:
		encoded, _ := json.Marshal(typed)
		return string(encoded)
	}
}

// rowsOf は、JSON の項目の一覧から、指定した列の値を取り出して、表の行にする。
//
// 引数:
//   - items: 項目(JSON のオブジェクト)。
//   - columns: 取り出すキー。
//
// 戻り値:
//   - 表の行。
func rowsOf(items []json.RawMessage, columns []string) [][]string {
	// 1 項目ずつ、列の値を取り出す。
	var rows [][]string
	for _, item := range items {
		var fields map[string]any
		_ = json.Unmarshal(item, &fields)
		row := make([]string, len(columns))
		for index, column := range columns {
			row[index] = text(fields[column])
		}
		rows = append(rows, row)
	}
	return rows
}

// listCommand は、一覧を取って、表か JSON で出すコマンドの本体を作る。
//
// 引数:
//   - path: 一覧の API のパス(プロジェクトが要るときは、pathFor を使う)。
//   - columns: 表に出す列のキー。
//   - headers: 表の見出し。
//
// 戻り値:
//   - コマンドの Run に使う関数。
func listRun(pathFor func(ctx *cli.Context) (string, error), columns []string, headers []string) func(ctx *cli.Context) error {
	// 一覧を全部取って、出す。
	return func(ctx *cli.Context) error {
		path, pathError := pathFor(ctx)
		if pathError != nil {
			return pathError
		}
		apiClient, clientError := ctx.Client()
		if clientError != nil {
			return clientError
		}
		items, listError := apiClient.ListAll(ctx.Context, path, nil)
		if listError != nil {
			return listError
		}
		if items == nil {
			items = []json.RawMessage{}
		}
		return ctx.Result(items, func() error {
			ctx.Table(headers, rowsOf(items, columns))
			return nil
		})
	}
}
