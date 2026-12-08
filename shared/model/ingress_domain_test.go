package model

import (
	"strings"
	"testing"
)

// TestValidateSubdomain は、サブドメインとして、受け付ける形と、受け付けない形を確かめる。
func TestValidateSubdomain(testingT *testing.T) {
	// 受け付ける形。
	for _, valid := range []string{"myapp", "my-app", "app2", "abc", "a-b-c", strings.Repeat("a", 59)} {
		if validateError := ValidateSubdomain(valid); validateError != nil {
			testingT.Errorf("%q は受け付けるはず: %v", valid, validateError)
		}
	}
	// 受け付けない形。
	for name, invalid := range map[string]string{
		"空": "", "短い": "ab", "長い": strings.Repeat("a", 60), "ドット": "a.b.c", "大文字": "MyApp", "先頭のハイフン": "-app",
		"末尾のハイフン": "app-", "アンダースコア": "my_app", "ワイルドカード": "*app", "引用符": "a`b", "空白": "a b",
		"日本語": "あいう", "punycode": "xn--eckwd4c7c",
	} {
		if validateError := ValidateSubdomain(invalid); validateError == nil {
			testingT.Errorf("%s(%q)は拒否するはず", name, invalid)
		}
	}
}

// TestNormalizeHostname は、前後の空白、大文字、末尾のドットが整うことを確かめる。
func TestNormalizeHostname(testingT *testing.T) {
	if got := NormalizeHostname("  App.Example.COM. "); got != "app.example.com" {
		testingT.Errorf("整った形にならない: %q", got)
	}
}

// TestNewIngressDomainToken は、確認用の値が、毎回違い、決まった形であることを確かめる。
func TestNewIngressDomainToken(testingT *testing.T) {
	first, firstError := NewIngressDomainToken()
	second, secondError := NewIngressDomainToken()
	if firstError != nil || secondError != nil {
		testingT.Fatalf("作れるはず: %v %v", firstError, secondError)
	}
	if first == second || !strings.HasPrefix(first, "launchs-verify=") || len(first) != len("launchs-verify=")+32 {
		testingT.Errorf("形が正しくない、または重なった: %q %q", first, second)
	}
}

// TestValidateExternalHostname は、自分のドメイン(外部のドメイン)の形の検査を確かめる。
func TestValidateExternalHostname(testingT *testing.T) {
	// 通るもの。
	for _, valid := range []string{"example.com", "app.example.com", "a-b.example.co.jp", "xn--n8jok5ay5dzabd5bym9f0cm5685rrjetr6pdxa.jp"} {
		if validateError := ValidateExternalHostname(valid, "launchs.org"); validateError != nil {
			testingT.Errorf("%q は通るはず: %v", valid, validateError)
		}
	}
	// 通らないもの(ベースドメインの下、IP、ワイルドカード、ドット無し、記号、空、長すぎる名前、先頭と末尾のハイフン)。
	for _, invalid := range []string{"", "launchs.org", "app.launchs.org", "192.168.1.1", "*.example.com", "localhost", "a_b.example.com", "a`b.example.com", "-a.example.com", "a-.example.com", "a..example.com", strings.Repeat("a", 64) + ".com", strings.Repeat("a.", 130) + "com"} {
		if validateError := ValidateExternalHostname(invalid, "launchs.org"); validateError == nil {
			testingT.Errorf("%q は断るはず", invalid)
		}
	}
}

// TestIsExternalHostname は、ベースドメインの下かどうかの判定を確かめる。
func TestIsExternalHostname(testingT *testing.T) {
	if IsExternalHostname("myapp-run.launchs.org", "launchs.org") || !IsExternalHostname("app.example.com", "launchs.org") || !IsExternalHostname("notlaunchs.org", "launchs.org") {
		testingT.Error("ベースドメインの下だけが、内側のはず")
	}
}
