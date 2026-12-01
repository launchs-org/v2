package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"text/tabwriter"
	"time"

	"launchs/cli/src/client"
	"launchs/cli/src/config"
)

// Env は、CLI の外の世界(入出力、環境変数、時計、HTTP)。試験では、偽物に替える。
type Env struct {
	// Stdin、Stdout、Stderr は、標準入出力。
	Stdin  io.Reader
	Stdout io.Writer
	Stderr io.Writer

	// Getenv は、環境変数を読む関数。
	Getenv func(string) string

	// HTTPClient は、API を呼ぶクライアント(nil なら、タイムアウト付きの既定)。
	HTTPClient *http.Client

	// Sleep は、待つ関数(nil なら time.Sleep)。--wait の待ちを、試験で速くするために替える。
	Sleep func(time.Duration)

	// Version は、CLI の版。
	Version string
}

// DefaultEnv は、本物の標準入出力と環境変数を使う Env を返す。
//
// 引数:
//   - version: CLI の版。
//
// 戻り値:
//   - 作った Env。
func DefaultEnv(version string) Env {
	// 本物の入出力、環境変数を渡す。
	return Env{Stdin: os.Stdin, Stdout: os.Stdout, Stderr: os.Stderr, Getenv: os.Getenv, Version: version}
}

// GlobalOptions は、全てのコマンドで使える、共通のオプション。
type GlobalOptions struct {
	// JSON が true なら、結果を JSON で出す(AI やスクリプト向け。環境変数 LAUNCHS_JSON=1 でも、同じ)。
	JSON bool

	// Yes が true なら、確認を省いて、実行する(削除など、元に戻せない操作で、要る)。
	Yes bool

	// Quiet が true なら、進み具合などの、補足の出力(標準エラー)を出さない。
	Quiet bool

	// URL と Token は、接続先とトークンの指定(環境変数 LAUNCHS_URL、LAUNCHS_TOKEN、設定ファイルより優先する)。
	URL   string
	Token string

	// ConfigPath は、設定ファイルの場所(環境変数 LAUNCHS_CONFIG)。
	ConfigPath string

	// Project は、対象のプロジェクト(名前か ID。環境変数 LAUNCHS_PROJECT、設定ファイルの既定より優先する)。
	Project string

	// Timeout は、API の 1 回の呼び出しの時間切れ。
	Timeout time.Duration
}

// GlobalFlags は、共通のオプションの定義(全てのコマンドの help にも出る)。
func GlobalFlags() []Flag {
	// 共通のオプションの一覧。
	return []Flag{
		{Name: "json", Kind: FlagBool, Description: "結果を JSON で出す(AI やスクリプト向け。環境変数 LAUNCHS_JSON=1 でも同じ)"},
		{Name: "yes", Short: "y", Kind: FlagBool, Description: "確認を省いて、実行する(削除など、元に戻せない操作で必要)"},
		{Name: "quiet", Short: "q", Kind: FlagBool, Description: "進み具合などの補足(標準エラー)を出さない"},
		{Name: "url", Kind: FlagString, Description: "launchs の URL(環境変数 LAUNCHS_URL、設定ファイルより優先)"},
		{Name: "token", Kind: FlagString, Description: "API トークン(環境変数 LAUNCHS_TOKEN、設定ファイルより優先。コマンドラインに書くと、履歴に残るので、環境変数を勧める)"},
		{Name: "config", Kind: FlagString, Description: "設定ファイルの場所(環境変数 LAUNCHS_CONFIG)"},
		{Name: "project", Short: "p", Kind: FlagString, Description: "対象のプロジェクトの名前か ID(環境変数 LAUNCHS_PROJECT)"},
		{Name: "timeout", Kind: FlagDuration, Default: "60s", Description: "API の 1 回の呼び出しの時間切れ"},
	}
}

// Context は、コマンドが受け取る、実行の文脈(引数、オプション、入出力、API のクライアント)。
type Context struct {
	// Env は、CLI の外の世界。
	Env Env

	// Command は、実行しているコマンド。
	Command *Command

	// Args は、位置引数(コマンドの名前の部分は、含まない)。
	Args []string

	// Flags は、このコマンドのオプション。
	Flags *Flags

	// Global は、共通のオプション。
	Global GlobalOptions

	// Context は、キャンセルを伝える context。
	Context context.Context

	apiClient *client.Client
}

// Config は、設定ファイルを読んで返す(共通のオプションの場所も、使う)。
//
// 戻り値:
//   - 設定。
//   - 読めなかったときのエラー。
func (ctx *Context) Config() (config.File, error) {
	// 場所を決めて、読む。
	path := ctx.ConfigPath()
	loaded, loadError := config.Load(path)
	if loadError != nil {
		return config.File{}, &ExitError{Code: ExitFailure, Kind: "config", Message: loadError.Error(), Cause: loadError}
	}
	return loaded, nil
}

// ConfigPath は、設定ファイルの場所を返す。
//
// 戻り値:
//   - 設定ファイルのパス。
func (ctx *Context) ConfigPath() string {
	// --config、環境変数、既定の順。
	if ctx.Global.ConfigPath != "" {
		return ctx.Global.ConfigPath
	}
	return config.DefaultPath(ctx.Env.Getenv)
}

// Client は、API のクライアントを返す(最初の呼び出しで作る)。
//
// 接続先とトークンは、--url / --token、環境変数、設定ファイルの順に探す。無ければ、認証のエラー。
//
// 戻り値:
//   - API のクライアント。
//   - 接続先かトークンが無いときの、認証のエラー。
func (ctx *Context) Client() (*client.Client, error) {
	// 作ってあれば、それを返す。
	if ctx.apiClient != nil {
		return ctx.apiClient, nil
	}
	// 設定ファイルを読んで、優先順位に合わせて決める。
	file, configError := ctx.Config()
	if configError != nil {
		return nil, configError
	}
	baseURL := firstNonEmpty(ctx.Global.URL, file.URL)
	token := firstNonEmpty(ctx.Global.Token, file.Token)
	if baseURL == "" || token == "" {
		return nil, &ExitError{Code: ExitAuth, Kind: "not_logged_in", Message: "ログインしていません。`launchs login --url <URL> --token <トークン>` を実行するか、環境変数 LAUNCHS_URL と LAUNCHS_TOKEN を設定してください"}
	}
	// 時間切れを付けた HTTP クライアントで、API のクライアントを作る。
	httpClient := ctx.Env.HTTPClient
	if httpClient == nil {
		httpClient = &http.Client{Timeout: ctx.Global.Timeout}
	}
	ctx.apiClient = client.New(baseURL, token, "launchs-cli/"+ctx.Env.Version, httpClient)
	return ctx.apiClient, nil
}

// Project は、対象のプロジェクトの指定(名前か ID)を返す。
//
// 優先順位: --project、環境変数 LAUNCHS_PROJECT、設定ファイルの既定。
//
// 戻り値:
//   - プロジェクトの指定。無ければ、使い方の間違いのエラー。
func (ctx *Context) Project() (string, error) {
	// --project と環境変数は、共通のオプションに入っている。
	if ctx.Global.Project != "" {
		return ctx.Global.Project, nil
	}
	file, configError := ctx.Config()
	if configError != nil {
		return "", configError
	}
	if file.DefaultProject != "" {
		return file.DefaultProject, nil
	}
	return "", Usagef("プロジェクトを指定してください(--project <名前か ID>、環境変数 LAUNCHS_PROJECT、または `launchs projects use <名前>`)")
}

// Info は、補足の文を、標準エラーに出す(--quiet と --json のときは、出さない)。結果の出力(標準出力)とは、分ける。
//
// 引数:
//   - format: 書式。
//   - arguments: 書式に入れる値。
func (ctx *Context) Info(format string, arguments ...any) {
	// 静かなモードと、--json(機械が読む)では、何も出さない(標準エラーには、エラーの JSON だけが出る)。
	if ctx.Global.Quiet || ctx.Global.JSON {
		return
	}
	_, _ = fmt.Fprintf(ctx.Env.Stderr, format+"\n", arguments...)
}

// PrintJSON は、値を、整形した JSON で、標準出力に出す。
//
// 引数:
//   - value: 出す値(json.RawMessage なら、そのまま整形する)。
//
// 戻り値:
//   - 書けなかったときのエラー。
func (ctx *Context) PrintJSON(value any) error {
	// 整形して出す(日本語を、エスケープしない)。
	encoder := json.NewEncoder(ctx.Env.Stdout)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	return encoder.Encode(value)
}

// Result は、結果を出す。--json なら JSON、そうでなければ、人向けの出力。
//
// 引数:
//   - value: JSON で出す値。
//   - human: 人向けの出力を行う関数(nil なら、JSON と同じものを出す)。
//
// 戻り値:
//   - 書けなかったときのエラー。
func (ctx *Context) Result(value any, human func() error) error {
	// JSON のとき、または、人向けの出力が無いときは、JSON で出す。
	if ctx.Global.JSON || human == nil {
		return ctx.PrintJSON(value)
	}
	return human()
}

// Table は、表を、標準出力に出す。
//
// 引数:
//   - headers: 見出し。
//   - rows: 行(列の数は、見出しに合わせる)。
func (ctx *Context) Table(headers []string, rows [][]string) {
	// 列をそろえて出す。
	writer := tabwriter.NewWriter(ctx.Env.Stdout, 0, 4, 2, ' ', 0)
	_, _ = fmt.Fprintln(writer, strings.Join(headers, "\t"))
	for _, row := range rows {
		_, _ = fmt.Fprintln(writer, strings.Join(row, "\t"))
	}
	_ = writer.Flush()
}

// Confirm は、元に戻せない操作の前に、確認する。
//
// --yes があれば、確認済みとして進む。無いときは、実行せず、終了コード 2(kind は confirmation_required)で断る。
// 質問で止まる動きにはしない(AI やスクリプトが、止まらないため)。人が、`--yes` を付けて、やり直す。
//
// 引数:
//   - description: 何をするかの説明(例: 「プロジェクト my-app と、中の全てのものを削除します」)。
//
// 戻り値:
//   - 進んでよければ nil。そうでなければ、使い方の間違いのエラー。
func (ctx *Context) Confirm(description string) error {
	// 確認済みなら、進む。
	if ctx.Global.Yes {
		return nil
	}
	return Failf(ExitUsage, "confirmation_required", "%s。元に戻せません。実行するなら、--yes を付けてください(AI などが実行するときは、先に、利用者に確認してください)", description)
}

// firstNonEmpty は、空でない最初の文字列を返す。
//
// 引数:
//   - values: 候補。
//
// 戻り値:
//   - 空でない最初のもの(全て空なら空)。
func firstNonEmpty(values ...string) string {
	// 先頭から、空でないものを探す。
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}
