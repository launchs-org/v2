package dotenv

import (
	"reflect"
	"strings"
	"testing"
)

// TestParse は、いろいろな書き方の .env を、画面(frontend/lib/dotenv.ts)と同じように読めることを確認する。
func TestParse(testingT *testing.T) {
	// コメント、export、引用符、複数行、重複、不正な行を含む文章。
	text := strings.Join([]string{
		"# コメント", "", "A=1", "export B = two words  # 行末", `C="line1\nline2 # 残る"`, `D='raw \n 残る'`,
		`E="複数行`, `二行目"`, "F=", "bad line", "1X=no", "A=override", `G="閉じない`,
	}, "\r\n")
	result := Parse(text)
	// 読み取れた組。
	want := []Pair{{"A", "override"}, {"B", "two words"}, {"C", "line1\nline2 # 残る"}, {"D", `raw \n 残る`}, {"E", "複数行\n二行目"}, {"F", ""}}
	if !reflect.DeepEqual(result.Pairs, want) {
		testingT.Fatalf("組が違う: %#v", result.Pairs)
	}
	// 読めなかった行と、重複の数。
	if len(result.Problems) != 3 || !strings.Contains(result.Problems[0], "10 行目") || !strings.Contains(result.Problems[1], "11 行目") || !strings.Contains(result.Problems[2], "13 行目") {
		testingT.Fatalf("問題の報告が違う: %v", result.Problems)
	}
	if result.Duplicates != 1 {
		testingT.Fatalf("重複は 1 件のはず: %d", result.Duplicates)
	}
}

// TestParseBOMAndEmpty は、先頭の BOM を無視することと、空の文章が何も返さないことを確認する。
func TestParseBOMAndEmpty(testingT *testing.T) {
	// BOM つきでも、最初の行が読める。
	if result := Parse("\xef\xbb\xbfKEY=value\n"); len(result.Pairs) != 1 || result.Pairs[0].Key != "KEY" {
		testingT.Fatalf("BOM を無視して読めるはず: %#v", result)
	}
	// 空の文章は、何も返さない。
	if result := Parse(""); len(result.Pairs) != 0 || len(result.Problems) != 0 {
		testingT.Fatalf("空は、何も返さないはず: %#v", result)
	}
}
