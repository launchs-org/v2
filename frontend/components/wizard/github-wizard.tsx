"use client"

import { useEffect, useRef, useState, type ReactNode } from "react"
import useSWR from "swr"
import { api, authenticatedFetcher } from "@/lib/api"
import { KindIcon } from "@/components/kind-icon"
import { GitHubProgress } from "@/components/github/github-progress"
import { WorkflowNotice } from "@/components/github/workflow-notice"
import { GitHubPermissions } from "@/components/github/github-permissions"
import { Loading } from "@/components/loading"
import { CACHE_POLL_MS, DATABASE_CHOICES, messageOf, rememberWizard, type GitHubApp, type GitHubRepositories, type GitHubSource, type GitHubStatus } from "@/lib/github"
import { SPEC_CHOICES, validatePort } from "@/lib/wizard"
import { EnvEditor } from "@/components/env-editor"
import { docsUrl } from "@/lib/docs"
import type { Nav } from "@/lib/nav"
import type { Project, QuotaResponse } from "@/lib/types"

/** 入力のステップの名前。よく決めることを 1 ページに 1 つ、あまり使わないものは「詳細設定」にまとめる。 */
const STEP_LABELS = ["リポジトリ", "ビルド", "公開", "起動", "詳細設定", "確認"]

/** ステップの番号(STEP_LABELS の順)。 */
const STEP = { repository: 0, build: 1, publish: 2, run: 3, advanced: 4 } as const

/** 確認のステップの番号。 */
const LAST_STEP = STEP_LABELS.length - 1

/** ステップごとの、説明のページの見出し(docs/github-why.md)。 */
const STEP_ANCHORS = ["repository", "build", "publish", "run", "advanced", "build"]

/** 環境変数の名前に使える形(サーバーの検査と同じ)。 */
const ENV_NAME_PATTERN = /^[A-Za-z_][A-Za-z0-9_]*$/

/** 推測できないときの、既定のポート。 */
const DEFAULT_PORT = 8080

/**
 * パスの、親のフォルダー(直下は ".")。
 *
 * @param path ファイルのパス。
 * @returns フォルダー。
 */
function folderOf(path: string): string {
  return path.includes("/") ? path.slice(0, path.lastIndexOf("/")) : "."
}

/**
 * 「詳細設定」の 1 つの項目。開くまで中身を見せず、閉じていても、いまの設定が分かる。
 *
 * @param props.title 項目の名前。
 * @param props.summary いまの設定を短く表したもの。
 * @param props.anchor 説明のページの見出し。
 * @param props.open 開いているか。
 * @param props.onToggle 開閉が変わったとき。
 * @param props.children 入力の欄。
 */
function AdvancedSection({ title, summary, anchor, open, onToggle, children }: { title: string; summary: string; anchor: string; open: boolean; onToggle: (open: boolean) => void; children: ReactNode }) {
  return (
    <details className="card pad" open={open} onToggle={(event) => onToggle(event.currentTarget.open)}>
      <summary style={{ cursor: "pointer" }}><b>{title}</b><span className="mut" style={{ marginLeft: 10, fontSize: 13 }}>{summary}</span></summary>
      <div className="col" style={{ gap: 12, paddingTop: 12 }}>
        {children}
        <a className="lnk" style={{ fontSize: 13, alignSelf: "flex-start" }} href={docsUrl("github-why", anchor)} target="_blank" rel="noopener noreferrer">なんで?({title})</a>
      </div>
    </details>
  )
}

/**
 * GitHub のリポジトリから作るウィザード。リポジトリ → ビルド → 公開 → 起動 → 詳細設定 → 確認の順に選び、あとはサーバーが進める。
 *
 * @param props.project 作る先のプロジェクト。
 * @param props.nav 画面の切り替え。
 * @param props.onClose 閉じるとき。
 */
export function GitHubWizard({ project, nav, onClose }: { project: Project; nav: Nav; onClose: () => void }) {
  const [step, setStep] = useState(0)
  const [repository, setRepository] = useState("")
  const [search, setSearch] = useState("")
  // 絞り込む持ち主(自分か organization)。空は、全て。
  const [owner, setOwner] = useState("")
  // ビルドするブランチ。空は、既定のブランチ。
  const [branch, setBranch] = useState("")
  // 空の値は、「推測したものを使う」。
  const [method, setMethod] = useState<"" | "dockerfile" | "railpack">("")
  const [dockerfile, setDockerfile] = useState("")
  const [folder, setFolder] = useState("")
  const [expose, setExpose] = useState(true)
  const [portText, setPortText] = useState("")
  const [spec, setSpec] = useState<"small" | "medium" | "large">("small")
  const [autoUpdate, setAutoUpdate] = useState(true)
  const [subdomain, setSubdomain] = useState("")
  const [database, setDatabase] = useState("")
  const [databaseStorage, setDatabaseStorage] = useState("")
  const [useStorage, setUseStorage] = useState(false)
  const [mountPath, setMountPath] = useState("/data")
  const [mountSize, setMountSize] = useState("1024")
  const [envRows, setEnvRows] = useState<[string, string][]>([])
  // 詳細設定の、開いている項目(戻っても、そのままにする)。
  const [openSections, setOpenSections] = useState({ database: false, storage: false, command: false })
  const [command, setCommand] = useState("")
  const [argsText, setArgsText] = useState("")
  const [appId, setAppId] = useState("")
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState("")
  const dialogRef = useRef<HTMLDivElement>(null)
  const status = useSWR<GitHubStatus>("/api/v1/github", authenticatedFetcher)
  const connected = status.data?.connected === true
  // 一覧と中身は、サーバーの控えを読む。読み込み中の間だけ、読み直す。
  const repositories = useSWR<GitHubRepositories>(connected ? "/api/v1/github/repositories" : null, authenticatedFetcher, { revalidateOnFocus: false, refreshInterval: (latest) => (latest?.loading ? CACHE_POLL_MS : 0) })
  const sourcePath = repository ? `/api/v1/github/source?repository=${encodeURIComponent(repository)}` : null
  // 既定のブランチの中身(選べるブランチの一覧も、ここから読む)。
  const baseSource = useSWR<GitHubSource>(sourcePath, authenticatedFetcher, { revalidateOnFocus: false, refreshInterval: (latest) => (latest?.loading ? CACHE_POLL_MS : 0) })
  // ほかのブランチを選んだときだけ、そのブランチの中身を読む。
  const branchSource = useSWR<GitHubSource>(sourcePath && branch ? `${sourcePath}&branch=${encodeURIComponent(branch)}` : null, authenticatedFetcher, { revalidateOnFocus: false, refreshInterval: (latest) => (latest?.loading ? CACHE_POLL_MS : 0) })
  const source = branch ? branchSource : baseSource
  const branches = baseSource.data?.branches ?? []
  const defaultBranch = baseSource.data?.defaultBranch ?? ""
  const selectedBranch = branch || defaultBranch
  // 一度でも読めた中身があるか(読み直し中は、前の内容を使う)。
  const sourceReady = Boolean(source.data?.fetchedAt) && !source.data?.error
  const { data: quota } = useSWR<QuotaResponse>("/api/v1/quota", authenticatedFetcher, { revalidateOnFocus: false })

  // 開いたら、ダイアログにフォーカスを移す。
  useEffect(() => {
    const previous = document.activeElement instanceof HTMLElement ? document.activeElement : null
    window.requestAnimationFrame(() => dialogRef.current?.focus())
    return () => previous?.focus()
  }, [])

  // Esc で閉じる。
  useEffect(() => {
    function handleKeyDown(event: KeyboardEvent) {
      if (event.key === "Escape" && !busy) onClose()
    }
    window.addEventListener("keydown", handleKeyDown)
    return () => window.removeEventListener("keydown", handleKeyDown)
  }, [busy, onClose])

  const dockerfiles = source.data?.dockerfiles ?? []
  // 選んでいなければ、直下に近い Dockerfile があればそれを、無ければ自動の判定を使う。
  const selectedMethod = method || (dockerfiles.length ? "dockerfile" : "railpack")
  const selectedDockerfile = dockerfile || [...dockerfiles].sort((first, second) => first.split("/").length - second.split("/").length)[0] || ""
  const selectedFolder = folder || (selectedMethod === "dockerfile" ? folderOf(selectedDockerfile) : ".")
  const guessedPort = (selectedMethod === "dockerfile" && source.data?.ports[selectedDockerfile]) || DEFAULT_PORT
  const port = portText || String(guessedPort)
  const specQuota = quota?.deploysBySpec?.[spec]
  const databaseChoice = DATABASE_CHOICES.find((choice) => choice.value === database) ?? DATABASE_CHOICES[0]
  // キーも値も空の行(「+ 追加」しただけの行)は、使わない。
  const envEntries = envRows.map(([key, value]): [string, string] => [key.trim(), value]).filter(([key, value]) => key !== "" || value !== "")
  const envCount = envEntries.length
  const args = argsText.split("\n").map((line) => line.trim()).filter((line) => line !== "")
  const full = (specQuota !== undefined && specQuota.used >= specQuota.limit) || (quota?.deploys !== undefined && quota.deploys.used >= quota.deploys.limit)

  /** GitHub の許可の画面に移る(戻ったら、このウィザードを開き直す)。 */
  async function connect() {
    setBusy(true)
    setError("")
    try {
      const result = await api.post<{ url: string }>("/api/v1/github/authorize")
      rememberWizard(project.projectId)
      window.location.href = result.url
    } catch (caught) {
      setError(messageOf(caught, "接続を始められませんでした"))
      setBusy(false)
    }
  }

  /** 「更新」が押されたとき: サーバーに、GitHub からの読み直しを依頼する。 */
  async function refresh() {
    setError("")
    try {
      await repositories.mutate(api.get<GitHubRepositories>("/api/v1/github/repositories?refresh=1"), { revalidate: false })
    } catch (caught) {
      setError(messageOf(caught, "更新できませんでした"))
    }
  }

  /** ブランチの一覧を、GitHub から読み直すように依頼する。 */
  async function refreshBranches() {
    setError("")
    try {
      await baseSource.mutate(api.get<GitHubSource>(`${sourcePath}&refresh=1`), { revalidate: false })
    } catch (caught) {
      setError(messageOf(caught, "更新できませんでした"))
    }
  }

  /**
   * ビルドするブランチを変える(中身が違うので、ビルドの選択は、やり直す)。
   *
   * @param name ブランチ名。
   */
  function chooseBranch(name: string) {
    setError("")
    setBranch(name === defaultBranch ? "" : name)
    setMethod("")
    setDockerfile("")
    setFolder("")
    setPortText("")
  }

  /**
   * リポジトリを選んで、次へ進む(中身の選択は、やり直す)。
   *
   * @param fullName 「所有者/名前」。
   */
  function choose(fullName: string) {
    setError("")
    // 同じものを選び直したときは、ビルドの選択を残して進む。
    if (fullName === repository) {
      setStep(1)
      return
    }
    setRepository(fullName)
    setBranch("")
    setMethod("")
    setDockerfile("")
    setFolder("")
    setPortText("")
    setError("")
    setStep(1)
  }

  /**
   * 環境変数の入力を確かめる。
   *
   * @returns 直すところの説明。問題が無ければ null。
   */
  function validateEnv(): string | null {
    // キーの形(空も含む)を確かめる。
    const invalid = envEntries.find(([key]) => !ENV_NAME_PATTERN.test(key))
    if (invalid) return invalid[0] === "" ? "キーが空の行があります。" : `キー「${invalid[0]}」は、英字か _ で始まり、英数字と _ だけにしてください。`
    // 同じキーが 2 行あると、片方が消えるので断る。
    if (new Set(envEntries.map(([key]) => key)).size !== envEntries.length) return "環境変数のキーが重複しています。"
    return null
  }

  /** 詳細設定の項目を、開閉する。 */
  function toggleSection(key: keyof typeof openSections, open: boolean) {
    setOpenSections((current) => (current[key] === open ? current : { ...current, [key]: open }))
  }

  /** 「次へ」が押されたとき。 */
  function next() {
    let problem = step === STEP.publish && expose ? validatePort(port) : null
    if (step === STEP.run) problem = validateEnv()
    if (step === STEP.advanced && useStorage && !mountPath.startsWith("/")) {
      problem = "保存するフォルダーは、/ で始めてください"
      // 直す欄が見えるように、開く。
      toggleSection("storage", true)
    }
    setError(problem ?? "")
    if (problem === null) setStep((current) => Math.min(LAST_STEP, current + 1))
  }

  /** 「公開する」が押されたとき: アプリを作る。以降は、サーバーが進める。 */
  async function create() {
    setBusy(true)
    setError("")
    try {
      const app = await api.post<GitHubApp>("/api/v1/github/apps", {
        projectId: project.projectId, repository, branch, method: selectedMethod, context: selectedFolder,
        dockerfile: selectedMethod === "dockerfile" ? selectedDockerfile : "", spec, port: expose ? Number(port) : 0, autoUpdate,
        subdomain: expose ? subdomain.trim() : "",
        database, databaseStorageMB: database && databaseStorage ? Number(databaseStorage) : 0,
        mountPath: useStorage ? mountPath.trim() : "", mountSizeMB: useStorage ? Number(mountSize) : 0,
        env: Object.fromEntries(envEntries), command: command.trim(), args,
      })
      setAppId(app.appId)
    } catch (caught) {
      setError(messageOf(caught, "作れませんでした"))
    } finally {
      setBusy(false)
    }
  }

  const allRepositories = repositories.data?.repositories ?? []
  // 持ち主(「所有者/名前」の前半)の一覧。
  const owners = [...new Set(allRepositories.map((item) => item.fullName.split("/")[0]))].sort((first, second) => first.localeCompare(second))
  const visible = allRepositories.filter((item) => (!owner || item.fullName.split("/")[0] === owner) && item.fullName.toLowerCase().includes(search.trim().toLowerCase()))
  // 一覧を、まだ一度も読めていないか。
  const listLoading = !repositories.error && (!repositories.data || (!repositories.data.fetchedAt && repositories.data.loading))
  const alert = (text: string) => <div className="badge b-bad" role="alert" style={{ whiteSpace: "normal", borderRadius: 6, padding: "8px 12px" }}>{text}</div>

  return (
    <div className="modalbg" onDragOver={(event) => event.preventDefault()} onDrop={(event) => event.preventDefault()} onMouseDown={(event) => { if (event.target === event.currentTarget && !busy) onClose() }}>
      <div ref={dialogRef} className="modal" role="dialog" aria-modal="true" aria-labelledby="github-wizard-title" tabIndex={-1} style={{ width: "min(1000px,100%)", minHeight: "min(680px,88vh)" }}>
        <div className="row" style={{ gap: 12, flexWrap: "nowrap" }}>
          <KindIcon kind="deploy" size={36} />
          <div className="grow"><h2 id="github-wizard-title" className="h2" style={{ fontSize: 20 }}>GitHub から公開する</h2><div className="mut" style={{ fontSize: 13 }}>{project.name} に、リポジトリのアプリを起動します。</div></div>
          <button className="btn ico ghost" type="button" onClick={onClose} aria-label="閉じる"><svg viewBox="0 0 24 24" width="18" height="18" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" aria-hidden="true"><path d="M6 6l12 12M18 6L6 18" /></svg></button>
        </div>

        {appId ? (
          <div style={{ display: "flex", flexDirection: "column", gap: 14, flex: 1 }}>
            <GitHubProgress appId={appId} onClose={onClose} onOpenDeploy={(deployId) => nav.openDeploy(deployId)} />
          </div>
        ) : (
          <>
            <ol className="row" style={{ gap: 12, listStyle: "none", padding: 0, margin: 0, justifyContent: "space-between" }} aria-label="進み具合">
              {STEP_LABELS.map((label, index) => (
                <li key={label} className="step" style={{ alignItems: "center", flex: "0 0 auto", gap: 6, fontSize: 13 }} aria-current={step === index ? "step" : undefined}>
                  <span className="stepn" style={step > index ? { background: "var(--accent)", color: "var(--ink)", borderColor: "var(--accent)" } : step === index ? { borderColor: "var(--accent)", color: "var(--accent)" } : undefined}>{step > index ? "✓" : index + 1}</span>
                  <span style={{ fontWeight: step === index ? 500 : 400, color: step === index ? "var(--text)" : "var(--mut)" }}>{label}</span>
                </li>
              ))}
            </ol>

            <div style={{ display: "flex", flexDirection: "column", gap: 14, flex: 1 }}>
              {/* 2 ページ目から: 選んだリポジトリと、選び直し。 */}
              {step !== STEP.repository && (
                <div className="row" style={{ gap: 10, flexWrap: "wrap" }}>
                  <span className="mono grow" style={{ wordBreak: "break-all" }}>{repository}{selectedBranch && <span className="mut">({selectedBranch})</span>}</span>
                  <button className="btn sm" type="button" disabled={busy} onClick={() => { setError(""); setStep(STEP.repository) }}>リポジトリを選び直す</button>
                </div>
              )}
              {/* 1. リポジトリ */}
              {step === STEP.repository && (
                <>
                  {status.error && alert(messageOf(status.error, "GitHub の状態を取得できませんでした"))}
                  {!status.data && !status.error && <Loading text="GitHub の状態を確かめています…" />}
                  {status.data && !status.data.available && <div className="mut">このサーバーでは、GitHub は設定されていません。管理者にお問い合わせください。</div>}
                  {/* 接続中は、いちばん上に、アカウントと、許可を変えるボタンを出す。 */}
                  {connected && (
                    <div className="row" style={{ gap: 10, flexWrap: "wrap" }}>
                      <span className="badge b-ok"><i />接続中</span>
                      <span className="mono grow">{status.data?.login}</span>
                      <GitHubPermissions permissionsUrl={status.data?.permissionsUrl ?? ""} beforeRedirect={() => rememberWizard(project.projectId)} onChanged={() => void status.mutate()} />
                    </div>
                  )}
                  {/* つなぐ前と、選ぶ前に、コミットされることを知らせる。 */}
                  {status.data?.available && <WorkflowNotice />}
                  {status.data?.available && !connected && (
                    <>
                      <div className="mut">GitHub の許可をすると、公開リポジトリを選ぶだけで、アプリを公開できます。許可の画面のあと、ここに戻ります。</div>
                      <div><button className="btn primary" type="button" disabled={busy} onClick={() => void connect()}>{busy && <span className="spinner" aria-hidden="true" />}GitHub で許可する</button></div>
                    </>
                  )}
                  {connected && (
                    <>
                      <div className="row" style={{ gap: 8, alignItems: "flex-end", flexWrap: "wrap" }}>
                        <label className="lbl">持ち主(organization)
                          <select className="inp mono" value={owner} onChange={(event) => setOwner(event.target.value)}>
                            <option value="">すべて</option>
                            {owners.map((name) => <option key={name} value={name}>{name}</option>)}
                          </select>
                        </label>
                        <label className="lbl grow">リポジトリを探す<input className="inp" value={search} onChange={(event) => setSearch(event.target.value)} placeholder="名前の一部" autoFocus /></label>
                        <button className="btn" type="button" disabled={repositories.data?.loading} onClick={() => void refresh()}>
                          {repositories.data?.loading && <span className="spinner" aria-hidden="true" />}
                          {repositories.data?.loading ? "読み込み中…" : "更新"}
                        </button>
                      </div>
                      {repositories.error && alert(messageOf(repositories.error, "リポジトリを取得できませんでした"))}
                      {repositories.data?.error && !repositories.data.loading && alert(repositories.data.error)}
                      {listLoading && <Loading text="GitHub からリポジトリを読み込んでいます…" />}
                      <div className="col" style={{ gap: 6, maxHeight: 240, overflow: "auto" }}>
                        {visible.map((item) => <button key={item.fullName} type="button" className={`opt ${repository === item.fullName ? "on" : ""}`} onClick={() => choose(item.fullName)}><span className="mono">{item.fullName}</span></button>)}
                      </div>
                      {repositories.data?.fetchedAt && !visible.length && <div className="mut">当てはまる公開リポジトリがありません。</div>}
                      <div className="faint" style={{ fontSize: 12.5 }}>書き込める公開リポジトリが出ます。organization が出てこないときは、「GitHub で許可を変える」を押して、開いた画面でその organization の「Grant」を押し、戻って「更新」を押してください。</div>
                    </>
                  )}
                </>
              )}

              {/* 2. ビルド */}
              {step === STEP.build && (
                <>
                  <div><h3 className="h2">ビルドの方法</h3><div className="mut" style={{ fontSize: 13 }}>中身から推測しました。よければ、そのまま次へ。</div></div>
                  {branches.length > 0 && (
                    <div className="row" style={{ gap: 8, alignItems: "flex-end", flexWrap: "nowrap" }}>
                      <label className="lbl grow">ビルドするブランチ
                        <select className="inp mono" value={selectedBranch} onChange={(event) => chooseBranch(event.target.value)}>
                          {branches.map((name) => <option key={name} value={name}>{name === defaultBranch ? `${name}(既定)` : name}</option>)}
                        </select>
                      </label>
                      <button className="btn" type="button" disabled={baseSource.data?.loading} onClick={() => void refreshBranches()}>
                        {baseSource.data?.loading && <span className="spinner" aria-hidden="true" />}
                        読み直す
                      </button>
                    </div>
                  )}
                  {source.error && alert(messageOf(source.error, "中身を読めませんでした"))}
                  {source.data?.error && !source.data.loading && alert(source.data.error)}
                  {!sourceReady && !source.error && (!source.data || source.data.loading) && <Loading text="中身を調べています…" />}
                  {source.data && sourceReady && (
                    <>
                      <div className="card pad">{selectedMethod === "dockerfile" ? <>見つけた <span className="mono">{selectedDockerfile}</span> を使って、ビルドします。</> : <>フォルダー <span className="mono">{selectedFolder === "." ? "(直下)" : selectedFolder}</span> の言語を自動で判定して、ビルドします。</>}</div>
                      <details>
                        <summary className="mut" style={{ cursor: "pointer" }}>ビルドの方法を変える</summary>
                        <div className="col" style={{ gap: 12, paddingTop: 10 }}>
                          <div className="row" style={{ gap: 16, flexWrap: "wrap" }}>
                            <label className="row" style={{ gap: 6 }}><input type="radio" checked={selectedMethod === "dockerfile"} disabled={!dockerfiles.length} onChange={() => { setMethod("dockerfile"); setFolder("") }} />Dockerfile を使う</label>
                            <label className="row" style={{ gap: 6 }}><input type="radio" checked={selectedMethod === "railpack"} onChange={() => { setMethod("railpack"); setFolder("") }} />自動で判定する(railpack)</label>
                          </div>
                          {selectedMethod === "dockerfile" && (
                            <label className="lbl">Dockerfile
                              <select className="inp mono" value={selectedDockerfile} onChange={(event) => { setDockerfile(event.target.value); setFolder(""); setPortText("") }}>
                                {dockerfiles.map((path) => <option key={path} value={path}>{path}</option>)}
                              </select>
                            </label>
                          )}
                          <fieldset style={{ border: "1px solid var(--line2)", borderRadius: 8, maxHeight: 220, overflow: "auto" }}>
                            <legend>ビルドするフォルダー</legend>
                            {source.data.folders.map((item) => (
                              <label key={item.path} className="row" style={{ gap: 6, paddingLeft: item.path === "." ? 0 : item.path.split("/").length * 16 }}>
                                <input type="radio" name="folder" checked={selectedFolder === item.path} onChange={() => setFolder(item.path)} />
                                <span className="mono">📁 {item.path === "." ? "(直下)" : item.path.slice(item.path.lastIndexOf("/") + 1)}</span>
                                {item.kinds.map((kind) => <span key={kind} className="badge b-dim">{kind}</span>)}
                              </label>
                            ))}
                          </fieldset>
                        </div>
                      </details>
                    </>
                  )}
                  <label className="opt" style={{ cursor: "pointer", minHeight: 56 }}>
                    <input type="checkbox" checked={autoUpdate} onChange={(event) => setAutoUpdate(event.target.checked)} style={{ width: 18, height: 18 }} />
                    <span className="grow"><b>{selectedBranch ? `${selectedBranch} に ` : ""}push したら、自動で更新する</b></span>
                  </label>
                </>
              )}

              {/* 3. 公開 */}
              {step === STEP.publish && (
                <>
                  <div><h3 className="h2">公開</h3><div className="mut" style={{ fontSize: 13 }}>インターネットから開けるようにするかを決めます。</div></div>
                  <label className="opt" style={{ cursor: "pointer", minHeight: 64 }}>
                    <input type="checkbox" checked={expose} onChange={(event) => { setExpose(event.target.checked); setError("") }} style={{ width: 18, height: 18 }} />
                    <span className="grow"><b>インターネットに公開する</b><span className="mut" style={{ display: "block", fontSize: 13 }}>URL を発行します。</span></span>
                  </label>
                  {expose && <label className="lbl">アプリが待ち受けているポート<input className="inp mono" inputMode="numeric" value={port} onChange={(event) => setPortText(event.target.value)} style={{ maxWidth: 160 }} aria-invalid={error !== ""} /></label>}
                  {expose && (
                    <label className="lbl">好きな名前の URL(任意)
                      <span className="row" style={{ gap: 6, flexWrap: "nowrap" }}>
                        <input className="inp mono" value={subdomain} onChange={(event) => setSubdomain(event.target.value)} placeholder="myapp" style={{ maxWidth: 220 }} />
                        <span className="mono mut">-run.{status.data?.baseDomain}</span>
                      </span>
                      <span className="faint" style={{ fontSize: 12 }}>空なら、自動で決まった URL だけになります。</span>
                    </label>
                  )}
                </>
              )}

              {/* 4. 起動 */}
              {step === STEP.run && (
                <>
                  <div><h3 className="h2">大きさ</h3><div className="mut" style={{ fontSize: 13 }}>迷ったら、そのままで。</div></div>
                  <div className="grid g3" role="radiogroup" aria-label="大きさ">
                    {SPEC_CHOICES.map((choice) => (
                      <button key={choice.name} type="button" role="radio" aria-checked={spec === choice.name} className={`opt ${spec === choice.name ? "on" : ""}`} onClick={() => setSpec(choice.name)} style={{ flexDirection: "column", alignItems: "flex-start", gap: 4, padding: 14, minHeight: 90, height: "auto" }}>
                        <span className="disp" style={{ fontSize: 18, fontWeight: 500 }}>{choice.name}</span>
                        <span className="mut" style={{ fontSize: 13 }}>{choice.hint}</span>
                      </button>
                    ))}
                  </div>
                  <EnvEditor title="環境変数(任意)" rows={envRows} onChange={(rows) => { setEnvRows(rows); setError("") }} importHint="内容を確かめて、「次へ」を押してください。" />
                </>
              )}

              {/* 5. 詳細設定 */}
              {step === STEP.advanced && (
                <>
                  <div><h3 className="h2">詳細設定(任意)</h3><div className="mut" style={{ fontSize: 13 }}>分からなければ、何も変えずに次へ。</div></div>
                  <AdvancedSection title="データベース" anchor="database" summary={database ? databaseChoice.label : "なし"} open={openSections.database} onToggle={(open) => toggleSection("database", open)}>
                    <div className="grid g3" role="radiogroup" aria-label="データベース">
                      {DATABASE_CHOICES.map((choice) => (
                        <button key={choice.value} type="button" role="radio" aria-checked={database === choice.value} className={`opt ${database === choice.value ? "on" : ""}`} onClick={() => { setDatabase(choice.value); setDatabaseStorage("") }}><b>{choice.label}</b></button>
                      ))}
                    </div>
                    {database && (
                      <>
                        <label className="lbl">データの大きさ(MB)<input className="inp mono" inputMode="numeric" value={databaseStorage || String(databaseChoice.storageMB)} onChange={(event) => setDatabaseStorage(event.target.value)} style={{ maxWidth: 160 }} /></label>
                        <div className="faint" style={{ fontSize: 12.5 }}>接続先は、環境変数 <span className="mono">{databaseChoice.key}</span> でアプリに渡します。password は自動で作ります。デプロイ(medium)とボリュームを、1 つずつ使います。</div>
                      </>
                    )}
                  </AdvancedSection>
                  <AdvancedSection title="データの永続化" anchor="storage" summary={useStorage ? `${mountPath}(${mountSize} MB)` : "なし"} open={openSections.storage} onToggle={(open) => toggleSection("storage", open)}>
                    <label className="opt" style={{ cursor: "pointer", minHeight: 56 }}>
                      <input type="checkbox" checked={useStorage} onChange={(event) => { setUseStorage(event.target.checked); setError("") }} style={{ width: 18, height: 18 }} />
                      <span className="grow"><b>ファイルを残すフォルダーを作る</b></span>
                    </label>
                    {useStorage && (
                      <>
                        <div className="row" style={{ gap: 12, flexWrap: "wrap" }}>
                          <label className="lbl grow">フォルダー(コンテナの中の場所)<input className="inp mono" value={mountPath} onChange={(event) => setMountPath(event.target.value)} /></label>
                          <label className="lbl">大きさ(MB)<input className="inp mono" inputMode="numeric" value={mountSize} onChange={(event) => setMountSize(event.target.value)} style={{ maxWidth: 140 }} /></label>
                        </div>
                        <div className="faint" style={{ fontSize: 12.5 }}>このフォルダーに書いたファイルは、再起動や更新をしても残ります。イメージに元々あった中身は、見えなくなります。</div>
                      </>
                    )}
                  </AdvancedSection>
                  <AdvancedSection title="起動コマンド" anchor="command" summary={command.trim() || args.length ? "変更あり" : "イメージの既定"} open={openSections.command} onToggle={(open) => toggleSection("command", open)}>
                    <label className="lbl">起動コマンド<input className="inp mono" value={command} onChange={(event) => setCommand(event.target.value)} placeholder="空なら、イメージの既定" /></label>
                    <label className="lbl">起動引数(1 行に 1 つ)<textarea className="inp mono" rows={3} value={argsText} onChange={(event) => setArgsText(event.target.value)} /></label>
                  </AdvancedSection>
                </>
              )}

              {/* 6. 確認 */}
              {step === LAST_STEP && (
                <>
                  <dl className="kv card pad" style={{ margin: 0 }}>
                    <div><dt>リポジトリ</dt><dd className="mono">{repository}</dd></div>
                    <div><dt>ブランチ</dt><dd className="mono">{selectedBranch}</dd></div>
                    <div><dt>ビルド</dt><dd>{selectedMethod === "dockerfile" ? selectedDockerfile : "自動で判定"}</dd></div>
                    <div><dt>公開</dt><dd>{expose ? `する(ポート ${port})` : "しない"}</dd></div>
                    <div><dt>大きさ</dt><dd>{spec}</dd></div>
                    <div><dt>自動で更新</dt><dd>{autoUpdate ? "する" : "しない"}</dd></div>
                    {expose && subdomain.trim() && <div><dt>好きな名前の URL</dt><dd className="mono">{subdomain.trim()}-run.{status.data?.baseDomain}</dd></div>}
                    {database && <div><dt>データベース</dt><dd>{databaseChoice.label}</dd></div>}
                    {useStorage && <div><dt>データの永続化</dt><dd className="mono">{mountPath}({mountSize} MB)</dd></div>}
                    {envCount > 0 && <div><dt>環境変数</dt><dd>{envCount} 件</dd></div>}
                    {(command.trim() || args.length > 0) && <div><dt>起動コマンド</dt><dd className="mono">{[command.trim(), ...args].filter(Boolean).join(" ")}</dd></div>}
                  </dl>
                  <div className="card pad" style={{ fontSize: 13 }}>
                    「公開する」を押すと、次のことが起きます。
                    <ul style={{ margin: "6px 0 0", paddingLeft: 18 }}>
                      <li><span className="mono">{selectedBranch}</span> ブランチに、<span className="mono">.github/workflows/launchs.yml</span> を追加するコミットが 1 つ増えます。</li>
                      <li>ビルドしたイメージは、<b>誰でも取得できる状態</b>で公開されます。秘密の値は、コードに含めないでください。</li>
                    </ul>
                  </div>
                  {full && <div className="badge b-warn" role="alert" style={{ whiteSpace: "normal", borderRadius: 6, padding: "8px 12px" }}>上限に達しているため、作れない可能性があります。</div>}
                </>
              )}
              {error && alert(error)}
            </div>

            <div className="row" style={{ justifyContent: "flex-end" }}>
              <a className="lnk" style={{ marginRight: "auto", display: "inline-flex", alignItems: "center" }} href={docsUrl("github-why", STEP_ANCHORS[step])} target="_blank" rel="noopener noreferrer">なんで?(このページの説明)</a>
              <button className="btn" type="button" onClick={() => { setError(""); step === 0 ? onClose() : setStep(step - 1) }}>{step === 0 ? "キャンセル" : "戻る"}</button>
              {step > 0 && step < LAST_STEP && <button className="btn primary" type="button" onClick={next} disabled={step === STEP.build && !sourceReady}>次へ</button>}
              {step === LAST_STEP && <button className="btn primary" type="button" onClick={() => void create()} disabled={busy}>{busy && <span className="spinner" aria-hidden="true" />}{busy ? "準備しています…" : "公開する"}</button>}
            </div>
          </>
        )}
      </div>
    </div>
  )
}
