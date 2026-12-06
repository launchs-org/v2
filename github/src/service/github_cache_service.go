package service

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"

	"launchs/shared/apperror"
	"launchs/shared/model"
)

const (
	// cacheSyncInterval は、依頼を探す間隔。
	cacheSyncInterval = 500 * time.Millisecond
	// cacheSyncBatch は、同時に読む依頼の数の上限。
	cacheSyncBatch = 5
	// cacheSyncTimeout は、1 つの依頼にかける時間の上限。
	cacheSyncTimeout = 30 * time.Second
	// branchSeparator は、控えの名前で、リポジトリとブランチを区切る文字(リポジトリの名前には使えない)。
	branchSeparator = "@"
)

// CacheStore は、控えの保存先。
type CacheStore interface {
	// Find は、控えを 1 件返す。
	Find(requestContext context.Context, userID string, repositoryName string) (model.GitHubCache, bool, error)
	// Request は、取り直しを依頼する。
	Request(requestContext context.Context, userID string, repositoryName string, requestedAt time.Time) error
	// ListRequested は、依頼のある控えを返す。
	ListRequested(requestContext context.Context, limit int) ([]model.GitHubCache, error)
	// Finish は、依頼の結果を保存する。
	Finish(requestContext context.Context, cache model.GitHubCache, data []byte, failureMessage string, fetchedAt time.Time) error
}

// CacheState は、控えの状態。
type CacheState struct {
	// Loading は、読み取りを依頼中か。
	Loading bool
	// FetchedAt は、直近に読み終えた時刻。
	FetchedAt *time.Time
	// Error は、直近の読み取りの失敗の理由。
	Error string
}

// RepositoryList は、控えのリポジトリの一覧。
type RepositoryList struct {
	CacheState
	// Names は、「所有者/名前」の一覧。
	Names []string
}

// CachedSource は、控えのリポジトリの中身。
type CachedSource struct {
	CacheState
	// View は、中身。まだ読めていなければ空。
	View SourceView
}

// GitHubCacheService は、画面には控えを返し、GitHub の読み取りは見回り役にまとめる。
type GitHubCacheService struct {
	// connections は、利用者の接続と、GitHub の読み取り。
	connections *GitHubService
	// caches は、控えの保存先。
	caches CacheStore
}

// NewGitHubCacheService は、GitHubCacheService を作る。
//
// 引数:
//   - connections: 接続と読み取り。
//   - caches: 控えの保存先。
//
// 戻り値:
//   - 作った GitHubCacheService。
func NewGitHubCacheService(connections *GitHubService, caches CacheStore) *GitHubCacheService {
	// 依存を持たせて返す。
	return &GitHubCacheService{connections: connections, caches: caches}
}

// read は、控えを読み、古ければ取り直しを依頼する。GitHub は呼ばない。
//
// 引数:
//   - requestContext: キャンセルや期限を伝える context。
//   - userID: ユーザー ID。
//   - repositoryName: 空なら一覧。
//   - forced: 利用者が「更新」を押したか。
//
// 戻り値:
//   - 控え、状態、エラー(つないでいなければ not_found)。
func (cacheService *GitHubCacheService) read(requestContext context.Context, userID string, repositoryName string, forced bool) (model.GitHubCache, CacheState, error) {
	// 機能が有効で、つないでいることを確かめる。
	if _, tokenError := cacheService.connections.token(requestContext, userID); tokenError != nil {
		return model.GitHubCache{}, CacheState{}, tokenError
	}
	// 控えを読む。
	cache, _, findError := cacheService.caches.Find(requestContext, userID, repositoryName)
	if findError != nil {
		return model.GitHubCache{}, CacheState{}, findError
	}
	state := CacheState{Loading: cache.RequestedAt != nil, FetchedAt: cache.FetchedAt, Error: cache.Error}
	// 古ければ、依頼する。
	now := cacheService.connections.now()
	if cache.NeedsRefresh(now, forced) {
		if requestError := cacheService.caches.Request(requestContext, userID, repositoryName, now); requestError != nil {
			return model.GitHubCache{}, CacheState{}, requestError
		}
		state.Loading = true
	}
	return cache, state, nil
}

// namesOf は、一覧の控えから、名前を取り出す。
//
// 引数:
//   - cache: 一覧の控え。
//
// 戻り値:
//   - 名前の一覧(読めていなければ空)、壊れていればエラー。
func namesOf(cache model.GitHubCache) ([]string, error) {
	// まだ読めていなければ、空。
	names := []string{}
	if len(cache.Data) == 0 {
		return names, nil
	}
	if decodeError := json.Unmarshal(cache.Data, &names); decodeError != nil {
		return nil, apperror.Wrap(apperror.KindInternal, "GitHub の控えを読めませんでした", decodeError)
	}
	return names, nil
}

// Repositories は、控えのリポジトリの一覧を返す。
//
// 引数:
//   - requestContext: キャンセルや期限を伝える context。
//   - userID: ユーザー ID。
//   - forced: 利用者が「更新」を押したか。
//
// 戻り値:
//   - 一覧と状態。
func (cacheService *GitHubCacheService) Repositories(requestContext context.Context, userID string, forced bool) (RepositoryList, error) {
	// 控えを読む。
	cache, state, readError := cacheService.read(requestContext, userID, "", forced)
	if readError != nil {
		return RepositoryList{}, readError
	}
	names, namesError := namesOf(cache)
	if namesError != nil {
		return RepositoryList{}, namesError
	}
	return RepositoryList{CacheState: state, Names: names}, nil
}

// Source は、控えのリポジトリの中身を返す。
//
// 引数:
//   - requestContext: キャンセルや期限を伝える context。
//   - userID: ユーザー ID。
//   - repositoryName: 「所有者/名前」。
//   - branch: ブランチ。空なら既定のブランチ。
//   - forced: 利用者が「更新」を押したか。
//
// 戻り値:
//   - 中身と状態。一覧の控えに無いリポジトリと、既定のブランチの控えに無いブランチは not_found
//     (依頼の行を、好きな名前で増やせないように)。
func (cacheService *GitHubCacheService) Source(requestContext context.Context, userID string, repositoryName string, branch string, forced bool) (CachedSource, error) {
	// 一覧の控えにあるものだけを扱う。
	list, found, findError := cacheService.caches.Find(requestContext, userID, "")
	if findError != nil {
		return CachedSource{}, findError
	}
	names, namesError := namesOf(list)
	if namesError != nil {
		return CachedSource{}, namesError
	}
	if !found || repositoryName == "" || !slices.Contains(names, repositoryName) {
		return CachedSource{}, apperror.New(apperror.KindNotFound, "対象のリポジトリがありません(一覧を更新してください)")
	}
	// ブランチの指定があれば、既定のブランチの控えが知っているものだけを扱う。
	key := repositoryName
	if branch != "" {
		base, _, baseError := cacheService.caches.Find(requestContext, userID, repositoryName)
		if baseError != nil {
			return CachedSource{}, baseError
		}
		view := SourceView{}
		if len(base.Data) > 0 {
			if decodeError := json.Unmarshal(base.Data, &view); decodeError != nil {
				return CachedSource{}, apperror.Wrap(apperror.KindInternal, "GitHub の控えを読めませんでした", decodeError)
			}
		}
		if !slices.Contains(view.Branches, branch) {
			return CachedSource{}, apperror.New(apperror.KindNotFound, "対象のブランチがありません(読み直してください)")
		}
		key += branchSeparator + branch
	}
	// 控えを読む。
	cache, state, readError := cacheService.read(requestContext, userID, key, forced)
	if readError != nil {
		return CachedSource{}, readError
	}
	result := CachedSource{CacheState: state}
	if len(cache.Data) > 0 {
		if decodeError := json.Unmarshal(cache.Data, &result.View); decodeError != nil {
			return CachedSource{}, apperror.Wrap(apperror.KindInternal, "GitHub の控えを読めませんでした", decodeError)
		}
	}
	return result, nil
}

// fetch は、依頼の内容を GitHub から読んで、JSON にする。
//
// 引数:
//   - requestContext: キャンセルや期限を伝える context。
//   - cache: 依頼。
//
// 戻り値:
//   - JSON、読めなければエラー。
func (cacheService *GitHubCacheService) fetch(requestContext context.Context, cache model.GitHubCache) ([]byte, error) {
	// 中身の依頼。
	if cache.Repository != "" {
		repositoryName, branch, _ := strings.Cut(cache.Repository, branchSeparator)
		view, sourceError := cacheService.connections.Source(requestContext, cache.UserID, repositoryName, branch)
		if sourceError != nil {
			return nil, sourceError
		}
		return json.Marshal(view)
	}
	// 一覧の依頼。
	repositories, listError := cacheService.connections.Repositories(requestContext, cache.UserID)
	if listError != nil {
		return nil, listError
	}
	names := []string{}
	for _, item := range repositories {
		names = append(names, item.FullName)
	}
	return json.Marshal(names)
}

// Sync は、依頼のある控えを、GitHub から読み直す。見回り役だけが呼ぶ。
//
// 引数:
//   - ctx: 止める合図。
//
// 戻り値:
//   - 依頼を取得できなければエラー(読み取りの失敗は、控えに理由を残す)。
func (cacheService *GitHubCacheService) Sync(ctx context.Context) error {
	// 依頼を取り出す。
	requested, listError := cacheService.caches.ListRequested(ctx, cacheSyncBatch)
	if listError != nil {
		return listError
	}
	// 遅い 1 件が、ほかを待たせないように、並べて読む。
	var group sync.WaitGroup
	saveErrors := make([]error, len(requested))
	for index, cache := range requested {
		group.Go(func() {
			requestContext, cancel := context.WithTimeout(ctx, cacheSyncTimeout)
			defer cancel()
			data, fetchError := cacheService.fetch(requestContext, cache)
			// 止める合図で失敗した依頼は、残して、次のリーダーに任せる。
			if ctx.Err() != nil {
				return
			}
			message := ""
			if fetchError != nil {
				data, message = nil, "GitHub から読めませんでした"
				// 利用者に見せてよい理由があれば、それを使う。
				var applicationError *apperror.Error
				if errors.As(fetchError, &applicationError) && applicationError.Kind != apperror.KindInternal {
					message = applicationError.Message
				}
			}
			saveErrors[index] = cacheService.caches.Finish(requestContext, cache, data, message, cacheService.connections.now())
		})
	}
	group.Wait()
	return errors.Join(saveErrors...)
}

// Run は、context が終わるまで、依頼を処理し続ける。
//
// 引数:
//   - ctx: 止める合図。
//   - logger: ログの出力先。
func (cacheService *GitHubCacheService) Run(ctx context.Context, logger *slog.Logger) {
	// 画面が待っているので、短い間隔で依頼を探す。
	ticker := time.NewTicker(cacheSyncInterval)
	defer ticker.Stop()
	for {
		if syncError := cacheService.Sync(ctx); syncError != nil && ctx.Err() == nil {
			logger.Error("GitHub の控えを更新できませんでした", "error", syncError)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
