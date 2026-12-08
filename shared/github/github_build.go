package github

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// Run は、Actions の 1 回の実行。
type Run struct {
	// ID は、実行の番号。
	ID int64 `json:"id"`
	// Status は、queued、in_progress、completed など。
	Status string `json:"status"`
	// Conclusion は、終わったときの success、failure など。
	Conclusion string `json:"conclusion"`
	// HTMLURL は、GitHub の画面。
	HTMLURL string `json:"html_url"`
	// HeadSHA は、対象のコミット。
	HeadSHA string `json:"head_sha"`
	// CreatedAt は、始まった日時(RFC 3339)。
	CreatedAt string `json:"created_at"`
}

// Step は、実行の中の 1 工程。
type Step struct {
	// Name は、workflow に書いた工程の名前。
	Name string `json:"name"`
	// Status は、進み具合。
	Status string `json:"status"`
	// Conclusion は、結果。
	Conclusion string `json:"conclusion"`
}

// Runs は、launchs の workflow の直近の実行を、新しい順に返す。
//
// 引数:
//   - requestContext: 中断に使う。
//   - token: 利用者の access token。
//   - repository: 対象のリポジトリ。
//
// 戻り値:
//   - 直近 5 件。workflow がまだ無ければ ErrNotFound。
func (client *Client) Runs(requestContext context.Context, token string, repository Repository) ([]Run, error) {
	// 実行の一覧を取得する。
	var result struct {
		Runs []Run `json:"workflow_runs"`
	}
	endpoint := "/repos/" + repository.FullName + "/actions/workflows/" + client.config.WorkflowFile() + "/runs?per_page=5"
	// ブランチの指定があれば、そのブランチの実行だけを見る。
	if repository.Branch != "" {
		endpoint += "&branch=" + url.QueryEscape(repository.Branch)
	}
	callError := client.call(requestContext, http.MethodGet, endpoint, token, nil, &result)
	// 結果を返す。
	return result.Runs, callError
}

// Steps は、実行の工程を返す。
//
// 引数:
//   - requestContext: 中断に使う。
//   - token: 利用者の access token。
//   - repository: 対象のリポジトリ。
//   - runID: 実行の番号。
//
// 戻り値:
//   - 最初の job の工程。取得できなければエラー。
func (client *Client) Steps(requestContext context.Context, token string, repository Repository, runID int64) ([]Step, error) {
	// job の一覧を取得する。
	var result struct {
		Jobs []struct {
			Steps []Step `json:"steps"`
		} `json:"jobs"`
	}
	callError := client.call(requestContext, http.MethodGet, "/repos/"+repository.FullName+"/actions/runs/"+strconv.FormatInt(runID, 10)+"/jobs", token, nil, &result)
	// 失敗、または job がまだ無ければ、工程は空。
	if callError != nil || len(result.Jobs) == 0 {
		return []Step{}, callError
	}
	// workflow の job は 1 つだけ。
	return result.Jobs[0].Steps, nil
}

// Pullable は、認証なしで、イメージを取得できるかを返す(クラスターが取得するときと同じ条件)。
//
// 引数:
//   - requestContext: 中断に使う。
//   - imageName: Repository.ImageName の値。
//   - tag: タグ。
//
// 戻り値:
//   - 取得できれば true。レジストリに届かなければエラー。
func (client *Client) Pullable(requestContext context.Context, imageName string, tag string) (bool, error) {
	// レジストリのホスト名を除いた名前。
	name := strings.TrimPrefix(imageName, "ghcr.io/")
	// 認証なしの token を求める。
	tokenRequest, tokenRequestError := http.NewRequestWithContext(requestContext, http.MethodGet, client.config.RegistryBaseURL+"/token?scope=repository:"+name+":pull", nil)
	if tokenRequestError != nil {
		return false, tokenRequestError
	}
	// 送信する。
	tokenResponse, tokenError := client.httpClient.Do(tokenRequest)
	if tokenError != nil {
		return false, tokenError
	}
	// 本文を閉じる。
	defer tokenResponse.Body.Close()
	// 非公開や、存在しないものは、ここで断られる。
	if tokenResponse.StatusCode != http.StatusOK {
		return false, nil
	}
	// token を読む。
	var anonymous struct {
		Token string `json:"token"`
	}
	if decodeError := json.NewDecoder(tokenResponse.Body).Decode(&anonymous); decodeError != nil {
		return false, decodeError
	}
	// manifest を求める。
	request, requestError := http.NewRequestWithContext(requestContext, http.MethodHead, client.config.RegistryBaseURL+"/v2/"+name+"/manifests/"+url.PathEscape(tag), nil)
	if requestError != nil {
		return false, requestError
	}
	// 受け取れる形式を示す。
	request.Header.Set("Authorization", "Bearer "+anonymous.Token)
	request.Header.Set("Accept", "application/vnd.oci.image.index.v1+json, application/vnd.oci.image.manifest.v1+json, application/vnd.docker.distribution.manifest.v2+json")
	// 送信する。
	response, responseError := client.httpClient.Do(request)
	if responseError != nil {
		return false, responseError
	}
	// 本文を閉じる。
	defer response.Body.Close()
	// 200 なら取得できる。
	return response.StatusCode == http.StatusOK, nil
}
