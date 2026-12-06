// GitHub のリポジトリからアプリを作る機能の、型と定数。

/** GitHub の接続の状態(GET /api/v1/github)。 */
export type GitHubStatus = { available: boolean; connected: boolean; login: string; baseDomain: string; permissionsUrl: string }

/** サーバーの控えの状態。loading の間は、GitHub から読んでいる途中。 */
export type GitHubCacheState = { loading: boolean; fetchedAt: string | null; error: string }

/** public リポジトリの一覧(GET /api/v1/github/repositories)。 */
export type GitHubRepositories = GitHubCacheState & { repositories: { fullName: string }[] }

/** 読み込み中の控えを、読み直す間隔(ミリ秒)。 */
export const CACHE_POLL_MS = 1500

/** リポジトリの構成(GET /api/v1/github/source)。ports は、Dockerfile ごとの EXPOSE のポート。 */
export type GitHubSource = GitHubCacheState & {
  image: string
  folders: { path: string; kinds: string[] }[]
  dockerfiles: string[]
  ports: Record<string, number>
  /** 中身を読んだブランチ。 */
  branch: string
  defaultBranch: string
  /** 選べるブランチ。 */
  branches: string[]
}

/** GitHub から作ったアプリ(GET /api/v1/github/apps)。 */
export type GitHubApp = {
  appId: string
  projectId: string
  repository: string
  branch: string
  status: "building" | "deploying" | "live" | "failed"
  failedStage: "" | "build" | "deploy"
  message: string
  autoUpdate: boolean
  buildStatus: "" | "running" | "success" | "failure"
  buildUrl: string
  steps: { name: string; status: string; conclusion: string }[]
  deployId: string
  ingressId: string
  url: string
  commit: string
  spec: string
  port: number
  createdAt: string
}

/** アプリの一覧の応答。 */
export type GitHubAppList = { apps: GitHubApp[] }

/** ビルドの工程の名前を、画面の言葉にする(これ以外の工程は、出さない)。 */
export const BUILD_STEP_LABEL: Record<string, string> = { checkout: "コードを取得する", login: "公開先にログインする", build: "ビルドする", push: "公開する" }

/** アプリの状態の、短い言葉と、印の色。 */
export function appBadge(app: GitHubApp): { label: string; tone: string } {
  if (app.status === "building") return { label: "ビルド中", tone: "b-info live" }
  if (app.status === "deploying") return { label: "起動中", tone: "b-info live" }
  if (app.status === "failed") return { label: app.failedStage === "build" ? "ビルド失敗" : "起動失敗", tone: "b-bad" }
  if (app.autoUpdate && app.buildStatus === "running") return { label: "新しい版をビルド中", tone: "b-info live" }
  return { label: "公開中", tone: "b-ok" }
}

/** 一緒に作れるデータベース。key は、アプリに渡る環境変数。 */
export const DATABASE_CHOICES = [
  { value: "", label: "なし", key: "", storageMB: 0 },
  { value: "postgres", label: "PostgreSQL", key: "DATABASE_URL", storageMB: 1024 },
  { value: "mariadb", label: "MariaDB", key: "DATABASE_URL", storageMB: 1024 },
  { value: "redis", label: "Redis", key: "REDIS_URL", storageMB: 512 },
]

/** GitHub の許可の画面から戻ったあと、ウィザードを開き直すための目印(sessionStorage)。 */
const RESUME_KEY = "launchs.githubWizardProject"

/**
 * 許可の画面に移る前に、作る先のプロジェクトを覚える。
 *
 * @param projectId プロジェクトの ID。
 */
export function rememberWizard(projectId: string) {
  try { window.sessionStorage.setItem(RESUME_KEY, projectId) } catch { /* 覚えられなくても、手で開き直せる */ }
}

/**
 * 覚えたプロジェクトを返す。
 *
 * @returns プロジェクトの ID。無ければ空。
 */
export function rememberedWizard(): string {
  try { return window.sessionStorage.getItem(RESUME_KEY) ?? "" } catch { return "" }
}

/** 覚えた内容を消す。 */
export function forgetWizard() {
  try { window.sessionStorage.removeItem(RESUME_KEY) } catch { /* 消せなくても、害はない */ }
}

/**
 * エラーを、知らせる言葉にする。
 *
 * @param error 捕まえた値。
 * @param fallback エラーでないときの言葉。
 * @returns 言葉。
 */
export function messageOf(error: unknown, fallback: string): string {
  return error instanceof Error ? error.message : fallback
}
