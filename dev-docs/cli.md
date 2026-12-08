# CLI と、Pod への接続(設計メモ)

状態: **段階 1(forward と、websocat での利用)と、CLI(`cli/`。AI が使える形)は、実装済み**。`exec` は、未実装(設計のまま)。CLI の実装は、下の「CLI の実装(AI が使える形)」。手元の CLI(`launchs`)から、deploy の Pod の中に入ったり、Pod のポートにつないだりできるようにする。いまは、中に入るには、code-server をデプロイするしかない。

## CLI の実装(AI が使える形)

- **場所と作り**: `cli/src/`(Go。標準ライブラリと `coder/websocket` だけ)。`cli`(コマンドの型、引数の読み取り、終了コード、出力)← `commands`(コマンド)← `app`(共通のオプション、help、エラーの出力)。`client`(API の呼び出し、ページ送り)、`config`(設定ファイル。0600)、`dotenv`(`.env` の読み取り。画面の `lib/dotenv.ts` と同じ書き方)、`forward`(WebSocket の中継)、`guide`(埋め込みのガイド。`*.md`)。
- **AI のための決まり**(`docs/cli.md`、`cli/src/guide/agent.md`):
  - **`--json`**(`LAUNCHS_JSON=1`)で、結果は JSON、失敗は標準エラーに `{"error":{"kind","message","exitCode"}}`。`--json` のとき、補足の出力(進み具合)は出さない(標準エラーが、エラーの JSON だけになる)。
  - **終了コード**: 0 成功 / 1 失敗 / 2 使い方 / 3 認証・権限 / 4 無い / 5 状態に合わない / 6 つながらない / 7 待ちの失敗・時間切れ / 8 入力が不正。`kind` は、サーバーの error の code か、CLI の種類(`usage`、`wait_failed`、`wait_timeout`、`not_logged_in`、`network`)。
  - **質問で止まらない**。元に戻せない操作(`Destructive`)は、`--yes` が無ければ、何も送らずに、使い方の間違い(2)で断る。AI は、利用者に確認してから、`--yes` を付ける(ガイドに書いてある)。
  - **`launchs commands --json`** が、全てのコマンド(名前、説明、使い方、オプション、例、`destructive`、`mutates`)と、終了コードを、機械が読める形で返す。**コマンドを足したら、`Destructive` と `Mutates` を、正しく付ける**(試験が、破壊的なものの印を確かめる)。
  - **`launchs guide`**(`agent`、`workflows`、`api`、`troubleshooting`、`all`)が、AI 向けの使い方。**コマンドや API を変えたら、`cli/src/guide/*.md` も直す**。
- **全ての API に届く**: 専用のコマンド(projects、deploys、deploys env、services、ingresses、publish、volumes、templates、quota、forward)に無い操作は、`launchs api <METHOD> <パス> -d JSON`(パスの `/api/v1` は省ける。`--paginate`)。
- **待つ操作**: `--wait`(deploy、Service、Ingress の状態を、2 秒ごとに見る。`failed` と時間切れは 7)。
- **forward**: CLI に組み込み(websocat は、要らない)。`launchs forward <deploy> [<ローカル>:]<リモート> [-- コマンド]`。コマンドつきは、つないだ状態で実行し、終了コードを引き継ぐ。`{host}`、`{port}` を置き換える。
- **認証**: 環境変数 `LAUNCHS_URL`、`LAUNCHS_TOKEN`(AI やスクリプト向け)か、`launchs login`(設定ファイル。権限 0600)。API トークンは、画面で発行する(CLI から発行はできない。発行は、ログインした利用者だけ)。**`launchs login` は、URL を位置引数でも受け(`https://` は省ける。パスは捨てる。外への `http://` と、認証情報つきの URL は断る)、端末で省くと、URL とトークンを聞く(トークンは、画面に表示しない。ヘッドレスのサーバーでも貼り付けられる)。端末でないとき(AI、スクリプト)は、聞かずに、使い方のエラーで終わる**。**承認のリンク**(`<URL>/cli-login`。画面 `frontend/components/cli-login-app.tsx`)を、トークンを聞く前に表示する: 開いて「許可する」を押すと、「全ての操作」(`write` と `shell`。無期限)のトークンが発行されて、コピーできる。トークンは、その画面にだけ出て、どこにも送らない(リンクに、何も含まない)。端末と画面の間に、通信は無い(貼り付けは、人が行う)。ブラウザで承認して、CLI が自動で受け取る方式(デバイスログイン)は、設計 `dev-docs/device-login.md` のとおり検討したが、**貼り付けを基本にする**ことにした(ヘッドレスのサーバーでも、同じ手順で使えるため)。
- **スキル**: `launchs skills install [--scope user|project] [--dir] [--force]`、`show [名前]`、`uninstall`。Claude Code の skills の置き場(`~/.claude/skills`。Windows は `USERPROFILE`)に、**4 つ**を置く: `launchs`(基本。`SKILL.md` + `references/` に 4 つのガイド。本文は `cli/src/guide/SKILL.md`)、`launchs-assess`(デプロイ前の判断)、`launchs-deploy`(ビルドから公開)、`launchs-ops`(運用)。後ろの 3 つは `cli/src/guide/skills/{assess,deploy,ops}.md`(frontmatter の `description` が、使う場面を決める)。違う内容があるときは `--force` が無いと上書きしない(5)。**ガイドやスキルを直したら、`skills install --force` で更新できる**。
- **配布**: `.github/workflows/cli-release.yml`(タグ `cli-v<版>` で、各 OS × amd64/arm64 を作り、Releases に置く。チェックサム付き)と `cli/install.sh`(チェックサムを確かめて置く)。**`install.sh` も、リリースに添える**(ワークフローが、`__LAUNCHS_VERSION__` を、そのリリースの版に置き換えて、`dist/install.sh` にする)。利用者の入口は `https://github.com/launchs-org/v2/releases/latest/download/install.sh`(`main` のファイルには依存しない。版を決めるなら `releases/download/cli-v<版>/install.sh`)。**`latest` は、リポジトリで最後に出したリリースを指すので、CLI 以外のリリースを出すときは、先に、入口を考え直すこと**(今は、リリースは CLI だけ)。`install.sh` は、偽のリリース(`LAUNCHS_RELEASE_BASE=file://…`)で、Linux の通しを確かめた(Mac は、未確認)。**リリースの実機での確認(タグを打って、install.sh を通す)は、まだ**。手元のビルドは `task cli:build`、試験は `task cli:test`。
- **試験**: `cli/src/app/app_test.go` が、偽の API(httptest)に対して、コマンドを通しで実行する(終了コード、JSON、`--yes`、`--wait`、publish、env のマージ、api、login、guide)。`forward` は、偽の tunnel(WebSocket)で往復を確かめる。**本物の launchs に対する通しの確認は、まだ**。
- **画面**: アカウント設定の「CLI と AI から使う」(`components/cli-section.tsx`。インストールのコマンド、環境変数、AI に渡す指示=`lib/cli-prompt.ts`)。

## 段階 1 の実装メモ(実装済みの部分と、設計との違い)

- **作ったもの**: コンテナ `tunnel/`(`forward` だけ。仕様は [endpoints/tunnel.md](endpoints/tunnel.md))、scope `shell`(`shared/apitoken`。`AuthorizeShell`)、表 `tunnel_sessions`(マイグレーション 000034)、deploy の画面の「手元からつなぐ」(`components/deploy-tunnel-card.tsx`)、利用者向けの `docs/connect.md`、`deploy/tunnel.yaml`、IngressRoute の `/tunnel/`。
- **自作の CLI の代わりに、既存のツール websocat**(WebSocket を手元の TCP ポートにつなぐ)を使う。画面が、トークンを発行して、コマンドを作る(`lib/tunnel-command.ts`)。**websocat の実機での確認は、まだ**(オプションの書き方は、公式の README に基づく)。
- **Pod へのつなぎ方**: client-go の `portforward`(SPDY)で、tunnel のコンテナの中の `127.0.0.1` の空きポートに転送し、そこにつなぐ(`connector/kube_connector.go`)。1 本の WebSocket につき、1 本の SPDY の接続。
- **上限は、tunnel の Pod ごと**(`TUNNEL_MAX_FORWARD`。Pod が 3 つなら、実際は最大で 3 倍になりうる)。DB で数えるほどの正確さは、いまは、不要と判断した。
- **RBAC は、`pods` の get/list と、`pods/portforward` の create/get だけ**。`pods/exec` は、exec を作るときに足す(事前に許可を取る)。
- **本番の Traefik の経路**: Cloudflare Tunnel → Traefik → `tunnel` の Service。WebSocket が通ること、無通信で切られないこと(ping 25 秒)は、**本番では、まだ確認していない**。
- 本物の k8s での `forward` の確認(Talos の実機)は、まだ。単体と、偽の Pod の接続での通しの試験(`tunnel/src/controller`)は、ある。

## 決まったこと

- **機能は 2 つ。土台は 1 つ(WebSocket)**(いま作ったのは、`forward` だけ)。
  - **`launchs exec`**: Pod の中でコマンドを実行する。シェルに入る(TTY)ことも、1 回だけ実行して結果を受け取る(パイプ)ことも、できる。標準入力も流せる。
  - **`launchs forward`**: 手元のポートを待ち受け、つながったら、Pod のポートにつなぐ(`kubectl port-forward` と同じ)。MySQL、PostgreSQL、Redis など、どんな TCP でも通る。
- **新しい専用のコンテナ `tunnel/`** が、WebSocket を受けて、k8s の `exec` と `portforward` につなぐ。**backend には、k8s の権限を持たせない**(いまの方針と同じ。k8s を触れるのは、worker、watcher、logcollector、accessstats だけ。それぞれ最小の ServiceAccount)。
- **CLI は Go の単一のバイナリ**(このリポジトリの `cli/`)。Linux、macOS、Windows 向けに、CI で作って、GitHub Releases に置く。
- **ログインは、最初は API トークン**(`lkt_…`)を貼る形。ブラウザで承認する形(デバイス認可)は、あとから足す。
- **権限は、新しい scope `shell`**(`read`、`write` とは別。`write` でも、入れない)。deploy かプロジェクトで、対象を絞れる。
- **誰が、いつ、どこに入ったかを、記録する**(`tunnel_sessions`)。
- MySQL の流し込みの、専用の機能(アップロード)は、**作らない**。`forward` か `exec` の標準入力で、手元の `mysql < dump.sql` ができる(サイズの上限が無い)。

## 全体の構成

```
手元                          本番(launchs の namespace)                       プロジェクトの namespace
launchs CLI ──wss──► Cloudflare ─► Traefik ─► tunnel ──k8s API(exec/portforward)──► kubelet ─► Pod
 (127.0.0.1:13306)              /tunnel/…      │ 認証・権限・記録(DB)
```

- Traefik の IngressRoute に、`/tunnel/` を足して、`tunnel` の Service へ渡す(パスは書き換えない。`/auth/`、`/admin-api/` と同じ)。
- **別のコンテナにする理由**: ① k8s の強い権限(`pods/exec`)を、backend に持たせない。② 長く続く WebSocket が、backend の更新(ローリング)で切れない。③ 接続の数や時間の上限を、API と別に決められる。
- `tunnel` は、状態を持たない(複数でも動く。PodDisruptionBudget を付ける)。セッションの記録は、DB。

## CLI の使い方

```
launchs login --url https://launchs.example.com --token lkt_…   # 設定を保存(~/.config/launchs/config.json。権限 0600)
launchs whoami                                                  # ログイン中のユーザーと、サーバー
launchs ls [プロジェクト]                                        # プロジェクト、deploy の一覧

launchs exec <deploy> -- sh                  # シェルに入る(TTY。端末の大きさの変更も反映)
launchs exec <deploy> -- ls -la /app         # 1 回だけ実行。終了コードを、そのまま返す
launchs exec -i <deploy> -- mysql -uroot -p… < dump.sql   # 標準入力を流す
launchs forward <deploy> 13306:3306          # 手元の 13306 → Pod の 3306(右だけなら、同じ番号)
```

- `<deploy>` は、deploy の ID か、プロジェクトの中で一意な名前。プロジェクトが複数あるときは `--project`。
- 環境変数 `LAUNCHS_URL`、`LAUNCHS_TOKEN` があれば、設定のファイルより優先する(CI で使う)。
- 共通の指定: `--pod <名前>`(複数台のとき、Pod を選ぶ。既定は、起動中のうちの 1 つ)、`--container`(既定は `app`)。
- 失敗の言葉は、画面と同じく、やさしい日本語にする(「この deploy は、いま止まっています」など)。

## 通信の仕様

URL は、`/api/v1` の外(`/tunnel/v1/…`)。認証は `Authorization: Bearer <access token か lkt_…>`。WebSocket のサブプロトコルは `launchs.tunnel.v1`。

### exec

`GET /tunnel/v1/deploy/:deployId/exec?cmd=sh&cmd=-c&…&tty=1&stdin=1&pod=&container=` を、WebSocket にアップグレードする。`cmd` は、引数ごとに繰り返す(シェルを通さない)。

- **バイナリのフレームの、先頭 1 バイトが、チャンネル**。続きが中身。
  | チャンネル | 向き | 中身 |
  |---|---|---|
  | 0 | CLI → サーバー | 標準入力 |
  | 1 | サーバー → CLI | 標準出力(TTY のときは、出力が混ざる) |
  | 2 | サーバー → CLI | 標準エラー(TTY のときは、使わない) |
  | 3 | CLI → サーバー | 制御(JSON): `{"resize":{"cols":120,"rows":40}}` |
  | 4 | サーバー → CLI | 終了(JSON): `{"code":0}` か `{"error":"…"}`。このあと、サーバーが閉じる |
- 標準入力の終わりは、CLI が、チャンネル 0 の空のフレームを送る(EOF)。

### forward

`GET /tunnel/v1/deploy/:deployId/forward?port=3306&pod=` を、WebSocket にアップグレードする。**1 本の TCP 接続につき、1 本の WebSocket**(多重化はしない。単純にする)。

- バイナリのフレームは、**生のバイト列**(チャンネルなし)。どちらかが閉じたら、もう片方も閉じる。
- **つなぐ先は、Pod の中の `localhost:<port>` だけ**(k8s の port-forward の性質)。任意のホストへの中継にはならない(SSRF にならない)。
- port は 1〜65535。Pod がそのポートを待ち受けていなければ、接続の直後に、理由つきで閉じる。

### 共通

- **無通信の切断を避ける**: Cloudflare は、約 100 秒、無通信だと切る。**25 秒ごとに、WebSocket の ping** を、両側から送る。
- **上限**(環境変数で変える): 1 ユーザーの同時接続は、exec 5、forward 20。1 回の最長は 8 時間。exec で、入力が 30 分無ければ、切る。1 フレームは 1 MiB まで。
- エラー(アップグレードの前): 401(認証)、403(scope、対象)、404(他人の deploy を含む)、409(deploy が、起動していない)、429(上限)、503(機能が無効)。形は、[共通ルール](endpoints/common.md) と同じ。

## 認証と権限

- **access token(ログインの JWT)と、API トークン(`lkt_…`)の、どちらでも通す**。検証は、既存の共有コード(`shared/jwtverify`、`shared/apitoken`、失効の確認 `APITokenRepository.IsActive`)を使う。
- **新しい scope `shell`**: `/tunnel/v1/…` の呼び出しだけを許す。`write` は、`/api/v1` の全ての操作を許すが、**サーバーの規則として、`shell` は含まない**(コンテナの中を丸ごと操作できるため。入れたいなら、`shell` を足して発行する)。**画面の「全ての操作」は、`["write","shell"]` で発行する**(期限は任意。`frontend/components/api-token-section.tsx` の `SCOPES_OF_CHOICE`)。「Pod への接続だけ」は、`["shell"]`。以前に発行した `write` だけのトークンは、forward できない(`launchs whoami` の `canForward` で分かる)。`shell` だけのトークンは、`/api/v1` を呼べない。
- **`shell` のトークンも、有効期限は任意(無期限もできる)**。CLI で使い続けるときに、期限で切れないように。止めるのは、画面からの失効(`DELETE /api-tokens/:id`)。画面の発行では、deploy かプロジェクトで対象を絞るように勧める(絞らなくても発行はできるが、警告を出す)。
- **持ち主だけ**: deploy → プロジェクト → 持ち主を DB で確かめる。他人の deploy は 404(存在を教えない)。
- 管理用の止め方: 環境変数 `TUNNEL_ENABLED=false` で、全体を止められる(503)。
- API トークンの再表示(`reveal`)の対象は、`deploy:image` だけのまま。`shell` のトークンは、発行のときの 1 度だけ(`write` と同じ)。

## 記録(監査)

表 `tunnel_sessions`(新しい表。マイグレーションは up のみ)。

| 列 | 中身 |
|---|---|
| `id` | セッションの ID |
| `user_id`、`project_id`、`deploy_id` | 誰が、どこに |
| `pod_name`、`kind` | Pod の名前、`exec` か `forward` |
| `detail` | exec は、**コマンドの先頭(引数の値は残さない。最大 200 文字)**、forward は、ポート番号 |
| `token_id` | API トークンなら、その ID(無ければ空) |
| `client_ip` | 接続元(Cloudflare のヘッダーから、`launchs-edge` が直した値) |
| `started_at`、`ended_at` | 開始と、終了 |
| `bytes_in`、`bytes_out` | 流れた量 |
| `close_reason` | `client`、`server_error`、`idle`、`max_duration`、`pod_gone` など |

- シェルの中で打った文字や、出力は、**記録しない**(秘密が入るため)。
- 保存は 90 日。あとで、プロジェクトの「タスク」や管理画面の監査から見られるようにする(この設計の外)。
- 記録に失敗しても、接続を止めない(ログには出す)。ただし、開始の記録ができないときは、接続を始めない(誰が入ったかを残せないのを避ける)。

## k8s 側

- **ServiceAccount `tunnel`** を作り、`ClusterRole launchs-tunnel` を付ける: `pods` の `get`、`list`。`pods/exec` の `create`。`pods/portforward` の `create`(と `get`)。
- ClusterRole は、namespace を絞れない(プロジェクトの namespace は、動的に作られるため)。**絞りは、コードで行う**: 対象の Pod は、DB の持ち主の確認で決めた namespace(`project-…`。worker の `EnsureProjectNamespace` と同じ規則)の中で、ラベル `launchs-org/deploy-id` が一致するものだけ。
- Pod の選び方: 起動中(Ready)の Pod のうち 1 つ。`--pod` があれば、それ(deploy の Pod かを、ラベルで確かめる)。コンテナは、既定で `app`(`k8s.AppContainerName`)。
- **本番の権限を広げる変更なので、適用は、必ず事前に許可を取る**(`deploy/rbac.yaml` と `deploy/tunnel.yaml` の追加。通常の更新の流れで入るが、`pods/exec` を足すことを、承認してから)。
- NetworkPolicy(launchs の namespace に、もしあれば): `tunnel` から、k8s API と DB への出口を許す。

## `tunnel/` のコンテナ

`exporter/` と同じ形(`dockerfile`、`src/main.go`、`config`、`server`)。

- 設定(環境変数): `DATABASE_URL`、`AUTH_JWKS_URL`、`API_TOKEN_SECRET`、k8s の設定(`shared/k8s`)、`TUNNEL_ENABLED`、上限の数(`TUNNEL_MAX_EXEC`、`TUNNEL_MAX_FORWARD`、`TUNNEL_MAX_DURATION`、`TUNNEL_IDLE_TIMEOUT`)、`TUNNEL_PING_INTERVAL`。
- 層: `controller`(アップグレードと、認証後の振り分け)/ `service`(対象の Pod の決定、セッションの管理、上限)/ `repository`(`tunnel_sessions`)/ `connector`(k8s の `remotecommand` と `portforward` を、`PodConnector` のインターフェースの後ろに置く。試験で、偽物に替える)。
- WebSocket の部品は、`github.com/coder/websocket`(context に対応した、保守されているもの)を候補にする。決める前に、ライセンスと、依存の増え方を確かめる。
- バックプレッシャー: 書き込みが詰まったら、読み込みも止める(メモリに溜めない)。1 つのセッションあたりのバッファは、64 KiB までを目安にする。
- 終了の処理: シグナルを受けたら、新しい接続を断り、続いている接続には、`server_shutdown` で閉じる(CLI は、理由を表示する)。

## `cli/` の中身

- `cli/src/main.go`、`command/`(login、whoami、ls、exec、forward)、`config/`(設定のファイル)、`client/`(HTTP と WebSocket)、`terminal/`(raw モード、サイズの変更の検知。Windows にも対応)。
- 配布: GitHub Actions で、各 OS × amd64/arm64 を作り、Releases に置く(チェックサム付き)。`install.sh`(`curl … | sh`)を用意する。Homebrew などは、あとで。
- 古い CLI への案内: サーバーが、プロトコルの版(`launchs.tunnel.v1`)で合わなければ、「CLI を更新してください」と返す。

## 試験の方針

- unit: フレームの組み立て、上限、Pod の選び方、scope の判定(`shared/apitoken` に、`shell` の表を足す)、記録。
- `PodConnector` の偽物で、`tunnel` の通し(認証 → 接続 → 流す → 記録)を試験する。
- 本物の k8s での確認は、Talos の実機(`talos-cluster-verification`)で行う。`exec` の TTY(vim、サイズの変更)と、`forward` で MySQL に大きなダンプを流すところを、見る。

## MySQL の流し込み(これで、できること)

```bash
launchs forward db 13306:3306 &
mysql -h127.0.0.1 -P13306 -uroot -p app < dump.sql      # 手元の mysql クライアントで流す
# または、forward を使わずに
launchs exec -i db -- mysql -uroot -p"$PASSWORD" app < dump.sql
```

- 手元で作る側: `mysqldump --single-transaction --routines --triggers --set-gtid-purged=OFF …`。MySQL と MariaDB の版の違いは、ダンプに現れることがあるので、docs に注意を書く。
- 利用者向けの docs(`docs/cli.md`)と、**Claude への指示**(自動デプロイと同じ形。「このダンプを launchs の DB に移して」を、やさしく案内する)は、実装のあとに書く。

## 段階(実装の順)

1. **土台と `forward`**: `tunnel/`(認証、scope `shell`、記録、上限)、`forward`、CLI の骨組み(`login`、`whoami`、`ls`、`forward`)、RBAC とマニフェスト。**MySQL の件が、ここで解決する**。
2. **`exec`**: TTY、サイズの変更、パイプ、終了コード。
3. **画面**: アカウント設定の「API トークン」に `shell` を足す(期限の必須、対象の絞り込みを促す)。CLI の使い方への案内。
4. **docs と、Claude への指示**。
5. (後回し)ブラウザの Web ターミナル、ブラウザで承認するログイン、`launchs cp`(ファイルの転送)、セッションの一覧の画面。

## 決めていないこと

- `<deploy>` を名前で指す規則(deploy に、プロジェクト内で一意な名前があるかを、実装のときに確かめる)。
- `tunnel_sessions` を、利用者に、どこで見せるか(タスクのタブか、アカウント設定か)。
- Pod が複数のとき、`forward` で、接続ごとに Pod を変えるか(いまは、起動時に 1 つに固定)。
- セッションの最大の同時数を、クォータ(`account_quotas`)に入れるか。

- **ドキュメントへのリンク**: `launchs help`(全体と、コマンドごと)と `launchs commands --json`(`docs`)に、利用者向けのドキュメントの URL が出る(`cli/src/app/docs_links.go`。ページを足したら、ここも直す)。AI は、分からないとき、これを読む(スキルに書いてある)。

- **forward の診断(つなぐ前の確認)**: `forward` は、待ち受けを始める前に、tunnel へ 1 回つないで閉じる(`forward.Check`)。断られたら、HTTP の状態ごとに、理由と終了コード(403/401=3、404=4、409/429=5、502/503=6)で返す(`commands/forward.go` の `forwardFailure`)。あとから、つなげなくなったときは、標準エラーに `forward: …`。**手元のツールには、「接続が閉じた」としか見えない**ので、以前の、無言で閉じる実装では、権限の不足(scope `shell` が無い)に、気づけなかった。`launchs whoami` は、API トークンの中身(署名は確かめない)から、scope、対象、期限、`canForward` を出す。
