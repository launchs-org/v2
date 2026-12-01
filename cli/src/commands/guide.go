package commands

import (
	"fmt"

	"launchs/cli/src/cli"
	"launchs/cli/src/guide"
)

// guideCommands は、ガイド(guide)のコマンドを返す。
//
// 戻り値:
//   - コマンドの一覧。
func guideCommands() []*cli.Command {
	// ガイドを、話題ごとに出す。
	return []*cli.Command{{
		Path: []string{"guide"}, Summary: "AI と人のための使い方のガイドを表示する(AI は、最初にこれを読む)", Usage: "[agent|workflows|api|troubleshooting|all]",
		Description: "話題を省くと、基本(agent)と、話題の一覧を出します。all は、全てをつなげて出します。--json では、{topic, content}(all は topics の配列)を出します。",
		Examples:    []string{"launchs guide", "launchs guide workflows", "launchs guide all"},
		Run: func(ctx *cli.Context) error {
			// 話題を決める(省略は agent)。
			if argsError := requireArgs(ctx, 0, 1); argsError != nil {
				return argsError
			}
			name := "agent"
			if len(ctx.Args) == 1 {
				name = ctx.Args[0]
			}
			// all は、全ての話題を出す。
			if name == "all" {
				var topics []guide.Topic
				for _, summary := range guide.Topics() {
					topic, getError := guide.Get(summary.Name)
					if getError != nil {
						return cli.Failf(cli.ExitFailure, "guide", "%v", getError)
					}
					topics = append(topics, topic)
				}
				return ctx.Result(object{"topics": topics}, func() error {
					for _, topic := range topics {
						_, _ = fmt.Fprintf(ctx.Env.Stdout, "%s\n\n", topic.Content)
					}
					return nil
				})
			}
			topic, getError := guide.Get(name)
			if getError != nil {
				return cli.Usagef("%v", getError)
			}
			return ctx.Result(object{"topic": topic.Name, "title": topic.Title, "content": topic.Content, "topics": guide.Topics()}, func() error {
				_, _ = fmt.Fprintln(ctx.Env.Stdout, topic.Content)
				_, _ = fmt.Fprintln(ctx.Env.Stdout, "\n---\n他の話題: `launchs guide <名前>`")
				for _, summary := range guide.Topics() {
					_, _ = fmt.Fprintf(ctx.Env.Stdout, "  %-16s %s\n", summary.Name, summary.Title)
				}
				return nil
			})
		},
	}}
}
