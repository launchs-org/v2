package model

import "time"

const (
	// StepStatusRunning は、動いている手順の試行。
	StepStatusRunning = "running"

	// StepStatusSucceeded は、成功した手順の試行。
	StepStatusSucceeded = "succeeded"

	// StepStatusFailed は、失敗した手順の試行(やり直されることがある)。
	StepStatusFailed = "failed"
)

// ProjectTaskStep は、project_task_steps テーブルの 1 行。Activity の 1 回の試行に対応する。
type ProjectTaskStep struct {
	// ID は、行の番号。
	ID int64 `gorm:"column:id;primaryKey;autoIncrement"`

	// WorkflowID と RunID は、属するタスク(Workflow の実行)。
	WorkflowID string `gorm:"column:workflow_id"`
	RunID      string `gorm:"column:run_id"`

	// ActivityID は、Temporal の Activity の ID。
	ActivityID string `gorm:"column:activity_id"`

	// ActivityType は、Activity の名前。
	ActivityType string `gorm:"column:activity_type"`

	// Attempt は、何回目の試行か(1 から)。
	Attempt int `gorm:"column:attempt"`

	// Status は、状態(running、succeeded、failed)。
	Status string `gorm:"column:status"`

	// InputSummary は、入力の要約。
	InputSummary string `gorm:"column:input_summary"`

	// ResultSummary は、結果の要約。
	ResultSummary string `gorm:"column:result_summary"`

	// Error は、失敗の理由(整えたもの)。
	Error string `gorm:"column:error"`

	// StartedAt は、試行の開始の日時。
	StartedAt time.Time `gorm:"column:started_at"`

	// FinishedAt は、試行が終わった日時(動いている間は nil)。
	FinishedAt *time.Time `gorm:"column:finished_at"`
}

// TableName は、Gorm にテーブル名を教える。
//
// 戻り値:
//   - テーブル名("project_task_steps")。
func (ProjectTaskStep) TableName() string {
	// このモデルが対応するテーブルの名前を返す。
	return "project_task_steps"
}
