import type { Metadata, Viewport } from "next"
// MUI の書式(emotion)を、サーバーで描いた画面にも入れる。
import { AppRouterCacheProvider } from "@mui/material-nextjs/v16-appRouter"
import "./globals.css"
import { Providers } from "@/components/providers"
import { themeVariables } from "@/lib/theme"

export const metadata: Metadata = {
  title: "Launchs — Container Platform",
  description: "コンテナ、デプロイ、ストレージ、Ingressを一元管理する Launchs コントロールプレーン。",
  applicationName: "Launchs",
  robots: { index: false, follow: false },
}

export const viewport: Viewport = {
  width: "device-width",
  initialScale: 1,
  themeColor: "#f7f7f5",
}

export default function RootLayout({ children }: Readonly<{ children: React.ReactNode }>) {
  // 色の変数は、html に置いて、全体で使う。
  return (
    <html lang="ja" style={{ ...themeVariables, colorScheme: "light" } as React.CSSProperties}>
      <head>
        <link rel="preconnect" href="https://fonts.googleapis.com" />
        <link rel="preconnect" href="https://fonts.gstatic.com" crossOrigin="" />
        <link rel="stylesheet" href="https://fonts.googleapis.com/css2?family=Noto+Sans+JP:wght@400;500;700&family=Inter:wght@400;500;600;700&family=JetBrains+Mono:wght@400;500&display=swap" />
      </head>
      <body>
        <AppRouterCacheProvider>
          <Providers>{children}</Providers>
        </AppRouterCacheProvider>
      </body>
    </html>
  )
}
