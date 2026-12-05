"use client"

import { useState } from "react"
import useSWR from "swr"
import Box from "@cloudscape-design/components/box"
import Button from "@cloudscape-design/components/button"
import Header from "@cloudscape-design/components/header"
import Link from "@cloudscape-design/components/link"
import Table from "@cloudscape-design/components/table"
import TextFilter from "@cloudscape-design/components/text-filter"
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
        {/* AWS のコンソールの一覧と同じ、見出し・絞り込み・表の並び。 */}
        <Table
          variant="container"
          trackBy="projectId"
          items={rows}
          columnDefinitions={[
            // 名前(押すと開く)。削除中は開けないので、文字だけにする。
            { id: "name", header: "名前", isRowHeader: true, cell: (project) => project.status === "deleting" ? project.name : <Link href="#canvas" ariaLabel={`${project.name} を開く`} onFollow={(event) => { event.preventDefault(); nav.openProject(project) }}>{project.name}</Link> },
            { id: "status", header: "状態", cell: (project) => <Badge status={project.status} /> },
            { id: "deploys", header: "デプロイ", cell: (project) => <ResourceCount project={project} kind="deploys" refreshInterval={refreshInterval} /> },
            { id: "volumes", header: "ボリューム", cell: (project) => <ResourceCount project={project} kind="volumes" refreshInterval={refreshInterval} /> },
            { id: "id", header: "ID", cell: (project) => <span className="mono" style={{ whiteSpace: "nowrap" }}>{project.projectId.slice(0, 22)}</span> },
            // 削除中は変えられない。削除に失敗したものは、削除をやり直せる。
            { id: "actions", header: "操作", cell: (project) => (
              <div style={{ display: "flex", gap: 12, whiteSpace: "nowrap" }}>
                <Button variant="inline-link" disabled={project.status !== "active"} onClick={() => { setTarget(project); setName(project.name); setError(""); setModal("rename") }}>名前変更</Button>
                <Button variant="inline-link" disabled={project.status === "deleting"} onClick={() => { setTarget(project); setModal("delete") }}>削除</Button>
              </div>
            ) },
          ]}
          header={<Header counter={`(${projects.length})`} actions={<Button variant="primary" onClick={openCreate}>プロジェクトを作成</Button>}>プロジェクト</Header>}
          filter={<TextFilter filteringText={search} filteringPlaceholder="プロジェクトを探す" filteringAriaLabel="検索" onChange={({ detail }) => setSearch(detail.filteringText)} />}
          empty={<Box textAlign="center" color="inherit">{projects.length === 0 ? "プロジェクトがありません。「プロジェクトを作成」から、最初のプロジェクトを作成してください。" : "一致するプロジェクトがありません。"}</Box>}
        />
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
