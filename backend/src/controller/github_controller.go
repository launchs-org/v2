package controller

import (
	"context"
	"net/http"

	"github.com/labstack/echo/v5"

	"launchs/backend/src/middlewares"
	"launchs/backend/src/service"
	"launchs/shared/apperror"
	"launchs/shared/github"
)

// githubNonceCookie は、許可の往復を、始めたブラウザに結び付ける Cookie の名前。
const githubNonceCookie = "launchs_github_nonce"

// githubCallbackPath は、Cookie を送る範囲。
const githubCallbackPath = "/api/v1/github/callback"

// GitHubUseCase は、controller が使う処理。
type GitHubUseCase interface {
	// Status は、接続の状態を返す。
	Status(requestContext context.Context, userID string) (service.GitHubStatus, error)
	// Authorize は、許可の画面の URL と nonce を返す。
	Authorize(userID string) (string, string, error)
	// Callback は、接続を保存する。
	Callback(requestContext context.Context, code string, state string, nonce string) error
	// Disconnect は、接続を解除する。
	Disconnect(requestContext context.Context, userID string) error
	// Repositories は、リポジトリの一覧を返す。
	Repositories(requestContext context.Context, userID string) ([]github.Repository, error)
	// Source は、構成とイメージ名を返す。
	Source(requestContext context.Context, userID string, fullName string) (github.Source, string, error)
	// Publish は、workflow をコミットする。
	Publish(requestContext context.Context, userID string, fullName string, choice github.BuildChoice) (string, error)
	// Build は、ビルドの状況を返す。
	Build(requestContext context.Context, userID string, fullName string) (service.GitHubBuild, error)
}

// GitHubController は、GitHub の接続とビルドの API。
type GitHubController struct {
	// useCase は、処理の本体。
	useCase GitHubUseCase
}

// NewGitHubController は、GitHubController を作る。
//
// 引数:
//   - useCase: 処理の本体。
//
// 戻り値:
//   - 作った GitHubController。
func NewGitHubController(useCase GitHubUseCase) *GitHubController {
	// 処理を持たせて返す。
	return &GitHubController{useCase: useCase}
}

// loginUserID は、ログインした利用者の ID を返す。API トークンでは使えない
// (利用者の GitHub に書き込む操作を、機械のトークンに許さない)。
//
// 引数:
//   - echoContext: Echo のリクエストの context。
//
// 戻り値:
//   - ユーザー ID。API トークンなら forbidden。
func loginUserID(echoContext *echo.Context) (string, error) {
	// API トークンは断る。
	if middlewares.IsAPITokenRequest(echoContext) {
		return "", apperror.New(apperror.KindForbidden, "GitHub の操作は、API トークンではできません")
	}
	return middlewares.UserIDFrom(echoContext)
}

// githubStatusResponse は、接続の状態の応答。
type githubStatusResponse struct {
	// Available は、サーバーに設定があるか。
	Available bool `json:"available"`
	// Connected は、つないでいるか。
	Connected bool `json:"connected"`
	// Login は、アカウント名。
	Login string `json:"login"`
}

// githubURLResponse は、移動先の応答。
type githubURLResponse struct {
	// URL は、許可の画面。
	URL string `json:"url"`
}

// githubRepositoryResponse は、リポジトリ 1 件の応答。
type githubRepositoryResponse struct {
	// FullName は、「所有者/名前」。
	FullName string `json:"fullName"`
}

// githubFolderResponse は、フォルダー 1 件の応答。
type githubFolderResponse struct {
	// Path は、パス。
	Path string `json:"path"`
	// Kinds は、種類。
	Kinds []string `json:"kinds"`
}

// githubSourceResponse は、構成の応答。
type githubSourceResponse struct {
	// Image は、公開先のイメージ名。
	Image string `json:"image"`
	// Folders は、フォルダー。
	Folders []githubFolderResponse `json:"folders"`
	// Dockerfiles は、Dockerfile のパス。
	Dockerfiles []string `json:"dockerfiles"`
}

// githubPublishRequest は、差し込みの要求。
type githubPublishRequest struct {
	// Repository は、「所有者/名前」。
	Repository string `json:"repository"`
	// Method は、dockerfile か railpack。
	Method string `json:"method"`
	// Context は、フォルダー。
	Context string `json:"context"`
	// Dockerfile は、ファイル。
	Dockerfile string `json:"dockerfile"`
}

// githubRunResponse は、実行 1 件の応答。
type githubRunResponse struct {
	// Status は、進み具合。
	Status string `json:"status"`
	// Conclusion は、結果。
	Conclusion string `json:"conclusion"`
	// URL は、GitHub の画面。
	URL string `json:"url"`
	// Commit は、コミットの SHA。
	Commit string `json:"commit"`
	// CreatedAt は、始まった日時。
	CreatedAt string `json:"createdAt"`
}

// githubBuildResponse は、ビルドの状況の応答。
type githubBuildResponse struct {
	// Image は、公開先のイメージ名。
	Image string `json:"image"`
	// Runs は、直近の実行。
	Runs []githubRunResponse `json:"runs"`
	// Steps は、最新の実行の工程。
	Steps []github.Step `json:"steps"`
	// Pullable は、認証なしで取得できるか。
	Pullable bool `json:"pullable"`
}

// Status は、GET /github のハンドラー。
//
// 引数:
//   - echoContext: Echo のリクエストの context。
//
// 戻り値:
//   - 状態(200)。
func (githubController *GitHubController) Status(echoContext *echo.Context) error {
	// 利用者を確かめる。
	userID, userError := loginUserID(echoContext)
	if userError != nil {
		return userError
	}
	// 状態を返す。
	status, statusError := githubController.useCase.Status(echoContext.Request().Context(), userID)
	if statusError != nil {
		return statusError
	}
	return echoContext.JSON(http.StatusOK, githubStatusResponse{Available: status.Available, Connected: status.Connected, Login: status.Login})
}

// Authorize は、POST /github/authorize のハンドラー。
//
// 引数:
//   - echoContext: Echo のリクエストの context。
//
// 戻り値:
//   - 許可の画面の URL(200)。
//
// 副作用: 照合の Cookie を付ける。
func (githubController *GitHubController) Authorize(echoContext *echo.Context) error {
	// 利用者を確かめる。
	userID, userError := loginUserID(echoContext)
	if userError != nil {
		return userError
	}
	// URL と nonce を作る。
	authorizeURL, nonce, authorizeError := githubController.useCase.Authorize(userID)
	if authorizeError != nil {
		return authorizeError
	}
	// スクリプトから読めない Cookie にする。GitHub から戻る移動で送られるように Lax。
	echoContext.SetCookie(&http.Cookie{Name: githubNonceCookie, Value: nonce, Path: githubCallbackPath, MaxAge: 600, HttpOnly: true, Secure: echoContext.Scheme() == "https", SameSite: http.SameSiteLaxMode})
	return echoContext.JSON(http.StatusOK, githubURLResponse{URL: authorizeURL})
}

// Callback は、GET /github/callback のハンドラー(認証のヘッダーは無い)。結果は `/?github=…` に戻して知らせる。
//
// 引数:
//   - echoContext: Echo のリクエストの context。
//
// 戻り値:
//   - 画面へのリダイレクト(302)。
func (githubController *GitHubController) Callback(echoContext *echo.Context) error {
	// Cookie は 1 回で使い捨てる。
	nonce := ""
	if cookie, cookieError := echoContext.Cookie(githubNonceCookie); cookieError == nil {
		nonce = cookie.Value
	}
	echoContext.SetCookie(&http.Cookie{Name: githubNonceCookie, Path: githubCallbackPath, MaxAge: -1})
	// 許可しなかったとき。
	if echoContext.QueryParam("error") != "" {
		return echoContext.Redirect(http.StatusFound, "/?github=denied")
	}
	// 接続を保存する(理由の文章は、URL に入れない)。
	if callbackError := githubController.useCase.Callback(echoContext.Request().Context(), echoContext.QueryParam("code"), echoContext.QueryParam("state"), nonce); callbackError != nil {
		return echoContext.Redirect(http.StatusFound, "/?github=error")
	}
	return echoContext.Redirect(http.StatusFound, "/?github=connected")
}

// Disconnect は、DELETE /github のハンドラー。
//
// 引数:
//   - echoContext: Echo のリクエストの context。
//
// 戻り値:
//   - 空のオブジェクト(200)。
func (githubController *GitHubController) Disconnect(echoContext *echo.Context) error {
	// 利用者を確かめる。
	userID, userError := loginUserID(echoContext)
	if userError != nil {
		return userError
	}
	// 解除する。
	if disconnectError := githubController.useCase.Disconnect(echoContext.Request().Context(), userID); disconnectError != nil {
		return disconnectError
	}
	return echoContext.JSON(http.StatusOK, struct{}{})
}

// Repositories は、GET /github/repositories のハンドラー。
//
// 引数:
//   - echoContext: Echo のリクエストの context。
//
// 戻り値:
//   - 一覧(200)。
func (githubController *GitHubController) Repositories(echoContext *echo.Context) error {
	// 利用者を確かめる。
	userID, userError := loginUserID(echoContext)
	if userError != nil {
		return userError
	}
	// 一覧を取得する。
	repositories, listError := githubController.useCase.Repositories(echoContext.Request().Context(), userID)
	if listError != nil {
		return listError
	}
	// 応答の形にする。
	items := []githubRepositoryResponse{}
	for _, item := range repositories {
		items = append(items, githubRepositoryResponse{FullName: item.FullName})
	}
	return echoContext.JSON(http.StatusOK, map[string]any{"repositories": items})
}

// Source は、GET /github/source?repository= のハンドラー。
//
// 引数:
//   - echoContext: Echo のリクエストの context。
//
// 戻り値:
//   - 構成(200)。
func (githubController *GitHubController) Source(echoContext *echo.Context) error {
	// 利用者を確かめる。
	userID, userError := loginUserID(echoContext)
	if userError != nil {
		return userError
	}
	// 構成を取得する。
	source, image, sourceError := githubController.useCase.Source(echoContext.Request().Context(), userID, echoContext.QueryParam("repository"))
	if sourceError != nil {
		return sourceError
	}
	// 応答の形にする。
	response := githubSourceResponse{Image: image, Folders: []githubFolderResponse{}, Dockerfiles: source.Dockerfiles}
	for _, folder := range source.Folders {
		response.Folders = append(response.Folders, githubFolderResponse{Path: folder.Path, Kinds: folder.Kinds})
	}
	return echoContext.JSON(http.StatusOK, response)
}

// Publish は、POST /github/workflow のハンドラー。
//
// 引数:
//   - echoContext: Echo のリクエストの context。
//
// 戻り値:
//   - コミットの SHA(200)。
func (githubController *GitHubController) Publish(echoContext *echo.Context) error {
	// 利用者を確かめる。
	userID, userError := loginUserID(echoContext)
	if userError != nil {
		return userError
	}
	// 本文を読む。
	var request githubPublishRequest
	if bindError := echoContext.Bind(&request); bindError != nil {
		return apperror.Wrap(apperror.KindInvalidRequest, "リクエストの形が正しくありません", bindError)
	}
	// コミットする。
	choice := github.BuildChoice{Method: github.BuildMethod(request.Method), Context: request.Context, Dockerfile: request.Dockerfile}
	commit, publishError := githubController.useCase.Publish(echoContext.Request().Context(), userID, request.Repository, choice)
	if publishError != nil {
		return publishError
	}
	return echoContext.JSON(http.StatusOK, map[string]string{"commit": commit})
}

// Build は、GET /github/builds?repository= のハンドラー。
//
// 引数:
//   - echoContext: Echo のリクエストの context。
//
// 戻り値:
//   - ビルドの状況(200)。
func (githubController *GitHubController) Build(echoContext *echo.Context) error {
	// 利用者を確かめる。
	userID, userError := loginUserID(echoContext)
	if userError != nil {
		return userError
	}
	// 状況を取得する。
	build, buildError := githubController.useCase.Build(echoContext.Request().Context(), userID, echoContext.QueryParam("repository"))
	if buildError != nil {
		return buildError
	}
	// 応答の形にする。
	response := githubBuildResponse{Image: build.Image, Runs: []githubRunResponse{}, Steps: build.Steps, Pullable: build.Pullable}
	for _, run := range build.Runs {
		response.Runs = append(response.Runs, githubRunResponse{Status: run.Status, Conclusion: run.Conclusion, URL: run.HTMLURL, Commit: run.HeadSHA, CreatedAt: run.CreatedAt})
	}
	return echoContext.JSON(http.StatusOK, response)
}
