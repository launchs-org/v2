package controller

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"

	"launchs/shared/apitoken"
	"launchs/shared/apperror"
	"launchs/shared/jwtverify"
	"launchs/shared/model"
	"launchs/tunnel/src/authn"
	"launchs/tunnel/src/connector"
	"launchs/tunnel/src/service"
)

// fakeConnector は、試験用の Connector。Pod は常に 1 つあり、つなぐと、受け取ったものを、そのまま返す(エコー)相手につながる。
type fakeConnector struct {
	// findError が nil でなければ、FindPod が、このエラーを返す。
	findError error

	// dialError が nil でなければ、Dial が、このエラーを返す。
	dialError error
}

// FindPod は、findError があればそれを、なければ「pod-1」を返す。
func (fake *fakeConnector) FindPod(_ context.Context, _ string, _ string, podName string) (string, error) {
	// エラーの指定があれば、それを返す。
	if fake.findError != nil {
		return "", fake.findError
	}
	// 名前の指定があれば、それを返す。
	if podName != "" {
		return podName, nil
	}
	return "pod-1", nil
}

// Dial は、dialError があればそれを、なければ、エコーの相手につないだ接続を返す。
func (fake *fakeConnector) Dial(_ context.Context, _ string, _ string, _ int) (net.Conn, error) {
	// エラーの指定があれば、それを返す。
	if fake.dialError != nil {
		return nil, fake.dialError
	}
	// 2 つの端がつながった接続を作り、片方を、エコーの相手にする。
	podSide, tunnelSide := net.Pipe()
	go func() {
		// 受け取ったものを、そのまま返す(閉じられるまで)。
		_, _ = io.Copy(podSide, podSide)
		_ = podSide.Close()
	}()
	return tunnelSide, nil
}

// fakeDeploys は、試験用の deploy の置き場。
type fakeDeploys struct {
	deploys map[string]model.Deploy
}

// FindByID は、持ち主が合う deploy を返す(他人の deploy は、not_found)。
func (fake *fakeDeploys) FindByID(_ context.Context, userID string, deployID string) (model.Deploy, error) {
	// 持ち主が合わなければ、無いものとして扱う。
	deploy, exists := fake.deploys[deployID]
	if !exists || deploy.UserID != userID {
		return model.Deploy{}, apperror.New(apperror.KindNotFound, "deploy が見つかりません")
	}
	return deploy, nil
}

// fakeStore は、試験用の、セッションの記録の置き場。
type fakeStore struct {
	mutex    sync.Mutex
	sessions map[string]*model.TunnelSession
	finished chan struct{}
}

// Start は、記録を足す。
func (store *fakeStore) Start(_ context.Context, session *model.TunnelSession) error {
	// 排他して、コピーを保存する。
	store.mutex.Lock()
	defer store.mutex.Unlock()
	copied := *session
	store.sessions[session.ID] = &copied
	return nil
}

// Finish は、記録を閉じる。閉じたことを、finished で知らせる。
func (store *fakeStore) Finish(_ context.Context, sessionID string, endedAt time.Time, bytesIn int64, bytesOut int64, reason string) error {
	// 排他して、更新する。
	store.mutex.Lock()
	defer store.mutex.Unlock()
	session := store.sessions[sessionID]
	session.EndedAt, session.BytesIn, session.BytesOut, session.CloseReason = &endedAt, bytesIn, bytesOut, reason
	store.finished <- struct{}{}
	return nil
}

// only は、記録が 1 件だけあることを確かめて、返す。
func (store *fakeStore) only(testingT *testing.T) model.TunnelSession {
	// 排他して、1 件だけを取り出す。
	store.mutex.Lock()
	defer store.mutex.Unlock()
	if len(store.sessions) != 1 {
		testingT.Fatalf("記録は 1 件のはず: %d 件", len(store.sessions))
	}
	for _, session := range store.sessions {
		return *session
	}
	return model.TunnelSession{}
}

// fakeChecker は、API トークンを、常に有効とみなす。
type fakeChecker struct{}

// IsActive は、常に true を返す。
func (fakeChecker) IsActive(context.Context, string) (bool, error) { return true, nil }

// fakeVerifier は、試験用の、ログインの access token の検証。「login-token」だけを、user-a のものとして通す。
type fakeVerifier struct{}

// Verify は、「login-token」なら user-a の claims を返す。
func (fakeVerifier) Verify(_ context.Context, tokenText string) (*jwtverify.Claims, error) {
	// 決まったトークンだけを通す。
	if tokenText != "login-token" {
		return nil, jwtverify.ErrInvalidToken
	}
	claims := &jwtverify.Claims{}
	claims.Subject = "user-a"
	return claims, nil
}

// fixture は、試験の道具一式。
type fixture struct {
	server    *httptest.Server
	store     *fakeStore
	connector *fakeConnector
	signer    *apitoken.Signer
}

// newFixture は、試験用の tunnel を立てる。
//
// 引数:
//   - testingT: テスト。
//   - options: service の設定(MaxForward などを変えたいときに使う)。
//   - enabled: 機能を使うか。
//
// 戻り値:
//   - 道具一式。
func newFixture(testingT *testing.T, options service.Options, enabled bool) *fixture {
	// 偽の部品と、本物の署名の部品を用意する。
	signer, signerError := apitoken.NewSigner([]byte(strings.Repeat("s", 64)), nil)
	if signerError != nil {
		testingT.Fatalf("Signer を作れるはず: %v", signerError)
	}
	store := &fakeStore{sessions: map[string]*model.TunnelSession{}, finished: make(chan struct{}, 10)}
	podConnector := &fakeConnector{}
	deploys := &fakeDeploys{deploys: map[string]model.Deploy{
		"deploy-1": {ID: "deploy-1", ProjectID: "project-1", UserID: "user-a", Status: model.DeployStatusActive},
		"deploy-2": {ID: "deploy-2", ProjectID: "project-2", UserID: "user-b", Status: model.DeployStatusActive},
	}}
	// 省略された設定に、試験向けの値を入れる。
	if options.MaxForward == 0 {
		options.MaxForward = 5
	}
	if options.MaxDuration == 0 {
		options.MaxDuration = time.Minute
	}
	if options.DialTimeout == 0 {
		options.DialTimeout = time.Second
	}
	forwardService := service.NewForwardService(deploys, store, podConnector, options, slog.New(slog.NewTextHandler(io.Discard, nil)))
	serveContext, cancel := context.WithCancel(context.Background())
	testingT.Cleanup(cancel)
	authenticator := authn.NewAuthenticator(fakeVerifier{}, signer, fakeChecker{})
	forwardController := NewForwardController(serveContext, authenticator, forwardService, enabled, time.Hour)
	// 本物と同じ経路で、サーバーを立てる。
	mux := http.NewServeMux()
	mux.HandleFunc("GET /tunnel/v1/deploy/{deployId}/forward", forwardController.Forward)
	httpServer := httptest.NewServer(mux)
	testingT.Cleanup(httpServer.Close)
	return &fixture{server: httpServer, store: store, connector: podConnector, signer: signer}
}

// issue は、API トークンを作る。
//
// 引数:
//   - scope: 許す操作。
//   - deploys: 対象の deploy(空なら絞らない)。
//
// 戻り値:
//   - 接頭辞つきのトークン。
func (fixture *fixture) issue(testingT *testing.T, scope []string, deploys []string) string {
	// ユーザー user-a のトークンを作る。
	expires := time.Now().Add(time.Hour)
	token, issueError := fixture.signer.Issue("apitoken-1", "user-a", scope, deploys, nil, time.Now().Truncate(time.Second), &expires)
	if issueError != nil {
		testingT.Fatalf("トークンを作れるはず: %v", issueError)
	}
	return token
}

// dial は、forward に WebSocket でつなぐ。
//
// 引数:
//   - path: 「/tunnel/v1/deploy/…/forward?port=…」の形のパス。
//   - token: Bearer のトークン(空なら、ヘッダーを付けない)。
//
// 戻り値:
//   - つながった WebSocket、HTTP の応答、エラー。
func (fixture *fixture) dial(path string, token string) (*websocket.Conn, *http.Response, error) {
	// ヘッダーを作って、つなぐ。
	header := http.Header{}
	if token != "" {
		header.Set("Authorization", "Bearer "+token)
	}
	dialContext, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	return websocket.Dial(dialContext, "ws"+strings.TrimPrefix(fixture.server.URL, "http")+path, &websocket.DialOptions{HTTPHeader: header})
}

// expectStatus は、つなげず、指定のステータスで断られることを確かめる。
func (fixture *fixture) expectStatus(testingT *testing.T, name string, path string, token string, wantStatus int) {
	// つなぐ。
	_, response, dialError := fixture.dial(path, token)
	if dialError == nil {
		testingT.Fatalf("%s: つなげてはいけない", name)
	}
	if response == nil || response.StatusCode != wantStatus {
		testingT.Fatalf("%s: ステータスは %d のはず: %v", name, wantStatus, response)
	}
}

// waitFinished は、記録が閉じられるのを待つ。
func (fixture *fixture) waitFinished(testingT *testing.T) {
	// 閉じた合図を待つ。
	select {
	case <-fixture.store.finished:
	case <-time.After(3 * time.Second):
		testingT.Fatal("記録が閉じられるはず")
	}
}

// TestForwardEchoesAndRecords は、API トークン(shell)でつなぐと、往復でき、終わると、量と理由が記録されることを確認する。
func TestForwardEchoesAndRecords(testingT *testing.T) {
	// shell のトークンで、つなぐ。
	fixture := newFixture(testingT, service.Options{Instance: "tunnel-0"}, true)
	token := fixture.issue(testingT, []string{apitoken.ScopeShell}, []string{"deploy-1"})
	connection, _, dialError := fixture.dial("/tunnel/v1/deploy/deploy-1/forward?port=3306", token)
	if dialError != nil {
		testingT.Fatalf("つなげるはず: %v", dialError)
	}
	// 送ったものが、そのまま返ってくるはず。
	netConn := websocket.NetConn(context.Background(), connection, websocket.MessageBinary)
	if _, writeError := netConn.Write([]byte("hello tunnel")); writeError != nil {
		testingT.Fatalf("書けるはず: %v", writeError)
	}
	buffer := make([]byte, 12)
	if _, readError := io.ReadFull(netConn, buffer); readError != nil || string(buffer) != "hello tunnel" {
		testingT.Fatalf("エコーが返るはず: %q %v", buffer, readError)
	}
	// 閉じると、記録が閉じられ、量と理由が入る。
	_ = netConn.Close()
	fixture.waitFinished(testingT)
	session := fixture.store.only(testingT)
	if session.UserID != "user-a" || session.DeployID != "deploy-1" || session.PodName != "pod-1" || session.Kind != model.TunnelKindForward || session.Detail != "3306" || session.TokenID != "apitoken-1" || session.Instance != "tunnel-0" {
		testingT.Fatalf("記録の中身が違う: %+v", session)
	}
	if session.EndedAt == nil || session.BytesIn != 12 || session.BytesOut != 12 || session.CloseReason != model.TunnelCloseClient {
		testingT.Fatalf("終わりの記録が違う: %+v", session)
	}
}

// TestForwardWithLoginToken は、ログインの access token でも、つなげることを確認する(権限の絞りは、API トークンだけ)。
func TestForwardWithLoginToken(testingT *testing.T) {
	// ログインのトークンでつなぐ。
	fixture := newFixture(testingT, service.Options{}, true)
	connection, _, dialError := fixture.dial("/tunnel/v1/deploy/deploy-1/forward?port=80", "login-token")
	if dialError != nil {
		testingT.Fatalf("つなげるはず: %v", dialError)
	}
	_ = connection.Close(websocket.StatusNormalClosure, "")
	fixture.waitFinished(testingT)
	if session := fixture.store.only(testingT); session.TokenID != "" {
		testingT.Fatalf("ログインのトークンでは、token_id は空のはず: %q", session.TokenID)
	}
}

// TestForwardRejections は、つなげないときの、ステータスを確認する。
func TestForwardRejections(testingT *testing.T) {
	// 道具と、いくつかのトークンを用意する。
	fixture := newFixture(testingT, service.Options{}, true)
	shell := fixture.issue(testingT, []string{apitoken.ScopeShell}, nil)
	writeOnly := fixture.issue(testingT, []string{apitoken.ScopeWrite}, nil)
	otherDeploy := fixture.issue(testingT, []string{apitoken.ScopeShell}, []string{"deploy-9"})
	good := "/tunnel/v1/deploy/deploy-1/forward?port=3306"
	// 表のとおりに、確かめる。
	fixture.expectStatus(testingT, "トークンなし", good, "", http.StatusUnauthorized)
	fixture.expectStatus(testingT, "壊れたトークン", good, "lkt_broken", http.StatusUnauthorized)
	fixture.expectStatus(testingT, "知らないログインのトークン", good, "other", http.StatusUnauthorized)
	fixture.expectStatus(testingT, "write だけでは、つなげない", good, writeOnly, http.StatusForbidden)
	fixture.expectStatus(testingT, "別の deploy に絞ったトークン", good, otherDeploy, http.StatusForbidden)
	fixture.expectStatus(testingT, "他人の deploy は、無いものとして扱う", "/tunnel/v1/deploy/deploy-2/forward?port=3306", shell, http.StatusNotFound)
	fixture.expectStatus(testingT, "ポートが無い", "/tunnel/v1/deploy/deploy-1/forward", shell, http.StatusBadRequest)
	fixture.expectStatus(testingT, "ポートが数でない", "/tunnel/v1/deploy/deploy-1/forward?port=abc", shell, http.StatusBadRequest)
	fixture.expectStatus(testingT, "ポートが範囲外", "/tunnel/v1/deploy/deploy-1/forward?port=70000", shell, http.StatusBadRequest)
	fixture.expectStatus(testingT, "ポートが 0", "/tunnel/v1/deploy/deploy-1/forward?port=0", shell, http.StatusBadRequest)
	// 断られたものは、記録されない。
	fixture.store.mutex.Lock()
	defer fixture.store.mutex.Unlock()
	if len(fixture.store.sessions) != 0 {
		testingT.Fatalf("断ったものは、記録しないはず: %d 件", len(fixture.store.sessions))
	}
}

// TestForwardNoPodAndDisabled は、Pod が無いとき(409)と、機能が止められているとき(503)を確認する。
func TestForwardNoPodAndDisabled(testingT *testing.T) {
	// Pod が無い。
	fixture := newFixture(testingT, service.Options{}, true)
	fixture.connector.findError = connector.ErrNoReadyPod
	fixture.expectStatus(testingT, "Pod が無い", "/tunnel/v1/deploy/deploy-1/forward?port=3306", "login-token", http.StatusConflict)
	// 指定した Pod が、その deploy のものでない。
	fixture.connector.findError = connector.ErrPodNotFound
	fixture.expectStatus(testingT, "指定した Pod が違う", "/tunnel/v1/deploy/deploy-1/forward?port=3306&pod=other", "login-token", http.StatusNotFound)
	// 機能が止められている。
	disabled := newFixture(testingT, service.Options{}, false)
	disabled.expectStatus(testingT, "機能が止められている", "/tunnel/v1/deploy/deploy-1/forward?port=3306", "login-token", http.StatusServiceUnavailable)
	// 認証の前に、止められていることが分かる(トークンがなくても 503)。
	disabled.expectStatus(testingT, "止められているときは、認証の前に断る", "/tunnel/v1/deploy/deploy-1/forward?port=3306", "", http.StatusServiceUnavailable)
}

// TestForwardLimit は、同時につなげる数の上限(429)と、閉じたあとに、また、つなげることを確認する。
func TestForwardLimit(testingT *testing.T) {
	// 上限 1 で、1 つつなぐ。
	fixture := newFixture(testingT, service.Options{MaxForward: 1}, true)
	path := "/tunnel/v1/deploy/deploy-1/forward?port=3306"
	first, _, dialError := fixture.dial(path, "login-token")
	if dialError != nil {
		testingT.Fatalf("1 つ目は、つなげるはず: %v", dialError)
	}
	// 2 つ目は、断られる。
	fixture.expectStatus(testingT, "上限", path, "login-token", http.StatusTooManyRequests)
	// 1 つ目を閉じて、記録が閉じるのを待つと、また、つなげる。
	_ = first.Close(websocket.StatusNormalClosure, "")
	fixture.waitFinished(testingT)
	second, _, secondError := fixture.dial(path, "login-token")
	if secondError != nil {
		testingT.Fatalf("閉じたあとは、つなげるはず: %v", secondError)
	}
	_ = second.Close(websocket.StatusNormalClosure, "")
	fixture.waitFinished(testingT)
}

// TestForwardDialFailure は、Pod のポートにつなげなかったとき、理由つきで閉じられ、記録されることを確認する。
func TestForwardDialFailure(testingT *testing.T) {
	// Pod のポートにつなげない状態にする。
	fixture := newFixture(testingT, service.Options{}, true)
	fixture.connector.dialError = errors.New("connection refused")
	connection, _, dialError := fixture.dial("/tunnel/v1/deploy/deploy-1/forward?port=3306", "login-token")
	if dialError != nil {
		testingT.Fatalf("WebSocket までは、つながるはず: %v", dialError)
	}
	// 読もうとすると、理由つきで閉じられている。
	readContext, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_, _, readError := connection.Read(readContext)
	if websocket.CloseStatus(readError) != websocket.StatusInternalError || !strings.Contains(readError.Error(), "つなげませんでした") {
		testingT.Fatalf("理由つきで閉じられるはず: %v", readError)
	}
	fixture.waitFinished(testingT)
	if session := fixture.store.only(testingT); session.CloseReason != model.TunnelClosePodUnreachable || session.EndedAt == nil {
		testingT.Fatalf("つなげなかった記録のはず: %+v", session)
	}
}

// TestForwardMaxDuration は、最長の時間になると、切られ、理由が記録されることを確認する。
func TestForwardMaxDuration(testingT *testing.T) {
	// 最長 300 ミリ秒でつなぐ。
	fixture := newFixture(testingT, service.Options{MaxDuration: 300 * time.Millisecond}, true)
	connection, _, dialError := fixture.dial("/tunnel/v1/deploy/deploy-1/forward?port=3306", "login-token")
	if dialError != nil {
		testingT.Fatalf("つなげるはず: %v", dialError)
	}
	// 何も送らずに待つと、サーバーが閉じる。
	readContext, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if _, _, readError := connection.Read(readContext); readError == nil {
		testingT.Fatal("最長の時間で、切られるはず")
	}
	fixture.waitFinished(testingT)
	if session := fixture.store.only(testingT); session.CloseReason != model.TunnelCloseMaxDuration {
		testingT.Fatalf("理由は max_duration のはず: %q", session.CloseReason)
	}
}
