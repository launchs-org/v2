package cli

import (
	"reflect"
	"strings"
	"testing"
	"time"
)

// testFlags は、試験用のオプションの定義。
var testFlags = []Flag{
	{Name: "image", Short: "i", Kind: FlagString},
	{Name: "apply", Kind: FlagBool},
	{Name: "count", Kind: FlagInt},
	{Name: "wait-timeout", Kind: FlagDuration, Default: "10m"},
	{Name: "port", Kind: FlagString, Repeatable: true},
	{Name: "spec", Kind: FlagString, Default: "small"},
}

// TestParseFlags は、オプションと位置引数の、いろいろな書き方を確認する。
func TestParseFlags(testingT *testing.T) {
	// 表のとおりに、読む。
	cases := []struct {
		name        string
		tokens      []string
		positionals []string
		check       func(*Flags) bool
	}{
		{"位置引数だけ", []string{"a", "b"}, []string{"a", "b"}, func(flags *Flags) bool { return flags.String("spec") == "small" }},
		{"--name 値", []string{"--image", "nginx", "id"}, []string{"id"}, func(flags *Flags) bool { return flags.String("image") == "nginx" }},
		{"--name=値", []string{"--image=nginx:1"}, nil, func(flags *Flags) bool { return flags.String("image") == "nginx:1" }},
		{"短い名前", []string{"-i", "nginx"}, nil, func(flags *Flags) bool { return flags.String("image") == "nginx" }},
		{"位置引数のあとのオプション", []string{"id", "--apply"}, []string{"id"}, func(flags *Flags) bool { return flags.Bool("apply") }},
		{"真偽を false にする", []string{"--apply=false"}, nil, func(flags *Flags) bool { return !flags.Bool("apply") && flags.Has("apply") }},
		{"整数", []string{"--count", "3"}, nil, func(flags *Flags) bool { return flags.Int("count") == 3 }},
		{"時間(既定値も)", []string{}, nil, func(flags *Flags) bool { return flags.Duration("wait-timeout") == 10*time.Minute }},
		{"繰り返し", []string{"--port", "a=1", "--port", "b=2"}, nil, func(flags *Flags) bool { return reflect.DeepEqual(flags.Strings("port"), []string{"a=1", "b=2"}) }},
		{"-- のあとは全て位置引数", []string{"id", "--", "--apply", "-x"}, []string{"id", "--apply", "-x"}, func(flags *Flags) bool { return !flags.Has("apply") }},
		{"「-」は位置引数", []string{"-"}, []string{"-"}, func(flags *Flags) bool { return true }},
		{"値の中の = は、そのまま", []string{"--image=a=b"}, nil, func(flags *Flags) bool { return flags.String("image") == "a=b" }},
	}
	for _, testCase := range cases {
		flags, positionals, parseError := ParseFlags(testCase.tokens, testFlags)
		if parseError != nil {
			testingT.Errorf("%s: エラーになってはいけない: %v", testCase.name, parseError)
			continue
		}
		if !reflect.DeepEqual(positionals, testCase.positionals) || !testCase.check(flags) {
			testingT.Errorf("%s: 結果が違う: positionals=%v", testCase.name, positionals)
		}
	}
}

// TestParseFlagsErrors は、使い方の間違いが、ExitUsage のエラーになることを確認する。
func TestParseFlagsErrors(testingT *testing.T) {
	// 間違った書き方を、いくつか渡す。
	for name, tokens := range map[string][]string{
		"知らないオプション": {"--nope"},
		"値が無い":      {"--image"},
		"整数でない":     {"--count", "abc"},
		"時間でない":     {"--wait-timeout", "soon"},
		"真偽でない":     {"--apply=maybe"},
	} {
		_, _, parseError := ParseFlags(tokens, testFlags)
		var exitError *ExitError
		if parseError == nil || !asExit(parseError, &exitError) || exitError.Code != ExitUsage {
			testingT.Errorf("%s: ExitUsage のはず: %v", name, parseError)
		}
	}
	// 知らないオプションのメッセージには、そのオプションの名前が入る。
	if _, _, parseError := ParseFlags([]string{"--nope"}, testFlags); parseError == nil || !strings.Contains(parseError.Error(), "--nope") {
		testingT.Errorf("メッセージに名前が入るはず: %v", parseError)
	}
}

// asExit は、エラーを ExitError として取り出す(試験用の補助)。
func asExit(err error, target **ExitError) bool {
	// ClassifyError は、ExitError ならそのまま返す。
	classified := ClassifyError(err)
	*target = classified
	return classified.Kind == "usage"
}
