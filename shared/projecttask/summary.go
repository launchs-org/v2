package projecttask

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"
)

const (
	// MaxSummaryRunes は、保存する入力と結果の要約の、最大の文字数。
	MaxSummaryRunes = 300

	// maxValueRunes は、要約の中の、1 つの値の最大の文字数。
	maxValueRunes = 60
)

// sensitiveKeyWords は、名前に含まれていたら、値を要約に出さない語(秘密や、長い中身を含みうる項目)。
var sensitiveKeyWords = []string{"env", "secret", "token", "password", "passwd", "credential", "content", "value", "key", "file", "data"}

// Summarize は、Activity の入力や結果を、画面に出せる 1 行の要約にする。
//
// 処理の流れ:
//  1. JSON にして、項目名 → 値の表として読み直す(表にならない値は、文字列として整える)。
//  2. 秘密や長い中身を含みうる名前(env、secret、token、content など)の項目は、出さない。
//  3. 文字列、数、真偽値は「名前=値」にし、配列は件数、入れ子の表は印だけにする。
//  4. 項目名の順に並べ、整えて(秘密を伏せ、長さを切って)返す。
//
// 引数:
//   - value: 入力か結果の値。
//
// 戻り値:
//   - 要約(MaxSummaryRunes 文字まで)。値が無ければ空。
func Summarize(value any) string {
	if value == nil {
		return ""
	}
	// JSON にして、読み直す。
	encoded, marshalError := json.Marshal(value)
	if marshalError != nil {
		return ""
	}
	var fields map[string]any
	if unmarshalError := json.Unmarshal(encoded, &fields); unmarshalError != nil {
		// 表にならない値(文字列や数)は、そのまま整える。
		return truncateRunes(Sanitize(string(encoded)), MaxSummaryRunes)
	}
	// 項目名の順に、要約を作る。
	names := make([]string, 0, len(fields))
	for name := range fields {
		names = append(names, name)
	}
	sort.Strings(names)
	parts := make([]string, 0, len(names))
	for _, name := range names {
		if isSensitiveKey(name) {
			continue
		}
		if part, shown := summarizeField(name, fields[name]); shown {
			parts = append(parts, part)
		}
	}
	return truncateRunes(Sanitize(strings.Join(parts, ", ")), MaxSummaryRunes)
}

// isSensitiveKey は、項目名が、要約に出さない語を含むかを返す。
//
// 引数:
//   - name: 項目名。
//
// 戻り値:
//   - 出さない項目なら true。
func isSensitiveKey(name string) bool {
	lowered := strings.ToLower(name)
	for _, word := range sensitiveKeyWords {
		if strings.Contains(lowered, word) {
			return true
		}
	}
	return false
}

// summarizeField は、1 つの項目を、「名前=値」の形にする。
//
// 引数:
//   - name: 項目名。
//   - value: JSON から読んだ値。
//
// 戻り値:
//   - 要約の 1 片と、出すか(値が空のものは出さない)。
func summarizeField(name string, value any) (string, bool) {
	switch typed := value.(type) {
	case nil:
		return "", false
	case string:
		if typed == "" {
			return "", false
		}
		return name + "=" + truncateRunes(typed, maxValueRunes), true
	case bool, float64:
		return fmt.Sprintf("%s=%v", name, typed), true
	case []any:
		if len(typed) == 0 {
			return "", false
		}
		return fmt.Sprintf("%s=[%d 件]", name, len(typed)), true
	default:
		return name + "={…}", true
	}
}

// truncateRunes は、文字列を、最大の文字数で切る(文字の途中で切らない)。
//
// 引数:
//   - text: 文字列。
//   - limit: 最大の文字数。
//
// 戻り値:
//   - 切った文字列(切ったときは、末尾に「…」)。
func truncateRunes(text string, limit int) string {
	if utf8.RuneCountInString(text) <= limit {
		return text
	}
	return string([]rune(text)[:limit]) + "…"
}

// LabelOf は、Activity の、画面に出す名前を返す。手順の定義に無ければ、Activity の名前をそのまま返す。
//
// 引数:
//   - workflowType: Workflow の型の名前。
//   - activity: Activity の名前。
//
// 戻り値:
//   - 画面に出す名前。
func LabelOf(workflowType string, activity string) string {
	for _, step := range StepsOf(workflowType) {
		if step.Activity == activity {
			return step.Label
		}
	}
	return activity
}
