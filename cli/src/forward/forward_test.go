package forward

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
)

// TestWebSocketURL は、URL の作り方(http と https の替え、パス、クエリ、不正な URL)を確認する。
func TestWebSocketURL(testingT *testing.T) {
	// 表のとおりに、作る。
	cases := []struct {
		base, pod string
		port      int
		want      string
		fail      bool
	}{
		{"https://launchs.example.com", "", 3306, "wss://launchs.example.com/tunnel/v1/deploy/deploy-1/forward?port=3306", false},
		{"http://localhost:8080/", "", 80, "ws://localhost:8080/tunnel/v1/deploy/deploy-1/forward?port=80", false},
		{"https://launchs.example.com", "web-1", 5432, "wss://launchs.example.com/tunnel/v1/deploy/deploy-1/forward?pod=web-1&port=5432", false},
		{"ftp://example.com", "", 1, "", true},
		{"not a url", "", 1, "", true},
	}
	for _, testCase := range cases {
		got, urlError := WebSocketURL(testCase.base, "deploy-1", testCase.port, testCase.pod)
		if (urlError != nil) != testCase.fail || got != testCase.want {
			testingT.Errorf("%s: 結果が違う: %q %v", testCase.base, got, urlError)
		}
	}
}

// TestListenRelays は、手元の接続が、tunnel の WebSocket を通って、往復することを確認する(トークンは、ヘッダーで送られる)。
func TestListenRelays(testingT *testing.T) {
	// エコーを返す、偽の tunnel を立てる。
	var mutex sync.Mutex
	var seenAuth, seenQuery, seenPath string
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		mutex.Lock()
		seenAuth, seenQuery, seenPath = request.Header.Get("Authorization"), request.URL.RawQuery, request.URL.Path
		mutex.Unlock()
		connection, acceptError := websocket.Accept(writer, request, &websocket.AcceptOptions{Subprotocols: []string{"launchs.tunnel.v1"}})
		if acceptError != nil {
			return
		}
		netConn := websocket.NetConn(request.Context(), connection, websocket.MessageBinary)
		_, _ = io.Copy(netConn, netConn)
		_ = netConn.Close()
	}))
	testingT.Cleanup(server.Close)
	// 手元で待ち受ける(ポートは、空きポート)。
	listener, listenError := Listen(context.Background(), Options{BaseURL: server.URL, Token: "lkt_secret", DeployID: "deploy-1", RemotePort: 3306, ListenAddress: "127.0.0.1:0", PingInterval: time.Hour})
	if listenError != nil {
		testingT.Fatalf("待ち受けられるはず: %v", listenError)
	}
	defer listener.Close()
	// 2 本の接続が、別々に往復する。
	for _, message := range []string{"first", "second connection"} {
		connection, dialError := net.Dial("tcp", listener.Address().String())
		if dialError != nil {
			testingT.Fatalf("手元につなげるはず: %v", dialError)
		}
		if _, writeError := connection.Write([]byte(message)); writeError != nil {
			testingT.Fatalf("書けるはず: %v", writeError)
		}
		buffer := make([]byte, len(message))
		_ = connection.SetReadDeadline(time.Now().Add(3 * time.Second))
		if _, readError := io.ReadFull(connection, buffer); readError != nil || string(buffer) != message {
			testingT.Fatalf("エコーが返るはず: %q %v", buffer, readError)
		}
		_ = connection.Close()
	}
	// トークンは、ヘッダーで送られ、URL には載らない。
	mutex.Lock()
	defer mutex.Unlock()
	if seenAuth != "Bearer lkt_secret" || seenPath != "/tunnel/v1/deploy/deploy-1/forward" || seenQuery != "port=3306" || strings.Contains(seenQuery, "lkt_") {
		testingT.Fatalf("要求が違う: auth=%q path=%q query=%q", seenAuth, seenPath, seenQuery)
	}
}

// TestListenRejectedByServer は、tunnel に断られたとき(401 など)、手元の接続が閉じられることを確認する。
func TestListenRejectedByServer(testingT *testing.T) {
	// 常に 403 を返す、偽の tunnel。
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) { writer.WriteHeader(http.StatusForbidden) }))
	testingT.Cleanup(server.Close)
	listener, listenError := Listen(context.Background(), Options{BaseURL: server.URL, Token: "lkt_x", DeployID: "deploy-1", RemotePort: 80, ListenAddress: "127.0.0.1:0"})
	if listenError != nil {
		testingT.Fatalf("待ち受けられるはず: %v", listenError)
	}
	defer listener.Close()
	// つないでも、すぐ閉じられる(読むと EOF)。
	connection, dialError := net.Dial("tcp", listener.Address().String())
	if dialError != nil {
		testingT.Fatalf("手元には、つなげるはず: %v", dialError)
	}
	defer func() { _ = connection.Close() }()
	_ = connection.SetReadDeadline(time.Now().Add(3 * time.Second))
	if _, readError := connection.Read(make([]byte, 1)); readError != io.EOF {
		testingT.Fatalf("閉じられる(EOF)はず: %v", readError)
	}
}

// TestListenFailsOnBadInput は、URL が不正なとき、待ち受けを始めないことと、使用中のポートが、エラーになることを確認する。
func TestListenFailsOnBadInput(testingT *testing.T) {
	// 不正な URL。
	if _, listenError := Listen(context.Background(), Options{BaseURL: "ftp://x", DeployID: "d", RemotePort: 1, ListenAddress: "127.0.0.1:0"}); listenError == nil {
		testingT.Fatal("不正な URL は、エラーのはず")
	}
	// すでに使われているポート。
	taken, takenError := net.Listen("tcp", "127.0.0.1:0")
	if takenError != nil {
		testingT.Fatal(takenError)
	}
	defer func() { _ = taken.Close() }()
	if _, listenError := Listen(context.Background(), Options{BaseURL: "http://localhost", DeployID: "d", RemotePort: 1, ListenAddress: taken.Addr().String()}); listenError == nil {
		testingT.Fatal("使用中のポートは、エラーのはず")
	}
}

// TestCheckReportsStatus は、Check が、断られた理由(HTTP の状態とメッセージ)を持つエラーを返し、受け入れられれば nil を返すことを確認する。
func TestCheckReportsStatus(testingT *testing.T) {
	// 403 と本文を返す、偽の tunnel。
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusForbidden)
		_, _ = writer.Write([]byte("scope が足りません"))
	}))
	testingT.Cleanup(server.Close)
	checkError := Check(context.Background(), Options{BaseURL: server.URL, Token: "lkt_x", DeployID: "deploy-1", RemotePort: 80})
	var connectError *ConnectError
	if !errors.As(checkError, &connectError) || connectError.Status != http.StatusForbidden || connectError.Message != "scope が足りません" {
		testingT.Fatalf("403 と本文を持つエラーのはず: %#v", checkError)
	}
	// つながらない相手は、状態が 0 のエラー。
	unreachable := Check(context.Background(), Options{BaseURL: "http://127.0.0.1:1", Token: "lkt_x", DeployID: "deploy-1", RemotePort: 80})
	if !errors.As(unreachable, &connectError) || connectError.Status != 0 {
		testingT.Fatalf("状態 0 のエラーのはず: %#v", unreachable)
	}
}

// TestListenReportsDialFailure は、手元の接続を tunnel につなげなかったとき、OnError で理由が知らされることを確認する。
func TestListenReportsDialFailure(testingT *testing.T) {
	// 403 を返す、偽の tunnel。
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) { writer.WriteHeader(http.StatusForbidden) }))
	testingT.Cleanup(server.Close)
	reported := make(chan error, 1)
	listener, listenError := Listen(context.Background(), Options{BaseURL: server.URL, Token: "lkt_x", DeployID: "deploy-1", RemotePort: 80, ListenAddress: "127.0.0.1:0", OnError: func(reason error) { reported <- reason }})
	if listenError != nil {
		testingT.Fatalf("待ち受けられるはず: %v", listenError)
	}
	defer listener.Close()
	connection, dialError := net.Dial("tcp", listener.Address().String())
	if dialError != nil {
		testingT.Fatalf("手元には、つなげるはず: %v", dialError)
	}
	defer func() { _ = connection.Close() }()
	// 理由が、知らされる。
	select {
	case reason := <-reported:
		var connectError *ConnectError
		if !errors.As(reason, &connectError) || connectError.Status != http.StatusForbidden {
			testingT.Fatalf("403 のはず: %v", reason)
		}
	case <-time.After(3 * time.Second):
		testingT.Fatal("理由が、知らされるはず")
	}
}
