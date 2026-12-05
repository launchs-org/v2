"use client"

import { EnvImport } from "@/components/env-import"

/** EnvEditor の引数。 */
type EnvEditorProps = {
  /** いまの入力の欄(キー、値)。 */
  rows: [string, string][]
  /** 入力の欄が変わったとき。 */
  onChange: (rows: [string, string][]) => void
  /** true なら、操作できない(反映中など)。 */
  disabled?: boolean
  /** .env を読み込んだあとの、次にすることの案内(省略すると、「保存」を促す)。 */
  importHint?: string
  /** 見出し。 */
  title?: string
}

/**
 * 環境変数の入力欄。.env のドロップ・選択・貼り付けと、キーと値の行の編集。
 *
 * デプロイの「起動設定」と、GitHub のウィザードで、同じものを使う。
 *
 * @param props 入力の欄と、変更の通知。
 */
export function EnvEditor({ rows, onChange, disabled = false, importHint, title = "環境変数" }: EnvEditorProps) {
  return (
    <div style={{ display: "flex", flexDirection: "column", gap: 14 }}>
      <div className="row"><h2 className="h2 grow">{title}</h2><button className="btn sm" type="button" onClick={() => onChange([...rows, ["", ""]])} disabled={disabled}>+ 追加</button></div>
      {/* .env ファイルの、ドロップ・選択・貼り付け(読み込むと、下の欄が下書きとして変わる) */}
      <EnvImport rows={rows} onChange={onChange} disabled={disabled} savedHint={importHint} />
      <div style={{ display: "flex", flexDirection: "column", gap: 8 }}>
        {rows.map(([key, value], index) => (
          <div key={index} className="row" style={{ flexWrap: "nowrap", gap: 8 }}>
            {/* キーの欄: その行のキーだけを差し替える。 */}
            <input className="inp mono" style={{ flex: "1 1 30%", minWidth: 0 }} value={key} onChange={(event) => onChange(rows.map((row, at) => at === index ? [event.target.value, row[1]] : row))} disabled={disabled} aria-label="キー" />
            <span className="faint">=</span>
            {/* 値の欄: その行の値だけを差し替える。 */}
            <input className="inp mono" style={{ flex: "2 1 50%", minWidth: 0 }} value={value} onChange={(event) => onChange(rows.map((row, at) => at === index ? [row[0], event.target.value] : row))} disabled={disabled} aria-label="値" />
            <button className="btn ico ghost" type="button" onClick={() => onChange(rows.filter((_, at) => at !== index))} disabled={disabled} aria-label="削除">×</button>
          </div>
        ))}
      </div>
    </div>
  )
}
