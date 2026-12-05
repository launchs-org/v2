"use client"

import { useState } from "react"
import useSWR from "swr"
import { authenticatedFetcher } from "@/lib/api"
import { appBadge, type GitHubAppList } from "@/lib/github"
import { GitHubProgress } from "@/components/github/github-progress"

/**
 * 構成図の上に出す、GitHub から作っている途中(または失敗した)アプリ。押すと、進み具合を開く。
 *
 * @param props.projectId プロジェクトの ID。
 * @param props.refreshInterval 自動更新の間隔(ミリ秒)。
 * @param props.onOpenDeploy できたアプリを開くとき。
 */
export function GitHubAppStrip({ projectId, refreshInterval, onOpenDeploy }: { projectId: string; refreshInterval: number; onOpenDeploy: (deployId: string) => void }) {
  const { data } = useSWR<GitHubAppList>(`/api/v1/github/apps?projectId=${encodeURIComponent(projectId)}`, authenticatedFetcher, { refreshInterval, shouldRetryOnError: false })
  const [open, setOpen] = useState("")
  const pending = (data?.apps ?? []).filter((app) => app.status !== "live")
  return (
    <>
      {pending.length > 0 && (
        <div className="row" style={{ position: "absolute", left: 64, bottom: 16, right: 12, gap: 8, flexWrap: "wrap", zIndex: 5, pointerEvents: "none" }}>
          {pending.map((app) => (
            <button key={app.appId} type="button" className="card pad row" style={{ gap: 8, cursor: "pointer", pointerEvents: "auto" }} onClick={() => setOpen(app.appId)}>
              <span className={`badge ${appBadge(app).tone}`}><i />{appBadge(app).label}</span>
              <span className="mono">{app.repository}</span>
            </button>
          ))}
        </div>
      )}
      {open && (
        <div className="modalbg" onMouseDown={(event) => { if (event.target === event.currentTarget) setOpen("") }}>
          <div className="modal" role="dialog" aria-modal="true" aria-label="進み具合" style={{ width: "min(640px,100%)" }}>
            <GitHubProgress appId={open} onClose={() => setOpen("")} onOpenDeploy={onOpenDeploy} />
          </div>
        </div>
      )}
    </>
  )
}
