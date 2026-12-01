package repository

import (
	"context"
	"time"

	"gorm.io/gorm"

	"launchs/shared/apperror"
	"launchs/shared/model"
)

// TunnelSessionRepository は、tunnel のセッションの記録(tunnel_sessions)を読み書きする。
type TunnelSessionRepository struct {
	// database は、Gorm のデータベース接続。
	database *gorm.DB
}

// NewTunnelSessionRepository は、TunnelSessionRepository を作る。
//
// 引数:
//   - database: Gorm のデータベース接続。
//
// 戻り値:
//   - 作った repository。
func NewTunnelSessionRepository(database *gorm.DB) *TunnelSessionRepository {
	// 接続を保持した repository を返す。
	return &TunnelSessionRepository{database: database}
}

// Start は、セッションの始まりを記録する。
//
// 引数:
//   - requestContext: キャンセルや期限を伝える context。
//   - session: 記録するセッション(ID、持ち主、つないだ先、種類などを入れておく)。始まりの日時が空なら、いまを入れる。
//
// 戻り値:
//   - 保存できなかったときの internal エラー。
func (repository *TunnelSessionRepository) Start(requestContext context.Context, session *model.TunnelSession) error {
	// 始まりの日時が空なら、いまを入れる。
	if session.StartedAt.IsZero() {
		session.StartedAt = time.Now()
	}
	// 1 行を追加する。
	if createError := repository.database.WithContext(requestContext).Create(session).Error; createError != nil {
		return apperror.Wrap(apperror.KindInternal, "接続の記録を保存できませんでした", createError)
	}
	return nil
}

// Finish は、セッションの終わりを記録する(終わった日時、流れた量、理由)。
//
// 接続を切るときに呼ぶので、呼び出し元の context が、すでにキャンセルされていることがある。
// 呼び出し側で、キャンセルされない context を渡すこと。
//
// 引数:
//   - requestContext: キャンセルや期限を伝える context。
//   - sessionID: 終わったセッションの ID。
//   - endedAt: 終わった日時。
//   - bytesIn: 手元から Pod へ流れた量(バイト)。
//   - bytesOut: Pod から手元へ流れた量(バイト)。
//   - reason: 終わった理由。
//
// 戻り値:
//   - 保存できなかったときの internal エラー。
func (repository *TunnelSessionRepository) Finish(requestContext context.Context, sessionID string, endedAt time.Time, bytesIn int64, bytesOut int64, reason string) error {
	// 終わっていない行だけを、更新する(2 回呼ばれても、最初の記録を守る)。
	updateError := repository.database.WithContext(requestContext).Model(&model.TunnelSession{}).
		Where("id = ? AND ended_at IS NULL", sessionID).
		Updates(map[string]any{"ended_at": endedAt, "bytes_in": bytesIn, "bytes_out": bytesOut, "close_reason": reason}).Error
	if updateError != nil {
		return apperror.Wrap(apperror.KindInternal, "接続の終わりを記録できませんでした", updateError)
	}
	return nil
}

// Find は、セッションを 1 件取得する(試験と、記録の確認に使う)。
//
// 引数:
//   - requestContext: キャンセルや期限を伝える context。
//   - sessionID: セッションの ID。
//
// 戻り値:
//   - 見つかったセッション。
//   - 無いときの not_found のエラー。
func (repository *TunnelSessionRepository) Find(requestContext context.Context, sessionID string) (model.TunnelSession, error) {
	// ID で探す。
	var session model.TunnelSession
	findError := repository.database.WithContext(requestContext).Where("id = ?", sessionID).Take(&session).Error
	if findError == gorm.ErrRecordNotFound {
		return model.TunnelSession{}, apperror.Wrap(apperror.KindNotFound, "接続の記録が見つかりません", findError)
	}
	if findError != nil {
		return model.TunnelSession{}, apperror.Wrap(apperror.KindInternal, "接続の記録を取得できませんでした", findError)
	}
	return session, nil
}
