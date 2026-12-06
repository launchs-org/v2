"use client"

import { docsUrl } from "@/lib/docs"
import { useEffect, useState } from "react"
import useSWR from "swr"
import Breadcrumbs from "@mui/material/Breadcrumbs"
import Button from "@mui/material/Button"
import Link from "@mui/material/Link"
import Menu from "@mui/material/Menu"
import MenuItem from "@mui/material/MenuItem"
import Switch from "@mui/material/Switch"
import ArrowDropDownIcon from "@mui/icons-material/ArrowDropDown"
import AssignmentOutlinedIcon from "@mui/icons-material/AssignmentOutlined"
import FolderOutlinedIcon from "@mui/icons-material/FolderOutlined"
import HubOutlinedIcon from "@mui/icons-material/HubOutlined"
import InsertChartOutlinedIcon from "@mui/icons-material/InsertChartOutlined"
import LabelOutlinedIcon from "@mui/icons-material/LabelOutlined"
import NavigateNextIcon from "@mui/icons-material/NavigateNext"
import NotificationsNoneIcon from "@mui/icons-material/NotificationsNone"
import OpenInNewIcon from "@mui/icons-material/OpenInNew"
import PersonOutlineIcon from "@mui/icons-material/PersonOutlined"
import SettingsOutlinedIcon from "@mui/icons-material/SettingsOutlined"
import SpeedIcon from "@mui/icons-material/Speed"
import SubjectIcon from "@mui/icons-material/Subject"
import DescriptionOutlinedIcon from "@mui/icons-material/DescriptionOutlined"
import { authenticatedFetcher } from "@/lib/api"
import { usePending } from "@/lib/pending"
import { rememberedWizard } from "@/lib/github"
import type { DeployTab, Nav, Selection, View } from "@/lib/nav"
import type { Project, ProjectEventListResponse, ProjectListResponse, ProjectTaskListResponse, User } from "@/lib/types"
import { useNarrow } from "@/lib/use-narrow"
import { AccountMenu, AppFrame, type NavSection } from "@/components/app-frame"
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

/** プロジェクトの中の画面(左のナビゲーション)。 */
const PROJECT_TABS: View[] = ["canvas", "configmaps", "tags", "metrics", "tasks", "events", "logs", "settings"]

/** アカウント全体の画面(左のナビゲーション)。 */
const ACCOUNT_TABS: View[] = ["projects", "quota", "account"]

/** 左のナビゲーションのアイコン。 */
const ICON: Record<View, React.ReactNode> = {
  projects: <FolderOutlinedIcon fontSize="small" />, quota: <SpeedIcon fontSize="small" />, account: <PersonOutlineIcon fontSize="small" />,
  canvas: <HubOutlinedIcon fontSize="small" />, configmaps: <DescriptionOutlinedIcon fontSize="small" />, tags: <LabelOutlinedIcon fontSize="small" />,
  metrics: <InsertChartOutlinedIcon fontSize="small" />, tasks: <AssignmentOutlinedIcon fontSize="small" />, events: <NotificationsNoneIcon fontSize="small" />,
  logs: <SubjectIcon fontSize="small" />, settings: <SettingsOutlinedIcon fontSize="small" />,
}

/** 最後に開いたプロジェクトを覚えるキー(localStorage)。 */
const LAST_PROJECT_KEY = "launchs.lastProject"

type ConsoleShellProps = { user: User; onLogout: () => Promise<void> }

/**
 * ログイン後の外枠(Google Cloud のコンソール風)。上は白いバー、左はナビゲーション、本体の上にパンくずと操作。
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
  // スマホでは、構成図の代わりにリソースの表を出すので、名前も合わせる。
  const narrow = useNarrow()
  // 左のナビゲーションの開閉。広い画面は開いて、狭い画面は閉じて始める。
  const [navOpen, setNavOpen] = useState(true)
  useEffect(() => { setNavOpen(!narrow) }, [narrow])
  const [projectId, setProjectId] = useState("")
  const [selection, setSelection] = useState<Selection | null>(null)
  const [deployTab, setDeployTab] = useState<DeployTab>("overview")
  const [wizardOpen, setWizardOpen] = useState(false)
  const [polling, setPolling] = useState(true)
  const refreshInterval = polling ? 5000 : 0
  const { data, error, mutate } = useSWR<ProjectListResponse>("/api/v1/projects?limit=100", authenticatedFetcher, { refreshInterval, revalidateOnFocus: true, refreshWhenHidden: false })
  const projects = data?.projects ?? []
  const project: Project | undefined = projects.find((candidate) => candidate.projectId === projectId)
  const inProject = project !== undefined && PROJECT_TABS.includes(view)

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

  /** 画面の名前(狭い画面の構成図は「リソース」)。 */
  const label = (key: View) => (key === "canvas" && narrow ? "リソース" : LABEL[key])

  /** 左のナビゲーションの項目。 */
  const entry = (key: View, info?: React.ReactNode) => ({ key, label: label(key), icon: ICON[key], info })

  // プロジェクトを開いているときは、その中の画面と、全体の画面を、分けて出す。
  const sections: NavSection[] = inProject && project
    ? [
        {
          title: "プロジェクト",
          items: PROJECT_TABS.map((key) => entry(key,
            key === "events" ? <EventsTabBadge project={project} refreshInterval={refreshInterval} />
              : key === "tasks" ? <TasksTabBadge project={project} refreshInterval={refreshInterval} />
                : undefined)),
        },
        // 「プロジェクト」は、見出しと紛れないように、「プロジェクト一覧」にする。
        { title: "アカウント", items: ACCOUNT_TABS.map((key) => ({ ...entry(key), label: key === "projects" ? "プロジェクト一覧" : LABEL[key] })) },
      ]
    : [{ items: ACCOUNT_TABS.map((key) => entry(key, key === "projects" && data ? <span className="counter">{projects.length}</span> : undefined)) }]

  // プロジェクトを選ぶメニューを開いている位置(閉じているときは null)。
  const [pickerAnchor, setPickerAnchor] = useState<HTMLElement | null>(null)

  // パンくず(プロジェクト > 名前 > 画面)。
  const crumbs: { text: string; view: View }[] = inProject && project
    ? [{ text: LABEL.projects, view: "projects" }, { text: project.name, view: "canvas" }, { text: label(view), view }]
    : [{ text: "Launchs", view: "projects" }, { text: LABEL[view], view }]

  return (
    <AppFrame
      brand="Launchs"
      onBrand={() => nav.go("projects")}
      start={project && (
        <>
          {/* プロジェクトの選択(Google Cloud のコンソールの、プロジェクトの選択と同じ位置)。 */}
          <Button color="inherit" aria-label="プロジェクトを切り替え" aria-haspopup="menu" onClick={(event) => setPickerAnchor(event.currentTarget)} endIcon={<ArrowDropDownIcon />} sx={{ ml: 1, maxWidth: { xs: 140, sm: 280 }, border: "1px solid var(--ui-line)", color: "var(--ui-text)", justifyContent: "space-between" }}>
            <span style={{ overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap" }}>{project.name}</span>
          </Button>
          <Menu anchorEl={pickerAnchor} open={pickerAnchor !== null} onClose={() => setPickerAnchor(null)} slotProps={{ paper: { sx: { minWidth: 240, border: "1px solid var(--ui-line)" } } }}>
            {projects.map((candidate) => <MenuItem key={candidate.projectId} selected={candidate.projectId === project.projectId} onClick={() => { setPickerAnchor(null); nav.openProject(candidate) }}>{candidate.name}</MenuItem>)}
          </Menu>
        </>
      )}
      end={(
        <>
          {/* 利用者向けのドキュメント(新しいタブで開く)。狭い画面では、ユーザーメニューに入れる。 */}
          {!narrow && <Button color="inherit" href={docsUrl()} target="_blank" rel="noopener noreferrer" endIcon={<OpenInNewIcon fontSize="small" />} sx={{ color: "var(--ui-text-mut)" }}>ドキュメント</Button>}
          <AccountMenu userName={user.userName} items={[
            ...ACCOUNT_TABS.map((key) => ({ label: key === "projects" ? "プロジェクト一覧" : LABEL[key], onClick: () => nav.go(key) })),
            { label: "ドキュメント", onClick: () => { window.open(docsUrl(), "_blank", "noopener,noreferrer") } },
            { label: "ログアウト", onClick: () => void onLogout() },
          ]} />
        </>
      )}
      sections={sections}
      activeKey={view}
      onNavigate={(key) => { nav.go(key as View); if (narrow) setNavOpen(false) }}
      navOpen={navOpen}
      onToggleNav={() => setNavOpen((current) => !current)}
    >
      <div className="topbar">
        <div className="topbar-crumbs">
          <Breadcrumbs aria-label="パンくず" separator={<NavigateNextIcon fontSize="small" />} sx={{ fontSize: 14 }}>
            {crumbs.map((crumb, index) => index < crumbs.length - 1
              ? <Link key={crumb.text} component="button" type="button" underline="hover" onClick={() => nav.go(crumb.view)} sx={{ fontSize: 14, maxWidth: 160, overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap" }}>{crumb.text}</Link>
              : <span key={crumb.text} style={{ color: "var(--ui-text)", fontWeight: 500 }}>{crumb.text}</span>)}
          </Breadcrumbs>
        </div>
        {project && <TopPending project={project} refreshInterval={refreshInterval} nav={nav} />}
        <label className="sr-status" style={{ cursor: "pointer" }}>
          <Switch size="small" checked={polling} onChange={(event) => setPolling(event.target.checked)} slotProps={{ input: { "aria-label": "自動更新の切り替え" } }} />
          {narrow ? null : "自動更新"}
        </label>
      </div>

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
    </AppFrame>
  )
}

/**
 * 「イベント」の、警告の件数(直近 1 時間の警告。多くても 99+)。0 のときは、出さない。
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

/** 「タスク」の印。実行中があれば青、直近の失敗があれば橙の数を出す。 */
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

/** 本体の上の、反映待ち(プロジェクトごとに集計する)。 */
function TopPending({ project, refreshInterval, nav }: { project: Project; refreshInterval: number; nav: Nav }) {
  const pending = usePending(project, refreshInterval)
  return <PendingPopover pending={pending} nav={nav} />
}
