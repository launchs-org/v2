// 画面の色と角丸を、Google Cloud のコンソール(Material Design)に合わせて決める。
// globals.css と各部品は、ここで定義する --ui-* の変数だけを参照する(MUI の部品の色は lib/mui-theme.ts)。

/** html 要素の style に渡して、アプリ全体で使う CSS の変数。 */
export const themeVariables: Record<string, string> = {
  // 文字の色。
  "--ui-text": "#202124",
  "--ui-text-mut": "#5f6368",
  "--ui-accent": "#1a73e8",
  "--ui-link-hover": "#174ea6",
  "--ui-ok": "#188038",
  "--ui-warn": "#b06000",
  "--ui-bad": "#d93025",
  "--ui-on-emphasis": "#ffffff",
  // 背景の色。
  "--ui-bg": "#ffffff",
  "--ui-bg-muted": "#f8f9fa",
  "--ui-bg-hover": "#f1f3f4",
  "--ui-bg-selected": "#e8f0fe",
  "--ui-bg-neutral": "#e8eaed",
  "--ui-bg-dark": "#202124",
  "--ui-bg-ok": "#e6f4ea",
  "--ui-bg-info": "#e8f0fe",
  "--ui-bg-warn": "#fef7e0",
  "--ui-bg-bad": "#fce8e6",
  // 線の色。
  "--ui-line": "#dadce0",
  "--ui-line-soft": "#e8eaed",
  "--ui-line-input": "#80868b",
  "--ui-line-accent": "#1a73e8",
  "--ui-line-ok": "#81c995",
  "--ui-line-warn": "#fdd663",
  "--ui-line-bad": "#f28b82",
  // ボタン。
  "--ui-primary": "#1a73e8",
  "--ui-primary-hover": "#185abc",
  "--ui-button-bg": "#ffffff",
  "--ui-button-hover": "#f6fafe",
  "--ui-button-line": "#dadce0",
  "--ui-button-text": "#1a73e8",
  // 角丸と書体。
  "--ui-radius-button": "4px",
  "--ui-radius-container": "8px",
  "--ui-radius-input": "4px",
  "--ui-font": 'Roboto, "Noto Sans JP", Arial, sans-serif',
  "--ui-font-code": '"Roboto Mono", Menlo, Consolas, monospace',
}
