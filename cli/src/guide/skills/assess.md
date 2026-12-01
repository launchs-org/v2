---
name: launchs-assess
description: デプロイを始める前に、このリポジトリが launchs で動かせるかを判断する。「launchs にデプロイして」と言われたら、最初に使う。判断が「できない」なら、デプロイの作業には進まない。Use first when asked to deploy a repository to launchs.
---

# launchs-assess — 最初に、動かせるかを判断する

**結果は、表にして、利用者に見せる。「できない」なら、ここで止まる(launchs-deploy に進まない)。** コマンドの基本(`--json`、終了コード、`--yes`)は `launchs guide agent`。

## 判断の順番

### 1. イメージを公開できるか(最重要)

launchs が動かせるのは、**公開されたイメージだけ**(非公開のレジストリは使えない)。プライベートのリポジトリでも、イメージを ghcr.io などで **public にできなければ、デプロイできない**。

- `gh repo view --json visibility,isPrivate` で見る。private なら、**利用者に聞く**:「イメージを public にしてよいか(ソースは入らないが、ビルドしたバイナリは、誰でも取得できる)」。
- だめなら、そこで止める。代わりの案を示す(リポジトリかイメージを public にする、Docker Hub の public など)。
- Dockerfile に、秘密(鍵、パスワード、`.env`)を焼き込んでいないか確かめる。焼き込んでいたら、公開してはいけない(直す案を示す)。

### 2. HTTP のアプリだけか

公開(URL)にできるのは、HTTP(S) だけ。DB、gRPC、TCP は公開できない(手元からは `launchs forward`)。

### 3. 構成を洗い出す

docker-compose などから、サービス、ポート、環境変数、マウントするファイル、依存を、表にする。

- **DB・Redis**: `launchs templates ls --json` で作れるか。DB を複数作る構成は、テンプレートでは作れないことがある。
- **gateway(nginx、Traefik など)**: パスで振り分けるだけなら、**デプロイしない。Ingress のルールで置き換える**(`ingresses rules --rule /auth=…`)。置き換えられないもの(アクセス数の制限、rewrite、ヘッダーの付け替え、IP の判定)は、**利用者に確認する**。
- **起動に必須のファイル(鍵、設定)**: アプリが、**環境変数からも読めるか**確かめる。launchs は、ファイルと環境変数を、別々に反映し、Pod が作り直される。どちらかが欠けると、起動に失敗して、反映が終わらない。読めないなら、**アプリの修正が要る**(修正してよいか、利用者に確認する)。

### 4. launchs 側の準備

`launchs whoami --json`(つながるか、トークンの scope)、`launchs quota --json`(deploy、volume、スペックごとの上限)で、足りるか見る。足りなければ、利用者に伝える。

### 5. gh の権限(CI/CD で ghcr.io に push するとき)

`gh auth status` で確かめ、足りなければ、利用者に頼む。

- `repo`、`workflow`: workflow の追加、push、シークレットの登録。
- ghcr.io への push は、Actions の `GITHUB_TOKEN`(`permissions: packages: write`)で足りる。**手元の gh に `write:packages` は要らない**。手元から `docker push` するときだけ、`gh auth refresh -s write:packages`(ブラウザの認証。AI は実行できない)。
- パッケージの公開状態を `gh api` で見るには `read:packages`。認証なしの pull(ghcr.io のトークン API → manifests)でも確かめられる。
- **パッケージを public にする操作は、API ではできない**。GitHub の画面(Package settings → Change visibility)で、利用者がやる。
- 組織のリポジトリは、組織の設定で、パッケージの作成や公開が制限されていることがある。

## 出力

「**デプロイできる / 条件つきでできる / できない**」と、理由、利用者の作業、確認事項の一覧。

## 利用者に聞く(最後に、まとめて)

プロジェクト名 / イメージの置き場所と、公開してよいか / デプロイの範囲(DB・Redis も作るか)/ **既存の本番に触らない前提でよいか** / 秘密の渡し方(本番の鍵は流用せず、新しく作る)/ アプリを書き換えてよいか / 固定のホスト名を付けるか / 自動デプロイ(CI/CD)まで作るか / アクセス数の制限などを、Ingress で置き換えられないが、よいか。

## 初心者への伝え方

利用者は、デプロイやインフラが、初めてかもしれない。**専門用語は、一言で説明する**(イメージ=アプリを動かす部品の箱、deploy=それを動かしているもの、Ingress=URL の入口、環境変数=アプリへの設定の値)。**実行の前に、何をして、何が起きるか(Pod が作り直されて、短く止まる、など)を、先に伝える**。詰まったら、`launchs help <コマンド>` に出る、ドキュメントのリンク(`https://launchs-org.github.io/v2/`)を示す。

## 分からないときは、ドキュメントを調べる

コマンドの使い方が分からない、エラーの意味が分からない、というときは、推測せず、**ドキュメントを読む**。まず `launchs help <コマンド>`(関係するページの URL が出る)と、`launchs guide`。足りなければ、`https://launchs-org.github.io/v2/`(`first-deploy`、`publish`、`env-file`、`database`、`connect`、`cicd`、`faq`、`api` など)を、取得して読む。`launchs commands --json` の `docs` にも、コマンドごとのページが入っている。それでも分からなければ、利用者に聞く。

## 自分で決めてよいこと / 聞くこと

- 決めてよい: 読むだけの調査(`gh repo view`、`launchs whoami`、`quota`、ファイルを読む)、表の作り方。
- 必ず聞く: 上の確認事項、イメージの公開、アプリの書き換え、既存の資源に触ること、削除。
- 秘密は、会話・ファイル・コミットに出さない。
