package app

import "strings"

// docsBaseURL は、利用者向けのドキュメント(GitHub Pages)の入口。
const docsBaseURL = "https://launchs-org.github.io/v2/"

// DocLink は、ドキュメントの 1 ページへのリンク。
type DocLink struct {
	// Title は、ページの題(人が読む)。
	Title string `json:"title"`

	// URL は、ページの URL。
	URL string `json:"url"`
}

// rootDocs は、全体の help に出す、はじめに読むページ。
var rootDocs = []DocLink{
	{"はじめに(launchs とは)", docsBaseURL + "start.html"},
	{"はじめてのデプロイ(初心者向け)", docsBaseURL + "first-deploy.html"},
	{"ゼロから始める(AI に貼るだけの文章つき)", docsBaseURL + "start-with-ai.html"},
	{"AI に任せて、かんたんにデプロイする(トークン、スキル、Windows の準備)", docsBaseURL + "agent-deploy.html"},
	{"CLI の使い方と、AI に任せる方法", docsBaseURL + "cli.html"},
	{"push のたびに自動でデプロイする(CI/CD)", docsBaseURL + "cicd.html"},
	{"困ったとき(よくある質問)", docsBaseURL + "faq.html"},
	{"API の一覧", docsBaseURL + "api.html"},
}

// commandDocs は、コマンドの先頭の名前ごとの、くわしいページ(docs/<名前>.md)。
var commandDocs = map[string][]DocLink{
	"deploys":   {{"はじめてのデプロイ", docsBaseURL + "first-deploy.html"}, {"deploy(アプリを動かす)", docsBaseURL + "deploy.html"}, {"自動デプロイ(CI/CD)", docsBaseURL + "cicd.html"}},
	"publish":   {{"アプリを公開する(URL)", docsBaseURL + "publish.html"}, {"Ingress とは", docsBaseURL + "what-is-ingress.html"}},
	"services":  {{"Service とは", docsBaseURL + "what-is-service.html"}, {"アプリを公開する(URL)", docsBaseURL + "publish.html"}},
	"ingresses": {{"アプリを公開する(URL)", docsBaseURL + "publish.html"}, {"Ingress とは", docsBaseURL + "what-is-ingress.html"}},
	"volumes":   {{"データを消さずに置く(ボリューム)", docsBaseURL + "storage.html"}, {"ボリュームとは", docsBaseURL + "what-is-volume.html"}},
	"templates": {{"テンプレートから作る(DB など)", docsBaseURL + "templates.html"}},
	"forward":   {{"手元から、DB などにつなぐ", docsBaseURL + "connect.html"}, {"データベースを使う", docsBaseURL + "database.html"}},
	"projects":  {{"考え方(プロジェクト、deploy など)", docsBaseURL + "concepts.html"}, {"タスクとは", docsBaseURL + "what-is-task.html"}},
	"api":       {{"API の一覧", docsBaseURL + "api.html"}},
	"skills":    {{"AI に任せて、かんたんにデプロイする", docsBaseURL + "agent-deploy.html"}, {"CLI の使い方と、AI に任せる方法", docsBaseURL + "cli.html"}},
	"guide":     {{"CLI の使い方と、AI に任せる方法", docsBaseURL + "cli.html"}},
	"login":     {{"CLI の使い方と、AI に任せる方法", docsBaseURL + "cli.html"}},
	"whoami":    {{"CLI の使い方と、AI に任せる方法", docsBaseURL + "cli.html"}},
	"quota":     {{"よくある質問(上限について)", docsBaseURL + "faq.html"}},
}

// envDocs は、環境変数のコマンド(deploys env …)に足す、ページ。
var envDocs = DocLink{"環境変数と .env ファイル", docsBaseURL + "env-file.html"}

// monitoringDocs は、ログとメトリクスのコマンドに足す、ページ。
var monitoringDocs = DocLink{"ログとメトリクスを見る", docsBaseURL + "monitoring.html"}

// docsFor は、コマンドに関係するドキュメントのリンクを返す。
//
// 引数:
//   - path: コマンドの名前(例: ["deploys", "env", "set"])。
//
// 戻り値:
//   - リンクの一覧(無ければ、CLI のページだけ)。
func docsFor(path []string) []DocLink {
	// 先頭の名前に合うページを集める。
	var links []DocLink
	if len(path) > 0 {
		links = append(links, commandDocs[path[0]]...)
	}
	// 環境変数、ログ、メトリクスは、専用のページを足す。
	joined := strings.Join(path, " ")
	if strings.HasPrefix(joined, "deploys env") {
		links = append([]DocLink{envDocs}, links...)
	}
	if joined == "deploys logs" || joined == "deploys metrics" {
		links = append([]DocLink{monitoringDocs}, links...)
	}
	// 何も無ければ、CLI のページ。
	if len(links) == 0 {
		links = []DocLink{{"CLI の使い方と、AI に任せる方法", docsBaseURL + "cli.html"}}
	}
	return links
}
