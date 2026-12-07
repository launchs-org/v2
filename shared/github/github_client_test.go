package github

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestRenderWorkflow は、実在するパスだけを埋め込み、それ以外を断ることを確かめる。
func TestRenderWorkflow(testingContext *testing.T) {
	// 対象のリポジトリと構成。
	repository := Repository{ID: 42, FullName: "Someone/App", DefaultBranch: "main"}
	entries := []TreeEntry{{Path: "web", Type: "tree"}, {Path: "web/Dockerfile", Type: "blob"}, {Path: "bad'dir", Type: "tree"}}
	// 正しい選択は、埋め込まれる。
	content, renderError := RenderWorkflow(repository, entries, BuildChoice{Method: BuildMethodDockerfile, Context: "web", Dockerfile: "web/Dockerfile"})
	if renderError != nil {
		testingContext.Fatal(renderError)
	}
	// 印と、選んだ値があること。
	for _, expected := range []string{ManagedMarker, `branches: ["main"]`, "BUILD_CONTEXT: './web'", "DOCKERFILE: './web/Dockerfile'"} {
		if !strings.Contains(content, expected) {
			testingContext.Errorf("%q がありません", expected)
		}
	}
	// 断るべき選択の一覧。
	invalidChoices := []BuildChoice{
		{Method: BuildMethodRailpack, Context: "../etc"},
		{Method: BuildMethodRailpack, Context: "bad'dir"},
		{Method: BuildMethodDockerfile, Context: ".", Dockerfile: "missing"},
		{Method: "shell", Context: "."},
	}
	// どれも断られること。
	for _, invalidChoice := range invalidChoices {
		if _, invalidError := RenderWorkflow(repository, entries, invalidChoice); !errors.Is(invalidError, ErrInvalidBuildChoice) {
			testingContext.Errorf("受け付けました: %+v", invalidChoice)
		}
	}
	// 危ないブランチ名は、断ること。
	if _, branchError := RenderWorkflow(Repository{DefaultBranch: `a"b`}, entries, BuildChoice{Method: BuildMethodRailpack, Context: "."}); !errors.Is(branchError, ErrInvalidBuildChoice) {
		testingContext.Error("危ないブランチ名を受け付けました")
	}
	// イメージ名は、小文字で、番号を含むこと。
	if repository.ImageName() != "ghcr.io/someone/app/42" {
		testingContext.Errorf("イメージ名が違います: %s", repository.ImageName())
	}
}

// TestPutWorkflow は、bot の名義でコミットし、知らないファイルは上書きしないことを確かめる。
func TestPutWorkflow(testingContext *testing.T) {
	// すでにあるファイルの内容(空なら、無い扱い)。
	existing := ""
	// 最後に受け取ったコミットの作成者。
	author := ""
	// 偽の GitHub。
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		// 取得は、状態に応じて返す。
		if request.Method == http.MethodGet {
			if existing == "" {
				writer.WriteHeader(http.StatusNotFound)
				return
			}
			io.WriteString(writer, `{"sha":"old","content":"`+base64.StdEncoding.EncodeToString([]byte(existing))+`"}`)
			return
		}
		// 更新は、作成者を記録する。
		var body struct {
			Author struct {
				Name string `json:"name"`
			} `json:"author"`
		}
		json.NewDecoder(request.Body).Decode(&body)
		author = body.Author.Name
		io.WriteString(writer, `{"commit":{"sha":"new"}}`)
	}))
	defer server.Close()
	// 偽の GitHub につなぐ。
	client := NewClient(Config{APIBaseURL: server.URL})
	repository := Repository{FullName: "someone/app"}
	// 無ければ、作る。
	commit, createError := client.PutWorkflow(context.Background(), "token", repository, ManagedMarker)
	if createError != nil || commit != "new" || author != "launchs-bot" {
		testingContext.Fatalf("作成に失敗: %q %q %v", commit, author, createError)
	}
	// 利用者が書いたファイルは、上書きしない。
	existing = "name: mine"
	if _, overwriteError := client.PutWorkflow(context.Background(), "token", repository, ManagedMarker); !errors.Is(overwriteError, ErrNotManaged) {
		testingContext.Fatalf("上書きしました: %v", overwriteError)
	}
	// 名前の形が違うものは、問い合わせない。
	if _, nameError := client.Repository(context.Background(), "token", "../x"); !errors.Is(nameError, ErrNotFound) {
		testingContext.Fatalf("受け付けました: %v", nameError)
	}
}

// TestBranchTarget は、選んだブランチが、読み取り、コミット、実行の確認、workflow の全てに使われることを確かめる。
func TestBranchTarget(testingContext *testing.T) {
	// 受け取ったリクエストを、順に記録する。
	requests := []string{}
	// コミット先のブランチ。
	committed := ""
	// 偽の GitHub。
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		requests = append(requests, request.Method+" "+request.URL.RequestURI())
		// コミットは、ブランチを記録する。
		if request.Method == http.MethodPut {
			var body struct {
				Branch string `json:"branch"`
			}
			json.NewDecoder(request.Body).Decode(&body)
			committed = body.Branch
			io.WriteString(writer, `{"commit":{"sha":"new"}}`)
			return
		}
		// workflow は、まだ無いことにする。
		if strings.Contains(request.URL.Path, "/contents/.github/") {
			writer.WriteHeader(http.StatusNotFound)
			return
		}
		io.WriteString(writer, `{}`)
	}))
	defer server.Close()
	client := NewClient(Config{APIBaseURL: server.URL})
	repository := Repository{FullName: "someone/app", DefaultBranch: "main", Branch: "feature/new"}
	// 4 つの操作を行う。
	_, _, treeError := client.Tree(context.Background(), "token", repository)
	_, contentError := client.FileContent(context.Background(), "token", repository, "Dockerfile")
	_, putError := client.PutWorkflow(context.Background(), "token", repository, ManagedMarker)
	_, runsError := client.Runs(context.Background(), "token", repository)
	if failure := errors.Join(treeError, contentError, putError, runsError); failure != nil {
		testingContext.Fatal(failure)
	}
	// どれも、選んだブランチを指定する。
	joined := strings.Join(requests, "\n")
	for _, expected := range []string{"/git/trees/feature%2Fnew?", "/contents/Dockerfile?ref=feature%2Fnew", "launchs.yml?ref=feature%2Fnew", "&branch=feature%2Fnew"} {
		if !strings.Contains(joined, expected) {
			testingContext.Errorf("%s がありません:\n%s", expected, joined)
		}
	}
	if committed != "feature/new" {
		testingContext.Errorf("コミット先が違います: %q", committed)
	}
	// workflow は、そのブランチの push で動く。
	content, renderError := RenderWorkflow(repository, nil, BuildChoice{Method: BuildMethodRailpack, Context: "."})
	if renderError != nil || !strings.Contains(content, `branches: ["feature/new"]`) {
		testingContext.Errorf("ブランチが違います: %v", renderError)
	}
	// パターンと解釈される名前は、断る。
	repository.Branch = "release*"
	if _, patternError := RenderWorkflow(repository, nil, BuildChoice{Method: BuildMethodRailpack, Context: "."}); !errors.Is(patternError, ErrInvalidBuildChoice) {
		testingContext.Errorf("受け付けました: %v", patternError)
	}
}

// TestPublicRepositoriesAndPermissions は、organization も含めて複数ページを読み、書き込めないものを見分け、
// 許可されていない操作を、回数の上限と区別することを確かめる。
func TestPublicRepositoriesAndPermissions(testingContext *testing.T) {
	// 偽の GitHub。1 ページ目は 100 件、2 ページ目は 1 件。
	remaining := "10"
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path != "/user/repos" {
			writer.Header().Set("X-RateLimit-Remaining", remaining)
			writer.WriteHeader(http.StatusForbidden)
			return
		}
		if request.URL.Query().Get("affiliation") != "owner,organization_member" {
			writer.WriteHeader(http.StatusNotFound)
			return
		}
		count := 100
		if request.URL.Query().Get("page") == "2" {
			count = 1
		}
		_ = json.NewEncoder(writer).Encode(make([]Repository, count))
	}))
	defer server.Close()
	client := NewClient(Config{APIBaseURL: server.URL, WebBaseURL: "https://github.test", ClientID: "abc"})
	// 2 ページ分を読む。
	repositories, listError := client.PublicRepositories(context.Background(), "token")
	if listError != nil || len(repositories) != 101 {
		testingContext.Fatalf("件数が違います: %d %v", len(repositories), listError)
	}
	// 書き込めるのは、権限があり、アーカイブされていないもの。
	if !(Repository{}).Writable() || !(Repository{Permissions: &RepositoryPermissions{Push: true}}).Writable() ||
		(Repository{Permissions: &RepositoryPermissions{}}).Writable() || (Repository{Archived: true}).Writable() {
		testingContext.Error("書き込めるかの判定が違います")
	}
	// 残りがある 403 は、許可の問題。残りが 0 の 403 は、そうしない。
	if _, forbiddenError := client.Login(context.Background(), "token"); !errors.Is(forbiddenError, ErrForbidden) {
		testingContext.Errorf("ErrForbidden ではありません: %v", forbiddenError)
	}
	remaining = "0"
	if _, limitError := client.Login(context.Background(), "token"); limitError == nil || errors.Is(limitError, ErrForbidden) {
		testingContext.Errorf("回数の上限を、許可の問題にしました: %v", limitError)
	}
	if client.PermissionsURL() != "https://github.test/settings/connections/applications/abc" {
		testingContext.Errorf("画面の URL が違います: %s", client.PermissionsURL())
	}
	// 許可の画面では、毎回アカウントを選び直させる。
	if authorizeURL := client.AuthorizeURL("state"); !strings.Contains(authorizeURL, "prompt=select_account") {
		testingContext.Errorf("アカウントの選び直しがありません: %s", authorizeURL)
	}
}

// TestInstanceWorkflowPath は、インスタンスの ID で、workflow のファイル名が分かれることと、認める workflow の形を確認する。
func TestInstanceWorkflowPath(testingContext *testing.T) {
	// ID が無ければ従来の名前、あれば「<ID>-launchs.yml」。
	if got := (Config{}).WorkflowPath(); got != ".github/workflows/launchs.yml" {
		testingContext.Errorf("ID なし: %s", got)
	}
	if got := (Config{InstanceID: "shconn"}).WorkflowPath(); got != ".github/workflows/shconn-launchs.yml" {
		testingContext.Errorf("ID あり: %s", got)
	}
	// ID の形の検査。
	for instanceID, valid := range map[string]bool{"": true, "shconn": true, "a-1": true, "Shconn": false, "-a": false, "a/b": false, "a.b": false} {
		if ValidInstanceID(instanceID) != valid {
			testingContext.Errorf("%q の検査が違います", instanceID)
		}
	}
	// 別のインスタンスが、同じリポジトリの別のファイルを、上書きしない: ID ごとに、別のパスを調べる。
	var paths []string
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		paths = append(paths, request.Method+" "+request.URL.Path)
		if request.Method == http.MethodGet {
			writer.WriteHeader(http.StatusNotFound)
			return
		}
		io.WriteString(writer, `{"commit":{"sha":"abc"}}`)
	}))
	defer server.Close()
	repository := Repository{FullName: "someone/app", DefaultBranch: "main"}
	for _, instanceID := range []string{"", "shconn"} {
		if _, putError := NewClient(Config{APIBaseURL: server.URL, InstanceID: instanceID}).PutWorkflow(context.Background(), "token", repository, ManagedMarker); putError != nil {
			testingContext.Fatal(putError)
		}
	}
	joined := strings.Join(paths, "\n")
	for _, expected := range []string{"PUT /repos/someone/app/contents/.github/workflows/launchs.yml", "PUT /repos/someone/app/contents/.github/workflows/shconn-launchs.yml"} {
		if !strings.Contains(joined, expected) {
			testingContext.Errorf("%s がありません:\n%s", expected, joined)
		}
	}
	// 認める workflow の形(従来の名前と、ID つき)。別の名前は認めない。
	for ref, want := range map[string]bool{
		"a/b/.github/workflows/launchs.yml@refs/heads/main":        true,
		"a/b/.github/workflows/shconn-launchs.yml@refs/heads/main": true,
		"a/b/.github/workflows/other.yml@refs/heads/main":          false,
		"a/b/.github/workflows/x/launchs.yml@refs/heads/main":      false,
		"a/b/.github/workflows/Shconn-launchs.yml@refs/heads/main": false,
	} {
		if (ActionsClaims{WorkflowRef: ref}).FromManagedWorkflow() != want {
			testingContext.Errorf("%s の判定が違います", ref)
		}
	}
}
