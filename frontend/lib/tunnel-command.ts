// 手元から、deploy の Pod のポートにつなぐための、コマンドの文章を作る(tunnel の forward。dev-docs/cli.md)。
// 自作の CLI ができるまでは、既存のツール websocat(WebSocket を、手元の TCP のポートにつなぐ)を使う。

/** 手元で待ち受けるポートの、既定の番号(つなぎたい Pod のポートと、重ならないようにずらす)。 */
export function defaultLocalPort(remotePort: number): number {
  // 1024 未満は、特権が要るので、使わない。10000 を足して、65535 を超えるときは、そのままの番号に戻す。
  return remotePort < 1024 || remotePort + 10000 > 65535 ? remotePort : remotePort + 10000
}

/** コマンドを作るための材料。 */
export type TunnelCommandOptions = {
  /** launchs の URL(例: https://launchs.example.com。末尾の / なし)。 */
  origin: string
  /** つなぐ deploy の ID。 */
  deployId: string
  /** Pod の中のポート番号。 */
  remotePort: number
  /** 手元で待ち受けるポート番号。 */
  localPort: number
  /** API トークン(scope shell)。 */
  token: string
}

/**
 * 接続用の WebSocket の URL を作る(http を ws に、https を wss に替える)。
 *
 * @param options 材料。
 * @returns wss://…/tunnel/v1/deploy/<deploy>/forward?port=<ポート> の形の URL。
 */
export function tunnelUrl(options: Pick<TunnelCommandOptions, "origin" | "deployId" | "remotePort">): string {
  // 入口の URL の、http(s) を ws(s) に替える。
  const socketOrigin = options.origin.replace(/^http/, "ws")
  return `${socketOrigin}/tunnel/v1/deploy/${encodeURIComponent(options.deployId)}/forward?port=${options.remotePort}`
}

/**
 * 手元のポートを、Pod のポートにつなぐ、websocat のコマンドを作る。
 *
 * @param options 材料。
 * @returns 1 行のコマンド(つないだままにする。止めるときは Ctrl+C)。
 */
export function websocatCommand(options: TunnelCommandOptions): string {
  // 127.0.0.1 だけで待ち受ける(同じネットワークの他の機械から、つなげないように)。
  return `websocat --binary -H='Authorization: Bearer ${options.token}' tcp-l:127.0.0.1:${options.localPort} '${tunnelUrl(options)}'`
}
