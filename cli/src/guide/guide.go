// Package guide は、AI(Claude など)と人のための、CLI の使い方のガイドを持つ(`launchs guide`)。
// 文章は、このフォルダの *.md(バイナリに埋め込む)。
package guide

import (
	"embed"
	"fmt"
	"sort"
	"strings"
)

//go:embed *.md
var files embed.FS

// Topic は、ガイドの 1 つの話題。
type Topic struct {
	// Name は、話題の名前(`launchs guide <名前>`)。
	Name string `json:"name"`

	// Title は、見出し。
	Title string `json:"title"`

	// Content は、本文(Markdown)。
	Content string `json:"content,omitempty"`
}

// topicTitles は、話題の名前と見出し(並びも、この順)。
var topicTitles = []Topic{
	{Name: "agent", Title: "AI エージェント向けの基本(最初に読む)"},
	{Name: "workflows", Title: "よくある作業の手順"},
	{Name: "api", Title: "API の早見表(launchs api で呼ぶ)"},
	{Name: "troubleshooting", Title: "うまくいかないとき"},
}

// Topics は、話題の一覧(本文なし)を返す。
//
// 戻り値:
//   - 話題の一覧。
func Topics() []Topic {
	// 見出しだけの一覧を、コピーして返す。
	return append([]Topic(nil), topicTitles...)
}

// Get は、話題の本文を返す。
//
// 引数:
//   - name: 話題の名前。
//
// 戻り値:
//   - 本文つきの話題。
//   - 無い話題なら、エラー(使える名前を含む)。
func Get(name string) (Topic, error) {
	// 名前に合う話題を探す。
	for _, topic := range topicTitles {
		if topic.Name == name {
			data, readError := files.ReadFile(name + ".md")
			if readError != nil {
				return Topic{}, fmt.Errorf("ガイドを読めませんでした: %w", readError)
			}
			topic.Content = string(data)
			return topic, nil
		}
	}
	names := make([]string, 0, len(topicTitles))
	for _, topic := range topicTitles {
		names = append(names, topic.Name)
	}
	sort.Strings(names)
	return Topic{}, fmt.Errorf("そのガイドはありません: %s(使えるもの: %s)", name, strings.Join(names, "、"))
}

// SkillFile は、AI のスキル(Claude Code の skills)として、置くファイル 1 つ。
type SkillFile struct {
	// Path は、スキルのフォルダの中での、相対パス(例: SKILL.md、references/agent.md)。
	Path string `json:"path"`

	// Content は、本文。
	Content string `json:"-"`
}

// SkillFiles は、スキルとして置くファイルの一覧を返す。
//
// SKILL.md(スキルの入口。名前と説明の frontmatter つき)と、references/ の下の、4 つのガイド(agent、workflows、api、troubleshooting)。
//
// 戻り値:
//   - ファイルの一覧。
//   - 読めなかったときのエラー。
func SkillFiles() ([]SkillFile, error) {
	// 入口を読む。
	entry, readError := files.ReadFile("SKILL.md")
	if readError != nil {
		return nil, fmt.Errorf("SKILL.md を読めませんでした: %w", readError)
	}
	result := []SkillFile{{Path: "SKILL.md", Content: string(entry)}}
	// 資料を、references の下に足す。
	for _, topic := range topicTitles {
		data, topicError := files.ReadFile(topic.Name + ".md")
		if topicError != nil {
			return nil, fmt.Errorf("ガイドを読めませんでした: %w", topicError)
		}
		result = append(result, SkillFile{Path: "references/" + topic.Name + ".md", Content: string(data)})
	}
	return result, nil
}
