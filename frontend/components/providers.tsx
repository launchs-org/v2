"use client"

import { ThemeProvider } from "@mui/material/styles"
import { muiTheme } from "@/lib/mui-theme"

/**
 * アプリ全体に、MUI(Material Design)の見た目を渡す(クライアント側の部品)。
 *
 * @param props.children 画面の中身。
 */
export function Providers({ children }: { children: React.ReactNode }) {
  // テーマを渡す。
  return <ThemeProvider theme={muiTheme}>{children}</ThemeProvider>
}
