"use client"

import { useState } from "react"
import useSWR from "swr"
import { api, authenticatedFetcher } from "@/lib/api"
import { appBadge, messageOf, type GitHubAppList } from "@/lib/github"

/**
 * deploy の概要の「GitHub と連携」。GitHub から作った deploy にだけ出る。
 *
 * @param props.projectId プロジェクトの ID。
 * @param props.deployId deploy の ID。
 * @param props.refreshInterval 自動更新の間隔(ミリ秒)。
 */
export function DeployGitHubCard({ projectId, deployId, refreshInterval }: { projectId: string; deployId: string; refreshInterval: number }) {
  const { data, mutate } = useSWR<GitHubAppList>(`/api/v1/github/apps?projectId=${encodeURIComponent(projectId)}`, authenticatedFetcher, { refreshInterval, shouldRetryOnError: false })
  const [error, setError] = useState("")
  const app = data?.apps.find((item) => item.deployId === deployId)
  if (!app) return null
  const path = `/api/v1/github/apps/${encodeURIComponent(app.appId)}`

  /**
   * 操作を実行して、読み直す。
   *
   * @param action 実行する操作。
   */
  async function act(action: () => Promise<unknown>) {
    setError("")
    try {
      await action()
      await mutate()
    } catch (caught) {
      setError(messageOf(caught, "変更できませんでした"))
    }
  }

  return (
    <div className="card pad" style={{ display: "flex", flexDirection: "column", gap: 10 }}>
      <div className="row" style={{ gap: 8, flexWrap: "wrap" }}>
        <h3 className="h2 grow">GitHub と連携</h3>
        <span className={`badge ${appBadge(app).tone}`}><i />{appBadge(app).label}</span>
      </div>
      <a className="lnk mono" style={{ wordBreak: "break-all" }} href={`https://github.com/${app.repository}`} target="_blank" rel="noreferrer">{app.repository}</a>
      {app.branch && <div className="faint" style={{ fontSize: 12.5 }}>ブランチ: <span className="mono">{app.branch}</span></div>}
      {app.commit && <div className="faint" style={{ fontSize: 12.5 }}>反映中の版: <span className="mono">{app.commit.slice(0, 7)}</span></div>}
      {app.message && <div className="badge b-warn" role="alert" style={{ whiteSpace: "normal", borderRadius: 10, padding: "8px 12px" }}>{app.message}</div>}
      <label className="row" style={{ gap: 8 }}><input type="checkbox" checked={app.autoUpdate} onChange={(event) => void act(() => api.patch(path, { autoUpdate: event.target.checked }))} />push したら、自動で更新する</label>
      {error && <div style={{ color: "var(--bad)", fontSize: 12.5 }}>{error}</div>}
      <div className="row" style={{ gap: 12, flexWrap: "wrap" }}>
        {app.buildUrl && <a className="lnk" href={app.buildUrl} target="_blank" rel="noreferrer">ビルドのログ</a>}
        <span className="grow" />
        <button className="btn sm ghost" type="button" onClick={() => { if (window.confirm("GitHub との連携を解除します。アプリと、リポジトリの workflow は残ります。")) void act(() => api.delete(path)) }}>連携を解除</button>
      </div>
    </div>
  )
}
