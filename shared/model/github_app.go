package model

import (
	"time"

	"gorm.io/datatypes"
)

const (
	// GitHubAppIDPrefix は、GitHub から作ったアプリの ID の接頭辞。
	GitHubAppIDPrefix = "ghapp-"

	// GitHubAppStatusBuilding は、ビルドを待っている状態。
	GitHubAppStatusBuilding = "building"
	// GitHubAppStatusDeploying は、部品を作って、起動している状態。
	GitHubAppStatusDeploying = "deploying"
	// GitHubAppStatusLive は、起動し終えた状態。
	GitHubAppStatusLive = "live"
	// GitHubAppStatusFailed は、失敗した状態(段階は FailedStage)。
	GitHubAppStatusFailed = "failed"

	// GitHubAppStageBuild は、ビルドの段階の失敗(直して push すれば、続きから進む)。
	GitHubAppStageBuild = "build"
	// GitHubAppStageDeploy は、起動の段階の失敗(作れたものは残る)。
	GitHubAppStageDeploy = "deploy"

	// GitHubBuildStatusRunning は、ビルドが実行中。
	GitHubBuildStatusRunning = "running"
	// GitHubBuildStatusSuccess は、ビルドが成功。
	GitHubBuildStatusSuccess = "success"
	// GitHubBuildStatusFailure は、ビルドが失敗。
	GitHubBuildStatusFailure = "failure"
)

// GitHubApp は、github_apps テーブルの 1 行。GitHub のリポジトリから作ったアプリ。
type GitHubApp struct {
	// ID は、"ghapp-" + UUID v4。
	ID string `gorm:"column:id;primaryKey"`
	// UserID は、持ち主のユーザー ID。
	UserID string `gorm:"column:user_id"`
	// ProjectID は、作る先のプロジェクト。
	ProjectID string `gorm:"column:project_id"`
	// Repository は、「所有者/名前」。
	Repository string `gorm:"column:repository"`
	// Branch は、ビルドするブランチ。空は、ブランチを選べるようになる前に作ったもの(既定のブランチ)。
	Branch string `gorm:"column:branch"`
	// RepositoryID は、GitHub の中の番号。
	RepositoryID int64 `gorm:"column:repository_id"`
	// ImageName は、公開先のイメージ名(タグを除く)。
	ImageName string `gorm:"column:image_name"`
	// Method は、dockerfile か railpack。
	Method string `gorm:"column:method"`
	// Context は、ビルドするフォルダー。
	Context string `gorm:"column:context"`
	// Dockerfile は、使うファイル(railpack なら空)。
	Dockerfile string `gorm:"column:dockerfile"`
	// Spec は、deploy の大きさ。
	Spec string `gorm:"column:spec"`
	// Port は、公開するポート(0 なら公開しない)。
	Port int `gorm:"column:port"`
	// AutoUpdate は、push のたびに反映するか。
	AutoUpdate bool `gorm:"column:auto_update"`
	// Options は、任意の設定(GitHubAppOptions の JSON)。起動を始めたら、空にする。
	Options datatypes.JSON `gorm:"column:options"`
	// Subdomain は、独自の名前。指定が無ければ空。
	Subdomain string `gorm:"column:subdomain"`
	// DomainError は、独自の名前を設定できなかった理由。
	DomainError string `gorm:"column:domain_error"`
	// Status は、GitHubAppStatus... のどれか。
	Status string `gorm:"column:status"`
	// FailedStage は、失敗した段階(失敗でなければ空)。
	FailedStage string `gorm:"column:failed_stage"`
	// Message は、利用者に見せる知らせ(失敗の理由、反映を待っている理由)。
	Message string `gorm:"column:message"`
	// BuildRequestedAt は、ビルドを頼んだ時刻(これより前の実行は、見ない)。
	BuildRequestedAt time.Time `gorm:"column:build_requested_at"`
	// BuildRunID は、直近に見た実行の番号。
	BuildRunID int64 `gorm:"column:build_run_id"`
	// BuildStatus は、直近の実行の状態。
	BuildStatus string `gorm:"column:build_status"`
	// BuildURL は、直近の実行の GitHub の画面。
	BuildURL string `gorm:"column:build_url"`
	// BuildSteps は、直近の実行の工程(JSON の配列)。
	BuildSteps datatypes.JSON `gorm:"column:build_steps"`
	// PullAttempts は、公開されたイメージを取得できなかった回数。
	PullAttempts int `gorm:"column:pull_attempts"`
	// ApplyID は、部品を作る実行の ID。
	ApplyID string `gorm:"column:apply_id"`
	// DeployID は、作る(作った)deploy の ID。
	DeployID string `gorm:"column:deploy_id"`
	// IngressID は、作る(作った)ingress の ID(公開しなければ空)。
	IngressID string `gorm:"column:ingress_id"`
	// DeployedCommit は、反映を頼んだコミット。
	DeployedCommit string `gorm:"column:deployed_commit"`
	// NextCheckAt は、次に見回る時刻。
	NextCheckAt time.Time `gorm:"column:next_check_at"`
	// NotifiedAt は、workflow から最後に知らせが届いた時刻。無ければ nil。
	NotifiedAt *time.Time `gorm:"column:notified_at"`
	// CheckedAt は、最後に見回りを始めた時刻。これより新しい知らせがあれば、すぐ見回る。
	CheckedAt *time.Time `gorm:"column:checked_at"`
	// CreatedAt は、作成日時。
	CreatedAt time.Time `gorm:"column:created_at"`
	// UpdatedAt は、更新日時。
	UpdatedAt time.Time `gorm:"column:updated_at"`
}

// TableName は、テーブル名を返す。
//
// 戻り値:
//   - "github_apps"。
func (GitHubApp) TableName() string {
	// migration で作る名前に合わせる。
	return "github_apps"
}

// ImageRef は、指定のコミットのイメージの参照を返す。
//
// 引数:
//   - commit: コミットの SHA。
//
// 戻り値:
//   - `<イメージ名>:<コミット>`。
func (app GitHubApp) ImageRef(commit string) string {
	// タグは、workflow と同じく、コミットの SHA。
	return app.ImageName + ":" + commit
}

// StartBuild は、ビルドを待つ状態にする(最初の作成と、やり直し)。
//
// 引数:
//   - requestedAt: ビルドを頼んだ時刻。
func (app *GitHubApp) StartBuild(requestedAt time.Time) {
	// 前のビルドと失敗の記録を消して、待つ状態にする。
	app.Status, app.FailedStage, app.Message = GitHubAppStatusBuilding, "", ""
	app.BuildRequestedAt, app.BuildRunID, app.BuildStatus, app.BuildURL = requestedAt, 0, "", ""
	app.BuildSteps, app.PullAttempts = datatypes.JSON("[]"), 0
}

// Fail は、失敗にする。
//
// 引数:
//   - stage: GitHubAppStage... のどれか。
//   - message: 利用者に見せる理由。
func (app *GitHubApp) Fail(stage string, message string) {
	// 段階と理由を残す。
	app.Status, app.FailedStage, app.Message = GitHubAppStatusFailed, stage, message
}

// StartDeploying は、部品を作り始めた状態にする。
//
// 引数:
//   - applyID: 部品を作る実行の ID。
//   - deployID, ingressID: 作る部品の ID。
//   - commit: 起動するイメージのコミット。
func (app *GitHubApp) StartDeploying(applyID string, deployID string, ingressID string, commit string) {
	// 作る予定の部品を覚えて、起動中にする。
	app.Status, app.FailedStage, app.Message = GitHubAppStatusDeploying, "", ""
	app.ApplyID, app.DeployID, app.IngressID, app.DeployedCommit = applyID, deployID, ingressID, commit
}

// GoLive は、起動し終えた状態にする。
func (app *GitHubApp) GoLive() {
	// 知らせを消して、公開済みにする。
	app.Status, app.FailedStage, app.Message = GitHubAppStatusLive, "", ""
}
