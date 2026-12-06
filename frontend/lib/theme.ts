// 画面の色と角丸を、独自の見た目(明るい生成りの下地、白いカード、墨色の主ボタン、青のアクセント)に合わせて決める。
// globals.css と各部品は、ここで定義する --ui-* の変数だけを参照する(MUI の部品の色は lib/mui-theme.ts)。

/** html 要素の style に渡して、アプリ全体で使う CSS の変数。 */
export const themeVariables: Record<string, string> = {
  // 文字の色。
  "--ui-text": "#1c1d24",
  "--ui-text-mut": "#6b6f7b",
  "--ui-accent": "#2563eb",
  "--ui-link-hover": "#1d4ed8",
  "--ui-ok": "#15803d",
  "--ui-warn": "#b45309",
  "--ui-bad": "#c2362b",
  "--ui-on-emphasis": "#ffffff",
  // 背景の色(bg は画面の下地、bg-muted はカードやパネルの面)。
  "--ui-bg": "#f7f7f5",
  "--ui-bg-muted": "#ffffff",
  "--ui-bg-hover": "#efefeb",
  "--ui-bg-selected": "#e8efff",
  "--ui-bg-neutral": "#ececE8",
  "--ui-bg-dark": "#1c1d24",
  "--ui-bg-ok": "#e6f4ea",
  "--ui-bg-info": "#e8efff",
  "--ui-bg-warn": "#fdf1dc",
  "--ui-bg-bad": "#fbe9e7",
  // 線の色。
  "--ui-line": "#e4e4df",
  "--ui-line-soft": "#eeeeea",
  "--ui-line-input": "#cfcfc8",
  "--ui-line-accent": "#2563eb",
  "--ui-line-ok": "#a7d7b5",
  "--ui-line-warn": "#ecc98c",
  "--ui-line-bad": "#f0b4ad",
  // ボタン。
  "--ui-primary": "#1c1d24",
  "--ui-primary-hover": "#34364a",
  "--ui-button-bg": "#ffffff",
  "--ui-button-hover": "#f3f3ef",
  "--ui-button-line": "#d6d6cf",
  "--ui-button-text": "#1c1d24",
  // 角丸と書体。
  "--ui-radius-button": "8px",
  "--ui-radius-container": "14px",
  "--ui-radius-input": "8px",
  "--ui-font": 'Inter, "Noto Sans JP", system-ui, sans-serif',
  "--ui-font-code": '"JetBrains Mono", Menlo, Consolas, monospace',
}
