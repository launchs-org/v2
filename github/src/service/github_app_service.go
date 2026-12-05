package service

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"gorm.io/datatypes"

	"launchs/shared/apperror"
	"launchs/shared/github"
	"launchs/shared/model"
	"launchs/shared/template"
	"launchs/shared/templateplan"
)

// buildStartDelay は、ビルドを頼んでから、最初に見回るまでの時間。
const buildStartDelay = 10 * time.Second

// requestMarker は、workflow の末尾に足す、依頼ごとの印の先頭。内容が必ず変わるので、push が起きて、ビルドが始まる。
const requestMarker = "# launchs-request: "

// GitHubAppStore は、アプリの保存先。
type GitHubAppStore interface {
	// Create は、アプリを保存する。
	Create(requestContext context.Context, app *model.GitHubApp) error
	// FindByID は、利用者のアプリを返す。
	FindByID(requestContext context.Context, userID string, appID string) (model.GitHubApp, error)
	// FindByRepository は、利用者の、指定のリポジトリのアプリを返す。
	FindByRepository(requestContext context.Context, userID string, repositoryID int64) (model.GitHubApp, error)
	// List は、利用者のアプリを返す。
	List(requestContext context.Context, userID string, projectID string) ([]model.GitHubApp, error)
	// Save は、状態を保存する。
	Save(requestContext context.Context, app *model.GitHubApp) error
	// SetAutoUpdate は、自動の反映を切り替える。
	SetAutoUpdate(requestContext context.Context, userID string, appID string, autoUpdate bool) error
	// Delete は、記録を削除する。
	Delete(requestContext context.Context, userID string, appID string) error
}

// ProjectReader は、プロジェクトを読む。
type ProjectReader interface {
	// FindByID は、利用者のプロジェクトを返す。
	FindByID(requestContext context.Context, userID string, projectID string) (model.Project, error)
}

// QuotaReader は、上限と使用量を読む。
type QuotaReader interface {
	// Get は、上限と使用量を返す。
	Get(requestContext context.Context, userID string) (model.QuotaLimits, model.QuotaUsage, error)
}

// CreateAppInput は、アプリを作るときの、利用者の選択。
type CreateAppInput struct {
	// ProjectID は、作る先のプロジェクト。
	ProjectID string
	// Repository は、「所有者/名前」。
	Repository string
	// Branch は、ビルドするブランチ。空なら既定のブランチ。
	Branch string
	// Choice は、ビルドの方法。
	Choice github.BuildChoice
	// Spec は、deploy の大きさ。
	Spec string
	// Port は、公開するポート(0 なら公開しない)。
	Port int
	// AutoUpdate は、push のたびに反映するか。
	AutoUpdate bool
	// Options は、任意の設定。
	Options model.GitHubAppOptions
	// Subdomain は、独自の名前(<名前>-run.<ベースドメイン>)。空なら付けない。
	Subdomain string
}

// PlanBuilder は、アプリの部品の計画を作る。
type PlanBuilder interface {
	// Build は、計画を返す。
	Build(app model.GitHubApp, projectName string, commit string, hosts []string) (templateplan.Plan, error)
}

// HostnameChecker は、ホスト名の重なりを調べる。
type HostnameChecker interface {
	// HostnameTaken は、使われているかを返す。
	HostnameTaken(requestContext context.Context, hostname string) (bool, error)
}

// Settings は、アプリの作成に使う、サーバーの設定。
type Settings struct {
	// Planner は、計画の組み立て。
	Planner PlanBuilder
	// Hostnames は、ホスト名の重なりの確認。
	Hostnames HostnameChecker
	// BaseDomain は、公開するホスト名の後ろ。
	BaseDomain string
	// MaxVolumeSizeMB は、ボリューム 1 つの大きさの上限。
	MaxVolumeSizeMB int
	// NotifyBaseURL は、ビルドの終わりを知らせてもらう公開 URL。空なら、知らせの工程を入れない。
	NotifyBaseURL string
}

// GitHubAppService は、GitHub のリポジトリからアプリを作り、一覧・変更・削除を行う。
// ビルドを待って起動する処理は、runner が行う。
type GitHubAppService struct {
	// connections は、接続と、GitHub の操作。
	connections *GitHubService
	// apps は、アプリの保存先。
	apps GitHubAppStore
	// projects は、プロジェクトの読み取り。
	projects ProjectReader
	// quotas は、上限と使用量の読み取り。
	quotas QuotaReader
	// settings は、サーバーの設定。
	settings Settings
}

// NewGitHubAppService は、GitHubAppService を作る。
//
// 引数:
//   - connections: 接続と、GitHub の操作。
//   - apps: アプリの保存先。
//   - projects: プロジェクトの読み取り。
//   - quotas: 上限と使用量の読み取り。
//
// 戻り値:
//   - 作った GitHubAppService。
func NewGitHubAppService(connections *GitHubService, apps GitHubAppStore, projects ProjectReader, quotas QuotaReader, settings Settings) *GitHubAppService {
	// 依存するものを持たせて返す。
	return &GitHubAppService{connections: connections, apps: apps, projects: projects, quotas: quotas, settings: settings}
}

// publish は、workflow をリポジトリにコミットする。
//
// 引数:
//   - requestContext: キャンセルや期限を伝える context。
//   - token: 利用者の access token。
//   - repository: 対象のリポジトリ。
//   - choice: ビルドの方法。
//
// 戻り値:
//   - 選択が構成に合わない、同名のファイルがある、などのエラー。
//
// 副作用: 利用者のリポジトリに、コミットが 1 つ増える。
func (appService *GitHubAppService) publish(requestContext context.Context, token string, repository github.Repository, choice github.BuildChoice) error {
	// 実際の構成を取得する。
	entries, _, treeError := appService.connections.client.Tree(requestContext, token, repository)
	if treeError != nil {
		return githubError(treeError)
	}
	// workflow を作る(ビルドの終わりを知らせる先も入れる)。
	choice.NotifyBaseURL = appService.settings.NotifyBaseURL
	content, renderError := github.RenderWorkflow(repository, entries, choice)
	if renderError != nil {
		return githubError(renderError)
	}
	// 依頼ごとの印を足して、コミットする。
	if _, putError := appService.connections.client.PutWorkflow(requestContext, token, repository, content+requestMarker+uuid.NewString()+"\n"); putError != nil {
		return githubError(putError)
	}
	return nil
}

// Create は、アプリを作る(workflow を差し込む。起動は、ビルドのあとに runner が行う)。
//
// 引数:
//   - requestContext: キャンセルや期限を伝える context。
//   - userID: ユーザー ID。
//   - input: 利用者の選択。
//
// 戻り値:
//   - 作ったアプリ。プロジェクトが無い、上限を超える、同じリポジトリがある、などはエラー。
//
// 副作用: 利用者のリポジトリに、コミットが 1 つ増える。
func (appService *GitHubAppService) Create(requestContext context.Context, userID string, input CreateAppInput) (model.GitHubApp, error) {
	// 大きさとポートを確かめる。
	if input.Spec != "small" && input.Spec != "medium" && input.Spec != "large" {
		return model.GitHubApp{}, apperror.New(apperror.KindInvalidRequest, "指定できないスペックです")
	}
	if input.Port < 0 || input.Port > 65535 {
		return model.GitHubApp{}, apperror.New(apperror.KindInvalidRequest, "ポートは、1〜65535 で指定してください")
	}
	// 作る先を確かめる。
	project, projectError := appService.projects.FindByID(requestContext, userID, input.ProjectID)
	if projectError != nil {
		return model.GitHubApp{}, projectError
	}
	if project.Status != model.ProjectStatusActive {
		return model.GitHubApp{}, apperror.New(apperror.KindConflict, "このプロジェクトには、いま作れません")
	}
	// 任意の設定を確かめる。
	if optionsError := input.Options.Validate(appService.settings.MaxVolumeSizeMB); optionsError != nil {
		return model.GitHubApp{}, optionsError
	}
	subdomain, subdomainError := appService.subdomain(requestContext, input)
	if subdomainError != nil {
		return model.GitHubApp{}, subdomainError
	}
	encodedOptions, encodeError := json.Marshal(input.Options)
	if encodeError != nil {
		return model.GitHubApp{}, encodeError
	}
	// ビルドを待たせてから断らないよう、作る部品全体で、上限を先に確かめる。
	draft, draftError := appService.settings.Planner.Build(model.GitHubApp{Spec: input.Spec, Port: input.Port, Options: datatypes.JSON(encodedOptions)}, project.Name, "draft", nil)
	if draftError != nil {
		return model.GitHubApp{}, draftError
	}
	limits, usage, quotaError := appService.quotas.Get(requestContext, userID)
	if quotaError != nil {
		return model.GitHubApp{}, quotaError
	}
	if batchError := limits.CheckBatch(usage, template.Needs(draft)); batchError != nil {
		return model.GitHubApp{}, batchError
	}
	// 対象のリポジトリを確かめる。
	token, repository, findError := appService.connections.repository(requestContext, userID, input.Repository)
	if findError != nil {
		return model.GitHubApp{}, findError
	}
	// ビルドするブランチを決める。指定があれば、あることを確かめる。
	if input.Branch != "" {
		if branchError := appService.connections.client.HasBranch(requestContext, token, repository, input.Branch); errors.Is(branchError, github.ErrNotFound) {
			return model.GitHubApp{}, apperror.New(apperror.KindNotFound, "対象のブランチがありません")
		} else if branchError != nil {
			return model.GitHubApp{}, githubError(branchError)
		}
		repository.Branch = input.Branch
	}
	// 後で既定のブランチが変わっても、同じブランチを見られるように、名前を決めて保存する。
	repository.Branch = repository.TargetBranch()
	// 失敗したままの記録は、作り直せる。
	existing, existingError := appService.apps.FindByRepository(requestContext, userID, repository.ID)
	if existingError == nil && existing.Status == model.GitHubAppStatusFailed {
		if deleteError := appService.apps.Delete(requestContext, userID, existing.ID); deleteError != nil {
			return model.GitHubApp{}, deleteError
		}
	}
	// 先に記録を作る(同じリポジトリの、二重の作成を止める)。
	now := appService.connections.now()
	app := model.GitHubApp{ID: model.GitHubAppIDPrefix + uuid.NewString(), UserID: userID, ProjectID: project.ID, Repository: repository.FullName, Branch: repository.Branch, RepositoryID: repository.ID,
		ImageName: repository.ImageName(), Method: string(input.Choice.Method), Context: input.Choice.Context, Dockerfile: input.Choice.Dockerfile, Spec: input.Spec, Port: input.Port,
		AutoUpdate: input.AutoUpdate, Options: datatypes.JSON(encodedOptions), Subdomain: subdomain, BuildSteps: datatypes.JSON("[]"), NextCheckAt: now.Add(buildStartDelay)}
	app.StartBuild(now)
	if createError := appService.apps.Create(requestContext, &app); createError != nil {
		return model.GitHubApp{}, createError
	}
	// workflow を差し込めなければ、記録を消す。
	if publishError := appService.publish(requestContext, token, repository, input.Choice); publishError != nil {
		return model.GitHubApp{}, errors.Join(publishError, appService.apps.Delete(context.WithoutCancel(requestContext), userID, app.ID))
	}
	return app, nil
}

// subdomain は、独自の名前を整えて、使えるかを確かめる。
//
// 引数:
//   - requestContext: キャンセルや期限を伝える context。
//   - input: 作成の内容。
//
// 戻り値:
//   - 整えた名前(指定が無ければ空)、不正か使われていればエラー。
func (appService *GitHubAppService) subdomain(requestContext context.Context, input CreateAppInput) (string, error) {
	// 指定が無ければ、何もしない。
	name := model.NormalizeHostname(input.Subdomain)
	if name == "" {
		return "", nil
	}
	if input.Port == 0 {
		return "", apperror.New(apperror.KindInvalidRequest, "独自の名前は、公開するときだけ使えます")
	}
	if validateError := model.ValidateSubdomain(name); validateError != nil {
		return "", validateError
	}
	// 使われている名前は、ビルドの前に断る。
	taken, takenError := appService.settings.Hostnames.HostnameTaken(requestContext, name+model.CustomSubdomainSuffix+"."+appService.settings.BaseDomain)
	if takenError != nil {
		return "", takenError
	}
	if taken {
		return "", apperror.New(apperror.KindConflict, "その名前は、すでに使われています")
	}
	return name, nil
}

// Retry は、ビルドの段階で失敗したアプリの workflow を入れ直して、もう一度ビルドする。
//
// 引数:
//   - requestContext: キャンセルや期限を伝える context。
//   - userID: ユーザー ID。
//   - appID: アプリの ID。
//
// 戻り値:
//   - ビルドの失敗でなければ conflict。
//
// 副作用: 利用者のリポジトリに、コミットが 1 つ増える。
func (appService *GitHubAppService) Retry(requestContext context.Context, userID string, appID string) (model.GitHubApp, error) {
	// 対象を確かめる。
	app, findError := appService.apps.FindByID(requestContext, userID, appID)
	if findError != nil {
		return model.GitHubApp{}, findError
	}
	if app.Status != model.GitHubAppStatusFailed || app.FailedStage != model.GitHubAppStageBuild {
		return model.GitHubApp{}, apperror.New(apperror.KindConflict, "やり直せるのは、ビルドに失敗したときだけです")
	}
	// リポジトリを確かめて、workflow を入れ直す。
	token, repository, repositoryError := appService.connections.repository(requestContext, userID, app.Repository)
	if repositoryError != nil {
		return model.GitHubApp{}, repositoryError
	}
	// 作ったときと同じブランチに入れる。
	repository.Branch = app.Branch
	now := appService.connections.now()
	if publishError := appService.publish(requestContext, token, repository, github.BuildChoice{Method: github.BuildMethod(app.Method), Context: app.Context, Dockerfile: app.Dockerfile}); publishError != nil {
		return model.GitHubApp{}, publishError
	}
	// 待つ状態に戻す。
	app.StartBuild(now)
	app.NextCheckAt = now.Add(buildStartDelay)
	return app, appService.apps.Save(requestContext, &app)
}

// List は、利用者のアプリを返す。
//
// 引数:
//   - requestContext: キャンセルや期限を伝える context。
//   - userID: ユーザー ID。
//   - projectID: 絞り込むプロジェクト(空なら全て)。
//
// 戻り値:
//   - 一覧。
func (appService *GitHubAppService) List(requestContext context.Context, userID string, projectID string) ([]model.GitHubApp, error) {
	// 保存先に任せる。
	return appService.apps.List(requestContext, userID, projectID)
}

// Get は、アプリを 1 件返す。
//
// 引数:
//   - requestContext: キャンセルや期限を伝える context。
//   - userID: ユーザー ID。
//   - appID: アプリの ID。
//
// 戻り値:
//   - アプリ。無ければ not_found。
func (appService *GitHubAppService) Get(requestContext context.Context, userID string, appID string) (model.GitHubApp, error) {
	// 保存先に任せる。
	return appService.apps.FindByID(requestContext, userID, appID)
}

// SetAutoUpdate は、push のたびに反映するかを変える。
//
// 引数:
//   - requestContext: キャンセルや期限を伝える context。
//   - userID: ユーザー ID。
//   - appID: アプリの ID。
//   - autoUpdate: 反映するか。
//
// 戻り値:
//   - 無ければ not_found。
func (appService *GitHubAppService) SetAutoUpdate(requestContext context.Context, userID string, appID string, autoUpdate bool) error {
	// 保存先に任せる。
	return appService.apps.SetAutoUpdate(requestContext, userID, appID, autoUpdate)
}

// Delete は、GitHub との結び付けを解除する(deploy などの部品と、リポジトリの workflow は、残る)。
//
// 引数:
//   - requestContext: キャンセルや期限を伝える context。
//   - userID: ユーザー ID。
//   - appID: アプリの ID。
//
// 戻り値:
//   - 無ければ not_found。
func (appService *GitHubAppService) Delete(requestContext context.Context, userID string, appID string) error {
	// 持ち主のものであることを確かめる。
	if _, findError := appService.apps.FindByID(requestContext, userID, appID); findError != nil {
		return findError
	}
	return appService.apps.Delete(requestContext, userID, appID)
}
