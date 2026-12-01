// Package client は、launchs の HTTP API を呼ぶクライアント(認証、エラーの読み取り、ページ送り)。
package client

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
)

// APIError は、サーバーが返したエラー(共通ルールの形: {"error":{"code","message"}})。
type APIError struct {
	// Status は、HTTP のステータスコード。
	Status int

	// Code は、エラーの種類(invalid_request、unauthorized、not_found、conflict など)。
	Code string

	// Message は、サーバーが返した、日本語の説明。
	Message string
}

// Error は、エラーの文章を返す。
//
// 戻り値:
//   - 「メッセージ(code、HTTP ステータス)」の形の文章。
func (apiError *APIError) Error() string {
	// 種類とステータスを添える。
	return fmt.Sprintf("%s(%s、HTTP %d)", apiError.Message, apiError.Code, apiError.Status)
}

// NetworkError は、サーバーに届かなかったときのエラー。
type NetworkError struct {
	// Cause は、元のエラー。
	Cause error
}

// Error は、エラーの文章を返す。
//
// 戻り値:
//   - 理由の文章。
func (networkError *NetworkError) Error() string {
	// 元のエラーを添える。
	return fmt.Sprintf("サーバーにつながりませんでした: %v", networkError.Cause)
}

// Unwrap は、元のエラーを返す。
//
// 戻り値:
//   - 元のエラー。
func (networkError *NetworkError) Unwrap() error { return networkError.Cause }

// Client は、launchs の API を呼ぶ。
type Client struct {
	// BaseURL は、サーバーの URL(末尾の / なし)。
	BaseURL string

	// Token は、Bearer で送るトークン。
	Token string

	// UserAgent は、送る User-Agent。
	UserAgent string

	// HTTPClient は、実際に送るもの。
	HTTPClient *http.Client
}

// New は、クライアントを作る。
//
// 引数:
//   - baseURL: サーバーの URL(末尾の / は、取り除く)。
//   - token: Bearer のトークン。
//   - userAgent: User-Agent。
//   - httpClient: HTTP クライアント(nil なら、既定のもの)。
//
// 戻り値:
//   - 作ったクライアント。
func New(baseURL string, token string, userAgent string, httpClient *http.Client) *Client {
	// 省略された HTTP クライアントには、既定のものを使う。
	if httpClient == nil {
		httpClient = http.DefaultClient
	}
	return &Client{BaseURL: strings.TrimRight(baseURL, "/"), Token: token, UserAgent: userAgent, HTTPClient: httpClient}
}

// NormalizePath は、API のパスを、完全なパスにする。
//
// 「/api/」「/auth/」「/hooks/」「/tunnel/」「/admin-api/」で始まるものは、そのまま。それ以外は、/api/v1 を前に付ける。
//
// 引数:
//   - path: 指定されたパス(先頭の / は、省略してよい)。
//
// 戻り値:
//   - 完全なパス。
func NormalizePath(path string) string {
	// 先頭に / を付ける。
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	// 既に、別の入口を指しているものは、そのまま。
	for _, prefix := range []string{"/api/", "/auth/", "/hooks/", "/tunnel/", "/admin-api/"} {
		if strings.HasPrefix(path, prefix) {
			return path
		}
	}
	return "/api/v1" + path
}

// Do は、API を 1 回呼ぶ。
//
// 引数:
//   - requestContext: キャンセルや期限を伝える context。
//   - method: HTTP のメソッド。
//   - path: API のパス(NormalizePath で完全にする)。
//   - query: クエリ(nil でよい)。
//   - body: 送る JSON(nil なら、ボディなし。[]byte か json.RawMessage なら、そのまま送る)。
//   - out: 応答の JSON を読み込む先(nil なら、読み捨てる。*json.RawMessage なら、そのまま)。
//
// 戻り値:
//   - 失敗したとき: *APIError(サーバーのエラー)か、*NetworkError(届かなかった)。
func (client *Client) Do(requestContext context.Context, method string, path string, query url.Values, body any, out any) error {
	// 送るボディを用意する。
	var reader io.Reader
	switch typed := body.(type) {
	case nil:
	case []byte:
		reader = bytes.NewReader(typed)
	case json.RawMessage:
		reader = bytes.NewReader(typed)
	default:
		encoded, encodeError := json.Marshal(body)
		if encodeError != nil {
			return fmt.Errorf("送る内容を JSON にできませんでした: %w", encodeError)
		}
		reader = bytes.NewReader(encoded)
	}
	// URL を組み立てて、要求を作る。
	target := client.BaseURL + NormalizePath(path)
	if len(query) > 0 {
		target += "?" + query.Encode()
	}
	request, requestError := http.NewRequestWithContext(requestContext, method, target, reader)
	if requestError != nil {
		return fmt.Errorf("要求を作れませんでした: %w", requestError)
	}
	request.Header.Set("Accept", "application/json")
	if reader != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	if client.Token != "" {
		request.Header.Set("Authorization", "Bearer "+client.Token)
	}
	if client.UserAgent != "" {
		request.Header.Set("User-Agent", client.UserAgent)
	}
	// 送って、応答を全部読む。
	response, sendError := client.HTTPClient.Do(request)
	if sendError != nil {
		return &NetworkError{Cause: sendError}
	}
	defer func() { _ = response.Body.Close() }()
	data, readError := io.ReadAll(response.Body)
	if readError != nil {
		return &NetworkError{Cause: readError}
	}
	// 2xx 以外は、エラーとして読む。
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return parseAPIError(response.StatusCode, data)
	}
	// 読み込み先が無い、または、応答が空なら、ここまで。
	if out == nil || len(bytes.TrimSpace(data)) == 0 {
		return nil
	}
	if raw, isRaw := out.(*json.RawMessage); isRaw {
		*raw = append((*raw)[:0], data...)
		return nil
	}
	if decodeError := json.Unmarshal(data, out); decodeError != nil {
		return fmt.Errorf("サーバーの応答を読めませんでした: %w", decodeError)
	}
	return nil
}

// parseAPIError は、エラーの応答から、APIError を作る。形が違うときは、本文の先頭を、メッセージにする。
//
// 引数:
//   - status: HTTP のステータスコード。
//   - data: 応答の本文。
//
// 戻り値:
//   - 作った APIError。
func parseAPIError(status int, data []byte) *APIError {
	// 共通ルールの形で読む。
	var parsed struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if json.Unmarshal(data, &parsed) == nil && parsed.Error.Code != "" {
		return &APIError{Status: status, Code: parsed.Error.Code, Message: parsed.Error.Message}
	}
	// 形が違うとき(プロキシのエラーなど)は、本文の先頭を使う。
	text := strings.TrimSpace(string(data))
	if len(text) > 200 {
		text = text[:200]
	}
	if text == "" {
		text = http.StatusText(status)
	}
	return &APIError{Status: status, Code: codeForStatus(status), Message: text}
}

// codeForStatus は、ステータスコードから、エラーの種類を決める(本文から読めなかったとき用)。
//
// 引数:
//   - status: HTTP のステータスコード。
//
// 戻り値:
//   - エラーの種類。
func codeForStatus(status int) string {
	// 共通ルールの対応表。
	switch status {
	case http.StatusBadRequest:
		return "invalid_request"
	case http.StatusUnauthorized:
		return "unauthorized"
	case http.StatusForbidden:
		return "forbidden"
	case http.StatusNotFound:
		return "not_found"
	case http.StatusConflict:
		return "conflict"
	case http.StatusTooManyRequests:
		return "too_many_requests"
	case http.StatusServiceUnavailable, http.StatusBadGateway, http.StatusGatewayTimeout:
		return "service_unavailable"
	default:
		return "internal_error"
	}
}

// ListAll は、一覧の API を、最後のページまで呼んで、項目を集める。
//
// 応答は、{"<項目の名前>": [...], "nextCursor": "…" か null} の形(共通ルール)。項目の名前は、配列の値を持つ最初の項目から決める。
//
// 引数:
//   - requestContext: キャンセルや期限を伝える context。
//   - path: 一覧の API のパス。
//   - query: クエリ(nil でよい。limit と cursor は、ここで入れる)。
//
// 戻り値:
//   - 集めた項目(JSON のまま)。
//   - 失敗したときのエラー。
func (client *Client) ListAll(requestContext context.Context, path string, query url.Values) ([]json.RawMessage, error) {
	// クエリを複製して、1 ページの件数を最大にする。
	pageQuery := url.Values{}
	for key, values := range query {
		pageQuery[key] = append([]string(nil), values...)
	}
	if pageQuery.Get("limit") == "" {
		pageQuery.Set("limit", "100")
	}
	var items []json.RawMessage
	for page := 0; page < 1000; page++ {
		// 1 ページ取る。
		var raw json.RawMessage
		if callError := client.Do(requestContext, http.MethodGet, path, pageQuery, nil, &raw); callError != nil {
			return nil, callError
		}
		pageItems, nextCursor, parseError := splitPage(raw)
		if parseError != nil {
			return nil, parseError
		}
		items = append(items, pageItems...)
		// 続きが無ければ、終わり。
		if nextCursor == "" {
			return items, nil
		}
		pageQuery.Set("cursor", nextCursor)
	}
	return nil, errors.New("ページが多すぎます(1000 ページを超えました)")
}

// splitPage は、一覧の応答から、項目の配列と、次のカーソルを取り出す。
//
// 引数:
//   - raw: 応答の JSON。
//
// 戻り値:
//   - 項目。
//   - 次のカーソル(最後のページなら空)。
//   - 形が違うときのエラー。
func splitPage(raw json.RawMessage) ([]json.RawMessage, string, error) {
	// 応答を、項目ごとの JSON に分ける。
	var fields map[string]json.RawMessage
	if decodeError := json.Unmarshal(raw, &fields); decodeError != nil {
		return nil, "", fmt.Errorf("一覧の応答を読めませんでした: %w", decodeError)
	}
	// 次のカーソルを読む(null や空は、最後のページ)。
	var nextCursor string
	if cursorRaw, exists := fields["nextCursor"]; exists {
		_ = json.Unmarshal(cursorRaw, &nextCursor)
	}
	// 配列の値を持つ項目を探す(名前順にして、毎回、同じものを選ぶ)。
	names := make([]string, 0, len(fields))
	for name := range fields {
		names = append(names, name)
	}
	sort.Strings(names)
	var items []json.RawMessage
	for _, name := range names {
		if name == "nextCursor" {
			continue
		}
		var candidate []json.RawMessage
		if strings.HasPrefix(strings.TrimSpace(string(fields[name])), "[") && json.Unmarshal(fields[name], &candidate) == nil {
			items = candidate
			break
		}
	}
	return items, nextCursor, nil
}
