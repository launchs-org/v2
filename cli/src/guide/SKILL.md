---
name: launchs
description: launchs(アプリをコンテナで動かして、インターネットに公開するサービス)を、`launchs` CLI で操作する。アプリのデプロイ、公開(URL)、環境変数の変更、イメージの更新、台数の変更、ログやエラーの調査、データベースのポートへの接続、MySQL などのデータの流し込み、テンプレートからの作成を頼まれたときに使う。Use when the user asks to deploy, publish, configure, debug or connect to an app running on launchs.
---

# launchs CLI(AI エージェント向け)

launchs の操作は、`launchs` コマンドで行う。利用者は、インフラの知識が無いかもしれない。専門用語は、短く説明し、返事は日本語で書く。

## 守ること(最初に)

1. **結果は `--json` で受け取る**。失敗は、標準エラーの `{"error":{"kind","message","exitCode"}}` と、終了コードで分かる。
2. **元に戻せない操作(削除)は、実行の前に、必ず、利用者に確認する**。確認が取れるまで、`--yes` を付けない。`--yes` が無いと、CLI も断る(`kind: confirmation_required`)。対象: `projects rm`、`deploys rm`、`volumes rm`、`ingresses rm`、`services rm`、`launchs api DELETE …`。
3. **秘密を、会話にも、ファイルにも、コミットにも、書かない**。API トークン(`lkt_…`)、環境変数の値、テンプレートが自動生成したパスワード。利用者には「画面で確認してください」と伝える。
4. 分からないこと(どのプロジェクトか、どのイメージか)は、推測せず、利用者に聞く。実行の前に、何をするか、短く説明する。

**launchs が動かせるのは、公開されたイメージだけ**(HTTP のアプリだけ公開できる)。デプロイを頼まれたら、作る前に、`launchs-assess` のスキルで、動かせるかを判断する。利用者が、初心者でも進められるよう、用語を一言で説明し、次に起きることを先に伝える。`launchs help` に、ドキュメントのリンクが出る。

## 準備

```bash
launchs --version                  # 入っていなければ: curl -fsSL https://github.com/launchs-org/v2/releases/latest/download/install.sh | sh
launchs whoami --json              # 環境変数 LAUNCHS_URL と LAUNCHS_TOKEN が、設定されているか
```

トークンは、利用者が、画面(アカウント設定 → API トークン)で発行し、環境変数で渡す。**値を、聞き出さない・書き出さない**。終了コード 3 のときは、権限(scope)か、対象のプロジェクトの絞りが、足りない。利用者に、トークンの作り直しを頼む。

## よく使うコマンド

```bash
launchs deploys ls --project <名前> --json
launchs deploys create --project <名前> --image nginx:1.27 --wait --json
launchs publish <deployId> --project <名前> --port 80 --json          # 公開。出力の url が、公開の URL
launchs deploys env set <deployId> PORT=8080 --apply --wait --json
launchs deploys image <deployId> <イメージ:タグ> --apply --wait --json  # タグは、毎回、違うもの
launchs deploys logs <deployId> --tail 200
launchs forward <deployId> 3306 -- mysql -h '{host}' -P '{port}' …     # DB へのつなぎ(scope shell)
launchs api GET /projects/<id>/tags                                    # 専用のコマンドが無い操作
```

反映(`apply`)は、Pod が作り直される。`--wait` で終わりを待つ(失敗と時間切れは、終了コード 7)。失敗しても、動いていたものは、元の値のまま残る。

## 終了コード

0 成功 / 1 失敗 / 2 使い方の間違い / 3 認証・権限 / 4 対象が無い / 5 状態に合わない(待ってやり直す) / 6 つながらない / 7 待ちの失敗・時間切れ / 8 入力が不正。分岐には、`message` ではなく、`kind` と `exitCode` を使う。

## くわしくは

- `launchs guide`(基本)、`launchs guide workflows`(よくある作業の手順)、`launchs guide api`(API の早見表)、`launchs guide troubleshooting`
- `launchs commands --json`(全てのコマンドを、機械が読める形で)
- このスキルと同じ内容の資料: `references/agent.md`、`references/workflows.md`、`references/api.md`、`references/troubleshooting.md`

迷ったら、まず `launchs guide` を読む。それでも分からなければ、推測せず、ドキュメント(`https://launchs-org.github.io/v2/`。`launchs help <コマンド>` に、関係するページが出る)を取得して読む。CLI の版が上がると、ガイドも更新される(このスキルは、`launchs skills install --force` で、更新できる)。
