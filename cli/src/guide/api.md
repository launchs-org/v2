# API の早見表(`launchs api` で呼ぶ)

`launchs api <METHOD> <パス> [-d JSON] [--query k=v] [--paginate]`。パスは `/api/v1` を省ける。認証、エラーの形、ページ送りは、CLI が行う。**GET 以外は、状態を変える。DELETE は、元に戻せない(利用者に確認する)**。

詳細は、docs/api.md(`https://launchs-org.github.io/v2/api.html`)。

## 共通

- 一覧は `?limit=`(最大 100)と `cursor`。`--paginate` で、最後まで集める。
- エラー: `{"error":{"code","message"}}`。400 は `invalid_request`、404 は無い(他人のものも)、409 は状態に合わない。
- 設定の変更は、「保存(PUT/PATCH)→ `…/apply`」の 2 段階。`…/discard` で、反映待ちを捨てる。

## プロジェクト・クォータ

| メソッド | パス | 説明 |
|---|---|---|
| GET/POST | `/projects` | 一覧 / 作成 `{"name"}` |
| GET/PATCH/DELETE | `/projects/:projectId` | 取得 / 名前の変更 / 削除 |
| GET | `/projects/:projectId/events`、`/tasks`、`/tasks/:taskId` | イベント / 操作の履歴 |
| GET | `/quota` | 上限と使用量 |

## deploy

| メソッド | パス | 説明 |
|---|---|---|
| POST | `/deploy` | `{"projectId","imageRef","spec":"small|medium|large"}` |
| GET/DELETE | `/deploy/:deployId` | 詳細 / 削除 |
| POST | `/deploy/:deployId/scale` | `{"replicas":0〜5}` |
| PUT | `/deploy/:deployId/image` | `{"imageRef","apply":true}` |
| GET/PUT | `/deploy/:deployId/config` | `{"env":{},"command":null,"args":null}`(3 つまとめて、全件を置き換え) |
| POST | `/deploy/:deployId/config/apply`、`/discard` | 反映 / 破棄 |
| GET/PUT | `/deploy/:deployId/mounts` | `{"mounts":[{"volumeId","mountPath"}]}`(`/apply`、`/discard`) |
| GET/PUT | `/deploy/:deployId/files` | deploy 専用のファイル(`/apply`、`/discard`) |
| GET/PUT | `/deploy/:deployId/configmap-mounts` | ConfigMap のマウント(`/apply`、`/discard`) |
| GET | `/deploy/:deployId/logs?podId=&since=` | ログ(`nextSince` で続き) |
| GET | `/deploy/:deployId/metrics?range=1h` | メトリクス |
| PUT | `/deploy/:deployId/tags` | `{"tags":["web"]}`(10 個まで。全件) |

## 公開

| メソッド | パス | 説明 |
|---|---|---|
| POST/GET/DELETE | `/deploy/:deployId/service` | Service。作成は `{"ports":[{"name","port","protocol":"tcp"}]}` |
| PATCH | `/deploy/:deployId/service` | ポートの変更(反映待ち。`/apply`、`/discard`) |
| POST/GET | `/projects/:projectId/ingresses` | Ingress の作成 / 一覧 |
| GET/PUT/PATCH/DELETE | `/projects/:projectId/ingresses/:ingressId` | 取得 / `{"rules":[{"path","serviceId","port"}]}`(全件)/ `{"accessStats":false}` / 削除 |
| POST | `…/ingresses/:ingressId/apply`、`/discard` | 反映 / 破棄 |
| GET | `…/ingresses/:ingressId/access-stats?range=`、`/access-logs` | アクセスの集計 / アクセスログ(24 時間) |
| GET/POST/DELETE | `…/ingresses/:ingressId/domains[/:domainId]` | 自分の名前のホスト名(`{"subdomain":"myapp"}` → `myapp-run.<ドメイン>`)。自分のドメインは `{"hostname":"app.example.com"}`(設定だけ。CNAME を `ingressHost` に向けても、Cloudflare 側の登録までは 404) |
| GET/POST | `…/ingresses/:ingressId/log-exports` | アクセスログの転送(webhook、Google Drive) |

## ボリューム・ConfigMap・タグ・テンプレート

| メソッド | パス | 説明 |
|---|---|---|
| POST/GET | `/projects/:projectId/volumes` | `{"name","sizeMB"}` |
| GET/PATCH/DELETE | `/projects/:projectId/volumes/:volumeId` | 取得 / 名前 / 削除 |
| PATCH | `…/volumes/:volumeId/size` | 大きさ(拡張のみ。`/apply`、`/discard`) |
| POST/GET | `/projects/:projectId/configmaps` | ConfigMap の作成 / 一覧 |
| GET/PUT/PATCH/DELETE | `/configmaps/:configMapId` | 取得 / 新しい版を足す / 名前 / 削除 |
| GET | `/projects/:projectId/tags`、`/projects/:projectId/metrics` | タグの一覧 / メトリクス |
| DELETE | `/projects/:projectId/tags/:tag/deploys` | タグのものを、まとめて削除(**`failed` を確かめる**) |
| GET | `/templates`、`/templates/:id` | テンプレート |
| POST | `/projects/:projectId/templates/:id/apply` | `{"version","values":{}}` |

## API トークン・webhook

| メソッド | パス | 説明 |
|---|---|---|
| GET/DELETE | `/api-tokens`、`/api-tokens/:tokenId` | 一覧 / 失効(発行は、ログインした利用者だけ。API トークンでは、できない) |
| POST | `/hooks/deploy` | 自動デプロイ(ヘッダー `X-Launchs-Token`。ボディ `{"tag"}` か `{"imageRef"}`) |
