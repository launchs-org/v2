// Package planner は、GitHub から作るアプリの部品の計画(テンプレートと同じ形)を組み立てる。
package planner

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net/url"
	"strconv"

	"github.com/google/uuid"

	"launchs/shared/apperror"
	"launchs/shared/model"
	"launchs/shared/template"
	"launchs/shared/templateplan"
)

const (
	// appName は、利用者のアプリの部品の名前。
	appName = "app"
	// storageName は、利用者のアプリの保存先の名前(データベースの部品の名前と重ならない)。
	storageName = "storage"
)

// Planner は、計画を組み立てる。データベースは、同梱のテンプレートをそのまま使う。
type Planner struct {
	// templates は、同梱のテンプレート。
	templates *template.Registry
}

// New は、Planner を作る。
//
// 引数:
//   - templates: 同梱のテンプレート。
//
// 戻り値:
//   - 作った Planner。
func New(templates *template.Registry) *Planner {
	// テンプレートを持たせて返す。
	return &Planner{templates: templates}
}

// OptionsOf は、アプリに保存した任意の設定を読む。
//
// 引数:
//   - app: アプリ。
//
// 戻り値:
//   - 設定、壊れていればエラー。
func OptionsOf(app model.GitHubApp) (model.GitHubAppOptions, error) {
	// 保存していなければ、何も指定しない。
	var options model.GitHubAppOptions
	if len(app.Options) == 0 {
		return options, nil
	}
	decodeError := json.Unmarshal(app.Options, &options)
	return options, decodeError
}

// database は、データベースの部品と、アプリに渡す接続先の環境変数を作る。
//
// 引数:
//   - plan: 部品を足す計画。
//   - options: 任意の設定。
//
// 戻り値:
//   - 環境変数の名前と値、作れなければエラー。
func (planner *Planner) database(plan *templateplan.Plan, options model.GitHubAppOptions) (string, string, error) {
	// テンプレートを選ぶ。
	found, exists := planner.templates.Get(options.Database)
	if !exists {
		return "", "", apperror.New(apperror.KindInvalidRequest, "指定できないデータベースです")
	}
	// 大きさだけを指定し、password は自動で作る。
	input := map[string]string{}
	if options.DatabaseStorageMB != 0 {
		input["storage"] = strconv.Itoa(options.DatabaseStorageMB)
	}
	values, valuesError := template.ResolveValues(found, input)
	if valuesError != nil {
		return "", "", apperror.Wrap(apperror.KindInvalidRequest, "データベースの大きさが、正しくありません", valuesError)
	}
	built, buildError := template.BuildPlan(found, values, template.PlanOptions{ProjectName: plan.ProjectName, DNSToken: plan.DNSToken,
		NewID: func(prefix string) string { return prefix + uuid.NewString() }})
	if buildError != nil {
		return "", "", buildError
	}
	plan.Steps = append(plan.Steps, built.Steps...)
	// 接続先は、作る service の DNS 名(起動の直前に、置き換わる)。
	deployName := ""
	for _, step := range built.Steps {
		if step.Kind == templateplan.StepService {
			deployName = step.Service.Deploy
		}
	}
	if deployName == "" {
		return "", "", apperror.New(apperror.KindInternal, "データベースの接続先がありません")
	}
	host := templateplan.DNSToken(plan.DNSToken, deployName)
	// 目印は URL の書き方に変換されないように、文字列でつなぐ。
	switch options.Database {
	case "redis":
		return "REDIS_URL", "redis://:" + url.QueryEscape(values["password"]) + "@" + host + ":6379", nil
	case "mariadb":
		return "DATABASE_URL", "mysql://" + url.UserPassword(values["user"], values["password"]).String() + "@" + host + ":3306/" + values["database"], nil
	}
	return "DATABASE_URL", "postgres://" + url.UserPassword(values["user"], values["password"]).String() + "@" + host + ":5432/" + values["database"] + "?sslmode=disable", nil
}

// Build は、アプリの計画を作る。順は、データベース → 保存先 → アプリ → service → ingress。
//
// 引数:
//   - app: アプリ。
//   - projectName: 作る先のプロジェクトの名前。
//   - commit: 起動するイメージのコミット。
//   - hosts: ホスト名の候補(公開するときだけ使う)。
//
// 戻り値:
//   - 計画、作れなければエラー。
func (planner *Planner) Build(app model.GitHubApp, projectName string, commit string, hosts []string) (templateplan.Plan, error) {
	// 任意の設定を読む。
	options, optionsError := OptionsOf(app)
	if optionsError != nil {
		return templateplan.Plan{}, optionsError
	}
	// ほかの実行と重ならない、目印の値。
	tokenBytes := make([]byte, 8)
	if _, randomError := rand.Read(tokenBytes); randomError != nil {
		return templateplan.Plan{}, randomError
	}
	plan := templateplan.Plan{ProjectName: projectName, DNSToken: hex.EncodeToString(tokenBytes)}
	env := map[string]string{}
	// データベースを先に作る。
	if options.Database != "" {
		name, value, databaseError := planner.database(&plan, options)
		if databaseError != nil {
			return templateplan.Plan{}, databaseError
		}
		env[name] = value
	}
	// 利用者が同じ名前を指定したら、利用者の値を使う。
	for name, value := range options.Env {
		env[name] = value
	}
	deploy := &templateplan.DeployPlan{Image: app.ImageRef(commit), Spec: app.Spec, Replicas: 1, Env: env, Command: options.Command, Args: options.Args}
	// 消えない保存先。
	if options.MountPath != "" {
		plan.Steps = append(plan.Steps, templateplan.Step{Kind: templateplan.StepVolume, Name: storageName, ID: model.VolumeIDPrefix + uuid.NewString(),
			Volume: &templateplan.VolumePlan{SizeMB: options.MountSizeMB}})
		deploy.Mounts = []templateplan.MountPlan{{Volume: storageName, Path: options.MountPath}}
	}
	plan.Steps = append(plan.Steps, templateplan.Step{Kind: templateplan.StepDeploy, Name: appName, ID: model.DeployIDPrefix + uuid.NewString(), Deploy: deploy})
	// 公開しないなら、ここまで。
	if app.Port == 0 {
		return plan, nil
	}
	plan.Hosts = hosts
	plan.Steps = append(plan.Steps,
		templateplan.Step{Kind: templateplan.StepService, Name: appName, ID: model.ServiceIDPrefix + uuid.NewString(),
			Service: &templateplan.ServicePlan{Deploy: appName, Ports: []model.ServicePort{{Name: "web", Port: app.Port, Protocol: "tcp"}}}},
		templateplan.Step{Kind: templateplan.StepIngress, Name: "ingress", ID: model.IngressIDPrefix + uuid.NewString(),
			Ingress: &templateplan.IngressPlan{Rules: []templateplan.IngressRulePlan{{Path: "/", Deploy: appName, Port: app.Port}}}})
	return plan, nil
}

// IDs は、計画の中の、アプリの deploy と ingress の ID を返す。
//
// 引数:
//   - plan: 計画。
//
// 戻り値:
//   - deploy の ID、ingress の ID(公開しなければ空)。
func IDs(plan templateplan.Plan) (string, string) {
	// アプリの部品の名前で探す(データベースの部品は、含めない)。
	return plan.IDOf(templateplan.StepDeploy, appName), plan.IDOf(templateplan.StepIngress, "ingress")
}

// ConfigMapCount は、計画が作る ConfigMap の数を返す。
//
// 引数:
//   - plan: 計画。
//
// 戻り値:
//   - 数。
func ConfigMapCount(plan templateplan.Plan) int {
	// ステップを数える。
	count := 0
	for _, step := range plan.Steps {
		if step.Kind == templateplan.StepConfigMap {
			count++
		}
	}
	return count
}
