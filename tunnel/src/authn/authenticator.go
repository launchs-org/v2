// Package authn は、tunnel への要求の認証(ログインの access token と、API トークン)を行う。
package authn

import (
	"context"
	"net/http"
	"strings"

	"launchs/shared/apitoken"
	"launchs/shared/apperror"
	"launchs/shared/jwtverify"
)

// ErrUnauthorized は、認証できなかったときのエラー(理由は、教えない)。
var ErrUnauthorized = apperror.New(apperror.KindUnauthorized, "認証が必要です(トークンが無い、または正しくありません)")

// Principal は、認証できた、つなぐ人。
type Principal struct {
	// UserID は、ユーザーの ID。
	UserID string

	// APIToken は、API トークンで認証したときの claims(ログインの access token なら nil)。
	APIToken *apitoken.Claims
}

// TokenID は、API トークンの ID を返す(ログインの access token なら空)。
//
// 戻り値:
//   - API トークンの ID。
func (principal Principal) TokenID() string {
	// API トークンのときだけ、claims に ID がある。
	if principal.APIToken == nil {
		return ""
	}
	return principal.APIToken.ID
}

// ActiveChecker は、API トークンが有効(失効していない)かを確かめるもの。
type ActiveChecker interface {
	IsActive(requestContext context.Context, tokenID string) (bool, error)
}

// AccessTokenVerifier は、ログインの access token を検証するもの(実体は jwtverify.Verifier)。
type AccessTokenVerifier interface {
	Verify(requestContext context.Context, tokenText string) (*jwtverify.Claims, error)
}

// Authenticator は、要求のヘッダーから、つなぐ人を決める。
type Authenticator struct {
	// verifier は、ログインの access token の検証。
	verifier AccessTokenVerifier

	// signer は、API トークンの検証(nil なら、API トークンは全て拒否する)。
	signer *apitoken.Signer

	// checker は、API トークンの失効の確認。
	checker ActiveChecker
}

// NewAuthenticator は、Authenticator を作る。
//
// 引数:
//   - verifier: ログインの access token の検証。
//   - signer: API トークンの検証(nil なら、API トークンは使えない)。
//   - checker: API トークンの失効の確認。
//
// 戻り値:
//   - 作った Authenticator。
func NewAuthenticator(verifier AccessTokenVerifier, signer *apitoken.Signer, checker ActiveChecker) *Authenticator {
	// 受け取ったものを保持する。
	return &Authenticator{verifier: verifier, signer: signer, checker: checker}
}

// Authenticate は、要求の Authorization ヘッダー(Bearer)から、つなぐ人を決める。
//
// トークンは、URL には載せない(ログや履歴に残るため)。ヘッダーだけを見る。
// 接頭辞 "lkt_" は API トークン(署名・期限・失効を確かめる)、それ以外は、ログインの access token。
// API トークンの権限(scope、対象)の判定は、ここではしない(deploy が決まってから、service が行う)。
//
// 引数:
//   - request: HTTP の要求。
//
// 戻り値:
//   - 認証できた人。できなければ ErrUnauthorized。
func (authenticator *Authenticator) Authenticate(request *http.Request) (Principal, error) {
	// ヘッダーから、トークンを取り出す。
	scheme, tokenText, found := strings.Cut(request.Header.Get("Authorization"), " ")
	tokenText = strings.TrimSpace(tokenText)
	if !found || !strings.EqualFold(scheme, "Bearer") || tokenText == "" {
		return Principal{}, ErrUnauthorized
	}
	// 接頭辞で、API トークンかを見分ける。
	if strings.HasPrefix(tokenText, apitoken.Prefix) {
		return authenticator.authenticateAPIToken(request.Context(), tokenText)
	}
	// ログインの access token を検証する。
	claims, verifyError := authenticator.verifier.Verify(request.Context(), tokenText)
	if verifyError != nil {
		return Principal{}, ErrUnauthorized
	}
	return Principal{UserID: claims.Subject}, nil
}

// authenticateAPIToken は、API トークンの署名・期限・失効を確かめる。
//
// 引数:
//   - requestContext: キャンセルや期限を伝える context。
//   - tokenText: 接頭辞つきのトークン。
//
// 戻り値:
//   - 認証できた人。できなければ ErrUnauthorized。
func (authenticator *Authenticator) authenticateAPIToken(requestContext context.Context, tokenText string) (Principal, error) {
	// 署名の秘密が無いときは、API トークンを受け付けない。
	if authenticator.signer == nil {
		return Principal{}, ErrUnauthorized
	}
	// 署名と期限を確かめる。
	claims, parseError := authenticator.signer.Parse(tokenText)
	if parseError != nil {
		return Principal{}, ErrUnauthorized
	}
	// 失効していないことを確かめる(確認できないときも、通さない)。
	active, checkError := authenticator.checker.IsActive(requestContext, claims.ID)
	if checkError != nil || !active {
		return Principal{}, ErrUnauthorized
	}
	return Principal{UserID: claims.Subject, APIToken: claims}, nil
}
