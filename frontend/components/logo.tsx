/**
 * Launchs のロゴ(丸の中に A)。上のバーとサインインの画面で、同じ形を使う。
 *
 * @param props.size 大きさ(px)。
 */
export function Logo({ size = 32 }: { size?: number }) {
  return (
    <svg viewBox="0 0 32 32" width={size} height={size} aria-hidden="true">
      <circle cx="16" cy="16" r="16" fill="var(--fgColor-default)" />
      <path d="M9.5 22l6.5-13 6.5 13M12.8 17.5h6.4" stroke="var(--bgColor-default)" strokeWidth="2.4" fill="none" strokeLinecap="round" strokeLinejoin="round" />
    </svg>
  )
}
