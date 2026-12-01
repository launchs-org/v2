package cli

import (
	"strconv"
	"strings"
	"time"
)

// FlagKind は、オプションの値の種類。
type FlagKind string

const (
	// FlagString は、文字列の値を取るオプション(--name 値)。
	FlagString FlagKind = "string"

	// FlagBool は、値を取らないオプション(--yes)。
	FlagBool FlagKind = "bool"

	// FlagInt は、整数の値を取るオプション。
	FlagInt FlagKind = "int"

	// FlagDuration は、時間(30s、5m)の値を取るオプション。
	FlagDuration FlagKind = "duration"
)

// Flag は、コマンドのオプションの定義。
type Flag struct {
	// Name は、長い名前(--name の name)。
	Name string `json:"name"`

	// Short は、1 文字の短い名前(-n の n)。無ければ空。
	Short string `json:"short,omitempty"`

	// Kind は、値の種類。
	Kind FlagKind `json:"kind"`

	// Repeatable が true なら、何度でも指定できる(値は、順に集まる)。
	Repeatable bool `json:"repeatable,omitempty"`

	// Default は、省略したときの値(文字列で書く)。
	Default string `json:"default,omitempty"`

	// Description は、説明。
	Description string `json:"description"`
}

// Flags は、読み取ったオプションの値。
type Flags struct {
	values map[string][]string
	kinds  map[string]FlagKind
}

// newFlags は、空の Flags を作る。
//
// 戻り値:
//   - 作った Flags。
func newFlags() *Flags {
	// 空の入れ物を作る。
	return &Flags{values: map[string][]string{}, kinds: map[string]FlagKind{}}
}

// Has は、そのオプションが指定されたかを返す。
//
// 引数:
//   - name: オプションの長い名前。
//
// 戻り値:
//   - 指定されていれば true。
func (flags *Flags) Has(name string) bool {
	// 値の入れ物に、項目があるかを返す。
	_, exists := flags.values[name]
	return exists
}

// String は、文字列のオプションの値を返す(繰り返しのときは、最後のもの)。
//
// 引数:
//   - name: オプションの長い名前。
//
// 戻り値:
//   - 値。指定されていなければ空。
func (flags *Flags) String(name string) string {
	// 最後の値を返す。
	values := flags.values[name]
	if len(values) == 0 {
		return ""
	}
	return values[len(values)-1]
}

// Strings は、繰り返し指定されたオプションの値を、全て返す。
//
// 引数:
//   - name: オプションの長い名前。
//
// 戻り値:
//   - 指定された順の値。
func (flags *Flags) Strings(name string) []string {
	// 入れ物の値を、そのまま返す。
	return flags.values[name]
}

// Bool は、真偽のオプションの値を返す。
//
// 引数:
//   - name: オプションの長い名前。
//
// 戻り値:
//   - 指定されていて、false でなければ true。
func (flags *Flags) Bool(name string) bool {
	// 値を、真偽として読む。
	value := strings.ToLower(flags.String(name))
	return value == "true" || value == "1"
}

// Int は、整数のオプションの値を返す。
//
// 引数:
//   - name: オプションの長い名前。
//
// 戻り値:
//   - 値。指定されていなければ 0。
func (flags *Flags) Int(name string) int {
	// 値は、読み取りのときに、検査済み。
	number, _ := strconv.Atoi(flags.String(name))
	return number
}

// Duration は、時間のオプションの値を返す。
//
// 引数:
//   - name: オプションの長い名前。
//
// 戻り値:
//   - 値。指定されていなければ 0。
func (flags *Flags) Duration(name string) time.Duration {
	// 値は、読み取りのときに、検査済み。
	duration, _ := time.ParseDuration(flags.String(name))
	return duration
}

// ParseFlags は、トークンの並びから、オプションと、位置引数を取り出す。
//
// 対応する書き方: `--name 値`、`--name=値`、`-n 値`、真偽は `--yes`(`--yes=false` も可)。`--` のあとは、全て位置引数。
// オプションと位置引数は、どの順で混ざってもよい。定義に無いオプションは、使い方の間違いにする。
//
// 引数:
//   - tokens: 読み取るトークン(コマンドの名前の部分は、除いてあること)。
//   - definitions: 使えるオプションの定義。
//
// 戻り値:
//   - 読み取ったオプション(定義の既定値を含む)。
//   - 位置引数。
//   - 使い方の間違いのエラー。
func ParseFlags(tokens []string, definitions []Flag) (*Flags, []string, error) {
	// 定義を、長い名前と短い名前で引けるようにする。
	byName := map[string]Flag{}
	byShort := map[string]Flag{}
	for _, definition := range definitions {
		byName[definition.Name] = definition
		if definition.Short != "" {
			byShort[definition.Short] = definition
		}
	}
	flags := newFlags()
	var positionals []string
	for index := 0; index < len(tokens); index++ {
		token := tokens[index]
		// 「--」のあとは、全て位置引数。
		if token == "--" {
			positionals = append(positionals, tokens[index+1:]...)
			break
		}
		// オプトでないものは、位置引数(「-」だけの標準入力の指定も、ここに入る)。
		if !strings.HasPrefix(token, "-") || token == "-" {
			positionals = append(positionals, token)
			continue
		}
		// 名前と、「=」で付いた値を分ける。
		name, inlineValue, hasInline := strings.Cut(strings.TrimLeft(token, "-"), "=")
		var definition Flag
		var found bool
		if strings.HasPrefix(token, "--") {
			definition, found = byName[name]
		} else {
			definition, found = byShort[name]
		}
		if !found {
			return nil, nil, Usagef("知らないオプションです: %s(使えるものは、--help で見られます)", token)
		}
		// 値を決める。真偽は、値が無ければ true。それ以外は、「=」の値か、次のトークン。
		var value string
		switch {
		case hasInline:
			value = inlineValue
		case definition.Kind == FlagBool:
			value = "true"
		default:
			if index+1 >= len(tokens) {
				return nil, nil, Usagef("オプション --%s には、値が要ります", definition.Name)
			}
			index++
			value = tokens[index]
		}
		// 値の形を確かめる。
		if validateError := validateFlagValue(definition, value); validateError != nil {
			return nil, nil, validateError
		}
		// 繰り返せないオプションの 2 回目は、上書きする。
		if definition.Repeatable {
			flags.values[definition.Name] = append(flags.values[definition.Name], value)
		} else {
			flags.values[definition.Name] = []string{value}
		}
		flags.kinds[definition.Name] = definition.Kind
	}
	// 指定されなかったオプションに、既定値を入れる(値のあるものだけ)。
	for _, definition := range definitions {
		if _, exists := flags.values[definition.Name]; !exists && definition.Default != "" {
			flags.values[definition.Name] = []string{definition.Default}
		}
	}
	return flags, positionals, nil
}

// validateFlagValue は、オプションの値が、種類に合う形かを確かめる。
//
// 引数:
//   - definition: オプションの定義。
//   - value: 指定された値。
//
// 戻り値:
//   - 形が合わないときの、使い方の間違いのエラー。
func validateFlagValue(definition Flag, value string) error {
	// 種類ごとに、読めるかを確かめる。
	switch definition.Kind {
	case FlagInt:
		if _, parseError := strconv.Atoi(value); parseError != nil {
			return Usagef("オプション --%s は、整数で指定してください(指定された値: %s)", definition.Name, value)
		}
	case FlagDuration:
		if _, parseError := time.ParseDuration(value); parseError != nil {
			return Usagef("オプション --%s は、時間(例: 30s、5m)で指定してください(指定された値: %s)", definition.Name, value)
		}
	case FlagBool:
		lowered := strings.ToLower(value)
		if lowered != "true" && lowered != "false" && lowered != "1" && lowered != "0" {
			return Usagef("オプション --%s は、true か false で指定してください(指定された値: %s)", definition.Name, value)
		}
	}
	return nil
}
