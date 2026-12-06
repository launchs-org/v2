package model

import "time"

// GitHubConnection は、アカウントの GitHub の接続(1 アカウントに 1 つ)。
type GitHubConnection struct {
	// UserID は、持ち主のユーザー ID。
	UserID string `gorm:"column:user_id;primaryKey"`
	// Login は、つないだ GitHub のアカウント名(表示用)。
	Login string `gorm:"column:login"`
	// Credential は、暗号化した access token(shared/credential)。
	Credential []byte `gorm:"column:credential"`
	// CreatedAt は、つないだ日時。
	CreatedAt time.Time `gorm:"column:created_at;autoCreateTime"`
}

// TableName は、テーブル名を返す。
//
// 戻り値:
//   - "github_connections"。
func (GitHubConnection) TableName() string {
	// migration で作る名前に合わせる。
	return "github_connections"
}
