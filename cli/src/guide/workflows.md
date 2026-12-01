# よくある作業の手順

下の例は、全て `--json` を付ける前提です(読みやすさのため、省いてあります)。`$P` はプロジェクト、`$D` は deploy の ID です。

## 状況を知る

```bash
launchs whoami
launchs quota                                   # 上限と使用量
launchs projects ls
launchs deploys ls --project $P                 # 状態、台数、イメージ
launchs deploys get $D                          # 詳細(config、pending_*、pods、logPods)
```

## 最初に(デプロイを頼まれたら)

1. **このリポジトリが、動かせるかを判断する**(スキル `launchs-assess`)。イメージを public にできなければ、ここで止まる。
2. 動かせるなら、ビルドから公開まで(スキル `launchs-deploy`)。
3. 動き出したあとの、ログ、更新、DB への接続は、スキル `launchs-ops`。

## アプリを動かして、公開する

```bash
launchs projects create my-app                                     # 無ければ
launchs deploys create --project my-app --image nginx:1.27 --wait  # active まで待つ。出力の deployId を使う
launchs publish $D --project my-app --port 80                      # Service → Ingress → ルール → 反映。出力の url が、公開の URL
```

- **作成の直後は、環境変数が無く、Pod が落ちる(5 分で起動しないと、片づけられる)**。必要な環境変数があるなら、作ってすぐ、`deploys env set … --apply --wait`。
- **パスで振り分ける**(gateway の代わり): `launchs services create $D --port http=8080` を、deploy ごとにしてから、`launchs ingresses rules <ingressId> --rule /auth=<serviceId>:8081 --rule /=<serviceId>:8080 --apply --wait`(長いパスを先に)。
- `publish` が、途中で失敗したら、出力された `ingressId` と `serviceId` で、続きをやり直す(`launchs ingresses rules …`、`--ingress` を付けて `publish`)。
- 公開の URL は、`https://形容詞-色-動物.ベースドメイン`(自動)。自分の名前のホスト名は、画面の Ingress の「ホスト名」で足せる(API は `launchs guide api`)。

## 環境変数を変える

```bash
launchs deploys env ls $D --mask                                    # 値を伏せて、キーを見る
launchs deploys env set $D PORT=8080 MODE=production --apply --wait # 足す・変える(同じキーは上書き)。Pod が作り直される
launchs deploys env set $D --file .env.production --apply --wait     # .env ファイルから
launchs deploys env unset $D OLD_KEY --apply --wait
```

- `--apply` を付けないと、反映待ちとして保存するだけ。あとで `launchs deploys apply $D`。やめるなら `launchs deploys discard $D`。
- **秘密(パスワードなど)は、コマンドラインに書かず、`--file` か `-f -`(標準入力)で渡す**。会話に、値を出さない。

## イメージを更新する(デプロイ)

```bash
launchs deploys image $D ghcr.io/org/app:abc1234 --apply --wait
```

- いまと同じイメージなら、`changed: false` で、何も起きない。
- 失敗(終了コード 7)したら、元のイメージで動き続けている。`launchs deploys logs $D` と `launchs projects tasks $P` で理由を見て、直して、もう一度。直せなければ、`launchs deploys discard $D` で、反映待ちを捨てる。
- push のたびに、自動で更新したいなら、GitHub Actions など(画面の「Claude に頼む」や、docs の「CI/CD」)。

## 台数を変える・止める

```bash
launchs deploys scale $D 3 --wait     # 0〜5 台
launchs deploys scale $D 0 --wait     # 止める(消えない。1 以上に戻せば、動く)
```

## ログを見る・原因を調べる

```bash
launchs deploys get $D                # status、pods、config.pending_*
launchs deploys logs $D --tail 200    # 最初の Pod の、最後の 200 行(--pod で Pod を指定)
launchs projects events $P            # k8s の出来事(イメージを取れない、など)
launchs projects tasks $P             # 操作の履歴。失敗の理由
launchs deploys metrics $D --range 1h # CPU・メモリ・再起動
```

## テンプレートから作る(DB など)

```bash
launchs templates ls
launchs templates get postgres                       # 変数の名前、型、必須、既定値
launchs templates apply postgres --set database=app --project $P   # 受け付けるだけ(非同期)
launchs templates status <applyId> --project $P      # 進み具合
```

- 返ってきた `values` に、**自動生成されたパスワード**が入る。会話に出さず、利用者に「画面で確認してください」と伝える。
- 途中で失敗したら、そこで止まり、作れたものは残る。理由は `launchs projects tasks`。

## 手元から、DB などのポートにつなぐ(データの流し込み)

```bash
# つないだ状態で、コマンドを 1 つ実行して、終わったら、つなぎも閉じる(AI 向け)
launchs forward $D 3306 -- mysql -h '{host}' -P '{port}' -u root -p"$PASSWORD" app < dump.sql
```

- 必要な権限は、scope `shell` のトークン(画面の deploy の「手元からつなぐ」で、その deploy だけにつなげるものを作れる)。以前に作った `write` だけのトークンでは、つなげない。画面の「全ての操作」は、shell も含む。
- `{host}` と `{port}` は、手元のアドレスとポートに置き換わる。コマンドの終了コードが、そのまま、CLI の終了コードになる。
- 流し込む前に、**元のデータのバックアップを取る**。パスワードは、コマンドラインに書かず、環境変数で渡す。
- ダンプの作り方(元のサーバーで): `mysqldump --single-transaction --routines --triggers --set-gtid-purged=OFF -u … -p DB名 > dump.sql`。MySQL と MariaDB の版の違いで、流し込めないことがある。

## 削除(元に戻せない。利用者に確認してから)

```bash
launchs deploys rm $D --yes --wait                      # Service も消える。ボリュームは残る
launchs ingresses rm <ingressId> --project $P --yes
launchs volumes rm <volumeId> --project $P --yes        # データも消える
launchs projects rm my-app --yes                        # 中の全てが消える
```

## 専用のコマンドが無い操作

```bash
launchs api GET  /deploy/$D/service
launchs api PUT  /deploy/$D/tags -d '{"tags":["web","prod"]}'
launchs api PUT  /deploy/$D/mounts -d '{"mounts":[{"volumeId":"volume-…","mountPath":"/data"}]}'
launchs api POST /deploy/$D/mounts/apply
```

仕様は `launchs guide api`、くわしくは docs/api.md(`https://launchs-org.github.io/v2/api.html`)。
