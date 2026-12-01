package commands

import (
	"fmt"
	"net/http"
	"net/url"

	"launchs/cli/src/cli"
)

// volumePath は、ボリュームの API のパスを作る。
//
// 引数:
//   - projectID: プロジェクトの ID。
//   - volumeID: ボリュームの ID(空なら、一覧のパス)。
//
// 戻り値:
//   - API のパス。
func volumePath(projectID string, volumeID string) string {
	// 一覧か、1 つかで、組み立てる。
	base := "/projects/" + url.PathEscape(projectID) + "/volumes"
	if volumeID == "" {
		return base
	}
	return base + "/" + url.PathEscape(volumeID)
}

// storageCommands は、ボリュームに関するコマンドを返す。
//
// 戻り値:
//   - コマンドの一覧。
func storageCommands() []*cli.Command {
	// 一覧、作成、削除。マウントは、汎用の api で行う。
	return []*cli.Command{
		{Path: []string{"volumes", "ls"}, Summary: "ボリューム(消えないデータの置き場所)の一覧", Usage: "[--project <プロジェクト>]",
			Run: listRun(func(ctx *cli.Context) (string, error) {
				identifier, resolveError := projectID(ctx)
				if resolveError != nil {
					return "", resolveError
				}
				return volumePath(identifier, ""), nil
			}, []string{"volumeId", "name", "status", "sizeMB"}, []string{"ID", "名前", "状態", "大きさ(MB)"})},
		{Path: []string{"volumes", "create"}, Summary: "ボリュームを作る", Usage: "<名前> --size-mb <MB> [--project <プロジェクト>]", Mutates: true,
			Description: "ボリュームは、最初にマウントを反映するときに、実際に作られます(マウントは `launchs api PUT /deploy/<ID>/mounts` と `launchs deploys apply <ID> --what mounts`)。大きさの上限は、サーバーの設定とクォータで決まります。",
			Flags:       []cli.Flag{{Name: "size-mb", Kind: cli.FlagInt, Description: "大きさ(MB。必須)"}},
			Run: func(ctx *cli.Context) error {
				// 名前と大きさを確かめて、作る。
				if argsError := requireArgs(ctx, 1, 1); argsError != nil {
					return argsError
				}
				if ctx.Flags.Int("size-mb") <= 0 {
					return cli.Usagef("--size-mb に、大きさ(MB)を指定してください")
				}
				identifier, resolveError := projectID(ctx)
				if resolveError != nil {
					return resolveError
				}
				raw, fetchError := fetch(ctx, http.MethodPost, volumePath(identifier, ""), nil, object{"name": ctx.Args[0], "sizeMB": ctx.Flags.Int("size-mb")})
				if fetchError != nil {
					return fetchError
				}
				return ctx.PrintJSON(raw)
			}},
		{Path: []string{"volumes", "rm"}, Summary: "ボリュームを削除する(中のデータも消える)", Usage: "<ボリュームの ID> --yes", Mutates: true, Destructive: true,
			Description: "データは、元に戻せません。AI は、実行の前に、必ず、利用者に確認してください。マウントされているボリュームは、先に外します。",
			Run: func(ctx *cli.Context) error {
				// 確認してから、削除する。
				if argsError := requireArgs(ctx, 1, 1); argsError != nil {
					return argsError
				}
				if confirmError := ctx.Confirm(fmt.Sprintf("ボリューム %s と、中のデータを削除します", ctx.Args[0])); confirmError != nil {
					return confirmError
				}
				identifier, resolveError := projectID(ctx)
				if resolveError != nil {
					return resolveError
				}
				if _, fetchError := fetch(ctx, http.MethodDelete, volumePath(identifier, ctx.Args[0]), nil, nil); fetchError != nil {
					return fetchError
				}
				return ctx.Result(object{"volumeId": ctx.Args[0], "deleting": true}, nil)
			}},
	}
}
