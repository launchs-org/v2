package commands

import (
	"fmt"
	"net/http"
	"os"
	"regexp"
	"sort"
	"strings"

	"launchs/cli/src/cli"
	"launchs/cli/src/dotenv"
)

// envKeyPattern は、環境変数の名前として使える形。
var envKeyPattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_.-]*$`)

// deployConfig は、deploy の起動設定(いまの値と、反映待ちの値)。
type deployConfig struct {
	Env            map[string]string `json:"env"`
	PendingEnv     map[string]string `json:"pending_env"`
	Command        *string           `json:"command"`
	PendingCommand *string           `json:"pending_command"`
	Args           []string          `json:"args"`
	PendingArgs    []string          `json:"pending_args"`
}

// hasPending は、反映待ちの変更があるかを返す(画面と同じ判定)。
//
// 戻り値:
//   - 環境変数、コマンド、引数の、どれかに反映待ちがあれば true。
func (config deployConfig) hasPending() bool {
	// どれかが null でなければ、反映待ちがある。
	return config.PendingEnv != nil || config.PendingCommand != nil || config.PendingArgs != nil
}

// editable は、編集の元になる値(反映待ちがあれば、それ。無ければ、いまの値)を返す。
//
// 戻り値:
//   - 環境変数、コマンド、引数。
func (config deployConfig) editable() (map[string]string, *string, []string) {
	// 反映待ちがあれば、その全体を元にする(3 つは、まとめて置き換えられるため)。
	if config.hasPending() {
		env := config.PendingEnv
		if env == nil {
			env = config.Env
		}
		return env, config.PendingCommand, config.PendingArgs
	}
	return config.Env, config.Command, config.Args
}

// loadConfig は、deploy の起動設定を取る。
//
// 引数:
//   - ctx: コマンドの文脈。
//   - deployID: deploy の ID。
//
// 戻り値:
//   - 起動設定。
//   - 失敗したときのエラー。
func loadConfig(ctx *cli.Context, deployID string) (deployConfig, error) {
	// 詳細を取って、config の部分を読む。
	raw, fetchError := fetch(ctx, http.MethodGet, deployPath(deployID, ""), nil, nil)
	if fetchError != nil {
		return deployConfig{}, fetchError
	}
	var detail struct {
		Config deployConfig `json:"config"`
	}
	if decodeError := decode(raw, &detail); decodeError != nil {
		return deployConfig{}, decodeError
	}
	if detail.Config.Env == nil {
		detail.Config.Env = map[string]string{}
	}
	return detail.Config, nil
}

// saveEnv は、環境変数を、反映待ちとして保存する(コマンドと引数は、元のまま)。--apply があれば、続けて反映する。
//
// 引数:
//   - ctx: コマンドの文脈。
//   - deployID: deploy の ID。
//   - env: 保存する環境変数(全件)。
//   - command: コマンド(元のまま)。
//   - args: 引数(元のまま)。
//   - message: 人向けの 1 行。
//
// 戻り値:
//   - 失敗したときのエラー。
func saveEnv(ctx *cli.Context, deployID string, env map[string]string, command *string, args []string, message string) error {
	// 反映待ちとして保存する。
	if _, fetchError := fetch(ctx, http.MethodPut, deployPath(deployID, "/config"), nil, object{"env": env, "command": command, "args": args}); fetchError != nil {
		return fetchError
	}
	// --apply か --wait なら、続けて反映する。
	if ctx.Flags.Bool("apply") || ctx.Flags.Bool("wait") {
		if _, fetchError := fetch(ctx, http.MethodPost, deployPath(deployID, "/config/apply"), nil, nil); fetchError != nil {
			return fetchError
		}
		return finishWait(ctx, deployID, object{"deployId": deployID, "env": env, "applied": true}, message+"(反映を始めました)")
	}
	return ctx.Result(object{"deployId": deployID, "env": env, "applied": false}, func() error {
		_, _ = fmt.Fprintf(ctx.Env.Stdout, "%s(まだ反映していません。`launchs deploys apply %s` で反映します)\n", message, deployID)
		return nil
	})
}

// envCommands は、環境変数に関するコマンドを返す。
//
// 戻り値:
//   - コマンドの一覧。
func envCommands() []*cli.Command {
	// 一覧、設定、削除。
	applyFlags := append([]cli.Flag{{Name: "apply", Kind: cli.FlagBool, Description: "保存したあと、続けて反映する(Pod が作り直される)"}}, waitFlags()...)
	return []*cli.Command{
		{Path: []string{"deploys", "env", "ls"}, Summary: "環境変数の一覧(反映待ちがあれば、それを優先して出す)", Usage: "<deploy の ID>",
			Description: "値は、そのまま出ます(秘密が入っていることがあります。AI は、会話に、値をそのまま貼らないでください)。--mask で、値を伏せられます。",
			Flags:       []cli.Flag{{Name: "mask", Kind: cli.FlagBool, Description: "値を、*** で伏せる"}},
			Run: func(ctx *cli.Context) error {
				// 起動設定を取って、環境変数を出す。
				if argsError := requireArgs(ctx, 1, 1); argsError != nil {
					return argsError
				}
				config, loadError := loadConfig(ctx, ctx.Args[0])
				if loadError != nil {
					return loadError
				}
				env, _, _ := config.editable()
				shown := env
				if ctx.Flags.Bool("mask") {
					shown = map[string]string{}
					for key := range env {
						shown[key] = "***"
					}
				}
				return ctx.Result(object{"deployId": ctx.Args[0], "env": shown, "pending": config.hasPending()}, func() error {
					keys := make([]string, 0, len(shown))
					for key := range shown {
						keys = append(keys, key)
					}
					sort.Strings(keys)
					for _, key := range keys {
						_, _ = fmt.Fprintf(ctx.Env.Stdout, "%s=%s\n", key, shown[key])
					}
					return nil
				})
			}},
		{Path: []string{"deploys", "env", "set"}, Summary: "環境変数を足す・変える(.env ファイルも読める)", Usage: "<deploy の ID> [KEY=VALUE…] [--file .env]", Mutates: true,
			Description: "いまの環境変数に、指定した分を足して(同じキーは上書き)、反映待ちとして保存します。ファイルに無い、いまの変数は、消えません。--apply で、続けて反映します(Pod が作り直されます)。\n" +
				".env の書き方は、画面の読み込みと同じです(docs/env-file.md)。`${VAR}` の展開はしません。秘密は、コマンドラインに書くと、履歴に残ります。--file か、環境変数経由で渡してください。",
			Flags:    append([]cli.Flag{{Name: "file", Short: "f", Kind: cli.FlagString, Repeatable: true, Description: ".env ファイルのパス(「-」で標準入力)"}}, applyFlags...),
			Examples: []string{"launchs deploys env set deploy-… PORT=8080 MODE=production --apply --wait --json", "launchs deploys env set deploy-… --file .env.production --apply"},
			Run: func(ctx *cli.Context) error {
				// 指定された組を集める(KEY=VALUE と、.env ファイル)。
				if argsError := requireArgs(ctx, 1, -1); argsError != nil {
					return argsError
				}
				var pairs []dotenv.Pair
				for _, argument := range ctx.Args[1:] {
					key, value, found := strings.Cut(argument, "=")
					if !found || !envKeyPattern.MatchString(key) {
						return cli.Usagef("「KEY=VALUE」の形で指定してください(キーは、英字か _ で始まり、英数字と _ . - だけ): %s", argument)
					}
					pairs = append(pairs, dotenv.Pair{Key: key, Value: value})
				}
				for _, path := range ctx.Flags.Strings("file") {
					parsed, readError := readDotenv(ctx, path)
					if readError != nil {
						return readError
					}
					for _, problem := range parsed.Problems {
						ctx.Info("%s: %s", path, problem)
					}
					pairs = append(pairs, parsed.Pairs...)
				}
				if len(pairs) == 0 {
					return cli.Usagef("足す環境変数がありません(KEY=VALUE か --file を指定してください)")
				}
				// いまの設定に混ぜて、保存する。
				config, loadError := loadConfig(ctx, ctx.Args[0])
				if loadError != nil {
					return loadError
				}
				current, command, args := config.editable()
				merged := map[string]string{}
				for key, value := range current {
					merged[key] = value
				}
				for _, pair := range pairs {
					merged[pair.Key] = pair.Value
				}
				return saveEnv(ctx, ctx.Args[0], merged, command, args, fmt.Sprintf("環境変数を %d 件、設定しました", len(pairs)))
			}},
		{Path: []string{"deploys", "env", "unset"}, Summary: "環境変数を消す", Usage: "<deploy の ID> <KEY>…", Mutates: true, Flags: applyFlags,
			Run: func(ctx *cli.Context) error {
				// 指定したキーを、取り除く。
				if argsError := requireArgs(ctx, 2, -1); argsError != nil {
					return argsError
				}
				config, loadError := loadConfig(ctx, ctx.Args[0])
				if loadError != nil {
					return loadError
				}
				current, command, args := config.editable()
				merged := map[string]string{}
				for key, value := range current {
					merged[key] = value
				}
				removed := 0
				for _, key := range ctx.Args[1:] {
					if _, exists := merged[key]; exists {
						delete(merged, key)
						removed++
					}
				}
				if removed == 0 {
					return cli.Failf(cli.ExitNotFound, "not_found", "指定したキーは、環境変数にありません")
				}
				return saveEnv(ctx, ctx.Args[0], merged, command, args, fmt.Sprintf("環境変数を %d 件、消しました", removed))
			}},
	}
}

// readDotenv は、.env ファイルを読んで、組にする(「-」は、標準入力)。
//
// 引数:
//   - ctx: コマンドの文脈。
//   - path: ファイルのパス。
//
// 戻り値:
//   - 読み取りの結果。
//   - 読めなかったときのエラー。
func readDotenv(ctx *cli.Context, path string) (dotenv.Result, error) {
	// ファイルか、標準入力から、全部読む(256 KiB まで)。
	const limit = 256 * 1024
	var data []byte
	if path == "-" {
		buffer := make([]byte, limit+1)
		count := 0
		for count < len(buffer) {
			read, readError := ctx.Env.Stdin.Read(buffer[count:])
			count += read
			if readError != nil {
				break
			}
		}
		data = buffer[:count]
	} else {
		info, statError := os.Stat(path)
		if statError != nil {
			return dotenv.Result{}, cli.Usagef("ファイルを読めません: %s(%v)", path, statError)
		}
		if info.Size() > limit {
			return dotenv.Result{}, cli.Usagef("ファイルが大きすぎます(256 KB まで): %s", path)
		}
		var readError error
		if data, readError = os.ReadFile(path); readError != nil {
			return dotenv.Result{}, cli.Usagef("ファイルを読めません: %s(%v)", path, readError)
		}
	}
	if len(data) > limit {
		return dotenv.Result{}, cli.Usagef("入力が大きすぎます(256 KB まで)")
	}
	result := dotenv.Parse(string(data))
	if len(result.Pairs) == 0 {
		return result, cli.Usagef("読み込める環境変数が、ありませんでした: %s", path)
	}
	return result, nil
}
