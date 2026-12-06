package server

import (
	"crypto/sha256"
	"os"
	"strings"

	"launchs/shared/github"
)

// loadGitHubConfig は、環境変数から、GitHub の OAuth App の設定を読む。戻り先が無ければ、LAUNCHS_HOST から作る。
//
// 戻り値:
//   - 読んだ設定。
func loadGitHubConfig() github.Config {
	// 明示した戻り先を優先する。
	redirectURL := os.Getenv("GITHUB_OAUTH_REDIRECT_URL")
	if redirectURL == "" {
		if host := strings.TrimSpace(os.Getenv("LAUNCHS_HOST")); host != "" {
			redirectURL = "https://" + host + "/api/v1/github/callback"
		}
	}
	return github.Config{ClientID: os.Getenv("GITHUB_OAUTH_CLIENT_ID"), ClientSecret: os.Getenv("GITHUB_OAUTH_CLIENT_SECRET"), RedirectURL: redirectURL}
}

// githubStateKey は、state の署名の鍵を、暗号化の鍵から作る(用途ごとに別の値にする)。
//
// 引数:
//   - credentialKey: 暗号化の鍵の文字列。
//
// 戻り値:
//   - 署名の鍵。
func githubStateKey(credentialKey string) []byte {
	// 用途の名前を付けて、ハッシュにする。
	sum := sha256.Sum256([]byte("launchs-github-oauth-state:" + credentialKey))
	return sum[:]
}
