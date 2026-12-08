package repository

import (
	"context"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"launchs/shared/apperror"
	"launchs/shared/model"
)

// ProjectTaskStepRepository は、タスクの手順(Activity の試行)の保存と読み出し。
type ProjectTaskStepRepository struct {
	database *gorm.DB
}

// NewProjectTaskStepRepository は、ProjectTaskStepRepository を作る。
//
// 引数:
//   - database: Gorm の接続。
//
// 戻り値:
//   - 作成した ProjectTaskStepRepository。
func NewProjectTaskStepRepository(database *gorm.DB) *ProjectTaskStepRepository {
	// 接続を持たせて返す。
	return &ProjectTaskStepRepository{database: database}
}

// Start は、手順の試行を、動いている状態として保存する。Activity が再実行されても、同じ試行は二重にならない。
//
// 引数:
//   - requestContext: キャンセルや期限を伝える context。
//   - step: 試行の情報(状態は running にする)。
//
// 戻り値:
//   - データベースのエラー。
func (projectTaskStepRepository *ProjectTaskStepRepository) Start(requestContext context.Context, step model.ProjectTaskStep) error {
	// 状態を、動いている状態にする。
	step.Status = model.StepStatusRunning
	// 同じ試行が既にあれば、何もしない。
	insertError := projectTaskStepRepository.database.WithContext(requestContext).Clauses(clause.OnConflict{DoNothing: true}).Create(&step).Error
	if insertError != nil {
		return apperror.Wrap(apperror.KindInternal, "手順を保存できませんでした", insertError)
	}
	return nil
}

// Finish は、手順の試行を、終わった状態にする。
//
// 引数:
//   - requestContext: キャンセルや期限を伝える context。
//   - step: 終わりの情報(WorkflowID、RunID、ActivityID、Attempt で試行を決め、Status、ResultSummary、Error、FinishedAt を保存する)。
//
// 戻り値:
//   - データベースのエラー。
func (projectTaskStepRepository *ProjectTaskStepRepository) Finish(requestContext context.Context, step model.ProjectTaskStep) error {
	// 試行を決めて、結果を保存する。
	updateError := projectTaskStepRepository.database.WithContext(requestContext).Model(&model.ProjectTaskStep{}).
		Where("workflow_id = ? AND run_id = ? AND activity_id = ? AND attempt = ?", step.WorkflowID, step.RunID, step.ActivityID, step.Attempt).
		Updates(map[string]any{"status": step.Status, "result_summary": step.ResultSummary, "error": step.Error, "finished_at": step.FinishedAt}).Error
	if updateError != nil {
		return apperror.Wrap(apperror.KindInternal, "手順の結果を保存できませんでした", updateError)
	}
	return nil
}

// ListByWorkflows は、複数のタスク(Workflow の ID と実行の ID の組)の手順を、開始の昇順で返す。
//
// 引数:
//   - requestContext: キャンセルや期限を伝える context。
//   - runs: タスクの Workflow の ID → 実行の ID。
//
// 戻り値:
//   - 手順(試行ごと。開始の昇順)。
//   - データベースのエラー。
func (projectTaskStepRepository *ProjectTaskStepRepository) ListByWorkflows(requestContext context.Context, runs map[string]string) ([]model.ProjectTaskStep, error) {
	if len(runs) == 0 {
		return nil, nil
	}
	// 組ごとの条件を、OR でつなぐ。
	query := projectTaskStepRepository.database.WithContext(requestContext).Model(&model.ProjectTaskStep{})
	condition := projectTaskStepRepository.database.Where("1 = 0")
	for workflowID, runID := range runs {
		condition = condition.Or("workflow_id = ? AND run_id = ?", workflowID, runID)
	}
	var steps []model.ProjectTaskStep
	if findError := query.Where(condition).Order("started_at ASC, id ASC").Find(&steps).Error; findError != nil {
		return nil, apperror.Wrap(apperror.KindInternal, "手順を取得できませんでした", findError)
	}
	return steps, nil
}
