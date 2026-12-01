package repository

import (
	"context"
	"errors"
	"testing"
	"time"

	"launchs/shared/apperror"
	"launchs/shared/database/testdatabase"
	"launchs/shared/model"
)

// TestTunnelSessionStartAndFinish は、始まりと終わりを記録でき、終わりは、最初の 1 回だけ効くことを確認する。
func TestTunnelSessionStartAndFinish(testingT *testing.T) {
	// データベースと repository を用意する。
	repository := NewTunnelSessionRepository(testdatabase.New(testingT))
	ctx := context.Background()
	// 始まりを記録する(始まりの日時は、省略すると、いまが入る)。
	session := &model.TunnelSession{ID: "tunnel-1", UserID: "user-a", ProjectID: "project-1", DeployID: "deploy-1", PodName: "pod-1", Kind: model.TunnelKindForward, Detail: "3306", TokenID: "apitoken-1", ClientIP: "203.0.113.5", Instance: "tunnel-0"}
	if startError := repository.Start(ctx, session); startError != nil {
		testingT.Fatalf("始まりを記録できるはず: %v", startError)
	}
	started, findError := repository.Find(ctx, "tunnel-1")
	if findError != nil || started.EndedAt != nil || started.StartedAt.IsZero() || started.Detail != "3306" || started.ClientIP != "203.0.113.5" {
		testingT.Fatalf("始まりの記録が違う: %+v %v", started, findError)
	}
	// 終わりを記録する。
	endedAt := time.Now().Truncate(time.Second)
	if finishError := repository.Finish(ctx, "tunnel-1", endedAt, 100, 200, model.TunnelCloseClient); finishError != nil {
		testingT.Fatalf("終わりを記録できるはず: %v", finishError)
	}
	// 2 回目の記録は、最初の記録を変えない。
	if finishError := repository.Finish(ctx, "tunnel-1", endedAt.Add(time.Hour), 1, 2, model.TunnelCloseServerError); finishError != nil {
		testingT.Fatalf("2 回目も、エラーにならないはず: %v", finishError)
	}
	finished, _ := repository.Find(ctx, "tunnel-1")
	if finished.EndedAt == nil || finished.BytesIn != 100 || finished.BytesOut != 200 || finished.CloseReason != model.TunnelCloseClient {
		testingT.Fatalf("最初の終わりの記録が、残るはず: %+v", finished)
	}
}

// TestTunnelSessionRejectsBadKindAndMissing は、不正な種類を断ることと、無い記録が not_found になることを確認する。
func TestTunnelSessionRejectsBadKindAndMissing(testingT *testing.T) {
	// データベースと repository を用意する。
	repository := NewTunnelSessionRepository(testdatabase.New(testingT))
	ctx := context.Background()
	// 表の制約にない種類は、保存できない。
	if startError := repository.Start(ctx, &model.TunnelSession{ID: "tunnel-2", UserID: "user-a", ProjectID: "p", DeployID: "d", Kind: "ssh"}); startError == nil {
		testingT.Fatal("不正な種類は、保存できないはず")
	}
	// 無い記録は、not_found。
	_, findError := repository.Find(ctx, "tunnel-none")
	var appError *apperror.Error
	if !errors.As(findError, &appError) || appError.Kind != apperror.KindNotFound {
		testingT.Fatalf("not_found のはず: %v", findError)
	}
}
