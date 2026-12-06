"use client"

import { docsUrl } from "@/lib/docs"
import { useRef, useState } from "react"
import Script from "next/script"
import useSWR from "swr"
import { publicFetcher } from "@/lib/api"
import type { AuthConfig } from "@/lib/types"
import Alert from "@mui/material/Alert"
import Button from "@mui/material/Button"
import Paper from "@mui/material/Paper"
import Stack from "@mui/material/Stack"
import TextField from "@mui/material/TextField"
import Typography from "@mui/material/Typography"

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
 * ログインとサインアップの画面(Google のサインインのように、中央に 1 枚のカード)。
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

  // 送信できない状態(送信中、確認の設定が無い、確認がまだ)。
  const blocked = loading || challengeUnavailable || (turnstileEnabled && !turnstileToken)
  // 画面の見出し。
  const title = adminOnly ? "Launchs の管理画面" : mode === "login" ? "Launchs にログイン" : "Launchs のアカウントを作成"

  return (
    <div className="app">
      {turnstileEnabled && <Script src="https://challenges.cloudflare.com/turnstile/v0/api.js?render=explicit" strategy="afterInteractive" onLoad={mountTurnstile} />}
      <div className="login-page">
        <div className="login-column">
          <Paper variant="outlined" sx={{ borderRadius: "28px", p: { xs: 3, sm: 5 }, borderColor: "var(--ui-line)" }}>
            <form onSubmit={handleSubmit}>
              <Stack spacing={3}>
                <div>
                  <Typography variant="h5" component="h1" sx={{ fontWeight: 400 }}>{title}</Typography>
                  <Typography variant="body2" color="text.secondary" sx={{ mt: 1 }}>{adminOnly ? "管理者のアカウントでログインしてください。" : "デプロイを、もっと簡単に。"}</Typography>
                </div>
                <TextField label="ユーザー名" value={userName} onChange={(event) => setUserName(event.target.value)} autoComplete="username" placeholder="英数字とハイフン 1〜64文字" required fullWidth slotProps={{ htmlInput: { autoCapitalize: "none" }, inputLabel: { shrink: true } }} />
                <TextField label="パスワード" type="password" value={password} onChange={(event) => setPassword(event.target.value)} autoComplete={mode === "login" ? "current-password" : "new-password"} placeholder="12文字以上" required fullWidth slotProps={{ inputLabel: { shrink: true } }} />
                {mode === "signup" && <TextField label="招待コード" value={invitationCode} onChange={(event) => setInvitationCode(event.target.value)} placeholder="招待制のときに必須" fullWidth slotProps={{ inputLabel: { shrink: true } }} />}
                {turnstileEnabled && <div ref={captchaNode} />}
                {challengeUnavailable && <Alert severity="error">人間であることの確認の設定を取得できません。管理者にご確認ください。</Alert>}
                {error && <Alert severity="error">{error}</Alert>}
                {/* 規約への同意の案内(ログインまたはサインアップした時点で、同意したものとみなす)。管理画面では出さない。 */}
                {!adminOnly && <Typography variant="caption" color="text.secondary" sx={{ lineHeight: 1.7 }}>
                  {mode === "login" ? "ログインすると" : "アカウントを作成すると"}、<a href={termsUrl} target="_blank" rel="noopener noreferrer">利用規約</a>と<a href={privacyUrl} target="_blank" rel="noopener noreferrer">プライバシーポリシー</a>に、同意したものとみなします。
                </Typography>}
                {/* 左に「アカウントを作成」、右に主ボタン(Google のサインインと同じ並び)。 */}
                <Stack direction="row" sx={{ justifyContent: adminOnly ? "flex-end" : "space-between", alignItems: "center" }}>
                  {!adminOnly && <Button type="button" onClick={() => setMode(mode === "login" ? "signup" : "login")}>{mode === "login" ? "アカウントを作成(サインアップ)" : "ログインへ"}</Button>}
                  <Button type="submit" variant="contained" disabled={blocked}>{loading ? "処理しています…" : mode === "login" ? "ログイン" : "アカウントを作成"}</Button>
                </Stack>
              </Stack>
            </form>
          </Paper>
          <Stack spacing={1} sx={{ mt: 3, fontSize: 13 }}>
            {!adminOnly && <a href={docsUrl()} target="_blank" rel="noopener noreferrer">使い方のドキュメント</a>}
            {adminOnly ? <a href="/">← 通常のログインへ</a> : <a href="/admin">管理者の方は、こちらからログイン</a>}
          </Stack>
        </div>
      </div>
    </div>
  )
}
