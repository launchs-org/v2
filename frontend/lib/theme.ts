// 画面の色と角丸を、Cloudscape(AWS のデザインシステム)のデザイントークンから作る。
// globals.css と各部品は、ここで定義する --cs-* の変数だけを参照する。
import * as tokens from "@cloudscape-design/design-tokens"

/** html 要素の style に渡して、アプリ全体で使う CSS の変数。 */
export const themeVariables: Record<string, string> = {
  // 文字の色。
  "--cs-text": tokens.colorTextBodyDefault,
  "--cs-text-mut": tokens.colorTextBodySecondary,
  "--cs-accent": tokens.colorTextAccent,
  "--cs-link-hover": tokens.colorTextLinkHover,
  "--cs-ok": tokens.colorTextStatusSuccess,
  "--cs-warn": tokens.colorTextStatusWarning,
  "--cs-bad": tokens.colorTextStatusError,
  "--cs-on-emphasis": tokens.colorTextButtonPrimaryDefault,
  // 背景の色。
  "--cs-bg": tokens.colorBackgroundContainerContent,
  "--cs-bg-muted": tokens.colorBackgroundDropdownItemHover,
  "--cs-bg-hover": tokens.colorBackgroundDropdownItemHover,
  "--cs-bg-selected": tokens.colorBackgroundItemSelected,
  "--cs-bg-neutral": tokens.colorBackgroundInputDisabled,
  "--cs-bg-dark": tokens.colorBackgroundHomeHeader,
  "--cs-bg-ok": tokens.colorBackgroundStatusSuccess,
  "--cs-bg-info": tokens.colorBackgroundStatusInfo,
  "--cs-bg-warn": tokens.colorBackgroundStatusWarning,
  "--cs-bg-bad": tokens.colorBackgroundStatusError,
  // 線の色。
  "--cs-line": tokens.colorBorderDividerDefault,
  "--cs-line-soft": `color-mix(in srgb, ${tokens.colorBorderDividerDefault} 55%, transparent)`,
  "--cs-line-input": tokens.colorBorderInputDefault,
  "--cs-line-accent": tokens.colorBorderItemSelected,
  "--cs-line-ok": tokens.colorBorderStatusSuccess,
  "--cs-line-warn": tokens.colorBorderStatusWarning,
  "--cs-line-bad": tokens.colorBorderStatusError,
  // ボタン。
  "--cs-primary": tokens.colorBackgroundButtonPrimaryDefault,
  "--cs-primary-hover": tokens.colorBackgroundButtonPrimaryHover,
  "--cs-button-bg": tokens.colorBackgroundButtonNormalDefault,
  "--cs-button-hover": tokens.colorBackgroundButtonNormalHover,
  "--cs-button-line": tokens.colorBorderButtonNormalDefault,
  "--cs-button-text": tokens.colorTextButtonNormalDefault,
  // 角丸と書体。
  "--cs-radius-button": tokens.borderRadiusButton,
  "--cs-radius-container": tokens.borderRadiusContainer,
  "--cs-radius-input": tokens.borderRadiusInput,
  "--cs-font": tokens.fontFamilyBase,
  "--cs-font-code": tokens.fontFamilyMonospace,
}
