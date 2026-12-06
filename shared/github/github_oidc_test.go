package github

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"errors"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// TestActionsVerifier は、正しい token だけを認め、宛先、発行者、期限、署名の違うものを断ることを確かめる。
func TestActionsVerifier(testingContext *testing.T) {
	// 署名に使う鍵と、別の鍵。
	signingKey, keyError := rsa.GenerateKey(rand.Reader, 2048)
	if keyError != nil {
		testingContext.Fatal(keyError)
	}
	otherKey, otherError := rsa.GenerateKey(rand.Reader, 2048)
	if otherError != nil {
		testingContext.Fatal(otherError)
	}
	// 公開鍵を返す、GitHub の代わり。
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(writer).Encode(map[string]any{"keys": []map[string]string{{
			"kty": "RSA", "kid": "key-1",
			"n": base64.RawURLEncoding.EncodeToString(signingKey.N.Bytes()),
			"e": base64.RawURLEncoding.EncodeToString(big.NewInt(int64(signingKey.E)).Bytes()),
		}}})
	}))
	defer server.Close()
	verifier := NewActionsVerifier("https://launchs.example", server.URL)
	// sign は、正しい中身を一部だけ変えて、署名する。
	sign := func(key *rsa.PrivateKey, change func(jwt.MapClaims)) string {
		claims := jwt.MapClaims{"iss": ActionsIssuer, "aud": "https://launchs.example", "exp": time.Now().Add(5 * time.Minute).Unix(),
			"repository_id": "42", "workflow_ref": "someone/app/.github/workflows/launchs.yml@refs/heads/main"}
		change(claims)
		token := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
		token.Header["kid"] = "key-1"
		signed, signError := token.SignedString(key)
		if signError != nil {
			testingContext.Fatal(signError)
		}
		return signed
	}
	// 正しい token は、通る。
	claims, verifyError := verifier.Verify(context.Background(), sign(signingKey, func(jwt.MapClaims) {}))
	if verifyError != nil || claims.RepositoryID != 42 || !claims.FromManagedWorkflow() {
		testingContext.Fatalf("正しい token を認めませんでした: %+v %v", claims, verifyError)
	}
	// 断るべき token の一覧。
	invalid := map[string]string{
		"宛先が違う":     sign(signingKey, func(claims jwt.MapClaims) { claims["aud"] = "https://other.example" }),
		"発行者が違う":    sign(signingKey, func(claims jwt.MapClaims) { claims["iss"] = "https://other.example" }),
		"期限切れ":      sign(signingKey, func(claims jwt.MapClaims) { claims["exp"] = time.Now().Add(-time.Hour).Unix() }),
		"期限が無い":     sign(signingKey, func(claims jwt.MapClaims) { delete(claims, "exp") }),
		"番号が無い":     sign(signingKey, func(claims jwt.MapClaims) { delete(claims, "repository_id") }),
		"別の鍵の署名":    sign(otherKey, func(jwt.MapClaims) {}),
		"token でない": "abc",
	}
	// どれも断られること。
	for name, token := range invalid {
		if _, invalidError := verifier.Verify(context.Background(), token); !errors.Is(invalidError, ErrInvalidActionsToken) {
			testingContext.Errorf("%s: 受け付けました(%v)", name, invalidError)
		}
	}
	// 別の workflow は、差し込んだものと扱わない。
	if (ActionsClaims{WorkflowRef: "someone/app/.github/workflows/other.yml@refs/heads/main"}).FromManagedWorkflow() {
		testingContext.Error("別の workflow を認めました")
	}
}

// TestRenderWorkflowNotify は、知らせ先があるときだけ、OIDC の権限と、知らせる工程が入ることを確かめる。
func TestRenderWorkflowNotify(testingContext *testing.T) {
	// 対象のリポジトリ。
	repository := Repository{ID: 42, FullName: "Someone/App", DefaultBranch: "main"}
	choice := BuildChoice{Method: BuildMethodRailpack, Context: "."}
	// 知らせ先が無ければ、権限も工程も足さない。
	without, withoutError := RenderWorkflow(repository, nil, choice)
	if withoutError != nil || strings.Contains(without, "id-token") || strings.Contains(without, "name: notify") || strings.Contains(without, "__") {
		testingContext.Fatalf("知らせの工程が入っています: %v", withoutError)
	}
	// 知らせ先があれば、足す。
	choice.NotifyBaseURL = "https://launchs.example"
	with, withError := RenderWorkflow(repository, nil, choice)
	if withError != nil {
		testingContext.Fatal(withError)
	}
	for _, expected := range []string{"      id-token: write\n", "name: notify", "if: always()", "LAUNCHS_URL: 'https://launchs.example'", "/api/v1/github/hooks/build"} {
		if !strings.Contains(with, expected) {
			testingContext.Errorf("%q がありません", expected)
		}
	}
	// 埋め込むと危ない値は、断る。
	choice.NotifyBaseURL = "https://launchs.example'; echo"
	if _, unsafeError := RenderWorkflow(repository, nil, choice); !errors.Is(unsafeError, ErrInvalidBuildChoice) {
		testingContext.Error("危ない知らせ先を受け付けました")
	}
}
