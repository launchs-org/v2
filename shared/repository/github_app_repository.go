package repository

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"

	"launchs/shared/apperror"
	"launchs/shared/model"
)

// GitHubAppRepository は、GitHub から作ったアプリを読み書きする。
type GitHubAppRepository struct {
	// database は、app データベースの接続。
	database *gorm.DB
}

// NewGitHubAppRepository は、GitHubAppRepository を作る。
//
// 引数:
//   - database: app データベースの接続。
//
// 戻り値:
//   - 作った GitHubAppRepository。
func NewGitHubAppRepository(database *gorm.DB) *GitHubAppRepository {
	// 接続を持たせて返す。
	return &GitHubAppRepository{database: database}
}

// Create は、アプリを保存する。
//
// 引数:
//   - requestContext: キャンセルや期限を伝える context。
//   - app: 保存するアプリ。
//
// 戻り値:
//   - 同じ利用者の同じリポジトリが、すでにあれば conflict。
func (appRepository *GitHubAppRepository) Create(requestContext context.Context, app *model.GitHubApp) error {
	// 値が空だと、意図しない行ができるので、先に拒否する。
	if hasEmpty(app.ID, app.UserID, app.ProjectID, app.Repository) {
		return newEmptyConditionError()
	}
	// 重なりを確かめてから保存する(同時の作成は、一意のインデックスが止める)。
	if _, findError := appRepository.FindByRepository(requestContext, app.UserID, app.RepositoryID); findError == nil {
		return apperror.New(apperror.KindConflict, "このリポジトリは、すでに追加されています")
	}
	// 保存する。
	if createError := appRepository.database.WithContext(requestContext).Create(app).Error; createError != nil {
		return apperror.Wrap(apperror.KindInternal, "アプリを保存できませんでした", createError)
	}
	return nil
}

// take は、条件に合うアプリを 1 件取得する。
//
// 引数:
//   - requestContext: キャンセルや期限を伝える context。
//   - condition: 条件(空でない値を持つこと)。
//
// 戻り値:
//   - アプリ。無ければ not_found。
func (appRepository *GitHubAppRepository) take(requestContext context.Context, condition model.GitHubApp) (model.GitHubApp, error) {
	// 1 件を取得する。
	var app model.GitHubApp
	findError := appRepository.database.WithContext(requestContext).Where(&condition).Take(&app).Error
	// 無いときは not_found。
	if errors.Is(findError, gorm.ErrRecordNotFound) {
		return model.GitHubApp{}, apperror.Wrap(apperror.KindNotFound, "アプリが見つかりません", findError)
	}
	if findError != nil {
		return model.GitHubApp{}, apperror.Wrap(apperror.KindInternal, "アプリを取得できませんでした", findError)
	}
	// 見つかったアプリを返す。
	return app, nil
}

// FindByID は、利用者のアプリを 1 件取得する(他の利用者のものは、無いものとして扱う)。
//
// 引数:
//   - requestContext: キャンセルや期限を伝える context。
//   - userID: 持ち主。
//   - appID: アプリの ID。
//
// 戻り値:
//   - アプリ。無ければ not_found。
func (appRepository *GitHubAppRepository) FindByID(requestContext context.Context, userID string, appID string) (model.GitHubApp, error) {
	// 空の値は、Gorm が条件を無視するので、先に拒否する。
	if hasEmpty(userID, appID) {
		return model.GitHubApp{}, apperror.New(apperror.KindNotFound, "アプリが見つかりません")
	}
	return appRepository.take(requestContext, model.GitHubApp{ID: appID, UserID: userID})
}

// FindByRepository は、利用者の、指定のリポジトリのアプリを取得する。
//
// 引数:
//   - requestContext: キャンセルや期限を伝える context。
//   - userID: 持ち主。
//   - repositoryID: GitHub の中の番号。
//
// 戻り値:
//   - アプリ。無ければ not_found。
func (appRepository *GitHubAppRepository) FindByRepository(requestContext context.Context, userID string, repositoryID int64) (model.GitHubApp, error) {
	// 空の値は、Gorm が条件を無視するので、先に拒否する。
	if hasEmpty(userID) || repositoryID == 0 {
		return model.GitHubApp{}, apperror.New(apperror.KindNotFound, "アプリが見つかりません")
	}
	return appRepository.take(requestContext, model.GitHubApp{UserID: userID, RepositoryID: repositoryID})
}

// List は、利用者のアプリを、新しい順に返す。
//
// 引数:
//   - requestContext: キャンセルや期限を伝える context。
//   - userID: 持ち主。
//   - projectID: 絞り込むプロジェクト(空なら、全て)。
//
// 戻り値:
//   - 一覧。
func (appRepository *GitHubAppRepository) List(requestContext context.Context, userID string, projectID string) ([]model.GitHubApp, error) {
	// 持ち主は必須。
	if hasEmpty(userID) {
		return nil, newEmptyConditionError()
	}
	// 空の ProjectID は、Gorm が条件から外す。
	apps := []model.GitHubApp{}
	findError := appRepository.database.WithContext(requestContext).Where(&model.GitHubApp{UserID: userID, ProjectID: projectID}).Order("created_at DESC").Find(&apps).Error
	if findError != nil {
		return nil, apperror.Wrap(apperror.KindInternal, "アプリの一覧を取得できませんでした", findError)
	}
	return apps, nil
}

// ListDue は、見回る時刻を過ぎたアプリと、前の見回りより後に知らせが届いたアプリを返す(全ての利用者が対象)。
//
// 引数:
//   - requestContext: キャンセルや期限を伝える context。
//   - now: 現在の時刻。
//   - limit: 件数の上限。
//
// 戻り値:
//   - 一覧。
func (appRepository *GitHubAppRepository) ListDue(requestContext context.Context, now time.Time, limit int) ([]model.GitHubApp, error) {
	// 次の時刻が今より前か、まだ見ていない知らせがあるもの。
	apps := []model.GitHubApp{}
	findError := appRepository.database.WithContext(requestContext).Where("next_check_at <= ? OR (notified_at IS NOT NULL AND (checked_at IS NULL OR notified_at > checked_at))", now).Order("next_check_at").Limit(limit).Find(&apps).Error
	if findError != nil {
		return nil, apperror.Wrap(apperror.KindInternal, "見回るアプリを取得できませんでした", findError)
	}
	return apps, nil
}

// Save は、アプリの状態を保存する。利用者が変える auto_update と、知らせの時刻 notified_at は、上書きしない。
// 消されたアプリは、作り直さない。
//
// 引数:
//   - requestContext: キャンセルや期限を伝える context。
//   - app: 保存するアプリ。
//
// 戻り値:
//   - 保存できなければエラー。
func (appRepository *GitHubAppRepository) Save(requestContext context.Context, app *model.GitHubApp) error {
	// ID が空だと、全ての行が対象になるので、拒否する。
	if hasEmpty(app.ID) {
		return newEmptyConditionError()
	}
	// ゼロ値も含めて、全ての列を更新する。
	updateError := appRepository.database.WithContext(requestContext).Model(&model.GitHubApp{}).Where(&model.GitHubApp{ID: app.ID}).
		Select("*").Omit("id", "auto_update", "notified_at", "created_at").Updates(app).Error
	if updateError != nil {
		return apperror.Wrap(apperror.KindInternal, "アプリを保存できませんでした", updateError)
	}
	return nil
}

// Notify は、リポジトリのアプリ(利用者を問わない)に、知らせが届いた時刻を残す。無くても成功。
//
// 引数:
//   - requestContext: キャンセルや期限を伝える context。
//   - repositoryID: GitHub の中の番号。
//   - now: 現在の時刻。
//
// 戻り値:
//   - 保存できなければエラー。
func (appRepository *GitHubAppRepository) Notify(requestContext context.Context, repositoryID int64, now time.Time) error {
	// 0 は、Gorm が条件から外し、全ての行が対象になるので拒否する。
	if repositoryID == 0 {
		return newEmptyConditionError()
	}
	// 1 列だけを更新する(updated_at は変えない)。
	updateError := appRepository.database.WithContext(requestContext).Model(&model.GitHubApp{}).Where(&model.GitHubApp{RepositoryID: repositoryID}).UpdateColumn("notified_at", now).Error
	if updateError != nil {
		return apperror.Wrap(apperror.KindInternal, "知らせを保存できませんでした", updateError)
	}
	return nil
}

// SetAutoUpdate は、push のたびに反映するかを変える。
//
// 引数:
//   - requestContext: キャンセルや期限を伝える context。
//   - userID: 持ち主。
//   - appID: アプリの ID。
//   - autoUpdate: 反映するか。
//
// 戻り値:
//   - 無ければ not_found。
func (appRepository *GitHubAppRepository) SetAutoUpdate(requestContext context.Context, userID string, appID string, autoUpdate bool) error {
	// 空の値は拒否する。
	if hasEmpty(userID, appID) {
		return newEmptyConditionError()
	}
	// 1 列だけを更新する。
	result := appRepository.database.WithContext(requestContext).Model(&model.GitHubApp{}).Where(&model.GitHubApp{ID: appID, UserID: userID}).Update("auto_update", autoUpdate)
	if result.Error != nil {
		return apperror.Wrap(apperror.KindInternal, "設定を保存できませんでした", result.Error)
	}
	if result.RowsAffected == 0 {
		return apperror.New(apperror.KindNotFound, "アプリが見つかりません")
	}
	return nil
}

// Delete は、アプリの記録を削除する(deploy などの部品は、消さない)。
//
// 引数:
//   - requestContext: キャンセルや期限を伝える context。
//   - userID: 持ち主。
//   - appID: アプリの ID。
//
// 戻り値:
//   - 削除できなければエラー。無くても成功。
func (appRepository *GitHubAppRepository) Delete(requestContext context.Context, userID string, appID string) error {
	// 空の値は拒否する。
	if hasEmpty(userID, appID) {
		return newEmptyConditionError()
	}
	// 行を削除する。
	deleteError := appRepository.database.WithContext(requestContext).Where(&model.GitHubApp{ID: appID, UserID: userID}).Delete(&model.GitHubApp{}).Error
	if deleteError != nil {
		return apperror.Wrap(apperror.KindInternal, "アプリを削除できませんでした", deleteError)
	}
	return nil
}
