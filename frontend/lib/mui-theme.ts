"use client"

import { createTheme } from "@mui/material/styles"

/**
 * MUI(Material Design)の部品の見た目。Google Cloud のコンソールに合わせる
 * (青い主ボタン、角丸 4px、文字は大文字にしない、線は薄い灰色)。色の値は lib/theme.ts と同じ。
 */
export const muiTheme = createTheme({
  palette: {
    primary: { main: "#1a73e8", dark: "#185abc" },
    error: { main: "#d93025" },
    warning: { main: "#e37400" },
    success: { main: "#188038" },
    text: { primary: "#202124", secondary: "#5f6368" },
    divider: "#dadce0",
    background: { default: "#ffffff", paper: "#ffffff" },
  },
  shape: { borderRadius: 4 },
  typography: {
    fontFamily: 'Roboto, "Noto Sans JP", Arial, sans-serif',
    fontSize: 14,
    button: { textTransform: "none", fontWeight: 500, letterSpacing: 0.25 },
  },
  components: {
    // ボタン: 影なし、高さ 36px。
    MuiButton: { defaultProps: { disableElevation: true }, styleOverrides: { root: { minHeight: 36 } } },
    // 紙(カード): 影ではなく、薄い線で区切る。
    MuiPaper: { defaultProps: { elevation: 0 } },
    MuiAppBar: { defaultProps: { elevation: 0, color: "inherit" } },
    MuiTableCell: { styleOverrides: { head: { fontWeight: 500, color: "#5f6368", whiteSpace: "nowrap" } } },
  },
})
