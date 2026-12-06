"use client"

import { useEffect, useState } from "react"
import useSWR from "swr"
import { api, authenticatedFetcher } from "@/lib/api"
import { ToastNotice } from "@/components/ui-kit"

type Status = { available: boolean; connected: boolean; login: string }
type Repositories = { repositories: { fullName: string }[] }
type Source = { image: string; folders: { path: string; kinds: string[] }[]; dockerfiles: string[] }
type Build = {
  image: string
  runs: { status: string; conclusion: string; url: string; commit: string; createdAt: string }[]
  steps: { name: string; status: string; conclusion: string }[]
  pullable: boolean
}

/** GitHub の許可のあとに、画面へ戻ってきたときの結果(URL の ?github=…)。 */
const RETURN_MESSAGE: Record<string, { message: string; type: "success" | "error" }> = {
  connected: { message: "GitHub に接続しました", type: "success" },
  denied: { message: "GitHub への接続は、許可されませんでした", type: "error" },
  error: { message: "GitHub に接続できませんでした。もう一度、お試しください", type: "error" },
}

/** workflow の工程の名前を、画面の言葉にする。 */
const STEP_LABEL: Record<string, string> = { checkout: "コードを取得", login: "レジストリにログイン", build: "イメージをビルド", push: "公開" }

/** ビルドの状況を読み直す間隔(ミリ秒)。 */
const BUILD_INTERVAL = 5000

/** エラーを、知らせる言葉にする。 */
function messageOf(error: unknown, fallback: string): string {
  return error instanceof Error ? error.message : fallback
}

/**
 * アカウント設定の「GitHub からビルド」。接続 → リポジトリ → ビルドの方法 → 公開 → 状況、の順に進む。
 */
export function GitHubSection() {
  const { data, error, mutate } = useSWR<Status>("/api/v1/github", authenticatedFetcher)
  const [repository, setRepository] = useState("")
  const [busy, setBusy] = useState(false)
  const [toast, setToast] = useState<{ message: string; type: "success" | "error" } | null>(null)
  const connected = data?.connected === true
  const repositories = useSWR<Repositories>(connected ? "/api/v1/github/repositories" : null, authenticatedFetcher)

  // GitHub から戻ってきた結果を知らせる(知らせたら、URL から消す)。
  useEffect(() => {
    const result = new URLSearchParams(window.location.search).get("github")
    if (!result) return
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
    if (!window.confirm("GitHub の接続を解除します。差し込んだ workflow は、リポジトリに残ります。")) return
    setBusy(true)
    try {
      await api.delete("/api/v1/github")
      setRepository("")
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
        <h2 className="h2">GitHub からビルド</h2>
        <div className="faint" style={{ fontSize: 12.5 }}>public リポジトリに、ビルドと公開の設定を追加します。以降は、push するたびにイメージが作られます。</div>
      </div>
      {error && !data && <div className="mut">状態を取得できませんでした。</div>}
      {data && !data.available && <div className="faint" style={{ fontSize: 12.5 }}>このサーバーでは、GitHub は設定されていません。</div>}
      {data?.available && !data.connected && <div><button className="btn primary" type="button" disabled={busy} onClick={() => void connect()}>GitHub で許可する</button></div>}
      {data && connected && (
        <>
          <div className="row" style={{ gap: 10, flexWrap: "wrap" }}>
            <span className="badge b-ok"><i />接続中</span>
            <span className="mono grow">{data.login}</span>
            <button className="btn danger" type="button" disabled={busy} onClick={() => void disconnect()}>解除する</button>
          </div>
          {repositories.error && <div style={{ color: "var(--bad)", fontSize: 12.5 }}>{messageOf(repositories.error, "リポジトリを取得できませんでした")}</div>}
          <label className="lbl">リポジトリ
            <select className="inp" value={repository} onChange={(event) => setRepository(event.target.value)}>
              <option value="">選んでください</option>
              {repositories.data?.repositories.map((item) => <option key={item.fullName} value={item.fullName}>{item.fullName}</option>)}
            </select>
          </label>
          {/* リポジトリを変えたら、選択をやり直す */}
          {repository && <RepositoryBuild key={repository} repository={repository} onMessage={setToast} />}
        </>
      )}
      {toast && <ToastNotice message={toast.message} type={toast.type} onDismiss={() => setToast(null)} />}
    </div>
  )
}

/** 1 つのリポジトリの、ビルドの方法の選択と、状況。 */
function RepositoryBuild({ repository, onMessage }: { repository: string; onMessage: (toast: { message: string; type: "success" | "error" }) => void }) {
  const query = `?repository=${encodeURIComponent(repository)}`
  const source = useSWR<Source>(`/api/v1/github/source${query}`, authenticatedFetcher, { revalidateOnFocus: false })
  const build = useSWR<Build>(`/api/v1/github/builds${query}`, authenticatedFetcher, { refreshInterval: BUILD_INTERVAL })
  const [method, setMethod] = useState<"dockerfile" | "railpack" | "">("")
  const [dockerfile, setDockerfile] = useState("")
  const [folder, setFolder] = useState(".")
  const [busy, setBusy] = useState(false)

  if (source.error) return <div style={{ color: "var(--bad)", fontSize: 12.5 }}>{messageOf(source.error, "構成を取得できませんでした")}</div>
  if (!source.data) return <div className="mut">読み込んでいます…</div>

  // 選んでいなければ、Dockerfile があればそれを、無ければ railpack を使う。
  const dockerfiles = source.data.dockerfiles ?? []
  const selectedMethod = method || (dockerfiles.length ? "dockerfile" : "railpack")
  const selectedDockerfile = dockerfile || dockerfiles[0] || ""
  const latest = build.data?.runs[0]

  /** Dockerfile を選んだら、その場所を、ビルドするフォルダーにする。 */
  function chooseDockerfile(path: string) {
    setDockerfile(path)
    setFolder(path.includes("/") ? path.slice(0, path.lastIndexOf("/")) : ".")
  }

  /** workflow をコミットする。 */
  async function publish() {
    setBusy(true)
    try {
      await api.post("/api/v1/github/workflow", { repository, method: selectedMethod, context: folder, dockerfile: selectedMethod === "dockerfile" ? selectedDockerfile : "" })
      onMessage({ message: "設定を追加しました。ビルドが始まります", type: "success" })
      await build.mutate()
    } catch (publishError) {
      onMessage({ message: messageOf(publishError, "追加できませんでした"), type: "error" })
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className="col" style={{ gap: 12 }}>
      <div className="row" style={{ gap: 16, flexWrap: "wrap" }}>
        <label className="row" style={{ gap: 6 }}><input type="radio" checked={selectedMethod === "dockerfile"} disabled={!dockerfiles.length} onChange={() => setMethod("dockerfile")} />Dockerfile を使う</label>
        <label className="row" style={{ gap: 6 }}><input type="radio" checked={selectedMethod === "railpack"} onChange={() => setMethod("railpack")} />自動で判定する(railpack)</label>
      </div>
      {selectedMethod === "dockerfile" && (
        <label className="lbl">Dockerfile
          <select className="inp mono" value={selectedDockerfile} onChange={(event) => chooseDockerfile(event.target.value)}>
            {dockerfiles.map((path) => <option key={path} value={path}>{path}</option>)}
          </select>
        </label>
      )}
      <fieldset style={{ border: "1px solid var(--line, #8884)", borderRadius: 8, maxHeight: 260, overflow: "auto" }}>
        <legend>ビルドするフォルダー</legend>
        {source.data.folders.map((item) => (
          <label key={item.path} className="row" style={{ gap: 6, paddingLeft: item.path === "." ? 0 : item.path.split("/").length * 16 }}>
            <input type="radio" name="folder" checked={folder === item.path} onChange={() => setFolder(item.path)} />
            <span className="mono">📁 {item.path === "." ? "(直下)" : item.path.slice(item.path.lastIndexOf("/") + 1)}</span>
            {item.kinds.map((kind) => <span key={kind} className="badge b-dim">{kind}</span>)}
          </label>
        ))}
      </fieldset>
      <div className="faint" style={{ fontSize: 12.5 }}>公開先: <span className="mono" style={{ wordBreak: "break-all" }}>{source.data.image}</span></div>
      <div><button className="btn primary" type="button" disabled={busy} onClick={() => void publish()}>{busy ? "追加中…" : "この内容で公開する"}</button></div>
      <div className="col" style={{ gap: 6 }} aria-live="polite">
        <b>ビルドの状況</b>
        {build.error && <span style={{ color: "var(--bad)", fontSize: 12.5 }}>{messageOf(build.error, "状況を取得できませんでした")}</span>}
        {build.data && !latest && <span className="mut">まだ、ビルドはありません。</span>}
        {latest && (
          <>
            <span className={`badge ${latest.status !== "completed" ? "b-info live" : latest.conclusion === "success" ? "b-ok" : "b-bad"}`}><i />{latest.status !== "completed" ? "ビルド中" : latest.conclusion === "success" ? "成功" : "失敗"}</span>
            {build.data?.steps.filter((step) => STEP_LABEL[step.name]).map((step) => (
              <span key={step.name} style={{ fontSize: 13 }}>{step.conclusion === "success" ? "✅" : step.conclusion === "failure" ? "❌" : step.status === "in_progress" ? "⏳" : "・"} {STEP_LABEL[step.name]}</span>
            ))}
            {latest.conclusion === "success" && <span style={{ fontSize: 13, wordBreak: "break-all" }}>{build.data?.pullable ? "取得できます: " : "認証なしでは取得できません: "}<span className="mono">{build.data?.image}:{latest.commit}</span></span>}
            <a className="lnk" href={latest.url} target="_blank" rel="noreferrer">GitHub でログを見る</a>
          </>
        )}
      </div>
    </div>
  )
}
