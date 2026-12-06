package model

import (
	"time"

	"gorm.io/datatypes"
)

const (
	// githubCacheLifetime は、控えを、新しいとみなす時間。
	githubCacheLifetime = 5 * time.Minute
	// githubCacheMinimumInterval は、利用者が「更新」を押しても、取り直さない間隔(連打の対策)。
	githubCacheMinimumInterval = 10 * time.Second
)

// GitHubCache は、github_caches テーブルの 1 行。GitHub から読んだ内容の控え。
type GitHubCache struct {
	// UserID は、持ち主のユーザー ID。
	UserID string `gorm:"column:user_id;primaryKey"`
	// Repository は、空ならリポジトリの一覧、「所有者/名前」ならその中身。
	Repository string `gorm:"column:repository;primaryKey"`
	// Data は、読んだ結果(JSON)。まだ読めていなければ空。
	Data datatypes.JSON `gorm:"column:data"`
	// Error は、直近の読み取りの失敗の理由。
	Error string `gorm:"column:error"`
	// FetchedAt は、直近に読み終えた時刻。
	FetchedAt *time.Time `gorm:"column:fetched_at"`
	// RequestedAt は、取り直しを依頼した時刻。依頼が無ければ nil。
	RequestedAt *time.Time `gorm:"column:requested_at"`
}

// TableName は、テーブル名を返す。
//
// 戻り値:
//   - "github_caches"。
func (GitHubCache) TableName() string {
	// migration で作る名前に合わせる。
	return "github_caches"
}

// NeedsRefresh は、取り直しを依頼すべきかを返す。
//
// 引数:
//   - now: 現在の時刻。
//   - forced: 利用者が「更新」を押したか。
//
// 戻り値:
//   - 依頼すべきなら true。依頼中なら false。
func (cache GitHubCache) NeedsRefresh(now time.Time, forced bool) bool {
	// 依頼中なら、重ねて依頼しない。
	if cache.RequestedAt != nil {
		return false
	}
	// まだ読んでいなければ、読む。
	if cache.FetchedAt == nil {
		return true
	}
	// 「更新」は、短い間隔だけを空ける。
	age := now.Sub(*cache.FetchedAt)
	if forced {
		return age >= githubCacheMinimumInterval
	}
	// それ以外は、古くなってから。
	return age >= githubCacheLifetime
}
