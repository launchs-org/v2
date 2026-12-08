---
title: "コマンドラインから操作する(CLI)"
nav: "CLI と AI から使う"
lead: "launchs を、ターミナルから、操作できます。Claude などの AI にも、そのまま、任せられます。"
crumb: "機能ごとの使い方"
---

## CLI とは

`launchs` というコマンドで、画面でできることを、ターミナルから行えます。アプリを動かす、環境変数を変える、公開する、ログを見る、手元から DB につなぐ、などです。

- **人にも、AI にも、使えます**。すべてのコマンドに `--json`(機械が読みやすい出力)があり、結果は終了コードでも分かります。
- **Claude などの AI に、任せられます**。AI 向けのガイドが、CLI の中に入っています(`launchs guide`)。
- 専用のコマンドが無い操作も、`launchs api` で、**すべての API** に届きます([API と自動デプロイ](api.md))。

> **はじめての方へ**: トークンを作って、スキルを入れて、AI に頼むだけの方法は、[AI に任せて、かんたんにデプロイする](agent-deploy.md)に、まとめてあります(Windows のパスの通し方も)。

## インストール

Mac と Linux は、ターミナルで次を実行します。

```
curl -fsSL https://github.com/launchs-org/v2/releases/latest/download/install.sh | sh
```

- インストールのスクリプトは、**リリースに添えて配られます**(リポジトリの最新のファイルには、依存しません)。特定の版を入れるなら、`https://github.com/launchs-org/v2/releases/download/cli-v<版>/install.sh` です。
- Windows は、[リリースのページ](https://github.com/launchs-org/v2/releases)から、zip を取ります(`launchs-windows-amd64.zip` など)。パスの通し方は、[AI に任せて、かんたんにデプロイする](agent-deploy.md#windows)。
- インストールのとき、**チェックサムを確かめて**から、置きます。合わなければ、置きません。
- 版や置き場所を決めるときは、環境変数 `LAUNCHS_VERSION`(例: `0.1.0`)と `LAUNCHS_INSTALL_DIR`(既定は `/usr/local/bin`、書き込めなければ `~/.local/bin`)。
- 入ったか確かめる: `launchs --version`。

## ログインする

CLI は、**API トークン**で、あなたの代わりに操作します。

:::steps
1. **トークンを作る**

   画面の [[アカウント設定]] → [[API トークン]] → [[トークンを発行]]。**必要な権限だけ**を選びます([権限の選び方](#scope))。AI に渡すものは、**対象のプロジェクトを絞って、有効期間を短く**します。

2. **ログインする**

   ```
   launchs login https://www.shconn.org
   ```

   「接続先」には、launchs を開くときの URL(`https://` から。`https://` は省けます)を書きます。続いて、**承認のリンク**(`<URL>/cli-login`)が表示されます。ブラウザで開いて(ログインしていなければ、ログインします)、**「許可する」**を押すと、トークンが発行されて、コピーできます。それを、ターミナルのトークンの入力に、**貼り付けて Enter**。画面で、先に「API トークン」から発行したものを、貼り付けても構いません。貼り付けた文字は、**画面に表示されません**。ブラウザの開けない、**リモートのサーバー(ヘッドレス)でも、そのまま使えます**(トークンは、手元の PC の画面で作って、貼り付けます)。

   端末ではない所(スクリプトや AI)では、聞かずに止まるので、次のように渡します。

   ```
   launchs login --url https://www.shconn.org --token-stdin < token.txt
   ```

   (コマンドラインに、トークンを書かないので、履歴に残りません。外への `http://` は、トークンが平文で流れるので、断ります。)

3. **確かめる**

   ```
   launchs whoami
   ```
:::

保存した接続先とトークンは、**本人だけが読めるファイル**(`~/.config/launchs/config.json`)に入ります。保存したくないときは、環境変数 `LAUNCHS_URL` と `LAUNCHS_TOKEN` を使います(AI やスクリプトには、こちらを勧めます)。ログアウトは `launchs logout`。

:::note warn トークンは、パスワードと同じ秘密です
他の人に見せたり、Git に入れたりしないでください。使わなくなったら、アカウント設定の [[API トークン]]で、**失効**させます。
:::

### 権限の選び方 {#scope}

| 権限 | できること | 向いている使い方 |
|---|---|---|
| 読み取り専用 | 一覧や状態を見るだけ | 状況の確認、監視 |
| 全ての操作 | 作成、更新、削除も含めて、あなたと同じ操作(トークンの管理を除く)。**手元からの接続(`forward`)も含む** | AI に、アプリの設定を任せる |
| イメージの更新 | イメージの更新だけ(1 つの deploy) | 自動デプロイ(CI) |
| Pod への接続だけ | 手元から、アプリのポートにつなぐ(`forward`)だけ | DB への接続だけを、任せたいとき |

「全ての操作」には、手元からの接続(`forward`)も含まれます(コンテナの中を操作できる、強い権限なので、**使わなくなったら、画面から失効させてください**。CLI で使い続けるものは、無期限にもできます)。**以前に作った「全ての操作」のトークンには、含まれていません**。`launchs whoami` の「forward できるか」で確かめ、できなければ、作り直します。

## よく使う操作

```
launchs projects create my-app                              # プロジェクトを作る
launchs projects use my-app                                 # 以後、--project を省く
launchs deploys create --image nginx:1.27 --wait            # アプリを動かす
launchs publish deploy-… --port 80                          # インターネットに公開(URL が出る)
launchs deploys env set deploy-… PORT=8080 --apply --wait   # 環境変数を変えて、反映する
launchs deploys env set deploy-… --file .env --apply --wait # .env ファイルから
launchs deploys image deploy-… app:v2 --apply --wait        # イメージを更新する
launchs deploys scale deploy-… 2 --wait                     # 台数を変える
launchs deploys logs deploy-… --tail 100                    # ログを見る
launchs forward deploy-… 13306:3306                         # 手元の 13306 を、アプリの 3306 につなぐ
```

- **`--wait`** を付けると、反映が終わるまで待ちます(失敗や時間切れは、終了コード 7)。
- 元に戻せない操作(削除)は、**`--yes` を付けないと、実行されません**。
- コマンドの一覧と、使い方: `launchs help`、`launchs help deploys env set`。

## Claude などの AI から使う

AI(Claude Code など)に、launchs を任せるための仕組みが、CLI に入っています。

:::steps
1. **AI に、接続の情報を渡す**

   AI を動かす環境に、環境変数を設定します(トークンを、チャットに貼りません)。

   ```
   export LAUNCHS_URL=https://あなたの-launchs-の-URL
   export LAUNCHS_TOKEN=lkt_…
   ```

2. **AI に、最初にガイドを読ませる**

   AI に、次のように伝えます。

   ```
   launchs CLI を使って、〇〇をしてください。
   まず `launchs guide` を読んで、その決まりにしたがってください。
   結果は `--json` で受け取ってください。削除など、元に戻せない操作は、実行の前に、私に確認してください。
   ```

3. **AI が、コマンドを調べる**

   AI は、`launchs commands --json`(すべてのコマンドを、機械が読める形で一覧)や、`launchs guide workflows`(よくある作業の手順)を使います。
:::

画面の [[アカウント設定]]にも、AI に渡す指示を、コピーできる欄があります。

### Claude Code のスキルとして入れる

Claude Code を使っているなら、**スキル**(skills)として入れておくと、「launchs にデプロイして」「環境変数を変えて」などと頼むだけで、Claude が、自動で、CLI の決まりにしたがって、作業します(毎回、指示を貼る必要がありません)。

```
launchs skills install                  # 自分の全てのプロジェクトで使う(~/.claude/skills。4 つのスキルが入ります)
launchs skills install --scope project  # いまのフォルダだけ(./.claude/skills。チームで Git に入れて、共有できます)
```

- 入れたあと、Claude Code を開き直します(`/skills` で確認できます)。
- 置くのは、ファイルだけです(サーバーには、何も送りません)。中身は、`launchs skills show` で、先に確かめられます。
- **CLI を更新したあとは、`launchs skills install --force`** で、スキルも更新します。(内容が違うスキルがあるとき、`--force` が無いと、上書きしません。)
- 消すときは `launchs skills uninstall`。
- Claude Code 以外のエージェントには、`--dir <置き場>` で、場所を指定できます。

スキルは、4 つです: `launchs`(基本)、`launchs-assess`(デプロイの前に、動かせるかを判断)、`launchs-deploy`(ビルドから公開まで)、`launchs-ops`(ログ、調査、更新、DB への接続)。

スキルに入っているのは、**安全の決まり**(結果は `--json`、削除の前に確認、秘密を会話に出さない)と、よく使うコマンド、CLI の中のガイド(`launchs guide`)への案内です。**トークンは、入っていません**(環境変数で渡します)。

### 安全のために

- **権限を絞ります**。読むだけでよければ「読み取り専用」。任せるなら、**対象のプロジェクトを絞って**、有効期間を短くします。
- **削除は、AI が勝手にしません**。ガイドに「実行の前に、必ず確認する」と書いてあり、`--yes` が無いと、削除は実行されません。AI が `--yes` を付けるのは、あなたが「いいよ」と言ったあとのはずです。
- **秘密は、会話に出しません**。環境変数の値や、テンプレートが作るパスワードは、AI が、会話に書かないよう、ガイドに書いてあります。
- AI のやったことは、画面の [[タスク]]に、操作の履歴として、残ります。

## 出力と終了コード

`--json` を付けると(または、環境変数 `LAUNCHS_JSON=1`)、結果は JSON、失敗は、標準エラーに `{"error":{"kind","message","exitCode"}}` で出ます。進み具合などの補足は、出ません。

| 終了コード | 意味 |
|---|---|
| 0 | 成功 |
| 1 | その他の失敗 |
| 2 | 使い方の間違い(サーバーには、何も送っていません) |
| 3 | 認証・権限(ログインしていない、トークンが無効、権限が足りない) |
| 4 | 対象が無い(他の人のものも、これです) |
| 5 | いまの状態に合わない(反映中、重複、上限を超える) |
| 6 | サーバーにつながらない、機能が使えない |
| 7 | 待っていた操作が、失敗した、または、時間切れ(`--wait`) |
| 8 | サーバーが、入力を受け付けなかった |

## コマンドの一覧

| コマンド | できること |
|---|---|
| `login` / `logout` / `whoami` | 接続の設定と、確認 |
| `projects ls / get / create / rename / rm / use / events / tasks` | プロジェクト |
| `deploys ls / get / create / rm / scale / image / apply / discard / wait / logs / metrics` | アプリ(deploy) |
| `deploys env ls / set / unset` | 環境変数(`.env` ファイルも読めます) |
| `services get / create / rm` | Service(アプリの内部の入口) |
| `ingresses ls / get / create / rules / apply / rm` | Ingress(公開 URL) |
| `publish` | Service、Ingress、ルール、反映を、まとめて行う |
| `volumes ls / create / rm` | ボリューム |
| `templates ls / get / apply / status` | テンプレート |
| `quota` | 上限と使用量 |
| `forward` | 手元のポートを、アプリのポートにつなぐ([手元からつなぐ](connect.md)) |
| `api` | 任意の API を呼ぶ |
| `guide` / `commands` / `help` | ガイド、コマンドの一覧、使い方 |
| `skills install / show / uninstall` | Claude Code のスキルの、インストール・確認・削除 |

## うまくいかないとき

- **「ログインしていません」と出る** — `launchs login` するか、環境変数 `LAUNCHS_URL` と `LAUNCHS_TOKEN` を設定します。
- **`forward` が、つながらない** — つなぐ前に、理由が出ます。`launchs whoami` で、トークンの権限(scope)と、「forward できるか」が分かります。以前に作った「全ての操作」のトークンは、forward できません(いまの「全ての操作」には、含まれます)。「全ての操作」か「Pod への接続だけ」のトークンを、画面で作り直して(deploy の[手元からつなぐ]でも発行できます)、ファイルに保存し、`LAUNCHS_TOKEN="$(cat そのファイル)" launchs forward …` のように、forward のときだけ使うと、普段のトークンを、そのままにできます。
- **終了コード 3** — トークンが失効している、期限切れ、権限が足りない、対象のプロジェクトの外、のどれかです。アカウント設定の [[API トークン]]で確かめます。
- **終了コード 5** — 反映中などです。`launchs deploys get <ID>` で状態を見て、少し待ってから、やり直します。
- **終了コード 7** — `launchs projects tasks` と `launchs deploys logs <ID>` で、理由を見ます。
- そのほかは、[困ったとき(FAQ)](faq.md)、または、`launchs guide troubleshooting`。
