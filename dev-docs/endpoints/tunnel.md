[← エンドポイント一覧](README.md)

## tunnel(手元から、deploy の Pod のポートにつなぐ。/tunnel/v1)

設計は [cli.md](../cli.md)。**別のコンテナ `tunnel/`** が受ける。パスは `/api/v1` の外(`/tunnel/v1/…`)。共通のルール(エラー形式、404 など)は [共通ルール](common.md)。**いまは、forward だけ**(exec は、あとから足す)。

### Pod のポートにつなぐ(forward)
- Get: /tunnel/v1/deploy/:deployId/forward?port=3306[&pod=名前](WebSocket にアップグレードする)
- Header: `Authorization: Bearer <ログインの access token か、API トークン(scope shell)>`。**トークンは、URL には載せない**(ログに残るため)。
- Query: `port`(必須。Pod の中のポート。1〜65535)、`pod`(省略可。Pod の名前。省略すると、起動して Ready の Pod のうち、名前順の先頭)
- WebSocket: サブプロトコル `launchs.tunnel.v1`(省略したクライアントも、つなげる)。**バイナリのフレームは、生のバイト列**(チャンネルなし)。どちらかが閉じたら、もう片方も閉じる。1 本の TCP 接続につき、1 本の WebSocket。
- つなぐ先は、**Pod の中の `localhost:port` だけ**(k8s の port-forward)。任意のホストへの中継にはならない。
- アップグレードの**前**のエラー(JSON): 400(ポートが無い、範囲外)、401(認証)、403(API トークンの scope が `shell` でない、対象の外)、404(deploy が無い、他人のもの、指定した Pod がその deploy のものでない)、409(削除の途中、起動している Pod がない)、429(同時の数の上限)、503(機能が止められている)。
- アップグレードの**後**: Pod のポートにつなげなかったとき(アプリが、そのポートで待ち受けていない、など)は、ステータス 1011 で、理由つき(「Pod のポートにつなげませんでした…」)で閉じる。
- 同時に持てる数は、**1 人につき 20(この tunnel の 1 つあたり)**、1 回の最長は **8 時間**。25 秒ごとに ping を送る(Cloudflare は、約 100 秒の無通信で切るため)。
- 記録: 始まりに 1 行(`tunnel_sessions`)、終わりに、日時・流れた量・理由(`client`、`pod_closed`、`max_duration`、`server_shutdown`、`pod_unreachable`、`server_error`)を足す。流れた中身は、記録しない。

### ヘルスチェック
- Get: /healthz → 200(`ok`)
