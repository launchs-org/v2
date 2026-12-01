package commands

import (
	"fmt"
	"net/http"
	"strings"

	"launchs/cli/src/cli"
	"launchs/cli/src/config"
)

// authCommands は、ログインに関するコマンド(login、logout、whoami)を返す。
//
// 戻り値:
//   - コマンドの一覧。
func authCommands() []*cli.Command {
	// 3 つのコマンドを返す。
	return []*cli.Command{
		{
			Path: []string{"login"}, Summary: "接続先とトークンを、設定ファイルに保存する", Mutates: false,
			Description: "launchs の URL と、API トークン(lkt_…)を保存します。トークンは、画面の「アカウント設定 → API トークン」で発行します(権限は、必要なものだけに。AI に渡すものは、プロジェクトを絞って、期限を短く)。\n" +
				"保存せずに使うなら、環境変数 LAUNCHS_URL と LAUNCHS_TOKEN を設定します(AI やスクリプトには、こちらを勧めます)。保存した設定は、本人だけが読めるファイル(権限 0600)に入ります。",
			Usage: "--url <URL> [--token <トークン> | --token-stdin]",
			Flags: []cli.Flag{
				{Name: "token-stdin", Kind: cli.FlagBool, Description: "トークンを、標準入力から読む(コマンドラインに書かないので、履歴に残らない)"},
				{Name: "no-verify", Kind: cli.FlagBool, Description: "保存する前の、接続の確認を省く"},
			},
			Examples: []string{"launchs login --url https://launchs.example.com --token-stdin < token.txt", "LAUNCHS_URL=https://launchs.example.com LAUNCHS_TOKEN=lkt_… launchs whoami"},
			Run: func(ctx *cli.Context) error {
				// URL とトークンを決める(トークンは、標準入力からも読める)。
				baseURL := strings.TrimRight(ctx.Global.URL, "/")
				token := ctx.Global.Token
				if ctx.Flags.Bool("token-stdin") {
					data := make([]byte, 4096)
					count, _ := ctx.Env.Stdin.Read(data)
					token = strings.TrimSpace(string(data[:count]))
				}
				if baseURL == "" || token == "" {
					return cli.Usagef("--url と、トークン(--token か --token-stdin)を指定してください")
				}
				if !strings.HasPrefix(baseURL, "http://") && !strings.HasPrefix(baseURL, "https://") {
					return cli.Usagef("--url は、http:// か https:// で始めてください")
				}
				// 保存する前に、つながること(と、トークンが使えること)を確かめる。
				ctx.Global.URL, ctx.Global.Token = baseURL, token
				if !ctx.Flags.Bool("no-verify") {
					if _, verifyError := fetch(ctx, http.MethodGet, "/projects", map[string][]string{"limit": {"1"}}, nil); verifyError != nil {
						return verifyError
					}
				}
				// 既存の設定の、既定のプロジェクトは、残す。
				existing, configError := ctx.Config()
				if configError != nil {
					return configError
				}
				existing.URL, existing.Token = baseURL, token
				if saveError := config.Save(ctx.ConfigPath(), existing); saveError != nil {
					return cli.Failf(cli.ExitFailure, "config", "%v", saveError)
				}
				return ctx.Result(object{"url": baseURL, "saved": true, "configPath": ctx.ConfigPath()}, func() error {
					_, _ = fmt.Fprintf(ctx.Env.Stdout, "保存しました: %s(設定ファイル: %s)\n", baseURL, ctx.ConfigPath())
					return nil
				})
			},
		},
		{
			Path: []string{"logout"}, Summary: "保存した接続先とトークンを、設定ファイルから消す", Mutates: false,
			Description: "ローカルの設定ファイルを消します。サーバー側のトークンは、失効しません(失効は、画面の「アカウント設定 → API トークン」で)。",
			Run: func(ctx *cli.Context) error {
				// 設定ファイルを消す。
				if removeError := config.Remove(ctx.ConfigPath()); removeError != nil {
					return cli.Failf(cli.ExitFailure, "config", "設定ファイルを消せませんでした: %v", removeError)
				}
				return ctx.Result(object{"loggedOut": true}, func() error {
					_, _ = fmt.Fprintln(ctx.Env.Stdout, "設定ファイルを消しました")
					return nil
				})
			},
		},
		{
			Path: []string{"whoami"}, Summary: "接続先と、トークンの種類を確かめる(実際に、つながるかも試す)",
			Description: "いまの接続先、トークンの出どころ(--token、環境変数、設定ファイル)、種類(API トークンかどうか)を表示し、API を 1 回呼んで、使えることを確かめます。トークンそのものは、表示しません。",
			Run: func(ctx *cli.Context) error {
				// 設定を読んで、出どころを調べる。
				file, configError := ctx.Config()
				if configError != nil {
					return configError
				}
				source := "設定ファイル"
				token := file.Token
				baseURL := file.URL
				if ctx.Global.Token != "" {
					token, source = ctx.Global.Token, "--token か環境変数 LAUNCHS_TOKEN"
				}
				if ctx.Global.URL != "" {
					baseURL = ctx.Global.URL
				}
				// 実際に呼んで、使えることを確かめる。
				if _, verifyError := fetch(ctx, http.MethodGet, "/projects", map[string][]string{"limit": {"1"}}, nil); verifyError != nil {
					return verifyError
				}
				kind := "ログインのトークン"
				if strings.HasPrefix(token, "lkt_") {
					kind = "API トークン"
				}
				return ctx.Result(object{"url": baseURL, "tokenKind": kind, "tokenSource": source, "ok": true}, func() error {
					_, _ = fmt.Fprintf(ctx.Env.Stdout, "接続先: %s\nトークン: %s(出どころ: %s)\n状態: 使えます\n", baseURL, kind, source)
					return nil
				})
			},
		},
	}
}
