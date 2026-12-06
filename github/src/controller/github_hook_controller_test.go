package controller

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/labstack/echo/v5"

	"launchs/shared/github"
	"launchs/shared/httpmiddleware"
)

// fakeActionsVerifier は、決まった token だけを認める。
type fakeActionsVerifier struct{}

// Verify は、token の文字ごとに、結果を返す。
func (fakeActionsVerifier) Verify(_ context.Context, token string) (github.ActionsClaims, error) {
	switch token {
	case "good":
		return github.ActionsClaims{RepositoryID: 42, WorkflowRef: "a/b/.github/workflows/launchs.yml@refs/heads/main"}, nil
	case "other-workflow":
		return github.ActionsClaims{RepositoryID: 42, WorkflowRef: "a/b/.github/workflows/other.yml@refs/heads/main"}, nil
	}
	return github.ActionsClaims{}, github.ErrInvalidActionsToken
}

// fakeBuildNotifier は、合図を覚える。
type fakeBuildNotifier struct{ repositoryIDs []int64 }

// Notify は、番号を覚える。
func (notifier *fakeBuildNotifier) Notify(_ context.Context, repositoryID int64, _ time.Time) error {
	notifier.repositoryIDs = append(notifier.repositoryIDs, repositoryID)
	return nil
}

// TestGitHubHookBuild は、差し込んだ workflow の正しい token だけが、合図を残すことを確かめる。
func TestGitHubHookBuild(testingContext *testing.T) {
	// 受け口を組み立てる。
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	notifier := &fakeBuildNotifier{}
	echoServer := echo.NewWithConfig(echo.Config{Logger: logger, HTTPErrorHandler: httpmiddleware.NewErrorHandler(logger)})
	echoServer.POST("/hook", NewGitHubHookController(fakeActionsVerifier{}, notifier, logger).Build)
	// Authorization の値と、期待する応答。
	cases := map[string]int{"": http.StatusUnauthorized, "good": http.StatusUnauthorized, "Bearer bad": http.StatusUnauthorized,
		"Bearer other-workflow": http.StatusUnauthorized, "Bearer good": http.StatusAccepted}
	for authorization, expected := range cases {
		request := httptest.NewRequest(http.MethodPost, "/hook", nil)
		request.Header.Set("Authorization", authorization)
		recorder := httptest.NewRecorder()
		echoServer.ServeHTTP(recorder, request)
		if recorder.Code != expected {
			testingContext.Errorf("%q: %d(期待 %d)", authorization, recorder.Code, expected)
		}
	}
	// 合図は、正しい 1 回だけ。
	if len(notifier.repositoryIDs) != 1 || notifier.repositoryIDs[0] != 42 {
		testingContext.Errorf("合図が違います: %v", notifier.repositoryIDs)
	}
}
