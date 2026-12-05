# プルリクエストを、検証環境で試す

1. プルリクエストに `preview` ラベルを付ける。Actions の `preview` が、`pr-<番号>-<SHA>` のイメージを作る。
2. クラスターに届く端末(`kubectl`、`gh`、`docker` が使える)で、`bash deploy/preview.sh on <番号>`。
3. 確かめ終わったら、`bash deploy/preview.sh off`。

`DRY_RUN=1` を付けると、変更せずに、書き換える内容だけを表示する。

## 注意

- **migration は戻らない**(up のみ)。切り替える前に、DB の全体を `~/launchs-backups` に書き出す。列の削除や名前の変更を含む PR は、試さない。
- 検証環境は 1 つなので、同時に試せる PR は 1 つ。
- `off` は、**main の状態**にする(切り替える前の状態ではない)。検証環境が main より古いと、`off` で新しくなる。
- 同期は prune しないので、PR が足した資源は、`off` のあとも残る。
- 新しい Secret や設定が要る PR は、先に用意する。
