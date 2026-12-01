package authn

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"launchs/shared/apitoken"
	"launchs/shared/jwtverify"
)

// stubVerifier は、試験用の、ログインの access token の検証。「login」だけを user-a として通す。
type stubVerifier struct{}

// Verify は、「login」なら user-a の claims を返す。
func (stubVerifier) Verify(_ context.Context, tokenText string) (*jwtverify.Claims, error) {
	// 決まったトークンだけを通す。
	if tokenText != "login" {
		return nil, jwtverify.ErrInvalidToken
	}
	claims := &jwtverify.Claims{}
	claims.Subject = "user-a"
	return claims, nil
}

// stubChecker は、試験用の失効の確認。active が false なら、失効しているものとして扱う。
type stubChecker struct{ active bool }

// IsActive は、active の値を返す。
func (checker stubChecker) IsActive(context.Context, string) (bool, error) {
	return checker.active, nil
}

// requestWith は、Authorization ヘッダーを付けた要求を作る。
func requestWith(header string) *http.Request {
	// ヘッダーが空なら、付けない。
	request, _ := http.NewRequest(http.MethodGet, "http://example.com/", nil)
	if header != "" {
		request.Header.Set("Authorization", header)
	}
	return request
}

// TestAuthenticate は、ログインのトークンと API トークンの、通る・通らないを確認する。
func TestAuthenticate(testingT *testing.T) {
	// 署名の部品と、API トークンを用意する。
	signer, signerError := apitoken.NewSigner([]byte(strings.Repeat("k", 64)), nil)
	if signerError != nil {
		testingT.Fatalf("Signer を作れるはず: %v", signerError)
	}
	expires := time.Now().Add(time.Hour)
	token, _ := signer.Issue("apitoken-1", "user-b", []string{apitoken.ScopeShell}, nil, nil, time.Now().Truncate(time.Second), &expires)
	// 表のとおりに、確かめる。
	cases := []struct {
		name       string
		header     string
		authn      *Authenticator
		wantUser   string
		wantAPIKey bool
		wantOK     bool
	}{
		{"ログインのトークン", "Bearer login", NewAuthenticator(stubVerifier{}, signer, stubChecker{active: true}), "user-a", false, true},
		{"Bearer は、大文字小文字を問わない", "bearer login", NewAuthenticator(stubVerifier{}, signer, stubChecker{active: true}), "user-a", false, true},
		{"API トークン", "Bearer " + token, NewAuthenticator(stubVerifier{}, signer, stubChecker{active: true}), "user-b", true, true},
		{"失効した API トークン", "Bearer " + token, NewAuthenticator(stubVerifier{}, signer, stubChecker{active: false}), "", false, false},
		{"秘密が無いと、API トークンは通らない", "Bearer " + token, NewAuthenticator(stubVerifier{}, nil, stubChecker{active: true}), "", false, false},
		{"ヘッダーなし", "", NewAuthenticator(stubVerifier{}, signer, stubChecker{active: true}), "", false, false},
		{"Bearer でない", "Basic abc", NewAuthenticator(stubVerifier{}, signer, stubChecker{active: true}), "", false, false},
		{"空のトークン", "Bearer ", NewAuthenticator(stubVerifier{}, signer, stubChecker{active: true}), "", false, false},
		{"知らないログインのトークン", "Bearer nope", NewAuthenticator(stubVerifier{}, signer, stubChecker{active: true}), "", false, false},
	}
	for _, testCase := range cases {
		principal, authenticateError := testCase.authn.Authenticate(requestWith(testCase.header))
		if (authenticateError == nil) != testCase.wantOK {
			testingT.Errorf("%s: 結果が違う(err=%v)", testCase.name, authenticateError)
			continue
		}
		if testCase.wantOK && (principal.UserID != testCase.wantUser || (principal.APIToken != nil) != testCase.wantAPIKey) {
			testingT.Errorf("%s: 中身が違う: %+v", testCase.name, principal)
		}
	}
}

// TestTokenID は、API トークンのときだけ、ID が返ることを確認する。
func TestTokenID(testingT *testing.T) {
	// ログインのトークンは、空。
	if (Principal{UserID: "user-a"}).TokenID() != "" {
		testingT.Fatal("ログインのトークンの ID は、空のはず")
	}
	// API トークンは、その ID。
	claims := &apitoken.Claims{}
	claims.ID = "apitoken-7"
	if (Principal{UserID: "user-a", APIToken: claims}).TokenID() != "apitoken-7" {
		testingT.Fatal("API トークンの ID が返るはず")
	}
}
