package commands

import (
	"fmt"
	"os"
	"path/filepath"

	"launchs/cli/src/cli"
	"launchs/cli/src/guide"
)

// skillName は、スキルのフォルダの名前(skills/<名前>/SKILL.md)。
const skillName = "launchs"

// skillTarget は、スキルを置くフォルダを決める。
//
// 優先順位: --dir(スキルの置き場。その下に launchs/ を作る)、--scope project(./.claude/skills)、
// 既定の user(~/.claude/skills。環境変数 CLAUDE_CONFIG_DIR があれば、その下の skills)。
//
// 引数:
//   - ctx: コマンドの文脈。
//
// 戻り値:
//   - スキルのフォルダ(…/skills/launchs)。
//   - 決められないときの、使い方の間違い。
func skillTarget(ctx *cli.Context) (string, error) {
	// --dir が最優先。
	if directory := ctx.Flags.String("dir"); directory != "" {
		return filepath.Join(directory, skillName), nil
	}
	switch ctx.Flags.String("scope") {
	case "project":
		return filepath.Join(".claude", "skills", skillName), nil
	case "user":
		base := ctx.Env.Getenv("CLAUDE_CONFIG_DIR")
		if base == "" {
			home := ctx.Env.Getenv("HOME")
			if home == "" {
				return "", cli.Usagef("ホームのフォルダを決められません。--dir で、スキルの置き場を指定してください")
			}
			base = filepath.Join(home, ".claude")
		}
		return filepath.Join(base, "skills", skillName), nil
	}
	return "", cli.Usagef("--scope は、user か project です(指定された値: %s)", ctx.Flags.String("scope"))
}

// skillFlags は、スキルのコマンドが共通で使う、置き場のオプション。
func skillFlags() []cli.Flag {
	// 置き場の指定。
	return []cli.Flag{
		{Name: "scope", Kind: cli.FlagString, Default: "user", Description: "user=自分の全てのプロジェクトで使う(~/.claude/skills)、project=いまのフォルダだけ(./.claude/skills。チームで共有できる)"},
		{Name: "dir", Kind: cli.FlagString, Description: "スキルの置き場を、直接指定する(その下に launchs/ を作る。Claude Code 以外のエージェント用)"},
	}
}

// skillsCommands は、スキル(Claude Code の skills)に関するコマンドを返す。
//
// 戻り値:
//   - コマンドの一覧。
func skillsCommands() []*cli.Command {
	// インストール、表示、削除。
	return []*cli.Command{
		{
			Path: []string{"skills", "install"}, Summary: "launchs を操作するための、AI のスキル(Claude Code の skills)を、インストールする",
			Description: "スキル(SKILL.md と、references/ の資料)を、Claude Code の skills のフォルダに置きます。Claude は、launchs のデプロイ、公開、環境変数、ログ、DB への接続などを頼まれたときに、このスキルを自動で使い、CLI の決まり(--json、削除の前の確認、秘密を出さない)にしたがいます。\n" +
				"置くのは、ファイルだけです(サーバーには、何も送りません)。すでに、内容が違うスキルがあるときは、--force が無いと、上書きしません。CLI の版を上げたあとは、--force で更新します。",
			Usage:    "[--scope user|project] [--dir <置き場>] [--force]",
			Flags:    append(skillFlags(), cli.Flag{Name: "force", Kind: cli.FlagBool, Description: "内容が違うスキルがあっても、上書きする(CLI を更新したあとに)"}),
			Examples: []string{"launchs skills install", "launchs skills install --scope project", "launchs skills install --force"},
			Run: func(ctx *cli.Context) error {
				// 置き場を決めて、置くファイルを用意する。
				target, targetError := skillTarget(ctx)
				if targetError != nil {
					return targetError
				}
				files, filesError := guide.SkillFiles()
				if filesError != nil {
					return cli.Failf(cli.ExitFailure, "skill", "%v", filesError)
				}
				// 違う内容のファイルがあるときは、--force が無いと、置かない(1 つも書く前に、確かめる)。
				var changed []string
				for _, file := range files {
					existing, readError := os.ReadFile(filepath.Join(target, filepath.FromSlash(file.Path)))
					if readError == nil && string(existing) == file.Content {
						continue
					}
					if readError == nil && !ctx.Flags.Bool("force") {
						return cli.Failf(cli.ExitConflict, "conflict", "すでに、内容の違うスキルがあります(%s)。更新するなら、--force を付けてください", filepath.Join(target, filepath.FromSlash(file.Path)))
					}
					changed = append(changed, file.Path)
				}
				for _, file := range files {
					path := filepath.Join(target, filepath.FromSlash(file.Path))
					if mkdirError := os.MkdirAll(filepath.Dir(path), 0o755); mkdirError != nil {
						return cli.Failf(cli.ExitFailure, "skill", "フォルダを作れませんでした: %v", mkdirError)
					}
					if writeError := os.WriteFile(path, []byte(file.Content), 0o644); writeError != nil {
						return cli.Failf(cli.ExitFailure, "skill", "ファイルを書けませんでした: %v", writeError)
					}
				}
				return ctx.Result(object{"installed": true, "path": target, "updated": changed, "upToDate": len(changed) == 0}, func() error {
					if len(changed) == 0 {
						_, _ = fmt.Fprintf(ctx.Env.Stdout, "すでに最新です: %s\n", target)
						return nil
					}
					_, _ = fmt.Fprintf(ctx.Env.Stdout, "スキルをインストールしました: %s\nClaude Code を開き直すと、使えます(`/skills` で確認できます)。\n", target)
					return nil
				})
			},
		},
		{
			Path: []string{"skills", "show"}, Summary: "スキルの本文(SKILL.md)を表示する(インストールせずに、中身を確かめる)",
			Run: func(ctx *cli.Context) error {
				// 入口のファイルを出す。
				files, filesError := guide.SkillFiles()
				if filesError != nil {
					return cli.Failf(cli.ExitFailure, "skill", "%v", filesError)
				}
				return ctx.Result(object{"name": skillName, "content": files[0].Content}, func() error {
					_, _ = fmt.Fprint(ctx.Env.Stdout, files[0].Content)
					return nil
				})
			},
		},
		{
			Path: []string{"skills", "uninstall"}, Summary: "インストールしたスキルを、削除する", Destructive: false,
			Description: "launchs が置いたファイル(SKILL.md と references/ の 4 つ)だけを消します。他のファイルが残っていれば、フォルダは、そのまま残します。",
			Flags:       skillFlags(),
			Run: func(ctx *cli.Context) error {
				// 置いたファイルだけを消す。
				target, targetError := skillTarget(ctx)
				if targetError != nil {
					return targetError
				}
				files, filesError := guide.SkillFiles()
				if filesError != nil {
					return cli.Failf(cli.ExitFailure, "skill", "%v", filesError)
				}
				removed := []string{}
				for _, file := range files {
					path := filepath.Join(target, filepath.FromSlash(file.Path))
					if removeError := os.Remove(path); removeError == nil {
						removed = append(removed, file.Path)
					} else if !os.IsNotExist(removeError) {
						return cli.Failf(cli.ExitFailure, "skill", "消せませんでした: %v", removeError)
					}
				}
				// 空になったフォルダは、片づける(空でなければ、残る)。
				_ = os.Remove(filepath.Join(target, "references"))
				_ = os.Remove(target)
				return ctx.Result(object{"path": target, "removed": removed}, func() error {
					_, _ = fmt.Fprintf(ctx.Env.Stdout, "%d 個のファイルを消しました: %s\n", len(removed), target)
					return nil
				})
			},
		},
	}
}
