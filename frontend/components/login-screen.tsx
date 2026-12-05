"use client"

import { docsUrl } from "@/lib/docs"
import { useRef, useState } from "react"
import Script from "next/script"
import useSWR from "swr"
import { publicFetcher } from "@/lib/api"
import type { AuthConfig } from "@/lib/types"
import Alert from "@cloudscape-design/components/alert"
import Button from "@cloudscape-design/components/button"
import Container from "@cloudscape-design/components/container"
import Form from "@cloudscape-design/components/form"
import FormField from "@cloudscape-design/components/form-field"
import Header from "@cloudscape-design/components/header"
import Input from "@cloudscape-design/components/input"
import Link from "@cloudscape-design/components/link"
import SpaceBetween from "@cloudscape-design/components/space-between"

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
 * ログインとサインアップの画面(Cloudscape の部品で、中央に 1 列)。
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
          <SpaceBetween size="l">
            <Header variant="h1" description={adminOnly ? "管理者のアカウントでログインしてください。" : "デプロイを、もっと簡単に。"}>{title}</Header>
            <form onSubmit={handleSubmit}>
              <Container>
                <Form actions={<Button variant="primary" formAction="submit" loading={loading} disabled={blocked}>{mode === "login" ? "ログイン" : "アカウントを作成"}</Button>}>
                  <SpaceBetween size="m">
                    <FormField label="ユーザー名">
                      <Input value={userName} onChange={({ detail }) => setUserName(detail.value)} autoComplete="username" placeholder="英数字とハイフン 1〜64文字" ariaRequired nativeInputAttributes={{ autoCapitalize: "none", required: true }} />
                    </FormField>
                    <FormField label="パスワード">
                      <Input type="password" value={password} onChange={({ detail }) => setPassword(detail.value)} autoComplete={mode === "login" ? "current-password" : "new-password"} placeholder="12文字以上" ariaRequired nativeInputAttributes={{ required: true }} />
                    </FormField>
                    {mode === "signup" && (
                      <FormField label="招待コード">
                        <Input value={invitationCode} onChange={({ detail }) => setInvitationCode(detail.value)} placeholder="招待制のときに必須" />
                      </FormField>
                    )}
                    {turnstileEnabled && <div ref={captchaNode} />}
                    {challengeUnavailable && <Alert type="error">人間であることの確認の設定を取得できません。管理者にご確認ください。</Alert>}
                    {error && <Alert type="error">{error}</Alert>}
                    {/* 規約への同意の案内(ログインまたはサインアップした時点で、同意したものとみなす)。管理画面では出さない。 */}
                    {!adminOnly && <p className="faint" style={{ margin: 0, fontSize: 12.5, lineHeight: 1.7 }}>
                      {mode === "login" ? "ログインすると" : "アカウントを作成すると"}、<a href={termsUrl} target="_blank" rel="noopener noreferrer" style={{ textDecoration: "underline" }}>利用規約</a>と<a href={privacyUrl} target="_blank" rel="noopener noreferrer" style={{ textDecoration: "underline" }}>プライバシーポリシー</a>に、同意したものとみなします。
                    </p>}
                  </SpaceBetween>
                </Form>
              </Container>
            </form>
            {!adminOnly && (
              <Container>
                {mode === "login" ? "はじめてですか? " : "アカウントをお持ちですか? "}
                <Button variant="inline-link" formAction="none" onClick={() => setMode(mode === "login" ? "signup" : "login")}>{mode === "login" ? "アカウントを作成(サインアップ)" : "ログイン"}</Button>
              </Container>
            )}
            <SpaceBetween size="xs">
              {!adminOnly && <Link href={docsUrl()} external externalIconAriaLabel="(新しいタブで開く)">使い方のドキュメント</Link>}
              {adminOnly
                ? <Link href="/">← 通常のログインへ</Link>
                : <Link href="/admin">管理者の方は、こちらからログイン</Link>}
            </SpaceBetween>
          </SpaceBetween>
        </div>
      </div>
    </div>
  )
}
