"use client"

import { useState } from "react"
import useSWR from "swr"
import { api, authenticatedFetcher } from "@/lib/api"
import { docsUrl } from "@/lib/docs"
import { Loading } from "@/components/loading"
import { BUILD_STEP_LABEL, messageOf, type GitHubApp } from "@/lib/github"

/** アプリの状況を読み直す間隔(ミリ秒)。 */
const POLL_MS = 3000

/** 段階の状態。 */
type StageState = "waiting" | "running" | "done" | "failed"

/** 段階の印の言葉と色。 */
const STAGE_BADGE: Record<StageState, { label: string; tone: string }> = {
  waiting: { label: "待機中", tone: "b-dim" },
  running: { label: "実行中", tone: "b-info live" },
  done: { label: "完了", tone: "b-ok" },
  failed: { label: "失敗", tone: "b-bad" },
}

/**
 * アプリの状況を、利用者に見せる段階にする。
 *
 * @param app アプリ。
 * @returns 段階の名前と状態。
 */
function stagesOf(app: GitHubApp): { label: string; state: StageState }[] {
  const failedBuild = app.status === "failed" && app.failedStage === "build"
  const failedDeploy = app.status === "failed" && app.failedStage === "deploy"
  const build: StageState = failedBuild ? "failed" : app.status === "building" ? "running" : "done"
  const start: StageState = failedDeploy ? "failed" : app.status === "deploying" ? "running" : app.status === "live" ? "done" : "waiting"
  const stages: { label: string; state: StageState }[] = [
    { label: "準備する", state: "done" },
    { label: "ビルドする(数分かかります)", state: build },
    { label: "起動する", state: start },
  ]
  if (app.port > 0) stages.push({ label: "URL を発行する", state: app.status === "live" ? "done" : start === "running" ? "running" : "waiting" })
  return stages
}

/**
 * GitHub から作ったアプリの、進み具合。サーバーが進めるので、閉じても止まらない。
 *
 * @param props.appId アプリの ID。
 * @param props.onClose 閉じるとき。
 * @param props.onOpenDeploy できたアプリを開くとき。
 */
export function GitHubProgress({ appId, onClose, onOpenDeploy }: { appId: string; onClose: () => void; onOpenDeploy: (deployId: string) => void }) {
  const { data: app, error, mutate } = useSWR<GitHubApp>(`/api/v1/github/apps/${encodeURIComponent(appId)}`, authenticatedFetcher, { refreshInterval: POLL_MS })
  const [busy, setBusy] = useState(false)
  const [actionError, setActionError] = useState("")

  /**
   * 操作を実行して、状況を読み直す。
   *
   * @param action 実行する操作。
   * @param fallback 失敗したときの言葉。
   */
  async function act(action: () => Promise<unknown>, fallback: string) {
    setBusy(true)
    setActionError("")
    try {
      await action()
    } catch (caught) {
      setActionError(messageOf(caught, fallback))
    } finally {
      setBusy(false)
    }
  }

  if (!app) {
    return (
      <>
        {error ? <div className="mut">状況を取得できませんでした。</div> : <Loading text="読み込んでいます…" />}
        <div className="row" style={{ justifyContent: "flex-end" }}><button className="btn" type="button" onClick={onClose}>閉じる</button></div>
      </>
    )
  }

  const finished = app.status === "live"
  const steps = app.steps.filter((step) => BUILD_STEP_LABEL[step.name])
  return (
    <>
      <div className="mono" style={{ wordBreak: "break-all" }}>{app.repository}</div>
      <div className="mut">{finished ? "公開しました。" : app.status === "failed" ? "途中で失敗しました。" : "サーバーで進めています。この画面は、閉じても大丈夫です。"}</div>
      <ul className="card" style={{ listStyle: "none", margin: 0, padding: 0 }} aria-live="polite">
        {stagesOf(app).map((stage) => (
          <li key={stage.label} className="tr" style={{ ["--cols" as string]: "1fr auto" }}>
            <span>{stage.label}</span>
            <span className={`badge ${STAGE_BADGE[stage.state].tone}`}><i />{STAGE_BADGE[stage.state].label}</span>
          </li>
        ))}
      </ul>
      {app.message && <div className={`badge ${app.status === "failed" ? "b-bad" : "b-warn"}`} role="alert" style={{ whiteSpace: "normal", borderRadius: 10, padding: "8px 12px" }}>{app.message}</div>}
      {finished && app.url && <div className="card pad row" style={{ flexWrap: "wrap" }}><span className="mut">公開 URL</span><a className="lnk mono" href={app.url} target="_blank" rel="noreferrer">{app.url}</a></div>}
      {finished && app.url && <div className="faint" style={{ fontSize: 13 }}>反映と DNS が行き渡るまで、数分かかることがあります。</div>}
      {finished && app.autoUpdate && <div className="faint" style={{ fontSize: 13 }}>これからは、コードを push すると、自動で更新されます。</div>}
      {(steps.length > 0 || app.buildUrl) && (
        <details>
          <summary className="mut" style={{ cursor: "pointer" }}>ビルドの詳細</summary>
          <div className="col" style={{ gap: 6, paddingTop: 8 }}>
            {steps.map((step) => <span key={step.name} style={{ fontSize: 13 }}>{step.conclusion === "success" ? "✅" : step.conclusion === "failure" ? "❌" : step.status === "in_progress" ? "⏳" : "・"} {BUILD_STEP_LABEL[step.name]}</span>)}
            {app.buildUrl && <a className="lnk" href={app.buildUrl} target="_blank" rel="noreferrer">GitHub でログを見る</a>}
          </div>
        </details>
      )}
      {actionError && <div className="badge b-bad" role="alert" style={{ whiteSpace: "normal", borderRadius: 10, padding: "8px 12px" }}>{actionError}</div>}
      <div className="row" style={{ justifyContent: "flex-end", flexWrap: "wrap" }}>
        <a className="lnk" style={{ marginRight: "auto", display: "inline-flex", alignItems: "center" }} href={docsUrl("github-why", "wait")} target="_blank" rel="noopener noreferrer">なんで?(待ち時間と失敗)</a>
        {app.status === "failed" && <button className="btn danger" type="button" disabled={busy} onClick={() => void act(async () => { await api.delete(`/api/v1/github/apps/${encodeURIComponent(app.appId)}`); onClose() }, "取り消せませんでした")}>取り消す</button>}
        <button className="btn" type="button" onClick={onClose}>閉じる</button>
        {app.status === "failed" && app.failedStage === "build" && <button className="btn primary" type="button" disabled={busy} onClick={() => void act(async () => { await api.post(`/api/v1/github/apps/${encodeURIComponent(app.appId)}/retry`); await mutate() }, "やり直せませんでした")}>もう一度ビルドする</button>}
        {finished && <button className="btn primary" type="button" onClick={() => { onClose(); onOpenDeploy(app.deployId) }}>アプリを開く</button>}
      </div>
    </>
  )
}
