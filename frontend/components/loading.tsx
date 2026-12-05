/**
 * 読み込み中の、回る印と言葉。
 *
 * @param props.text 何をしているか。
 */
export function Loading({ text }: { text: string }) {
  return (
    <div className="row mut" role="status" style={{ gap: 8 }}>
      <span className="spinner lg" aria-hidden="true" />
      <span>{text}</span>
    </div>
  )
}
