import type { Metadata, Viewport } from "next"
// Cloudscape(AWS のデザインシステム)の、書体と基本の見た目。
import "@cloudscape-design/global-styles/index.css"
import "./globals.css"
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
  themeColor: "#0F141A",
}

export default function RootLayout({ children }: Readonly<{ children: React.ReactNode }>) {
  // デザイントークンから作った色の変数は、html に置いて、全体で使う。
  return (
    <html lang="ja" style={themeVariables as React.CSSProperties}>
      <head>
        <link rel="preconnect" href="https://fonts.googleapis.com" />
        <link rel="preconnect" href="https://fonts.gstatic.com" crossOrigin="" />
        <link rel="stylesheet" href="https://fonts.googleapis.com/css2?family=Noto+Sans+JP:wght@400;500;700&display=swap" />
      </head>
      <body>{children}</body>
    </html>
  )
}
