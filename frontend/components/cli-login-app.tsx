"use client"

import { useEffect, useState } from "react"
import { CopyButton } from "@/components/api-token-section"
import { LoginScreen, type LoginInput } from "@/components/login-screen"
import { ForcedPasswordScreen } from "@/components/password-change"
import { ApiError, api, clearSessionTokens, restoreSession, signIn, signOut, signUp } from "@/lib/api"
import type { ApiTokenCreateResponse, User } from "@/lib/types"

/** 今日の日付を、トークンの名前に入れる形(2026/12/08)にする。 */
function todayLabel(): string {
  const now = new Date()
  const pad = (value: number) => String(value).padStart(2, "0")
  return `${now.getFullYear()}/${pad(now.getMonth() + 1)}/${pad(now.getDate())}`
}

/**
 * CLI(launchs login)から開く、ログインの許可のページ(/cli-login)。
 *
 * 流れ: ログインしていなければ、ログインする → 「許可する」を押す → 「全ての操作」のトークン(Pod への接続を含む。無期限)が
 * 発行されて、コピーできる → ターミナルに貼り付ける。
 * トークンは、この画面にだけ出る(どこにも送らない。リンクには、何も含まない)。使わなくなったら、アカウント設定の「API トークン」で失効させる。
 */
export function CliLoginApp() {
  // ログインしているユーザーと、ログインの状態。
  const [user, setUser] = useState<User | null>(null)
  const [authReady, setAuthReady] = useState(false)
  const [authenticating, setAuthenticating] = useState(false)
  const [authError, setAuthError] = useState("")
  // 発行の状態。
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState("")
  const [token, setToken] = useState<string | null>(null)

  // 保存してある refresh token で、ログインの状態を戻してから、画面を出す。
  useEffect(() => {
    let cancelled = false
    void restoreSession().then((restored) => {
      if (cancelled) return
      if (restored) setUser(restored)
      setAuthReady(true)
    })
    return () => { cancelled = true }
  }, [])

  /** ログイン(または、サインアップ)をする。 */
  async function handleSubmit(input: LoginInput) {
    setAuthenticating(true)
    setAuthError("")
    try {
      const nextUser = input.mode === "login"
        ? await signIn(input.userName, input.password, input.turnstileToken)
        : await signUp(input.userName, input.password, input.invitationCode, input.turnstileToken)
      setUser(nextUser)
    } catch (signInError) {
      setAuthError(signInError instanceof ApiError ? signInError.message : "接続に失敗しました。")
    } finally {
      setAuthenticating(false)
    }
  }

  /** 「許可する」: CLI 用のトークンを発行する。 */
  async function allow() {
    setBusy(true)
    setError("")
    try {
      const result = await api.post<ApiTokenCreateResponse>("/api/v1/api-tokens", { name: `CLI ${todayLabel()}`, scope: ["write", "shell"] })
      setToken(result.token)
    } catch (createError) {
      setError(createError instanceof Error ? createError.message : "発行できませんでした")
    } finally {
      setBusy(false)
    }
  }

  /** ログアウトして、別のアカウントでやり直せるようにする。 */
  async function logout() {
    await signOut().catch(() => undefined)
    clearSessionTokens()
    setUser(null)
  }

  if (!authReady) return <div className="app app-loading"><span className="loader" /></div>
  if (!user) return <LoginScreen onSubmit={handleSubmit} loading={authenticating} error={authError} />
  // 一時パスワードのままなら、先にパスワードを変えてもらう。
  if (user.mustChangePassword) return <ForcedPasswordScreen user={user} onChanged={setUser} onLogout={logout} />
  return (
    <div className="app" style={{ display: "grid", placeItems: "center", minHeight: "100vh", padding: 16 }}>
      <div className="card pad col" style={{ gap: 16, maxWidth: 560, width: "100%" }}>
        <h1 className="h2">CLI のログインを許可する</h1>
        {token === null ? (
          <>
            <div className="mut" style={{ fontSize: 13 }}>
              ターミナルの <span className="mono">launchs login</span> に、<b>{user.userName}</b> としてのアクセスを許可します。許可すると、次のトークンが発行されます。
            </div>
            <ul className="mut" style={{ fontSize: 13, margin: 0, paddingLeft: 20 }}>
              <li>権限: 「全ての操作」(作成・更新・削除も含む。トークンの管理を除く)と、「Pod への接続」(手元から DB につなぐなど)</li>
              <li>期限: 無期限(使わなくなったら、アカウント設定の「API トークン」で、失効させます)</li>
            </ul>
            <div className="mut" style={{ fontSize: 12.5 }}>自分で <span className="mono">launchs login</span> を実行したときだけ、許可してください。心当たりがないリンクから開いたときは、許可しないでください。</div>
            {error && <div className="mut" style={{ color: "var(--danger, #c0392b)", fontSize: 13 }}>{error}</div>}
            <div className="row" style={{ gap: 8 }}>
              <button className="btn primary" type="button" disabled={busy} onClick={() => void allow()}>{busy ? "発行しています…" : "許可する"}</button>
              <button className="btn" type="button" disabled={busy} onClick={() => window.close()}>キャンセル</button>
              <span className="grow" />
              <button className="btn sm" type="button" onClick={() => void logout()}>別のアカウントで</button>
            </div>
          </>
        ) : (
          <>
            <div className="mut" style={{ fontSize: 13 }}>許可しました。下のトークンをコピーして、ターミナルの「トークン」の入力に貼り付けてください(画面には表示されません)。<b>このトークンは、この画面でしか見られません。</b></div>
            <div className="col" style={{ gap: 6 }}>
              <div className="row"><b style={{ fontSize: 13 }}>トークン</b><span className="grow" /><CopyButton text={token} /></div>
              <div className="codebox" style={{ wordBreak: "break-all" }}>{token}</div>
            </div>
            <div className="mut" style={{ fontSize: 12.5 }}>貼り付けたら、この画面は閉じて構いません。</div>
          </>
        )}
      </div>
    </div>
  )
}
