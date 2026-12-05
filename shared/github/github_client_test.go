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
