"use client"

import { useState } from "react"
import AppBar from "@mui/material/AppBar"
import Avatar from "@mui/material/Avatar"
import Divider from "@mui/material/Divider"
import IconButton from "@mui/material/IconButton"
import List from "@mui/material/List"
import ListItemButton from "@mui/material/ListItemButton"
import ListItemIcon from "@mui/material/ListItemIcon"
import ListItemText from "@mui/material/ListItemText"
import ListSubheader from "@mui/material/ListSubheader"
import Menu from "@mui/material/Menu"
import MenuItem from "@mui/material/MenuItem"
import Toolbar from "@mui/material/Toolbar"
import MenuIcon from "@mui/icons-material/Menu"

/** 左のナビゲーションの 1 項目。 */
export type NavEntry = { key: string; label: string; icon: React.ReactNode; info?: React.ReactNode }

/** 左のナビゲーションの 1 まとまり(見出しつき。見出しが無ければ、線で区切る)。 */
export type NavSection = { title?: string; items: NavEntry[] }

type AppFrameProps = {
  /** 上のバーの左に出す名前。 */
  brand: string
  /** 名前を押したとき。 */
  onBrand: () => void
  /** 名前の右に出すもの(プロジェクトの選択など)。 */
  start?: React.ReactNode
  /** 上のバーの右に出すもの(ドキュメント、ユーザーメニューなど)。 */
  end?: React.ReactNode
  /** 左のナビゲーションの内容。 */
  sections: NavSection[]
  /** 今の画面の印(sections の key)。 */
  activeKey: string
  /** ナビゲーションの項目が押されたとき。 */
  onNavigate: (key: string) => void
  /** ナビゲーションが開いているか。 */
  navOpen: boolean
  /** ナビゲーションの開閉の切り替え。 */
  onToggleNav: () => void
  /** 本体。 */
  children: React.ReactNode
}

/**
 * ログイン後の外枠(Google Cloud のコンソール風)。上は白いバー(≡、名前、操作)、左はナビゲーション、残りは本体。
 *
 * @param props 上のバーと左のナビゲーションの内容、本体。
 */
export function AppFrame({ brand, onBrand, start, end, sections, activeKey, onNavigate, navOpen, onToggleNav, children }: AppFrameProps) {
  return (
    <div className="app">
      <div className="shell">
        <div className="shell-top">
          <AppBar position="static" sx={{ borderBottom: "1px solid var(--ui-line)", bgcolor: "var(--ui-bg)", color: "var(--ui-text)" }}>
            <Toolbar sx={{ minHeight: 56, gap: 1, px: { xs: 1, sm: 2 } }}>
              <IconButton edge="start" aria-label="ナビゲーションを開閉" aria-expanded={navOpen} onClick={onToggleNav}><MenuIcon /></IconButton>
              <button type="button" onClick={onBrand} style={{ background: "none", border: 0, cursor: "pointer", font: "500 20px/1 var(--ui-font)", color: "var(--ui-text-mut)", padding: "8px 4px" }}>{brand}</button>
              {start}
              <div style={{ flex: 1 }} />
              {end}
            </Toolbar>
          </AppBar>
        </div>
        <div className="workarea">
          {navOpen && (
            <nav className="sidenav" aria-label="メニュー">
              {sections.map((section, index) => (
                <List key={section.title ?? index} dense disablePadding subheader={section.title ? <ListSubheader disableSticky sx={{ lineHeight: "32px", fontSize: 12, fontWeight: 500, letterSpacing: 0.5, color: "var(--ui-text-mut)" }}>{section.title}</ListSubheader> : undefined}>
                  {index > 0 && !section.title && <Divider sx={{ my: 1 }} />}
                  {section.items.map((entry) => (
                    <ListItemButton
                      key={entry.key}
                      selected={entry.key === activeKey}
                      onClick={() => onNavigate(entry.key)}
                      sx={{ minHeight: 40, mr: 1, borderRadius: "0 20px 20px 0", pl: 3, color: "var(--ui-text)", "&.Mui-selected": { bgcolor: "var(--ui-bg-selected)", color: "#1967d2" }, "&.Mui-selected:hover": { bgcolor: "var(--ui-bg-selected)" } }}
                    >
                      {entry.icon && <ListItemIcon sx={{ minWidth: 36, color: "inherit" }}>{entry.icon}</ListItemIcon>}
                      <ListItemText primary={entry.label} slotProps={{ primary: { sx: { fontSize: 14, fontWeight: entry.key === activeKey ? 500 : 400 } } }} />
                      {entry.info}
                    </ListItemButton>
                  ))}
                </List>
              ))}
            </nav>
          )}
          <div className="mainarea">{children}</div>
        </div>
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
        <Avatar sx={{ width: 32, height: 32, fontSize: 14, bgcolor: "#1a73e8" }}>{userName.slice(0, 1).toUpperCase()}</Avatar>
      </IconButton>
      <Menu anchorEl={anchor} open={anchor !== null} onClose={() => setAnchor(null)} slotProps={{ paper: { sx: { minWidth: 220, border: "1px solid var(--ui-line)" } } }}>
        <MenuItem disabled sx={{ opacity: "1 !important", fontWeight: 500 }}>{userName}</MenuItem>
        <Divider />
        {items.map((item) => <MenuItem key={item.label} onClick={() => { setAnchor(null); item.onClick() }}>{item.label}</MenuItem>)}
      </Menu>
    </>
  )
}
