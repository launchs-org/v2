package planner

import (
	"strings"
	"testing"

	"gorm.io/datatypes"

	"launchs/shared/model"
	"launchs/shared/template"
	"launchs/shared/templateplan"
	"launchs/templates"
)

// TestBuildWithOptions は、データベース、保存先、起動設定が、同梱のテンプレートから計画に入ることを確かめる。
func TestBuildWithOptions(testingContext *testing.T) {
	registry, loadError := template.Load(templates.Files)
	if loadError != nil {
		testingContext.Fatal(loadError)
	}
	// データベースごとの、接続先の環境変数と書き出し。
	for database, expected := range map[string][2]string{"postgres": {"DATABASE_URL", "postgres://"}, "mariadb": {"DATABASE_URL", "mysql://"}, "redis": {"REDIS_URL", "redis://"}} {
		app := model.GitHubApp{ImageName: "ghcr.io/a/b/1", Spec: "small", Port: 8080,
			Options: datatypes.JSON(`{"database":"` + database + `","mountPath":"/data","mountSizeMB":256,"env":{"MODE":"prod"},"command":"serve","args":["-v"]}`)}
		plan, buildError := New(registry).Build(app, "demo", "abc", []string{"a-b-c.example.test"})
		if buildError != nil {
			testingContext.Fatal(database, buildError)
		}
		deployID, ingressID := IDs(plan)
		deploy := plan.Steps[plan.StepIndex(templateplan.StepDeploy, "app")].Deploy
		if deployID == "" || ingressID == "" || deploy.Env["MODE"] != "prod" || deploy.Command != "serve" || len(deploy.Args) != 1 || deploy.Mounts[0].Path != "/data" {
			testingContext.Fatalf("%s: アプリが違います: %+v", database, deploy)
		}
		// 接続先は、目印を含み、作った service の DNS 名に置き換えられる。
		url := deploy.Env[expected[0]]
		if !strings.HasPrefix(url, expected[1]) || !templateplan.HasUnresolvedDNS(url, plan.DNSToken) {
			testingContext.Fatalf("%s: 接続先が違います: %q", database, url)
		}
		// データベースの service は、アプリの deploy より先にある。
		for index, step := range plan.Steps {
			if step.Kind == templateplan.StepService && step.Name != "app" && index > plan.StepIndex(templateplan.StepDeploy, "app") {
				testingContext.Fatalf("%s: 順番が違います", database)
			}
		}
		needs := template.Needs(plan)
		if needs.Volumes != 2 || needs.DeploysBySpec["small"] != 1 || needs.DeploysBySpec["medium"] != 1 {
			testingContext.Fatalf("%s: 必要な量が違います: %+v", database, needs)
		}
	}
	// 何も指定しなければ、deploy だけ(公開しないとき)。
	plan, buildError := New(registry).Build(model.GitHubApp{ImageName: "ghcr.io/a/b/1", Spec: "small"}, "demo", "abc", nil)
	if buildError != nil || len(plan.Steps) != 1 {
		testingContext.Fatalf("計画が違います: %+v %v", plan.Steps, buildError)
	}
}
