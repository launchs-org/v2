// launchs は、launchs(アプリを動かすサービス)を、コマンドラインから操作する CLI。
// 人にも、AI(Claude など)にも、使える(`launchs guide`、`--json`、終了コード)。設計は dev-docs/cli.md、使い方は docs/cli.md。
package main

import (
	"os"

	"launchs/cli/src/app"
	"launchs/cli/src/cli"
)

// version は、CLI の版。リリースのビルドで、-ldflags "-X main.version=…" で入れる。
var version = "dev"

// main は、コマンドラインを実行して、その終了コードで終わる。
func main() {
	// 終了コードを、そのまま、プロセスの終了コードにする。
	os.Exit(app.Run(os.Args[1:], cli.DefaultEnv(version)))
}
