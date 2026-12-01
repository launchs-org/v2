package cli

import "strings"

// Command は、CLI のコマンド 1 つの定義(実行、help、機械が読める一覧の、元になる)。
type Command struct {
	// Path は、コマンドの名前(例: ["deploys", "env", "set"])。
	Path []string `json:"path"`

	// Summary は、1 行の説明。
	Summary string `json:"summary"`

	// Description は、くわしい説明(挙動、注意、落とし穴)。
	Description string `json:"description,omitempty"`

	// Usage は、位置引数の書き方(例: "<deploy> <KEY=VALUE>...")。
	Usage string `json:"usage,omitempty"`

	// Flags は、このコマンド専用のオプション。
	Flags []Flag `json:"flags,omitempty"`

	// Examples は、使い方の例(そのまま実行できる形)。
	Examples []string `json:"examples,omitempty"`

	// Destructive が true なら、元に戻せない操作(--yes が要る)。AI は、実行の前に、利用者に確認する。
	Destructive bool `json:"destructive,omitempty"`

	// Mutates が true なら、サーバーの状態を変える(読み取りだけのコマンドは false)。
	Mutates bool `json:"mutates,omitempty"`

	// Run は、実行する関数。nil なら、グループ(サブコマンドの一覧を出すだけ)。
	Run func(ctx *Context) error `json:"-"`
}

// Name は、コマンドの名前を、空白でつないで返す。
//
// 戻り値:
//   - 例: "deploys env set"。
func (command *Command) Name() string {
	// 名前の部分を、空白でつなぐ。
	return strings.Join(command.Path, " ")
}
