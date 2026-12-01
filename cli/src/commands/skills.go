package commands

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"launchs/cli/src/cli"
	"launchs/cli/src/guide"
)

// skillTarget は、スキルを置くフォルダを決める。
//
// 優先順位: --dir(スキルの置き場。その下に、スキルごとのフォルダを作る)、--scope project(./.claude/skills)、
// 既定の user(~/.claude/skills。環境変数 CLAUDE_CONFIG_DIR があれば、その下の skills)。
//
// 引数:
//   - ctx: コマンドの文脈。
//
// 戻り値:
//   - スキルの置き場(…/skills。この下に、launchs、launchs-assess、launchs-deploy、launchs-ops を作る)。
//   - 決められないときの、使い方の間違い。
func skillTarget(ctx *cli.Context) (string, error) {
	// --dir が最優先。
	if directory := ctx.Flags.String("dir"); directory != "" {
		return directory, nil
	}
	switch ctx.Flags.String("scope") {
	case "project":
		return filepath.Join(".claude", "skills"), nil
	case "user":
		base := ctx.Env.Getenv("CLAUDE_CONFIG_DIR")
		if base == "" {
			// Windows には HOME が無いので、USERPROFILE を使う。
			home := ctx.Env.Getenv("HOME")
			if home == "" {
				home = ctx.Env.Getenv("USERPROFILE")
			}
			if home == "" {
				return "", cli.Usagef("ホームのフォルダを決められません。--dir で、スキルの置き場を指定してください")
			}
			base = filepath.Join(home, ".claude")
		}
		return filepath.Join(base, "skills"), nil
	}
	return "", cli.Usagef("--scope は、user か project です(指定された値: %s)", ctx.Flags.String("scope"))
}

// skillFlags は、スキルのコマンドが共通で使う、置き場のオプション。
func skillFlags() []cli.Flag {
	// 置き場の指定。
	return []cli.Flag{
		{Name: "scope", Kind: cli.FlagString, Default: "user", Description: "user=自分の全てのプロジェクトで使う(~/.claude/skills)、project=いまのフォルダだけ(./.claude/skills。チームで共有できる)"},
		{Name: "dir", Kind: cli.FlagString, Description: "スキルの置き場を、直接指定する(その下に、スキルごとのフォルダを作る。Claude Code 以外のエージェント用)"},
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
			Description: "4 つのスキルを、Claude Code の skills のフォルダに置きます。launchs(基本。CLI の決まりと、資料)、launchs-assess(デプロイの前に、動かせるかを判断する)、launchs-deploy(イメージのビルドから、公開まで)、launchs-ops(ログ、調査、更新、DB への接続などの運用)。Claude は、頼まれた内容に合うスキルを自動で使い、CLI の決まり(--json、削除の前の確認、秘密を出さない)にしたがいます。インフラの知識が無い人でも、「launchs にデプロイして」と頼むだけで、進められるようにするものです。\n" +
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
			Path: []string{"skills", "show"}, Summary: "スキルの本文(SKILL.md)を表示する(インストールせずに、中身を確かめる)", Usage: "[スキルの名前]",
			Description: "名前を省くと、launchs(基本)。使える名前: launchs、launchs-assess、launchs-deploy、launchs-ops。",
			Run: func(ctx *cli.Context) error {
				// 名前に合う入口のファイルを出す(省いたら、基本のスキル)。
				name := "launchs"
				if len(ctx.Args) > 0 {
					name = ctx.Args[0]
				}
				files, filesError := guide.SkillFiles()
				if filesError != nil {
					return cli.Failf(cli.ExitFailure, "skill", "%v", filesError)
				}
				for _, file := range files {
					if file.Path == name+"/SKILL.md" {
						return ctx.Result(object{"name": name, "content": file.Content}, func() error {
							_, _ = fmt.Fprint(ctx.Env.Stdout, file.Content)
							return nil
						})
					}
				}
				return cli.Usagef("そのスキルはありません: %s(使えるもの: %s)", name, strings.Join(guide.SkillNames(), "、"))
			},
		},
		{
			Path: []string{"skills", "uninstall"}, Summary: "インストールしたスキルを、削除する", Destructive: false,
			Description: "launchs が置いたファイル(4 つのスキルの SKILL.md と、launchs/references/ の資料)だけを消します。他のファイルが残っていれば、フォルダは、そのまま残します。",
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
				_ = os.Remove(filepath.Join(target, "launchs", "references"))
				for _, name := range guide.SkillNames() {
					_ = os.Remove(filepath.Join(target, name))
				}
				_ = os.Remove(target)
				return ctx.Result(object{"path": target, "removed": removed}, func() error {
					_, _ = fmt.Fprintf(ctx.Env.Stdout, "%d 個のファイルを消しました: %s\n", len(removed), target)
					return nil
				})
			},
		},
	}
}
