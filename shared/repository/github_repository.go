package repository

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"launchs/shared/apperror"
	"launchs/shared/model"
)

// GitHubRepository は、GitHub の接続を読み書きする。
type GitHubRepository struct {
	// database は、app データベースの接続。
	database *gorm.DB
}

// NewGitHubRepository は、GitHubRepository を作る。
//
// 引数:
//   - database: app データベースの接続。
//
// 戻り値:
//   - 作った GitHubRepository。
func NewGitHubRepository(database *gorm.DB) *GitHubRepository {
	// 接続を持たせて返す。
	return &GitHubRepository{database: database}
}

// FindConnection は、ユーザーの接続を返す。
//
// 引数:
//   - requestContext: キャンセルや期限を伝える context。
//   - userID: ユーザー ID。
//
// 戻り値:
//   - 接続。つないでいなければ not_found。
func (githubRepository *GitHubRepository) FindConnection(requestContext context.Context, userID string) (model.GitHubConnection, error) {
	// 値が空だと、意図しない行が対象になるので、先に拒否する。
	if hasEmpty(userID) {
		return model.GitHubConnection{}, apperror.New(apperror.KindNotFound, "GitHub につながっていません")
	}
	// 1 件を取得する。
	var connection model.GitHubConnection
	findError := githubRepository.database.WithContext(requestContext).Where("user_id = ?", userID).Take(&connection).Error
	// 無いときは not_found。
	if errors.Is(findError, gorm.ErrRecordNotFound) {
		return model.GitHubConnection{}, apperror.Wrap(apperror.KindNotFound, "GitHub につながっていません", findError)
	}
	if findError != nil {
		return model.GitHubConnection{}, apperror.Wrap(apperror.KindInternal, "GitHub の接続を取得できませんでした", findError)
	}
	// 見つかった接続を返す。
	return connection, nil
}

// SaveConnection は、接続を保存する(つなぎ直したときは、上書きする)。前の控えは捨てて、一覧の読み取りを依頼する。
//
// 引数:
//   - requestContext: キャンセルや期限を伝える context。
//   - connection: 保存する接続。
//
// 戻り値:
//   - 保存できなければエラー。
func (githubRepository *GitHubRepository) SaveConnection(requestContext context.Context, connection *model.GitHubConnection) error {
	// 値が空だと、意図しない行が対象になるので、先に拒否する。
	if hasEmpty(connection.UserID) || len(connection.Credential) == 0 {
		return newEmptyConditionError()
	}
	// 接続と控えを、まとめて入れ替える(別のアカウントの控えを、残さない)。
	saveError := githubRepository.database.WithContext(requestContext).Transaction(func(transaction *gorm.DB) error {
		// 同じユーザーの行は、上書きする。
		if upsertError := transaction.Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "user_id"}},
			DoUpdates: clause.AssignmentColumns([]string{"login", "credential"}),
		}).Create(connection).Error; upsertError != nil {
			return upsertError
		}
		// 前の控えを捨てる。
		if deleteError := transaction.Where("user_id = ?", connection.UserID).Delete(&model.GitHubCache{}).Error; deleteError != nil {
			return deleteError
		}
		// 画面を開く前に、一覧を読んでおく。
		requestedAt := time.Now()
		return transaction.Create(&model.GitHubCache{UserID: connection.UserID, RequestedAt: &requestedAt}).Error
	})
	if saveError != nil {
		return apperror.Wrap(apperror.KindInternal, "GitHub の接続を保存できませんでした", saveError)
	}
	// 保存できた。
	return nil
}

// DeleteConnection は、接続を削除する。
//
// 引数:
//   - requestContext: キャンセルや期限を伝える context。
//   - userID: ユーザー ID。
//
// 戻り値:
//   - 削除できなければエラー。無くても成功。
func (githubRepository *GitHubRepository) DeleteConnection(requestContext context.Context, userID string) error {
	// 値が空だと、意図しない行が対象になるので、先に拒否する。
	if hasEmpty(userID) {
		return newEmptyConditionError()
	}
	// ユーザーの行と、控えを消す。
	if deleteError := githubRepository.database.WithContext(requestContext).Transaction(func(transaction *gorm.DB) error {
		// 控えを消してから、接続を消す。
		if cacheError := transaction.Where("user_id = ?", userID).Delete(&model.GitHubCache{}).Error; cacheError != nil {
			return cacheError
		}
		return transaction.Where("user_id = ?", userID).Delete(&model.GitHubConnection{}).Error
	}); deleteError != nil {
		return apperror.Wrap(apperror.KindInternal, "GitHub の接続を削除できませんでした", deleteError)
	}
	// 削除できた。
	return nil
}
