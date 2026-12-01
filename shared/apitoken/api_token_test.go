package apitoken

import (
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// testSecret は、テスト用の署名の秘密(64 バイト以上)。
const testSecret = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

// newTestSigner は、テスト用の Signer を作る。
//
// 引数:
//   - testingT: テストの状態。
//   - now: 現在時刻を返す関数。
//
// 戻り値:
//   - 作成した Signer。
func newTestSigner(testingT *testing.T, now func() time.Time) *Signer {
	// 秘密と時計を渡して作り、失敗したらテストを止める。
	signer, signerError := NewSigner([]byte(testSecret), now)
	if signerError != nil {
		testingT.Fatalf("Signer を作れません: %v", signerError)
	}
	return signer
}

// TestNewSignerRejectsShortSecret は、短い秘密を拒否することを確認する。
func TestNewSignerRejectsShortSecret(testingT *testing.T) {
	// 短い秘密で作ると、エラーになるはず。
	if _, signerError := NewSigner([]byte("short"), nil); signerError == nil {
		testingT.Fatal("短い秘密を受け付けた")
	}
}

// TestIssueAndParse は、発行したトークンを、検証して読み戻せることを確認する。
func TestIssueAndParse(testingT *testing.T) {
	// 発行する。
	signer := newTestSigner(testingT, nil)
	tokenText, issueError := signer.Issue("apitoken-1", "user-1", []string{ScopeDeployImage}, []string{"deploy-1"}, nil, time.Now(), nil)
	if issueError != nil {
		testingT.Fatalf("発行できません: %v", issueError)
	}
	// 接頭辞が付くこと。
	if !strings.HasPrefix(tokenText, Prefix) {
		testingT.Fatalf("接頭辞が無い: %s", tokenText)
	}
	// 検証して、claims が戻ること。
	claims, parseError := signer.Parse(tokenText)
	if parseError != nil || claims.Subject != "user-1" || claims.ID != "apitoken-1" || len(claims.Deploys) != 1 {
		testingT.Fatalf("読み戻せない: %+v, %v", claims, parseError)
	}
}

// TestParseRejects は、期限切れ・改ざん・別の秘密・接頭辞なしを拒否することを確認する。
func TestParseRejects(testingT *testing.T) {
	// 過去の期限のトークンを、いまの時計で検証する。
	signer := newTestSigner(testingT, nil)
	past := time.Now().Add(-time.Hour)
	expired, _ := signer.Issue("apitoken-1", "user-1", []string{ScopeRead}, nil, nil, time.Now(), &past)
	valid, _ := signer.Issue("apitoken-2", "user-1", []string{ScopeRead}, nil, nil, time.Now(), nil)
	otherSigner, _ := NewSigner([]byte("fedcba9876543210fedcba9876543210fedcba9876543210fedcba9876543210"), nil)
	otherToken, _ := otherSigner.Issue("apitoken-3", "user-1", []string{ScopeRead}, nil, nil, time.Now(), nil)
	// 同じ秘密で、HS256 や alg=none で作ったトークンも、拒否する(アルゴリズムの差し替え)。
	weakClaims := Claims{Type: TokenType, Scope: []string{ScopeWrite}}
	weakClaims.Subject, weakClaims.ID, weakClaims.Issuer = "user-1", "apitoken-4", Issuer
	hs256Token, _ := jwt.NewWithClaims(jwt.SigningMethodHS256, weakClaims).SignedString([]byte(testSecret))
	noneToken, _ := jwt.NewWithClaims(jwt.SigningMethodNone, weakClaims).SignedString(jwt.UnsafeAllowNoneSignatureType)
	cases := map[string]string{"HS256 への差し替え": Prefix + hs256Token, "alg=none": Prefix + noneToken, "期限切れ": expired, "改ざん": valid[:len(valid)-2] + "xx", "別の秘密": otherToken, "接頭辞なし": strings.TrimPrefix(valid, Prefix)}
	// どれも ErrInvalidToken になるはず。
	for name, tokenText := range cases {
		if _, parseError := signer.Parse(tokenText); parseError != ErrInvalidToken {
			testingT.Errorf("%s を受け付けた: %v", name, parseError)
		}
	}
	// 期限なしは通る。
	if _, parseError := signer.Parse(valid); parseError != nil {
		testingT.Errorf("期限なしを拒否した: %v", parseError)
	}
}

// TestAuthorize は、scope と対象による、許可の判定を確認する。
func TestAuthorize(testingT *testing.T) {
	// 判定したい組み合わせを表にする。
	cases := []struct {
		name      string
		claims    Claims
		method    string
		route     string
		deployID  string
		projectID string
		allowed   bool
	}{
		{"read は GET を許す", Claims{Scope: []string{ScopeRead}}, "GET", "/api/v1/deploy/:deployId", "d1", "", true},
		{"read は PUT を許さない", Claims{Scope: []string{ScopeRead}}, "PUT", "/api/v1/deploy/:deployId/config", "d1", "", false},
		{"write は何でも許す", Claims{Scope: []string{ScopeWrite}}, "DELETE", "/api/v1/deploy/:deployId", "d1", "", true},
		{"deploy:image はイメージの更新を許す", Claims{Scope: []string{ScopeDeployImage}, Deploys: []string{"d1"}}, "PUT", "/api/v1/deploy/:deployId/image", "d1", "", true},
		{"deploy:image は他の操作を許さない", Claims{Scope: []string{ScopeDeployImage}, Deploys: []string{"d1"}}, "GET", "/api/v1/deploy/:deployId", "d1", "", false},
		{"範囲外の deploy は許さない", Claims{Scope: []string{ScopeWrite}, Deploys: []string{"d1"}}, "PUT", "/api/v1/deploy/:deployId/image", "d2", "", false},
		{"絞ったトークンは対象の無い操作を許さない", Claims{Scope: []string{ScopeWrite}, Deploys: []string{"d1"}}, "POST", "/api/v1/deploy", "", "", false},
		{"プロジェクトで絞る", Claims{Scope: []string{ScopeRead}, Projects: []string{"p1"}}, "GET", "/api/v1/projects/:projectId/deploys", "", "p1", true},
		{"shell だけでは、API を何も呼べない", Claims{Scope: []string{ScopeShell}}, "GET", "/api/v1/deploy/:deployId", "d1", "", false},
	}
	// 表の全てを確かめる。
	for _, testCase := range cases {
		authorizeError := testCase.claims.Authorize(testCase.method, testCase.route, testCase.deployID, testCase.projectID)
		if (authorizeError == nil) != testCase.allowed {
			testingT.Errorf("%s: 結果が違う(err=%v)", testCase.name, authorizeError)
		}
	}
}

// TestIssueIsReproducible は、同じ内容と発行の日時で作り直すと、同じトークンになることを確認する。
func TestIssueIsReproducible(testingT *testing.T) {
	// 同じ入力で 2 回作る。
	signer := newTestSigner(testingT, nil)
	issuedAt := time.Now().Truncate(time.Second)
	first, _ := signer.Issue("apitoken-9", "user-1", []string{ScopeDeployImage}, []string{"deploy-1"}, nil, issuedAt, nil)
	second, _ := signer.Issue("apitoken-9", "user-1", []string{ScopeDeployImage}, []string{"deploy-1"}, nil, issuedAt, nil)
	// 文字列が、一致するはず。
	if first != second {
		testingT.Fatal("同じ入力から、同じトークンができない")
	}
}

// TestAuthorizeShell は、shell の scope と対象による、tunnel の許可の判定を確認する。
func TestAuthorizeShell(testingT *testing.T) {
	// 判定したい組み合わせを表にする。
	cases := []struct {
		name      string
		claims    Claims
		deployID  string
		projectID string
		allowed   bool
	}{
		{"shell で、絞っていなければ許す", Claims{Scope: []string{ScopeShell}}, "d1", "p1", true},
		{"write だけでは、つなげない", Claims{Scope: []string{ScopeWrite}}, "d1", "p1", false},
		{"read だけでは、つなげない", Claims{Scope: []string{ScopeRead}}, "d1", "p1", false},
		{"deploy で絞ったとき、その deploy を許す", Claims{Scope: []string{ScopeShell}, Deploys: []string{"d1"}}, "d1", "p1", true},
		{"deploy で絞ったとき、別の deploy を許さない", Claims{Scope: []string{ScopeShell}, Deploys: []string{"d1"}}, "d2", "p1", false},
		{"プロジェクトで絞ったとき、その中の deploy を許す", Claims{Scope: []string{ScopeShell}, Projects: []string{"p1"}}, "d9", "p1", true},
		{"プロジェクトで絞ったとき、別のプロジェクトを許さない", Claims{Scope: []string{ScopeShell}, Projects: []string{"p1"}}, "d9", "p2", false},
		{"write と shell の両方なら許す", Claims{Scope: []string{ScopeWrite, ScopeShell}}, "d1", "p1", true},
	}
	// 表の全てを確かめる。
	for _, testCase := range cases {
		authorizeError := testCase.claims.AuthorizeShell(testCase.deployID, testCase.projectID)
		if (authorizeError == nil) != testCase.allowed {
			testingT.Errorf("%s: 結果が違う(err=%v)", testCase.name, authorizeError)
		}
	}
}
