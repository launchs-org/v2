"use client"

import { useEffect, useState } from "react"
import useSWR from "swr"
import { api, authenticatedFetcher } from "@/lib/api"
import { messageOf, rememberedWizard, type GitHubStatus } from "@/lib/github"
import { ToastNotice } from "@/components/ui-kit"
import { WorkflowNotice } from "@/components/github/workflow-notice"
import { GitHubPermissions } from "@/components/github/github-permissions"
import { Loading } from "@/components/loading"

/** GitHub の許可のあとに、画面へ戻ってきたときの結果(URL の ?github=…)。 */
const RETURN_MESSAGE: Record<string, { message: string; type: "success" | "error" }> = {
  connected: { message: "GitHub に接続しました", type: "success" },
  denied: { message: "GitHub への接続は、許可されませんでした", type: "error" },
  error: { message: "GitHub に接続できませんでした。もう一度、お試しください", type: "error" },
}

/**
 * アカウント設定の「GitHub」。接続と解除だけを行う(アプリを作るのは、「+ デプロイを追加」から)。
 */
export function GitHubSection() {
  const { data, error, mutate } = useSWR<GitHubStatus>("/api/v1/github", authenticatedFetcher)
  const [busy, setBusy] = useState(false)
  const [toast, setToast] = useState<{ message: string; type: "success" | "error" } | null>(null)

  // アカウント設定から許可して戻ってきた結果を知らせる(ウィザードからの分は、ウィザードが開く)。
  useEffect(() => {
    const result = new URLSearchParams(window.location.search).get("github")
    if (!result || rememberedWizard()) return
    const view = RETURN_MESSAGE[result]
    if (view) setToast(view)
    window.history.replaceState(null, "", window.location.pathname)
    void mutate()
  }, [mutate])

  /** GitHub の許可の画面に移る。 */
  async function connect() {
    setBusy(true)
    try {
      const result = await api.post<{ url: string }>("/api/v1/github/authorize")
      window.location.href = result.url
    } catch (connectError) {
      setToast({ message: messageOf(connectError, "接続を始められませんでした"), type: "error" })
      setBusy(false)
    }
  }

  /** 接続を解除する(差し込んだ workflow は、リポジトリに残る)。 */
  async function disconnect() {
    if (!window.confirm("GitHub の接続を解除します。自動の更新は止まります。アプリと、リポジトリの workflow は残ります。")) return
    setBusy(true)
    try {
      await api.delete("/api/v1/github")
      await mutate()
    } catch (disconnectError) {
      setToast({ message: messageOf(disconnectError, "解除できませんでした"), type: "error" })
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className="card pad" style={{ display: "flex", flexDirection: "column", gap: 12 }}>
      <div>
        <h2 className="h2">GitHub</h2>
        <div className="faint" style={{ fontSize: 12.5 }}>接続すると、「+ デプロイを追加」の「GitHub のリポジトリから」で、公開リポジトリのアプリを公開できます。</div>
      </div>
      {data?.available && <WorkflowNotice />}
      {error && !data && <div className="mut">状態を取得できませんでした。</div>}
      {!data && !error && <Loading text="読み込んでいます…" />}
      {data && !data.available && <div className="faint" style={{ fontSize: 12.5 }}>このサーバーでは、GitHub は設定されていません。</div>}
      {data?.available && !data.connected && <div><button className="btn primary" type="button" disabled={busy} onClick={() => void connect()}>{busy && <span className="spinner" aria-hidden="true" />}GitHub で許可する</button></div>}
      {data?.connected && (
        <div className="row" style={{ gap: 10, flexWrap: "wrap" }}>
          <span className="badge b-ok"><i />接続中</span>
          <span className="mono grow">{data.login}</span>
          <GitHubPermissions permissionsUrl={data.permissionsUrl} onChanged={() => void mutate()} />
          <button className="btn danger" type="button" disabled={busy} onClick={() => void disconnect()}>解除する</button>
        </div>
      )}
      {data?.connected && <div className="faint" style={{ fontSize: 12.5 }}>organization のリポジトリを使うには、「GitHub で許可を変える」を押して、開いた画面でその organization の「Grant」を押します。</div>}
      {toast && <ToastNotice message={toast.message} type={toast.type} onDismiss={() => setToast(null)} />}
    </div>
  )
}
