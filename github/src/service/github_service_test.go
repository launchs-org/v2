package service

import (
	"context"
	"encoding/base64"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"launchs/shared/apperror"
	"launchs/shared/credential"
	"launchs/shared/github"
	"launchs/shared/model"
)

// memoryGitHubStore は、試験用の、メモリの保存先。
type memoryGitHubStore struct {
	// connections は、ユーザーごとの接続。
	connections map[string]model.GitHubConnection
}

// FindConnection は、接続を返す。
func (store *memoryGitHubStore) FindConnection(_ context.Context, userID string) (model.GitHubConnection, error) {
	// 無ければ not_found。
	connection, exists := store.connections[userID]
	if !exists {
		return connection, apperror.New(apperror.KindNotFound, "なし")
	}
	return connection, nil
}

// SaveConnection は、接続を保存する。
func (store *memoryGitHubStore) SaveConnection(_ context.Context, connection *model.GitHubConnection) error {
	// 上書きする。
	store.connections[connection.UserID] = *connection
	return nil
}

// DeleteConnection は、接続を削除する。
func (store *memoryGitHubStore) DeleteConnection(_ context.Context, userID string) error {
	// 消す。
	delete(store.connections, userID)
	return nil
}

// TestGitHubConnectAndDisconnect は、state と nonce の照合、暗号化した保存、解除を確かめる。
func TestGitHubConnectAndDisconnect(testingContext *testing.T) {
	// 取り消しが呼ばれたか。
	revoked := false
	// 偽の GitHub。
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/login/oauth/access_token":
			io.WriteString(writer, `{"access_token":"gho_secret"}`)
		case "/user":
			io.WriteString(writer, `{"login":"someone"}`)
		case "/applications/client/grant":
			revoked = true
			writer.WriteHeader(http.StatusNoContent)
		default:
			writer.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	// 暗号化の鍵と、サービス。
	cipher, cipherError := credential.NewCipher(base64.StdEncoding.EncodeToString(make([]byte, 32)))
	if cipherError != nil {
		testingContext.Fatal(cipherError)
	}
	store := &memoryGitHubStore{connections: map[string]model.GitHubConnection{}}
	config := github.Config{ClientID: "client", ClientSecret: "secret", RedirectURL: "https://example.test/callback", WebBaseURL: server.URL, APIBaseURL: server.URL}
	githubService := NewGitHubService(store, cipher, config, []byte("key"))
	// 許可の URL から、state を取り出す。
	authorizeURL, nonce, authorizeError := githubService.Authorize("user.with.dot")
	if authorizeError != nil {
		testingContext.Fatal(authorizeError)
	}
	parsed, parseError := url.Parse(authorizeURL)
	if parseError != nil {
		testingContext.Fatal(parseError)
	}
	state := parsed.Query().Get("state")
	// 別のブラウザ(nonce が違う)と、改ざんした state は、断る。
	for _, attempt := range [][2]string{{state, ""}, {state, "other"}, {state + "x", nonce}, {"a.b.c.d", nonce}} {
		if callbackError := githubService.Callback(context.Background(), "code", attempt[0], attempt[1]); callbackError == nil {
			testingContext.Fatalf("受け付けました: %q %q", attempt[0], attempt[1])
		}
	}
	// 期限切れも断る。
	githubService.now = func() time.Time { return time.Now().Add(time.Hour) }
	if callbackError := githubService.Callback(context.Background(), "code", state, nonce); callbackError == nil {
		testingContext.Fatal("期限切れを受け付けました")
	}
	githubService.now = time.Now
	// 正しいものは、保存される。token は、そのままでは保存しない。
	if callbackError := githubService.Callback(context.Background(), "code", state, nonce); callbackError != nil {
		testingContext.Fatal(callbackError)
	}
	saved := store.connections["user.with.dot"]
	if saved.Login != "someone" || len(saved.Credential) == 0 || strings.Contains(string(saved.Credential), "gho_secret") {
		testingContext.Fatalf("保存が違います: %+v", saved)
	}
	// 解除すると、GitHub 側も取り消して、消える。
	if disconnectError := githubService.Disconnect(context.Background(), "user.with.dot"); disconnectError != nil {
		testingContext.Fatal(disconnectError)
	}
	if !revoked || len(store.connections) != 0 {
		testingContext.Fatal("取り消されていません")
	}
	// 暗号化が無ければ、機能は無効。
	if _, _, disabledError := NewGitHubService(store, nil, config, nil).Authorize("user"); disabledError == nil {
		testingContext.Fatal("無効のはずが、使えました")
	}
}
