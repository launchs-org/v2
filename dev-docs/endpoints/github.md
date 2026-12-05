[← エンドポイント一覧](README.md)

## GitHub からのビルド (/github)

利用者の許可(OAuth App。scope `public_repo workflow`)で、public リポジトリに、ビルドして ghcr.io に push する workflow(`.github/workflows/launchs.yml`)を差し込む。共通ルールは [common.md](common.md)。実際の URL は `/api/v1/github…`。

- **ログインした利用者だけ**(API トークンは 403)。
- 設定: `GITHUB_OAUTH_CLIENT_ID`、`GITHUB_OAUTH_CLIENT_SECRET`、`EXPORT_CREDENTIAL_KEY`(token の暗号化)。戻り先は `GITHUB_OAUTH_REDIRECT_URL` か `https://<LAUNCHS_HOST>/api/v1/github/callback`。欠けていると、機能は無効(操作は 503)。
- イメージ名は `ghcr.io/<所有者>/<名前>/<リポジトリの ID>:<コミット>`。
- 自動デプロイは、まだ無い。

| Method | Path | 内容 | 応答 |
|---|---|---|---|
| GET | /github | 状態 | `{available, connected, login}` |
| POST | /github/authorize | 許可の画面の URL。照合の Cookie を付ける | `{url}` |
| GET | /github/callback | 戻り先(認証ヘッダーなし)。state の署名と Cookie を確かめる | 302 `/?github=connected\|denied\|error` |
| DELETE | /github | 解除(GitHub 側の許可も取り消す) | `{}` |
| GET | /github/repositories | public リポジトリ(最大 100 件) | `{repositories:[{fullName}]}` |
| GET | /github/source?repository= | 構成 | `{image, folders:[{path,kinds}], dockerfiles}` |
| POST | /github/workflow | `{repository, method: dockerfile\|railpack, context, dockerfile}` を差し込む。launchs が作っていない同名のファイルがあれば 409 | `{commit}` |
| GET | /github/builds?repository= | 直近 5 件と、最新の工程 | `{image, runs, steps, pullable}` |
