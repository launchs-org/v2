package controller

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/labstack/echo/v5"

	"launchs/github/src/service"
	"launchs/shared/apperror"
	"launchs/shared/github"
	"launchs/shared/model"
)

// GitHubAppUseCase は、controller が使う処理。
type GitHubAppUseCase interface {
	// Create は、アプリを作る。
	Create(requestContext context.Context, userID string, input service.CreateAppInput) (model.GitHubApp, error)
	// Retry は、ビルドをやり直す。
	Retry(requestContext context.Context, userID string, appID string) (model.GitHubApp, error)
	// List は、一覧を返す。
	List(requestContext context.Context, userID string, projectID string) ([]model.GitHubApp, error)
	// Get は、1 件を返す。
	Get(requestContext context.Context, userID string, appID string) (model.GitHubApp, error)
	// SetAutoUpdate は、自動の反映を切り替える。
	SetAutoUpdate(requestContext context.Context, userID string, appID string, autoUpdate bool) error
	// Delete は、結び付けを解除する。
	Delete(requestContext context.Context, userID string, appID string) error
}

// IngressReader は、ingress を読む(公開先の URL を返すため)。
type IngressReader interface {
	// FindForWorker は、ingress を ID で返す。
	FindForWorker(requestContext context.Context, ingressID string) (model.Ingress, error)
	// VerifiedDomainHosts は、追加した名前を返す。
	VerifiedDomainHosts(requestContext context.Context, ingressID string) ([]string, error)
}

// GitHubAppController は、GitHub から作ったアプリの API。
type GitHubAppController struct {
	// useCase は、処理の本体。
	useCase GitHubAppUseCase
	// ingresses は、公開先の読み取り。
	ingresses IngressReader
}

// NewGitHubAppController は、GitHubAppController を作る。
//
// 引数:
//   - useCase: 処理の本体。
//   - ingresses: 公開先の読み取り。
//
// 戻り値:
//   - 作った GitHubAppController。
func NewGitHubAppController(useCase GitHubAppUseCase, ingresses IngressReader) *GitHubAppController {
	// 依存するものを持たせて返す。
	return &GitHubAppController{useCase: useCase, ingresses: ingresses}
}

// githubAppCreateRequest は、作成の要求。
type githubAppCreateRequest struct {
	// ProjectID は、作る先。
	ProjectID string `json:"projectId"`
	// Repository は、「所有者/名前」。
	Repository string `json:"repository"`
	// Branch は、ビルドするブランチ。空なら既定のブランチ。
	Branch string `json:"branch"`
	// Method は、dockerfile か railpack。
	Method string `json:"method"`
	// Context は、フォルダー。
	Context string `json:"context"`
	// Dockerfile は、ファイル。
	Dockerfile string `json:"dockerfile"`
	// Spec は、大きさ。
	Spec string `json:"spec"`
	// Port は、公開するポート(0 なら公開しない)。
	Port int `json:"port"`
	// AutoUpdate は、push のたびに反映するか(省略すると true)。
	AutoUpdate *bool `json:"autoUpdate"`
	// GitHubAppOptions は、任意の設定(database、databaseStorageMB、mountPath、mountSizeMB、env、command、args)。
	model.GitHubAppOptions
	// Subdomain は、独自の名前。
	Subdomain string `json:"subdomain"`
}

// githubAppResponse は、アプリ 1 件の応答。
type githubAppResponse struct {
	AppID       string          `json:"appId"`
	ProjectID   string          `json:"projectId"`
	Repository  string          `json:"repository"`
	Branch      string          `json:"branch"`
	Status      string          `json:"status"`
	FailedStage string          `json:"failedStage"`
	Message     string          `json:"message"`
	AutoUpdate  bool            `json:"autoUpdate"`
	BuildStatus string          `json:"buildStatus"`
	BuildURL    string          `json:"buildUrl"`
	Steps       json.RawMessage `json:"steps"`
	DeployID    string          `json:"deployId"`
	IngressID   string          `json:"ingressId"`
	URL         string          `json:"url"`
	Commit      string          `json:"commit"`
	Spec        string          `json:"spec"`
	Port        int             `json:"port"`
	CreatedAt   time.Time       `json:"createdAt"`
}

// response は、アプリを、応答の形にする。公開先の URL は、起動し終えたときだけ入れる。
//
// 引数:
//   - requestContext: キャンセルや期限を伝える context。
//   - app: アプリ。
//
// 戻り値:
//   - 応答。
func (appController *GitHubAppController) response(requestContext context.Context, app model.GitHubApp) githubAppResponse {
	// 工程は、保存した JSON をそのまま返す。
	steps := json.RawMessage(app.BuildSteps)
	if len(steps) == 0 {
		steps = json.RawMessage("[]")
	}
	result := githubAppResponse{AppID: app.ID, ProjectID: app.ProjectID, Repository: app.Repository, Branch: app.Branch, Status: app.Status, FailedStage: app.FailedStage, Message: app.Message,
		AutoUpdate: app.AutoUpdate, BuildStatus: app.BuildStatus, BuildURL: app.BuildURL, Steps: steps, DeployID: app.DeployID, IngressID: app.IngressID, Commit: app.DeployedCommit,
		Spec: app.Spec, Port: app.Port, CreatedAt: app.CreatedAt}
	// 公開先は、ingress の行から読む(まだ無ければ、空)。
	if app.Status == model.GitHubAppStatusLive && app.IngressID != "" {
		if ingress, findError := appController.ingresses.FindForWorker(requestContext, app.IngressID); findError == nil {
			result.URL = "https://" + ingress.Host
		}
		// 独自の名前があれば、そちらを見せる。
		if hosts, hostsError := appController.ingresses.VerifiedDomainHosts(requestContext, app.IngressID); hostsError == nil && len(hosts) > 0 {
			result.URL = "https://" + hosts[0]
		}
	}
	// 反映の知らせが無ければ、独自の名前の知らせを出す。
	if result.Message == "" {
		result.Message = app.DomainError
	}
	return result
}

// Create は、POST /github/apps のハンドラー。
//
// 引数:
//   - echoContext: Echo のリクエストの context。
//
// 戻り値:
//   - 作ったアプリ(201)。
func (appController *GitHubAppController) Create(echoContext *echo.Context) error {
	// 利用者を確かめる。
	userID, userError := loginUserID(echoContext)
	if userError != nil {
		return userError
	}
	// 本文を読む。
	var request githubAppCreateRequest
	if bindError := echoContext.Bind(&request); bindError != nil {
		return apperror.Wrap(apperror.KindInvalidRequest, "リクエストの形が正しくありません", bindError)
	}
	// 自動の反映は、指定が無ければ、する。
	input := service.CreateAppInput{ProjectID: request.ProjectID, Repository: request.Repository, Branch: request.Branch, Spec: request.Spec, Port: request.Port, AutoUpdate: request.AutoUpdate == nil || *request.AutoUpdate,
		Options: request.GitHubAppOptions, Subdomain: request.Subdomain,
		Choice: github.BuildChoice{Method: github.BuildMethod(request.Method), Context: request.Context, Dockerfile: request.Dockerfile}}
	app, createError := appController.useCase.Create(echoContext.Request().Context(), userID, input)
	if createError != nil {
		return createError
	}
	return echoContext.JSON(http.StatusCreated, appController.response(echoContext.Request().Context(), app))
}

// List は、GET /github/apps?projectId= のハンドラー。
//
// 引数:
//   - echoContext: Echo のリクエストの context。
//
// 戻り値:
//   - 一覧(200)。
func (appController *GitHubAppController) List(echoContext *echo.Context) error {
	// 利用者を確かめる。
	userID, userError := loginUserID(echoContext)
	if userError != nil {
		return userError
	}
	// 一覧を取得する。
	apps, listError := appController.useCase.List(echoContext.Request().Context(), userID, echoContext.QueryParam("projectId"))
	if listError != nil {
		return listError
	}
	// 応答の形にする。
	items := []githubAppResponse{}
	for _, app := range apps {
		items = append(items, appController.response(echoContext.Request().Context(), app))
	}
	return echoContext.JSON(http.StatusOK, map[string]any{"apps": items})
}

// Get は、GET /github/apps/:appId のハンドラー。
//
// 引数:
//   - echoContext: Echo のリクエストの context。
//
// 戻り値:
//   - アプリ(200)。
func (appController *GitHubAppController) Get(echoContext *echo.Context) error {
	// 利用者を確かめる。
	userID, userError := loginUserID(echoContext)
	if userError != nil {
		return userError
	}
	// 取得する。
	app, findError := appController.useCase.Get(echoContext.Request().Context(), userID, echoContext.Param("appId"))
	if findError != nil {
		return findError
	}
	return echoContext.JSON(http.StatusOK, appController.response(echoContext.Request().Context(), app))
}

// Update は、PATCH /github/apps/:appId のハンドラー。
//
// 引数:
//   - echoContext: Echo のリクエストの context。
//
// 戻り値:
//   - 空のオブジェクト(200)。
func (appController *GitHubAppController) Update(echoContext *echo.Context) error {
	// 利用者を確かめる。
	userID, userError := loginUserID(echoContext)
	if userError != nil {
		return userError
	}
	// 本文を読む。
	var request struct {
		AutoUpdate *bool `json:"autoUpdate"`
	}
	if bindError := echoContext.Bind(&request); bindError != nil || request.AutoUpdate == nil {
		return apperror.New(apperror.KindInvalidRequest, "autoUpdate を指定してください")
	}
	// 切り替える。
	if updateError := appController.useCase.SetAutoUpdate(echoContext.Request().Context(), userID, echoContext.Param("appId"), *request.AutoUpdate); updateError != nil {
		return updateError
	}
	return echoContext.JSON(http.StatusOK, struct{}{})
}

// Retry は、POST /github/apps/:appId/retry のハンドラー。
//
// 引数:
//   - echoContext: Echo のリクエストの context。
//
// 戻り値:
//   - アプリ(200)。
func (appController *GitHubAppController) Retry(echoContext *echo.Context) error {
	// 利用者を確かめる。
	userID, userError := loginUserID(echoContext)
	if userError != nil {
		return userError
	}
	// やり直す。
	app, retryError := appController.useCase.Retry(echoContext.Request().Context(), userID, echoContext.Param("appId"))
	if retryError != nil {
		return retryError
	}
	return echoContext.JSON(http.StatusOK, appController.response(echoContext.Request().Context(), app))
}

// Delete は、DELETE /github/apps/:appId のハンドラー。
//
// 引数:
//   - echoContext: Echo のリクエストの context。
//
// 戻り値:
//   - 空のオブジェクト(200)。
func (appController *GitHubAppController) Delete(echoContext *echo.Context) error {
	// 利用者を確かめる。
	userID, userError := loginUserID(echoContext)
	if userError != nil {
		return userError
	}
	// 解除する。
	if deleteError := appController.useCase.Delete(echoContext.Request().Context(), userID, echoContext.Param("appId")); deleteError != nil {
		return deleteError
	}
	return echoContext.JSON(http.StatusOK, struct{}{})
}
