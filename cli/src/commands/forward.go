package commands

import (
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"strconv"
	"strings"

	"launchs/cli/src/cli"
	"launchs/cli/src/forward"
)

// parseForwardPorts は、「リモート」か「ローカル:リモート」の指定を読む。
//
// 引数:
//   - spec: 指定(例: 3306、13306:3306)。
//
// 戻り値:
//   - ローカルのポート(指定が無ければ -1)。
//   - Pod の中のポート。
//   - 形が違うときの、使い方の間違い。
func parseForwardPorts(spec string) (int, int, error) {
	// 「:」で分ける。
	localText, remoteText, hasLocal := strings.Cut(spec, ":")
	if !hasLocal {
		remoteText, localText = spec, ""
	}
	remote, remoteError := strconv.Atoi(remoteText)
	if remoteError != nil || remote < 1 || remote > 65535 {
		return 0, 0, cli.Usagef("ポートは、「リモート」か「ローカル:リモート」(1〜65535)で指定してください: %s", spec)
	}
	if localText == "" {
		return -1, remote, nil
	}
	local, localError := strconv.Atoi(localText)
	if localError != nil || local < 0 || local > 65535 {
		return 0, 0, cli.Usagef("ローカルのポートは、0〜65535 で指定してください: %s", spec)
	}
	return local, remote, nil
}

// forwardCommands は、forward のコマンドを返す。
//
// 戻り値:
//   - コマンドの一覧。
func forwardCommands() []*cli.Command {
	// 手元のポートを、Pod のポートにつなぐ。
	return []*cli.Command{{
		Path: []string{"forward"}, Summary: "手元のポートを、deploy の Pod のポートにつなぐ(DB への接続、データの流し込みなど)", Mutates: false,
		Usage: "<deploy の ID> [<ローカル>:]<リモート> [--pod <名前>] [-- <つなぎ終わるまで実行するコマンド…>]",
		Description: "手元(127.0.0.1)のポートを開き、つながってきた接続を、launchs を通して、Pod の中の localhost:<リモート> につなぎます。\n" +
			"必要な権限は、scope「shell」の API トークンです(画面の deploy の「手元からつなぐ」で、その deploy だけにつなげるトークンを作れます)。\n\n" +
			"【コマンドつき】`--` のあとにコマンドを書くと、つないだ状態で、そのコマンドを実行し、終わったら、つなぎも閉じます(AI やスクリプト向け)。\n" +
			"コマンドの中の `{host}` と `{port}` は、手元のアドレスとポートに置き換わります(環境変数 LAUNCHS_FORWARD_HOST、LAUNCHS_FORWARD_PORT も渡します)。ローカルのポートを省くと、空いているポートが選ばれます。コマンドの終了コードが、そのまま、この CLI の終了コードになります。\n" +
			"【コマンドなし】Ctrl+C で止めるまで、つないだままにします。--json のときは、待ち受けを始めたときに、1 行の JSON({\"event\":\"listening\",…})を出します。",
		Flags: []cli.Flag{
			{Name: "pod", Kind: cli.FlagString, Description: "つなぐ Pod の名前(省略すると、起動している Pod のうち 1 つ)"},
			{Name: "address", Kind: cli.FlagString, Default: "127.0.0.1", Description: "手元で待ち受けるアドレス(他の機械に開く 0.0.0.0 は、勧めません)"},
		},
		Examples: []string{
			"launchs forward deploy-… 13306:3306",
			"launchs forward deploy-… 3306 -- mysql -h '{host}' -P '{port}' -u root -p app < dump.sql",
		},
		Run: runForward,
	}}
}

// runForward は、forward コマンドの本体。
//
// 引数:
//   - ctx: コマンドの文脈。
//
// 戻り値:
//   - 失敗したときのエラー。
func runForward(ctx *cli.Context) error {
	// 引数を確かめる。
	if argsError := requireArgs(ctx, 2, -1); argsError != nil {
		return argsError
	}
	deployID := ctx.Args[0]
	local, remote, portError := parseForwardPorts(ctx.Args[1])
	if portError != nil {
		return portError
	}
	command := ctx.Args[2:]
	// ローカルのポートの既定: コマンドつきなら、空きポート(0)。なければ、リモートと同じ番号。
	if local < 0 {
		if len(command) > 0 {
			local = 0
		} else {
			local = remote
		}
	}
	apiClient, clientError := ctx.Client()
	if clientError != nil {
		return clientError
	}
	// 手元で待ち受けを始める。
	address := net.JoinHostPort(ctx.Flags.String("address"), strconv.Itoa(local))
	listener, listenError := forward.Listen(ctx.Context, forward.Options{
		BaseURL: apiClient.BaseURL, Token: apiClient.Token, DeployID: deployID, RemotePort: remote, PodName: ctx.Flags.String("pod"),
		ListenAddress: address, UserAgent: apiClient.UserAgent, HTTPClient: apiClient.HTTPClient,
	})
	if listenError != nil {
		return cli.Failf(cli.ExitFailure, "listen", "%v", listenError)
	}
	defer listener.Close()
	tcpAddress := listener.Address().(*net.TCPAddr)
	host := ctx.Flags.String("address")
	event := object{"event": "listening", "host": host, "port": tcpAddress.Port, "deployId": deployID, "remotePort": remote}
	if ctx.Global.JSON {
		_ = ctx.PrintJSON(event)
	} else {
		ctx.Info("手元の %s:%d を、deploy %s のポート %d につなぎました(止めるときは Ctrl+C)", host, tcpAddress.Port, deployID, remote)
	}
	// コマンドが無ければ、止める合図まで、つないだままにする。
	if len(command) == 0 {
		<-ctx.Context.Done()
		return nil
	}
	// コマンドつき: {host} と {port} を置き換えて、実行する。
	arguments := make([]string, len(command))
	for index, argument := range command {
		argument = strings.ReplaceAll(argument, "{host}", host)
		arguments[index] = strings.ReplaceAll(argument, "{port}", strconv.Itoa(tcpAddress.Port))
	}
	child := exec.CommandContext(ctx.Context, arguments[0], arguments[1:]...)
	child.Stdin, child.Stdout, child.Stderr = ctx.Env.Stdin, ctx.Env.Stdout, ctx.Env.Stderr
	child.Env = append(os.Environ(), "LAUNCHS_FORWARD_HOST="+host, "LAUNCHS_FORWARD_PORT="+strconv.Itoa(tcpAddress.Port))
	if runError := child.Run(); runError != nil {
		var exitError *exec.ExitError
		if errors.As(runError, &exitError) {
			return &cli.ExitError{Code: exitError.ExitCode(), Kind: "command_failed", Message: fmt.Sprintf("コマンドが、終了コード %d で終わりました", exitError.ExitCode())}
		}
		return cli.Failf(cli.ExitUsage, "command_not_run", "コマンドを実行できませんでした: %v", runError)
	}
	return nil
}
