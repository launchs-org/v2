package controller

import (
	"context"
	"net/http"
	"time"

	"github.com/labstack/echo/v5"

	"launchs/backend/src/middlewares"
	"launchs/github/src/service"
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
}

// GitHubCacheUseCase は、リポジトリの控えの読み取り。
type GitHubCacheUseCase interface {
	// Repositories は、控えの一覧を返す。
	Repositories(requestContext context.Context, userID string, forced bool) (service.RepositoryList, error)
	// Source は、控えの構成を返す。
	Source(requestContext context.Context, userID string, fullName string, branch string, forced bool) (service.CachedSource, error)
}

// GitHubController は、GitHub の接続と、リポジトリの読み取りの API。
type GitHubController struct {
	// useCase は、処理の本体。
	useCase GitHubUseCase
	// caches は、リポジトリの控え。
	caches GitHubCacheUseCase
	// baseDomain は、公開するホスト名の後ろ(画面の入力欄の後ろに出す)。
	baseDomain string
}

// NewGitHubController は、GitHubController を作る。
//
// 引数:
//   - useCase: 処理の本体。
//   - caches: リポジトリの控え。
//   - baseDomain: 公開するホスト名の後ろ。
//
// 戻り値:
//   - 作った GitHubController。
func NewGitHubController(useCase GitHubUseCase, caches GitHubCacheUseCase, baseDomain string) *GitHubController {
	// 処理を持たせて返す。
	return &GitHubController{useCase: useCase, caches: caches, baseDomain: baseDomain}
}

// loginUserID は、ログインした利用者の ID を返す。このコンテナの認証は、ログインの access token だけを通すので、
// API トークン(機械向け)では、利用者の GitHub を操作できない。
//
// 引数:
//   - echoContext: Echo のリクエストの context。
//
// 戻り値:
//   - ユーザー ID。
func loginUserID(echoContext *echo.Context) (string, error) {
	// 認証のミドルウェアが入れた値を返す。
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
	// BaseDomain は、公開するホスト名の後ろ。
	BaseDomain string `json:"baseDomain"`
	// PermissionsURL は、organization の許可を与える GitHub の画面(つないでいなければ空)。
	PermissionsURL string `json:"permissionsUrl"`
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

// githubCacheStateResponse は、控えの状態の応答。
type githubCacheStateResponse struct {
	// Loading は、GitHub から読んでいる途中か。
	Loading bool `json:"loading"`
	// FetchedAt は、直近に読み終えた時刻。
	FetchedAt *time.Time `json:"fetchedAt"`
	// Error は、直近の読み取りの失敗の理由。
	Error string `json:"error"`
}

// githubRepositoryListResponse は、一覧の応答。
type githubRepositoryListResponse struct {
	githubCacheStateResponse
	// Repositories は、リポジトリ。
	Repositories []githubRepositoryResponse `json:"repositories"`
}

// stateResponse は、控えの状態を、応答の形にする。
//
// 引数:
//   - state: 状態。
//
// 戻り値:
//   - 応答の形。
func stateResponse(state service.CacheState) githubCacheStateResponse {
	// 同じ内容を移す。
	return githubCacheStateResponse{Loading: state.Loading, FetchedAt: state.FetchedAt, Error: state.Error}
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
	githubCacheStateResponse
	// Image は、公開先のイメージ名。
	Image string `json:"image"`
	// Folders は、フォルダー。
	Folders []githubFolderResponse `json:"folders"`
	// Dockerfiles は、Dockerfile のパス。
	Dockerfiles []string `json:"dockerfiles"`
	// Ports は、Dockerfile のパスごとの、EXPOSE のポート。
	Ports map[string]int `json:"ports"`
	// Branch は、中身を読んだブランチ。
	Branch string `json:"branch"`
	// DefaultBranch は、既定のブランチ。
	DefaultBranch string `json:"defaultBranch"`
	// Branches は、選べるブランチ。
	Branches []string `json:"branches"`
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
	return echoContext.JSON(http.StatusOK, githubStatusResponse{Available: status.Available, Connected: status.Connected, Login: status.Login, BaseDomain: githubController.baseDomain, PermissionsURL: status.PermissionsURL})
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

// Repositories は、GET /github/repositories?refresh= のハンドラー。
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
	// 控えの一覧を読む。
	list, listError := githubController.caches.Repositories(echoContext.Request().Context(), userID, echoContext.QueryParam("refresh") != "")
	if listError != nil {
		return listError
	}
	// 応答の形にする。
	items := []githubRepositoryResponse{}
	for _, fullName := range list.Names {
		items = append(items, githubRepositoryResponse{FullName: fullName})
	}
	return echoContext.JSON(http.StatusOK, githubRepositoryListResponse{githubCacheStateResponse: stateResponse(list.CacheState), Repositories: items})
}

// Source は、GET /github/source?repository=&branch= のハンドラー。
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
	// 控えの構成を読む。
	cached, sourceError := githubController.caches.Source(echoContext.Request().Context(), userID, echoContext.QueryParam("repository"), echoContext.QueryParam("branch"), echoContext.QueryParam("refresh") != "")
	if sourceError != nil {
		return sourceError
	}
	// 応答の形にする。
	view := cached.View
	response := githubSourceResponse{githubCacheStateResponse: stateResponse(cached.CacheState), Image: view.Image, Folders: []githubFolderResponse{}, Dockerfiles: view.Source.Dockerfiles, Ports: view.Ports, Branch: view.Branch, DefaultBranch: view.DefaultBranch, Branches: view.Branches}
	// まだ読めていなくても、配列と連想配列は、空で返す。
	if response.Dockerfiles == nil {
		response.Dockerfiles = []string{}
	}
	if response.Branches == nil {
		response.Branches = []string{}
	}
	if response.Ports == nil {
		response.Ports = map[string]int{}
	}
	for _, folder := range view.Source.Folders {
		response.Folders = append(response.Folders, githubFolderResponse{Path: folder.Path, Kinds: folder.Kinds})
	}
	return echoContext.JSON(http.StatusOK, response)
}
