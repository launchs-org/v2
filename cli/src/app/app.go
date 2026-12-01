// Package app は、CLI の入口(共通のオプションの読み取り、コマンドの選択、help、エラーの出力)を持つ。
package app

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"launchs/cli/src/cli"
	"launchs/cli/src/commands"
)

// Run は、コマンドラインを実行して、終了コードを返す。
//
// 処理の流れ: 共通のオプションを取り出す → コマンドを選ぶ → help の要求なら、help を出す → そのコマンドのオプションを読む
// → 実行する → 失敗したら、エラーを出して、種類に合った終了コードを返す。
//
// 引数:
//   - args: コマンド名を除いた引数(os.Args[1:])。
//   - env: 入出力、環境変数などの外の世界。
//
// 戻り値:
//   - 終了コード(cli.ExitOK など)。
func Run(args []string, env cli.Env) int {
	// 止める合図(Ctrl+C)で、キャンセルされる context を作る。
	runContext, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return RunContext(runContext, args, env)
}

// RunContext は、Run と同じだが、context を、呼び出し側から渡せる(試験用)。
//
// 引数:
//   - runContext: キャンセルを伝える context。
//   - args: コマンド名を除いた引数。
//   - env: 外の世界。
//
// 戻り値:
//   - 終了コード。
func RunContext(runContext context.Context, args []string, env cli.Env) int {
	// コマンドの一覧を作る(commands と catalog は、一覧そのものを見るので、ここで組み立てる)。
	registry := &Registry{}
	for _, command := range commands.All() {
		registry.Add(command)
	}
	registry.Add(helpCommand(registry), catalogCommand(registry), versionCommand())
	// 共通のオプションを取り出す。
	global, rest, helpRequested, versionRequested, globalError := extractGlobals(args, env.Getenv)
	jsonMode := global.JSON
	if globalError != nil {
		return reportError(env, jsonMode, globalError)
	}
	if versionRequested {
		_, _ = fmt.Fprintln(env.Stdout, env.Version)
		return cli.ExitOK
	}
	// コマンドを選ぶ。
	command, remaining := registry.Resolve(rest)
	if command == nil {
		// 何も指定されなければ、全体の help(成功)。知らないコマンドは、使い方の間違い。
		if len(rest) == 0 || (len(rest) == 1 && helpRequested) {
			printRootHelp(env, registry)
			return cli.ExitOK
		}
		return reportError(env, jsonMode, cli.Usagef("知らないコマンドです: %s(`launchs help` で、一覧を見られます)", strings.Join(leadingWords(rest), " ")))
	}
	// help の要求か、サブコマンドを持つグループなら、help を出す。
	if helpRequested || command.Run == nil {
		printCommandHelp(env, registry, command)
		return cli.ExitOK
	}
	// このコマンドのオプションを読む。
	flags, positionals, parseError := cli.ParseFlags(remaining, command.Flags)
	if parseError != nil {
		return reportError(env, jsonMode, parseError)
	}
	// 実行する。
	ctx := &cli.Context{Env: env, Command: command, Args: positionals, Flags: flags, Global: global, Context: runContext}
	if runError := command.Run(ctx); runError != nil {
		return reportError(env, jsonMode, runError)
	}
	return cli.ExitOK
}

// extractGlobals は、コマンドラインの、どこにあってもよい共通のオプションを、取り出す。
//
// 環境変数(LAUNCHS_JSON、LAUNCHS_URL、LAUNCHS_TOKEN、LAUNCHS_PROJECT、LAUNCHS_CONFIG)を、先に読み、オプションが、上書きする。
// 「--」のあとは、取り出さない(forward のあとに続くコマンドなどのため)。
//
// 引数:
//   - args: コマンドラインの引数。
//   - getenv: 環境変数を読む関数。
//
// 戻り値:
//   - 共通のオプション。
//   - 取り出したあとの、残りの引数。
//   - --help が指定されたか。
//   - --version が指定されたか。
//   - 使い方の間違いのエラー。
func extractGlobals(args []string, getenv func(string) string) (cli.GlobalOptions, []string, bool, bool, error) {
	// 環境変数の値を、既定にする。
	global := cli.GlobalOptions{
		JSON: truthy(getenv("LAUNCHS_JSON")), URL: getenv("LAUNCHS_URL"), Token: getenv("LAUNCHS_TOKEN"),
		Project: getenv("LAUNCHS_PROJECT"), ConfigPath: getenv("LAUNCHS_CONFIG"), Timeout: 60 * time.Second,
	}
	// 定義を引けるようにする。help と version は、ここだけで扱う。
	definitions := append(cli.GlobalFlags(),
		cli.Flag{Name: "help", Short: "h", Kind: cli.FlagBool}, cli.Flag{Name: "version", Kind: cli.FlagBool})
	byName := map[string]cli.Flag{}
	for _, definition := range definitions {
		byName[definition.Name] = definition
		if definition.Short != "" {
			byName["-"+definition.Short] = definition
		}
	}
	var rest []string
	var helpRequested, versionRequested bool
	for index := 0; index < len(args); index++ {
		token := args[index]
		// 「--」のあとは、そのまま残す。
		if token == "--" {
			rest = append(rest, args[index:]...)
			break
		}
		// 共通のオプションかを調べる。
		var definition cli.Flag
		var found bool
		name, inlineValue, hasInline := strings.Cut(token, "=")
		switch {
		case strings.HasPrefix(name, "--"):
			definition, found = byName[strings.TrimPrefix(name, "--")]
		case len(name) == 2 && strings.HasPrefix(name, "-"):
			definition, found = byName[name]
		}
		if !found {
			rest = append(rest, token)
			continue
		}
		// 値を決める。
		value := inlineValue
		if !hasInline {
			if definition.Kind == cli.FlagBool {
				value = "true"
			} else {
				if index+1 >= len(args) {
					return global, nil, false, false, cli.Usagef("オプション --%s には、値が要ります", definition.Name)
				}
				index++
				value = args[index]
			}
		}
		// 値を、共通のオプションに入れる。
		switch definition.Name {
		case "json":
			global.JSON = truthy(value)
		case "yes":
			global.Yes = truthy(value)
		case "quiet":
			global.Quiet = truthy(value)
		case "url":
			global.URL = value
		case "token":
			global.Token = value
		case "config":
			global.ConfigPath = value
		case "project":
			global.Project = value
		case "timeout":
			duration, parseError := time.ParseDuration(value)
			if parseError != nil || duration <= 0 {
				return global, nil, false, false, cli.Usagef("オプション --timeout は、時間(例: 30s、2m)で指定してください(指定された値: %s)", value)
			}
			global.Timeout = duration
		case "help":
			helpRequested = truthy(value)
		case "version":
			versionRequested = truthy(value)
		}
	}
	return global, rest, helpRequested, versionRequested, nil
}

// truthy は、文字列が、真を表すかを返す。
//
// 引数:
//   - value: 文字列(true、1、yes)。
//
// 戻り値:
//   - 真なら true。
func truthy(value string) bool {
	// 大文字小文字を問わず、真の値かを調べる。
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "true", "1", "yes", "on":
		return true
	}
	return false
}

// reportError は、エラーを、標準エラーに出して、終了コードを返す。
//
// 人向けは「エラー: 理由」、JSON のときは、{"error":{"kind","message","exitCode",…}} を出す。
//
// 引数:
//   - env: 外の世界。
//   - jsonMode: JSON で出すか。
//   - err: 出すエラー。
//
// 戻り値:
//   - 終了コード。
func reportError(env cli.Env, jsonMode bool, err error) int {
	// エラーを、終了コードつきにする。
	exitError := cli.ClassifyError(err)
	if jsonMode {
		payload := map[string]any{"error": map[string]any{"kind": exitError.Kind, "message": exitError.Message, "exitCode": exitError.Code}}
		encoded, _ := json.Marshal(payload)
		_, _ = fmt.Fprintln(env.Stderr, string(encoded))
		return exitError.Code
	}
	_, _ = fmt.Fprintf(env.Stderr, "エラー: %s\n", exitError.Message)
	// 種類に合った、次の一手を添える。
	switch exitError.Code {
	case cli.ExitConflict:
		_, _ = fmt.Fprintln(env.Stderr, "(いまの状態に合いません。状態を確かめて、少し待ってから、やり直してください)")
	case cli.ExitAuth:
		_, _ = fmt.Fprintln(env.Stderr, "(トークンの権限と、対象のプロジェクトを確かめてください)")
	}
	return exitError.Code
}

// leadingWords は、引数の先頭の、オプションでない言葉を返す(知らないコマンドの表示用)。
//
// 引数:
//   - args: 引数。
//
// 戻り値:
//   - 先頭から続く、「-」で始まらない言葉。
func leadingWords(args []string) []string {
	// 最初のオプションまでを集める。
	var words []string
	for _, token := range args {
		if strings.HasPrefix(token, "-") {
			break
		}
		words = append(words, token)
	}
	return words
}
