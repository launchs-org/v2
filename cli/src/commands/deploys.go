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

// deployPath は、deploy の API のパスを作る。
//
// 引数:
//   - deployID: deploy の ID。
//   - suffix: 後ろに付けるパス(例: "/scale")。
//
// 戻り値:
//   - /deploy/<ID><suffix>。
func deployPath(deployID string, suffix string) string {
	// ID をエスケープして、つなぐ。
	return "/deploy/" + url.PathEscape(deployID) + suffix
}

// deployCommands は、deploy に関するコマンドを返す。
//
// 戻り値:
//   - コマンドの一覧。
func deployCommands() []*cli.Command {
	// deploy の操作を、並べる。
	return []*cli.Command{
		{Path: []string{"deploys", "ls"}, Summary: "deploy の一覧", Usage: "[--project <プロジェクト>]",
			Run: listRun(func(ctx *cli.Context) (string, error) {
				identifier, resolveError := projectID(ctx)
				if resolveError != nil {
					return "", resolveError
				}
				return "/projects/" + url.PathEscape(identifier) + "/deploys", nil
			}, []string{"deployId", "status", "spec", "replicas", "imageRef"}, []string{"ID", "状態", "スペック", "台数", "イメージ"}),
			Examples: []string{"launchs deploys ls --project my-app --json"}},
		{Path: []string{"deploys", "get"}, Summary: "deploy の詳細(状態、Pod、設定、反映待ちの変更)", Usage: "<deploy の ID>", Run: func(ctx *cli.Context) error {
			// 詳細を取って、そのまま出す。
			if argsError := requireArgs(ctx, 1, 1); argsError != nil {
				return argsError
			}
			raw, fetchError := fetch(ctx, http.MethodGet, deployPath(ctx.Args[0], ""), nil, nil)
			if fetchError != nil {
				return fetchError
			}
			return ctx.PrintJSON(raw)
		}},
		{Path: []string{"deploys", "create"}, Summary: "イメージから deploy を作る", Usage: "--image <イメージ> [--spec small|medium|large] [--project <プロジェクト>]", Mutates: true,
			Description: "イメージは、公開されたものだけ(例: nginx:1.27)。スペックは、作成後に変えられません(既定 small)。5 分で起動しないと、自動で失敗になり、片づけられます。クォータを超えると 409。",
			Flags: append([]cli.Flag{
				{Name: "image", Kind: cli.FlagString, Description: "イメージの参照(必須。例: nginx:1.27、ghcr.io/org/app:v1)"},
				{Name: "spec", Kind: cli.FlagString, Default: "small", Description: "スペック(small、medium、large)。作成後は変えられない"},
			}, waitFlags()...),
			Examples: []string{"launchs deploys create --project my-app --image nginx:1.27 --wait --json"},
			Run: func(ctx *cli.Context) error {
				// 必須の指定を確かめて、作る。
				image := ctx.Flags.String("image")
				if image == "" {
					return cli.Usagef("--image を指定してください")
				}
				identifier, resolveError := projectID(ctx)
				if resolveError != nil {
					return resolveError
				}
				raw, fetchError := fetch(ctx, http.MethodPost, "/deploy", nil, object{"projectId": identifier, "imageRef": image, "spec": ctx.Flags.String("spec")})
				if fetchError != nil {
					return fetchError
				}
				var created struct {
					DeployID string `json:"deployId"`
				}
				if decodeError := decode(raw, &created); decodeError != nil {
					return decodeError
				}
				return finishWait(ctx, created.DeployID, json.RawMessage(raw), "作りました: "+created.DeployID)
			}},
		{Path: []string{"deploys", "rm"}, Summary: "deploy を削除する(Service も、いっしょに消える。ボリュームは残る)", Usage: "<deploy の ID> --yes", Mutates: true, Destructive: true,
			Flags: waitFlags(), Run: func(ctx *cli.Context) error {
				// 確認してから、削除する。
				if argsError := requireArgs(ctx, 1, 1); argsError != nil {
					return argsError
				}
				if confirmError := ctx.Confirm(fmt.Sprintf("deploy %s を削除します", ctx.Args[0])); confirmError != nil {
					return confirmError
				}
				if _, fetchError := fetch(ctx, http.MethodDelete, deployPath(ctx.Args[0], ""), nil, nil); fetchError != nil {
					return fetchError
				}
				// --wait なら、消えるまで待つ(取得が 404 になったら、終わり)。
				if ctx.Flags.Bool("wait") {
					if waitError := waitGone(ctx, ctx.Args[0], ctx.Flags.Duration("wait-timeout")); waitError != nil {
						return waitError
					}
				}
				return ctx.Result(object{"deployId": ctx.Args[0], "deleted": ctx.Flags.Bool("wait"), "deleting": !ctx.Flags.Bool("wait")}, func() error {
					_, _ = fmt.Fprintf(ctx.Env.Stdout, "削除を受け付けました: %s\n", ctx.Args[0])
					return nil
				})
			}},
		{Path: []string{"deploys", "scale"}, Summary: "台数を変える(0〜5。0 で停止)", Usage: "<deploy の ID> <台数>", Mutates: true, Flags: waitFlags(),
			Examples: []string{"launchs deploys scale deploy-… 2 --wait --json"}, Run: func(ctx *cli.Context) error {
				// 台数を読んで、送る。
				if argsError := requireArgs(ctx, 2, 2); argsError != nil {
					return argsError
				}
				var replicas int
				if _, scanError := fmt.Sscanf(ctx.Args[1], "%d", &replicas); scanError != nil {
					return cli.Usagef("台数は、整数で指定してください: %s", ctx.Args[1])
				}
				raw, fetchError := fetch(ctx, http.MethodPost, deployPath(ctx.Args[0], "/scale"), nil, object{"replicas": replicas})
				if fetchError != nil {
					return fetchError
				}
				return finishWait(ctx, ctx.Args[0], json.RawMessage(raw), fmt.Sprintf("台数を %d にしました", replicas))
			}},
		{Path: []string{"deploys", "image"}, Summary: "イメージを更新する(--apply で、続けて反映)", Usage: "<deploy の ID> <イメージ> [--apply] [--wait]", Mutates: true,
			Description: "--apply を付けないと、反映待ち(pending_image_ref)として保存するだけです(あとで `deploys apply`)。--wait は、--apply を含みます。\n" +
				"いまと同じイメージなら、何も起きません(changed=false)。latest のような、同じ参照のタグは、更新されません。コミットの ID など、毎回違うタグを使ってください。",
			Flags: append([]cli.Flag{{Name: "apply", Kind: cli.FlagBool, Description: "保存したあと、続けて反映する"}}, waitFlags()...),
			Run: func(ctx *cli.Context) error {
				// イメージを送る(--wait は、反映を含む)。
				if argsError := requireArgs(ctx, 2, 2); argsError != nil {
					return argsError
				}
				apply := ctx.Flags.Bool("apply") || ctx.Flags.Bool("wait")
				raw, fetchError := fetch(ctx, http.MethodPut, deployPath(ctx.Args[0], "/image"), nil, object{"imageRef": ctx.Args[1], "apply": apply})
				if fetchError != nil {
					return fetchError
				}
				var changed struct {
					Changed bool `json:"changed"`
				}
				_ = json.Unmarshal(raw, &changed)
				// 変更が無かったときは、待たずに、そのことを返す。
				if !changed.Changed {
					return ctx.Result(json.RawMessage(raw), func() error {
						_, _ = fmt.Fprintln(ctx.Env.Stdout, "いまと同じイメージです(変更なし)")
						return nil
					})
				}
				return finishWait(ctx, ctx.Args[0], json.RawMessage(raw), "イメージを更新しました")
			}},
		{Path: []string{"deploys", "apply"}, Summary: "反映待ちの変更を、反映する(Pod が作り直される)", Usage: "<deploy の ID> [--what config|mounts|files|configmap-mounts]", Mutates: true,
			Flags: append([]cli.Flag{{Name: "what", Kind: cli.FlagString, Default: "config", Description: "反映する対象(config=環境変数・コマンド・引数・イメージ、mounts、files、configmap-mounts)"}}, waitFlags()...),
			Run: func(ctx *cli.Context) error {
				// 対象を確かめて、反映する。
				if argsError := requireArgs(ctx, 1, 1); argsError != nil {
					return argsError
				}
				what, whatError := pendingKind(ctx.Flags.String("what"))
				if whatError != nil {
					return whatError
				}
				raw, fetchError := fetch(ctx, http.MethodPost, deployPath(ctx.Args[0], "/"+what+"/apply"), nil, nil)
				if fetchError != nil {
					return fetchError
				}
				return finishWait(ctx, ctx.Args[0], rawOrEmpty(raw), "反映を始めました")
			}},
		{Path: []string{"deploys", "discard"}, Summary: "反映待ちの変更を、捨てる", Usage: "<deploy の ID> [--what config|mounts|files|configmap-mounts]", Mutates: true,
			Flags: []cli.Flag{{Name: "what", Kind: cli.FlagString, Default: "config", Description: "捨てる対象(config、mounts、files、configmap-mounts)"}},
			Run: func(ctx *cli.Context) error {
				// 対象を確かめて、捨てる。
				if argsError := requireArgs(ctx, 1, 1); argsError != nil {
					return argsError
				}
				what, whatError := pendingKind(ctx.Flags.String("what"))
				if whatError != nil {
					return whatError
				}
				raw, fetchError := fetch(ctx, http.MethodPost, deployPath(ctx.Args[0], "/"+what+"/discard"), nil, nil)
				if fetchError != nil {
					return fetchError
				}
				return ctx.Result(rawOrEmpty(raw), func() error {
					_, _ = fmt.Fprintln(ctx.Env.Stdout, "反映待ちを捨てました")
					return nil
				})
			}},
		{Path: []string{"deploys", "wait"}, Summary: "deploy が落ち着く(稼働中か、失敗)まで待つ", Usage: "<deploy の ID> [--wait-timeout 10m]",
			Flags: []cli.Flag{{Name: "wait-timeout", Kind: cli.FlagDuration, Default: "10m", Description: "待つ最長の時間"}},
			Run: func(ctx *cli.Context) error {
				// 待って、最後の状態を出す。
				if argsError := requireArgs(ctx, 1, 1); argsError != nil {
					return argsError
				}
				raw, waitError := waitDeploy(ctx, ctx.Args[0], ctx.Flags.Duration("wait-timeout"))
				if waitError != nil {
					return waitError
				}
				return ctx.PrintJSON(raw)
			}},
		{Path: []string{"deploys", "logs"}, Summary: "コンテナの出力ログを読む", Usage: "<deploy の ID> [--pod <Pod の ID>] [--tail <行数>]",
			Description: "ログは、Pod ごとに保存されています。--pod を省くと、最初の Pod を読みます。--json では、{podId, logs, nextSince} を出します。",
			Flags: []cli.Flag{
				{Name: "pod", Kind: cli.FlagString, Description: "Pod の ID(省略すると、deploy の最初の Pod)"},
				{Name: "tail", Kind: cli.FlagInt, Default: "200", Description: "最後の何行を出すか(0 なら、読める分を全部)"},
			},
			Run: func(ctx *cli.Context) error {
				// Pod を決めて、続きが無くなるまで読む。
				if argsError := requireArgs(ctx, 1, 1); argsError != nil {
					return argsError
				}
				podID := ctx.Flags.String("pod")
				if podID == "" {
					detail, fetchError := fetch(ctx, http.MethodGet, deployPath(ctx.Args[0], ""), nil, nil)
					if fetchError != nil {
						return fetchError
					}
					var parsed struct {
						LogPods []struct {
							PodID string `json:"podId"`
						} `json:"logPods"`
					}
					if decodeError := decode(detail, &parsed); decodeError != nil {
						return decodeError
					}
					if len(parsed.LogPods) == 0 {
						return cli.Failf(cli.ExitNotFound, "not_found", "ログのある Pod がありません(deploy が、まだ起動していないか、ログが消えています)")
					}
					podID = parsed.LogPods[0].PodID
				}
				collected, nextSince, readError := readLogs(ctx, ctx.Args[0], podID)
				if readError != nil {
					return readError
				}
				collected = lastLines(collected, ctx.Flags.Int("tail"))
				return ctx.Result(object{"podId": podID, "logs": collected, "nextSince": nextSince}, func() error {
					_, _ = fmt.Fprint(ctx.Env.Stdout, collected)
					return nil
				})
			}},
		{Path: []string{"deploys", "metrics"}, Summary: "CPU・メモリ・Pod 数・再起動のメトリクス", Usage: "<deploy の ID> [--range 1h|6h|24h]",
			Flags: []cli.Flag{{Name: "range", Kind: cli.FlagString, Default: "1h", Description: "期間(1h、6h、24h)"}},
			Run: func(ctx *cli.Context) error {
				// メトリクスを取って、そのまま出す。
				if argsError := requireArgs(ctx, 1, 1); argsError != nil {
					return argsError
				}
				raw, fetchError := fetch(ctx, http.MethodGet, deployPath(ctx.Args[0], "/metrics"), url.Values{"range": {ctx.Flags.String("range")}}, nil)
				if fetchError != nil {
					return fetchError
				}
				return ctx.PrintJSON(raw)
			}},
	}
}

// pendingKind は、--what の値を、API のパスの部分に直す。
//
// 引数:
//   - what: 指定された値。
//
// 戻り値:
//   - パスの部分(config、mounts、files、configmap-mounts)。違えば、使い方の間違い。
func pendingKind(what string) (string, error) {
	// 決まった 4 つだけを受け付ける。
	switch what {
	case "config", "mounts", "files", "configmap-mounts":
		return what, nil
	}
	return "", cli.Usagef("--what は、config、mounts、files、configmap-mounts のどれかです(指定された値: %s)", what)
}

// rawOrEmpty は、応答が空のとき、空のオブジェクトにする(JSON として出せるように)。
//
// 引数:
//   - raw: 応答。
//
// 戻り値:
//   - 応答。空なら {}。
func rawOrEmpty(raw json.RawMessage) json.RawMessage {
	// 空なら、空のオブジェクト。
	if len(raw) == 0 {
		return json.RawMessage("{}")
	}
	return raw
}

// waitGone は、deploy が消える(取得が 404 になる)まで待つ。
//
// 引数:
//   - ctx: コマンドの文脈。
//   - deployID: deploy の ID。
//   - timeout: 待つ最長の時間。
//
// 戻り値:
//   - 消えたら nil。失敗か時間切れは、終了コード 7 のエラー。
func waitGone(ctx *cli.Context, deployID string, timeout time.Duration) error {
	// 期限まで、繰り返し取得する。
	deadline := time.Now().Add(timeout)
	sleep := ctx.Env.Sleep
	if sleep == nil {
		sleep = time.Sleep
	}
	for {
		raw, fetchError := fetch(ctx, http.MethodGet, deployPath(deployID, ""), nil, nil)
		if fetchError != nil {
			// 404 は、消えたということ。
			if cli.ClassifyError(fetchError).Code == cli.ExitNotFound {
				return nil
			}
			return fetchError
		}
		if statusOf(raw) == "delete_failed" {
			return cli.Failf(cli.ExitWaitFailed, "wait_failed", "deploy %s の削除に失敗しました(delete_failed)", deployID)
		}
		if time.Now().After(deadline) {
			return cli.Failf(cli.ExitWaitFailed, "wait_timeout", "deploy %s が、%s 待っても、消えませんでした", deployID, timeout)
		}
		ctx.Info("消えるのを待っています…")
		sleep(2 * time.Second)
	}
}

// readLogs は、Pod のログを、続きが無くなるまで読む(最大 50 回)。
//
// 引数:
//   - ctx: コマンドの文脈。
//   - deployID: deploy の ID。
//   - podID: Pod の ID。
//
// 戻り値:
//   - 読んだログ(つなげた文字列)。
//   - 次に読む位置(nextSince)。
//   - 失敗したときのエラー。
func readLogs(ctx *cli.Context, deployID string, podID string) (string, int64, error) {
	// since を進めながら、空になるまで読む。
	var builder strings.Builder
	var since int64
	for page := 0; page < 50; page++ {
		query := url.Values{"podId": {podID}}
		if page > 0 {
			query.Set("since", fmt.Sprint(since))
		}
		raw, fetchError := fetch(ctx, http.MethodGet, deployPath(deployID, "/logs"), query, nil)
		if fetchError != nil {
			return "", 0, fetchError
		}
		var parsed struct {
			Logs      string `json:"logs"`
			NextSince int64  `json:"nextSince"`
		}
		if decodeError := decode(raw, &parsed); decodeError != nil {
			return "", 0, decodeError
		}
		since = parsed.NextSince
		if parsed.Logs == "" {
			break
		}
		builder.WriteString(parsed.Logs)
	}
	return builder.String(), since, nil
}

// lastLines は、文字列の、最後の何行かを返す。
//
// 引数:
//   - text: 元の文字列(改行区切り)。
//   - count: 残す行数(0 以下なら、全部)。
//
// 戻り値:
//   - 最後の count 行。
func lastLines(text string, count int) string {
	// 全部か、行数が足りているときは、そのまま。
	if count <= 0 {
		return text
	}
	lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	if len(lines) <= count {
		return text
	}
	return strings.Join(lines[len(lines)-count:], "\n") + "\n"
}
