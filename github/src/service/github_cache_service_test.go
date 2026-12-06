package service

import (
	"context"
	"encoding/base64"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"launchs/shared/credential"
	"launchs/shared/database/testdatabase"
	"launchs/shared/github"
	"launchs/shared/model"
	"launchs/shared/repository"
)

// TestGitHubCache は、画面の読み取りが GitHub を呼ばないこと、依頼を処理すると控えが返ること、
// 古くなるまで呼び直さないこと、解除で控えが消えることを確かめる。
func TestGitHubCache(testingContext *testing.T) {
	ctx := context.Background()
	database := testdatabase.New(testingContext)
	// 偽の GitHub は、呼ばれた回数を数える。
	var calls atomic.Int32
	// 構成の読み取りを、途中から成功させる。
	var sourceReadable atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		calls.Add(1)
		switch request.URL.Path {
		case "/user/repos":
			io.WriteString(writer, `[{"id":1,"full_name":"someone/my-app","default_branch":"main"}]`)
		case "/repos/someone/my-app/branches":
			// 構成の読み取りが成功するのは、有効にしたあとだけ。
			if !sourceReadable.Load() {
				writer.WriteHeader(http.StatusNotFound)
				return
			}
			io.WriteString(writer, `[{"name":"main"},{"name":"feature/new"}]`)
		case "/repos/someone/my-app/git/trees/main", "/repos/someone/my-app/git/trees/feature/new":
			// ブランチごとに、違う中身を返す。
			name := "main-folder"
			if strings.HasSuffix(request.URL.Path, "feature/new") {
				name = "new-folder"
			}
			io.WriteString(writer, `{"tree":[{"path":"`+name+`","type":"tree"},{"path":"`+name+`/go.mod","type":"blob"}]}`)
		default:
			writer.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	// 接続を用意する。
	cipher, cipherError := credential.NewCipher(base64.StdEncoding.EncodeToString(make([]byte, 32)))
	if cipherError != nil {
		testingContext.Fatal(cipherError)
	}
	encrypted, _ := cipher.Encrypt("gho_token")
	connections := repository.NewGitHubRepository(database)
	connection := model.GitHubConnection{UserID: "user-a", Login: "someone", Credential: encrypted}
	if saveError := connections.SaveConnection(ctx, &connection); saveError != nil {
		testingContext.Fatal(saveError)
	}
	config := github.Config{ClientID: "client", ClientSecret: "secret", RedirectURL: "https://example.test/cb", WebBaseURL: server.URL, APIBaseURL: server.URL}
	githubService := NewGitHubService(connections, cipher, config, []byte("key"))
	clock := time.Now()
	githubService.now = func() time.Time { return clock }
	cacheService := NewGitHubCacheService(githubService, repository.NewGitHubCacheRepository(database))
	// read は、一覧を読む。
	read := func(forced bool) RepositoryList {
		list, readError := cacheService.Repositories(ctx, "user-a", forced)
		if readError != nil {
			testingContext.Fatal(readError)
		}
		return list
	}
	// sync は、依頼を処理する。
	sync := func() {
		if syncError := cacheService.Sync(ctx); syncError != nil {
			testingContext.Fatal(syncError)
		}
	}
	// 最初は、依頼中で、GitHub は呼ばれない。
	if first := read(false); !first.Loading || len(first.Names) != 0 || calls.Load() != 0 {
		testingContext.Fatalf("最初の読み取りが違います: %+v calls=%d", first, calls.Load())
	}
	// 依頼を処理すると、控えが返り、何度読んでも呼ばれない。
	sync()
	for range 3 {
		if list := read(false); list.Loading || len(list.Names) != 1 || list.Names[0] != "someone/my-app" {
			testingContext.Fatalf("控えが違います: %+v", list)
		}
	}
	sync()
	if calls.Load() != 1 {
		testingContext.Fatalf("呼びすぎです: %d", calls.Load())
	}
	// 直後の「更新」は無視し、少し置けば取り直す。
	if read(true).Loading {
		testingContext.Fatal("直後の更新を受け付けました")
	}
	clock = clock.Add(11 * time.Second)
	if !read(true).Loading {
		testingContext.Fatal("更新を受け付けません")
	}
	sync()
	// 5 分たてば、画面を開いただけで取り直す(古い控えは返し続ける)。
	clock = clock.Add(6 * time.Minute)
	if stale := read(false); !stale.Loading || len(stale.Names) != 1 {
		testingContext.Fatalf("古い控えの扱いが違います: %+v", stale)
	}
	sync()
	if calls.Load() != 3 {
		testingContext.Fatalf("回数が違います: %d", calls.Load())
	}
	// 一覧に無いリポジトリは、依頼できない。
	if _, sourceError := cacheService.Source(ctx, "user-a", "other/repo", "", false); sourceError == nil {
		testingContext.Fatal("一覧に無いリポジトリを受け付けました")
	}
	// 読み取りに失敗したら、理由を残す。
	if _, sourceError := cacheService.Source(ctx, "user-a", "someone/my-app", "", false); sourceError != nil {
		testingContext.Fatal(sourceError)
	}
	sync()
	if failed, sourceError := cacheService.Source(ctx, "user-a", "someone/my-app", "", false); sourceError != nil || failed.Loading || failed.Error == "" {
		testingContext.Fatalf("失敗の理由がありません: %+v %v", failed, sourceError)
	}
	// 既定のブランチを読めるようになると、選べるブランチが分かる。
	sourceReadable.Store(true)
	clock = clock.Add(11 * time.Second)
	if _, sourceError := cacheService.Source(ctx, "user-a", "someone/my-app", "", true); sourceError != nil {
		testingContext.Fatal(sourceError)
	}
	sync()
	base, baseError := cacheService.Source(ctx, "user-a", "someone/my-app", "", false)
	if baseError != nil || base.View.Branch != "main" || base.View.DefaultBranch != "main" || len(base.View.Branches) != 2 {
		testingContext.Fatalf("ブランチがありません: %+v %v", base, baseError)
	}
	// 知らないブランチは、依頼できない。
	if _, unknownError := cacheService.Source(ctx, "user-a", "someone/my-app", "nothing", false); unknownError == nil {
		testingContext.Fatal("知らないブランチを受け付けました")
	}
	// 選んだブランチは、別の控えとして、そのブランチの中身を読む。
	if _, sourceError := cacheService.Source(ctx, "user-a", "someone/my-app", "feature/new", false); sourceError != nil {
		testingContext.Fatal(sourceError)
	}
	sync()
	other, otherError := cacheService.Source(ctx, "user-a", "someone/my-app", "feature/new", false)
	if otherError != nil || other.View.Branch != "feature/new" || !slices.ContainsFunc(other.View.Source.Folders, func(folder github.Folder) bool { return folder.Path == "new-folder" }) {
		testingContext.Fatalf("ブランチの中身が違います: %+v %v", other, otherError)
	}
	// つなぎ直すと、前の控えは消えて、一覧を依頼し直す。
	if saveError := connections.SaveConnection(ctx, &connection); saveError != nil {
		testingContext.Fatal(saveError)
	}
	if again := read(false); !again.Loading || len(again.Names) != 0 {
		testingContext.Fatalf("前の控えが残っています: %+v", again)
	}
	// 解除すると、控えも消える。
	if deleteError := connections.DeleteConnection(ctx, "user-a"); deleteError != nil {
		testingContext.Fatal(deleteError)
	}
	var remaining int64
	if countError := database.Model(&model.GitHubCache{}).Count(&remaining).Error; countError != nil || remaining != 0 {
		testingContext.Fatalf("控えが残っています: %d %v", remaining, countError)
	}
}
