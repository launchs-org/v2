package github

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// branchPages は、ブランチの一覧を読むページ数の上限(1 ページ 100 件)。
const branchPages = 3

// TargetBranch は、操作の対象のブランチを返す。指定が無ければ、既定のブランチ。
//
// 戻り値:
//   - ブランチ名。
func (repository Repository) TargetBranch() string {
	// 利用者が選んでいれば、それを使う。
	if repository.Branch != "" {
		return repository.Branch
	}
	return repository.DefaultBranch
}

// Branches は、リポジトリのブランチの名前を返す。
//
// 引数:
//   - requestContext: 中断に使う。
//   - token: 利用者の access token。
//   - repository: 対象のリポジトリ。
//
// 戻り値:
//   - 名前の一覧(最大 branchPages × 100 件)。取得できなければエラー。
func (client *Client) Branches(requestContext context.Context, token string, repository Repository) ([]string, error) {
	// 100 件ずつ、上限のページまで読む。
	names := []string{}
	for page := 1; page <= branchPages; page++ {
		// 1 ページを読む。
		var found []struct {
			Name string `json:"name"`
		}
		path := "/repos/" + repository.FullName + "/branches?per_page=100&page=" + strconv.Itoa(page)
		if callError := client.call(requestContext, http.MethodGet, path, token, nil, &found); callError != nil {
			return nil, callError
		}
		// 名前だけを集める。
		for _, branch := range found {
			names = append(names, branch.Name)
		}
		// 100 件に満たなければ、最後のページ。
		if len(found) < 100 {
			break
		}
	}
	return names, nil
}

// HasBranch は、指定の名前のブランチがあるかを確かめる。
//
// 引数:
//   - requestContext: 中断に使う。
//   - token: 利用者の access token。
//   - repository: 対象のリポジトリ。
//   - branch: ブランチ名。
//
// 戻り値:
//   - 無ければ ErrNotFound。
func (client *Client) HasBranch(requestContext context.Context, token string, repository Repository, branch string) error {
	// ".." は、パスの意味が変わるので、断る(git のブランチ名にも使えない)。
	if branch == "" || strings.Contains(branch, "..") {
		return ErrNotFound
	}
	// 1 件を指定して読む。
	return client.call(requestContext, http.MethodGet, "/repos/"+repository.FullName+"/branches/"+url.PathEscape(branch), token, nil, nil)
}
