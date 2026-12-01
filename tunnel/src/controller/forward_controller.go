// Package controller は、tunnel の HTTP の入り口(認証、WebSocket へのアップグレード、エラーの返し方)を持つ。
package controller

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/coder/websocket"

	"launchs/shared/apperror"
	"launchs/shared/model"
	"launchs/tunnel/src/authn"
	"launchs/tunnel/src/service"
)

const (
	// subprotocol は、WebSocket のサブプロトコルの名前(使えない版に、気づくための印)。
	subprotocol = "launchs.tunnel.v1"

	// maxFrameBytes は、WebSocket の 1 フレームの大きさの上限。
	maxFrameBytes = 1 << 20

	// maxCloseReasonBytes は、WebSocket を閉じるときに添える理由の長さの上限(仕様で 123 バイト)。
	maxCloseReasonBytes = 120
)

// ForwardController は、forward(Pod のポートへの中継)の HTTP の入り口。
type ForwardController struct {
	authenticator *authn.Authenticator
	service       *service.ForwardService

	// enabled が false なら、つなぐ要求は、全て 503 で断る。
	enabled bool

	// pingInterval は、WebSocket の ping を送る間隔。
	pingInterval time.Duration

	// serveContext は、サーバーを止める合図を伝える context。切れると、続いている接続も閉じる。
	serveContext context.Context
}

// NewForwardController は、ForwardController を作る。
//
// 引数:
//   - serveContext: サーバーを止める合図を伝える context。
//   - authenticator: 認証。
//   - forwardService: 中継の本体。
//   - enabled: 機能を使うか。
//   - pingInterval: ping を送る間隔。
//
// 戻り値:
//   - 作った ForwardController。
func NewForwardController(serveContext context.Context, authenticator *authn.Authenticator, forwardService *service.ForwardService, enabled bool, pingInterval time.Duration) *ForwardController {
	// 受け取ったものを保持する。
	return &ForwardController{serveContext: serveContext, authenticator: authenticator, service: forwardService, enabled: enabled, pingInterval: pingInterval}
}

// Forward は、GET /tunnel/v1/deploy/{deployId}/forward?port=3306[&pod=名前] を処理する。
//
// 処理の流れ: 機能が有効か → 認証 → ポートと Pod の指定を読む → つなげるかの確認と記録の開始(失敗は、JSON のエラー)
// → WebSocket にアップグレード → ping を送りながら、Pod のポートと中継する → 終わったら、閉じて記録する。
// WebSocket の中は、バイナリのフレームの生のバイト列(チャンネルなし)。
//
// 引数:
//   - writer: HTTP の応答。
//   - request: HTTP の要求。
func (controller *ForwardController) Forward(writer http.ResponseWriter, request *http.Request) {
	// 機能が止められているときは、503 を返す。
	if !controller.enabled {
		writeError(writer, apperror.New(apperror.KindUnavailable, "この機能は、いま止められています"))
		return
	}
	// 認証する。
	principal, authenticateError := controller.authenticator.Authenticate(request)
	if authenticateError != nil {
		writeError(writer, authenticateError)
		return
	}
	// ポートを読む(必須)。
	port, portError := strconv.Atoi(request.URL.Query().Get("port"))
	if portError != nil {
		writeError(writer, apperror.New(apperror.KindInvalidRequest, "port に、Pod の中のポート番号を指定してください(例: ?port=3306)"))
		return
	}
	// つなげるかを確かめて、記録を始める。
	session, openError := controller.service.Open(request.Context(), service.ForwardRequest{
		Principal: principal, DeployID: request.PathValue("deployId"), Port: port, PodName: request.URL.Query().Get("pod"), ClientIP: clientIP(request),
	})
	if openError != nil {
		writeError(writer, openError)
		return
	}
	// WebSocket にアップグレードする(同じ出どころの確認は、ライブラリの既定に任せる。CLI やツールは Origin を付けない)。
	connection, acceptError := websocket.Accept(writer, request, &websocket.AcceptOptions{Subprotocols: []string{subprotocol}})
	if acceptError != nil {
		session.Abort(model.TunnelCloseServerError)
		return
	}
	connection.SetReadLimit(maxFrameBytes)
	// 止める合図で閉じる context を作り、ping を始める(Cloudflare は、無通信が約 100 秒で切るため)。
	connectionContext, cancel := context.WithCancel(controller.serveContext)
	defer cancel()
	go controller.keepAlive(connectionContext, connection)
	// Pod のポートと中継する。
	client := websocket.NetConn(connectionContext, connection, websocket.MessageBinary)
	if runError := session.Run(connectionContext, client); runError != nil {
		// つなげなかったときは、理由を添えて閉じる。
		_ = connection.Close(websocket.StatusInternalError, truncate(runError.Error(), maxCloseReasonBytes))
	}
}

// keepAlive は、一定の間隔で ping を送る。応答が無い(切れている)ときは、context を使う側が、読み書きの失敗で気づく。
//
// 引数:
//   - connectionContext: 接続の寿命を伝える context。切れたら止まる。
//   - connection: WebSocket の接続。
func (controller *ForwardController) keepAlive(connectionContext context.Context, connection *websocket.Conn) {
	// 一定の間隔で、ping を送る。
	ticker := time.NewTicker(controller.pingInterval)
	defer ticker.Stop()
	for {
		select {
		case <-connectionContext.Done():
			return
		case <-ticker.C:
			// 応答を待つ時間は、間隔と同じにする(応答が無ければ、接続を閉じる)。
			pingContext, cancel := context.WithTimeout(connectionContext, controller.pingInterval)
			pingError := connection.Ping(pingContext)
			cancel()
			if pingError != nil {
				_ = connection.CloseNow()
				return
			}
		}
	}
}

// clientIP は、接続元の IP アドレスを返す(Traefik と launchs-edge が直した X-Real-Ip を、先に見る)。
//
// 引数:
//   - request: HTTP の要求。
//
// 戻り値:
//   - IP アドレス(分からなければ空)。
func clientIP(request *http.Request) string {
	// X-Real-Ip があれば、それを使う。
	if realIP := strings.TrimSpace(request.Header.Get("X-Real-Ip")); realIP != "" {
		return realIP
	}
	// なければ、接続の相手のアドレスから、ポートを除く。
	host, _, splitError := net.SplitHostPort(request.RemoteAddr)
	if splitError != nil {
		return request.RemoteAddr
	}
	return host
}

// truncate は、文字列を、バイト数の上限に収める(日本語の文字の途中で切らない)。
//
// 引数:
//   - text: 元の文字列。
//   - maxBytes: バイト数の上限。
//
// 戻り値:
//   - 収めた文字列。
func truncate(text string, maxBytes int) string {
	// 上限以内なら、そのまま返す。
	if len(text) <= maxBytes {
		return text
	}
	// 文字の境目まで戻って、切る。
	cut := maxBytes
	for cut > 0 && !utf8.RuneStart(text[cut]) {
		cut--
	}
	return text[:cut]
}

// writeError は、エラーを、共通ルールの形(JSON)で返す。
//
// 引数:
//   - writer: HTTP の応答。
//   - err: 返すエラー(apperror でなければ、500 の一般的な文章にする)。
func writeError(writer http.ResponseWriter, err error) {
	// 種類から、ステータスとボディを決める。
	status, body := apperror.Describe(err)
	writer.Header().Set("Content-Type", "application/json; charset=utf-8")
	writer.Header().Set("Cache-Control", "no-store")
	writer.WriteHeader(status)
	if encodeError := json.NewEncoder(writer).Encode(body); encodeError != nil && !errors.Is(encodeError, http.ErrHandlerTimeout) {
		return
	}
}
