package commands

import (
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"strings"

	"launchs/cli/src/cli"
)

// miscCommands は、その他のコマンド(quota、templates)を返す。
//
// 戻り値:
//   - コマンドの一覧。
func miscCommands() []*cli.Command {
	// 上限の確認と、テンプレート。
	return []*cli.Command{
		{Path: []string{"quota"}, Summary: "自分の上限(クォータ)と、使用量", Description: "作る前に見ると、409(上限超過)を避けられます。", Run: func(ctx *cli.Context) error {
			// 取得して、出す。
			raw, fetchError := fetch(ctx, http.MethodGet, "/quota", nil, nil)
			if fetchError != nil {
				return fetchError
			}
			return ctx.PrintJSON(raw)
		}},
		{Path: []string{"templates", "ls"}, Summary: "テンプレート(よく使う構成)の一覧", Run: listRun(func(*cli.Context) (string, error) { return "/templates", nil },
			[]string{"id", "name", "category", "version"}, []string{"ID", "名前", "分類", "既定の版"})},
		{Path: []string{"templates", "get"}, Summary: "テンプレートの詳細(変数、版)", Usage: "<テンプレートの ID> [--version <版>]",
			Flags: []cli.Flag{{Name: "version", Kind: cli.FlagString, Description: "版(省略すると、既定の版)"}},
			Run: func(ctx *cli.Context) error {
				// 詳細を取って、出す。変数の名前、型、必須、既定値が、入っている。
				if argsError := requireArgs(ctx, 1, 1); argsError != nil {
					return argsError
				}
				query := url.Values{}
				if version := ctx.Flags.String("version"); version != "" {
					query.Set("version", version)
				}
				raw, fetchError := fetch(ctx, http.MethodGet, "/templates/"+url.PathEscape(ctx.Args[0]), query, nil)
				if fetchError != nil {
					return fetchError
				}
				return ctx.PrintJSON(raw)
			}},
		{Path: []string{"templates", "apply"}, Summary: "テンプレートから、まとめて作る", Usage: "<テンプレートの ID> [--set 変数=値]… [--version <版>] [--project <プロジェクト>]", Mutates: true,
			Description: "変数の検査と、クォータの確認をして、受け付けます(1 つでも通らなければ、何も作りません)。実際の作成は非同期で、順に行われます。途中で失敗したら、そこで止まり、作れたものは残ります。\n" +
				"応答の values に、自動生成された値(パスワードなど)が、平文で入ります。**AI は、その値を、会話に出さないでください**(利用者が、必要なときに、画面で確かめます)。",
			Flags: []cli.Flag{
				{Name: "set", Kind: cli.FlagString, Repeatable: true, Description: "変数の値(名前=値)。何度でも指定できる。省略した変数は、既定値か、自動生成"},
				{Name: "version", Kind: cli.FlagString, Description: "版(省略すると、既定の版)"},
			},
			Examples: []string{"launchs templates apply postgres --set database=app --set storage=2048 --project my-app --json"},
			Run: func(ctx *cli.Context) error {
				// 変数を読んで、適用を受け付けてもらう。
				if argsError := requireArgs(ctx, 1, 1); argsError != nil {
					return argsError
				}
				values := map[string]string{}
				for _, assignment := range ctx.Flags.Strings("set") {
					name, value, found := strings.Cut(assignment, "=")
					if !found || name == "" {
						return cli.Usagef("--set は「変数=値」の形で指定してください: %s", assignment)
					}
					values[name] = value
				}
				identifier, resolveError := projectID(ctx)
				if resolveError != nil {
					return resolveError
				}
				body := object{"values": values}
				if version := ctx.Flags.String("version"); version != "" {
					body["version"] = version
				}
				raw, fetchError := fetch(ctx, http.MethodPost, "/projects/"+url.PathEscape(identifier)+"/templates/"+url.PathEscape(ctx.Args[0])+"/apply", nil, body)
				if fetchError != nil {
					return fetchError
				}
				return ctx.PrintJSON(raw)
			}},
		{Path: []string{"templates", "status"}, Summary: "テンプレートの適用の、進み具合", Usage: "<適用の ID(applyId)> [--project <プロジェクト>]", Run: func(ctx *cli.Context) error {
			// 進み具合を取って、出す。
			if argsError := requireArgs(ctx, 1, 1); argsError != nil {
				return argsError
			}
			identifier, resolveError := projectID(ctx)
			if resolveError != nil {
				return resolveError
			}
			raw, fetchError := fetch(ctx, http.MethodGet, "/projects/"+url.PathEscape(identifier)+"/template-applies/"+url.PathEscape(ctx.Args[0]), nil, nil)
			if fetchError != nil {
				return fetchError
			}
			return ctx.PrintJSON(raw)
		}},
	}
}

// apiCommands は、汎用の API 呼び出し(api)を返す。専用のコマンドが無い操作は、これで、全ての API に届く。
//
// 戻り値:
//   - コマンドの一覧。
func apiCommands() []*cli.Command {
	// 汎用の呼び出し。
	return []*cli.Command{{
		Path: []string{"api"}, Summary: "任意の API を呼ぶ(専用のコマンドが無い操作は、これで行う)", Usage: "<METHOD> <パス> [--data <JSON か @ファイル か ->] [--query k=v]… [--paginate]", Mutates: true,
		Description: "パスは、/api/v1 を省ける(例: /projects)。/api/、/auth/、/hooks/ で始まるものは、そのまま。--data は、JSON の文字列、@ファイル名、「-」(標準入力)。\n" +
			"GET 以外は、状態を変えることがあります(DELETE は、元に戻せません。AI は、実行の前に、利用者に確認してください)。仕様は `launchs guide api` と、docs/api.md。\n" +
			"失敗したときは、サーバーのエラーを、終了コードに変えて返します(--json のときは、標準エラーに JSON)。",
		Flags: []cli.Flag{
			{Name: "data", Short: "d", Kind: cli.FlagString, Description: "送る JSON(文字列、@ファイル名、または「-」で標準入力)"},
			{Name: "query", Kind: cli.FlagString, Repeatable: true, Description: "クエリ(k=v)。何度でも指定できる"},
			{Name: "paginate", Kind: cli.FlagBool, Description: "一覧(GET)を、最後のページまで集めて、配列で出す"},
		},
		Examples: []string{"launchs api GET /projects", "launchs api PUT /deploy/deploy-…/tags -d '{\"tags\":[\"web\",\"prod\"]}'", "launchs api GET /projects/project-…/deploys --paginate"},
		Run:      runAPI,
	}}
}

// runAPI は、api コマンドの本体。
//
// 引数:
//   - ctx: コマンドの文脈。
//
// 戻り値:
//   - 失敗したときのエラー。
func runAPI(ctx *cli.Context) error {
	// メソッドを確かめる。
	if argsError := requireArgs(ctx, 2, 2); argsError != nil {
		return argsError
	}
	method := strings.ToUpper(ctx.Args[0])
	switch method {
	case http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
	default:
		return cli.Usagef("METHOD は、GET、POST、PUT、PATCH、DELETE のどれかです: %s", ctx.Args[0])
	}
	// クエリを読む。
	query := url.Values{}
	for _, assignment := range ctx.Flags.Strings("query") {
		name, value, found := strings.Cut(assignment, "=")
		if !found || name == "" {
			return cli.Usagef("--query は「k=v」の形で指定してください: %s", assignment)
		}
		query.Add(name, value)
	}
	// 送る内容を決める(JSON として正しいことを、先に確かめる)。
	var body any
	if source := ctx.Flags.String("data"); source != "" {
		data, readError := readData(ctx, source)
		if readError != nil {
			return readError
		}
		if !json.Valid(data) {
			return cli.Usagef("--data が、正しい JSON ではありません")
		}
		body = json.RawMessage(data)
	}
	// 一覧を集めるときと、1 回呼ぶときで分ける。
	if ctx.Flags.Bool("paginate") {
		if method != http.MethodGet {
			return cli.Usagef("--paginate は、GET のときだけ使えます")
		}
		apiClient, clientError := ctx.Client()
		if clientError != nil {
			return clientError
		}
		items, listError := apiClient.ListAll(ctx.Context, ctx.Args[1], query)
		if listError != nil {
			return listError
		}
		if items == nil {
			items = []json.RawMessage{}
		}
		return ctx.PrintJSON(items)
	}
	raw, fetchError := fetch(ctx, method, ctx.Args[1], query, body)
	if fetchError != nil {
		return fetchError
	}
	// 応答が空なら、空のオブジェクトを出す。
	return ctx.PrintJSON(rawOrEmpty(raw))
}

// readData は、--data の指定から、送る内容を読む。
//
// 引数:
//   - ctx: コマンドの文脈。
//   - source: JSON の文字列、@ファイル名、または「-」。
//
// 戻り値:
//   - 読んだ内容。
//   - 読めなかったときのエラー。
func readData(ctx *cli.Context, source string) ([]byte, error) {
	// 指定の形で、読み分ける。
	switch {
	case source == "-":
		buffer := make([]byte, 0, 4096)
		chunk := make([]byte, 4096)
		for {
			count, readError := ctx.Env.Stdin.Read(chunk)
			buffer = append(buffer, chunk[:count]...)
			if readError != nil || len(buffer) > 8<<20 {
				break
			}
		}
		return buffer, nil
	case strings.HasPrefix(source, "@"):
		data, readError := os.ReadFile(strings.TrimPrefix(source, "@"))
		if readError != nil {
			return nil, cli.Usagef("ファイルを読めません: %s(%v)", source, readError)
		}
		return data, nil
	default:
		return []byte(source), nil
	}
}
