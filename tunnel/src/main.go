// tunnel は、手元の CLI やツールから、deploy の Pod のポートにつなぐ中継(forward)をする(dev-docs/cli.md)。
//
// WebSocket で受けて、k8s の port-forward で、Pod につなぐ。認証は、ログインの access token か、API トークン(scope shell)。
// 状態を持たないので、複数動かせる。誰が、いつ、どこにつないだかは、DB(tunnel_sessions)に残す。
package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"launchs/shared/apitoken"
	sharedconfig "launchs/shared/config"
	"launchs/shared/database"
	"launchs/shared/jwtverify"
	"launchs/shared/k8s"
	"launchs/shared/logger"
	"launchs/shared/repository"
	"launchs/tunnel/src/authn"
	"launchs/tunnel/src/config"
	"launchs/tunnel/src/connector"
	"launchs/tunnel/src/controller"
	"launchs/tunnel/src/server"
	"launchs/tunnel/src/service"
)

const (
	// jwksInitialFetchTimeout は、起動時に、公開鍵(JWKS)を取得するのを待つ時間。
	jwksInitialFetchTimeout = 5 * time.Second

	// shutdownGracePeriod は、止める合図のあと、記録を閉じるために待つ時間。
	shutdownGracePeriod = 10 * time.Second
)

// main は、run を呼んで、失敗したときは、原因を表示して、異常終了する。
func main() {
	// 動かして、失敗したら、標準エラー出力に書いて、終了コード 1 で終わる。
	if runError := run(); runError != nil {
		fmt.Fprintln(os.Stderr, runError)
		os.Exit(1)
	}
}

// run は、設定を読み、サーバーを起動する。停止の合図(SIGINT、SIGTERM)で、続いている接続を閉じて、止まる。
//
// 戻り値:
//   - 起動できなかったときのエラー。正常に止まったときは nil。
func run() error {
	// 設定とロガーを用意する。
	tunnelConfig, configError := config.LoadTunnelConfig(sharedconfig.NewProcessEnvironmentReader())
	if configError != nil {
		return fmt.Errorf("設定を読み込めませんでした: %w", configError)
	}
	appLogger := logger.New(os.Stdout, "tunnel", tunnelConfig.LogLevel)
	// 停止の合図で、終わる context を作る。
	serveContext, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	// データベースに接続する。
	appDatabase, databaseError := database.Open(tunnelConfig.DatabaseURL)
	if databaseError != nil {
		return databaseError
	}
	defer func() { _ = database.Close(appDatabase) }()
	// ログインの access token の公開鍵(JWKS)を、起動時に 1 度取得してみる(失敗しても、要求のときに取得し直す)。
	verifier := jwtverify.New(jwtverify.Options{URL: tunnelConfig.AuthJWKSURL, Logger: appLogger})
	fetchContext, cancelFetch := context.WithTimeout(serveContext, jwksInitialFetchTimeout)
	if fetchError := verifier.Refresh(fetchContext); fetchError != nil {
		appLogger.Warn("起動時に JWKS を取得できなかった(要求のときに、取得し直す)", "error", fetchError)
	}
	cancelFetch()
	// API トークンの検証を用意する(秘密が無ければ、API トークンは使えない)。
	var signer *apitoken.Signer
	if tunnelConfig.APITokenSecret != "" {
		var signerError error
		if signer, signerError = apitoken.NewSigner([]byte(tunnelConfig.APITokenSecret), nil); signerError != nil {
			return fmt.Errorf("API_TOKEN_SECRET が正しくありません: %w", signerError)
		}
	} else {
		appLogger.Warn("API_TOKEN_SECRET が空のため、API トークンでは、つなげません(ログインの access token だけ)")
	}
	// k8s への接続を用意する(none のときは、つなげる Pod が無い、と答える)。
	var podConnector connector.Connector = connector.DisabledConnector{}
	if tunnelConfig.Kubernetes.Access != k8s.AccessNone {
		restConfig, restError := k8s.NewRestConfig(tunnelConfig.Kubernetes)
		if restError != nil {
			return restError
		}
		clientset, clientsetError := k8s.NewClientset(tunnelConfig.Kubernetes)
		if clientsetError != nil {
			return clientsetError
		}
		podConnector = connector.NewKubeConnector(clientset, restConfig)
	} else {
		appLogger.Warn("KUBERNETES_ACCESS=none のため、Pod にはつなげません")
	}
	// 中継の本体と、HTTP の入り口を組み立てる。
	forwardService := service.NewForwardService(repository.NewDeployRepository(appDatabase), repository.NewTunnelSessionRepository(appDatabase), podConnector,
		service.Options{MaxForward: tunnelConfig.MaxForward, MaxDuration: tunnelConfig.MaxDuration, DialTimeout: tunnelConfig.DialTimeout, Instance: tunnelConfig.Instance}, appLogger)
	authenticator := authn.NewAuthenticator(verifier, signer, repository.NewAPITokenRepository(appDatabase))
	httpServer := server.New(tunnelConfig.ListenAddress, controller.NewForwardController(serveContext, authenticator, forwardService, tunnelConfig.Enabled, tunnelConfig.PingInterval))
	// サーバーを別のゴルーチンで動かし、止める合図を待つ。
	serveErrors := make(chan error, 1)
	go func() { serveErrors <- httpServer.ListenAndServe() }()
	appLogger.Info("tunnel を起動する", "address", tunnelConfig.ListenAddress, "enabled", tunnelConfig.Enabled)
	select {
	case serveError := <-serveErrors:
		return serveError
	case <-serveContext.Done():
	}
	// 止める合図: 新しい要求を断る。続いている接続は、serveContext が切れたので、閉じて、記録を残す。
	shutdownContext, cancelShutdown := context.WithTimeout(context.Background(), shutdownGracePeriod)
	defer cancelShutdown()
	if shutdownError := httpServer.Shutdown(shutdownContext); shutdownError != nil && !errors.Is(shutdownError, http.ErrServerClosed) {
		return shutdownError
	}
	// 閉じた接続の記録が済むのを、少し待つ。
	time.Sleep(time.Second)
	return nil
}
