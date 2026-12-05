import type { Metadata, Viewport } from "next"
// Primer(GitHub のデザインシステム)の色、角丸、影の定義。
import "@primer/primitives/dist/css/functional/themes/light.css"
import "@primer/primitives/dist/css/functional/size/border.css"
import "@primer/primitives/dist/css/functional/size/radius.css"
import "@primer/primitives/dist/css/functional/size/size.css"
import "./globals.css"

export const metadata: Metadata = {
  title: "Launchs — Container Platform",
  description: "コンテナ、デプロイ、ストレージ、Ingressを一元管理する Launchs コントロールプレーン。",
  applicationName: "Launchs",
  robots: { index: false, follow: false },
}

export const viewport: Viewport = {
  width: "device-width",
  initialScale: 1,
  themeColor: "#F6F8FA",
}

export default function RootLayout({ children }: Readonly<{ children: React.ReactNode }>) {
  return (
    <html lang="ja" data-color-mode="light" data-light-theme="light">
      <head>
        <link rel="preconnect" href="https://fonts.googleapis.com" />
        <link rel="preconnect" href="https://fonts.gstatic.com" crossOrigin="" />
        <link rel="stylesheet" href="https://fonts.googleapis.com/css2?family=Noto+Sans+JP:wght@400;500;700&display=swap" />
      </head>
      <body>{children}</body>
    </html>
  )
}
