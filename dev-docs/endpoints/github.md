[← エンドポイント一覧](README.md)

## GitHub からのデプロイ (/github)

利用者の許可(OAuth App。scope `public_repo workflow`)で、public リポジトリの選んだブランチに、ビルドして ghcr.io に push する workflow(`.github/workflows/launchs.yml`。環境変数 `LAUNCHS_INSTANCE_ID` を決めると、`<ID>-launchs.yml`)を差し込み、ビルドを待って、起動して、公開する。共通ルールは [common.md](common.md)。実際の URL は `/api/v1/github…`。

- **別のコンテナ `github/` が受け持つ**(backend ではない)。API は複数で動き、見回りは、advisory lock(鍵 7100005)を取った 1 つだけが行う。
- **ログインした利用者だけ**(API トークンは使えない)。ただし `/github/hooks/build` は、GitHub Actions の OIDC token で確かめる。
- 設定: `GITHUB_OAUTH_CLIENT_ID`、`GITHUB_OAUTH_CLIENT_SECRET`、`EXPORT_CREDENTIAL_KEY`(token の暗号化)。戻り先は `GITHUB_OAUTH_REDIRECT_URL` か `https://<LAUNCHS_HOST>/api/v1/github/callback`。欠けていると、機能は無効(操作は 503)。
- イメージ名は `ghcr.io/<所有者>/<名前>/<リポジトリの ID>:<コミット>`。

### 接続とリポジトリ

| Method | Path | 内容 | 応答 |
|---|---|---|---|
| GET | /github | 状態。`baseDomain` は、独自の名前の後ろ | `{available, connected, login, baseDomain, permissionsUrl}` |
| POST | /github/authorize | 許可の画面の URL(`prompt=select_account` で、アカウントを毎回選ばせる)。照合の Cookie を付ける | `{url}` |
| GET | /github/callback | 戻り先(認証ヘッダーなし)。state の署名と Cookie を確かめる | 302 `/?github=connected\|denied\|error` |
| DELETE | /github | 解除(GitHub 側の許可 = grant も取り消す。同じ GitHub アカウントでつないだ他の利用者の token も無効になる)。画面の「ログインし直す」は、これと `authorize` を続けて呼ぶ。「GitHub で許可を変える」は `permissionsUrl` を別のタブで開くだけ | `{}` |
| GET | /github/repositories?refresh= | 本人と、所属する organization の、書き込める public リポジトリ(最大 300 件。アーカイブは除く)の控え | `{repositories:[{fullName}], loading, fetchedAt, error}` |
| GET | /github/source?repository=&branch=&refresh= | 構成の控え。`branch` を省くと既定のブランチ。`ports` は、Dockerfile の `EXPOSE` から読んだポート。一覧の控えに無いリポジトリと、既定のブランチの控えの `branches` に無いブランチは 404 | `{image, branch, defaultBranch, branches, folders:[{path,kinds}], dockerfiles, ports:{<Dockerfile のパス>: ポート}, loading, fetchedAt, error}` |

**一覧と構成は、画面のリクエストでは GitHub を呼ばない**(`github_caches` を読むだけ)。読み取りは、見回り役(リーダー)がまとめて行う。

- 控えが無いか、5 分より古いときに開くと、読み直しを依頼する(古い内容は、そのまま返す)。`refresh=1` は、前の読み取りから 10 秒たっていれば依頼する。
- `loading` が true の間は、数秒おきに読み直す。`fetchedAt` が null なら、まだ一度も読めていない。`error` は、直近の読み取りの失敗の理由。
- 接続(つなぎ直し)すると、控えを捨てて一覧を依頼する。解除すると、控えも消える。
- 作成とやり直しは、書き込みがあるので、その場で GitHub を呼ぶ。
- ブランチごとの控えは、`github_caches.repository` が `<所有者>/<名前>@<ブランチ>`。ブランチの一覧は最大 300 件。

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
{"projectId": "prj-…", "repository": "owner/name", "branch": "main", "method": "dockerfile", "context": ".", "dockerfile": "Dockerfile", "spec": "small", "port": 8080, "autoUpdate": true}
```

- `branch` は、省略すると既定のブランチ。無ければ 404。workflow はそのブランチにコミットし(`branches` の指定もそのブランチ)、実行の確認もそのブランチだけを見る。`* ? [ ] ! +` や引用符などを含む名前は 400。
- `method` は `dockerfile` か `railpack`(`railpack` は `dockerfile` が空)。`spec` は `small` / `medium` / `large`。`port` は、0 なら公開しない(deploy だけを作る)。`autoUpdate` は、省略すると true。
- クォータは、作る部品の全体(データベースと保存先を含む)を、ビルドの前に確かめる(超えるなら 409)。起動の直前にも、もう一度確かめる。

任意の設定(どれも省略できる):

| 項目 | 内容 |
|---|---|
| `subdomain` | 独自の名前。公開 URL に `<名前>-run.<baseDomain>` を足す(`port` が必要。使われていれば 409)。起動し終えたときに、ingress の独自の名前として追加する。失敗しても公開は続け、`message` で知らせる。**外部の独自ドメインは、扱わない** |
| `database` | `postgres` / `mariadb` / `redis`。同梱のテンプレートで一緒に作り、接続先を `DATABASE_URL`(redis は `REDIS_URL`)でアプリに渡す(`env` に同じ名前があれば、そちら)。password は自動 |
| `databaseStorageMB` | データベースのボリュームの大きさ(省略はテンプレートの既定) |
| `mountPath`、`mountSizeMB` | 消えない保存先(ボリュームを作ってマウントする)。大きさは 1〜`VOLUME_MAX_SIZE_MB` |
| `env`、`command`、`args` | 起動設定(上限は deploy の起動設定と同じ) |

`env` などは、起動を始めるまで `github_apps.options` に持ち、始めたら消す。応答には含めない。
- 同じリポジトリのアプリは、利用者ごとに 1 つ(409)。失敗した記録は、作り直すと置き換わる。
- launchs が作っていない同名の workflow があれば 409(記録は残らない)。

アプリの応答:

```json
{"appId": "ghapp-…", "projectId": "prj-…", "repository": "owner/name", "branch": "main", "status": "building", "failedStage": "", "message": "",
 "autoUpdate": true, "buildStatus": "running", "buildUrl": "https://github.com/…", "steps": [{"name": "build", "status": "in_progress", "conclusion": ""}],
 "deployId": "", "ingressId": "", "url": "", "commit": "", "spec": "small", "port": 8080, "createdAt": "…"}
```

`steps` の名前は `checkout` / `login` / `build` / `push`。`url` は、`live` で公開しているときだけ。

### ビルドの知らせ(workflow から)

| Method | Path | 認証 | 応答 |
|---|---|---|---|
| POST | /github/hooks/build | `Authorization: Bearer <GitHub Actions の OIDC token>` | 202(本文なし)。認められなければ 401 |

- 差し込む workflow は、最後の `notify` の工程(`if: always()`、`continue-on-error: true`)で呼ぶ。`permissions` に `id-token: write` を足す。**利用者のリポジトリに秘密は置かない**し、追加の OAuth scope も要らない。
- 確かめる内容: RS256 の署名(`https://token.actions.githubusercontent.com/.well-known/jwks`)、発行者、宛先(`https://<LAUNCHS_HOST>`)、期限、`workflow_ref` が `.github/workflows/launchs.yml`。
- 本文は読まない。`repository_id` が同じアプリの `notified_at` を書くだけ。状態の確認と入れ替えは、見回り役が行う(書き手は 1 つのまま)。アプリの有無は返さない。
- `LAUNCHS_HOST` が無ければ、`notify` の工程は入らず、この API は全て 401。
- この仕組みより前に作ったアプリの workflow には `notify` が無い。定期的な確認のまま動く(workflow を入れ直すと、知らせるようになる)。

### 状態と見回り

| status | 内容 | 次 |
|---|---|---|
| building | ビルドを待っている | 成功し、認証なしでイメージを取得できれば deploying。失敗は failed(build) |
| deploying | deploy・service・ingress を作っている(テンプレートと同じ Workflow。`template_applies` の `template_id` は `github`) | live か failed(deploy) |
| live | 起動し終えた | `autoUpdate` なら、新しいコミットのビルドができるたびに、イメージを入れ替える(webhook と同じ処理) |
| failed | `failedStage` が build なら、直して push すると、自動で building に戻る | |

- ビルドが 5 分たっても始まらない、1 時間たっても終わらないときは、失敗にする。
- 公開中の確認は 1 分ごと。知らせが一度でも届いたアプリは 5 分ごと(知らせが届かないときの保険)で、知らせが届けばすぐ確認する。
- 自動の反映は、deploy に利用者の未反映の起動設定があるときは、待つ(`message` で知らせる)。
- deploy かプロジェクトが削除されたら、記録も消える。

## インスタンスごとの workflow のファイル名
同じリポジトリを、複数の launchs(launchs.org と shconn.org など)で使うと、同じ `launchs.yml` を取り合い、お互いの通知先を上書きしてしまう。そこで、環境変数 `LAUNCHS_INSTANCE_ID`(小文字の英数字とハイフン、31 文字まで。`deploy/settings/config.yaml`)を決めると、差し込む workflow が `.github/workflows/<ID>-launchs.yml` になり、ビルドの実行の問い合わせも、そのファイルを見る。**空なら、従来の `launchs.yml`**(すでに差し込んだものは、そのまま使える)。ビルドの知らせ(`POST /api/v1/github/hooks/build`)は、`launchs.yml` と `<ID>-launchs.yml` のどちらの workflow からも受け付ける(token の宛先が、この launchs の URL だけなので、ほかのインスタンスの token は、宛先の確認で断られる)。
