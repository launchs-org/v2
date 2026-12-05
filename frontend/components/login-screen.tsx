"use client"

import { docsUrl } from "@/lib/docs"
import { useRef, useState } from "react"
import Script from "next/script"
import useSWR from "swr"
import { publicFetcher } from "@/lib/api"
import type { AuthConfig } from "@/lib/types"
import { Logo } from "@/components/logo"

declare global {
  interface Window {
    turnstile?: {
      render: (container: HTMLElement, options: { sitekey: string; callback: (token: string) => void; "expired-callback"?: () => void }) => string
      reset: (widgetId?: string) => void
    }
  }
}

/** 利用規約とプライバシーポリシーの URL(GitHub Pages)。 */
const termsUrl = "https://launchs-org.github.io/docs/v2/terms.html"
const privacyUrl = "https://launchs-org.github.io/docs/v2/privacy.html"

/** ログインとサインアップの、入力。 */
export type LoginInput = { mode: "login" | "signup"; userName: string; password: string; invitationCode?: string; turnstileToken?: string }

type LoginScreenProps = {
  onSubmit: (input: LoginInput) => Promise<void>
  loading: boolean
  error: string
  /** true なら、サインアップを出さない(管理画面のログイン用)。 */
  adminOnly?: boolean
}

/**
 * ログインとサインアップの画面(GitHub のサインインのように、中央に 1 列)。
 * 人間であることの確認(Turnstile)が有効なときは、ウィジェットを出す。
 *
 * @param props.onSubmit 送信されたとき(ログインかサインアップかを含む)。
 * @param props.loading 送信中か。
 * @param props.error 直前の失敗のメッセージ。
 */
export function LoginScreen({ onSubmit, loading, error, adminOnly = false }: LoginScreenProps) {
  const { data: authConfig } = useSWR<AuthConfig>("/auth/config", publicFetcher, { refreshInterval: 60_000, revalidateOnFocus: false })
  const [mode, setMode] = useState<"login" | "signup">("login")
  const [userName, setUserName] = useState("")
  const [password, setPassword] = useState("")
  const [invitationCode, setInvitationCode] = useState("")
  const [turnstileToken, setTurnstileToken] = useState("")
  const captchaNode = useRef<HTMLDivElement>(null)
  const captchaId = useRef<string | undefined>(undefined)
  const turnstileRequired = Boolean(authConfig?.turnstile?.enabled)
  const siteKey = authConfig?.turnstile?.siteKey
  const turnstileEnabled = Boolean(turnstileRequired && siteKey)
  const challengeUnavailable = turnstileRequired && !siteKey

  /** Turnstile のウィジェットを、1度だけ、描く。 */
  function mountTurnstile() {
    if (!siteKey || !captchaNode.current || !window.turnstile || captchaId.current) return
    captchaId.current = window.turnstile.render(captchaNode.current, { sitekey: siteKey, callback: setTurnstileToken, "expired-callback": () => setTurnstileToken("") })
  }

  /**
   * フォームが送信されたとき: 送ってから、Turnstile を取り直す(トークンは、1回しか使えない)。
   *
   * @param event フォームの送信イベント。
   */
  async function handleSubmit(event: React.FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (turnstileEnabled && !turnstileToken) return
    await onSubmit({ mode, userName: userName.trim(), password, invitationCode: invitationCode.trim() || undefined, turnstileToken: turnstileToken || undefined })
    if (turnstileEnabled) {
      setTurnstileToken("")
      if (captchaId.current) window.turnstile?.reset(captchaId.current)
    }
  }

  return (
    <div className="app">
      {turnstileEnabled && <Script src="https://challenges.cloudflare.com/turnstile/v0/api.js?render=explicit" strategy="afterInteractive" onLoad={mountTurnstile} />}
      <div className="login">
        <div className="login-head">
          <Logo size={48} />
          <h1>{adminOnly ? "Launchs の管理画面" : mode === "login" ? "Launchs にログイン" : "Launchs のアカウントを作成"}</h1>
          <div className="faint" style={{ fontSize: 13 }}>{adminOnly ? "管理者のアカウントでログインしてください。" : "デプロイを、もっと簡単に。"}</div>
        </div>
        <form className="login-box" onSubmit={handleSubmit}>
            <label className="lbl">ユーザー名<input className="inp" type="text" autoComplete="username" autoCapitalize="none" value={userName} onChange={(event) => setUserName(event.target.value)} placeholder="英数字とハイフン 1〜64文字" required /></label>
            <label className="lbl">パスワード<input className="inp" type="password" autoComplete={mode === "login" ? "current-password" : "new-password"} value={password} onChange={(event) => setPassword(event.target.value)} placeholder="12文字以上" required /></label>
            {mode === "signup" && <label className="lbl">招待コード<input className="inp mono" type="text" value={invitationCode} onChange={(event) => setInvitationCode(event.target.value)} placeholder="招待制のときに必須" /></label>}
            {turnstileEnabled && <div ref={captchaNode} />}
            {challengeUnavailable && <div className="badge b-bad" role="alert" style={{ whiteSpace: "normal", borderRadius: 6, padding: "8px 12px" }}>人間であることの確認の設定を取得できません。管理者にご確認ください。</div>}
            {error && <div className="badge b-bad" role="alert" style={{ whiteSpace: "normal", borderRadius: 6, padding: "8px 12px" }}>{error}</div>}
            {/* 規約への同意の案内(ログインまたはサインアップした時点で、同意したものとみなす)。管理画面では出さない。 */}
            {!adminOnly && <p className="faint" style={{ margin: 0, fontSize: 12.5, lineHeight: 1.7 }}>
              {mode === "login" ? "ログインすると" : "アカウントを作成すると"}、<a href={termsUrl} target="_blank" rel="noopener noreferrer" style={{ textDecoration: "underline" }}>利用規約</a>と<a href={privacyUrl} target="_blank" rel="noopener noreferrer" style={{ textDecoration: "underline" }}>プライバシーポリシー</a>に、同意したものとみなします。
            </p>}
            <button className="btn primary" type="submit" disabled={loading || challengeUnavailable || (turnstileEnabled && !turnstileToken)}>
              {loading ? "処理しています…" : mode === "login" ? "ログイン" : "アカウントを作成"}
            </button>
        </form>
        {!adminOnly && (
          <div className="login-alt">
            {mode === "login" ? "はじめてですか? " : "アカウントをお持ちですか? "}
            <button className="lnk" type="button" onClick={() => setMode(mode === "login" ? "signup" : "login")}>{mode === "login" ? "アカウントを作成(サインアップ)" : "ログイン"}</button>
          </div>
        )}
        <div className="login-foot">
          {!adminOnly && <a href={docsUrl()} target="_blank" rel="noopener noreferrer">使い方のドキュメント</a>}
          {adminOnly
            ? <a href="/">← 通常のログインへ</a>
            : <a href="/admin">管理者の方は、こちらからログイン</a>}
        </div>
      </div>
    </div>
  )
}
