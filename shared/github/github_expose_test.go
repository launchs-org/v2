package github

import "testing"

// TestExposedPort は、最後の TCP の EXPOSE を使い、UDP と変数は無視することを確かめる。
func TestExposedPort(testingContext *testing.T) {
	// Dockerfile の内容と、期待するポート。
	cases := map[string]int{
		"FROM a\nEXPOSE 8080":                         8080,
		"FROM a AS build\nEXPOSE 3000\nexpose 80/tcp": 80,
		"EXPOSE 53/udp":                               0,
		"EXPOSE $PORT":                                0,
		"FROM a":                                      0,
	}
	for dockerfile, expected := range cases {
		if actual := ExposedPort(dockerfile); actual != expected {
			testingContext.Errorf("%q: 期待 %d、実際 %d", dockerfile, expected, actual)
		}
	}
}
