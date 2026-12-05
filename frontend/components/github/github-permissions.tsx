"use client"

import { useState } from "react"
import { api } from "@/lib/api"
import { messageOf } from "@/lib/github"

/**
 * GitHub の許可を変えるボタンの組。
 * 「GitHub で許可を変える」は、GitHub の設定の画面を別のタブで開く(organization の許可は、ここで与える。接続は切れない)。
 * 「ログインし直す」は、いまの許可を取り消して、GitHub のアカウントの選択と、許可の画面からやり直す。
 *
 * ウィザードの最初のページと、アカウント設定の「GitHub」の、接続中の行で使う。
 *
 * @param props.permissionsUrl GitHub の、この許可の設定の画面。
 * @param props.beforeRedirect 許可の画面に移る直前に行うこと(戻り先の記憶など)。
 * @param props.onChanged 解除だけして移れなかったときに、状態を読み直す。
 */
export function GitHubPermissions({ permissionsUrl, beforeRedirect, onChanged }: { permissionsUrl: string; beforeRedirect?: () => void; onChanged: () => void }) {
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState("")

  /** いまの許可を取り消して、ログイン(アカウントの選択)からやり直す。 */
  async function reauthorize() {
    // やめたときは、何も変えない。
    if (!window.confirm("いまの GitHub の許可を取り消して、GitHub のログインからやり直します。途中でやめると、接続していない状態になります。")) return
    setBusy(true)
    setError("")
    try {
      // 取り消してから移る(許可が残っていると、GitHub は許可の画面を出さずに戻してしまう)。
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
    <>
      <a className="btn sm" href={permissionsUrl} target="_blank" rel="noopener noreferrer">GitHub で許可を変える ↗</a>
      <button className="btn sm ghost" type="button" disabled={busy} onClick={() => void reauthorize()}>
        {busy && <span className="spinner" aria-hidden="true" />}
        {busy ? "移動しています…" : "ログインし直す"}
      </button>
      {error && <div className="badge b-bad" role="alert" style={{ whiteSpace: "normal", borderRadius: 10, padding: "8px 12px", flexBasis: "100%" }}>{error}</div>}
    </>
  )
}
