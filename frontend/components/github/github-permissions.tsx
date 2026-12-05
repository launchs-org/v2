"use client"

import { useState } from "react"
import { api } from "@/lib/api"
import { messageOf } from "@/lib/github"

/**
 * GitHub の許可を変えるための欄。organization のリポジトリを使うときや、許可をやり直すときに使う。
 *
 * ウィザードの最初のページと、アカウント設定の「GitHub」で使う。
 *
 * @param props.permissionsUrl GitHub の、この許可の設定の画面(organization の許可は、ここで与える)。
 * @param props.beforeRedirect 許可の画面に移る直前に行うこと(戻り先の記憶など)。
 * @param props.onChanged 解除だけして移れなかったときに、状態を読み直す。
 */
export function GitHubPermissions({ permissionsUrl, beforeRedirect, onChanged }: { permissionsUrl: string; beforeRedirect?: () => void; onChanged: () => void }) {
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState("")

  /** いまの許可を取り消して、許可の画面からやり直す。 */
  async function reauthorize() {
    // やめたときは、何も変えない。
    if (!window.confirm("いまの GitHub の許可を取り消して、許可の画面からやり直します。途中でやめると、接続していない状態になります。")) return
    setBusy(true)
    setError("")
    try {
      // 取り消してから移る(許可が残っていると、GitHub は画面を出さずに戻してしまう)。
      await api.delete("/api/v1/github")
      const result = await api.post<{ url: string }>("/api/v1/github/authorize")
      beforeRedirect?.()
      window.location.href = result.url
    } catch (caught) {
      setError(messageOf(caught, "やり直せませんでした"))
      setBusy(false)
      onChanged()
    }
  }

  return (
    <div className="col" style={{ gap: 6 }}>
      <div className="faint" style={{ fontSize: 12.5 }}>organization のリポジトリを使うには、GitHub でその organization に許可を与えて、一覧を読み直します。</div>
      <div className="row" style={{ gap: 14, flexWrap: "wrap" }}>
        <a className="lnk" style={{ fontSize: 13 }} href={permissionsUrl} target="_blank" rel="noopener noreferrer">GitHub で organization の許可を変える</a>
        <button className="btn sm" type="button" disabled={busy} onClick={() => void reauthorize()}>{busy ? "移動しています…" : "権限を付け直す"}</button>
      </div>
      {error && <div className="badge b-bad" role="alert" style={{ whiteSpace: "normal", borderRadius: 10, padding: "8px 12px" }}>{error}</div>}
    </div>
  )
}
