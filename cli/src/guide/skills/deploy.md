---
name: launchs-deploy
description: launchs-assess で「できる」と判断したあと、イメージのビルドから、公開までを行う(CI、DB・Redis、アプリの作成、公開、確認)。Use after launchs-assess says the repository can be deployed.
---

# launchs-deploy — イメージのビルドから、公開まで

前提: `launchs-assess` が「できる」か「条件つきでできる」で、利用者の確認が取れている。基本(`--json`、終了コード、`--yes`、秘密)は `launchs guide agent`、作業の手順は `launchs guide workflows`、失敗は `launchs guide troubleshooting`。`$P` はプロジェクト、`$D` は deploy の ID。

## 1. CI(イメージを作る)

GitHub Actions で、**コミットの SHA をタグにして** ghcr.io に push する(test → build → push。`permissions: packages: write`、`GITHUB_TOKEN`)。

push のあと、**認証なしで pull できるか**を確かめる(ghcr.io のトークン API → manifests)。private なら、利用者に、画面(Package settings → Change visibility)で、public にしてもらう(API ではできない)。

## 2. DB・Redis

```bash
launchs templates apply postgres --set database=app --project $P --json > "$SCRATCH/apply.json"
```

- パスワードは、応答の `values` に入る。**ファイルに保存して使い、会話に出さない**。`templates status` も `values` を出すので、使わない(使うなら、出力を捨てる)。
- 他のアプリから使う名前は、service の `dnsName`(`launchs services get <DB の deploy> --json` で調べる)。

## 3. アプリ

```bash
launchs deploys create --project $P --image ghcr.io/org/app:<SHA> --json   # すぐ、次へ(待たない)
launchs deploys env set $D --file "$SCRATCH/app.env" --apply --wait --json
```

- **作成の直後は、環境変数が無く、Pod が落ちる。「5 分で起動しないと、片づけられる」ので、続けて設定する**(間を空けない)。
- 起動中(`pending`)や反映中(`applying`)は、設定の保存も反映も、断られる(終了コード 5)。`launchs deploys get $D` で、落ち着くまで待って、やり直す。
- **鍵などのファイルは、環境変数で渡す**(アプリが環境変数から読めること。assess で確認済みのはず)。ファイルと環境変数は、別々に反映され、どちらかが欠けると、反映が終わらない。
- 環境変数のファイル(`$SCRATCH/app.env`)は、コミットしない。値は、会話に出さない。本番の鍵は流用せず、新しく作る。

## 4. 公開

- 1 つだけ: `launchs services create $D --port http=8080` → `launchs publish $D --project $P --port 8080`。
- **パスで振り分ける**(gateway の代わり): `launchs ingresses rules <ingressId> --rule /auth=<serviceId>:8081 --rule /=<serviceId>:8080 --apply --wait`(**長いパスを先に**)。 `<ingressId>` は `launchs ingresses create` で作る。`<serviceId>` は、`services create` の出力(deploy の ID ではない)。
- 固定のホスト名: `launchs api POST /projects/<projectId>/ingresses/<ingressId>/domains -d '{"subdomain":"名前"}'`(`名前-run.<ドメイン>`)。付けてよいか、利用者に聞いてある場合だけ。

## 5. 確認

- `curl -fsS https://<url>/health`。
- `launchs deploys logs $D --tail 200`。失敗は、`launchs projects events $P` と `launchs projects tasks $P`。

## 6. 後始末

失敗して残った deploy、volume、使わない gateway は、**利用者に確認してから** `rm --yes`。

## 7. 自動デプロイ(利用者が望んだときだけ)

webhook のトークンは、**画面でしか発行できない**。利用者に頼み、`LAUNCHS_URL` と deploy ごとのトークンを、リポジトリのシークレットに登録してもらう(値は、会話に出さない)。登録するまで、Actions の反映のステップは、**スキップされる**ように書く(シークレットが空なら、何もしない)。

## 初心者への伝え方

利用者は、デプロイやインフラが、初めてかもしれない。**専門用語は、一言で説明する**(イメージ=アプリを動かす部品の箱、deploy=それを動かしているもの、Ingress=URL の入口、環境変数=アプリへの設定の値)。**実行の前に、何をして、何が起きるか(Pod が作り直されて、短く止まる、など)を、先に伝える**。詰まったら、`launchs help <コマンド>` に出る、ドキュメントのリンク(`https://launchs-org.github.io/v2/`)を示す。

## 分からないときは、ドキュメントを調べる

コマンドの使い方が分からない、エラーの意味が分からない、というときは、推測せず、**ドキュメントを読む**。まず `launchs help <コマンド>`(関係するページの URL が出る)と、`launchs guide`。足りなければ、`https://launchs-org.github.io/v2/`(`first-deploy`、`publish`、`env-file`、`database`、`connect`、`cicd`、`faq`、`api` など)を、取得して読む。`launchs commands --json` の `docs` にも、コマンドごとのページが入っている。それでも分からなければ、利用者に聞く。

## 自分で決めてよいこと / 聞くこと

- 決めてよい: workflow のファイル、タグ(SHA)、環境変数のキーの名前、ルールの順番、確認の curl。
- 必ず聞く: 削除(`--yes`)、利用者のシークレットの登録、固定のホスト名、assess で聞いた範囲の外の作成。
