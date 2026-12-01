// Package cli は、CLI の部品(コマンドの型、引数の読み取り、出力、終了コード)を持つ。
// 個々のコマンドは commands、組み立てと実行は app にある。
package cli

import (
	"errors"
	"fmt"

	"launchs/cli/src/client"
)

// 終了コード。人にも、AI などのプログラムにも、同じ意味で使える(docs/cli.md)。
const (
	// ExitOK は、成功。
	ExitOK = 0

	// ExitFailure は、その他の失敗(サーバーの内部のエラーなど)。
	ExitFailure = 1

	// ExitUsage は、使い方の間違い(コマンド、引数、オプション)。サーバーには、まだ何も送っていない。
	ExitUsage = 2

	// ExitAuth は、認証・権限のエラー(未ログイン、トークンが無効、権限が足りない)。
	ExitAuth = 3

	// ExitNotFound は、対象が無い(または、他の人のもの)。
	ExitNotFound = 4

	// ExitConflict は、いまの状態に合わない(反映中、重複、上限を超える)。少し待って、やり直すか、状態を確かめる。
	ExitConflict = 5

	// ExitUnavailable は、サーバーにつながらない、または、機能が使えない(ネットワーク、503)。
	ExitUnavailable = 6

	// ExitWaitFailed は、待っていた操作が、失敗した、または、時間切れになった(--wait)。
	ExitWaitFailed = 7

	// ExitInvalid は、サーバーが、入力を受け付けなかった(400。値の形、範囲)。
	ExitInvalid = 8
)

// ExitError は、終了コードと、利用者に見せる理由を持つエラー。
type ExitError struct {
	// Code は、終了コード。
	Code int

	// Kind は、機械が分岐に使う短い名前(例: not_found、conflict、usage)。
	Kind string

	// Message は、利用者に見せる理由(日本語の文)。
	Message string

	// Cause は、元のエラー(あれば)。
	Cause error
}

// Error は、エラーの文章を返す。
//
// 戻り値:
//   - 利用者に見せる理由。
func (exitError *ExitError) Error() string { return exitError.Message }

// Unwrap は、元のエラーを返す。
//
// 戻り値:
//   - 元のエラー(無ければ nil)。
func (exitError *ExitError) Unwrap() error { return exitError.Cause }

// Usagef は、使い方の間違いのエラーを作る。
//
// 引数:
//   - format: メッセージの書式。
//   - arguments: 書式に入れる値。
//
// 戻り値:
//   - 終了コード ExitUsage のエラー。
func Usagef(format string, arguments ...any) *ExitError {
	// 書式を展開して、使い方の間違いにする。
	return &ExitError{Code: ExitUsage, Kind: "usage", Message: fmt.Sprintf(format, arguments...)}
}

// Failf は、指定の終了コードと種類のエラーを作る。
//
// 引数:
//   - code: 終了コード。
//   - kind: 機械が分岐に使う名前。
//   - format: メッセージの書式。
//   - arguments: 書式に入れる値。
//
// 戻り値:
//   - 作ったエラー。
func Failf(code int, kind string, format string, arguments ...any) *ExitError {
	// 書式を展開して、エラーにする。
	return &ExitError{Code: code, Kind: kind, Message: fmt.Sprintf(format, arguments...)}
}

// ClassifyError は、任意のエラーを、終了コードつきの ExitError にする。
//
// サーバーのエラー(APIError)は、HTTP のステータスから、届かなかったもの(NetworkError)は、ExitUnavailable にする。
// すでに ExitError なら、そのまま返す。
//
// 引数:
//   - err: 変換するエラー。
//
// 戻り値:
//   - ExitError。
func ClassifyError(err error) *ExitError {
	// すでに ExitError なら、そのまま。
	var exitError *ExitError
	if errors.As(err, &exitError) {
		return exitError
	}
	// サーバーが返したエラーは、種類で分ける。
	var apiError *client.APIError
	if errors.As(err, &apiError) {
		code := ExitFailure
		switch {
		case apiError.Status == 401 || apiError.Status == 403:
			code = ExitAuth
		case apiError.Status == 404:
			code = ExitNotFound
		case apiError.Status == 409 || apiError.Status == 429:
			code = ExitConflict
		case apiError.Status == 400 || apiError.Status == 413:
			code = ExitInvalid
		case apiError.Status == 502 || apiError.Status == 503 || apiError.Status == 504:
			code = ExitUnavailable
		}
		return &ExitError{Code: code, Kind: apiError.Code, Message: apiError.Message, Cause: err}
	}
	// サーバーに届かなかったもの。
	var networkError *client.NetworkError
	if errors.As(err, &networkError) {
		return &ExitError{Code: ExitUnavailable, Kind: "network", Message: networkError.Error(), Cause: err}
	}
	// それ以外は、一般の失敗。
	return &ExitError{Code: ExitFailure, Kind: "failure", Message: err.Error(), Cause: err}
}
