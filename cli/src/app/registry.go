package app

import (
	"sort"
	"strings"

	"launchs/cli/src/cli"
)

// Registry は、コマンドの一覧。
type Registry struct {
	commands []*cli.Command
}

// Add は、コマンドを足す。サブコマンドの上の階層(例: deploys env)が、まだ無ければ、グループとして足す。
//
// 引数:
//   - commands: 足すコマンド。
func (registry *Registry) Add(commands ...*cli.Command) {
	// 1 つずつ足して、途中の階層を、グループとして用意する。
	for _, command := range commands {
		for depth := 1; depth < len(command.Path); depth++ {
			if registry.find(command.Path[:depth]) == nil {
				registry.commands = append(registry.commands, &cli.Command{Path: append([]string(nil), command.Path[:depth]...), Summary: groupSummary(command.Path[:depth])})
			}
		}
		if existing := registry.find(command.Path); existing != nil {
			// グループとして先に作られていたものを、本物で置き換える。
			*existing = *command
			continue
		}
		registry.commands = append(registry.commands, command)
	}
}

// groupSummary は、グループの 1 行の説明を返す。
//
// 引数:
//   - path: グループの名前。
//
// 戻り値:
//   - 説明(分からなければ、名前だけ)。
func groupSummary(path []string) string {
	// 知っているグループの説明を返す。
	descriptions := map[string]string{
		"projects": "プロジェクト", "deploys": "deploy(アプリの起動)", "deploys env": "環境変数", "ingresses": "Ingress(インターネットへの公開)",
		"volumes": "ボリューム(消えないデータ)", "services": "Service(アプリの内部の入口)", "templates": "テンプレート", "tasks": "タスク(操作の履歴)", "guide": "ガイド(AI 向けの使い方)", "skills": "AI のスキル(Claude Code の skills)",
	}
	if description, exists := descriptions[strings.Join(path, " ")]; exists {
		return description
	}
	return strings.Join(path, " ")
}

// find は、名前が一致するコマンドを返す。
//
// 引数:
//   - path: コマンドの名前。
//
// 戻り値:
//   - 見つかったコマンド。無ければ nil。
func (registry *Registry) find(path []string) *cli.Command {
	// 名前を、空白でつないで比べる。
	name := strings.Join(path, " ")
	for _, command := range registry.commands {
		if command.Name() == name {
			return command
		}
	}
	return nil
}

// Resolve は、引数の先頭の言葉から、いちばん長く合うコマンドを選ぶ。
//
// 引数:
//   - args: 共通のオプションを除いた引数。
//
// 戻り値:
//   - 選んだコマンド(無ければ nil)。
//   - コマンドの名前の部分を除いた、残りの引数。
func (registry *Registry) Resolve(args []string) (*cli.Command, []string) {
	// 先頭の、オプションでない言葉を集める。
	words := leadingWords(args)
	// 長い名前から順に、一致するかを調べる。
	for length := len(words); length >= 1; length-- {
		if command := registry.find(words[:length]); command != nil {
			return command, args[length:]
		}
	}
	return nil, args
}

// All は、コマンドの一覧を、名前順に返す。
//
// 戻り値:
//   - 名前順のコマンド。
func (registry *Registry) All() []*cli.Command {
	// コピーして、並べる。
	sorted := append([]*cli.Command(nil), registry.commands...)
	sort.Slice(sorted, func(left int, right int) bool { return sorted[left].Name() < sorted[right].Name() })
	return sorted
}

// Children は、あるグループの、すぐ下のコマンドを返す。
//
// 引数:
//   - path: グループの名前(空なら、一番上)。
//
// 戻り値:
//   - すぐ下のコマンド(名前順)。
func (registry *Registry) Children(path []string) []*cli.Command {
	// 名前が 1 階層だけ深いものを集める。
	var children []*cli.Command
	for _, command := range registry.All() {
		if len(command.Path) == len(path)+1 && strings.HasPrefix(command.Name(), strings.Join(path, " ")) {
			children = append(children, command)
		}
	}
	return children
}
