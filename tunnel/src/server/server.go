// Package server は、tunnel の HTTP サーバーを組み立てる。
package server

import (
	"net/http"
	"time"

	"launchs/tunnel/src/controller"
)

// New は、tunnel の HTTP サーバーを組み立てる(起動は呼び出し側)。
//
// 受け付けるパス: GET /healthz(死活)と、GET /tunnel/v1/deploy/{deployId}/forward。
// 書き込みの時間切れは設けない(WebSocket は、長く続くため。最長の時間は、service が決める)。
//
// 引数:
//   - address: 待ち受けるアドレス。
//   - forwardController: forward の入り口。
//
// 戻り値:
//   - 組み立てた http.Server。
func New(address string, forwardController *controller.ForwardController) *http.Server {
	// 経路を登録する。
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(writer http.ResponseWriter, _ *http.Request) {
		// 動いていることだけを返す。
		writer.WriteHeader(http.StatusOK)
		_, _ = writer.Write([]byte("ok"))
	})
	mux.HandleFunc("GET /tunnel/v1/deploy/{deployId}/forward", forwardController.Forward)
	// ヘッダーを読む時間にだけ、上限を設ける(遅い接続で、塞がれないように)。
	return &http.Server{Addr: address, Handler: mux, ReadHeaderTimeout: 10 * time.Second}
}
