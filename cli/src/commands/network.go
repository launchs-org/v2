package commands

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"launchs/cli/src/cli"
)

// ingressPath は、Ingress の API のパスを作る。
//
// 引数:
//   - projectID: プロジェクトの ID。
//   - ingressID: Ingress の ID(空なら、一覧のパス)。
//   - suffix: 後ろに付けるパス。
//
// 戻り値:
//   - API のパス。
func ingressPath(projectID string, ingressID string, suffix string) string {
	// 一覧か、1 つかで、組み立てる。
	base := "/projects/" + url.PathEscape(projectID) + "/ingresses"
	if ingressID == "" {
		return base + suffix
	}
	return base + "/" + url.PathEscape(ingressID) + suffix
}

// waitIngress は、Ingress の反映(applying)が終わるまで待つ。
//
// 引数:
//   - ctx: コマンドの文脈。
//   - projectID: プロジェクトの ID。
//   - ingressID: Ingress の ID。
//   - timeout: 待つ最長の時間。
//
// 戻り値:
//   - 最後に読んだ Ingress(JSON)。
//   - 失敗か時間切れのときのエラー。
func waitIngress(ctx *cli.Context, projectID string, ingressID string, timeout time.Duration) (json.RawMessage, error) {
	// 期限まで、繰り返し取得する。
	deadline := time.Now().Add(timeout)
	sleep := ctx.Env.Sleep
	if sleep == nil {
		sleep = time.Sleep
	}
	for {
		raw, fetchError := fetch(ctx, http.MethodGet, ingressPath(projectID, ingressID, ""), nil, nil)
		if fetchError != nil {
			return nil, fetchError
		}
		var status struct {
			Status string `json:"status"`
		}
		if decodeError := decode(raw, &status); decodeError != nil {
			return nil, decodeError
		}
		switch status.Status {
		case "failed", "delete_failed":
			return raw, cli.Failf(cli.ExitWaitFailed, "wait_failed", "Ingress %s の反映に失敗しました(%s)", ingressID, status.Status)
		case "applying", "pending", "deleting":
			// まだ途中。
		default:
			return raw, nil
		}
		if time.Now().After(deadline) {
			return raw, cli.Failf(cli.ExitWaitFailed, "wait_timeout", "Ingress %s が、%s 待っても、反映されませんでした", ingressID, timeout)
		}
		ctx.Info("待っています…(Ingress の状態: %s)", status.Status)
		sleep(2 * time.Second)
	}
}

// waitService は、Service が、使える(active)になるまで待つ。
//
// 引数:
//   - ctx: コマンドの文脈。
//   - deployID: deploy の ID。
//   - timeout: 待つ最長の時間。
//
// 戻り値:
//   - 最後に読んだ Service(JSON)。
//   - 失敗か時間切れのときのエラー。
func waitService(ctx *cli.Context, deployID string, timeout time.Duration) (json.RawMessage, error) {
	// 期限まで、繰り返し取得する。
	deadline := time.Now().Add(timeout)
	sleep := ctx.Env.Sleep
	if sleep == nil {
		sleep = time.Sleep
	}
	for {
		raw, fetchError := fetch(ctx, http.MethodGet, deployPath(deployID, "/service"), nil, nil)
		if fetchError != nil {
			return nil, fetchError
		}
		var status struct {
			Status string `json:"status"`
		}
		if decodeError := decode(raw, &status); decodeError != nil {
			return nil, decodeError
		}
		switch status.Status {
		case "active":
			return raw, nil
		case "failed":
			return raw, cli.Failf(cli.ExitWaitFailed, "wait_failed", "deploy %s の Service の作成に失敗しました", deployID)
		}
		if time.Now().After(deadline) {
			return raw, cli.Failf(cli.ExitWaitFailed, "wait_timeout", "Service が、%s 待っても、使えるようになりませんでした", timeout)
		}
		ctx.Info("待っています…(Service の状態: %s)", status.Status)
		sleep(2 * time.Second)
	}
}

// parsePort は、「名前=番号」か「番号」の形のポートの指定を読む。
//
// 引数:
//   - spec: 指定(例: web=8080、8080、metrics=9090/tcp)。
//
// 戻り値:
//   - ポートの定義({name, port, protocol})。
//   - 形が違うときの、使い方の間違い。
func parsePort(spec string) (object, error) {
	// 名前と番号に分ける(名前が無ければ、http)。
	name, numberText, found := strings.Cut(spec, "=")
	if !found {
		name, numberText = "http", spec
	}
	protocol := "tcp"
	if before, after, hasProtocol := strings.Cut(numberText, "/"); hasProtocol {
		numberText, protocol = before, strings.ToLower(after)
	}
	number, parseError := strconv.Atoi(numberText)
	if parseError != nil || number < 1 || number > 65535 {
		return nil, cli.Usagef("ポートは、「名前=番号」か「番号」(1〜65535)で指定してください: %s", spec)
	}
	return object{"name": name, "port": number, "protocol": protocol}, nil
}

// networkCommands は、公開(Service と Ingress)に関するコマンドを返す。
//
// 戻り値:
//   - コマンドの一覧。
func networkCommands() []*cli.Command {
	// Service、Ingress、そして、まとめて公開する publish。
	return []*cli.Command{
		{Path: []string{"services", "get"}, Summary: "deploy の Service(内部の入口)を取得する", Usage: "<deploy の ID>", Run: func(ctx *cli.Context) error {
			// Service を取って、出す。
			if argsError := requireArgs(ctx, 1, 1); argsError != nil {
				return argsError
			}
			raw, fetchError := fetch(ctx, http.MethodGet, deployPath(ctx.Args[0], "/service"), nil, nil)
			if fetchError != nil {
				return fetchError
			}
			return ctx.PrintJSON(raw)
		}},
		{Path: []string{"services", "create"}, Summary: "deploy の Service を作る(アプリの待ち受けのポートを決める)", Usage: "<deploy の ID> --port <名前=番号>…", Mutates: true,
			Description: "1 つの deploy に、Service は 1 つ(2 回目は 409)。ポートは、1〜20 個。名前は、小文字の英数字とハイフン(15 文字まで)。",
			Flags:       append([]cli.Flag{{Name: "port", Kind: cli.FlagString, Repeatable: true, Description: "ポート(名前=番号、または番号。例: web=8080)。何度でも指定できる"}}, waitFlags()...),
			Examples:    []string{"launchs services create deploy-… --port web=8080 --wait --json"},
			Run: func(ctx *cli.Context) error {
				// ポートを読んで、作る。
				if argsError := requireArgs(ctx, 1, 1); argsError != nil {
					return argsError
				}
				if len(ctx.Flags.Strings("port")) == 0 {
					return cli.Usagef("--port を 1 つ以上指定してください")
				}
				var ports []object
				for _, spec := range ctx.Flags.Strings("port") {
					port, portError := parsePort(spec)
					if portError != nil {
						return portError
					}
					ports = append(ports, port)
				}
				raw, fetchError := fetch(ctx, http.MethodPost, deployPath(ctx.Args[0], "/service"), nil, object{"ports": ports})
				if fetchError != nil {
					return fetchError
				}
				if ctx.Flags.Bool("wait") {
					waited, waitError := waitService(ctx, ctx.Args[0], ctx.Flags.Duration("wait-timeout"))
					if waitError != nil {
						return waitError
					}
					raw = waited
				}
				return ctx.PrintJSON(raw)
			}},
		{Path: []string{"services", "rm"}, Summary: "deploy の Service を削除する(それを指す Ingress の道が、なくなる)", Usage: "<deploy の ID> --yes", Mutates: true, Destructive: true, Run: func(ctx *cli.Context) error {
			// 確認してから、削除する。
			if argsError := requireArgs(ctx, 1, 1); argsError != nil {
				return argsError
			}
			if confirmError := ctx.Confirm(fmt.Sprintf("deploy %s の Service を削除します", ctx.Args[0])); confirmError != nil {
				return confirmError
			}
			if _, fetchError := fetch(ctx, http.MethodDelete, deployPath(ctx.Args[0], "/service"), nil, nil); fetchError != nil {
				return fetchError
			}
			return ctx.Result(object{"deployId": ctx.Args[0], "serviceDeleting": true}, nil)
		}},
		{Path: []string{"ingresses", "ls"}, Summary: "Ingress(公開 URL)の一覧", Usage: "[--project <プロジェクト>]",
			Run: listRun(func(ctx *cli.Context) (string, error) {
				identifier, resolveError := projectID(ctx)
				if resolveError != nil {
					return "", resolveError
				}
				return ingressPath(identifier, "", ""), nil
			}, []string{"ingressId", "host", "status"}, []string{"ID", "ホスト名", "状態"})},
		{Path: []string{"ingresses", "get"}, Summary: "Ingress を 1 つ取得する(ルール、反映待ちのルール)", Usage: "<Ingress の ID>", Run: func(ctx *cli.Context) error {
			// 取得して、出す。
			if argsError := requireArgs(ctx, 1, 1); argsError != nil {
				return argsError
			}
			identifier, resolveError := projectID(ctx)
			if resolveError != nil {
				return resolveError
			}
			raw, fetchError := fetch(ctx, http.MethodGet, ingressPath(identifier, ctx.Args[0], ""), nil, nil)
			if fetchError != nil {
				return fetchError
			}
			return ctx.PrintJSON(raw)
		}},
		{Path: []string{"ingresses", "create"}, Summary: "Ingress を作る(ホスト名は、自動で払い出される。ルールは、空)", Usage: "[--project <プロジェクト>]", Mutates: true,
			Description: "作っただけでは、ルールが空で、つながりません。`ingresses rules` でルールを決めて、反映します。まとめて公開するなら、`publish` が便利です。",
			Run: func(ctx *cli.Context) error {
				// 作って、出す。
				identifier, resolveError := projectID(ctx)
				if resolveError != nil {
					return resolveError
				}
				raw, fetchError := fetch(ctx, http.MethodPost, ingressPath(identifier, "", ""), nil, nil)
				if fetchError != nil {
					return fetchError
				}
				return ctx.PrintJSON(raw)
			}},
		{Path: []string{"ingresses", "rules"}, Summary: "Ingress のルール(パス → Service のポート)を、全件置き換える", Usage: "<Ingress の ID> --rule <パス=Service の ID:ポート>… [--apply] [--wait]", Mutates: true,
			Description: "ルールは、全件を送って置き換えます(足したいときも、全件を指定します)。--apply で、続けて反映します。--rule を 1 つも付けないと、ルールが空になります(--clear が要ります)。",
			Flags: append([]cli.Flag{
				{Name: "rule", Kind: cli.FlagString, Repeatable: true, Description: "ルール(例: /=service-…:8080)。何度でも指定できる"},
				{Name: "clear", Kind: cli.FlagBool, Description: "ルールを空にする(--rule が無いときに、必要)"},
				{Name: "apply", Kind: cli.FlagBool, Description: "保存したあと、続けて反映する"},
			}, waitFlags()...),
			Examples: []string{"launchs ingresses rules ingress-… --rule /=service-…:8080 --apply --wait --json"},
			Run: func(ctx *cli.Context) error {
				// ルールを読み取る。
				if argsError := requireArgs(ctx, 1, 1); argsError != nil {
					return argsError
				}
				rules := []object{}
				for _, spec := range ctx.Flags.Strings("rule") {
					rule, ruleError := parseRule(spec)
					if ruleError != nil {
						return ruleError
					}
					rules = append(rules, rule)
				}
				if len(rules) == 0 && !ctx.Flags.Bool("clear") {
					return cli.Usagef("--rule を指定してください(ルールを空にするなら --clear)")
				}
				identifier, resolveError := projectID(ctx)
				if resolveError != nil {
					return resolveError
				}
				if _, fetchError := fetch(ctx, http.MethodPut, ingressPath(identifier, ctx.Args[0], ""), nil, object{"rules": rules}); fetchError != nil {
					return fetchError
				}
				if !(ctx.Flags.Bool("apply") || ctx.Flags.Bool("wait")) {
					return ctx.Result(object{"ingressId": ctx.Args[0], "rules": rules, "applied": false}, func() error {
						_, _ = fmt.Fprintf(ctx.Env.Stdout, "ルールを保存しました(まだ反映していません。`launchs ingresses apply %s` で反映します)\n", ctx.Args[0])
						return nil
					})
				}
				return applyIngress(ctx, identifier, ctx.Args[0])
			}},
		{Path: []string{"ingresses", "apply"}, Summary: "Ingress の反映待ちのルールを、反映する", Usage: "<Ingress の ID> [--wait]", Mutates: true, Flags: waitFlags(), Run: func(ctx *cli.Context) error {
			// 反映する。
			if argsError := requireArgs(ctx, 1, 1); argsError != nil {
				return argsError
			}
			identifier, resolveError := projectID(ctx)
			if resolveError != nil {
				return resolveError
			}
			return applyIngress(ctx, identifier, ctx.Args[0])
		}},
		{Path: []string{"ingresses", "rm"}, Summary: "Ingress を削除する(その URL は、使えなくなる)", Usage: "<Ingress の ID> --yes", Mutates: true, Destructive: true, Run: func(ctx *cli.Context) error {
			// 確認してから、削除する。
			if argsError := requireArgs(ctx, 1, 1); argsError != nil {
				return argsError
			}
			if confirmError := ctx.Confirm(fmt.Sprintf("Ingress %s を削除します", ctx.Args[0])); confirmError != nil {
				return confirmError
			}
			identifier, resolveError := projectID(ctx)
			if resolveError != nil {
				return resolveError
			}
			if _, fetchError := fetch(ctx, http.MethodDelete, ingressPath(identifier, ctx.Args[0], ""), nil, nil); fetchError != nil {
				return fetchError
			}
			return ctx.Result(object{"ingressId": ctx.Args[0], "deleting": true}, nil)
		}},
		{Path: []string{"publish"}, Summary: "deploy を、インターネットに公開する(Service → Ingress → ルール → 反映を、まとめて行う)", Usage: "<deploy の ID> --port <番号> [--path /] [--project <プロジェクト>]", Mutates: true,
			Description: "次を、順に行って、公開の URL を返します。\n" +
				"  1. Service が無ければ、--port で作り、使えるまで待つ(あれば、それを使う)\n" +
				"  2. Ingress を作る(--ingress で、すでにあるものを使える)\n" +
				"  3. ルール(--path → Service の --port)を、反映して、終わるまで待つ\n" +
				"途中で失敗したら、そこで止まります(作れたものは、残ります)。出力の ingressId と serviceId で、続きをやり直せます。HTTP(S) のアプリだけです。",
			Flags: []cli.Flag{
				{Name: "port", Kind: cli.FlagInt, Description: "アプリが待ち受けているポート(必須)"},
				{Name: "path", Kind: cli.FlagString, Default: "/", Description: "公開するパス"},
				{Name: "ingress", Kind: cli.FlagString, Description: "すでにある Ingress の ID(省略すると、新しく作る)"},
				{Name: "wait-timeout", Kind: cli.FlagDuration, Default: "5m", Description: "各段階で待つ最長の時間"},
			},
			Examples: []string{"launchs publish deploy-… --port 8080 --project my-app --json"},
			Run:      runPublish},
	}
}

// parseRule は、「パス=Service の ID:ポート」の形のルールの指定を読む。
//
// 引数:
//   - spec: 指定(例: /=service-xxxx:8080)。
//
// 戻り値:
//   - ルール({path, serviceId, port})。
//   - 形が違うときの、使い方の間違い。
func parseRule(spec string) (object, error) {
	// パスと、Service とポートに分ける。
	path, target, found := strings.Cut(spec, "=")
	serviceID, portText, hasPort := strings.Cut(target, ":")
	port, portError := strconv.Atoi(portText)
	if !found || !hasPort || !strings.HasPrefix(path, "/") || serviceID == "" || portError != nil {
		return nil, cli.Usagef("ルールは、「パス=Service の ID:ポート」の形で指定してください(例: /=service-…:8080): %s", spec)
	}
	return object{"path": path, "serviceId": serviceID, "port": port}, nil
}

// applyIngress は、Ingress の反映待ちを反映して、(--wait なら)終わるまで待つ。
//
// 引数:
//   - ctx: コマンドの文脈。
//   - projectID: プロジェクトの ID。
//   - ingressID: Ingress の ID。
//
// 戻り値:
//   - 失敗したときのエラー。
func applyIngress(ctx *cli.Context, projectID string, ingressID string) error {
	// 反映を始める。
	if _, fetchError := fetch(ctx, http.MethodPost, ingressPath(projectID, ingressID, "/apply"), nil, nil); fetchError != nil {
		return fetchError
	}
	// --wait なら、終わるまで待って、最後の状態を出す。
	if ctx.Flags.Bool("wait") {
		raw, waitError := waitIngress(ctx, projectID, ingressID, ctx.Flags.Duration("wait-timeout"))
		if waitError != nil {
			return waitError
		}
		return ctx.PrintJSON(raw)
	}
	return ctx.Result(object{"ingressId": ingressID, "applying": true}, func() error {
		_, _ = fmt.Fprintf(ctx.Env.Stdout, "反映を始めました: %s\n", ingressID)
		return nil
	})
}

// runPublish は、publish コマンドの本体。
//
// 引数:
//   - ctx: コマンドの文脈。
//
// 戻り値:
//   - 失敗したときのエラー。
func runPublish(ctx *cli.Context) error {
	// 引数を確かめる。
	if argsError := requireArgs(ctx, 1, 1); argsError != nil {
		return argsError
	}
	port := ctx.Flags.Int("port")
	if port < 1 || port > 65535 {
		return cli.Usagef("--port に、アプリが待ち受けているポート(1〜65535)を指定してください")
	}
	deployID := ctx.Args[0]
	timeout := ctx.Flags.Duration("wait-timeout")
	identifier, resolveError := projectID(ctx)
	if resolveError != nil {
		return resolveError
	}
	// 1. Service が無ければ作る(あれば、そのポートに、使いたいポートがあることを確かめる)。
	serviceRaw, serviceError := fetch(ctx, http.MethodGet, deployPath(deployID, "/service"), nil, nil)
	if serviceError != nil {
		if cli.ClassifyError(serviceError).Code != cli.ExitNotFound {
			return serviceError
		}
		ctx.Info("Service を作ります(ポート %d)…", port)
		if _, createError := fetch(ctx, http.MethodPost, deployPath(deployID, "/service"), nil, object{"ports": []object{{"name": "http", "port": port, "protocol": "tcp"}}}); createError != nil {
			return createError
		}
	}
	serviceRaw, waitError := waitService(ctx, deployID, timeout)
	if waitError != nil {
		return waitError
	}
	var service struct {
		ServiceID string `json:"serviceId"`
		Ports     []struct {
			Port int `json:"port"`
		} `json:"ports"`
	}
	if decodeError := decode(serviceRaw, &service); decodeError != nil {
		return decodeError
	}
	hasPort := false
	for _, servicePort := range service.Ports {
		hasPort = hasPort || servicePort.Port == port
	}
	if !hasPort {
		return cli.Failf(cli.ExitConflict, "conflict", "この deploy の Service には、ポート %d がありません(`launchs api PATCH /deploy/%s/service` で、ポートを足してください)", port, deployID)
	}
	// 2. Ingress を決める(指定がなければ、作る)。
	ingressID := ctx.Flags.String("ingress")
	if ingressID == "" {
		ctx.Info("Ingress を作ります…")
		createdRaw, createError := fetch(ctx, http.MethodPost, ingressPath(identifier, "", ""), nil, nil)
		if createError != nil {
			return createError
		}
		var created struct {
			IngressID string `json:"ingressId"`
		}
		if decodeError := decode(createdRaw, &created); decodeError != nil {
			return decodeError
		}
		ingressID = created.IngressID
	}
	// 3. ルールを保存して、反映し、終わるまで待つ。
	rules := []object{{"path": ctx.Flags.String("path"), "serviceId": service.ServiceID, "port": port}}
	if _, saveError := fetch(ctx, http.MethodPut, ingressPath(identifier, ingressID, ""), nil, object{"rules": rules}); saveError != nil {
		return cli.Failf(cli.ExitFailure, "publish_partial", "ルールを保存できませんでした(Ingress %s と Service %s は、作ってあります): %v", ingressID, service.ServiceID, saveError)
	}
	if _, applyError := fetch(ctx, http.MethodPost, ingressPath(identifier, ingressID, "/apply"), nil, nil); applyError != nil {
		return applyError
	}
	ingressRaw, ingressWaitError := waitIngress(ctx, identifier, ingressID, timeout)
	if ingressWaitError != nil {
		return ingressWaitError
	}
	var ingress struct {
		Host string `json:"host"`
	}
	_ = json.Unmarshal(ingressRaw, &ingress)
	result := object{"deployId": deployID, "serviceId": service.ServiceID, "ingressId": ingressID, "host": ingress.Host, "url": "https://" + ingress.Host + ctx.Flags.String("path")}
	return ctx.Result(result, func() error {
		_, _ = fmt.Fprintf(ctx.Env.Stdout, "公開しました: %s\n", result["url"])
		return nil
	})
}
