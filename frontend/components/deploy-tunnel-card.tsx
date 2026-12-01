"use client"

import { useState } from "react"
import { api } from "@/lib/api"
import { defaultLocalPort, tunnelUrl, websocatCommand } from "@/lib/tunnel-command"
import { docsUrl } from "@/lib/docs"
import type { ApiTokenCreateResponse } from "@/lib/types"
import { CopyButton } from "@/components/api-token-section"
import { Modal } from "@/components/ui-kit"

/** 有効期間(日)。shell のトークンは、90 日までなので、短めにする。 */
const TOKEN_DAYS = 30

/**
 * deploy の「手元からつなぐ」の欄。DB など、アプリのポートに、自分のパソコンからつなぐための、コマンドを作る。
 *
 * 流れ: ポートを決める → [つなぐコマンドを作る] で、この deploy だけにつなげるトークン(scope shell。30 日)を発行する
 * → コマンドを見せる(トークンは、このときだけ表示。あとからは、見られない)。
 *
 * @param props.deployId 対象の deploy の ID。
 */
export function DeployTunnelCard({ deployId }: { deployId: string }) {
  // つなぎたい Pod のポート(例: MySQL は 3306)と、手元で待ち受けるポート。
  const [remotePort, setRemotePort] = useState("3306")
  const [localPort, setLocalPort] = useState("13306")
  const [busy, setBusy] = useState(false)
  const [message, setMessage] = useState("")
  const [issuedToken, setIssuedToken] = useState<string | null>(null)
  const origin = typeof window === "undefined" ? "" : window.location.origin
  const remoteNumber = Number(remotePort)
  const localNumber = Number(localPort)
  const valid = Number.isInteger(remoteNumber) && remoteNumber >= 1 && remoteNumber <= 65535 && Number.isInteger(localNumber) && localNumber >= 1024 && localNumber <= 65535

  /** この deploy だけにつなげるトークンを発行して、コマンドを見せる。 */
  async function issue() {
    setBusy(true)
    setMessage("")
    try {
      const result = await api.post<ApiTokenCreateResponse>("/api/v1/api-tokens", { name: `手元から接続 ${deployId.slice(0, 15)}`, scope: ["shell"], deploys: [deployId], expiresInDays: TOKEN_DAYS })
      setIssuedToken(result.token)
    } catch (issueError) {
      setMessage(issueError instanceof Error ? issueError.message : "発行できませんでした")
    } finally {
      setBusy(false)
    }
  }

  // 発行したトークンで作る、コマンドと例。
  const options = issuedToken ? { origin, deployId, remotePort: remoteNumber, localPort: localNumber, token: issuedToken } : null
  const command = options ? websocatCommand(options) : ""
  const mysqlExample = `mysql -h 127.0.0.1 -P ${localPort} -u root -p`
  // CLI(launchs)を入れている人向けの、同じ意味のコマンド(環境変数で、接続先とトークンを渡す)。
  const cliCommand = options ? `export LAUNCHS_URL=${origin}\nexport LAUNCHS_TOKEN=${options.token}\nlaunchs forward ${deployId} ${localPort}:${remotePort}` : ""

  return (
    <div className="card pad col" style={{ gap: 12 }}>
      <div className="row"><h2 className="h2 grow">手元からつなぐ</h2></div>
      <div className="mut" style={{ fontSize: 13 }}>自分のパソコンから、このアプリのポート(DB など)に、つなぎます。データの移行や、DB のツール(TablePlus など)でつなぐときに使います。<a href={docsUrl("connect")} target="_blank" rel="noopener noreferrer" style={{ textDecoration: "underline" }}>くわしい使い方</a></div>
      <div className="row" style={{ gap: 12, flexWrap: "wrap" }}>
        <label className="lbl" style={{ flex: "1 1 180px" }}>アプリのポート(MySQL は 3306)<input className="inp mono" inputMode="numeric" value={remotePort} onChange={(event) => { setRemotePort(event.target.value); const next = Number(event.target.value); if (Number.isInteger(next) && next >= 1 && next <= 65535) setLocalPort(String(defaultLocalPort(next))) }} /></label>
        <label className="lbl" style={{ flex: "1 1 180px" }}>手元のポート<input className="inp mono" inputMode="numeric" value={localPort} onChange={(event) => setLocalPort(event.target.value)} /></label>
      </div>
      {message && <div className="err" role="alert">{message}</div>}
      <button className="btn primary" type="button" style={{ alignSelf: "flex-start" }} disabled={busy || !valid} onClick={() => void issue()}>つなぐコマンドを作る</button>
      {issuedToken && options && (
        <Modal wide title="つなぐコマンド" description="このコマンドを、自分のパソコンで実行すると、手元のポートが、アプリのポートにつながります。" onClose={() => setIssuedToken(null)}
          footer={<button className="btn primary" type="button" onClick={() => setIssuedToken(null)}>保存したので閉じる</button>}>
          <div className="col" style={{ gap: 16 }}>
            <div className="note" style={{ padding: "12px 14px", background: "var(--panel2)", borderRadius: 8, fontSize: 13.5 }}>
              <b>トークンは、このときだけ表示されます。</b><div className="mut">このコマンドには、{TOKEN_DAYS} 日間、この deploy にだけつなげるトークンが入っています。パスワードと同じ秘密なので、他の人に見せないでください。あとから、アカウント設定の「API トークン」で、失効できます。</div>
            </div>
            <div className="col" style={{ gap: 6 }}>
              <div className="row"><b style={{ fontSize: 13 }}>CLI(launchs)を入れている場合は、これだけ</b><span className="grow" /><CopyButton text={cliCommand} label="コマンドをコピー" /></div>
              <pre className="codebox" style={{ whiteSpace: "pre-wrap", wordBreak: "break-all", margin: 0 }}>{cliCommand}</pre>
              <div className="faint" style={{ fontSize: 12.5 }}>CLI は、アカウント設定の「CLI と AI から使う」から、入れられます。入れていない場合は、下の websocat で、つなげます。</div>
            </div>
            <div className="col" style={{ gap: 6 }}>
              <b style={{ fontSize: 13 }}>① websocat をインストールする(最初の 1 回だけ)</b>
              <div className="mut" style={{ fontSize: 13 }}>WebSocket を、手元のポートにつなぐ、小さなツールです。Mac は <span className="mono">brew install websocat</span>。Windows や Linux は、<a href="https://github.com/vi/websocat/releases" target="_blank" rel="noopener noreferrer" style={{ textDecoration: "underline" }}>配布ページ</a>から取れます。</div>
            </div>
            <div className="col" style={{ gap: 6 }}>
              <div className="row"><b style={{ fontSize: 13 }}>② つなぐ(このウィンドウは、つないでいる間、開いたままにします。止めるときは Ctrl+C)</b><span className="grow" /><CopyButton text={command} label="コマンドをコピー" /></div>
              <pre className="codebox" style={{ whiteSpace: "pre-wrap", wordBreak: "break-all", margin: 0 }}>{command}</pre>
            </div>
            <div className="col" style={{ gap: 6 }}>
              <div className="row"><b style={{ fontSize: 13 }}>③ 別のウィンドウから、手元のポートにつなぐ</b><span className="grow" /><CopyButton text={mysqlExample} /></div>
              <pre className="codebox" style={{ margin: 0 }}>{mysqlExample}</pre>
              <div className="faint" style={{ fontSize: 12.5 }}>データを流し込むときは、<span className="mono">mysql -h 127.0.0.1 -P {localPort} -u root -p データベース名 &lt; dump.sql</span>。接続先: <span className="mono">{tunnelUrl(options)}</span></div>
            </div>
          </div>
        </Modal>
      )}
    </div>
  )
}
