package tracking

import (
	"context"
	"log/slog"
	"time"

	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/interceptor"

	"launchs/shared/model"
	"launchs/shared/projecttask"
)

// StepStore は、手順(Activity の試行)の保存先。実体は repository.ProjectTaskStepRepository。
type StepStore interface {
	// Start は、試行を、動いている状態として保存する(同じ試行は二重にならない)。
	Start(requestContext context.Context, step model.ProjectTaskStep) error

	// Finish は、試行を、終わった状態にする。
	Finish(requestContext context.Context, step model.ProjectTaskStep) error
}

// WithStepStore は、手順の記録を有効にする。渡さなければ、タスクの記録だけを行う。
//
// 引数:
//   - stepStore: 手順の保存先。
//
// 戻り値:
//   - 同じ TaskInterceptor(続けて書けるように)。
func (taskInterceptor *TaskInterceptor) WithStepStore(stepStore StepStore) *TaskInterceptor {
	// 保存先を持たせる。
	taskInterceptor.steps = stepStore
	return taskInterceptor
}

// InterceptActivity は、Activity の実行に割り込む interceptor を返す(Temporal が、Activity ごとに呼ぶ)。
// 手順の保存先が無ければ、何もしない。
//
// 引数:
//   - ctx: 割り込み先の context。
//   - next: 次の interceptor。
//
// 戻り値:
//   - 手順を記録する interceptor。
func (taskInterceptor *TaskInterceptor) InterceptActivity(ctx context.Context, next interceptor.ActivityInboundInterceptor) interceptor.ActivityInboundInterceptor {
	// 保存先が無ければ、次にそのまま渡す。
	if taskInterceptor.steps == nil {
		return next
	}
	return &activityTracker{ActivityInboundInterceptorBase: interceptor.ActivityInboundInterceptorBase{Next: next}, owner: taskInterceptor}
}

// activityTracker は、1 つの Activity の試行を記録する。
type activityTracker struct {
	interceptor.ActivityInboundInterceptorBase
	owner *TaskInterceptor
}

// ExecuteActivity は、Activity の本体を実行する前に、試行の開始を記録し、終わったら、結果を記録する。
//
// 記録の対象は、種類が決まっている Workflow の Activity だけ。記録の失敗は、Activity を失敗させない(ログに残すだけ)。
// 記録に時間がかかって Activity を遅らせないよう、1 回の記録に上限の時間を付ける。
//
// 引数:
//   - ctx: Activity の context。
//   - input: Activity の入力。
//
// 戻り値:
//   - Activity 本体の結果とエラー。
func (tracker *activityTracker) ExecuteActivity(ctx context.Context, input *interceptor.ExecuteActivityInput) (interface{}, error) {
	info := activity.GetInfo(ctx)
	// 記録の対象でなければ、そのまま実行する(ローカル Activity は、タスクの記録の仕組み自身なので、対象にしない)。
	if info.IsLocalActivity || info.WorkflowType == nil {
		return tracker.Next.ExecuteActivity(ctx, input)
	}
	if _, tracked := projecttask.KindOf(info.WorkflowType.Name); !tracked {
		return tracker.Next.ExecuteActivity(ctx, input)
	}
	// 試行を決める情報と、入力の要約。
	step := model.ProjectTaskStep{
		WorkflowID: info.WorkflowExecution.ID, RunID: info.WorkflowExecution.RunID, ActivityID: info.ActivityID, ActivityType: info.ActivityType.Name,
		Attempt: int(info.Attempt), InputSummary: summarizeArgs(input.Args), StartedAt: time.Now(),
	}
	tracker.record(ctx, "開始", func(recordContext context.Context) error { return tracker.owner.steps.Start(recordContext, step) })
	// 本体を実行する。
	result, activityError := tracker.Next.ExecuteActivity(ctx, input)
	// 終わりを記録する(取り消されたあとも保存できるよう、取り消しを切り離す)。
	finishedAt := time.Now()
	step.FinishedAt = &finishedAt
	step.Status = model.StepStatusSucceeded
	if activityError != nil {
		// 失敗したときは、結果の要約は付けず、理由を残す。
		step.Status = model.StepStatusFailed
		step.Error = projecttask.ErrorMessage(activityError)
	} else {
		step.ResultSummary = projecttask.Summarize(result)
	}
	tracker.record(context.WithoutCancel(ctx), "結果", func(recordContext context.Context) error { return tracker.owner.steps.Finish(recordContext, step) })
	return result, activityError
}

// record は、記録を 1 回行う。失敗は、ログに残すだけで、返さない。
//
// 引数:
//   - ctx: 記録のもとになる context。
//   - what: ログに出す、記録の名前。
//   - save: 保存の処理。
func (tracker *activityTracker) record(ctx context.Context, what string, save func(recordContext context.Context) error) {
	recordContext, cancel := context.WithTimeout(ctx, recordTimeout)
	defer cancel()
	if saveError := save(recordContext); saveError != nil {
		tracker.owner.appLogger.Warn("手順を記録できませんでした", slog.String("what", what), slog.Any("error", saveError))
	}
}

// summarizeArgs は、Activity の引数(最初の 1 つ)を要約する。
//
// 引数:
//   - args: Activity の引数。
//
// 戻り値:
//   - 要約。引数が無ければ空。
func summarizeArgs(args []interface{}) string {
	if len(args) == 0 {
		return ""
	}
	return projecttask.Summarize(args[0])
}
