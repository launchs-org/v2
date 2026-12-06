"use client"

import { createTheme } from "@mui/material/styles"

/**
 * MUI の部品の見た目。独自の見た目に合わせる(明るい下地、墨色の主ボタン、角丸 8px、文字は大文字にしない)。
 * 色の値は lib/theme.ts と同じ。
 */
export const muiTheme = createTheme({
  palette: {
    mode: "light",
    primary: { main: "#1c1d24", light: "#2563eb", dark: "#34364a" },
    error: { main: "#c2362b" },
    warning: { main: "#b45309" },
    success: { main: "#15803d" },
    text: { primary: "#1c1d24", secondary: "#6b6f7b" },
    divider: "#e4e4df",
    background: { default: "#f7f7f5", paper: "#ffffff" },
  },
  shape: { borderRadius: 8 },
  typography: {
    fontFamily: 'Inter, "Noto Sans JP", system-ui, sans-serif',
    fontSize: 14,
    button: { textTransform: "none", fontWeight: 500 },
  },
  components: {
    // ボタン: 影なし。
    MuiButton: { defaultProps: { disableElevation: true }, styleOverrides: { root: { minHeight: 34 } } },
    // 紙(カード): 影ではなく、薄い線で区切る。
    MuiPaper: { defaultProps: { elevation: 0 }, styleOverrides: { root: { backgroundImage: "none" } } },
    MuiAppBar: { defaultProps: { elevation: 0, color: "inherit" } },
    MuiTableCell: { styleOverrides: { head: { fontWeight: 500, color: "#6b6f7b", whiteSpace: "nowrap" } } },
  },
})
