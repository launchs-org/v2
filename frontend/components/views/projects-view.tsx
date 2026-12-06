"use client"

import { useState } from "react"
import useSWR from "swr"
import Button from "@mui/material/Button"
import InputAdornment from "@mui/material/InputAdornment"
import Link from "@mui/material/Link"
import Paper from "@mui/material/Paper"
import Table from "@mui/material/Table"
import TableBody from "@mui/material/TableBody"
import TableCell from "@mui/material/TableCell"
import TableContainer from "@mui/material/TableContainer"
import TableHead from "@mui/material/TableHead"
import TableRow from "@mui/material/TableRow"
import TextField from "@mui/material/TextField"
import Typography from "@mui/material/Typography"
import AddIcon from "@mui/icons-material/Add"
import SearchIcon from "@mui/icons-material/Search"
import { api, authenticatedFetcher } from "@/lib/api"
import type { ProjectViewProps } from "@/lib/nav"
import { validateProjectName } from "@/lib/project-name"
import type { DeployListResponse, Project, VolumeListResponse } from "@/lib/types"
import { Badge, Modal, ToastNotice } from "@/components/ui-kit"
import { TasksView } from "@/components/views/tasks-view"

type ProjectsViewProps = Pick<ProjectViewProps, "nav" | "refreshInterval"> & { projects: Project[]; onRefresh: () => Promise<unknown> }

/**
 * プロジェクトの中の、資源の数(行ごとに取る)。
 *
 * @param props.project プロジェクト。
 * @param props.kind 数える資源(デプロイかボリューム)。
 * @param props.refreshInterval 自動更新の間隔。
 */
function ResourceCount({ project, kind, refreshInterval }: { project: Project; kind: "deploys" | "volumes"; refreshInterval: number }) {
  // 一覧を取って、件数だけを出す。
  const { data } = useSWR<DeployListResponse & VolumeListResponse>(`/api/v1/projects/${encodeURIComponent(project.projectId)}/${kind}?limit=100`, authenticatedFetcher, { refreshInterval })
  // 読み込み中は「…」を出す。
  return <>{data ? data[kind].length : "…"}</>
}

/**
 * プロジェクトの一覧の画面(作成、名前の変更、削除)。
 *
 * @param props.projects プロジェクトの一覧。
 * @param props.onRefresh 一覧を取り直す。
 */
export function ProjectsView({ projects, refreshInterval, onRefresh, nav }: ProjectsViewProps) {
  const [modal, setModal] = useState<"create" | "rename" | "delete" | null>(null)
  const [target, setTarget] = useState<Project | null>(null)
  const [name, setName] = useState("")
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState("")
  const [toast, setToast] = useState<{ message: string; error: boolean } | null>(null)
  const [search, setSearch] = useState("")
  const keyword = search.trim().toLowerCase()
  const rows = projects.filter((project) => !keyword || project.name.toLowerCase().includes(keyword) || project.projectId.toLowerCase().includes(keyword))
  const problem = validateProjectName(name.trim())

  /** 作成のダイアログを開く。 */
  function openCreate() {
    setName("")
    setError("")
    setModal("create")
  }

  /** 作成か名前変更を送る。作成したら、そのプロジェクトを開く。 */
  async function submit(event: React.FormEvent) {
    event.preventDefault()
    if (problem) return
    setBusy(true)
    setError("")
    try {
      if (modal === "create") {
        const created = await api.post<{ projectId: string }>("/api/v1/projects", { name: name.trim() })
        await onRefresh()
        setModal(null)
        nav.openProject({ projectId: created.projectId, name: name.trim(), status: "active" })
      } else if (modal === "rename" && target) {
        await api.patch(`/api/v1/projects/${encodeURIComponent(target.projectId)}`, { name: name.trim() })
        await onRefresh()
        setModal(null)
        setToast({ message: "名前を変更しました", error: false })
      }
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : "保存できませんでした")
    } finally {
      setBusy(false)
    }
  }

  /** 削除を頼む(実体の削除は、非同期に進む)。 */
  async function remove() {
    if (!target) return
    setBusy(true)
    try {
      await api.delete(`/api/v1/projects/${encodeURIComponent(target.projectId)}`)
      await onRefresh()
      setModal(null)
      setToast({ message: "削除を受け付けました", error: false })
    } catch (caught) {
      setModal(null)
      setToast({ message: caught instanceof Error ? caught.message : "削除できませんでした", error: true })
    } finally {
      setBusy(false)
    }
  }

  return (
    <>
      <div className="ws">
        {/* Google Cloud のコンソールの一覧と同じ、見出し・絞り込み・表の並び。 */}
        <Paper variant="outlined" sx={{ borderRadius: "8px", overflow: "hidden" }}>
          <div className="row" style={{ padding: "16px 20px", gap: 12 }}>
            <Typography variant="h6" component="h1" sx={{ fontWeight: 400, flex: "1 1 auto" }}>プロジェクト <span className="mut">({projects.length})</span></Typography>
            <Button variant="contained" startIcon={<AddIcon />} onClick={openCreate}>プロジェクトを作成</Button>
          </div>
          <div style={{ padding: "0 20px 12px" }}>
            <TextField size="small" fullWidth value={search} onChange={(event) => setSearch(event.target.value)} placeholder="プロジェクトを探す" slotProps={{ htmlInput: { "aria-label": "検索" }, input: { startAdornment: <InputAdornment position="start"><SearchIcon fontSize="small" /></InputAdornment> } }} />
          </div>
          <TableContainer>
            <Table size="small" aria-label="プロジェクトの一覧">
              <TableHead>
                <TableRow><TableCell>名前</TableCell><TableCell>状態</TableCell><TableCell>デプロイ</TableCell><TableCell>ボリューム</TableCell><TableCell>ID</TableCell><TableCell>操作</TableCell></TableRow>
              </TableHead>
              <TableBody>
                {rows.map((project) => (
                  <TableRow key={project.projectId} hover>
                    {/* 名前(押すと開く)。削除中は開けないので、文字だけにする。 */}
                    <TableCell>{project.status === "deleting" ? project.name : <Link component="button" type="button" underline="hover" aria-label={`${project.name} を開く`} onClick={() => nav.openProject(project)} sx={{ fontSize: 14 }}>{project.name}</Link>}</TableCell>
                    <TableCell><Badge status={project.status} /></TableCell>
                    <TableCell><ResourceCount project={project} kind="deploys" refreshInterval={refreshInterval} /></TableCell>
                    <TableCell><ResourceCount project={project} kind="volumes" refreshInterval={refreshInterval} /></TableCell>
                    <TableCell><span className="mono" style={{ whiteSpace: "nowrap" }}>{project.projectId.slice(0, 22)}</span></TableCell>
                    {/* 削除中は変えられない。削除に失敗したものは、削除をやり直せる。 */}
                    <TableCell sx={{ whiteSpace: "nowrap" }}>
                      <Button size="small" disabled={project.status !== "active"} onClick={() => { setTarget(project); setName(project.name); setError(""); setModal("rename") }}>名前変更</Button>
                      <Button size="small" color="error" disabled={project.status === "deleting"} onClick={() => { setTarget(project); setModal("delete") }}>削除</Button>
                    </TableCell>
                  </TableRow>
                ))}
                {rows.length === 0 && <TableRow><TableCell colSpan={6} align="center" sx={{ color: "text.secondary", py: 4 }}>{projects.length === 0 ? "プロジェクトがありません。「プロジェクトを作成」から、最初のプロジェクトを作成してください。" : "一致するプロジェクトがありません。"}</TableCell></TableRow>}
              </TableBody>
            </Table>
          </TableContainer>
        </Paper>
      </div>
      {/* 全てのプロジェクトのタスク(作成・削除を含む。削除したプロジェクトのものも)。 */}
      <div className="ws" style={{ marginTop: 28 }}>
        <h2 className="h2 disp" style={{ marginBottom: 12 }}>タスク</h2>
        <TasksView projects={projects} refreshInterval={refreshInterval} nav={nav} />
      </div>
      {(modal === "create" || modal === "rename") && (
        <Modal title={modal === "create" ? "プロジェクトを作成" : "名前を変更"} onClose={() => setModal(null)} footer={<><button className="btn" type="button" onClick={() => setModal(null)}>やめる</button><button className="btn primary" type="submit" form="project-form" disabled={busy || problem !== null}>{modal === "create" ? "作成" : "保存"}</button></>}>
          <form id="project-form" onSubmit={submit} style={{ display: "flex", flexDirection: "column", gap: 10 }}>
            <label className="lbl">プロジェクト名<input className="inp" value={name} onChange={(event) => setName(event.target.value)} maxLength={64} placeholder="my-app" autoFocus /></label>
            <div className="faint" style={{ fontSize: 12.5 }}>英数字とハイフン、1〜64文字。</div>
            {name.trim() !== "" && problem && <div className="err" role="alert">{problem}</div>}
            {error && <div className="err" role="alert">{error}</div>}
          </form>
        </Modal>
      )}
      {modal === "delete" && target && (
        <Modal title="プロジェクトを削除しますか?" onClose={() => setModal(null)} footer={<><button className="btn" type="button" onClick={() => setModal(null)}>やめる</button><button className="btn warn" type="button" onClick={() => void remove()} disabled={busy}>削除する</button></>}>
          <div><b>{target.name}</b> と、配下のデプロイ・Ingress・ボリュームを削除します。元に戻せません。</div>
        </Modal>
      )}
      {toast && <ToastNotice message={toast.message} type={toast.error ? "error" : "success"} onDismiss={() => setToast(null)} />}
    </>
  )
}
