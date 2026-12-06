package service

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"launchs/shared/apperror"
	"launchs/shared/credential"
	"launchs/shared/github"
	"launchs/shared/model"
)

// githubStateLifetime は、許可の往復にかけてよい時間。
const githubStateLifetime = 10 * time.Minute

// GitHubStore は、接続の保存先。
type GitHubStore interface {
	// FindConnection は、ユーザーの接続を返す。
	FindConnection(requestContext context.Context, userID string) (model.GitHubConnection, error)
	// SaveConnection は、接続を保存する。
	SaveConnection(requestContext context.Context, connection *model.GitHubConnection) error
	// DeleteConnection は、接続を削除する。
	DeleteConnection(requestContext context.Context, userID string) error
}

// GitHubStatus は、接続の状態。
type GitHubStatus struct {
	// Available は、サーバーに、機能の設定があるか。
	Available bool
	// Connected は、つないでいるか。
	Connected bool
	// Login は、GitHub のアカウント名。
	Login string
}

// GitHubBuild は、リポジトリのビルドの状況。
type GitHubBuild struct {
	// Image は、公開先のイメージ名(タグを除く)。
	Image string
	// Runs は、直近の実行(新しい順)。
	Runs []github.Run
	// Steps は、最新の実行の工程。
	Steps []github.Step
	// Pullable は、最新の実行が成功し、認証なしで取得できるか。
	Pullable bool
}

// GitHubService は、GitHub の接続と、ビルドの workflow の差し込みを行う。
type GitHubService struct {
	// store は、接続の保存先。
	store GitHubStore
	// cipher は、access token の暗号化。nil なら機能は無効。
	cipher *credential.Cipher
	// client は、GitHub の API。
	client *github.Client
	// enabled は、OAuth App の設定がそろっているか。
	enabled bool
	// stateKey は、state の署名の鍵。
	stateKey []byte
	// now は、現在の時刻(試験で差し替える)。
	now func() time.Time
}

// NewGitHubService は、GitHubService を作る。
//
// 引数:
//   - store: 接続の保存先。
//   - cipher: 暗号化(nil なら機能は無効)。
//   - config: OAuth App の設定。
//   - stateKey: state の署名の鍵。
//
// 戻り値:
//   - 作った GitHubService。
func NewGitHubService(store GitHubStore, cipher *credential.Cipher, config github.Config, stateKey []byte) *GitHubService {
	// 暗号化と OAuth App の両方がそろったときだけ、有効にする。
	return &GitHubService{store: store, cipher: cipher, client: github.NewClient(config), enabled: cipher != nil && config.Enabled(), stateKey: stateKey, now: time.Now}
}

// requireEnabled は、機能が使えることを確かめる。
//
// 戻り値:
//   - 使えなければ service_unavailable。
func (githubService *GitHubService) requireEnabled() error {
	// 設定が欠けていれば、使えない。
	if !githubService.enabled {
		return apperror.New(apperror.KindUnavailable, "このサーバーでは、GitHub が設定されていません(管理者に、お問い合わせください)")
	}
	return nil
}

// sign は、state の中身に、署名を付ける。
//
// 引数:
//   - payload: 署名する文字列。
//
// 戻り値:
//   - base64url の署名。
func (githubService *GitHubService) sign(payload string) string {
	// HMAC-SHA256 で署名する。
	mac := hmac.New(sha256.New, githubService.stateKey)
	_, _ = mac.Write([]byte(payload))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

// Status は、接続の状態を返す。
//
// 引数:
//   - requestContext: キャンセルや期限を伝える context。
//   - userID: ユーザー ID。
//
// 戻り値:
//   - 状態。取得に失敗したときはエラー。
func (githubService *GitHubService) Status(requestContext context.Context, userID string) (GitHubStatus, error) {
	// 機能が無効なら、それだけを返す。
	if !githubService.enabled {
		return GitHubStatus{}, nil
	}
	// 接続を調べる。
	connection, findError := githubService.store.FindConnection(requestContext, userID)
	// つないでいないのは、失敗ではない。
	var applicationError *apperror.Error
	if errors.As(findError, &applicationError) && applicationError.Kind == apperror.KindNotFound {
		return GitHubStatus{Available: true}, nil
	}
	if findError != nil {
		return GitHubStatus{}, findError
	}
	// つないでいる。
	return GitHubStatus{Available: true, Connected: true, Login: connection.Login}, nil
}

// Authorize は、許可の画面の URL と、ブラウザに持たせる照合の値を作る。
//
// state は、ユーザー ID と期限に署名したもの。照合の値(nonce)を、呼び出し側が Cookie にして、
// 戻り先で一致を確かめる。これで、他人に URL を踏ませて、その人の GitHub を自分につなぐことを防ぐ。
//
// 引数:
//   - userID: つなぐユーザー。
//
// 戻り値:
//   - 許可の画面の URL、Cookie に持たせる nonce、機能が無効ならエラー。
func (githubService *GitHubService) Authorize(userID string) (string, string, error) {
	// 機能が使えること。
	if requireError := githubService.requireEnabled(); requireError != nil {
		return "", "", requireError
	}
	// 推測できない値。
	nonce := uuid.NewString()
	// ユーザー ID は、区切りの文字を含まないように、符号化する。
	payload := base64.RawURLEncoding.EncodeToString([]byte(userID)) + "." + strconv.FormatInt(githubService.now().Add(githubStateLifetime).Unix(), 10) + "." + nonce
	// 署名を付けて、URL にする。
	return githubService.client.AuthorizeURL(payload + "." + githubService.sign(payload)), nonce, nil
}

// Callback は、GitHub から戻ってきたときに、確かめて、接続を保存する。
//
// 引数:
//   - requestContext: キャンセルや期限を伝える context。
//   - code: 認可コード。
//   - state: 戻ってきた state。
//   - nonce: ブラウザの Cookie の値。
//
// 戻り値:
//   - state や nonce が不正なら invalid_request。
//
// 副作用: access token を暗号化して保存する。
func (githubService *GitHubService) Callback(requestContext context.Context, code string, state string, nonce string) error {
	// 機能が使えること。
	if requireError := githubService.requireEnabled(); requireError != nil {
		return requireError
	}
	// どの理由でも、同じ応答にする。
	invalid := apperror.New(apperror.KindInvalidRequest, "つなぎ直してください(確認の有効期限が切れたか、不正な要求です)")
	// 4 つの部分に分ける。
	parts := strings.Split(state, ".")
	if len(parts) != 4 || code == "" {
		return invalid
	}
	// 署名を、定数時間で比べる。
	if !hmac.Equal([]byte(parts[3]), []byte(githubService.sign(strings.Join(parts[:3], ".")))) {
		return invalid
	}
	// 期限と、ブラウザの照合。
	expiresAt, expiresError := strconv.ParseInt(parts[1], 10, 64)
	if expiresError != nil || githubService.now().Unix() > expiresAt || nonce == "" || !hmac.Equal([]byte(parts[2]), []byte(nonce)) {
		return invalid
	}
	// ユーザー ID を戻す。
	userID, userError := base64.RawURLEncoding.DecodeString(parts[0])
	if userError != nil {
		return invalid
	}
	// code を token に交換する。
	token, exchangeError := githubService.client.ExchangeCode(requestContext, code)
	if exchangeError != nil {
		return apperror.Wrap(apperror.KindInvalidRequest, "GitHub の許可を受け取れませんでした", exchangeError)
	}
	// アカウント名を取る。
	login, loginError := githubService.client.Login(requestContext, token)
	if loginError != nil {
		return apperror.Wrap(apperror.KindUnavailable, "GitHub のアカウントを確認できませんでした", loginError)
	}
	// 暗号化して保存する。
	encrypted, encryptError := githubService.cipher.Encrypt(token)
	if encryptError != nil {
		return apperror.Wrap(apperror.KindInternal, "合鍵を暗号化できませんでした", encryptError)
	}
	return githubService.store.SaveConnection(requestContext, &model.GitHubConnection{UserID: string(userID), Login: login, Credential: encrypted})
}

// token は、ユーザーの access token を復号して返す。
//
// 引数:
//   - requestContext: キャンセルや期限を伝える context。
//   - userID: ユーザー ID。
//
// 戻り値:
//   - token。つないでいなければ not_found。
func (githubService *GitHubService) token(requestContext context.Context, userID string) (string, error) {
	// 機能が使えること。
	if requireError := githubService.requireEnabled(); requireError != nil {
		return "", requireError
	}
	// 接続を取得する。
	connection, findError := githubService.store.FindConnection(requestContext, userID)
	if findError != nil {
		return "", findError
	}
	// 復号する。
	token, decryptError := githubService.cipher.Decrypt(connection.Credential)
	if decryptError != nil {
		return "", apperror.Wrap(apperror.KindInternal, "合鍵を復号できませんでした(つなぎ直してください)", decryptError)
	}
	return token, nil
}

// Disconnect は、接続を解除する。GitHub の側の許可の取り消しは、失敗しても進める。
//
// 引数:
//   - requestContext: キャンセルや期限を伝える context。
//   - userID: ユーザー ID。
//
// 戻り値:
//   - つないでいなければ not_found。
func (githubService *GitHubService) Disconnect(requestContext context.Context, userID string) error {
	// token を取り出す。
	token, tokenError := githubService.token(requestContext, userID)
	if tokenError != nil {
		return tokenError
	}
	// GitHub の側を取り消す(失敗しても、手元の接続は消す)。
	_ = githubService.client.Revoke(requestContext, token)
	return githubService.store.DeleteConnection(requestContext, userID)
}

// githubError は、GitHub のエラーを、利用者に見せるエラーにする。
//
// 引数:
//   - cause: GitHub の処理のエラー。
//
// 戻り値:
//   - 種類を付けたエラー。
func githubError(cause error) error {
	// 原因ごとに、種類と説明を決める。
	switch {
	case errors.Is(cause, github.ErrNotFound):
		return apperror.Wrap(apperror.KindNotFound, "対象のリポジトリがありません", cause)
	case errors.Is(cause, github.ErrUnauthorized):
		return apperror.Wrap(apperror.KindConflict, "GitHub の許可が無効です。接続を解除して、つなぎ直してください", cause)
	case errors.Is(cause, github.ErrNotManaged):
		return apperror.Wrap(apperror.KindConflict, github.WorkflowPath+" が、すでにあります。上書きしません", cause)
	case errors.Is(cause, github.ErrInvalidBuildChoice):
		return apperror.Wrap(apperror.KindInvalidRequest, cause.Error(), cause)
	}
	return apperror.Wrap(apperror.KindUnavailable, "GitHub の操作に失敗しました", cause)
}

// Repositories は、利用者の public リポジトリを返す。
//
// 引数:
//   - requestContext: キャンセルや期限を伝える context。
//   - userID: ユーザー ID。
//
// 戻り値:
//   - 一覧。
func (githubService *GitHubService) Repositories(requestContext context.Context, userID string) ([]github.Repository, error) {
	// token を取り出す。
	token, tokenError := githubService.token(requestContext, userID)
	if tokenError != nil {
		return nil, tokenError
	}
	// 一覧を取得し、public だけにする。
	repositories, listError := githubService.client.PublicRepositories(requestContext, token)
	if listError != nil {
		return nil, githubError(listError)
	}
	return slices.DeleteFunc(repositories, func(item github.Repository) bool { return item.Private }), nil
}

// repository は、利用者の public リポジトリの一覧にあるものだけを返す(画面の値は信用しない)。
//
// 引数:
//   - requestContext: キャンセルや期限を伝える context。
//   - userID: ユーザー ID。
//   - fullName: 「所有者/名前」。
//
// 戻り値:
//   - token とリポジトリ。一覧に無ければ not_found。
func (githubService *GitHubService) repository(requestContext context.Context, userID string, fullName string) (string, github.Repository, error) {
	// token を取り出す。
	token, tokenError := githubService.token(requestContext, userID)
	if tokenError != nil {
		return "", github.Repository{}, tokenError
	}
	// 一覧から探す。
	repositories, listError := githubService.Repositories(requestContext, userID)
	if listError != nil {
		return "", github.Repository{}, listError
	}
	index := slices.IndexFunc(repositories, func(item github.Repository) bool { return item.FullName == fullName })
	if index < 0 {
		return "", github.Repository{}, githubError(github.ErrNotFound)
	}
	return token, repositories[index], nil
}

// Source は、リポジトリの構成を返す。
//
// 引数:
//   - requestContext: キャンセルや期限を伝える context。
//   - userID: ユーザー ID。
//   - fullName: 「所有者/名前」。
//
// 戻り値:
//   - 構成、公開先のイメージ名、エラー。
func (githubService *GitHubService) Source(requestContext context.Context, userID string, fullName string) (github.Source, string, error) {
	// 対象を確かめる。
	token, repository, findError := githubService.repository(requestContext, userID, fullName)
	if findError != nil {
		return github.Source{}, "", findError
	}
	// 構成を取得する。
	entries, _, treeError := githubService.client.Tree(requestContext, token, repository)
	if treeError != nil {
		return github.Source{}, "", githubError(treeError)
	}
	return github.AnalyzeSource(entries), repository.ImageName(), nil
}

// Publish は、選ばれた方法の workflow を、リポジトリにコミットする。
//
// 引数:
//   - requestContext: キャンセルや期限を伝える context。
//   - userID: ユーザー ID。
//   - fullName: 「所有者/名前」。
//   - choice: ビルドの方法。
//
// 戻り値:
//   - コミットの SHA。
//
// 副作用: 利用者のリポジトリに、コミットが 1 つ増える。
func (githubService *GitHubService) Publish(requestContext context.Context, userID string, fullName string, choice github.BuildChoice) (string, error) {
	// 対象を確かめる。
	token, repository, findError := githubService.repository(requestContext, userID, fullName)
	if findError != nil {
		return "", findError
	}
	// 実際の構成を取得する。
	entries, _, treeError := githubService.client.Tree(requestContext, token, repository)
	if treeError != nil {
		return "", githubError(treeError)
	}
	// workflow を作る。
	content, renderError := github.RenderWorkflow(repository, entries, choice)
	if renderError != nil {
		return "", githubError(renderError)
	}
	// コミットする。
	commit, putError := githubService.client.PutWorkflow(requestContext, token, repository, content)
	if putError != nil {
		return "", githubError(putError)
	}
	return commit, nil
}

// Build は、ビルドの状況を返す。
//
// 引数:
//   - requestContext: キャンセルや期限を伝える context。
//   - userID: ユーザー ID。
//   - fullName: 「所有者/名前」。
//
// 戻り値:
//   - 状況。まだ実行が無ければ、Runs は空。
func (githubService *GitHubService) Build(requestContext context.Context, userID string, fullName string) (GitHubBuild, error) {
	// 対象を確かめる。
	token, repository, findError := githubService.repository(requestContext, userID, fullName)
	if findError != nil {
		return GitHubBuild{}, findError
	}
	// 実行の一覧(workflow がまだ無いのは、失敗ではない)。
	build := GitHubBuild{Image: repository.ImageName(), Runs: []github.Run{}, Steps: []github.Step{}}
	runs, runsError := githubService.client.Runs(requestContext, token, repository)
	if errors.Is(runsError, github.ErrNotFound) || (runsError == nil && len(runs) == 0) {
		return build, nil
	}
	if runsError != nil {
		return GitHubBuild{}, githubError(runsError)
	}
	build.Runs = runs
	// 最新の実行の工程。
	steps, stepsError := githubService.client.Steps(requestContext, token, repository, runs[0].ID)
	if stepsError != nil {
		return GitHubBuild{}, githubError(stepsError)
	}
	build.Steps = steps
	// 成功していれば、取得できるかを確かめる(確かめられないときは false)。
	if runs[0].Conclusion == "success" {
		build.Pullable, _ = githubService.client.Pullable(requestContext, build.Image, runs[0].HeadSHA)
	}
	return build, nil
}
