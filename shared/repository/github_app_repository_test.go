package repository_test

import (
	"context"
	"testing"
	"time"

	"launchs/shared/database/testdatabase"
	"launchs/shared/model"
	"launchs/shared/repository"
)

// TestGitHubAppNotify は、知らせが届いたアプリが、時刻を待たずに見回りの対象になり、
// 見回りの保存で知らせが消えず、見回り中に届いた知らせも拾われることを確かめる。
func TestGitHubAppNotify(testingContext *testing.T) {
	ctx := context.Background()
	database := testdatabase.New(testingContext)
	// 持ち主のプロジェクトと、次の見回りが 1 時間後のアプリを用意する。
	if createError := database.Create(&model.Project{ID: "project-1", UserID: "user-a", Name: "demo", Status: model.ProjectStatusActive}).Error; createError != nil {
		testingContext.Fatal(createError)
	}
	apps := repository.NewGitHubAppRepository(database)
	now := time.Now().UTC().Truncate(time.Second)
	app := model.GitHubApp{ID: "ghapp-1", UserID: "user-a", ProjectID: "project-1", Repository: "a/b", RepositoryID: 42, ImageName: "ghcr.io/a/b/42",
		Method: "railpack", Context: ".", Spec: "small", Status: model.GitHubAppStatusLive, BuildSteps: []byte("[]"), Options: []byte("{}"), BuildRequestedAt: now, NextCheckAt: now.Add(time.Hour)}
	if createError := apps.Create(ctx, &app); createError != nil {
		testingContext.Fatal(createError)
	}
	// due は、いま見回る対象の数。
	due := func() int {
		found, listError := apps.ListDue(ctx, now, 10)
		if listError != nil {
			testingContext.Fatal(listError)
		}
		return len(found)
	}
	if due() != 0 {
		testingContext.Fatal("時刻の前なのに、対象になりました")
	}
	// 別のリポジトリへの知らせは、影響しない。
	if notifyError := apps.Notify(ctx, 99, now); notifyError != nil || due() != 0 {
		testingContext.Fatalf("別のリポジトリの知らせで、対象になりました: %v", notifyError)
	}
	// 知らせが届くと、対象になる。
	if notifyError := apps.Notify(ctx, 42, now); notifyError != nil || due() != 1 {
		testingContext.Fatalf("知らせが届いたのに、対象になりません: %v", notifyError)
	}
	// 知らせより後に始めた見回りを保存すると、対象から外れる。知らせの時刻は消えない。
	checkedAt := now.Add(time.Second)
	app.CheckedAt = &checkedAt
	if saveError := apps.Save(ctx, &app); saveError != nil {
		testingContext.Fatal(saveError)
	}
	saved, findError := apps.FindByID(ctx, "user-a", "ghapp-1")
	if findError != nil || saved.NotifiedAt == nil || due() != 0 {
		testingContext.Fatalf("保存のあとの状態が違います: %+v %v", saved.NotifiedAt, findError)
	}
	// 見回りの途中で届いた知らせは、保存のあとでも拾う。
	if notifyError := apps.Notify(ctx, 42, checkedAt.Add(time.Second)); notifyError != nil {
		testingContext.Fatal(notifyError)
	}
	if saveError := apps.Save(ctx, &app); saveError != nil || due() != 1 {
		testingContext.Fatalf("途中の知らせを取りこぼしました: %v", saveError)
	}
}
