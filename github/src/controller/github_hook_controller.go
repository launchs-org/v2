package controller

import (
	"context"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/labstack/echo/v5"

	"launchs/shared/apperror"
	"launchs/shared/github"
)

// ActionsTokenVerifier は、GitHub Actions の OIDC token を確かめる。
type ActionsTokenVerifier interface {
	Verify(requestContext context.Context, token string) (github.ActionsClaims, error)
}

// GitHubBuildNotifier は、リポジトリのアプリに、すぐ見回る合図を残す。
type GitHubBuildNotifier interface {
	Notify(requestContext context.Context, repositoryID int64, now time.Time) error
}

// GitHubHookController は、workflow からの知らせを受ける。
type GitHubHookController struct {
	// verifier は、token の確認。
	verifier ActionsTokenVerifier
	// notifier は、合図の保存先。
	notifier GitHubBuildNotifier
	// logger は、ログの出力先。
	logger *slog.Logger
}

// NewGitHubHookController は、GitHubHookController を作る。
//
// 引数:
//   - verifier: token の確認。
//   - notifier: 合図の保存先。
//   - logger: ログの出力先。
//
// 戻り値:
//   - 作った GitHubHookController。
func NewGitHubHookController(verifier ActionsTokenVerifier, notifier GitHubBuildNotifier, logger *slog.Logger) *GitHubHookController {
	// 依存するものを持たせて返す。
	return &GitHubHookController{verifier: verifier, notifier: notifier, logger: logger}
}

// Build は、ビルドの workflow が終わりかけていることを受け付ける(POST /api/v1/github/hooks/build)。
//
// 認証は、Authorization の GitHub Actions の OIDC token だけ。本文は読まない。
// 状態は書き換えず、そのリポジトリのアプリを、すぐ見回る対象にするだけ。入れ替えは、見回りが行う。
//
// 引数:
//   - echoContext: リクエスト。
//
// 戻り値:
//   - 受け付ければ 202(アプリの有無は、返さない)。token が認められなければ 401。
func (controller *GitHubHookController) Build(echoContext *echo.Context) error {
	// token を取り出す。
	token, found := strings.CutPrefix(echoContext.Request().Header.Get("Authorization"), "Bearer ")
	if !found || token == "" {
		return apperror.New(apperror.KindUnauthorized, "token がありません")
	}
	// 署名、発行者、宛先、期限を確かめる。
	claims, verifyError := controller.verifier.Verify(echoContext.Request().Context(), token)
	if verifyError != nil {
		controller.logger.Warn("workflow の知らせを認められませんでした", "error", verifyError)
		return apperror.New(apperror.KindUnauthorized, "token が正しくありません")
	}
	// launchs が差し込んだ workflow からだけ受け付ける。
	if !claims.FromManagedWorkflow() {
		return apperror.New(apperror.KindUnauthorized, "token が正しくありません")
	}
	// 合図を残す。
	if notifyError := controller.notifier.Notify(echoContext.Request().Context(), claims.RepositoryID, time.Now()); notifyError != nil {
		return notifyError
	}
	return echoContext.NoContent(http.StatusAccepted)
}
