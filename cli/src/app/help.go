package app

import (
	"fmt"
	"strings"

	"launchs/cli/src/cli"
)

// printRootHelp は、全体の help(コマンドの一覧と、共通のオプション)を出す。
//
// 引数:
//   - env: 外の世界。
//   - registry: コマンドの一覧。
func printRootHelp(env cli.Env, registry *Registry) {
	// 使い方と、コマンドの一覧。
	out := env.Stdout
	_, _ = fmt.Fprintln(out, "launchs — launchs(アプリを動かすサービス)を、コマンドラインから操作する CLI")
	_, _ = fmt.Fprintln(out, "")
	_, _ = fmt.Fprintln(out, "使い方: launchs [共通のオプション] <コマンド> [引数] [オプション]")
	_, _ = fmt.Fprintln(out, "")
	_, _ = fmt.Fprintln(out, "AI(Claude など)が使うとき: まず `launchs guide` を読み、結果は `--json` で受け取ってください。")
	_, _ = fmt.Fprintln(out, "機械が読めるコマンドの一覧: `launchs commands --json`")
	_, _ = fmt.Fprintln(out, "")
	_, _ = fmt.Fprintln(out, "コマンド:")
	for _, command := range registry.Children(nil) {
		_, _ = fmt.Fprintf(out, "  %-14s %s\n", command.Name(), command.Summary)
	}
	_, _ = fmt.Fprintln(out, "")
	printFlags(out, "共通のオプション", append(cli.GlobalFlags(), cli.Flag{Name: "help", Short: "h", Kind: cli.FlagBool, Description: "help を出す"}, cli.Flag{Name: "version", Kind: cli.FlagBool, Description: "版を出す"}))
	_, _ = fmt.Fprintln(out, "インフラに慣れていない方へ: 最初は、`launchs skills install` で、AI(Claude Code)に、デプロイと運用を任せられます。")
	_, _ = fmt.Fprintln(out, "")
	_, _ = fmt.Fprintln(out, "ドキュメント:")
	for _, link := range rootDocs {
		_, _ = fmt.Fprintf(out, "  %s\n    %s\n", link.Title, link.URL)
	}
	_, _ = fmt.Fprintln(out, "")
	_, _ = fmt.Fprintln(out, "終了コード: 0 成功 / 1 失敗 / 2 使い方の間違い / 3 認証・権限 / 4 対象が無い / 5 状態に合わない / 6 つながらない / 7 待ちの失敗・時間切れ / 8 入力が不正")
}

// printCommandHelp は、コマンド 1 つの help を出す。グループなら、サブコマンドの一覧を出す。
//
// 引数:
//   - env: 外の世界。
//   - registry: コマンドの一覧。
//   - command: help を出すコマンド。
func printCommandHelp(env cli.Env, registry *Registry, command *cli.Command) {
	// 名前と説明。
	out := env.Stdout
	_, _ = fmt.Fprintf(out, "launchs %s — %s\n", command.Name(), command.Summary)
	if command.Description != "" {
		_, _ = fmt.Fprintf(out, "\n%s\n", command.Description)
	}
	// グループなら、サブコマンドの一覧。
	if command.Run == nil {
		_, _ = fmt.Fprintln(out, "\nサブコマンド:")
		for _, child := range registry.Children(command.Path) {
			_, _ = fmt.Fprintf(out, "  %-24s %s\n", child.Name(), child.Summary)
		}
		_, _ = fmt.Fprintln(out, "\nくわしいドキュメント:")
		for _, link := range docsFor(command.Path) {
			_, _ = fmt.Fprintf(out, "  %s\n    %s\n", link.Title, link.URL)
		}
		return
	}
	// 使い方、オプション、例。
	_, _ = fmt.Fprintf(out, "\n使い方: launchs %s %s\n", command.Name(), command.Usage)
	if command.Destructive {
		_, _ = fmt.Fprintln(out, "\n注意: 元に戻せない操作です。実行には --yes が要ります(AI は、実行の前に、利用者に確認してください)。")
	}
	if len(command.Flags) > 0 {
		_, _ = fmt.Fprintln(out, "")
		printFlags(out, "オプション", command.Flags)
	}
	if len(command.Examples) > 0 {
		_, _ = fmt.Fprintln(out, "\n例:")
		for _, example := range command.Examples {
			_, _ = fmt.Fprintf(out, "  %s\n", example)
		}
	}
	_, _ = fmt.Fprintln(out, "\nくわしいドキュメント:")
	for _, link := range docsFor(command.Path) {
		_, _ = fmt.Fprintf(out, "  %s\n    %s\n", link.Title, link.URL)
	}
	_, _ = fmt.Fprintln(out, "\n共通のオプション(--json、--yes、--project など)は、`launchs help` を見てください。")
}

// printFlags は、オプションの一覧を出す。
//
// 引数:
//   - out: 出力先。
//   - title: 見出し。
//   - flags: オプション。
func printFlags(out interface{ Write([]byte) (int, error) }, title string, flags []cli.Flag) {
	// 見出しと、1 行ずつの説明。
	_, _ = fmt.Fprintf(out, "%s:\n", title)
	for _, flag := range flags {
		label := "--" + flag.Name
		if flag.Short != "" {
			label = "-" + flag.Short + ", " + label
		}
		if flag.Kind != cli.FlagBool {
			label += " <" + string(flag.Kind) + ">"
		}
		description := flag.Description
		if flag.Default != "" {
			description += "(既定: " + flag.Default + ")"
		}
		if flag.Repeatable {
			description += "(何度でも指定できる)"
		}
		_, _ = fmt.Fprintf(out, "  %-28s %s\n", label, strings.TrimSpace(description))
	}
	_, _ = fmt.Fprintln(out, "")
}

// helpCommand は、`launchs help [コマンド]` を作る。
//
// 引数:
//   - registry: コマンドの一覧。
//
// 戻り値:
//   - help のコマンド。
func helpCommand(registry *Registry) *cli.Command {
	// 引数のコマンドの help を出す(無ければ、全体)。
	return &cli.Command{Path: []string{"help"}, Summary: "コマンドの使い方を表示する", Usage: "[コマンド…]", Run: func(ctx *cli.Context) error {
		command, _ := registry.Resolve(ctx.Args)
		if command == nil {
			printRootHelp(ctx.Env, registry)
			return nil
		}
		printCommandHelp(ctx.Env, registry, command)
		return nil
	}}
}

// catalogCommand は、`launchs commands` を作る。全てのコマンドを、機械が読める形(JSON)で一覧する。
//
// 引数:
//   - registry: コマンドの一覧。
//
// 戻り値:
//   - commands のコマンド。
func catalogCommand(registry *Registry) *cli.Command {
	// 名前順の一覧を、出す。
	return &cli.Command{Path: []string{"commands"}, Summary: "全てのコマンドを一覧する(--json で、機械が読める形。AI 向け)", Usage: "", Run: func(ctx *cli.Context) error {
		all := registry.All()
		type entry struct {
			Name string    `json:"name"`
			Docs []DocLink `json:"docs"`
			*cli.Command
		}
		var entries []entry
		var rows [][]string
		for _, command := range all {
			if command.Run == nil {
				continue
			}
			entries = append(entries, entry{Name: command.Name(), Docs: docsFor(command.Path), Command: command})
			rows = append(rows, []string{command.Name(), command.Summary})
		}
		globalFlags := cli.GlobalFlags()
		payload := map[string]any{
			"version": ctx.Env.Version, "docs": rootDocs, "globalFlags": globalFlags, "commands": entries,
			"exitCodes": map[string]int{"ok": cli.ExitOK, "failure": cli.ExitFailure, "usage": cli.ExitUsage, "auth": cli.ExitAuth, "not_found": cli.ExitNotFound, "conflict": cli.ExitConflict, "unavailable": cli.ExitUnavailable, "wait_failed": cli.ExitWaitFailed, "invalid": cli.ExitInvalid},
		}
		return ctx.Result(payload, func() error {
			ctx.Table([]string{"コマンド", "説明"}, rows)
			return nil
		})
	}}
}

// versionCommand は、`launchs version` を作る。
//
// 戻り値:
//   - version のコマンド。
func versionCommand() *cli.Command {
	// 版を出す。
	return &cli.Command{Path: []string{"version"}, Summary: "CLI の版を表示する", Run: func(ctx *cli.Context) error {
		return ctx.Result(map[string]string{"version": ctx.Env.Version}, func() error {
			_, _ = fmt.Fprintln(ctx.Env.Stdout, ctx.Env.Version)
			return nil
		})
	}}
}
