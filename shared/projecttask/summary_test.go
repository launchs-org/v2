package projecttask

import (
	"strings"
	"testing"

	"launchs/shared/workflow"
)

// TestSummarize は、入力と結果の要約が、秘密を出さず、短く整うことを確かめる。
func TestSummarize(testingT *testing.T) {
	type input struct {
		DeployID string
		Replicas int
		Enabled  bool
		Env      map[string]string
		Token    string
		Ports    []int
		Nested   struct{ A string }
		Empty    string
	}
	testCases := []struct {
		name  string
		value any
		want  string
	}{
		{name: "値が無ければ空", value: nil, want: ""},
		{name: "文字列、数、真偽値、配列の件数、入れ子の印を出す", value: input{DeployID: "deploy-1", Replicas: 3, Enabled: true, Ports: []int{80, 443}}, want: "DeployID=deploy-1, Enabled=true, Nested={…}, Ports=[2 件], Replicas=3"},
		{name: "秘密を含みうる名前は出さない", value: input{DeployID: "deploy-1", Env: map[string]string{"A": "b"}, Token: "gho_secret"}, want: "DeployID=deploy-1, Enabled=false, Nested={…}, Replicas=0"},
		{name: "表にならない値は、文字列として整える", value: "Bearer abc.def", want: "\"Bearer ***\""},
	}
	for _, testCase := range testCases {
		testingT.Run(testCase.name, func(subTestingT *testing.T) {
			if got := Summarize(testCase.value); got != testCase.want {
				subTestingT.Fatalf("Summarize() = %q, want %q", got, testCase.want)
			}
		})
	}
}

// TestSummarizeTruncates は、長い値と、長い要約が、切られることを確かめる。
func TestSummarizeTruncates(testingT *testing.T) {
	long := Summarize(map[string]string{"Name": strings.Repeat("あ", 200)})
	if !strings.Contains(long, "…") || len([]rune(long)) > MaxSummaryRunes+1 {
		testingT.Fatalf("長い値が切られていません: %q", long)
	}
	fields := map[string]string{}
	for index := 0; index < 40; index++ {
		fields["field"+strings.Repeat("x", index)] = strings.Repeat("v", 50)
	}
	if got := Summarize(fields); len([]rune(got)) > MaxSummaryRunes+1 {
		testingT.Fatalf("要約が長すぎます: %d 文字", len([]rune(got)))
	}
}

// TestLabelOf は、手順の定義にある Activity は表示名に、無いものは名前のままになることを確かめる。
func TestLabelOf(testingT *testing.T) {
	if got := LabelOf(workflow.CreateDeployWorkflowName, workflow.WaitDeploymentReadyActivityName); got != "起動を待つ" {
		testingT.Fatalf("LabelOf() = %q", got)
	}
	if got := LabelOf(workflow.CreateDeployWorkflowName, "UnknownActivity"); got != "UnknownActivity" {
		testingT.Fatalf("LabelOf() = %q", got)
	}
}
