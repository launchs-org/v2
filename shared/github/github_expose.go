package github

import (
	"context"
	"encoding/base64"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// FileContent は、指定のファイルの内容を返す。
//
// 引数:
//   - requestContext: 中断に使う。
//   - token: 利用者の access token。
//   - repository: 対象のリポジトリ。
//   - path: ファイルのパス(AnalyzeSource が返した、安全な文字だけのもの)。
//
// 戻り値:
//   - 内容。取得できなければエラー。
func (client *Client) FileContent(requestContext context.Context, token string, repository Repository, path string) (string, error) {
	// パスの部分ごとに、符号化する。
	parts := strings.Split(path, "/")
	for index := range parts {
		parts[index] = url.PathEscape(parts[index])
	}
	// 取得する。
	var result struct {
		Content string `json:"content"`
	}
	endpoint := "/repos/" + repository.FullName + "/contents/" + strings.Join(parts, "/")
	// ブランチの指定があれば、そのブランチの内容を読む。
	if repository.Branch != "" {
		endpoint += "?ref=" + url.QueryEscape(repository.Branch)
	}
	callError := client.call(requestContext, http.MethodGet, endpoint, token, nil, &result)
	if callError != nil {
		return "", callError
	}
	// GitHub は、改行を挟んだ base64 を返す。
	decoded, decodeError := base64.StdEncoding.DecodeString(strings.ReplaceAll(result.Content, "\n", ""))
	return string(decoded), decodeError
}

// ExposedPort は、Dockerfile の最後の EXPOSE の、最初の TCP のポートを返す。
//
// 引数:
//   - dockerfile: Dockerfile の内容。
//
// 戻り値:
//   - ポート番号。数字で書かれた EXPOSE が無ければ 0。
func ExposedPort(dockerfile string) int {
	// 後ろの段の指定を優先する。
	port := 0
	for _, line := range strings.Split(dockerfile, "\n") {
		// 「EXPOSE 8080」の形だけを見る。
		fields := strings.Fields(line)
		if len(fields) < 2 || !strings.EqualFold(fields[0], "EXPOSE") {
			continue
		}
		// 「8080/tcp」は番号にする。UDP と変数は、使わない。
		number, protocol, _ := strings.Cut(fields[1], "/")
		value, parseError := strconv.Atoi(number)
		if parseError != nil || value < 1 || value > 65535 || strings.EqualFold(protocol, "udp") {
			continue
		}
		port = value
	}
	return port
}
