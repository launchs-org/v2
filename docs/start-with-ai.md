---
title: "ゼロから始める(CLI と AI に、おまかせ)"
nav: "ゼロから、AI におまかせ"
lead: "コマンドを覚えなくても、AI(Claude Code など)が、あなたのアプリを launchs にデプロイします。準備を 3 つして、文章を貼るだけです。"
crumb: "使い方"
---

このページの通りに進めると、**コマンドを覚えなくても**、AI が、アプリを launchs にデプロイします。
あなたがやることは、「準備(3 つ)」と、「AI に頼む文章を貼る」ことだけです。

:::note info もう少し、くわしく知りたいとき
スキル(AI に、launchs の使い方を教えるもの)を入れる方法や、Windows の準備は、[AI に任せて、かんたんにデプロイする](agent-deploy.md)に書いてあります。このページは、**貼るだけで始められる**ようにした、最短の道です。
:::

## 先に知っておくこと(30 秒)

- launchs は、**公開されたコンテナイメージ**を動かすサービスです。つまり、アプリを「イメージ」(アプリを動かす部品の箱)にして、**誰でも取得できる場所(ghcr.io など)に置ける**ことが条件です。
- GitHub のリポジトリが **private** でも、イメージを **public** にできれば、動かせます(中身は、ビルドされたプログラムだけで、ソースは入りません)。public にできない場合は、launchs では動かせません。AI が、最初に、これを判断します。
- 公開(URL)にできるのは、**HTTP(S) のアプリだけ**です。
- 秘密(パスワード、鍵、トークン)は、チャットに貼らないでください。AI にも、会話に出さないように、伝えてあります。

## 準備 1: CLI を入れる

Mac と Linux は、ターミナルで、次を実行します。

```
curl -fsSL https://github.com/launchs-org/v2/releases/latest/download/install.sh | sh
launchs --version      # 版が出れば成功
```

Windows は、[リリースのページ](https://github.com/launchs-org/v2/releases)から、`launchs-windows-amd64.zip` をダウンロードして、展開します。**パスを通す手順**(どのフォルダからでも `launchs` と打てるようにする)は、[Windows の準備](agent-deploy.md#windows)を見てください。

## 準備 2: トークンを作って、ログインする

:::steps
1. **トークンを発行する**

   launchs の画面で、[[アカウント設定]] → [[API トークン]] → [[トークンを発行]]。権限は **「全ての操作」**、対象のプロジェクトは(あれば)絞り、有効期間は短めにして発行します。

2. **ログインする**

   ターミナルで、次を実行し、トークンを貼って、Enter、そして Ctrl+D(Windows の PowerShell は Ctrl+Z のあとに Enter)を押します。トークンが、コマンドの履歴に残りません。

   ```
   launchs login --url https://あなたの-launchs-の-URL --token-stdin
   launchs whoami         # 「状態: 使えます」と出れば成功
   ```
:::

:::note warn トークンは、パスワードと同じ秘密です
チャットや Git に貼らないでください。
「全ての操作」のトークンには、**手元から DB につなぐ権限(Pod への接続)も含まれます**。そのため、**使わなくなったら、画面から失効させてください**。(2026 年 12 月より前に作ったトークンには、含まれていません。作り直してください。)
:::

## 準備 3: GitHub に、AI が使える状態で、ログインしておく

アプリを GitHub から自動でビルドするために、`gh`(GitHub の CLI)を使います。

```
gh auth login          # 案内にしたがう
gh auth status         # 「repo」と「workflow」の権限があるか確認
```

足りないときは、`gh auth refresh -s repo -s workflow`(ブラウザで承認)を実行します。

## おすすめ: スキルを入れる

```
launchs skills install
```

AI に、launchs の使い方と、安全の決まりが入ります(入れなくても、下の文章だけで、進められます)。入れたあとは、Claude Code を開き直します。

## AI に頼む

AI(Claude Code など)を、**アプリのフォルダ**で起動して、下の文章を、そのまま貼ります。

````text
あなたは、launchs というサービスに、このフォルダのアプリを、デプロイします。
私は、ターミナルも、サーバーも、あまり分かりません。専門用語は、短く説明してください。
作業は、必ず、次の順で進めてください。

■ ルール
- 最初に `launchs guide` を読み、その決まりにしたがう(スキル launchs、launchs-assess、launchs-deploy、launchs-ops が入っていれば、それにも従う)。結果は `--json` で受け取る。
- コマンドやエラーが分からないときは、推測せず、`launchs help <コマンド>` に出るドキュメントの URL(https://launchs-org.github.io/v2/)を読む。
- 秘密(パスワード、トークン、鍵、.env の値)は、会話にも、ファイルにも、コミットにも、出さない。
  `launchs templates apply` が返す自動生成のパスワードは、ファイルに保存して使い、画面に出さない。
  `launchs templates status` は、パスワードを平文で出すので、使わない。
- 元に戻せない操作(削除、データを消す操作)は、実行する前に、私に確認する。確認が取れるまで `--yes` を付けない。
- 私のアプリのソースを書き換える必要が出たら、書き換える前に、理由を説明して、私に確認する。
- 分からないことは、推測せず、私に聞く。質問は、まとめて、短く。
- 本番で動いている環境には、触らない。鍵やパスワードは、本番のものを流用せず、新しく作る。

■ フェーズ 1: 判断する(ここで「できない」なら、止まる)
1. 接続を確かめる: `launchs whoami --json`、`launchs quota --json`。
2. **イメージを public にできるか(いちばん大事)。**
   - launchs が動かせるのは、公開されたイメージだけ。非公開のレジストリは使えない。
   - `gh repo view --json visibility` でリポジトリが private か確認する。
   - private なら、私に聞く:「ビルドしたプログラムを、誰でも取得できる形(ghcr.io の public)で置いてよいか」。
     だめなら、ここで止まり、代わりの案(リポジトリを public にする、など)を説明する。
   - Dockerfile や .dockerignore を見て、イメージに秘密(鍵、パスワード、.env)が入らないことを確認する。
3. アプリが HTTP(S) で動くものか確認する(DB などは、そのままでは公開できない)。
4. docker-compose や Dockerfile から、構成を表にして、私に見せる:
   サービス名 / ポート / 環境変数 / 必要なファイル(鍵など)/ 依存(DB、Redis)。
   - DB・Redis は、`launchs templates ls` のテンプレートで作れるか。
   - **パスで振り分けるだけのゲートウェイ(nginx、Traefik など)は、デプロイしない。launchs の Ingress のルールで置き換える。**
     アクセス数の制限、パスの書き換えなど、Ingress で置き換えられないものがあれば、私に伝えて、進めるか聞く。
   - **起動に必須のファイル(鍵など)がある場合、環境変数でも渡せるか**を確認する。
     launchs は、ファイルと環境変数を別々に反映し、そのたびに作り直すため、どちらかが欠けると起動に失敗する。
     渡せないなら、ソースの修正が要る(修正してよいか、私に確認する)。
5. `gh auth status` で、`repo` と `workflow` の権限があるか確認する。足りなければ、私に、`gh auth refresh -s repo -s workflow` を頼む。
6. 判断の結果を、「できる / 条件つきでできる / できない」と、理由で、私に報告する。
   同時に、次を、まとめて聞く:
   プロジェクト名 / イメージの置き場所(ghcr.io でよいか)と公開してよいか / DB・Redis も作るか /
   固定のホスト名を付けるか(`名前-run.<launchs のドメイン>`)/ 自動デプロイ(コミットのたびの更新)まで作るか。
   私が答えるまで、フェーズ 2 に進まない。

■ フェーズ 2: デプロイする
1. イメージ: GitHub Actions で、コミットの ID をタグにして、ghcr.io に push する workflow を作り、コミットして push する(push する前に、私に確認する)。
   push のあと、**認証なしで pull できるか**を確かめる。private のままなら、私に、GitHub の画面
   (パッケージ → Package settings → Change visibility → Public)で公開してもらう。
2. DB・Redis: `launchs templates apply` で作る。接続先(他のアプリから使う名前)は、`launchs services get <deployId> --json` の `dnsName` で調べる。
3. アプリ: `launchs deploys create --image <イメージ>:<タグ> --json`(**--wait は付けない**。環境変数が無いと、落ちて、待ちが失敗するため)
   → **すぐに**、環境変数を `launchs deploys env set <id> --file <ファイル> --apply --wait` で入れて、反映する。
   - 作った直後は、環境変数が無くて、アプリが落ちる。「5 分で起動しないと、自動で片づけられる」ので、続けて設定する。
   - 「起動中」や「反映中」は、設定の変更が拒否される(終了コード 5)。`deploys get` で、状態が落ち着くまで待って、やり直す。
4. 公開:
   - アプリが 1 つなら: `launchs services create <id> --port http=<ポート>` → `launchs publish <id> --port <ポート>`。
   - パスで複数のアプリに振り分けるなら: それぞれに Service を作り(出力の `serviceId` を控える)、
     `launchs ingresses rules <ingressId> --rule /auth=<serviceId>:<ポート> --rule /=<serviceId>:<ポート> --apply --wait`
     (長いパスを先に書く。`<ingressId>` は `launchs ingresses create` で作る)。
   - 固定のホスト名: `launchs api POST /projects/<projectId>/ingresses/<ingressId>/domains -d '{"subdomain":"名前"}'`(`名前-run.<launchs のドメイン>` になる)。
5. 確認: 公開 URL の `/health`(なければ、トップ)を `curl` で確かめる。うまくいかなければ、
   `launchs deploys logs <id> --tail 200`、`launchs projects events <プロジェクト>`、`launchs projects tasks <プロジェクト>` で、原因を調べる。
6. 後始末: 失敗して残った deploy や、使わなくなったものがあれば、一覧にして、私に確認してから消す。
7. 最後に、次を、私に報告する: 公開 URL / 作ったもの(deploy、DB など)の一覧 / 私が、あとでやること。

■ フェーズ 3: あとで頼むかもしれないこと(聞かれたら、これにしたがう)
- ログを見る: `launchs deploys logs <id> --tail 200`。
- アプリを更新する: 新しいタグのイメージを push して、`launchs deploys image <id> <イメージ>:<新しいタグ> --apply --wait`(タグは、毎回、違うものにする)。
- DB に、手元からデータを入れる: `launchs forward` を使う。先に `launchs whoami --json` の `canForward` を見る。
  false なら(古いトークンなど)、私に、画面で、「全ての操作」か「Pod への接続だけ」のトークンを発行して、`launchs login` で保存するよう頼む。
  流し込む前に、`pg_dump` でバックアップを取る。パスワードは、環境変数 `PGPASSWORD` で渡す。
  つながらない(ポートは開くのに、データが通らない)ときは、トークンの権限と、forward がサーバーで有効かを、私に確かめてもらう。
- 自動デプロイ(コミットのたびの更新): launchs の画面で、deploy ごとに webhook のトークンを発行する必要がある(私がやる)。
  GitHub のシークレットに、`LAUNCHS_URL` と、そのトークンを登録してもらう。

では、フェーズ 1 から、始めてください。
````

## 頼んだあと

- AI は、**まず判断**して、「できる / 条件つきでできる / できない」を、報告します。できないなら、そこで止まります。
- AI が聞くことに、答えます(分からなければ、「おすすめで」で大丈夫です)。
- **削除などの前には、必ず、あなたに確認が来ます**。「いいよ」と答えるまで、実行されません。
- イメージを public にする操作は、AI にはできません。GitHub の画面で、あなたがやります。
- うまくいかないときは、[困ったとき(FAQ)](faq.md)、[AI に任せて、かんたんにデプロイする](agent-deploy.md)、[CLI の使い方](cli.md)。
