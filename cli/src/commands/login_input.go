package commands

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"strings"

	"golang.org/x/term"

	"launchs/cli/src/cli"
)

// maxTokenBytes は、標準入力から読むトークンの長さの上限(バイト)。巨大な入力で、メモリを使わないため。
const maxTokenBytes = 8192

// normalizeBaseURL は、人が入力した接続先を、「scheme://host[:port]」の形にそろえる。
//
// 受け付ける入力: 「https://www.shconn.org」、「https://www.shconn.org/」、「www.shconn.org」(https にする)、
// 「https://www.shconn.org/auth/…」のような、パスつき(パスは捨てる)。
// 断る入力: ユーザー名やパスワードを含む URL(履歴に残るため)、http:// の、手元(localhost、127.0.0.1、::1)以外
// (通信が暗号化されず、トークンが盗まれるため)、ホストが無いもの。
//
// 引数:
//   - input: 入力された文字列。
//
// 戻り値:
//   - そろえた接続先。使えない入力は、使い方のエラー。
func normalizeBaseURL(input string) (string, error) {
	// 前後の空白を除いて、空なら断る。
	trimmed := strings.TrimSpace(input)
	if trimmed == "" {
		return "", cli.Usagef("接続先の URL を指定してください(例: https://www.shconn.org)")
	}
	// スキームが無ければ、https にする(「www.shconn.org」だけの入力のため)。
	if !strings.Contains(trimmed, "://") {
		trimmed = "https://" + trimmed
	}
	parsed, parseError := url.Parse(trimmed)
	if parseError != nil || parsed.Hostname() == "" {
		return "", cli.Usagef("接続先の URL を読み取れませんでした: %q(例: https://www.shconn.org)", input)
	}
	if parsed.Scheme != "https" && parsed.Scheme != "http" {
		return "", cli.Usagef("接続先は、https:// で始めてください(例: https://www.shconn.org)")
	}
	// ユーザー名やパスワードの入った URL は、断る(シェルの履歴や、画面に残る)。
	if parsed.User != nil {
		return "", cli.Usagef("接続先に、ユーザー名やパスワードを含めないでください")
	}
	// http は、手元だけ(外へのトークンを、平文で送らないため)。
	if parsed.Scheme == "http" && !isLoopbackHost(parsed.Hostname()) {
		return "", cli.Usagef("http:// は、手元(localhost)だけで使えます。https:// で指定してください")
	}
	// パス、クエリ、フラグメントは、捨てる(API のパスは、CLI が付ける)。
	return parsed.Scheme + "://" + parsed.Host, nil
}

// isLoopbackHost は、ホスト名が、手元(localhost、127.0.0.0/8、::1)かを返す。
//
// 引数:
//   - host: ホスト名(ポートを除く)。
//
// 戻り値:
//   - 手元なら true。
func isLoopbackHost(host string) bool {
	// 名前か、ループバックの IP かを確かめる。
	if strings.EqualFold(host, "localhost") {
		return true
	}
	address := net.ParseIP(host)
	return address != nil && address.IsLoopback()
}

// terminalFile は、標準入力が、端末(人が打っている)なら、そのファイルを返す。
//
// 引数:
//   - reader: 標準入力。
//
// 戻り値:
//   - 端末ならファイルと true。パイプやファイル、試験用の入力なら false。
func terminalFile(reader io.Reader) (*os.File, bool) {
	// 実際のファイルで、端末のものだけを認める。
	file, isFile := reader.(*os.File)
	if !isFile || !term.IsTerminal(int(file.Fd())) {
		return nil, false
	}
	return file, true
}

// promptLine は、質問を標準エラーに出して、1 行を読む(JSON の出力を、汚さないため、質問は標準エラー)。
//
// 引数:
//   - ctx: コマンドの文脈。
//   - question: 質問。
//
// 戻り値:
//   - 入力された 1 行(前後の空白を除く)。
func promptLine(ctx *cli.Context, question string) (string, error) {
	// 質問を出して、1 行を読む。
	_, _ = fmt.Fprint(ctx.Env.Stderr, question)
	line, readError := bufio.NewReader(ctx.Env.Stdin).ReadString('\n')
	if readError != nil && line == "" {
		return "", cli.Usagef("入力を読み取れませんでした")
	}
	return strings.TrimSpace(line), nil
}

// promptSecret は、質問を出して、入力を画面に表示せずに読む(トークンの貼り付け用)。
//
// 引数:
//   - ctx: コマンドの文脈。
//   - question: 質問。
//   - terminal: 標準入力の端末。
//
// 戻り値:
//   - 入力された文字列(前後の空白を除く)。
func promptSecret(ctx *cli.Context, question string, terminal *os.File) (string, error) {
	// 質問を出して、表示せずに読む(読み終わったら、改行を出す)。
	_, _ = fmt.Fprint(ctx.Env.Stderr, question)
	secret, readError := term.ReadPassword(int(terminal.Fd()))
	_, _ = fmt.Fprintln(ctx.Env.Stderr)
	if readError != nil {
		return "", cli.Usagef("入力を読み取れませんでした")
	}
	return strings.TrimSpace(string(secret)), nil
}

// readTokenFromStdin は、標準入力から、トークンを読む(長さの上限つき)。
//
// 引数:
//   - reader: 標準入力。
//
// 戻り値:
//   - トークン(前後の空白を除く)。上限を超えるときは、使い方のエラー。
func readTokenFromStdin(reader io.Reader) (string, error) {
	// 上限を 1 バイト超えて読んで、超えたかを確かめる。
	data, readError := io.ReadAll(io.LimitReader(reader, maxTokenBytes+1))
	if readError != nil {
		return "", cli.Usagef("標準入力を読み取れませんでした")
	}
	if len(data) > maxTokenBytes {
		return "", cli.Usagef("標準入力のトークンが長すぎます")
	}
	return strings.TrimSpace(string(data)), nil
}
