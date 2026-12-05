// Package server は、GitHub のコンテナの HTTP のルートを組み立てる。
package server

import (
	"log/slog"
	"net/http"

	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"

	"launchs/github/src/controller"
	"launchs/shared/httpmiddleware"
)

// New は、Echo のサーバーを組み立てる。
//
// 引数:
//   - appLogger: ログの出力先。
//   - authentication: ログインの access token を確かめるミドルウェア。
//   - connectionController: 接続と、リポジトリの読み取り。
//   - appController: アプリ。
//   - hookController: workflow からの知らせ。
//
// 戻り値:
//   - 組み立てたサーバー。
func New(appLogger *slog.Logger, authentication echo.MiddlewareFunc, connectionController *controller.GitHubController, appController *controller.GitHubAppController, hookController *controller.GitHubHookController) *echo.Echo {
	// backend と同じ形式のエラーを返す。
	echoServer := echo.NewWithConfig(echo.Config{Logger: appLogger, HTTPErrorHandler: httpmiddleware.NewErrorHandler(appLogger)})
	echoServer.Use(middleware.RequestID())
	echoServer.Use(httpmiddleware.NewAccessLogMiddleware(appLogger))
	echoServer.Use(middleware.Recover())
	// ヘルスチェックは、認証なし。
	echoServer.GET("/healthz", func(echoContext *echo.Context) error { return echoContext.NoContent(http.StatusOK) })
	// GitHub からの戻り先は、認証のヘッダーが無い(state の署名と Cookie で確かめる)。
	echoServer.GET("/api/v1/github/callback", connectionController.Callback)
	// workflow からの知らせは、GitHub Actions の OIDC token で確かめる。
	echoServer.POST("/api/v1/github/hooks/build", hookController.Build)
	// それ以外は、ログインした利用者だけ。
	group := echoServer.Group("/api/v1/github", authentication)
	group.GET("", connectionController.Status)
	group.DELETE("", connectionController.Disconnect)
	group.POST("/authorize", connectionController.Authorize)
	group.GET("/repositories", connectionController.Repositories)
	group.GET("/source", connectionController.Source)
	group.GET("/apps", appController.List)
	group.POST("/apps", appController.Create)
	group.GET("/apps/:appId", appController.Get)
	group.PATCH("/apps/:appId", appController.Update)
	group.DELETE("/apps/:appId", appController.Delete)
	group.POST("/apps/:appId/retry", appController.Retry)
	return echoServer
}
