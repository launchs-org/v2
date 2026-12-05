package github

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
)

// Login は、許可した GitHub アカウントの名前を返す。
//
// 引数:
//   - requestContext: 中断に使う。
//   - token: 利用者の access token。
//
// 戻り値:
//   - アカウント名。取得できなければエラー。
func (client *Client) Login(requestContext context.Context, token string) (string, error) {
	// 本人の情報を取得する。
	var account struct {
		Login string `json:"login"`
	}
	callError := client.call(requestContext, http.MethodGet, "/user", token, nil, &account)
	// 名前を返す。
	return account.Login, callError
}

// Revoke は、access token を、GitHub の側で無効にする。
//
// 引数:
//   - requestContext: 中断に使う。
//   - token: 無効にする access token。
//
// 戻り値:
//   - 無効にできなければエラー。
func (client *Client) Revoke(requestContext context.Context, token string) error {
	// 無効にする token を、本文にする。
	encoded, encodeError := json.Marshal(map[string]string{"access_token": token})
	if encodeError != nil {
		return encodeError
	}
	// リクエストを作る。
	request, requestError := http.NewRequestWithContext(requestContext, http.MethodDelete, client.config.APIBaseURL+"/applications/"+url.PathEscape(client.config.ClientID)+"/token", bytes.NewReader(encoded))
	if requestError != nil {
		return requestError
	}
	// この API だけは、OAuth App の ID と秘密で認証する。
	request.SetBasicAuth(client.config.ClientID, client.config.ClientSecret)
	request.Header.Set("Accept", "application/vnd.github+json")
	request.Header.Set("User-Agent", "launchs")
	// 送信する。
	response, responseError := client.httpClient.Do(request)
	if responseError != nil {
		return responseError
	}
	// 本文を閉じる。
	defer response.Body.Close()
	// 204 以外は、失敗。
	if response.StatusCode != http.StatusNoContent {
		return fmt.Errorf("access token を無効にできませんでした(HTTP %d)", response.StatusCode)
	}
	// 無効にできた。
	return nil
}
