package model

import "time"

const (
	// TunnelSessionIDPrefix は、tunnel のセッションの ID の接頭辞。ID は、この後ろに UUID v4 を付けたもの。
	TunnelSessionIDPrefix = "tunnel-"

	// TunnelKindForward は、ポートの転送(forward)。TunnelKindExec は、コマンドの実行(あとから足す)。
	TunnelKindForward = "forward"
	TunnelKindExec    = "exec"

	// TunnelCloseClient などは、セッションが終わった理由。
	TunnelCloseClient         = "client"
	TunnelCloseServerError    = "server_error"
	TunnelCloseMaxDuration    = "max_duration"
	TunnelCloseShutdown       = "server_shutdown"
	TunnelClosePodUnreachable = "pod_unreachable"
	TunnelClosePodClosed      = "pod_closed"
)

// TunnelSession は、手元から deploy の Pod につないだ記録(1 回の接続につき 1 行)。
//
// 「誰が、いつ、どこにつないだか」だけを残す。つないだ先で流れた中身は、残さない(秘密が入るため)。
type TunnelSession struct {
	// ID は、セッションの ID。
	ID string `gorm:"column:id;primaryKey"`

	// UserID は、つないだユーザーの ID。
	UserID string `gorm:"column:user_id"`

	// ProjectID と DeployID は、つないだ先。
	ProjectID string `gorm:"column:project_id"`
	DeployID  string `gorm:"column:deploy_id"`

	// PodName は、つないだ Pod の名前。
	PodName string `gorm:"column:pod_name"`

	// Kind は、種類(TunnelKindForward、TunnelKindExec)。
	Kind string `gorm:"column:kind"`

	// Detail は、詳細(forward は、ポートの番号)。
	Detail string `gorm:"column:detail"`

	// TokenID は、API トークンでつないだときの、その ID。
	TokenID string `gorm:"column:token_id"`

	// ClientIP は、接続元の IP アドレス。
	ClientIP string `gorm:"column:client_ip"`

	// Instance は、受け付けた tunnel の Pod の名前。
	Instance string `gorm:"column:instance"`

	// StartedAt は、始まった日時。
	StartedAt time.Time `gorm:"column:started_at"`

	// EndedAt は、終わった日時。つながっている間は nil。
	EndedAt *time.Time `gorm:"column:ended_at"`

	// BytesIn は、手元から Pod へ流れた量。BytesOut は、Pod から手元へ流れた量(バイト)。
	BytesIn  int64 `gorm:"column:bytes_in"`
	BytesOut int64 `gorm:"column:bytes_out"`

	// CloseReason は、終わった理由。
	CloseReason string `gorm:"column:close_reason"`
}

// TableName は、保存先の表の名前。
func (TunnelSession) TableName() string { return "tunnel_sessions" }
