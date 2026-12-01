// Package dotenv は、.env ファイルの文章を、キーと値の組にする。
// 書き方の対応は、画面(frontend/lib/dotenv.ts)と同じ。docs/env-file.md を見る。
package dotenv

import (
	"fmt"
	"regexp"
	"strings"
)

// keyPattern は、環境変数の名前として使える形(英字か _ で始まり、英数字と _ . - が続く)。
var keyPattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_.-]*$`)

// inlineCommentPattern は、引用符のない値の、行の途中のコメント(空白 + #)。
var inlineCommentPattern = regexp.MustCompile(`\s+#.*$`)

// Pair は、キーと値の 1 組。
type Pair struct {
	Key   string
	Value string
}

// Result は、読み取りの結果。
type Result struct {
	// Pairs は、読み取れた組(出てきた順。同じキーは、最後のものだけ)。
	Pairs []Pair

	// Problems は、読み取れなかった行の説明(「3 行目: …」の形)。
	Problems []string

	// Duplicates は、同じキーが 2 回以上あった数(後のものを使った)。
	Duplicates int
}

// Parse は、.env の文章を読み取る。
//
// 対応: `KEY=value`、`export KEY=value`、二重引用符(\n \r \t \" \\ を解釈)、一重引用符(そのまま)、
// 引用符の値の複数行、引用符のない値の行の途中のコメント、空行と # の行。
// 対応しない: `${VAR}` の展開、値のない `KEY` だけの行。
//
// 引数:
//   - text: .env の文章(改行は、LF でも CRLF でもよい)。
//
// 戻り値:
//   - 読み取りの結果。
func Parse(text string) Result {
	// 先頭の BOM を取り、改行をそろえて、行に分ける。
	text = strings.TrimPrefix(text, "\uFEFF")
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
	lines := strings.Split(text, "\n")
	var result Result
	position := map[string]int{}
	for index := 0; index < len(lines); index++ {
		lineNumber := index + 1
		trimmed := strings.TrimSpace(lines[index])
		// 空行と、コメントだけの行は、飛ばす。
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		// 行頭の「export 」は、外す。
		body := strings.TrimSpace(strings.TrimPrefix(trimmed, "export "))
		if strings.HasPrefix(trimmed, "export\t") {
			body = strings.TrimSpace(strings.TrimPrefix(trimmed, "export\t"))
		}
		equalAt := strings.Index(body, "=")
		if equalAt <= 0 {
			result.Problems = append(result.Problems, fmt.Sprintf("%d 行目: 「キー=値」の形ではありません", lineNumber))
			continue
		}
		key := strings.TrimSpace(body[:equalAt])
		if !keyPattern.MatchString(key) {
			result.Problems = append(result.Problems, fmt.Sprintf("%d 行目: キー「%s」は、英字か _ で始まり、英数字と _ . - だけにしてください", lineNumber, key))
			continue
		}
		// = の右側を、値として読む。
		rawValue := strings.TrimLeft(body[equalAt+1:], " \t")
		var value string
		if strings.HasPrefix(rawValue, `"`) || strings.HasPrefix(rawValue, "'") {
			// 引用符で囲まれた値: 閉じる引用符まで読む(閉じていなければ、次の行へ続ける)。
			quote := rawValue[:1]
			rest := rawValue[1:]
			closedAt := findClosingQuote(rest, quote)
			lastLine := index
			for closedAt < 0 && lastLine+1 < len(lines) {
				lastLine++
				rest += "\n" + lines[lastLine]
				closedAt = findClosingQuote(rest, quote)
			}
			if closedAt < 0 {
				result.Problems = append(result.Problems, fmt.Sprintf("%d 行目: 引用符が閉じていません", lineNumber))
				continue
			}
			value = rest[:closedAt]
			if quote == `"` {
				value = unescapeDoubleQuoted(value)
			}
			// 引用符が複数行にまたがったときは、読んだ分だけ、先へ進む。
			index = lastLine
		} else {
			// 引用符なし: 行の途中のコメントを捨てて、前後の空白を除く。
			value = strings.TrimSpace(inlineCommentPattern.ReplaceAllString(rawValue, ""))
		}
		// 同じキーが、すでにあれば、その場所を上書きする。
		if at, exists := position[key]; exists {
			result.Duplicates++
			result.Pairs[at].Value = value
			continue
		}
		position[key] = len(result.Pairs)
		result.Pairs = append(result.Pairs, Pair{Key: key, Value: value})
	}
	return result
}

// findClosingQuote は、引用符で囲まれた値の中で、閉じる引用符の位置を探す。
//
// 引数:
//   - text: 開く引用符の次から後ろの文章。
//   - quote: 引用符(" か ')。
//
// 戻り値:
//   - 閉じる引用符の位置。見つからなければ -1。二重引用符では、バックスラッシュ付きの引用符は、数えない。
func findClosingQuote(text string, quote string) int {
	// 先頭から、1 文字ずつ見る。
	for at := 0; at < len(text); at++ {
		if quote == `"` && text[at] == '\\' {
			at++
			continue
		}
		if text[at] == quote[0] {
			return at
		}
	}
	return -1
}

// unescapeDoubleQuoted は、二重引用符の中の、エスケープを解く(\n、\r、\t、\"、\\。それ以外は、そのまま)。
//
// 引数:
//   - text: 引用符の中の文章。
//
// 戻り値:
//   - 解いた文章。
func unescapeDoubleQuoted(text string) string {
	// 対応するエスケープだけを、置き換える。
	var builder strings.Builder
	for at := 0; at < len(text); at++ {
		if text[at] == '\\' && at+1 < len(text) {
			switch text[at+1] {
			case 'n':
				builder.WriteByte('\n')
				at++
				continue
			case 'r':
				builder.WriteByte('\r')
				at++
				continue
			case 't':
				builder.WriteByte('\t')
				at++
				continue
			case '"':
				builder.WriteByte('"')
				at++
				continue
			case '\\':
				builder.WriteByte('\\')
				at++
				continue
			}
		}
		builder.WriteByte(text[at])
	}
	return builder.String()
}
