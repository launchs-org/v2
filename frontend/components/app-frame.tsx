"use client"

import { useState } from "react"
import AppBar from "@mui/material/AppBar"
import Avatar from "@mui/material/Avatar"
import Divider from "@mui/material/Divider"
import IconButton from "@mui/material/IconButton"
import Menu from "@mui/material/Menu"
import MenuItem from "@mui/material/MenuItem"
import Tab from "@mui/material/Tab"
import Tabs from "@mui/material/Tabs"
import Toolbar from "@mui/material/Toolbar"

/** 上のタブの 1 項目。 */
export type NavEntry = { key: string; label: string; icon?: React.ReactNode; info?: React.ReactNode }

/** タブの 1 まとまり(Railway 風の外枠では、全部を 1 列のタブにする)。 */
export type NavSection = { title?: string; items: NavEntry[] }

type AppFrameProps = {
  /** 上のバーの左に出す名前。 */
  brand: string
  /** 名前を押したとき。 */
  onBrand: () => void
  /** 名前の右に出すもの(プロジェクトの選択など)。 */
  start?: React.ReactNode
  /** 上のバーの右に出すもの(反映待ち、ドキュメント、ユーザーメニューなど)。 */
  end?: React.ReactNode
  /** タブの内容。 */
  sections: NavSection[]
  /** 今の画面の印(sections の key)。 */
  activeKey: string
  /** タブが押されたとき。 */
  onNavigate: (key: string) => void
  /** 本体。 */
  children: React.ReactNode
}

/**
 * ログイン後の外枠(Railway 風)。上は暗いバー(ロゴ、名前、操作)と、その下のタブ。残りは全部、本体。
 *
 * @param props 上のバーとタブの内容、本体。
 */
export function AppFrame({ brand, onBrand, start, end, sections, activeKey, onNavigate, children }: AppFrameProps) {
  // 全てのタブを、1 列にする。
  const entries = sections.flatMap((section) => section.items)
  // 今の画面がタブに無いとき(MUI の警告を避ける)は、何も選ばない。
  const value = entries.some((entry) => entry.key === activeKey) ? activeKey : false
  return (
    <div className="app">
      <div className="shell">
        <div className="shell-top">
          <AppBar position="static" sx={{ bgcolor: "var(--ui-bg)", color: "var(--ui-text)", backgroundImage: "none" }}>
            <Toolbar sx={{ minHeight: 56, gap: 1, px: { xs: 1.5, sm: 2.5 } }}>
              {/* 印(紫の四角)と名前。 */}
              <button type="button" onClick={onBrand} aria-label={`${brand} の最初の画面へ`} style={{ display: "inline-flex", alignItems: "center", gap: 10, background: "none", border: 0, cursor: "pointer", font: "600 16px/1 var(--ui-font)", color: "var(--ui-text)", padding: "8px 4px" }}>
                <span aria-hidden="true" style={{ width: 22, height: 22, borderRadius: 6, background: "linear-gradient(135deg, #9a55e0, #853bce 55%, #5b2a96)", display: "inline-block" }} />
                {brand}
              </button>
              {start}
              <div style={{ flex: 1 }} />
              {end}
            </Toolbar>
            {/* 画面の切り替え(Railway のプロジェクトの、Architecture / Observability / Logs / Settings と同じ位置)。 */}
            <Tabs value={value} onChange={(_event, next) => onNavigate(String(next))} variant="scrollable" scrollButtons="auto" allowScrollButtonsMobile aria-label="画面" sx={{ minHeight: 44, px: { xs: 0.5, sm: 1.5 }, borderBottom: "1px solid var(--ui-line)", "& .MuiTabs-indicator": { height: 2, bgcolor: "var(--ui-accent)" } }}>
              {entries.map((entry) => (
                <Tab key={entry.key} value={entry.key} disableRipple sx={{ minHeight: 44, minWidth: 0, px: 1.75, color: "var(--ui-text-mut)", fontSize: 14, "&.Mui-selected": { color: "var(--ui-text)" } }} label={<span style={{ display: "inline-flex", alignItems: "center", gap: 8 }}>{entry.icon}{entry.label}{entry.info}</span>} />
              ))}
            </Tabs>
          </AppBar>
        </div>
        <div className="mainarea">{children}</div>
      </div>
    </div>
  )
}

/**
 * ユーザーのメニュー(丸いアイコンを押すと開く)。
 *
 * @param props.userName ユーザー名(アイコンの頭文字と、メニューの先頭に出す)。
 * @param props.items メニューの項目(押したときの動き)。
 */
export function AccountMenu({ userName, items }: { userName: string; items: { label: string; onClick: () => void }[] }) {
  // メニューを開いている位置(閉じているときは null)。
  const [anchor, setAnchor] = useState<HTMLElement | null>(null)
  return (
    <>
      <IconButton aria-label="ユーザーメニュー" aria-haspopup="menu" onClick={(event) => setAnchor(event.currentTarget)}>
        <Avatar sx={{ width: 30, height: 30, fontSize: 13, fontWeight: 600, background: "linear-gradient(135deg, #9a55e0, #5b2a96)", color: "#fff" }}>{userName.slice(0, 1).toUpperCase()}</Avatar>
      </IconButton>
      <Menu anchorEl={anchor} open={anchor !== null} onClose={() => setAnchor(null)} slotProps={{ paper: { sx: { minWidth: 220, border: "1px solid var(--ui-line)" } } }}>
        <MenuItem disabled sx={{ opacity: "1 !important", fontWeight: 500 }}>{userName}</MenuItem>
        <Divider />
        {items.map((item) => <MenuItem key={item.label} onClick={() => { setAnchor(null); item.onClick() }}>{item.label}</MenuItem>)}
      </Menu>
    </>
  )
}
