package runner

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	backendservice "launchs/backend/src/service"
	"launchs/github/src/planner"
	"launchs/github/src/service"
	"launchs/shared/apperror"
	"launchs/shared/credential"
	"launchs/shared/database/testdatabase"
	"launchs/shared/github"
	"launchs/shared/model"
	"launchs/shared/repository"
	"launchs/shared/template"
	"launchs/shared/templateplan"
	"launchs/templates"
)

// fakeGitHub は、試験で使う、GitHub とコンテナレジストリの代わり。
type fakeGitHub struct {
	// runID, runStatus, runConclusion, headSHA は、最新の実行。runID が 0 なら、実行は無い。
	runID         int64
	runStatus     string
	runConclusion string
	headSHA       string
	// pullable は、認証なしで取得できるか。
	pullable bool
	// workflows は、コミットされた workflow の内容。
	workflows []string
}

// ServeHTTP は、呼ばれる API だけに応える。
func (fake *fakeGitHub) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	path := request.URL.Path
	switch {
	case path == "/user/repos":
		io.WriteString(writer, `[{"id":7,"full_name":"someone/my-app","default_branch":"main","private":false}]`)
	case strings.HasPrefix(path, "/repos/someone/my-app/git/trees/"):
		io.WriteString(writer, `{"tree":[{"path":"Dockerfile","type":"blob"}]}`)
	case path == "/repos/someone/my-app/contents/"+github.WorkflowPath && request.Method == http.MethodGet:
		writer.WriteHeader(http.StatusNotFound)
	case path == "/repos/someone/my-app/contents/"+github.WorkflowPath:
		var body struct {
			Content string `json:"content"`
		}
		_ = json.NewDecoder(request.Body).Decode(&body)
		content, _ := base64.StdEncoding.DecodeString(body.Content)
		fake.workflows = append(fake.workflows, string(content))
		io.WriteString(writer, `{"commit":{"sha":"c0"}}`)
	case path == "/repos/someone/my-app/actions/workflows/launchs.yml/runs":
		runs := []github.Run{}
		if fake.runID != 0 {
			runs = append(runs, github.Run{ID: fake.runID, Status: fake.runStatus, Conclusion: fake.runConclusion, HeadSHA: fake.headSHA, CreatedAt: time.Now().Format(time.RFC3339)})
		}
		_ = json.NewEncoder(writer).Encode(map[string]any{"workflow_runs": runs})
	case strings.HasSuffix(path, "/jobs"):
		io.WriteString(writer, `{"jobs":[{"steps":[{"name":"build","status":"completed","conclusion":"`+fake.runConclusion+`"}]}]}`)
	case path == "/token":
		io.WriteString(writer, `{"token":"anonymous"}`)
	case strings.HasPrefix(path, "/v2/"):
		if !fake.pullable {
			writer.WriteHeader(http.StatusNotFound)
		}
	default:
		writer.WriteHeader(http.StatusNotFound)
	}
}

// run は、最新の実行を差し替える。
func (fake *fakeGitHub) run(runID int64, status string, conclusion string, commit string) {
	fake.runID, fake.runStatus, fake.runConclusion, fake.headSHA = runID, status, conclusion, commit
}

// fakeStarter は、Workflow を開始したふりをする。
type fakeStarter struct {
	// applies は、開始を頼まれた実行。
	applies []string
	// configApplies は、反映を頼まれた deploy。
	configApplies []string
}

// StartTemplateApply は、ID を覚える。
func (starter *fakeStarter) StartTemplateApply(_ context.Context, applyID string) error {
	starter.applies = append(starter.applies, applyID)
	return nil
}

// StartDeployCreation は、何もしない。
func (starter *fakeStarter) StartDeployCreation(context.Context, string) error { return nil }

// StartConfigApply は、ID を覚える。
func (starter *fakeStarter) StartConfigApply(_ context.Context, deployID string) error {
	starter.configApplies = append(starter.configApplies, deployID)
	return nil
}

// StartMountsApply は、使わない(インターフェースを満たすだけ)。
func (starter *fakeStarter) StartMountsApply(context.Context, string) error { return nil }

// StartFilesApply は、使わない(インターフェースを満たすだけ)。
func (starter *fakeStarter) StartFilesApply(context.Context, string) error { return nil }

// StartConfigMapMountsApply は、使わない(インターフェースを満たすだけ)。
func (starter *fakeStarter) StartConfigMapMountsApply(context.Context, string) error { return nil }

// StartScale は、使わない(インターフェースを満たすだけ)。
func (starter *fakeStarter) StartScale(context.Context, string) error { return nil }

// StartDeletion は、使わない(インターフェースを満たすだけ)。
func (starter *fakeStarter) StartDeletion(context.Context, string) error { return nil }

// fakeHosts は、決まったホスト名を返す。
type fakeHosts struct{}

// Generate は、ホスト名を返す。
func (fakeHosts) Generate() (string, error) { return "a-b-c.example.test", nil }

// fakeDomains は、追加を頼まれた名前を覚える。
type fakeDomains struct {
	// added は、追加した名前。
	added []string
}

// Add は、名前を覚える。
func (domains *fakeDomains) Add(_ context.Context, _ string, _ string, _ string, subdomain string) (model.IngressDomain, model.Ingress, error) {
	// 呼ばれた名前を残す。
	domains.added = append(domains.added, subdomain)
	return model.IngressDomain{}, model.Ingress{}, nil
}

// TestRunnerBuildDeployAndAutoUpdate は、作成 → ビルド待ち → 失敗からの復帰 → 起動 → 自動の反映 → 削除の検知を、通しで確かめる。
func TestRunnerBuildDeployAndAutoUpdate(testingContext *testing.T) {
	ctx := context.Background()
	database := testdatabase.New(testingContext)
	fake := &fakeGitHub{}
	server := httptest.NewServer(fake)
	defer server.Close()
	// 持ち主と、プロジェクトと、GitHub の接続を用意する。
	projects := repository.NewProjectRepository(database)
	project := model.Project{ID: "project-1", UserID: "user-a", Name: "demo", Status: model.ProjectStatusActive}
	if createError := database.Create(&project).Error; createError != nil {
		testingContext.Fatal(createError)
	}
	cipher, cipherError := credential.NewCipher(base64.StdEncoding.EncodeToString(make([]byte, 32)))
	if cipherError != nil {
		testingContext.Fatal(cipherError)
	}
	encrypted, _ := cipher.Encrypt("gho_token")
	connections := repository.NewGitHubRepository(database)
	if saveError := connections.SaveConnection(ctx, &model.GitHubConnection{UserID: "user-a", Login: "someone", Credential: encrypted}); saveError != nil {
		testingContext.Fatal(saveError)
	}
	config := github.Config{ClientID: "client", ClientSecret: "secret", RedirectURL: "https://example.test/cb", WebBaseURL: server.URL, APIBaseURL: server.URL, RegistryBaseURL: server.URL}
	githubService := service.NewGitHubService(connections, cipher, config, []byte("key"))
	apps := repository.NewGitHubAppRepository(database)
	registry, registryError := template.Load(templates.Files)
	if registryError != nil {
		testingContext.Fatal(registryError)
	}
	quotas := repository.NewQuotaRepository(database)
	appService := service.NewGitHubAppService(githubService, apps, projects, quotas,
		service.Settings{Planner: planner.New(registry), Hostnames: repository.NewIngressDomainRepository(database), BaseDomain: "example.test", MaxVolumeSizeMB: 5120})
	starter := &fakeStarter{}
	deploys := repository.NewDeployRepository(database)
	applies := repository.NewTemplateApplyRepository(database)
	domains := &fakeDomains{}
	appRunner := New(Dependencies{Planner: planner.New(registry), Quotas: quotas, Domains: domains, Ingresses: repository.NewIngressRepository(database),
		Apps: apps, Connections: githubService, Builds: githubService.Client(), Projects: projects, Applies: applies, Starter: starter, Hosts: fakeHosts{}, Deploys: deploys,
		Updater: backendservice.NewDeployService(deploys, repository.NewDeployObservationRepository(database), starter), Logger: slog.New(slog.NewTextHandler(io.Discard, nil))})
	// 時刻を進めながら、1 回ずつ見回る。
	clock := time.Now()
	appRunner.now = func() time.Time { return clock }
	var appID string
	tick := func() model.GitHubApp {
		clock = clock.Add(2 * time.Minute)
		appRunner.Tick(ctx)
		found, findError := apps.FindByID(ctx, "user-a", appID)
		if findError != nil {
			testingContext.Fatal(findError)
		}
		return found
	}
	// 作成すると、workflow がコミットされる。
	input := service.CreateAppInput{ProjectID: project.ID, Repository: "someone/my-app", Choice: github.BuildChoice{Method: github.BuildMethodDockerfile, Context: ".", Dockerfile: "Dockerfile"}, Spec: "small", Port: 8080, AutoUpdate: true, Subdomain: "My-App"}
	created, createError := appService.Create(ctx, "user-a", input)
	if createError != nil {
		testingContext.Fatal(createError)
	}
	appID = created.ID
	if len(fake.workflows) != 1 || !strings.HasPrefix(fake.workflows[0], github.ManagedMarker) || !strings.Contains(fake.workflows[0], "# launchs-request: ") {
		testingContext.Fatalf("workflow が違います: %v", fake.workflows)
	}
	// 同じリポジトリは、二重に作れない。
	if _, duplicateError := appService.Create(ctx, "user-a", input); apperror.KindOf(duplicateError) != apperror.KindConflict {
		testingContext.Fatalf("二重に作れました: %v", duplicateError)
	}
	// ビルドに失敗すると failed。直して push すると(新しい実行)、待つ状態に戻る。
	fake.run(1, "completed", "failure", "sha1")
	if app := tick(); app.Status != model.GitHubAppStatusFailed || app.FailedStage != model.GitHubAppStageBuild || !strings.Contains(app.Message, "ビルドに失敗") {
		testingContext.Fatalf("失敗になっていません: %+v", app)
	}
	fake.run(2, "in_progress", "", "sha2")
	if app := tick(); app.Status != model.GitHubAppStatusBuilding || app.Message != "" {
		testingContext.Fatalf("待つ状態に戻っていません: %+v", app)
	}
	// 成功しても、取得できる前は、起動しない。
	fake.run(2, "completed", "success", "sha2")
	if app := tick(); app.Status != model.GitHubAppStatusBuilding || len(starter.applies) != 0 {
		testingContext.Fatalf("取得できないのに起動しました: %+v", app)
	}
	fake.pullable = true
	deploying := tick()
	if deploying.Status != model.GitHubAppStatusDeploying || len(starter.applies) != 1 || deploying.DeployID == "" || deploying.IngressID == "" || deploying.DeployedCommit != "sha2" {
		testingContext.Fatalf("起動を始めていません: %+v", deploying)
	}
	// 計画は、deploy、service、ingress の順。
	apply, applyError := applies.FindForWorker(ctx, deploying.ApplyID)
	if applyError != nil {
		testingContext.Fatal(applyError)
	}
	var plan templateplan.Plan
	if unmarshalError := json.Unmarshal(apply.Plan, &plan); unmarshalError != nil {
		testingContext.Fatal(unmarshalError)
	}
	if len(plan.Steps) != 3 || plan.Steps[0].Deploy.Image != "ghcr.io/someone/my-app/7:sha2" || plan.Steps[1].Service.Ports[0].Port != 8080 || plan.Steps[2].Ingress.Rules[0].Port != 8080 {
		testingContext.Fatalf("計画が違います: %s", apply.Plan)
	}
	// worker の代わりに、deploy を作って、実行を成功にする。
	deploy := model.Deploy{ID: deploying.DeployID, ProjectID: project.ID, UserID: "user-a", ImageRef: "ghcr.io/someone/my-app/7:sha2", Spec: "small", Replicas: 1, Status: model.DeployStatusActive, Env: []byte(`{}`)}
	if deployError := deploys.Create(ctx, &deploy); deployError != nil {
		testingContext.Fatal(deployError)
	}
	if _, finishError := applies.Finish(ctx, deploying.ApplyID, true, ""); finishError != nil {
		testingContext.Fatal(finishError)
	}
	if app := tick(); app.Status != model.GitHubAppStatusLive {
		testingContext.Fatalf("公開済みになっていません: %+v", app)
	}
	// 指定した独自の名前は、整えた形で 1 回だけ付ける。
	if len(domains.added) != 1 || domains.added[0] != "my-app" {
		testingContext.Fatalf("独自の名前が違います: %v", domains.added)
	}
	// 同じコミットなら、何もしない。
	if tick(); len(starter.configApplies) != 0 {
		testingContext.Fatal("同じコミットを反映しました")
	}
	// 未反映の変更があるあいだは、待つ。
	if updateError := database.Model(&model.Deploy{}).Where("id = ?", deploy.ID).Update("pending_env", []byte(`{"A":"1"}`)).Error; updateError != nil {
		testingContext.Fatal(updateError)
	}
	fake.run(3, "completed", "success", "sha3")
	if app := tick(); len(starter.configApplies) != 0 || app.DeployedCommit != "sha2" || !strings.Contains(app.Message, "まだ反映していない変更") {
		testingContext.Fatalf("未反映の変更があるのに反映しました: %+v", app)
	}
	if updateError := database.Model(&model.Deploy{}).Where("id = ?", deploy.ID).Update("pending_env", nil).Error; updateError != nil {
		testingContext.Fatal(updateError)
	}
	// 新しいコミットは、反映する。
	if app := tick(); len(starter.configApplies) != 1 || app.DeployedCommit != "sha3" || app.Message != "" {
		testingContext.Fatalf("反映していません: %+v %v", app, starter.configApplies)
	}
	updated, _ := deploys.FindForWorker(ctx, deploy.ID)
	if updated.PendingImageRef == nil || *updated.PendingImageRef != "ghcr.io/someone/my-app/7:sha3" {
		testingContext.Fatalf("イメージが違います: %+v", updated.PendingImageRef)
	}
	// 自動の反映を切ると、反映しない(見回りの保存で、設定は戻らない)。
	if setError := appService.SetAutoUpdate(ctx, "user-a", appID, false); setError != nil {
		testingContext.Fatal(setError)
	}
	fake.run(4, "completed", "success", "sha4")
	if app := tick(); app.AutoUpdate || app.DeployedCommit != "sha3" || len(starter.configApplies) != 1 {
		testingContext.Fatalf("切ったのに反映しました: %+v", app)
	}
	// deploy を消すと、結び付けも消える。
	if deleteError := database.Where("id = ?", deploy.ID).Delete(&model.Deploy{}).Error; deleteError != nil {
		testingContext.Fatal(deleteError)
	}
	clock = clock.Add(2 * time.Minute)
	appRunner.Tick(ctx)
	if _, findError := apps.FindByID(ctx, "user-a", appID); apperror.KindOf(findError) != apperror.KindNotFound {
		testingContext.Fatalf("記録が残っています: %v", findError)
	}
}
