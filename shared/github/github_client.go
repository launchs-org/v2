// Package github は、利用者の許可(OAuth App)で、GitHub のリポジトリを操作するクライアント。
//
// 認可コードの交換、public リポジトリの一覧、構成の取得、ビルドの workflow のコミットを行う。
// access token は、ログにもエラーにも含めない。
package github

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Scope は、利用者に求める権限(public リポジトリの読み書きと、workflow ファイルの変更)。
const Scope = "public_repo workflow"

// WorkflowDirectory は、workflow を置くフォルダー。
const WorkflowDirectory = ".github/workflows/"

// WorkflowPath は、インスタンスの ID が無いときの、差し込む workflow の置き場所(従来の名前)。
const WorkflowPath = WorkflowDirectory + "launchs.yml"

// requestTimeout は、GitHub への 1 回の通信の上限。
const requestTimeout = 20 * time.Second

// repositoryPages は、リポジトリの一覧を読むページ数の上限(1 ページ 100 件)。
const repositoryPages = 3

// ErrNotManaged は、同じ場所に、launchs が作っていない workflow があるときのエラー。
var ErrNotManaged = errors.New("launchs が作っていない workflow が、すでにあります")

// ErrNotFound は、対象が無いときのエラー。
var ErrNotFound = errors.New("GitHub に、対象がありません")

// ErrForbidden は、操作が許されていないときのエラー(organization が launchs を許可していないなど)。
var ErrForbidden = errors.New("GitHub が、この操作を許可しませんでした")

// ErrUnauthorized は、許可が取り消された、または期限が切れたときのエラー。
var ErrUnauthorized = errors.New("GitHub の許可が、無効になっています")

// repositoryNamePattern は、「所有者/名前」の形だけを認める(API のパスに埋め込むため)。
var repositoryNamePattern = regexp.MustCompile(`^[A-Za-z0-9-]+/[A-Za-z0-9._-]+$`)

// Config は、OAuth App の設定と、接続先。
type Config struct {
	// ClientID は、OAuth App の ID。
	ClientID string
	// ClientSecret は、OAuth App の秘密。
	ClientSecret string
	// RedirectURL は、認可のあとの戻り先。
	RedirectURL string
	// WebBaseURL は、認可の画面の接続先(空なら github.com。試験で差し替える)。
	WebBaseURL string
	// APIBaseURL は、REST API の接続先(空なら api.github.com。試験で差し替える)。
	APIBaseURL string
	// RegistryBaseURL は、コンテナレジストリの接続先(空なら ghcr.io。試験で差し替える)。
	RegistryBaseURL string
	// InstanceID は、この launchs(インスタンス)の ID。空でなければ、workflow のファイル名が「<ID>-launchs.yml」になり、
	// 同じリポジトリを、複数の launchs(launchs.org と shconn.org など)が、別々のファイルで使える。空なら、従来の「launchs.yml」。
	InstanceID string
}

// WorkflowFile は、差し込む workflow のファイル名を返す。
//
// 戻り値:
//   - InstanceID があれば「<ID>-launchs.yml」、無ければ「launchs.yml」。
func (config Config) WorkflowFile() string {
	// ID が無ければ、従来の名前のまま(すでに差し込んだものを、そのまま使えるように)。
	if config.InstanceID == "" {
		return "launchs.yml"
	}
	return config.InstanceID + "-launchs.yml"
}

// WorkflowPath は、差し込む workflow のリポジトリ内のパスを返す。
//
// 戻り値:
//   - 「.github/workflows/」と、WorkflowFile。
func (config Config) WorkflowPath() string {
	// フォルダーとファイル名をつなぐ。
	return WorkflowDirectory + config.WorkflowFile()
}

// instanceIDPattern は、InstanceID に使える形。ファイル名と workflow の参照に、安全に入る文字だけ。
var instanceIDPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,30}$`)

// ValidInstanceID は、InstanceID として使える文字列かを返す(空は、使わない指定なので正しい)。
//
// 引数:
//   - instanceID: 確かめる ID。
//
// 戻り値:
//   - 使えれば true。
func ValidInstanceID(instanceID string) bool {
	// 空か、決めた形だけを認める。
	return instanceID == "" || instanceIDPattern.MatchString(instanceID)
}

// Enabled は、機能を使える設定がそろっているかを返す。
//
// 戻り値:
//   - ID、秘密、戻り先が全てあれば true。
func (config Config) Enabled() bool {
	// 1 つでも欠けると、認可の往復ができない。
	return config.ClientID != "" && config.ClientSecret != "" && config.RedirectURL != ""
}

// Client は、GitHub の API を呼ぶ。
type Client struct {
	// config は、OAuth App の設定と接続先。
	config Config
	// httpClient は、通信に使うクライアント(時間の上限つき)。
	httpClient *http.Client
}

// NewClient は、Client を作る。接続先が空なら、本物の GitHub にする。
//
// 引数:
//   - config: OAuth App の設定と接続先。
//
// 戻り値:
//   - 作った Client。
func NewClient(config Config) *Client {
	// 認可の画面の接続先の既定。
	if config.WebBaseURL == "" {
		config.WebBaseURL = "https://github.com"
	}
	// REST API の接続先の既定。
	if config.APIBaseURL == "" {
		config.APIBaseURL = "https://api.github.com"
	}
	// コンテナレジストリの接続先の既定。
	if config.RegistryBaseURL == "" {
		config.RegistryBaseURL = "https://ghcr.io"
	}
	// 固まらないように、時間の上限を付ける。
	return &Client{config: config, httpClient: &http.Client{Timeout: requestTimeout}}
}

// Repository は、利用者のリポジトリ。
type Repository struct {
	// ID は、GitHub の中の番号(作り直すと変わる)。
	ID int64 `json:"id"`
	// FullName は、「所有者/名前」。
	FullName string `json:"full_name"`
	// DefaultBranch は、既定のブランチ。
	DefaultBranch string `json:"default_branch"`
	// Private は、非公開かどうか。
	Private bool `json:"private"`
	// Archived は、読み取り専用にされているか。
	Archived bool `json:"archived"`
	// Permissions は、利用者がそのリポジトリでできること(応答に無ければ nil)。
	Permissions *RepositoryPermissions `json:"permissions"`
	// Branch は、利用者が選んだブランチ。空なら既定のブランチ(GitHub の応答には無い)。
	Branch string `json:"-"`
}

// RepositoryPermissions は、利用者がリポジトリでできること。
type RepositoryPermissions struct {
	// Push は、書き込めるか。
	Push bool `json:"push"`
}

// Writable は、workflow をコミットできる見込みがあるかを返す(読み取り専用と、書き込み権限の無いものは除く)。
//
// 戻り値:
//   - 書き込めそうなら true。
func (repository Repository) Writable() bool {
	// 権限が分からないものは、除かない(実際の書き込みで分かる)。
	return !repository.Archived && (repository.Permissions == nil || repository.Permissions.Push)
}

// ImageName は、ビルドしたイメージの名前(タグを除く)を返す。
// リポジトリの番号を含めるので、削除して作り直したリポジトリが、古いパッケージと衝突しない。
//
// 戻り値:
//   - `ghcr.io/<所有者>/<名前>/<番号>`(小文字)。
func (repository Repository) ImageName() string {
	// レジストリの名前は、小文字でなければならない。
	return fmt.Sprintf("ghcr.io/%s/%d", strings.ToLower(repository.FullName), repository.ID)
}

// PermissionsURL は、利用者が、この OAuth App に与えた許可を見て、organization の許可を与える GitHub の画面を返す。
//
// 戻り値:
//   - 画面の URL(OAuth App の ID は、公開してよい値)。
func (client *Client) PermissionsURL() string {
	// GitHub の「認可した OAuth App」の画面。
	return client.config.WebBaseURL + "/settings/connections/applications/" + url.PathEscape(client.config.ClientID)
}

// AuthorizeURL は、利用者に許可を求める画面の URL を作る。
// GitHub にログインしたままでも、どのアカウントで許可するかを、毎回選び直させる(prompt=select_account)。
//
// 引数:
//   - state: 往復の照合に使う値。
//
// 戻り値:
//   - 認可の画面の URL。
func (client *Client) AuthorizeURL(state string) string {
	// 求める権限と、戻り先を付ける。
	query := url.Values{"client_id": {client.config.ClientID}, "redirect_uri": {client.config.RedirectURL}, "scope": {Scope}, "state": {state}, "prompt": {"select_account"}}
	// 認可の画面の URL にする。
	return client.config.WebBaseURL + "/login/oauth/authorize?" + query.Encode()
}

// ExchangeCode は、認可コードを access token に交換する。
//
// 引数:
//   - requestContext: 中断に使う。
//   - code: 戻り先で受け取った認可コード。
//
// 戻り値:
//   - access token。GitHub が断ったときはエラー。
func (client *Client) ExchangeCode(requestContext context.Context, code string) (string, error) {
	// 交換に必要な値を、フォームにする。
	form := url.Values{"client_id": {client.config.ClientID}, "client_secret": {client.config.ClientSecret}, "code": {code}, "redirect_uri": {client.config.RedirectURL}}
	// リクエストを作る。
	request, requestError := http.NewRequestWithContext(requestContext, http.MethodPost, client.config.WebBaseURL+"/login/oauth/access_token", strings.NewReader(form.Encode()))
	if requestError != nil {
		return "", requestError
	}
	// フォームを送り、JSON で受け取る。
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.Header.Set("Accept", "application/json")
	// 送信する。
	response, responseError := client.httpClient.Do(request)
	if responseError != nil {
		return "", responseError
	}
	// 本文を閉じる。
	defer response.Body.Close()
	// GitHub は、失敗も 200 で返すことがあるので、本文を見る。
	var result struct {
		AccessToken string `json:"access_token"`
		Error       string `json:"error"`
	}
	if decodeError := json.NewDecoder(response.Body).Decode(&result); decodeError != nil {
		return "", fmt.Errorf("GitHub の応答を読めませんでした: %w", decodeError)
	}
	// token が無ければ、失敗。
	if result.AccessToken == "" {
		return "", fmt.Errorf("access token を取得できませんでした: %s", result.Error)
	}
	// 取得した token を返す。
	return result.AccessToken, nil
}

// call は、REST API を 1 回呼ぶ。
//
// 引数:
//   - requestContext: 中断に使う。
//   - method, path: HTTP のメソッドと、API のパス。
//   - token: 利用者の access token。
//   - body: 送る値(nil なら本文なし)。
//   - result: 応答を読み込む先(nil なら読まない)。
//
// 戻り値:
//   - 404 は ErrNotFound、401 は ErrUnauthorized、ほかの失敗は状態コードを含むエラー。
func (client *Client) call(requestContext context.Context, method string, path string, token string, body any, result any) error {
	// 本文があれば、JSON にする。
	var reader io.Reader
	if body != nil {
		encoded, encodeError := json.Marshal(body)
		if encodeError != nil {
			return encodeError
		}
		reader = bytes.NewReader(encoded)
	}
	// リクエストを作る。
	request, requestError := http.NewRequestWithContext(requestContext, method, client.config.APIBaseURL+path, reader)
	if requestError != nil {
		return requestError
	}
	// 認証と形式のヘッダーを付ける。
	request.Header.Set("Authorization", "Bearer "+token)
	request.Header.Set("Accept", "application/vnd.github+json")
	request.Header.Set("User-Agent", "launchs")
	// 送信する。
	response, responseError := client.httpClient.Do(request)
	if responseError != nil {
		return responseError
	}
	// 本文を閉じる。
	defer response.Body.Close()
	// 状態コードで、失敗を分ける。
	switch {
	case response.StatusCode == http.StatusNotFound:
		return ErrNotFound
	case response.StatusCode == http.StatusUnauthorized:
		return ErrUnauthorized
	case response.StatusCode == http.StatusForbidden && response.Header.Get("X-RateLimit-Remaining") != "0":
		// 回数の上限も 403 なので、残りがあるときだけ、許可の問題とする。
		return ErrForbidden
	case response.StatusCode >= http.StatusMultipleChoices:
		return fmt.Errorf("GitHub API が失敗しました(HTTP %d)", response.StatusCode)
	}
	// 応答が要らなければ、終わる。
	if result == nil {
		return nil
	}
	// 応答を読み込む。
	return json.NewDecoder(response.Body).Decode(result)
}

// PublicRepositories は、利用者と、利用者が属する organization の public リポジトリを、更新が新しい順に返す。
//
// 引数:
//   - requestContext: 中断に使う。
//   - token: 利用者の access token。
//
// 戻り値:
//   - リポジトリの一覧(最大 repositoryPages × 100 件)。取得できなければエラー。
func (client *Client) PublicRepositories(requestContext context.Context, token string) ([]Repository, error) {
	// 100 件ずつ、上限のページまで読む。
	var repositories []Repository
	for page := 1; page <= repositoryPages; page++ {
		var found []Repository
		path := "/user/repos?visibility=public&affiliation=owner,organization_member&sort=pushed&per_page=100&page=" + strconv.Itoa(page)
		if callError := client.call(requestContext, http.MethodGet, path, token, nil, &found); callError != nil {
			return nil, callError
		}
		repositories = append(repositories, found...)
		// 100 件に満たなければ、最後のページ。
		if len(found) < 100 {
			break
		}
	}
	return repositories, nil
}

// Repository は、名前を指定して、リポジトリを 1 つ返す。
//
// 引数:
//   - requestContext: 中断に使う。
//   - token: 利用者の access token。
//   - fullName: 「所有者/名前」。
//
// 戻り値:
//   - リポジトリ。名前の形が正しくない、または無いときは ErrNotFound。
func (client *Client) Repository(requestContext context.Context, token string, fullName string) (Repository, error) {
	// パスに埋め込むので、形を確かめる。
	if !repositoryNamePattern.MatchString(fullName) || strings.Contains(fullName, "..") {
		return Repository{}, ErrNotFound
	}
	// 取得する。
	var repository Repository
	callError := client.call(requestContext, http.MethodGet, "/repos/"+fullName, token, nil, &repository)
	// 結果を返す。
	return repository, callError
}

// TreeEntry は、構成の 1 項目。
type TreeEntry struct {
	// Path は、リポジトリの直下からのパス。
	Path string `json:"path"`
	// Type は、blob(ファイル)か tree(フォルダー)。
	Type string `json:"type"`
}

// Tree は、指定のブランチの、全てのファイルとフォルダーを返す。
//
// 引数:
//   - requestContext: 中断に使う。
//   - token: 利用者の access token。
//   - repository: 対象のリポジトリ。
//
// 戻り値:
//   - 項目の一覧、大きすぎて一部だけかどうか、エラー。
func (client *Client) Tree(requestContext context.Context, token string, repository Repository) ([]TreeEntry, bool, error) {
	// 再帰的に取得する。
	var result struct {
		Tree      []TreeEntry `json:"tree"`
		Truncated bool        `json:"truncated"`
	}
	callError := client.call(requestContext, http.MethodGet, "/repos/"+repository.FullName+"/git/trees/"+url.PathEscape(repository.TargetBranch())+"?recursive=1", token, nil, &result)
	// 結果を返す。
	return result.Tree, result.Truncated, callError
}

// PutWorkflow は、workflow を、対象のブランチ(指定が無ければ既定のブランチ)にコミットする。作成者は launchs-bot にする。
//
// 引数:
//   - requestContext: 中断に使う。
//   - token: 利用者の access token。
//   - repository: 対象のリポジトリ。
//   - content: workflow の内容(ManagedMarker で始まるもの)。
//
// 戻り値:
//   - コミットの SHA。launchs が作っていないファイルがあれば ErrNotManaged。
//
// 副作用: 利用者のリポジトリに、コミットが 1 つ増える。
func (client *Client) PutWorkflow(requestContext context.Context, token string, repository Repository, content string) (string, error) {
	// 置き場所の API のパス。
	path := "/repos/" + repository.FullName + "/contents/" + client.config.WorkflowPath()
	// ブランチの指定があれば、そのブランチのファイルを調べる。
	query := ""
	if repository.Branch != "" {
		query = "?ref=" + url.QueryEscape(repository.Branch)
	}
	// すでにあるファイルを調べる。
	var existing struct {
		SHA     string `json:"sha"`
		Content string `json:"content"`
	}
	getError := client.call(requestContext, http.MethodGet, path+query, token, nil, &existing)
	if getError != nil && !errors.Is(getError, ErrNotFound) {
		return "", getError
	}
	// 利用者本人の操作と区別できるように、作成者を bot にする(メールは、実在しないドメインにする)。
	bot := map[string]string{"name": "launchs-bot", "email": "bot@launchs.invalid"}
	body := map[string]any{"message": "[launchs] ビルドの workflow を追加", "content": base64.StdEncoding.EncodeToString([]byte(content)), "author": bot, "committer": bot}
	// ブランチの指定があれば、そのブランチにコミットする。
	if repository.Branch != "" {
		body["branch"] = repository.Branch
	}
	// ある場合は、launchs が作ったものかを確かめる。
	if getError == nil {
		// GitHub は、改行を挟んだ base64 を返す。
		decoded, decodeError := base64.StdEncoding.DecodeString(strings.ReplaceAll(existing.Content, "\n", ""))
		if decodeError != nil {
			return "", decodeError
		}
		// 印が無ければ、上書きしない。
		if !strings.HasPrefix(string(decoded), ManagedMarker) {
			return "", ErrNotManaged
		}
		// 更新には、今の SHA が要る。
		body["sha"] = existing.SHA
		body["message"] = "[launchs] ビルドの workflow を更新"
	}
	// コミットする。
	var result struct {
		Commit struct {
			SHA string `json:"sha"`
		} `json:"commit"`
	}
	if putError := client.call(requestContext, http.MethodPut, path, token, body, &result); putError != nil {
		return "", putError
	}
	// コミットの SHA を返す。
	return result.Commit.SHA, nil
}
