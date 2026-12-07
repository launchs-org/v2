package tracking

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/interceptor"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/testsuite"
	"go.temporal.io/sdk/worker"
	sdkworkflow "go.temporal.io/sdk/workflow"

	"launchs/shared/model"
	sharedworkflow "launchs/shared/workflow"
)

// fakeStepStore は、記録された手順の呼び出しを覚える、試験用の保存先。
type fakeStepStore struct {
	mutex    sync.Mutex
	started  []model.ProjectTaskStep
	finished []model.ProjectTaskStep
}

// Start は、開始した試行を覚える。
func (store *fakeStepStore) Start(_ context.Context, step model.ProjectTaskStep) error {
	store.mutex.Lock()
	defer store.mutex.Unlock()
	store.started = append(store.started, step)
	return nil
}

// Finish は、終わった試行を覚える。
func (store *fakeStepStore) Finish(_ context.Context, step model.ProjectTaskStep) error {
	store.mutex.Lock()
	defer store.mutex.Unlock()
	store.finished = append(store.finished, step)
	return nil
}

// stepInput は、試験用の Activity の入力。秘密の項目と、ふつうの項目を持つ。
type stepInput struct {
	DeployID string
	Password string
}

// runStepWorkflow は、Activity を 1 つ呼ぶ Workflow を、手順の記録つきで動かす。
//
// 引数:
//   - testingT: 試験。
//   - stepStore: 手順の保存先。
//   - activityError: Activity が返すエラー(nil なら成功)。
//
// 戻り値:
//   - Workflow のエラー。
func runStepWorkflow(testingT *testing.T, stepStore *fakeStepStore, activityError error) error {
	testingT.Helper()
	suite := &testsuite.WorkflowTestSuite{}
	env := suite.NewTestWorkflowEnvironment()
	// Activity は、決めたエラーを返す。
	env.RegisterActivityWithOptions(func(_ context.Context, _ stepInput) (string, error) { return "ok", activityError }, activity.RegisterOptions{Name: "CheckStep"})
	// Workflow は、Activity を 1 回だけ(再試行なしで)呼ぶ。
	env.RegisterWorkflowWithOptions(func(ctx sdkworkflow.Context, input stepInput) error {
		ctx = sdkworkflow.WithActivityOptions(ctx, sdkworkflow.ActivityOptions{StartToCloseTimeout: time.Minute, RetryPolicy: &temporal.RetryPolicy{MaximumAttempts: 1}})
		return sdkworkflow.ExecuteActivity(ctx, "CheckStep", input).Get(ctx, nil)
	}, sdkworkflow.RegisterOptions{Name: sharedworkflow.CreateDeployWorkflowName})
	// 手順の保存先つきの interceptor を付けて実行する。
	taskInterceptor := NewTaskInterceptor(&fakeStore{}, slog.New(slog.NewTextHandler(io.Discard, nil))).WithStepStore(stepStore)
	env.SetWorkerOptions(worker.Options{Interceptors: []interceptor.WorkerInterceptor{taskInterceptor}})
	env.ExecuteWorkflow(sharedworkflow.CreateDeployWorkflowName, stepInput{DeployID: "deploy-1", Password: "hunter2"})
	return env.GetWorkflowError()
}

// TestStepInterceptor は、手順の開始・成功・失敗の記録と、秘密の伏せ字を確認する。
func TestStepInterceptor(testingT *testing.T) {
	testingT.Run("成功: 開始と成功の終わりが記録され、入力の秘密は伏せられる", func(subTest *testing.T) {
		stepStore := &fakeStepStore{}
		if err := runStepWorkflow(subTest, stepStore, nil); err != nil {
			subTest.Fatal(err)
		}
		if len(stepStore.started) != 1 || stepStore.started[0].ActivityType != "CheckStep" || stepStore.started[0].Attempt != 1 {
			subTest.Fatalf("開始が記録されるはず: %+v", stepStore.started)
		}
		if got := stepStore.started[0].InputSummary; got == "" || contains(got, "hunter2") {
			subTest.Errorf("入力の要約に、秘密が入ってはいけない: %q", got)
		}
		if len(stepStore.finished) != 1 || stepStore.finished[0].Status != model.StepStatusSucceeded || stepStore.finished[0].ResultSummary == "" {
			subTest.Errorf("成功が記録されるはず: %+v", stepStore.finished)
		}
	})
	testingT.Run("失敗: 理由が記録される", func(subTest *testing.T) {
		stepStore := &fakeStepStore{}
		err := runStepWorkflow(subTest, stepStore, temporal.NewNonRetryableApplicationError("壊れた", "Boom", errors.New("cause")))
		if err == nil {
			subTest.Fatal("Workflow は失敗するはず")
		}
		if len(stepStore.finished) != 1 || stepStore.finished[0].Status != model.StepStatusFailed || stepStore.finished[0].Error == "" {
			subTest.Errorf("失敗が記録されるはず: %+v", stepStore.finished)
		}
	})
}

// contains は、文字列に、部分の文字列が含まれるかを返す。
func contains(text string, part string) bool {
	// 位置を探して、あるかどうかだけを返す。
	for index := 0; index+len(part) <= len(text); index++ {
		if text[index:index+len(part)] == part {
			return true
		}
	}
	return false
}
