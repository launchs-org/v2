// Package runner は、GitHub から作ったアプリを見回り、ビルドを待って起動し、push のたびに反映する。
// 同時に動くのは 1 つだけ(呼び出し側が、advisory lock でリーダーを決める)。
package runner

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/datatypes"

	"launchs/github/src/planner"
	"launchs/shared/apperror"
	"launchs/shared/github"
	"launchs/shared/model"
	"launchs/shared/template"
	"launchs/shared/templateplan"
)

const (
	// tickInterval は、見回る対象を探す間隔。
	tickInterval = 3 * time.Second
	// batchSize は、1 回に見回る数の上限。
	batchSize = 20
	// appTimeout は、1 つのアプリの見回りにかける時間の上限。
	appTimeout = 45 * time.Second

	// 状態ごとの、次に見回るまでの時間。
	buildingInterval     = 8 * time.Second
	deployingInterval    = 5 * time.Second
	liveInterval         = 60 * time.Second
	failedBuildInterval  = 30 * time.Second
	failedDeployInterval = time.Hour
	// notifiedLiveInterval は、workflow から知らせが届くアプリの、公開中の確認の間隔(知らせが届かないときの保険)。
	notifiedLiveInterval = 5 * time.Minute
	errorInterval        = time.Minute

	// buildStartLimit は、ビルドが始まるのを待つ時間。
	buildStartLimit = 5 * time.Minute
	// buildFinishLimit は、ビルドが終わるのを待つ時間。
	buildFinishLimit = time.Hour
	// clockSkew は、GitHub との時計のずれの許容。
	clockSkew = 2 * time.Minute
	// maxPullAttempts は、公開されたイメージの取得を確かめる回数。
	maxPullAttempts = 15
	// maxHosts は、ホスト名の候補の数。
	maxHosts = 5

	// templateID は、部品を作る実行の記録に入れる名前(部品のタグにもなる)。
	templateID = "github"
)

// AppStore は、アプリの保存先。
type AppStore interface {
	// ListDue は、見回る時刻を過ぎたアプリを返す。
	ListDue(requestContext context.Context, now time.Time, limit int) ([]model.GitHubApp, error)
	// Save は、状態を保存する。
	Save(requestContext context.Context, app *model.GitHubApp) error
	// Delete は、記録を削除する。
	Delete(requestContext context.Context, userID string, appID string) error
}

// Connections は、利用者の GitHub の接続。
type Connections interface {
	// Token は、利用者の access token を返す。
	Token(requestContext context.Context, userID string) (string, error)
}

// Builds は、ビルドの状況と、公開されたイメージの確認(shared/github の Client)。
type Builds interface {
	// Runs は、直近の実行を返す。
	Runs(requestContext context.Context, token string, repository github.Repository) ([]github.Run, error)
	// Steps は、実行の工程を返す。
	Steps(requestContext context.Context, token string, repository github.Repository, runID int64) ([]github.Step, error)
	// Pullable は、認証なしでイメージを取得できるかを返す。
	Pullable(requestContext context.Context, imageName string, tag string) (bool, error)
}

// ProjectReader は、プロジェクトを読む。
type ProjectReader interface {
	// FindByID は、利用者のプロジェクトを返す。
	FindByID(requestContext context.Context, userID string, projectID string) (model.Project, error)
}

// ApplyStore は、部品を作る実行の記録(テンプレートと同じ表)。
type ApplyStore interface {
	// Create は、実行を保存する。
	Create(requestContext context.Context, apply *model.TemplateApply, newConfigMaps int) error
	// FindForWorker は、実行を返す。
	FindForWorker(requestContext context.Context, applyID string) (model.TemplateApply, error)
	// Finish は、実行を終える。
	Finish(requestContext context.Context, applyID string, succeeded bool, failureMessage string) (bool, error)
}

// ApplyStarter は、部品を作る Workflow を開始する。
type ApplyStarter interface {
	// StartTemplateApply は、Workflow を開始する。
	StartTemplateApply(requestContext context.Context, applyID string) error
}

// HostGenerator は、ingress のホスト名を作る。
type HostGenerator interface {
	// Generate は、ホスト名の候補を 1 つ返す。
	Generate() (string, error)
}

// DeployReader は、deploy を読む。
type DeployReader interface {
	// FindForWorker は、deploy を ID で返す。
	FindForWorker(requestContext context.Context, deployID string) (model.Deploy, error)
}

// DeployUpdater は、deploy のイメージを入れ替える(webhook と同じ処理)。
type DeployUpdater interface {
	// UpdateImage は、新しいイメージを保存する。
	UpdateImage(requestContext context.Context, userID string, deployID string, imageRef string) (bool, error)
	// ApplyConfig は、反映を始める。
	ApplyConfig(requestContext context.Context, userID string, deployID string) error
}

// PlanBuilder は、アプリの部品の計画を作る。
type PlanBuilder interface {
	// Build は、計画を返す。
	Build(app model.GitHubApp, projectName string, commit string, hosts []string) (templateplan.Plan, error)
}

// QuotaReader は、上限と使用量を読む。
type QuotaReader interface {
	// Get は、上限と使用量を返す。
	Get(requestContext context.Context, userID string) (model.QuotaLimits, model.QuotaUsage, error)
}

// DomainAdder は、ingress に独自の名前を付ける。
type DomainAdder interface {
	// Add は、名前を追加する。
	Add(requestContext context.Context, userID string, projectID string, ingressID string, rawSubdomain string) (model.IngressDomain, model.Ingress, error)
}

// DomainReader は、ingress の独自の名前を読む。
type DomainReader interface {
	// VerifiedDomainHosts は、追加済みのホスト名を返す。
	VerifiedDomainHosts(requestContext context.Context, ingressID string) ([]string, error)
}

// Dependencies は、Runner が使うもの。
type Dependencies struct {
	Apps        AppStore
	Connections Connections
	Builds      Builds
	Projects    ProjectReader
	Applies     ApplyStore
	Starter     ApplyStarter
	Hosts       HostGenerator
	Deploys     DeployReader
	Updater     DeployUpdater
	Planner     PlanBuilder
	Quotas      QuotaReader
	Domains     DomainAdder
	Ingresses   DomainReader
	Logger      *slog.Logger
}

// Runner は、アプリを見回る。
type Runner struct {
	// dependencies は、使うもの。
	dependencies Dependencies
	// now は、現在の時刻(試験で差し替える)。
	now func() time.Time
}

// New は、Runner を作る。
//
// 引数:
//   - dependencies: 使うもの。
//
// 戻り値:
//   - 作った Runner。
func New(dependencies Dependencies) *Runner {
	// 時刻は、本物を使う。
	return &Runner{dependencies: dependencies, now: time.Now}
}

// Run は、context が終わるまで、見回り続ける。
//
// 引数:
//   - ctx: 止める合図。
func (runner *Runner) Run(ctx context.Context) {
	// 一定の間隔で見回る。
	ticker := time.NewTicker(tickInterval)
	defer ticker.Stop()
	for {
		runner.Tick(ctx)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// Tick は、見回る時刻を過ぎたアプリを、1 回ずつ進める。
//
// 引数:
//   - ctx: 止める合図。
func (runner *Runner) Tick(ctx context.Context) {
	// 対象を取得する。
	apps, listError := runner.dependencies.Apps.ListDue(ctx, runner.now(), batchSize)
	if listError != nil {
		runner.dependencies.Logger.Error("見回るアプリを取得できませんでした", "error", listError)
		return
	}
	// 1 つずつ進める。1 つの失敗は、ほかに影響させない。
	for _, app := range apps {
		if ctx.Err() != nil {
			return
		}
		runner.check(ctx, app)
	}
}

// isKind は、エラーが指定の種類かを返す。
//
// 引数:
//   - err: エラー。
//   - kind: 種類。
//
// 戻り値:
//   - その種類なら true。
func isKind(err error, kind apperror.Kind) bool {
	// 種類を持つエラーだけを見る。
	var applicationError *apperror.Error
	return errors.As(err, &applicationError) && applicationError.Kind == kind
}

// check は、アプリ 1 つを進めて、保存する。
//
// 引数:
//   - ctx: 止める合図。
//   - app: 対象。
func (runner *Runner) check(ctx context.Context, app model.GitHubApp) {
	// 固まらないように、時間の上限を付ける。
	requestContext, cancel := context.WithTimeout(ctx, appTimeout)
	defer cancel()
	// プロジェクトが消えていれば、記録も消す。
	project, projectError := runner.dependencies.Projects.FindByID(requestContext, app.UserID, app.ProjectID)
	if isKind(projectError, apperror.KindNotFound) {
		runner.forget(requestContext, app)
		return
	}
	// 見回りを始めた時刻を残す。この後に届いた知らせは、次の回で拾う。
	checkedAt := runner.now()
	app.CheckedAt = &checkedAt
	// 状態ごとに進める。keep が false なら、記録は消えている。
	keep := true
	stepError := projectError
	if stepError == nil {
		switch app.Status {
		case model.GitHubAppStatusBuilding:
			stepError = runner.checkBuild(requestContext, &app, project)
		case model.GitHubAppStatusFailed:
			if app.FailedStage == model.GitHubAppStageBuild {
				stepError = runner.checkBuild(requestContext, &app, project)
			} else {
				app.NextCheckAt = runner.now().Add(failedDeployInterval)
			}
		case model.GitHubAppStatusDeploying:
			stepError = runner.checkDeploying(requestContext, &app)
		case model.GitHubAppStatusLive:
			keep, stepError = runner.checkLive(requestContext, &app)
		}
	}
	if !keep {
		return
	}
	// 一時的な失敗は、記録だけして、あとで見直す。
	if stepError != nil {
		runner.dependencies.Logger.Warn("アプリを見回れませんでした", "app_id", app.ID, "status", app.Status, "error", stepError)
		app.NextCheckAt = runner.now().Add(errorInterval)
	}
	if saveError := runner.dependencies.Apps.Save(context.WithoutCancel(requestContext), &app); saveError != nil {
		runner.dependencies.Logger.Error("アプリを保存できませんでした", "app_id", app.ID, "error", saveError)
	}
}

// forget は、アプリの記録を消す。
//
// 引数:
//   - requestContext: キャンセルや期限を伝える context。
//   - app: 対象。
func (runner *Runner) forget(requestContext context.Context, app model.GitHubApp) {
	// 消せなければ、次の見回りで、もう一度消す。
	if deleteError := runner.dependencies.Apps.Delete(requestContext, app.UserID, app.ID); deleteError != nil {
		runner.dependencies.Logger.Warn("アプリの記録を消せませんでした", "app_id", app.ID, "error", deleteError)
	}
}

// repositoryOf は、アプリのリポジトリを、GitHub の呼び出しの形にする。
//
// 引数:
//   - app: アプリ。
//
// 戻り値:
//   - リポジトリ。
func repositoryOf(app model.GitHubApp) github.Repository {
	// 呼び出しに使うのは、番号と名前と、ブランチだけ。
	return github.Repository{ID: app.RepositoryID, FullName: app.Repository, Branch: app.Branch}
}

// latestRun は、ビルドを頼んだあとの、最新の実行を返す。
//
// 引数:
//   - requestContext: キャンセルや期限を伝える context。
//   - token: 利用者の access token。
//   - app: アプリ。
//
// 戻り値:
//   - 実行、あったか、エラー。
func (runner *Runner) latestRun(requestContext context.Context, token string, app model.GitHubApp) (github.Run, bool, error) {
	// workflow がまだ登録されていないのは、失敗ではない。
	runs, runsError := runner.dependencies.Builds.Runs(requestContext, token, repositoryOf(app))
	if errors.Is(runsError, github.ErrNotFound) {
		return github.Run{}, false, nil
	}
	if runsError != nil || len(runs) == 0 {
		return github.Run{}, false, runsError
	}
	// 頼む前の実行は、見ない。
	createdAt, parseError := time.Parse(time.RFC3339, runs[0].CreatedAt)
	if parseError != nil || createdAt.Before(app.BuildRequestedAt.Add(-clockSkew)) {
		return github.Run{}, false, nil
	}
	return runs[0], true, nil
}

// buildStatusOf は、実行の状態を、アプリの状態の言葉にする。
//
// 引数:
//   - run: 実行。
//
// 戻り値:
//   - GitHubBuildStatus... のどれか。
func buildStatusOf(run github.Run) string {
	// 終わるまでは、実行中。
	if run.Status != "completed" {
		return model.GitHubBuildStatusRunning
	}
	if run.Conclusion == "success" {
		return model.GitHubBuildStatusSuccess
	}
	return model.GitHubBuildStatusFailure
}

// failedStepMessage は、失敗した工程から、利用者に見せる理由を作る。
//
// 引数:
//   - steps: 工程。
//
// 戻り値:
//   - 理由。
func failedStepMessage(steps []github.Step) string {
	// 失敗した工程を探す。
	index := slices.IndexFunc(steps, func(step github.Step) bool { return step.Conclusion == "failure" })
	name := ""
	if index >= 0 {
		name = steps[index].Name
	}
	switch name {
	case "build":
		return "ビルドに失敗しました。コードか Dockerfile を直して push すると、続きから進みます。"
	case "push", "login":
		return "できたイメージを公開できませんでした。同じ名前の古いパッケージが残っていないか、確かめてください。"
	}
	return "ビルドに失敗しました。GitHub のログを確かめてください。"
}

// token は、利用者の token を返す。つないでいなければ、空。
//
// 引数:
//   - requestContext: キャンセルや期限を伝える context。
//   - userID: ユーザー ID。
//
// 戻り値:
//   - token、接続が無いか、読めたか。
func (runner *Runner) token(requestContext context.Context, userID string) (string, error) {
	// 接続が無いのは、呼び出し側で扱う。
	token, tokenError := runner.dependencies.Connections.Token(requestContext, userID)
	if isKind(tokenError, apperror.KindNotFound) {
		return "", nil
	}
	return token, tokenError
}

// disconnectedMessage は、接続が無いときの知らせ。
const disconnectedMessage = "GitHub の接続が切れています。アカウント設定で、つなぎ直してください。"

// checkBuild は、ビルドの状況を読み、成功していれば、起動を始める。
// ビルドに失敗したあとでも、新しい実行があれば、続きから進む。
//
// 引数:
//   - requestContext: キャンセルや期限を伝える context。
//   - app: 対象(書き換える)。
//   - project: 作る先。
//
// 戻り値:
//   - 一時的な失敗のエラー。
func (runner *Runner) checkBuild(requestContext context.Context, app *model.GitHubApp, project model.Project) error {
	now := runner.now()
	app.NextCheckAt = now.Add(buildingInterval)
	if app.Status == model.GitHubAppStatusFailed {
		app.NextCheckAt = now.Add(failedBuildInterval)
	}
	// 利用者の接続を確かめる。
	token, tokenError := runner.token(requestContext, app.UserID)
	if tokenError != nil {
		return tokenError
	}
	if token == "" {
		app.Fail(model.GitHubAppStageBuild, disconnectedMessage)
		return nil
	}
	// 最新の実行を読む。
	run, found, runError := runner.latestRun(requestContext, token, *app)
	if errors.Is(runError, github.ErrUnauthorized) {
		app.Fail(model.GitHubAppStageBuild, disconnectedMessage)
		return nil
	}
	if runError != nil {
		return runError
	}
	if !found {
		if app.Status == model.GitHubAppStatusBuilding && now.Sub(app.BuildRequestedAt) > buildStartLimit {
			app.Fail(model.GitHubAppStageBuild, "ビルドが始まりません。リポジトリの Actions が有効になっているか、確かめてください。")
		}
		return nil
	}
	// 失敗を記録した実行は、見直さない。
	if app.Status == model.GitHubAppStatusFailed && run.ID == app.BuildRunID && buildStatusOf(run) == app.BuildStatus {
		return nil
	}
	// 実行の状態と工程を残す。
	if run.ID != app.BuildRunID {
		app.PullAttempts = 0
	}
	app.BuildRunID, app.BuildStatus, app.BuildURL = run.ID, buildStatusOf(run), run.HTMLURL
	steps, stepsError := runner.dependencies.Builds.Steps(requestContext, token, repositoryOf(*app), run.ID)
	if stepsError != nil {
		return stepsError
	}
	encoded, encodeError := json.Marshal(steps)
	if encodeError != nil {
		return encodeError
	}
	app.BuildSteps = datatypes.JSON(encoded)
	switch app.BuildStatus {
	case model.GitHubBuildStatusRunning:
		if now.Sub(app.BuildRequestedAt) > buildFinishLimit && app.Status == model.GitHubAppStatusBuilding {
			app.Fail(model.GitHubAppStageBuild, "ビルドが 1 時間たっても終わりません。GitHub のログを確かめてください。")
			return nil
		}
		// 失敗のあとの新しい実行は、待つ状態に戻す。
		app.Status, app.FailedStage, app.Message = model.GitHubAppStatusBuilding, "", ""
		app.NextCheckAt = now.Add(buildingInterval)
		return nil
	case model.GitHubBuildStatusFailure:
		app.Fail(model.GitHubAppStageBuild, failedStepMessage(steps))
		app.NextCheckAt = now.Add(failedBuildInterval)
		return nil
	}
	// 成功。クラスターと同じ条件(認証なし)で取得できることを確かめる。
	pullable, pullError := runner.dependencies.Builds.Pullable(requestContext, app.ImageName, run.HeadSHA)
	if pullError != nil {
		return pullError
	}
	if !pullable {
		app.PullAttempts++
		if app.PullAttempts >= maxPullAttempts {
			app.Fail(model.GitHubAppStageBuild, "公開したイメージを取得できません。GitHub の Package の設定で、公開範囲を Public にしてから、やり直してください。")
		}
		return nil
	}
	return runner.startDeploying(requestContext, app, project, run.HeadSHA)
}

// plan は、アプリの部品の計画を作る(公開するなら、ホスト名の候補も用意する)。
//
// 引数:
//   - app: アプリ。
//   - project: 作る先。
//   - commit: 起動するイメージのコミット。
//
// 戻り値:
//   - 計画。
func (runner *Runner) plan(app model.GitHubApp, project model.Project, commit string) (templateplan.Plan, error) {
	// ホスト名の候補を作る。
	var hosts []string
	for app.Port != 0 && len(hosts) < maxHosts {
		host, hostError := runner.dependencies.Hosts.Generate()
		if hostError != nil {
			return templateplan.Plan{}, hostError
		}
		hosts = append(hosts, host)
	}
	return runner.dependencies.Planner.Build(app, project.Name, commit, hosts)
}

// startDeploying は、部品を作る実行を保存して、Workflow を開始する。
//
// 引数:
//   - requestContext: キャンセルや期限を伝える context。
//   - app: 対象(書き換える)。
//   - project: 作る先。
//   - commit: 起動するイメージのコミット。
//
// 戻り値:
//   - 一時的な失敗のエラー(起動できない理由は、アプリの失敗にする)。
func (runner *Runner) startDeploying(requestContext context.Context, app *model.GitHubApp, project model.Project, commit string) error {
	// 計画を作る。作れない内容は、やり直しても同じなので、失敗にする。
	plan, planError := runner.plan(*app, project, commit)
	if isKind(planError, apperror.KindInvalidRequest) {
		app.Fail(model.GitHubAppStageDeploy, userMessage(planError))
		return nil
	}
	if planError != nil {
		return planError
	}
	// ビルドの間に上限に達していたら、途中まで作らないように、始めない。
	limits, usage, quotaError := runner.dependencies.Quotas.Get(requestContext, app.UserID)
	if quotaError != nil {
		return quotaError
	}
	if batchError := limits.CheckBatch(usage, template.Needs(plan)); batchError != nil {
		app.Fail(model.GitHubAppStageDeploy, userMessage(batchError))
		return nil
	}
	planJSON, planMarshalError := json.Marshal(plan)
	stepsJSON, stepsMarshalError := json.Marshal(plan.InitialStates())
	if marshalError := errors.Join(planMarshalError, stepsMarshalError); marshalError != nil {
		return marshalError
	}
	apply := model.TemplateApply{ID: model.TemplateApplyIDPrefix + uuid.NewString(), ProjectID: app.ProjectID, UserID: app.UserID, TemplateID: templateID,
		Values: datatypes.JSON("{}"), Plan: datatypes.JSON(planJSON), Steps: datatypes.JSON(stepsJSON)}
	// 作る予定の部品を覚える(途中で止まっても、二重に作らないように、先に保存する)。
	deployID, ingressID := planner.IDs(plan)
	app.StartDeploying(apply.ID, deployID, ingressID, commit)
	app.NextCheckAt = runner.now().Add(deployingInterval)
	if saveError := runner.dependencies.Apps.Save(requestContext, app); saveError != nil {
		return saveError
	}
	// 上限を超えるなら、作らない。
	if createError := runner.dependencies.Applies.Create(requestContext, &apply, planner.ConfigMapCount(plan)); createError != nil {
		app.Fail(model.GitHubAppStageDeploy, userMessage(createError))
		return nil
	}
	if startError := runner.dependencies.Starter.StartTemplateApply(requestContext, apply.ID); startError != nil {
		_, finishError := runner.dependencies.Applies.Finish(context.WithoutCancel(requestContext), apply.ID, false, "作成の処理を開始できませんでした")
		app.Fail(model.GitHubAppStageDeploy, "起動を始められませんでした。時間をおいて、作り直してください。")
		runner.dependencies.Logger.Error("起動の Workflow を開始できませんでした", "app_id", app.ID, "error", errors.Join(startError, finishError))
		return nil
	}
	// 計画に写したので、任意の設定(環境変数など)は、残さない。
	app.Options = datatypes.JSON("{}")
	return nil
}

// userMessage は、エラーから、利用者に見せてよい文を取り出す。
//
// 引数:
//   - err: エラー。
//
// 戻り値:
//   - 文。
func userMessage(err error) string {
	// 内部の理由は、見せない。
	var applicationError *apperror.Error
	if errors.As(err, &applicationError) && applicationError.Kind != apperror.KindInternal {
		return applicationError.Message
	}
	return "起動できませんでした。"
}

// checkDeploying は、部品を作る実行の結果を読む。
//
// 引数:
//   - requestContext: キャンセルや期限を伝える context。
//   - app: 対象(書き換える)。
//
// 戻り値:
//   - 一時的な失敗のエラー。
func (runner *Runner) checkDeploying(requestContext context.Context, app *model.GitHubApp) error {
	app.NextCheckAt = runner.now().Add(deployingInterval)
	// 実行を読む。保存する前に止まっていたら、失敗にする。
	apply, findError := runner.dependencies.Applies.FindForWorker(requestContext, app.ApplyID)
	if isKind(findError, apperror.KindNotFound) {
		app.Fail(model.GitHubAppStageDeploy, "起動の処理が、途中で止まりました。作り直してください。")
		return nil
	}
	if findError != nil {
		return findError
	}
	switch apply.Status {
	case model.TemplateApplyStatusSucceeded:
		// 独自の名前を付けてから、公開済みにする。
		if domainError := runner.addDomain(requestContext, app); domainError != nil {
			return domainError
		}
		app.GoLive()
		app.NextCheckAt = runner.now().Add(liveInterval)
	case model.TemplateApplyStatusFailed:
		message := "起動できませんでした。"
		if apply.Error != nil && strings.TrimSpace(*apply.Error) != "" {
			message += "(" + *apply.Error + ")"
		}
		app.Fail(model.GitHubAppStageDeploy, message)
	}
	return nil
}

// addDomain は、指定された独自の名前を、ingress に付ける。使えない名前は、理由を残して、公開は続ける。
//
// 引数:
//   - requestContext: キャンセルや期限を伝える context。
//   - app: 対象(書き換える)。
//
// 戻り値:
//   - 一時的な失敗のエラー(次の見回りで、もう一度試す)。
func (runner *Runner) addDomain(requestContext context.Context, app *model.GitHubApp) error {
	// 指定が無ければ、何もしない。
	if app.Subdomain == "" || app.IngressID == "" {
		return nil
	}
	// すでに付いていれば、何もしない。
	hosts, hostsError := runner.dependencies.Ingresses.VerifiedDomainHosts(requestContext, app.IngressID)
	if hostsError != nil {
		return hostsError
	}
	if slices.ContainsFunc(hosts, func(host string) bool { return strings.HasPrefix(host, app.Subdomain+model.CustomSubdomainSuffix+".") }) {
		return nil
	}
	_, _, addError := runner.dependencies.Domains.Add(requestContext, app.UserID, app.ProjectID, app.IngressID, app.Subdomain)
	if isKind(addError, apperror.KindConflict) || isKind(addError, apperror.KindInvalidRequest) {
		app.DomainError = "独自の名前を設定できませんでした(" + userMessage(addError) + ")。ingress の画面で、別の名前を追加できます。"
		return nil
	}
	return addError
}

// hasUserPending は、利用者が保存して、まだ反映していない起動設定があるかを返す。
// 自動の反映は、起動設定の反映と同じ流れなので、勝手に反映しないようにする。
//
// 引数:
//   - deploy: 対象。
//
// 戻り値:
//   - あれば true(イメージの pending があるものは、自動の反映の途中なので、含めない)。
func hasUserPending(deploy model.Deploy) bool {
	// イメージ以外の pending だけがあるか。
	return deploy.PendingImageRef == nil && (len(deploy.PendingEnv) > 0 || deploy.PendingCommand != nil || len(deploy.PendingArgs) > 0)
}

// checkLive は、新しいコミットのビルドができていれば、イメージを入れ替える。
//
// 引数:
//   - requestContext: キャンセルや期限を伝える context。
//   - app: 対象(書き換える)。
//
// 戻り値:
//   - 記録を残すか(deploy が消されていれば false)、一時的な失敗のエラー。
func (runner *Runner) checkLive(requestContext context.Context, app *model.GitHubApp) (bool, error) {
	app.NextCheckAt = runner.now().Add(liveInterval)
	// 知らせが届くアプリは、確認をまばらにする。
	if app.NotifiedAt != nil {
		app.NextCheckAt = runner.now().Add(notifiedLiveInterval)
	}
	// deploy が消されていれば、結び付けも消す。
	deploy, deployError := runner.dependencies.Deploys.FindForWorker(requestContext, app.DeployID)
	if isKind(deployError, apperror.KindNotFound) {
		runner.forget(requestContext, *app)
		return false, nil
	}
	if deployError != nil {
		return true, deployError
	}
	if !app.AutoUpdate {
		app.Message = ""
		return true, nil
	}
	// 最新の実行を読む。
	token, tokenError := runner.token(requestContext, app.UserID)
	if tokenError != nil {
		return true, tokenError
	}
	if token == "" {
		app.Message = disconnectedMessage
		return true, nil
	}
	run, found, runError := runner.latestRun(requestContext, token, *app)
	if errors.Is(runError, github.ErrUnauthorized) {
		app.Message = disconnectedMessage
		return true, nil
	}
	if runError != nil || !found {
		return true, runError
	}
	app.BuildRunID, app.BuildStatus, app.BuildURL = run.ID, buildStatusOf(run), run.HTMLURL
	switch {
	case app.BuildStatus == model.GitHubBuildStatusRunning:
		app.Message, app.NextCheckAt = "", runner.now().Add(buildingInterval)
		return true, nil
	case app.BuildStatus == model.GitHubBuildStatusFailure:
		app.Message = "新しい版のビルドに失敗しました。いまは、前の版が動いています。"
		return true, nil
	case run.HeadSHA == app.DeployedCommit:
		app.Message = ""
		return true, nil
	}
	// 利用者の未反映の変更があれば、待つ。
	if hasUserPending(deploy) {
		app.NextCheckAt = runner.now().Add(liveInterval)
		app.Message = "新しい版があります。deploy に、まだ反映していない変更があるので、反映か破棄をすると、自動で更新します。"
		return true, nil
	}
	pullable, pullError := runner.dependencies.Builds.Pullable(requestContext, app.ImageName, run.HeadSHA)
	if pullError != nil || !pullable {
		app.NextCheckAt = runner.now().Add(buildingInterval)
		return true, pullError
	}
	changed, updateError := runner.dependencies.Updater.UpdateImage(requestContext, app.UserID, app.DeployID, app.ImageRef(run.HeadSHA))
	if isKind(updateError, apperror.KindConflict) {
		// 反映の途中などは、あとで試す。
		app.NextCheckAt = runner.now().Add(buildingInterval)
		return true, nil
	}
	if updateError != nil {
		return true, updateError
	}
	if changed {
		if applyError := runner.dependencies.Updater.ApplyConfig(requestContext, app.UserID, app.DeployID); applyError != nil {
			return true, applyError
		}
	}
	app.DeployedCommit, app.Message = run.HeadSHA, ""
	return true, nil
}
