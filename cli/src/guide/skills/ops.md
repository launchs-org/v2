---
name: launchs-ops
description: デプロイ後の運用。ログの確認、障害の調査、イメージの更新、台数の変更、環境変数の変更、DB への接続とデータの流し込み(forward)。Use for operating an app already running on launchs.
---

# launchs-ops — 運用(ログ・調査・更新・流し込み)

基本(`--json`、終了コード、`--yes`、秘密)は `launchs guide agent`、手順は `launchs guide workflows`、失敗は `launchs guide troubleshooting`。`$P` はプロジェクト、`$D` は deploy の ID。

## 見る

- `launchs deploys logs $D --tail N [--pod <Pod>]`(ログにも、秘密が入っていることがある。会話に貼るときは、伏せる)。
- `launchs projects events $P`(k8s の出来事)、`launchs projects tasks $P`(操作の履歴と、失敗の理由)。
- `launchs deploys metrics $D --range 1h`(CPU、メモリ、再起動)。
- Ingress のアクセスログ(24 時間): `launchs api GET /projects/$P/ingresses/<ingressId>/access-logs`。

## 変える(反映すると、Pod が作り直される)

- 更新: `launchs deploys image $D <イメージ>:<SHA> --apply --wait`。**タグは、毎回、違うもの**。失敗しても、元のイメージで動き続ける。直すか、`launchs deploys discard $D` で捨てる。
- 台数: `launchs deploys scale $D N`(0〜5)。0 は止めるだけ(消えない)。
- 環境変数: `launchs deploys env set|unset $D … --apply --wait`。**秘密は `--file` で渡す**(コマンドラインに書かない)。**反映すると、Pod が作り直される**ので、短い間、つながらないことを、利用者に伝える。ファイルと環境変数は、別々に反映される。

## DB への接続・データの流し込み

```bash
launchs forward $D 5432 -- psql -h '{host}' -p '{port}' -U app app
```

- 必要なトークンは、**scope `shell` を含むもの**(画面の「全ての操作」は含む。deploy の「手元からつなぐ」でも発行できる)。以前に作った `write` だけのトークンでは、つなげない。
- **先に `launchs whoami --json` で、`canForward`(いまのトークンで forward できるか)を見る**。false なら(以前に作った「全ての操作」のトークンなど)、scope `shell` を含むトークン(画面の「全ての操作」か「Pod への接続だけ」。最長 90 日)を、利用者に発行してもらう。利用者がファイル(0600)に保存したら、**forward のときだけ**、`LAUNCHS_TOKEN="$(cat <ファイル>)" launchs forward …` と、環境変数で上書きする(普段のトークンは、そのまま。値は、会話に出さない)。
- つなげないときは、つなぐ前に、理由が出る(終了コード 3=権限、4=deploy が無い・tunnel が無効の可能性、5=Pod が起動していない、6=tunnel が止まっている)。つなげたあとで通らないときは、標準エラーに `forward: …` が出る。tunnel がサーバーで有効かは、利用者(管理者)に確かめてもらう(自分では、直せない)。
- psql が無い環境: `docker run --rm --network host postgres:17-alpine psql …`。SSL は `PGSSLMODE=disable`。
- 流し込む前に、**`pg_dump` でバックアップ**を取る。パスワードは、環境変数 `PGPASSWORD` で渡す(コマンドラインに書かない)。

## 初心者への伝え方

利用者は、デプロイやインフラが、初めてかもしれない。**専門用語は、一言で説明する**(イメージ=アプリを動かす部品の箱、deploy=それを動かしているもの、Ingress=URL の入口、環境変数=アプリへの設定の値)。**実行の前に、何をして、何が起きるか(Pod が作り直されて、短く止まる、など)を、先に伝える**。詰まったら、`launchs help <コマンド>` に出る、ドキュメントのリンク(`https://launchs-org.github.io/v2/`)を示す。

## 分からないときは、ドキュメントを調べる

コマンドの使い方が分からない、エラーの意味が分からない、というときは、推測せず、**ドキュメントを読む**。まず `launchs help <コマンド>`(関係するページの URL が出る)と、`launchs guide`。足りなければ、`https://launchs-org.github.io/v2/`(`first-deploy`、`publish`、`env-file`、`database`、`connect`、`cicd`、`faq`、`api` など)を、取得して読む。`launchs commands --json` の `docs` にも、コマンドごとのページが入っている。それでも分からなければ、利用者に聞く。

## 自分で決めてよいこと / 聞くこと

- 決めてよい: 読むだけの調査(ログ、events、tasks、metrics)、新しいタグでの更新(利用者が更新を頼んだとき)。
- 必ず聞く: **削除(`rm`)とデータを消す操作は、利用者の確認が取れるまで、`--yes` を付けない**。流し込み(上書き)、本番の台数を 0 にすること、トークンの作り直し。
