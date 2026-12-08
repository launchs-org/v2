# うまくいかないとき

まず、`launchs <コマンド> --json` の、標準エラーの `kind` と `exitCode` を見る(`launchs guide agent` の、終了コードの表)。

## つながらない・認証できない(終了コード 3、6)

- `launchs whoami --json` で、接続先とトークンの種類を確かめる。`not_logged_in` なら、`LAUNCHS_URL` と `LAUNCHS_TOKEN` を設定する。
- 3(`unauthorized`/`forbidden`): トークンが失効している、期限切れ、scope が足りない、対象のプロジェクトや deploy の外、のどれか。利用者に、画面の「アカウント設定 → API トークン」で、確かめてもらう。
- 6(`network`/`service_unavailable`): URL の間違い、ネットワーク、サーバーの停止。機能が無効(503)のこともある(API トークン、アクセスログの転送、forward などは、サーバー側で有効にする必要がある)。

## 作ったのに動かない(status が failed、または pending のまま)

1. `launchs deploys get $D --json` — `status`、`pods`、`config.pending_*` を見る。
2. `launchs deploys logs $D --tail 200` — アプリの出力。必須の環境変数が足りない、ポートが違う、が多い。
3. `launchs projects events $P` — イメージを取れない(名前の間違い、非公開)、スペックに対して重い、など。
4. `launchs projects tasks $P` — 操作の履歴と、失敗の理由。
5. 作成後、5 分で起動しないと、自動で失敗になり、片づけられる。直して、作り直す。
6. 落ちては立ち上がる状態が 10 分続くと、自動で台数が 0 になる(`scaled_zero`)。原因を直してから、`launchs deploys scale $D 1`。

## 反映が終わらない・失敗する(終了コード 7)

- 失敗しても、**動いていたものは、元の値のまま**。`deploys get` の `config.pending_*` に、反映待ちが残る。直して、もう一度 `apply` するか、`discard` で捨てる。
- 反映中(`applying`)は、他の変更が 409。終わるのを待つ(`launchs deploys wait $D`)。

## 409(終了コード 5)

- 反映中・削除中・起動中の操作、同じ名前の重複、上限(クォータ)超過。`launchs deploys get`、`launchs quota` で確かめる。少し待って、やり直す。

## 公開した URL が開かない

- Service のポートが、アプリの待ち受けのポートと、合っているか(`launchs services get $D`)。
- Ingress のルールが空でないか、反映済みか(`launchs ingresses get <id> --project $P` の `rules`、`status`)。
- アプリが HTTP で待ち受けているか(DB など、HTTP でないものは、公開できない。手元からは `forward`)。

## forward がつながらない

- トークンに scope `shell` があるか(以前に作った `write` だけのトークンでは、つなげない。`launchs whoami` の `canForward`)。対象の deploy が、トークンの範囲内か。
- deploy が起動しているか(Pod が無いと、409)。アプリが、そのポートで待ち受けているか(「Pod のポートにつなげませんでした」)。
- 手元のポートが、他で使われていないか(ローカルのポートを省くか、別の番号にする)。
- 1 人 20 本まで、1 回 8 時間まで(切れたら、つなぎ直す)。
- **つなげないときは、つなぐ前に、理由が出る**(終了コード 3=権限、4=deploy が無い・tunnel が無効の可能性、5=Pod が起動していない、6=tunnel が止まっている)。`launchs whoami --json` の `scope` と `canForward` で、いまのトークンで forward できるかを、先に確かめられる。
- `canForward` が false なら(以前に作った「全ての操作」のトークンなど)、scope `shell` を含むトークンが要る(画面で、「全ての操作」か「Pod への接続だけ」を、作り直す。deploy の「手元からつなぐ」でも発行できる。有効期間は、無期限にもできる)。**利用者が、トークンをファイル(0600)に保存したら、forward のときだけ、`LAUNCHS_TOKEN="$(cat <ファイル>)" launchs forward …` と、環境変数で上書きする**(普段のトークンは、そのまま。設定ファイルの `launchs login` を、書き換えない。トークンの値は、会話に出さない)。
- つなげたあとで、データが通らないときは、標準エラーに `forward: …` と、理由が出る。

## 起動しない・反映が終わらない(ファイルと環境変数)

- ファイル(ConfigMap のマウントなど)と環境変数は、別々に反映され、Pod が作り直される。**起動に必須のファイルが無い、または、環境変数が足りない**と、起動に失敗して、反映が終わらない。アプリが環境変数からも読めるなら、環境変数で渡す。読めないなら、アプリの修正が要る(利用者に確認する)。

## それでも、分からないとき

- 利用者に、状況(コマンド、`kind`、`message`、`status`)を、秘密を除いて、伝える。
- 利用者向けのドキュメント: `https://launchs-org.github.io/v2/`(「困ったとき」)。
