package repository

import (
	"context"
	"errors"
	"time"

	"gorm.io/datatypes"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"launchs/shared/apperror"
	"launchs/shared/model"
)

// GitHubCacheRepository は、GitHub から読んだ内容の控えを読み書きする。
type GitHubCacheRepository struct {
	// database は、app データベースの接続。
	database *gorm.DB
}

// NewGitHubCacheRepository は、GitHubCacheRepository を作る。
//
// 引数:
//   - database: app データベースの接続。
//
// 戻り値:
//   - 作った GitHubCacheRepository。
func NewGitHubCacheRepository(database *gorm.DB) *GitHubCacheRepository {
	// 接続を持たせて返す。
	return &GitHubCacheRepository{database: database}
}

// Find は、控えを 1 件返す。
//
// 引数:
//   - requestContext: キャンセルや期限を伝える context。
//   - userID: ユーザー ID。
//   - repositoryName: 空なら一覧、「所有者/名前」ならその中身。
//
// 戻り値:
//   - 控え、あったか、エラー。
func (cacheRepository *GitHubCacheRepository) Find(requestContext context.Context, userID string, repositoryName string) (model.GitHubCache, bool, error) {
	// 持ち主が空だと、意図しない行が対象になるので、先に拒否する。
	if hasEmpty(userID) {
		return model.GitHubCache{}, false, newEmptyConditionError()
	}
	// 1 件を取得する。
	var cache model.GitHubCache
	findError := cacheRepository.database.WithContext(requestContext).Where("user_id = ? AND repository = ?", userID, repositoryName).Take(&cache).Error
	// 無いのは、エラーではない。
	if errors.Is(findError, gorm.ErrRecordNotFound) {
		return model.GitHubCache{}, false, nil
	}
	if findError != nil {
		return model.GitHubCache{}, false, apperror.Wrap(apperror.KindInternal, "GitHub の控えを取得できませんでした", findError)
	}
	return cache, true, nil
}

// Request は、取り直しを依頼する(行が無ければ作る。依頼中なら、そのまま)。
//
// 引数:
//   - requestContext: キャンセルや期限を伝える context。
//   - userID: ユーザー ID。
//   - repositoryName: 空なら一覧、「所有者/名前」ならその中身。
//   - requestedAt: 依頼の時刻。
//
// 戻り値:
//   - 保存できなければエラー。
func (cacheRepository *GitHubCacheRepository) Request(requestContext context.Context, userID string, repositoryName string, requestedAt time.Time) error {
	// 持ち主が空だと、意図しない行が対象になるので、先に拒否する。
	if hasEmpty(userID) {
		return newEmptyConditionError()
	}
	// 同じ行があれば、依頼の時刻だけを入れる(先の依頼は残す)。
	saveError := cacheRepository.database.WithContext(requestContext).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "user_id"}, {Name: "repository"}},
		DoUpdates: clause.Assignments(map[string]any{"requested_at": gorm.Expr("COALESCE(github_caches.requested_at, EXCLUDED.requested_at)")}),
	}).Create(&model.GitHubCache{UserID: userID, Repository: repositoryName, RequestedAt: &requestedAt}).Error
	if saveError != nil {
		return apperror.Wrap(apperror.KindInternal, "GitHub の読み取りを依頼できませんでした", saveError)
	}
	return nil
}

// ListRequested は、依頼のある控えを、古い順に返す。
//
// 引数:
//   - requestContext: キャンセルや期限を伝える context。
//   - limit: 件数の上限。
//
// 戻り値:
//   - 控えの一覧。
func (cacheRepository *GitHubCacheRepository) ListRequested(requestContext context.Context, limit int) ([]model.GitHubCache, error) {
	// 待たせている順に取り出す。
	var caches []model.GitHubCache
	if listError := cacheRepository.database.WithContext(requestContext).Where("requested_at IS NOT NULL").Order("requested_at").Limit(limit).Find(&caches).Error; listError != nil {
		return nil, apperror.Wrap(apperror.KindInternal, "GitHub の依頼を取得できませんでした", listError)
	}
	return caches, nil
}

// Finish は、依頼の結果を保存する。読んでいる間に、行が消えたり作り直されたりしていれば、何もしない。
//
// 引数:
//   - requestContext: キャンセルや期限を伝える context。
//   - cache: ListRequested で取り出した控え。
//   - data: 読んだ結果。nil なら、前の結果を残す。
//   - failureMessage: 失敗の理由(成功なら空)。
//   - fetchedAt: 読み終えた時刻。
//
// 戻り値:
//   - 保存できなければエラー。
func (cacheRepository *GitHubCacheRepository) Finish(requestContext context.Context, cache model.GitHubCache, data []byte, failureMessage string, fetchedAt time.Time) error {
	// 依頼の無い行は、対象にしない。
	if hasEmpty(cache.UserID) || cache.RequestedAt == nil {
		return newEmptyConditionError()
	}
	// 依頼を終えて、結果を残す。
	updates := map[string]any{"requested_at": nil, "error": failureMessage, "fetched_at": fetchedAt}
	if data != nil {
		updates["data"] = datatypes.JSON(data)
	}
	// 取り出したときの依頼と同じ行だけを更新する。
	updateError := cacheRepository.database.WithContext(requestContext).Model(&model.GitHubCache{}).
		Where("user_id = ? AND repository = ? AND requested_at = ?", cache.UserID, cache.Repository, *cache.RequestedAt).Updates(updates).Error
	if updateError != nil {
		return apperror.Wrap(apperror.KindInternal, "GitHub の控えを保存できませんでした", updateError)
	}
	return nil
}
