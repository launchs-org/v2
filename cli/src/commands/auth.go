package commands

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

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
			Description: "launchs の URL(例: https://www.shconn.org。https:// は省けます)と、API トークン(lkt_…)を保存します。端末で実行して、URL やトークンを省くと、聞かれます(トークンは、貼り付けても、画面に表示されません。ヘッドレスのサーバーでも、使えます)。トークンは、表示される承認のリンク(<URL>/cli-login)で「許可する」を押すか、画面の「アカウント設定 → API トークン」で発行します(権限は、必要なものだけに。AI に渡すものは、プロジェクトを絞って、期限を短く)。\n" +
				"保存せずに使うなら、環境変数 LAUNCHS_URL と LAUNCHS_TOKEN を設定します(AI やスクリプトには、こちらを勧めます)。保存した設定は、本人だけが読めるファイル(権限 0600)に入ります。",
			Usage: "[<URL>] [--url <URL>] [--token <トークン> | --token-stdin]",
			Flags: []cli.Flag{
				{Name: "token-stdin", Kind: cli.FlagBool, Description: "トークンを、標準入力から読む(コマンドラインに書かないので、履歴に残らない)"},
				{Name: "no-verify", Kind: cli.FlagBool, Description: "保存する前の、接続の確認を省く"},
			},
			Examples: []string{
				"launchs login https://www.shconn.org            # トークンは、そのあと、画面に表示されずに聞かれます(貼り付け)",
				"launchs login --url https://launchs.example.com --token-stdin < token.txt",
				"LAUNCHS_URL=https://launchs.example.com LAUNCHS_TOKEN=lkt_… launchs whoami",
			},
			Run: func(ctx *cli.Context) error {
				// 接続先を決める(--url、環境変数 LAUNCHS_URL、最初の位置引数の順)。
				rawURL := ctx.Global.URL
				if rawURL == "" && len(ctx.Args) > 0 {
					rawURL = ctx.Args[0]
				}
				token := ctx.Global.Token
				if ctx.Flags.Bool("token-stdin") {
					var readError error
					if token, readError = readTokenFromStdin(ctx.Env.Stdin); readError != nil {
						return readError
					}
				}
				// 端末で人が打っているときだけ、足りないものを聞く(AI やスクリプトは、止まらずに、使い方のエラーになる)。
				terminal, interactive := terminalFile(ctx.Env.Stdin)
				if rawURL == "" && interactive {
					var promptError error
					if rawURL, promptError = promptLine(ctx, "接続先の URL(例: https://www.shconn.org): "); promptError != nil {
						return promptError
					}
				}
				baseURL, urlError := normalizeBaseURL(rawURL)
				if urlError != nil {
					return urlError
				}
				if token == "" && interactive {
					// トークンの取り方として、承認ページのリンクを先に見せる(開いて「許可」を押すと、トークンをコピーできる)。
					_, _ = fmt.Fprintf(ctx.Env.Stderr, "次のリンクをブラウザーで開き、「許可する」を押して、表示されたトークンをコピーしてください:\n  %s/cli-login\n\n", baseURL)
					var promptError error
					if token, promptError = promptSecret(ctx, "トークン(lkt_…。貼り付けても、画面には表示されません): ", terminal); promptError != nil {
						return promptError
					}
				}
				if token == "" {
					return cli.Usagef("トークンを指定してください(--token-stdin、環境変数 LAUNCHS_TOKEN、または、端末での入力)")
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
				result := object{"url": baseURL, "tokenKind": kind, "tokenSource": source, "ok": true}
				// API トークンなら、権限(scope)、対象、期限を、トークンの中身から読む(署名の確かめは、サーバーがする)。
				info, hasInfo := apiTokenInfo(token)
				if hasInfo {
					result["scope"], result["deploys"], result["projects"] = info.Scope, info.Deploys, info.Projects
					if info.ExpiresAt != "" {
						result["expiresAt"] = info.ExpiresAt
					}
					result["canForward"] = containsString(info.Scope, "shell")
				}
				return ctx.Result(result, func() error {
					_, _ = fmt.Fprintf(ctx.Env.Stdout, "接続先: %s\nトークン: %s(出どころ: %s)\n状態: 使えます\n", baseURL, kind, source)
					if hasInfo {
						_, _ = fmt.Fprintf(ctx.Env.Stdout, "権限(scope): %s\n", strings.Join(info.Scope, "、"))
						_, _ = fmt.Fprintf(ctx.Env.Stdout, "対象: deploy=%s / プロジェクト=%s\n", describeLimit(info.Deploys), describeLimit(info.Projects))
						if info.ExpiresAt != "" {
							_, _ = fmt.Fprintf(ctx.Env.Stdout, "期限: %s\n", info.ExpiresAt)
						}
						if !containsString(info.Scope, "shell") {
							_, _ = fmt.Fprintln(ctx.Env.Stdout, "forward(DB への接続): できません(scope「shell」= 画面の「Pod への接続」のトークンが要ります)")
						}
					}
					return nil
				})
			},
		},
	}
}

// tokenInfo は、API トークンの中に入っている、権限などの情報。
type tokenInfo struct {
	// Scope は、許される操作(read、write、deploy:image、shell)。
	Scope []string `json:"scope"`

	// Deploys は、対象の deploy の絞り込み(空なら、絞っていない)。
	Deploys []string `json:"deploys"`

	// Projects は、対象のプロジェクトの絞り込み(空なら、絞っていない)。
	Projects []string `json:"projects"`

	// ExpiresAt は、期限(JST の ISO 8601。無期限なら空)。
	ExpiresAt string `json:"-"`
}

// apiTokenInfo は、API トークン(lkt_ の JWT)の中身を、署名を確かめずに、読む。
// 表示のためだけに使う。権限の判定は、サーバーが行う(トークンの偽造は、ここでは見破らない)。
//
// 引数:
//   - token: トークンの文字列。
//
// 戻り値:
//   - 読めた中身。
//   - API トークンでない、または、読めなければ false。
func apiTokenInfo(token string) (tokenInfo, bool) {
	// 接頭辞を外して、JWT の 3 つの部分の、真ん中(claims)を読む。
	raw, hasPrefix := strings.CutPrefix(token, "lkt_")
	if !hasPrefix {
		return tokenInfo{}, false
	}
	parts := strings.Split(raw, ".")
	if len(parts) != 3 {
		return tokenInfo{}, false
	}
	payload, decodeError := base64.RawURLEncoding.DecodeString(parts[1])
	if decodeError != nil {
		return tokenInfo{}, false
	}
	var claims struct {
		tokenInfo
		Expires int64 `json:"exp"`
	}
	if json.Unmarshal(payload, &claims) != nil {
		return tokenInfo{}, false
	}
	info := claims.tokenInfo
	if info.Scope == nil {
		info.Scope = []string{}
	}
	// 期限は、日本時間で見せる。
	if claims.Expires > 0 {
		info.ExpiresAt = time.Unix(claims.Expires, 0).In(time.FixedZone("JST", 9*60*60)).Format(time.RFC3339)
	}
	return info, true
}

// containsString は、一覧に、その文字列があるかを返す。
func containsString(values []string, wanted string) bool {
	// 1 つずつ比べる。
	for _, value := range values {
		if value == wanted {
			return true
		}
	}
	return false
}

// describeLimit は、対象の絞り込みを、人が読む文にする(空なら「すべて」)。
func describeLimit(values []string) string {
	// 空は、絞っていない。
	if len(values) == 0 {
		return "すべて"
	}
	return strings.Join(values, "、")
}
