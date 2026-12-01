package client

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

// TestNormalizePath は、パスの補い(/api/v1 の追加と、別の入口の維持)を確認する。
func TestNormalizePath(testingT *testing.T) {
	// 表のとおりに、直す。
	for input, want := range map[string]string{
		"/projects": "/api/v1/projects", "projects": "/api/v1/projects", "/api/v1/projects": "/api/v1/projects",
		"/auth/x": "/auth/x", "/hooks/deploy": "/hooks/deploy", "/tunnel/v1/a": "/tunnel/v1/a", "/admin-api/x": "/admin-api/x",
	} {
		if got := NormalizePath(input); got != want {
			testingT.Errorf("%s: %s のはず: %s", input, want, got)
		}
	}
}

// TestDoParsesErrors は、エラーの応答の形(共通ルール、それ以外)と、届かないときを確認する。
func TestDoParsesErrors(testingT *testing.T) {
	// 応答を切り替えられるサーバー。
	body, status := `{"error":{"code":"conflict","message":"反映中です"}}`, 409
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(status)
		_, _ = writer.Write([]byte(body))
	}))
	testingT.Cleanup(server.Close)
	apiClient := New(server.URL, "token", "test", server.Client())
	// 共通ルールの形。
	var apiError *APIError
	err := apiClient.Do(context.Background(), http.MethodGet, "/x", nil, nil, nil)
	if !asAPIError(err, &apiError) || apiError.Status != 409 || apiError.Code != "conflict" || apiError.Message != "反映中です" {
		testingT.Fatalf("APIError のはず: %v", err)
	}
	// 形の違う応答(プロキシのエラーなど)は、本文を、メッセージにして、ステータスから種類を決める。
	body, status = "upstream timeout", 504
	err = apiClient.Do(context.Background(), http.MethodGet, "/x", nil, nil, nil)
	if !asAPIError(err, &apiError) || apiError.Code != "service_unavailable" || apiError.Message != "upstream timeout" {
		testingT.Fatalf("本文がメッセージになるはず: %v", err)
	}
	// 届かないときは、NetworkError。
	server.Close()
	if err = apiClient.Do(context.Background(), http.MethodGet, "/x", nil, nil, nil); err == nil || asAPIError(err, &apiError) {
		testingT.Fatalf("NetworkError のはず: %v", err)
	}
}

// asAPIError は、エラーを APIError として取り出す(試験用の補助)。
func asAPIError(err error, target **APIError) bool {
	// 型で取り出す。
	apiError, ok := err.(*APIError)
	if ok {
		*target = apiError
	}
	return ok
}

// TestListAll は、全ページを集めることと、カーソルと件数の指定、項目の名前が何でもよいことを確認する。
func TestListAll(testingT *testing.T) {
	// 3 ページに分かれた一覧(項目の名前は、deploys)。
	var queries []url.Values
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		queries = append(queries, request.URL.Query())
		switch request.URL.Query().Get("cursor") {
		case "":
			_, _ = writer.Write([]byte(`{"deploys":[{"id":1},{"id":2}],"nextCursor":"c1"}`))
		case "c1":
			_, _ = writer.Write([]byte(`{"deploys":[{"id":3}],"nextCursor":"c2"}`))
		default:
			_, _ = writer.Write([]byte(`{"deploys":[],"nextCursor":null}`))
		}
	}))
	testingT.Cleanup(server.Close)
	items, listError := New(server.URL, "t", "", server.Client()).ListAll(context.Background(), "/projects/p/deploys", url.Values{"state": {"x"}})
	if listError != nil || len(items) != 3 {
		testingT.Fatalf("3 件のはず: %d %v", len(items), listError)
	}
	var third map[string]int
	_ = json.Unmarshal(items[2], &third)
	if third["id"] != 3 || len(queries) != 3 || queries[0].Get("limit") != "100" || queries[0].Get("state") != "x" || queries[1].Get("cursor") != "c1" {
		testingT.Fatalf("クエリが違う: %v", queries)
	}
}
