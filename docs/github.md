---
title: "GitHub との連携"
nav: "GitHub との連携"
lead: "GitHub のリポジトリを選ぶだけで公開し、push するたびに自動で入れ替えます。"
crumb: "使い方"
---

## いちばん簡単な方法:リポジトリを選ぶ

聞かれることの理由は、[GitHub から公開するときの「なんで?」](github-why.md)で説明しています。

**public** のリポジトリなら、YAML を書かずに公開できます。

:::steps
1. **[[+ 追加]] → [[デプロイ]] → [[GitHub のリポジトリから]]**

   初回は、GitHub の許可の画面が出ます。許可すると、元の画面に戻ります。

2. **リポジトリを選ぶ**

   ビルドの方法(Dockerfile か、自動の判定)と、アプリのポートは、中身から推測します。違っていれば、直せます。

3. **必要なら、追加する(任意。1 ページに 1 つずつ聞きます)**

   - **好きな名前の URL**: `<名前>-run.<ドメイン>` を足せます(自分で持っているドメインは、まだ使えません)。
   - **データベース**: PostgreSQL、MariaDB、Redis を一緒に作ります。接続先は、環境変数 `DATABASE_URL`(Redis は `REDIS_URL`)で渡ります。
   - **消えない保存先**: 指定したフォルダーのファイルは、再起動や更新をしても残ります。
   - **起動設定**: 環境変数、起動コマンド、引数。

4. **[[公開する]]**

   ビルド → 起動 → URL の発行まで、自動で進みます。画面を閉じても、止まりません。
:::

- リポジトリに `.github/workflows/launchs.yml` を追加するコミットが、1 つ増えます。
- ビルドしたイメージは、**誰でも取得できる状態**で公開されます。秘密の値は、コードに含めないでください。
- 「push したら、自動で更新する」は、デプロイの [[概要]] → [[GitHub と連携]] で、切り替えられます。
- 失敗したときは、コードを直して push すると、続きから進みます。
- 接続の解除は、アカウント設定の [[GitHub]] です。

非公開のリポジトリや、自分で workflow を管理したいときは、下の方法を使います。

## しくみ(自分で workflow を置く方法)

この方法では、launchs は、GitHub のコードを読みません。**GitHub Actions** が、①コードからイメージを作り、②ghcr.io に置き、③launchs に「入れ替えて」と伝えます。その YAML を、画面が作ってくれます。

## 設定の 4 ステップ

デプロイの [[概要]] → [[自動デプロイ(webhook)]] → [[GitHub Actions で自動デプロイ]]。

![デプロイの「概要」にある、自動デプロイ(webhook)](assets/images/deploy-webhook.png)

![「GitHub Actions で自動デプロイ」。4 つの手順で、YAML まで作れる](assets/images/github-actions.png)


:::steps
1. **YAML を作る**

   ビルドの方法(**Railpack**=Dockerfile なし、または **Dockerfile**)、対象のブランチ、ビルドするフォルダ(直下なら `.`)を選んで、YAML を作ります。

2. **GitHub に置く**

   リポジトリの `.github/workflows/launchs-deploy.yml` として、置きます(画面に、GitHub の操作の絵つきの案内があります)。

3. **Secrets を登録**

   GitHub の **Settings → Secrets and variables → Actions** に、`LAUNCHS_URL` と `LAUNCHS_TOKEN` を入れます(値は画面からコピー)。

4. **ghcr を公開**

   最初の実行のあと、パッケージを **Public** にします。非公開のイメージは、まだ取得できません。
:::

## そのあと

- 対象のブランチへの **push で、自動**で動きます。**Actions** タブの [[Run workflow]] で、手動でも動かせます。
- 反映の様子は、[[タスク]]と、デプロイの[[イメージの履歴]]で見られます。

:::note warn つまずきやすいところ
- ghcr のパッケージが非公開 → 取得に失敗します。Public にして、もう一度 push します。
- Organization のパッケージが公開にできない → Organization の **Settings → Packages** で、公開を許可します。
- トークンは、YAML に書かず、**Secrets** に入れます。漏れたら、失効して、発行し直します。
:::

仕組みの詳細と API は [CI/CD をする方法](cicd.md)、[API と自動デプロイ](api.md)。
