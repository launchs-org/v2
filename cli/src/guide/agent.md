# launchs CLI — AI エージェント向けの基本

launchs は、アプリ(コンテナ)を動かして、インターネットに公開するサービスです。この CLI(`launchs`)で、画面でできることは、ほぼ全て行えます。専用のコマンドが無い操作は、`launchs api` で、全ての API に届きます。

**最初に知っておくこと: launchs が動かせるのは、公開されたイメージだけです**(非公開のレジストリは使えない)。プライベートのリポジトリでも、イメージを ghcr.io などで public にできなければ、デプロイできません。公開できるのは HTTP(S) のアプリだけです。デプロイを頼まれたら、作る前に、必ず、これを確かめます(スキル `launchs-assess`)。

あなた(AI)は、これを読んでから、作業を始めてください。**利用者は、デプロイやインフラに、初めて触る人かもしれません。専門用語(イメージ、Pod、Ingress、環境変数など)は、一言で説明し、次に何をするか、何が起きるかを、先に伝えてください。迷ったら、利用者のために、画面ではなく、ドキュメントのリンク(`launchs help` に出る)を示してください。**

## 守ること(最初に)

1. **結果は `--json` で受け取る**(環境変数 `LAUNCHS_JSON=1` でも同じ)。人向けの表を、読み取らない。エラーは、標準エラーに `{"error":{"kind","message","exitCode"}}` で出る。
2. **元に戻せない操作の前に、必ず、利用者に確認する**。`launchs commands --json` で `"destructive": true` のものが、それ(`projects rm`、`deploys rm`、`volumes rm`、`ingresses rm`、`services rm`)。確認が取れるまで、`--yes` を付けない。`launchs api DELETE …` も、同じ扱い。
3. **秘密を、会話や、ファイルや、コミットに、書かない**。次のものが、対象:
   - API トークン(`lkt_…`)。画面の「アカウント設定 → API トークン」で、利用者が作る。あなたは、環境変数 `LAUNCHS_URL` と `LAUNCHS_TOKEN` から受け取る(ファイルに保存しない)。コマンドラインの `--token` は、履歴に残るので、使わない。
   - 環境変数の値、テンプレートが自動生成したパスワード(`templates apply` の `values`)。利用者に、「画面で確認してください」と案内する。ログも、秘密が入っていることがある。
4. **変更は、小さく、確かめながら**。反映(`apply`)は、Pod が作り直される(短い間、つながらないことがある)。変える前に、`deploys get` で、いまの状態を見る。
5. **状態を待つ**。反映や作成は、非同期。`--wait` を付けるか、`deploys wait` で待つ。待ちの失敗は、終了コード 7。
6. **分からないことは、推測せず、利用者に聞く**(どのプロジェクトか、どのイメージか、など)。

## 分からないときは、ドキュメントを調べる

コマンドの使い方が分からない、エラーの意味が分からない、というときは、推測せず、**ドキュメントを読む**。まず `launchs help <コマンド>`(関係するページの URL が出る)と、`launchs guide`。足りなければ、`https://launchs-org.github.io/v2/`(`first-deploy`、`publish`、`env-file`、`database`、`connect`、`cicd`、`faq`、`api` など)を、取得して読む。`launchs commands --json` の `docs` にも、コマンドごとのページが入っている。それでも分からなければ、利用者に聞く。

## スキルとしてインストールする

利用者が Claude Code を使っているなら、`launchs skills install`(自分の全てのプロジェクト)か、`launchs skills install --scope project`(いまのフォルダ。チームで共有)で、このガイドの要点と、段階ごとの 3 つのスキル(`launchs-assess`=デプロイの前に、動かせるかを判断する / `launchs-deploy`=ビルドから公開まで / `launchs-ops`=ログ、調査、更新、DB への接続)を、スキルとして入れられる。CLI を更新したあとは、`--force` で更新する。**利用者の許可なしに、実行しない**(ファイルを置く操作)。

## 認証と対象

```bash
export LAUNCHS_URL=https://launchs.example.com     # launchs の URL
export LAUNCHS_TOKEN=lkt_…                           # 利用者が発行した API トークン
launchs whoami --json                                # つながること、トークンの種類を確かめる
```

- トークンの権限(scope): `read`(読むだけ)、`write`(全ての操作。画面の「全ての操作」は、`shell` も含めて発行されるが、以前のトークンは `write` だけ)、`deploy:image`(イメージの更新だけ)、`shell`(`forward` だけ)。**足りないと、終了コード 3**。必要な権限を、利用者に伝えて、トークンを作り直してもらう。
- プロジェクトは、`--project <名前か ID>`(環境変数 `LAUNCHS_PROJECT`)で指定する。`launchs projects use <名前>` で既定にもできる。
- deploy、Ingress、ボリュームは、**ID**(`deploy-…`、`ingress-…`、`volume-…`)で指す。`ls` で調べる。

## コマンドを調べる

```bash
launchs commands --json     # 全てのコマンド、オプション、例、destructive、終了コードの一覧(機械が読める)
launchs help <コマンド>      # 1 つのコマンドの使い方
launchs guide workflows      # よくある作業の手順
launchs guide api            # API の早見表(launchs api で呼ぶ)
launchs guide troubleshooting
```

## 終了コード

| コード | 意味 | 次の一手 |
|---|---|---|
| 0 | 成功 | |
| 1 | その他の失敗(サーバーの内部のエラーなど) | 少し待って、やり直す。続くなら、利用者に伝える |
| 2 | 使い方の間違い(サーバーには、何も送っていない) | メッセージ通りに直す |
| 3 | 認証・権限(未ログイン、トークンが無効、権限不足) | トークンと scope、対象のプロジェクトを確かめ、利用者に伝える |
| 4 | 対象が無い(他の人のものも、これ) | ID を、`ls` で確かめる |
| 5 | いまの状態に合わない(反映中、重複、上限超過) | `deploys get` で状態を見て、待ってから、やり直す。上限は `quota` |
| 6 | つながらない、機能が使えない | URL とネットワークを確かめる。続くなら、利用者に伝える |
| 7 | 待っていた操作が、失敗か、時間切れ(`--wait`) | `projects tasks` と `deploys logs` で、理由を調べる |
| 8 | サーバーが、入力を受け付けなかった(400) | メッセージ(日本語)を読んで、値を直す |

エラーの `kind` は、サーバーのエラーの code(`not_found`、`conflict`、`invalid_request`、`unauthorized`、`forbidden`、`service_unavailable`)か、CLI の種類(`usage`、`confirmation_required`、`wait_failed`、`wait_timeout`、`not_logged_in`、`network`)。**`confirmation_required` は、`--yes` が無いために、断られたもの**(元に戻せない操作。利用者に確認してから、`--yes` を付けて、やり直す)。**分岐には、`message` ではなく、`kind` と `exitCode` を使う**。

## 出力の形

- 一覧(`ls`)は、JSON の配列。1 つの取得(`get`)は、サーバーの応答の JSON のまま。
- 操作(`create`、`apply` など)は、サーバーの応答か、`{"deployId": …, …}` の形。`--wait` を付けると、最後の状態(deploy の詳細)を返す。
- 日時は、JST の ISO 8601(`2026-11-22T20:00:00+09:00`)。

## 状態(status)の読み方

| status | 意味 |
|---|---|
| `pending` | 作成を受け付け、起動を確認中 |
| `applying` | 反映中(5 分で終わらなければ `failed`) |
| `active` | 稼働中 |
| `scaled_zero` | 台数が 0(失敗ではない) |
| `failed` | 失敗。**元の値のまま動いていることが多い**。`pods` と `logs` を見る |
| `deleting` / `delete_failed` | 削除中 / 削除に失敗 |

## 大事な性質

- **「保存 → 反映」の 2 段階**。設定の変更(環境変数、マウント、Service のポート、Ingress のルールなど)は、まず「反映待ち」として保存され、`apply` で、初めて実際に反映される。`--apply` を付けると、続けて行う。
- **イメージのタグは、毎回、違うものにする**(コミットの ID など)。`latest` のまま更新しても、変わったと判断されず、更新されない。
- **同じ内容の送信は、何も起きない**(何度、呼んでも安全。`changed: false`)。
- **上限(クォータ)がある**。作る前に `launchs quota --json`。超えると、終了コード 5。
- 公開できるのは、**HTTP(S) のアプリだけ**。イメージは、**公開されたものだけ**(非公開のレジストリは、まだ)。
- **gateway(nginx、Traefik など)は、デプロイしない。Ingress のルールで置き換える**(パスで振り分けるだけなら。`launchs ingresses rules <id> --rule /api=<serviceId>:8080 --rule /=<serviceId>:3000`。長いパスを先に)。アクセス数の制限、rewrite、ヘッダーの付け替え、IP の判定は、置き換えられない。利用者に確認する。
- **ファイルと環境変数は、別々に反映される**(どちらも、Pod が作り直される)。起動に必須のファイル(鍵、設定)があるなら、アプリが環境変数からも読めるようにして、環境変数で渡す。どちらかが欠けると、起動に失敗して、反映が終わらない。
- **作成した直後は、環境変数が無く、Pod が落ちる。5 分で起動しないと、片づけられる**。作ったら、続けて、環境変数を設定する。起動中・反映中の設定は、断られる(終了コード 5)ので、`deploys get` で待って、やり直す。
