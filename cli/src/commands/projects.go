package commands

import (
	"fmt"
	"net/http"
	"net/url"

	"launchs/cli/src/cli"
	"launchs/cli/src/config"
)

// projectArgument は、プロジェクトの指定(位置引数か、--project)を、ID にする。
//
// 引数:
//   - ctx: コマンドの文脈。
//
// 戻り値:
//   - プロジェクトの ID。
func projectArgument(ctx *cli.Context) (string, error) {
	// 位置引数があれば、それを使う。無ければ、--project などから。
	if len(ctx.Args) > 0 {
		return resolveProject(ctx, ctx.Args[0])
	}
	return projectID(ctx)
}

// projectCommands は、プロジェクトに関するコマンドを返す。
//
// 戻り値:
//   - コマンドの一覧。
func projectCommands() []*cli.Command {
	// プロジェクトの操作を、並べる。
	return []*cli.Command{
		{Path: []string{"projects", "ls"}, Summary: "プロジェクトの一覧", Run: listRun(func(*cli.Context) (string, error) { return "/projects", nil },
			[]string{"projectId", "name", "status"}, []string{"ID", "名前", "状態"}), Examples: []string{"launchs projects ls --json"}},
		{Path: []string{"projects", "get"}, Summary: "プロジェクトを 1 つ取得する", Usage: "[<プロジェクトの名前か ID>]", Run: func(ctx *cli.Context) error {
			// 指定のプロジェクトを取る。
			identifier, resolveError := projectArgument(ctx)
			if resolveError != nil {
				return resolveError
			}
			raw, fetchError := fetch(ctx, http.MethodGet, "/projects/"+url.PathEscape(identifier), nil, nil)
			if fetchError != nil {
				return fetchError
			}
			return ctx.PrintJSON(raw)
		}},
		{Path: []string{"projects", "create"}, Summary: "プロジェクトを作る", Usage: "<名前>", Mutates: true,
			Description: "名前は、英数字とハイフン、1〜64 文字。同じ人の中で、重複できません(409)。プロジェクトは、k8s の namespace に対応し、ネットワークが隔離されます。",
			Examples:    []string{"launchs projects create my-app --json"}, Run: func(ctx *cli.Context) error {
				// 名前を指定して作る。
				if argsError := requireArgs(ctx, 1, 1); argsError != nil {
					return argsError
				}
				raw, fetchError := fetch(ctx, http.MethodPost, "/projects", nil, object{"name": ctx.Args[0]})
				if fetchError != nil {
					return fetchError
				}
				return ctx.Result(raw, func() error {
					_, _ = fmt.Fprintf(ctx.Env.Stdout, "作りました: %s\n", string(raw))
					return nil
				})
			}},
		{Path: []string{"projects", "rename"}, Summary: "プロジェクトの名前を変える", Usage: "<プロジェクト> <新しい名前>", Mutates: true, Run: func(ctx *cli.Context) error {
			// 名前を変える。
			if argsError := requireArgs(ctx, 2, 2); argsError != nil {
				return argsError
			}
			identifier, resolveError := resolveProject(ctx, ctx.Args[0])
			if resolveError != nil {
				return resolveError
			}
			raw, fetchError := fetch(ctx, http.MethodPatch, "/projects/"+url.PathEscape(identifier), nil, object{"name": ctx.Args[1]})
			if fetchError != nil {
				return fetchError
			}
			return ctx.PrintJSON(raw)
		}},
		{Path: []string{"projects", "rm"}, Summary: "プロジェクトを削除する(中の deploy、Ingress、ボリュームも、データごと消える)", Usage: "<プロジェクト> --yes", Mutates: true, Destructive: true,
			Description: "削除は非同期です(deleting のあと、消えます)。元に戻せません。AI は、実行の前に、必ず、利用者に確認してください。",
			Run: func(ctx *cli.Context) error {
				// 確認してから、削除を受け付けてもらう。
				if argsError := requireArgs(ctx, 1, 1); argsError != nil {
					return argsError
				}
				if confirmError := ctx.Confirm(fmt.Sprintf("プロジェクト「%s」と、中の全てのもの(データを含む)を削除します", ctx.Args[0])); confirmError != nil {
					return confirmError
				}
				identifier, resolveError := resolveProject(ctx, ctx.Args[0])
				if resolveError != nil {
					return resolveError
				}
				if _, fetchError := fetch(ctx, http.MethodDelete, "/projects/"+url.PathEscape(identifier), nil, nil); fetchError != nil {
					return fetchError
				}
				return ctx.Result(object{"projectId": identifier, "deleting": true}, func() error {
					_, _ = fmt.Fprintf(ctx.Env.Stdout, "削除を受け付けました: %s\n", identifier)
					return nil
				})
			}},
		{Path: []string{"projects", "use"}, Summary: "既定のプロジェクトを決める(以後、--project を省ける)", Usage: "<プロジェクトの名前か ID>", Run: func(ctx *cli.Context) error {
			// プロジェクトが存在することを確かめて、設定に保存する。
			if argsError := requireArgs(ctx, 1, 1); argsError != nil {
				return argsError
			}
			identifier, resolveError := resolveProject(ctx, ctx.Args[0])
			if resolveError != nil {
				return resolveError
			}
			if _, fetchError := fetch(ctx, http.MethodGet, "/projects/"+url.PathEscape(identifier), nil, nil); fetchError != nil {
				return fetchError
			}
			file, configError := ctx.Config()
			if configError != nil {
				return configError
			}
			file.DefaultProject = ctx.Args[0]
			if saveError := config.Save(ctx.ConfigPath(), file); saveError != nil {
				return cli.Failf(cli.ExitFailure, "config", "%v", saveError)
			}
			return ctx.Result(object{"defaultProject": ctx.Args[0], "projectId": identifier}, func() error {
				_, _ = fmt.Fprintf(ctx.Env.Stdout, "既定のプロジェクトを「%s」にしました\n", ctx.Args[0])
				return nil
			})
		}},
		{Path: []string{"projects", "events"}, Summary: "プロジェクトのイベント(k8s の出来事。起動しない原因の手がかり)", Usage: "[<プロジェクト>]", Run: func(ctx *cli.Context) error {
			// イベントを全部取る。
			identifier, resolveError := projectArgument(ctx)
			if resolveError != nil {
				return resolveError
			}
			apiClient, clientError := ctx.Client()
			if clientError != nil {
				return clientError
			}
			items, listError := apiClient.ListAll(ctx.Context, "/projects/"+url.PathEscape(identifier)+"/events", nil)
			if listError != nil {
				return listError
			}
			return ctx.PrintJSON(items)
		}},
		{Path: []string{"projects", "tasks"}, Summary: "プロジェクトのタスク(操作の履歴。失敗の理由が分かる)", Usage: "[<プロジェクト>] [--task <タスクの ID>]",
			Flags: []cli.Flag{{Name: "task", Kind: cli.FlagString, Description: "タスクの ID を指定すると、その詳細を出す"}},
			Run: func(ctx *cli.Context) error {
				// 詳細か、一覧。
				identifier, resolveError := projectArgument(ctx)
				if resolveError != nil {
					return resolveError
				}
				base := "/projects/" + url.PathEscape(identifier) + "/tasks"
				if taskID := ctx.Flags.String("task"); taskID != "" {
					raw, fetchError := fetch(ctx, http.MethodGet, base+"/"+url.PathEscape(taskID), nil, nil)
					if fetchError != nil {
						return fetchError
					}
					return ctx.PrintJSON(raw)
				}
				apiClient, clientError := ctx.Client()
				if clientError != nil {
					return clientError
				}
				items, listError := apiClient.ListAll(ctx.Context, base, nil)
				if listError != nil {
					return listError
				}
				return ctx.PrintJSON(items)
			}},
	}
}
