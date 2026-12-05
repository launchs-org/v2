[← エンドポイント一覧](README.md)

## GitHub からのデプロイ (/github)

利用者の許可(OAuth App。scope `public_repo workflow`)で、public リポジトリに、ビルドして ghcr.io に push する workflow(`.github/workflows/launchs.yml`)を差し込み、ビルドを待って、起動して、公開する。共通ルールは [common.md](common.md)。実際の URL は `/api/v1/github…`。

- **別のコンテナ `github/` が受け持つ**(backend ではない)。API は複数で動き、見回りは、advisory lock(鍵 7100005)を取った 1 つだけが行う。
- **ログインした利用者だけ**(API トークンは使えない)。
- 設定: `GITHUB_OAUTH_CLIENT_ID`、`GITHUB_OAUTH_CLIENT_SECRET`、`EXPORT_CREDENTIAL_KEY`(token の暗号化)。戻り先は `GITHUB_OAUTH_REDIRECT_URL` か `https://<LAUNCHS_HOST>/api/v1/github/callback`。欠けていると、機能は無効(操作は 503)。
- イメージ名は `ghcr.io/<所有者>/<名前>/<リポジトリの ID>:<コミット>`。

### 接続とリポジトリ

| Method | Path | 内容 | 応答 |
|---|---|---|---|
| GET | /github | 状態 | `{available, connected, login}` |
| POST | /github/authorize | 許可の画面の URL。照合の Cookie を付ける | `{url}` |
| GET | /github/callback | 戻り先(認証ヘッダーなし)。state の署名と Cookie を確かめる | 302 `/?github=connected\|denied\|error` |
| DELETE | /github | 解除(GitHub 側の許可も取り消す) | `{}` |
| GET | /github/repositories?refresh= | public リポジトリ(最大 100 件)の控え | `{repositories:[{fullName}], loading, fetchedAt, error}` |
| GET | /github/source?repository=&refresh= | 構成の控え。`ports` は、Dockerfile の `EXPOSE` から読んだポート。一覧の控えに無いリポジトリは 404 | `{image, folders:[{path,kinds}], dockerfiles, ports:{<Dockerfile のパス>: ポート}, loading, fetchedAt, error}` |

**一覧と構成は、画面のリクエストでは GitHub を呼ばない**(`github_caches` を読むだけ)。読み取りは、見回り役(リーダー)がまとめて行う。

- 控えが無いか、5 分より古いときに開くと、読み直しを依頼する(古い内容は、そのまま返す)。`refresh=1` は、前の読み取りから 10 秒たっていれば依頼する。
- `loading` が true の間は、数秒おきに読み直す。`fetchedAt` が null なら、まだ一度も読めていない。`error` は、直近の読み取りの失敗の理由。
- 接続(つなぎ直し)すると、控えを捨てて一覧を依頼する。解除すると、控えも消える。
- 作成とやり直しは、書き込みがあるので、その場で GitHub を呼ぶ。

### アプリ

| Method | Path | 内容 | 応答 |
|---|---|---|---|
| POST | /github/apps | 作る(下の本文)。workflow を差し込み、ビルドを待ち始める | 201 アプリ |
| GET | /github/apps?projectId= | 一覧(`projectId` は省略可) | `{apps:[アプリ]}` |
| GET | /github/apps/:appId | 1 件 | アプリ |
| PATCH | /github/apps/:appId | `{autoUpdate}` | `{}` |
| POST | /github/apps/:appId/retry | **ビルドの失敗のときだけ**。workflow を入れ直す(それ以外は 409) | アプリ |
| DELETE | /github/apps/:appId | 結び付けの解除。deploy などと、リポジトリの workflow は残る | `{}` |

作成の本文:

```json
{"projectId": "prj-…", "repository": "owner/name", "method": "dockerfile", "context": ".", "dockerfile": "Dockerfile", "spec": "small", "port": 8080, "autoUpdate": true}
```

- `method` は `dockerfile` か `railpack`(`railpack` は `dockerfile` が空)。`spec` は `small` / `medium` / `large`。`port` は、0 なら公開しない(deploy だけを作る)。`autoUpdate` は、省略すると true。
- クォータは、ビルドの前に確かめる(超えるなら 409)。起動の直前にも、もう一度確かめる。
- 同じリポジトリのアプリは、利用者ごとに 1 つ(409)。失敗した記録は、作り直すと置き換わる。
- launchs が作っていない同名の workflow があれば 409(記録は残らない)。

アプリの応答:

```json
{"appId": "ghapp-…", "projectId": "prj-…", "repository": "owner/name", "status": "building", "failedStage": "", "message": "",
 "autoUpdate": true, "buildStatus": "running", "buildUrl": "https://github.com/…", "steps": [{"name": "build", "status": "in_progress", "conclusion": ""}],
 "deployId": "", "ingressId": "", "url": "", "commit": "", "spec": "small", "port": 8080, "createdAt": "…"}
```

`steps` の名前は `checkout` / `login` / `build` / `push`。`url` は、`live` で公開しているときだけ。

### 状態と見回り

| status | 内容 | 次 |
|---|---|---|
| building | ビルドを待っている | 成功し、認証なしでイメージを取得できれば deploying。失敗は failed(build) |
| deploying | deploy・service・ingress を作っている(テンプレートと同じ Workflow。`template_applies` の `template_id` は `github`) | live か failed(deploy) |
| live | 起動し終えた | `autoUpdate` なら、新しいコミットのビルドができるたびに、イメージを入れ替える(webhook と同じ処理) |
| failed | `failedStage` が build なら、直して push すると、自動で building に戻る | |

- ビルドが 5 分たっても始まらない、1 時間たっても終わらないときは、失敗にする。
- 自動の反映は、deploy に利用者の未反映の起動設定があるときは、待つ(`message` で知らせる)。
- deploy かプロジェクトが削除されたら、記録も消える。
