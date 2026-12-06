// 画面の色と角丸を、Railway のダッシュボード(暗い紫がかった背景、紫のアクセント)に合わせて決める。
// globals.css と各部品は、ここで定義する --ui-* の変数だけを参照する(MUI の部品の色は lib/mui-theme.ts)。

/** html 要素の style に渡して、アプリ全体で使う CSS の変数。 */
export const themeVariables: Record<string, string> = {
  // 文字の色。
  "--ui-text": "#f4f3f8",
  "--ui-text-mut": "#9d9bb4",
  "--ui-accent": "#b18cff",
  "--ui-link-hover": "#cdb5ff",
  "--ui-ok": "#3ddc97",
  "--ui-warn": "#f5a623",
  "--ui-bad": "#ff6b7a",
  "--ui-on-emphasis": "#ffffff",
  // 背景の色(bg は画面の下地、bg-muted はカードやパネルの面)。
  "--ui-bg": "#13111c",
  "--ui-bg-muted": "#1a1826",
  "--ui-bg-hover": "#242136",
  "--ui-bg-selected": "#2a1f45",
  "--ui-bg-neutral": "#2d2a42",
  "--ui-bg-dark": "#0b0a12",
  "--ui-bg-ok": "#12281f",
  "--ui-bg-info": "#231b3d",
  "--ui-bg-warn": "#2e2410",
  "--ui-bg-bad": "#33161c",
  // 線の色。
  "--ui-line": "#2d2a42",
  "--ui-line-soft": "#24213a",
  "--ui-line-input": "#3d3a56",
  "--ui-line-accent": "#9b6bff",
  "--ui-line-ok": "#1f5a3f",
  "--ui-line-warn": "#6b4b12",
  "--ui-line-bad": "#6e2a35",
  // ボタン。
  "--ui-primary": "#853bce",
  "--ui-primary-hover": "#9a55e0",
  "--ui-button-bg": "#1f1c2e",
  "--ui-button-hover": "#2a2740",
  "--ui-button-line": "#3d3a56",
  "--ui-button-text": "#f4f3f8",
  // 角丸と書体。
  "--ui-radius-button": "6px",
  "--ui-radius-container": "12px",
  "--ui-radius-input": "6px",
  "--ui-font": 'Inter, "Noto Sans JP", system-ui, sans-serif',
  "--ui-font-code": '"JetBrains Mono", Menlo, Consolas, monospace',
}
