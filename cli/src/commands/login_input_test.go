package commands

import (
	"strings"
	"testing"
)

// TestNormalizeBaseURL は、接続先の入力が、決まった形にそろうこと、危ない入力が断られることを確かめる。
func TestNormalizeBaseURL(testing *testing.T) {
	accepted := map[string]string{
		"https://www.shconn.org":                  "https://www.shconn.org",
		"https://www.shconn.org/":                 "https://www.shconn.org",
		"  https://www.shconn.org  ":              "https://www.shconn.org",
		"www.shconn.org":                          "https://www.shconn.org",
		"https://www.shconn.org/auth/login?x=1#y": "https://www.shconn.org",
		"https://launchs.example.com:8443/":       "https://launchs.example.com:8443",
		"http://localhost:8080":                   "http://localhost:8080",
		"http://127.0.0.1:18443/":                 "http://127.0.0.1:18443",
		"localhost:3000":                          "https://localhost:3000",
	}
	for input, want := range accepted {
		got, normalizeError := normalizeBaseURL(input)
		if normalizeError != nil || got != want {
			testing.Errorf("%q → %q のはず: %q %v", input, want, got, normalizeError)
		}
	}
	// 断る入力: 空、ホスト無し、別のスキーム、認証情報つき、手元以外の http。
	for _, input := range []string{"", "   ", "https://", "ftp://example.com", "https://user:pass@www.shconn.org", "https://user@www.shconn.org", "http://www.shconn.org", "http://10.0.0.5:8080", "javascript:alert(1)"} {
		if got, normalizeError := normalizeBaseURL(input); normalizeError == nil {
			testing.Errorf("%q は断るはず: %q", input, got)
		}
	}
}

// TestReadTokenFromStdin は、標準入力のトークンの、前後の空白が除かれることと、長さの上限を確かめる。
func TestReadTokenFromStdin(testing *testing.T) {
	// 改行つきでも、トークンだけが取れる。
	got, readError := readTokenFromStdin(strings.NewReader("  lkt_abc.def  \n"))
	if readError != nil || got != "lkt_abc.def" {
		testing.Errorf("トークンだけのはず: %q %v", got, readError)
	}
	// 上限を超えるものは断る。
	if _, readError := readTokenFromStdin(strings.NewReader(strings.Repeat("a", maxTokenBytes+1))); readError == nil {
		testing.Errorf("長すぎる入力は断るはず")
	}
}
