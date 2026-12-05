"use client"

import { docsUrl } from "@/lib/docs"
import { useEffect, useState } from "react"
import useSWR from "swr"
import { authenticatedFetcher } from "@/lib/api"
import { usePending } from "@/lib/pending"
import { rememberedWizard } from "@/lib/github"
import { BookIcon, ChecklistIcon, FileCodeIcon, GearIcon, GraphIcon, LogIcon, MeterIcon, PersonIcon, PulseIcon, RepoIcon, TagIcon, WorkflowIcon, type Icon } from "@primer/octicons-react"
import { Logo } from "@/components/logo"
import type { DeployTab, Nav, Selection, View } from "@/lib/nav"
import type { Project, ProjectEventListResponse, ProjectListResponse, ProjectTaskListResponse, User } from "@/lib/types"
import { useNarrow } from "@/lib/use-narrow"
import { PendingPopover } from "@/components/pending-popover"
import { ErrorState, LoadingState } from "@/components/ui-kit"
import { ProjectsView } from "@/components/views/projects-view"
import { CanvasView } from "@/components/views/canvas-view"
import { ConfigMapsView } from "@/components/views/configmaps-view"
import { EventsView } from "@/components/views/events-view"
import { TagsView } from "@/components/views/tags-view"
import { MetricsView } from "@/components/views/metrics-view"
import { TasksView } from "@/components/views/tasks-view"
import { LogsView } from "@/components/views/logs-view"
import { SettingsView } from "@/components/views/settings-view"
import { QuotaView } from "@/components/views/quota-view"
import { AccountView } from "@/components/views/account-view"

/** 画面の名前。 */
const LABEL: Record<View, string> = { projects: "プロジェクト", quota: "クォータ", account: "アカウント設定", canvas: "構成図", configmaps: "ConfigMap", tags: "タグ", metrics: "メトリクス", tasks: "タスク", events: "イベント", logs: "ログ", settings: "設定" }

/** プロジェクトの中のタブ(上のバー)。 */
const PROJECT_TABS: View[] = ["canvas", "configmaps", "tags", "metrics", "tasks", "events", "logs", "settings"]

/** 最後に開いたプロジェクトを覚えるキー(localStorage)。 */
const LAST_PROJECT_KEY = "launchs.lastProject"

type ConsoleShellProps = { user: User; onLogout: () => Promise<void> }

/** タブの Octicon。 */
const TAB_ICON: Record<View, Icon> = { projects: RepoIcon, quota: MeterIcon, account: PersonIcon, canvas: WorkflowIcon, configmaps: FileCodeIcon, tags: TagIcon, metrics: GraphIcon, tasks: ChecklistIcon, events: PulseIcon, logs: LogIcon, settings: GearIcon }

/** タブの中身(Octicon と名前)。 */
function TabLabel({ view, label }: { view: View; label: string }) {
  const Octicon = TAB_ICON[view]
  return <span className="tab-body"><Octicon size={16} />{label}</span>
}

/**
 * ログイン後の外枠(GitHub 風)。上のバー(1 段目はロゴ、ユーザー / プロジェクト、操作。2 段目はタブ)と、残りの全てを使う本体。
 * 本体の既定は「構成図」(キャンバス)。カードを押すと、右にパネルが開く。
 *
 * @param props.user ログインしているユーザー。
 * @param props.onLogout ログアウトするとき。
 */
export function ConsoleShell({ user, onLogout }: ConsoleShellProps) {
  const [view, setView] = useState<View>("projects")
  // Google Drive の接続から戻ってきたとき(URL に ?google=…)は、アカウント設定を開く(結果の知らせは、そちらが出す)。
  useEffect(() => {
    if (new URLSearchParams(window.location.search).has("google")) setView("account")
  }, [])
  // スマホでは、構成図の代わりにリソースの表を出すので、タブの名前も合わせる。
  const narrow = useNarrow()
  const [projectId, setProjectId] = useState("")
  const [selection, setSelection] = useState<Selection | null>(null)
  const [deployTab, setDeployTab] = useState<DeployTab>("overview")
  const [wizardOpen, setWizardOpen] = useState(false)
  const [userMenu, setUserMenu] = useState(false)
  const [polling, setPolling] = useState(true)
  const refreshInterval = polling ? 5000 : 0
  const { data, error, mutate } = useSWR<ProjectListResponse>("/api/v1/projects?limit=100", authenticatedFetcher, { refreshInterval, revalidateOnFocus: true, refreshWhenHidden: false })
  const projects = data?.projects ?? []
  const project: Project | undefined = projects.find((candidate) => candidate.projectId === projectId)
  const inProject = project !== undefined && PROJECT_TABS.includes(view)

  // ユーザーメニューは、外を押したとき、または Esc で閉じる。
  useEffect(() => {
    if (!userMenu) return
    const close = (event: MouseEvent | KeyboardEvent) => {
      if (event instanceof KeyboardEvent) { if (event.key === "Escape") setUserMenu(false); return }
      if (!(event.target instanceof Element) || !event.target.closest("[data-user-menu]")) setUserMenu(false)
    }
    document.addEventListener("mousedown", close)
    document.addEventListener("keydown", close)
    return () => { document.removeEventListener("mousedown", close); document.removeEventListener("keydown", close) }
  }, [userMenu])

  // 最後に開いたプロジェクトを、読み込みが終わったとき、一度だけ開く(再読み込みしても、続きから)。
  useEffect(() => {
    if (!data || projectId) return
    let last = ""
    try { last = window.localStorage.getItem(LAST_PROJECT_KEY) ?? "" } catch { /* 保存できない環境では、一覧から始める */ }
    const found = data.projects.find((candidate) => candidate.projectId === last)
    if (found) { setProjectId(found.projectId); setView("canvas") }
  }, [data, projectId])

  // GitHub の許可の画面から、ウィザードに戻る(許可できなかったときも、ウィザードで、やり直せる)。
  useEffect(() => {
    if (!data) return
    const resume = rememberedWizard()
    if (!resume || !new URLSearchParams(window.location.search).get("github")) return
    window.history.replaceState(null, "", window.location.pathname)
    if (data.projects.some((candidate) => candidate.projectId === resume)) { setProjectId(resume); setView("canvas"); setWizardOpen(true) }
  }, [data])

  // 画面を移る操作(各画面に渡す)。
  const nav: Nav = {
    go: (next) => { setView(next); setSelection(null) },
    select: (next) => { setView("canvas"); setSelection(next); if (next.kind === "deploy") setDeployTab(next.tab ?? "overview") },
    openDeploy: (id, tab = "overview") => { setView("canvas"); setSelection({ kind: "deploy", id }); setDeployTab(tab) },
    closePanel: () => setSelection(null),
    openProject: (next) => {
      setProjectId(next.projectId); setView("canvas"); setSelection(null)
      try { window.localStorage.setItem(LAST_PROJECT_KEY, next.projectId) } catch { /* 保存できなくても、動く */ }
    },
    openWizard: () => setWizardOpen(true),
  }

  return (
    <div className="app">
      <div className="shell">
        <header className="topnav">
          <button className="btn ghost ico" type="button" onClick={() => nav.go("projects")} aria-label="プロジェクト一覧へ"><Logo /></button>
          <button className={`crumb owner ${project ? "" : "strong"}`} type="button" onClick={() => nav.go("projects")} title="プロジェクト一覧">{user.userName}</button>
          {project && (
            <>
              <span className="faint crumb-sep owner" aria-hidden="true">/</span>
              <select className="inp crumb-select" value={project.projectId} onChange={(event) => { const next = projects.find((candidate) => candidate.projectId === event.target.value); if (next) nav.openProject(next) }} aria-label="プロジェクトを切り替え">
                {projects.map((candidate) => <option key={candidate.projectId} value={candidate.projectId}>{candidate.name}</option>)}
              </select>
            </>
          )}
          <div className="tabs" role="tablist">
            {inProject
              ? PROJECT_TABS.map((key) => <button key={key} type="button" role="tab" aria-selected={view === key} className={`tab ${view === key ? "on" : ""}`} onClick={() => nav.go(key)}><TabLabel view={key} label={key === "canvas" && narrow ? "リソース" : LABEL[key]} />{key === "events" && project && <EventsTabBadge project={project} refreshInterval={refreshInterval} />}{key === "tasks" && project && <TasksTabBadge project={project} refreshInterval={refreshInterval} />}</button>)
              : (["projects", "quota", "account"] as View[]).map((key) => <button key={key} type="button" role="tab" aria-selected={view === key} className={`tab ${view === key ? "on" : ""}`} onClick={() => nav.go(key)}><TabLabel view={key} label={LABEL[key]} />{key === "projects" && data && <span className="counter">{projects.length}</span>}</button>)}
          </div>
          <div className="grow" />
          {project && <TopPending project={project} refreshInterval={refreshInterval} nav={nav} />}
          {/* 利用者向けのドキュメント(新しいタブで開く)。狭い画面では、ユーザーメニューに入れる */}
          {!narrow && <a className="btn sm ghost" href={docsUrl()} target="_blank" rel="noopener noreferrer" title="使い方のドキュメントを、新しいタブで開く"><BookIcon size={16} />ドキュメント</a>}
          <button className="btn sm ghost" type="button" onClick={() => setPolling((current) => !current)} title="自動更新の切り替え"><span className={`badge ${polling ? "b-ok live" : "b-dim"}`}><i />{polling ? "自動更新" : "更新停止"}</span></button>
          <div style={{ position: "relative" }} data-user-menu>
            <button className="btn ico ghost" type="button" onClick={() => setUserMenu((current) => !current)} aria-label="ユーザーメニュー" aria-expanded={userMenu}><span className="avatar">{user.userName.slice(0, 1).toUpperCase()}</span></button>
            {userMenu && (
              <div className="addmenu" style={{ width: 220 }} role="menu" onClick={() => setUserMenu(false)}>
                <div style={{ padding: "6px 10px", fontWeight: 500, overflow: "hidden", textOverflow: "ellipsis" }}>{user.userName}</div>
                <button type="button" role="menuitem" onClick={() => nav.go("projects")}><span className="t">プロジェクト一覧</span></button>
                <button type="button" role="menuitem" onClick={() => nav.go("quota")}><span className="t">クォータ</span></button>
                <button type="button" role="menuitem" onClick={() => nav.go("account")}><span className="t">アカウント設定</span></button>
                <button type="button" role="menuitem" onClick={() => window.open(docsUrl(), "_blank", "noopener,noreferrer")}><span className="t">ドキュメント</span></button>
                <button type="button" role="menuitem" onClick={() => void onLogout()}><span className="t" style={{ color: "var(--bad)" }}>ログアウト</span></button>
              </div>
            )}
          </div>
        </header>

        {error && !data && <div className="page"><ErrorState message="API に接続できません。" onRetry={() => void mutate()} /></div>}
        {!data && !error && <div className="page"><LoadingState /></div>}
        {data && view === "projects" && <div className="page"><ProjectsView projects={projects} refreshInterval={refreshInterval} onRefresh={mutate} nav={nav} /></div>}
        {data && view === "quota" && <div className="page"><QuotaView refreshInterval={refreshInterval} /></div>}
        {data && view === "account" && <div className="page"><AccountView user={user} refreshInterval={refreshInterval} onLogout={onLogout} /></div>}
        {data && !project && PROJECT_TABS.includes(view) && <div className="page"><ProjectsView projects={projects} refreshInterval={refreshInterval} onRefresh={mutate} nav={nav} /></div>}
        {project && view === "canvas" && <CanvasView project={project} refreshInterval={refreshInterval} nav={nav} selection={selection} deployTab={deployTab} onDeployTabChange={setDeployTab} wizardOpen={wizardOpen} onWizardClose={() => setWizardOpen(false)} />}
        {project && view === "configmaps" && <div className="page"><ConfigMapsView project={project} refreshInterval={refreshInterval} nav={nav} /></div>}
        {project && view === "tags" && <div className="page"><TagsView project={project} refreshInterval={refreshInterval} nav={nav} /></div>}
        {project && view === "metrics" && <div className="page"><MetricsView project={project} refreshInterval={refreshInterval} /></div>}
        {project && view === "tasks" && <div className="page fill"><TasksView project={project} refreshInterval={refreshInterval} nav={nav} /></div>}
        {project && view === "events" && <div className="page fill"><EventsView project={project} refreshInterval={refreshInterval} nav={nav} /></div>}
        {project && view === "logs" && <div className="page fill"><LogsView project={project} refreshInterval={refreshInterval} nav={nav} /></div>}
        {project && view === "settings" && <div className="page"><SettingsView project={project} refreshInterval={refreshInterval} nav={nav} onChanged={() => void mutate()} /></div>}
      </div>
    </div>
  )
}

/**
 * 「イベント」タブの、警告の件数(直近 1 時間の警告。多くても 99+)。0 のときは、出さない。
 *
 * @param props.project プロジェクト。
 * @param props.refreshInterval 自動更新の間隔(ミリ秒)。
 */
function EventsTabBadge({ project, refreshInterval }: { project: Project; refreshInterval: number }) {
  const { data } = useSWR<ProjectEventListResponse>(`/api/v1/projects/${encodeURIComponent(project.projectId)}/events?type=Warning&limit=100`, authenticatedFetcher, { refreshInterval, revalidateOnFocus: true, refreshWhenHidden: false })
  // 直近 1 時間に最後に起きた警告だけを数える(古い警告で、いつまでも赤くならないように)。
  const since = Date.now() - 60 * 60 * 1000
  const recent = (data?.events ?? []).filter((event) => new Date(event.lastSeenAt).getTime() >= since).length
  if (recent === 0) return null
  return <span className="counter warn" aria-label={`直近 1 時間の警告 ${recent} 件`}>{recent > 99 ? "99+" : recent}</span>
}

/** 「タスク」のタブの印。実行中があれば青、直近の失敗があれば橙の数を出す。 */
function TasksTabBadge({ project, refreshInterval }: { project: Project; refreshInterval: number }) {
  const { data } = useSWR<ProjectTaskListResponse>(`/api/v1/projects/${encodeURIComponent(project.projectId)}/tasks?limit=1`, authenticatedFetcher, { refreshInterval, revalidateOnFocus: true, refreshWhenHidden: false })
  const running = data?.counts.running ?? 0
  const failed = data?.counts.failedRecent ?? 0
  if (running === 0 && failed === 0) return null
  const failedFirst = failed > 0 && running === 0
  const count = failedFirst ? failed : running
  // 実行中があれば、回転マークつきの青い数。なければ、失敗の数(黄)。
  return <span className={`counter ${failedFirst ? "warn" : "run"}`} aria-label={failedFirst ? `直近 24 時間の失敗 ${failed} 件` : `実行中 ${running} 件`}>{!failedFirst && <span className="spinner" aria-hidden style={{ width: 8, height: 8, borderWidth: 1.5 }} />}{count > 99 ? "99+" : count}</span>
}

/** 上のバーの、反映待ち(プロジェクトごとに集計する)。 */
function TopPending({ project, refreshInterval, nav }: { project: Project; refreshInterval: number; nav: Nav }) {
  const pending = usePending(project, refreshInterval)
  return <PendingPopover pending={pending} nav={nav} />
}
