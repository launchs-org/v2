"use client"

import { createTheme } from "@mui/material/styles"

/**
 * MUI の部品の見た目。Railway のダッシュボードに合わせる(暗い下地、紫の主ボタン、角丸 6px、文字は大文字にしない)。
 * 色の値は lib/theme.ts と同じ。
 */
export const muiTheme = createTheme({
  palette: {
    mode: "dark",
    primary: { main: "#853bce", light: "#b18cff", dark: "#9a55e0" },
    error: { main: "#ff6b7a" },
    warning: { main: "#f5a623" },
    success: { main: "#3ddc97" },
    text: { primary: "#f4f3f8", secondary: "#9d9bb4" },
    divider: "#2d2a42",
    background: { default: "#13111c", paper: "#1a1826" },
  },
  shape: { borderRadius: 6 },
  typography: {
    fontFamily: 'Inter, "Noto Sans JP", system-ui, sans-serif',
    fontSize: 14,
    button: { textTransform: "none", fontWeight: 500 },
  },
  components: {
    // ボタン: 影なし。
    MuiButton: { defaultProps: { disableElevation: true }, styleOverrides: { root: { minHeight: 34 } } },
    // 紙(カード): 影ではなく、薄い線で区切る(MUI の暗いテーマの、白っぽい重ね塗りは消す)。
    MuiPaper: { defaultProps: { elevation: 0 }, styleOverrides: { root: { backgroundImage: "none" } } },
    MuiAppBar: { defaultProps: { elevation: 0, color: "inherit" } },
    MuiTableCell: { styleOverrides: { head: { fontWeight: 500, color: "#9d9bb4", whiteSpace: "nowrap" } } },
  },
})
