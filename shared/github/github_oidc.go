package github

import (
	"context"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"regexp"
	"strconv"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const (
	// ActionsIssuer は、GitHub Actions の OIDC token の発行者。
	ActionsIssuer = "https://token.actions.githubusercontent.com"
	// actionsJWKSURL は、署名を確かめる公開鍵の一覧。
	actionsJWKSURL = ActionsIssuer + "/.well-known/jwks"
	// keyRefetchInterval は、公開鍵を取り直す間隔の下限(知らない kid を送りつけられても、取得を繰り返さない)。
	keyRefetchInterval = time.Minute
	// maxJWKSBytes は、公開鍵の一覧として読む大きさの上限。
	maxJWKSBytes = 256 * 1024
)

// ErrInvalidActionsToken は、GitHub Actions の token として認められないときのエラー。
var ErrInvalidActionsToken = errors.New("GitHub Actions の token が正しくありません")

// ActionsClaims は、確かめた token から使う内容。
type ActionsClaims struct {
	// RepositoryID は、実行したリポジトリの GitHub の中の番号。
	RepositoryID int64
	// WorkflowRef は、実行した workflow の「所有者/名前/パス@ref」。
	WorkflowRef string
}

// actionsTokenClaims は、token の中身。
type actionsTokenClaims struct {
	jwt.RegisteredClaims
	// RepositoryID は、文字列で入る。
	RepositoryID string `json:"repository_id"`
	// WorkflowRef は、実行した workflow。
	WorkflowRef string `json:"workflow_ref"`
}

// ActionsVerifier は、GitHub Actions の OIDC token を確かめる。公開鍵は、取得して覚えておく。
type ActionsVerifier struct {
	// audience は、token の宛先として認める値(この launchs の公開 URL)。
	audience string
	// jwksURL は、公開鍵の取得先。
	jwksURL string
	// httpClient は、公開鍵の取得に使う。
	httpClient *http.Client
	// now は、現在の時刻。
	now func() time.Time

	// mutex は、下の 2 つの値を守る。
	mutex sync.Mutex
	// keys は、kid ごとの公開鍵。
	keys map[string]*rsa.PublicKey
	// attemptedAt は、最後に取得を試みた時刻。
	attemptedAt time.Time
}

// NewActionsVerifier は、ActionsVerifier を作る(ここでは、取得しない)。
//
// 引数:
//   - audience: token の宛先として認める値。
//   - jwksURL: 公開鍵の取得先(空なら GitHub。試験で差し替える)。
//
// 戻り値:
//   - 作った ActionsVerifier。
func NewActionsVerifier(audience string, jwksURL string) *ActionsVerifier {
	// 指定が無ければ、GitHub の公開鍵を使う。
	if jwksURL == "" {
		jwksURL = actionsJWKSURL
	}
	// 空のキャッシュで返す。
	return &ActionsVerifier{audience: audience, jwksURL: jwksURL, httpClient: &http.Client{Timeout: requestTimeout}, now: time.Now, keys: map[string]*rsa.PublicKey{}}
}

// Verify は、token の署名、発行者、宛先、期限を確かめて、中身を返す。
//
// 引数:
//   - requestContext: 公開鍵の取得の中断に使う。
//   - token: OIDC token。
//
// 戻り値:
//   - 使う内容。認められなければ ErrInvalidActionsToken。
func (verifier *ActionsVerifier) Verify(requestContext context.Context, token string) (ActionsClaims, error) {
	// 宛先が決まっていなければ、確かめられないので、全て断る。
	if verifier.audience == "" {
		return ActionsClaims{}, ErrInvalidActionsToken
	}
	// 署名の方式は RS256 だけを認め、発行者、宛先、期限を必須にする。
	var claims actionsTokenClaims
	parser := jwt.NewParser(jwt.WithValidMethods([]string{"RS256"}), jwt.WithIssuer(ActionsIssuer), jwt.WithAudience(verifier.audience),
		jwt.WithExpirationRequired(), jwt.WithTimeFunc(verifier.now), jwt.WithLeeway(time.Minute))
	_, parseError := parser.ParseWithClaims(token, &claims, func(parsed *jwt.Token) (any, error) {
		// token の kid に合う公開鍵を返す。
		keyID, _ := parsed.Header["kid"].(string)
		return verifier.key(requestContext, keyID)
	})
	if parseError != nil {
		return ActionsClaims{}, fmt.Errorf("%w: %v", ErrInvalidActionsToken, parseError)
	}
	// リポジトリの番号は、正の整数。
	repositoryID, numberError := strconv.ParseInt(claims.RepositoryID, 10, 64)
	if numberError != nil || repositoryID <= 0 {
		return ActionsClaims{}, ErrInvalidActionsToken
	}
	return ActionsClaims{RepositoryID: repositoryID, WorkflowRef: claims.WorkflowRef}, nil
}

// managedWorkflowRef は、launchs が差し込む workflow の参照の形。
var managedWorkflowRef = regexp.MustCompile(`/\.github/workflows/([a-z0-9][a-z0-9-]{0,30}-)?launchs\.yml@`)

// FromManagedWorkflow は、launchs が差し込んだ場所の workflow から実行されたかを返す。
//
// 戻り値:
//   - そうなら true。
func (claims ActionsClaims) FromManagedWorkflow() bool {
	// 「所有者/名前/.github/workflows/launchs.yml@ref」か、「…/<ID>-launchs.yml@ref」の形。
	// token の宛先は、この launchs の URL だけなので、ほかのインスタンスの workflow の token は、宛先の確認で断られる。
	return managedWorkflowRef.MatchString(claims.WorkflowRef)
}

// key は、kid の公開鍵を返す。覚えていなければ、間隔を空けて取り直す。
//
// 引数:
//   - requestContext: 取得の中断に使う。
//   - keyID: 鍵の番号。
//
// 戻り値:
//   - 公開鍵。無ければエラー。
func (verifier *ActionsVerifier) key(requestContext context.Context, keyID string) (*rsa.PublicKey, error) {
	// 取得も含めて、1 つずつ行う。
	verifier.mutex.Lock()
	defer verifier.mutex.Unlock()
	if key, found := verifier.keys[keyID]; found {
		return key, nil
	}
	// 直前に試みていれば、取り直さない。
	if !verifier.attemptedAt.IsZero() && verifier.now().Sub(verifier.attemptedAt) < keyRefetchInterval {
		return nil, ErrInvalidActionsToken
	}
	verifier.attemptedAt = verifier.now()
	// 取得できなければ、覚えている鍵は変えない。
	fetched, fetchError := verifier.fetch(requestContext)
	if fetchError != nil {
		return nil, fetchError
	}
	verifier.keys = fetched
	if key, found := verifier.keys[keyID]; found {
		return key, nil
	}
	return nil, ErrInvalidActionsToken
}

// fetch は、公開鍵の一覧を取得する。
//
// 引数:
//   - requestContext: 中断に使う。
//
// 戻り値:
//   - kid ごとの公開鍵。使える鍵が無ければエラー。
func (verifier *ActionsVerifier) fetch(requestContext context.Context) (map[string]*rsa.PublicKey, error) {
	// 一覧を取得する。
	request, requestError := http.NewRequestWithContext(requestContext, http.MethodGet, verifier.jwksURL, nil)
	if requestError != nil {
		return nil, requestError
	}
	response, doError := verifier.httpClient.Do(request)
	if doError != nil {
		return nil, fmt.Errorf("公開鍵を取得できませんでした: %w", doError)
	}
	// 本文を閉じる。
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("公開鍵の取得が %d を返しました", response.StatusCode)
	}
	// 大きさの上限を付けて読む。
	var set struct {
		Keys []struct {
			KeyType  string `json:"kty"`
			KeyID    string `json:"kid"`
			Modulus  string `json:"n"`
			Exponent string `json:"e"`
		} `json:"keys"`
	}
	if decodeError := json.NewDecoder(http.MaxBytesReader(nil, response.Body, maxJWKSBytes)).Decode(&set); decodeError != nil {
		return nil, fmt.Errorf("公開鍵を解釈できませんでした: %w", decodeError)
	}
	// RSA の鍵だけを取り出す。
	keys := map[string]*rsa.PublicKey{}
	for _, item := range set.Keys {
		modulus, modulusError := base64.RawURLEncoding.DecodeString(item.Modulus)
		exponent, exponentError := base64.RawURLEncoding.DecodeString(item.Exponent)
		// 壊れた鍵は、飛ばす。
		if item.KeyType != "RSA" || item.KeyID == "" || modulusError != nil || exponentError != nil || len(modulus) == 0 || len(exponent) == 0 {
			continue
		}
		keys[item.KeyID] = &rsa.PublicKey{N: new(big.Int).SetBytes(modulus), E: int(new(big.Int).SetBytes(exponent).Int64())}
	}
	if len(keys) == 0 {
		return nil, errors.New("使える公開鍵がありません")
	}
	return keys, nil
}
