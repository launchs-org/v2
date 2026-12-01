// Package forward は、手元のポートを、launchs の tunnel 経由で、deploy の Pod のポートにつなぐ(dev-docs/cli.md)。
package forward

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
)

// Options は、forward の設定。
type Options struct {
	// BaseURL は、launchs の URL(http か https)。
	BaseURL string

	// Token は、Bearer のトークン(scope shell の API トークン)。
	Token string

	// DeployID は、つなぐ deploy の ID。
	DeployID string

	// RemotePort は、Pod の中のポート番号。
	RemotePort int

	// PodName は、つなぐ Pod の名前(空なら、tunnel が選ぶ)。
	PodName string

	// ListenAddress は、手元で待ち受けるアドレス(例: 127.0.0.1:13306。ポートが 0 なら、空きポートを選ぶ)。
	ListenAddress string

	// UserAgent は、送る User-Agent。
	UserAgent string

	// HTTPClient は、WebSocket の接続に使う HTTP クライアント(nil なら、既定)。
	HTTPClient *http.Client

	// PingInterval は、WebSocket の ping の間隔(0 なら、25 秒)。
	PingInterval time.Duration

	// OnError は、つながってきた接続を、tunnel につなげなかったときに呼ぶ(nil なら、何もしない)。
	// 手元のツールには、「接続が閉じた」としか見えないので、理由を、人に知らせるために使う。
	OnError func(error)
}

// ConnectError は、tunnel の WebSocket を開けなかったときのエラー。サーバーの応答の状態(HTTP のステータス)を持つ。
type ConnectError struct {
	// Status は、サーバーが返した HTTP のステータス(応答が無かったときは 0)。
	Status int

	// Message は、サーバーが返したメッセージ(読めなければ空)。
	Message string

	// Err は、元のエラー。
	Err error
}

// Error は、人が読む文を返す。
func (connectError *ConnectError) Error() string {
	// ステータスとメッセージがあれば、そのまま見せる。
	if connectError.Status != 0 {
		return fmt.Sprintf("tunnel につなげませんでした(HTTP %d %s)", connectError.Status, connectError.Message)
	}
	return fmt.Sprintf("tunnel につなげませんでした: %v", connectError.Err)
}

// Unwrap は、元のエラーを返す。
func (connectError *ConnectError) Unwrap() error { return connectError.Err }

// dial は、tunnel の WebSocket を開く。失敗したときは、応答の状態を持つ ConnectError にする。
//
// 引数:
//   - parent: 親の context。
//   - options: 接続の設定。
//
// 戻り値:
//   - 開いた WebSocket。
//   - 失敗したときのエラー(*ConnectError)。
func dial(parent context.Context, options Options) (*websocket.Conn, error) {
	// 接続先の URL を作る。
	target, urlError := WebSocketURL(options.BaseURL, options.DeployID, options.RemotePort, options.PodName)
	if urlError != nil {
		return nil, &ConnectError{Err: urlError}
	}
	// トークンは、ヘッダーで送る(URL には載せない)。
	header := http.Header{}
	header.Set("Authorization", "Bearer "+options.Token)
	if options.UserAgent != "" {
		header.Set("User-Agent", options.UserAgent)
	}
	dialContext, cancelDial := context.WithTimeout(parent, 20*time.Second)
	defer cancelDial()
	remote, response, dialError := websocket.Dial(dialContext, target, &websocket.DialOptions{HTTPHeader: header, HTTPClient: options.HTTPClient, Subprotocols: []string{"launchs.tunnel.v1"}})
	if dialError != nil {
		connectError := &ConnectError{Err: dialError}
		// 応答があれば、状態と、メッセージ(先頭の一部)を取り出す。
		if response != nil {
			connectError.Status = response.StatusCode
			if response.Body != nil {
				body, _ := io.ReadAll(io.LimitReader(response.Body, 512))
				_ = response.Body.Close()
				connectError.Message = strings.TrimSpace(string(body))
			}
		}
		return nil, connectError
	}
	return remote, nil
}

// Check は、tunnel に、1 回だけつないで、すぐ閉じる(つなげるかの、事前の確認)。
// 権限(scope shell)が無い、deploy が無い、Pod が起動していない、tunnel が無効、などを、待ち受けを始める前に見つけるために使う。
//
// 引数:
//   - parent: 親の context。
//   - options: 接続の設定。
//
// 戻り値:
//   - つなげなければ、*ConnectError。
func Check(parent context.Context, options Options) error {
	// 開いて、すぐ、正常に閉じる。
	remote, dialError := dial(parent, options)
	if dialError != nil {
		return dialError
	}
	_ = remote.Close(websocket.StatusNormalClosure, "check")
	return nil
}

// Listener は、待ち受け中の forward。
type Listener struct {
	options  Options
	listener net.Listener
	wait     sync.WaitGroup
	cancel   context.CancelFunc
	context  context.Context
}

// WebSocketURL は、tunnel の WebSocket の URL を作る(http は ws に、https は wss に替える)。
//
// 引数:
//   - baseURL: launchs の URL。
//   - deployID: deploy の ID。
//   - remotePort: Pod の中のポート番号。
//   - podName: Pod の名前(空なら付けない)。
//
// 戻り値:
//   - 接続する URL。形が正しくなければ、エラー。
func WebSocketURL(baseURL string, deployID string, remotePort int, podName string) (string, error) {
	// URL を読んで、scheme を替える。
	parsed, parseError := url.Parse(strings.TrimRight(baseURL, "/"))
	if parseError != nil || parsed.Host == "" {
		return "", fmt.Errorf("URL が正しくありません: %s", baseURL)
	}
	switch parsed.Scheme {
	case "https":
		parsed.Scheme = "wss"
	case "http":
		parsed.Scheme = "ws"
	default:
		return "", fmt.Errorf("URL は、http か https で始めてください: %s", baseURL)
	}
	parsed.Path = "/tunnel/v1/deploy/" + url.PathEscape(deployID) + "/forward"
	query := url.Values{}
	query.Set("port", fmt.Sprint(remotePort))
	if podName != "" {
		query.Set("pod", podName)
	}
	parsed.RawQuery = query.Encode()
	return parsed.String(), nil
}

// Listen は、手元のアドレスで待ち受けを始める。つながってきた接続ごとに、tunnel の WebSocket を開いて、中継する。
//
// 引数:
//   - parent: 止める合図を伝える context。
//   - options: 設定。
//
// 戻り値:
//   - 待ち受け中の Listener(Close で止める)。
//   - 待ち受けを始められなかったときのエラー。
func Listen(parent context.Context, options Options) (*Listener, error) {
	// WebSocket の URL が作れることを、先に確かめる。
	if _, urlError := WebSocketURL(options.BaseURL, options.DeployID, options.RemotePort, options.PodName); urlError != nil {
		return nil, urlError
	}
	// 手元で待ち受ける。
	listener, listenError := net.Listen("tcp", options.ListenAddress)
	if listenError != nil {
		return nil, fmt.Errorf("手元のポートで待ち受けられませんでした(%s): %w", options.ListenAddress, listenError)
	}
	if options.PingInterval <= 0 {
		options.PingInterval = 25 * time.Second
	}
	childContext, cancel := context.WithCancel(parent)
	forwardListener := &Listener{options: options, listener: listener, cancel: cancel, context: childContext}
	forwardListener.wait.Add(1)
	go forwardListener.acceptLoop()
	return forwardListener, nil
}

// Address は、実際に待ち受けているアドレスを返す(ポートに 0 を指定したときの、選ばれたポートを知るため)。
//
// 戻り値:
//   - 待ち受けているアドレス。
func (forwardListener *Listener) Address() net.Addr { return forwardListener.listener.Addr() }

// Close は、待ち受けを止めて、続いている中継を閉じる。
func (forwardListener *Listener) Close() {
	// 止める合図を出して、待ち受けを閉じ、中継が終わるのを待つ。
	forwardListener.cancel()
	_ = forwardListener.listener.Close()
	forwardListener.wait.Wait()
}

// acceptLoop は、手元の接続を受け付けて、1 本ずつ、中継を始める。
func (forwardListener *Listener) acceptLoop() {
	// 終わるときに、待ちを解く。
	defer forwardListener.wait.Done()
	for {
		connection, acceptError := forwardListener.listener.Accept()
		if acceptError != nil {
			return
		}
		forwardListener.wait.Add(1)
		go func() {
			defer forwardListener.wait.Done()
			forwardListener.serve(connection)
		}()
	}
}

// serve は、手元の接続 1 本を、tunnel の WebSocket につないで、どちらかが閉じるまで中継する。
//
// 引数:
//   - local: 手元の接続。
func (forwardListener *Listener) serve(local net.Conn) {
	// どう終わっても、手元の接続を閉じる。
	defer func() { _ = local.Close() }()
	// WebSocket を開く。開けなければ、理由を知らせて、手元の接続を閉じる。
	remote, dialError := dial(forwardListener.context, forwardListener.options)
	if dialError != nil {
		if forwardListener.options.OnError != nil {
			forwardListener.options.OnError(dialError)
		}
		return
	}
	remote.SetReadLimit(1 << 20)
	// 手元の接続を閉じたら、WebSocket も閉じる。ping で、無通信の切断を避ける。
	connectionContext, cancel := context.WithCancel(forwardListener.context)
	defer cancel()
	go forwardListener.keepAlive(connectionContext, remote)
	remoteConn := websocket.NetConn(connectionContext, remote, websocket.MessageBinary)
	done := make(chan struct{}, 2)
	go func() { _, _ = io.Copy(remoteConn, local); done <- struct{}{} }()
	go func() { _, _ = io.Copy(local, remoteConn); done <- struct{}{} }()
	// どちらかが終わるか、止める合図が来るまで待つ。
	select {
	case <-done:
	case <-connectionContext.Done():
	}
	_ = remoteConn.Close()
}

// keepAlive は、一定の間隔で ping を送る。
//
// 引数:
//   - connectionContext: 接続の寿命を伝える context。
//   - remote: WebSocket の接続。
func (forwardListener *Listener) keepAlive(connectionContext context.Context, remote *websocket.Conn) {
	// 一定の間隔で、ping を送る。
	ticker := time.NewTicker(forwardListener.options.PingInterval)
	defer ticker.Stop()
	for {
		select {
		case <-connectionContext.Done():
			return
		case <-ticker.C:
			pingContext, cancel := context.WithTimeout(connectionContext, forwardListener.options.PingInterval)
			pingError := remote.Ping(pingContext)
			cancel()
			if pingError != nil {
				_ = remote.CloseNow()
				return
			}
		}
	}
}
