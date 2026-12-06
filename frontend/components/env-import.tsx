"use client"

import { useRef, useState } from "react"
import { docsUrl } from "@/lib/docs"
import { ENV_FILE_MAX_BYTES, mergeEnvRows, parseDotenv } from "@/lib/dotenv"

/** EnvImport の引数。 */
type EnvImportProps = {
  /** いまの入力の欄(キー、値)。 */
  rows: [string, string][]
  /** 読み込んだ結果の、入力の欄を渡す(まだ保存はしない。下書きになる)。 */
  onChange: (rows: [string, string][]) => void
  /** true なら、操作できない(反映中など)。 */
  disabled: boolean
  /** 読み込んだあとの、次にすることの案内(省略すると、「保存」を促す)。 */
  savedHint?: string
}

/**
 * .env ファイルの、ドロップ・選択・貼り付けの欄(環境変数の入力の上に置く)。
 *
 * 読み込むと、同じキーは上書き、新しいキーは足す。保存は、しない(入力の欄が、下書きとして変わるだけ。
 * 画面の「保存」を押して、はじめて、サーバーに送る)。値は、画面に見える。
 *
 * @param props 入力の欄と、変更の通知。
 */
export function EnvImport({ rows, onChange, disabled, savedHint = "まだ保存していません。内容を確かめて、「保存」を押してください。" }: EnvImportProps) {
  // ドラッグの最中か(枠の色を変える)。
  const [dragging, setDragging] = useState(false)
  // 貼り付けの欄を開いているか、その文章。
  const [pasteOpen, setPasteOpen] = useState(false)
  const [pasteText, setPasteText] = useState("")
  // 読み込みの結果の案内(成功と、読めなかった行)。
  const [notice, setNotice] = useState<{ tone: "ok" | "bad"; message: string; problems: string[] } | null>(null)
  // 隠しているファイル選択。
  const fileInput = useRef<HTMLInputElement>(null)

  /**
   * 文章を読み取って、入力の欄に混ぜる。
   *
   * @param text .env の文章。
   * @param sourceName 案内に出す、読み込み元の名前(ファイル名など)。
   */
  function importText(text: string, sourceName: string) {
    // 文章を読み取る。
    const parsed = parseDotenv(text)
    // 1 件も読めなかったときは、入力の欄を変えず、理由を出す。
    if (parsed.entries.length === 0) {
      setNotice({ tone: "bad", message: `${sourceName}: 読み込める環境変数が、ありませんでした。`, problems: parsed.problems })
      return
    }
    // 入力の欄に混ぜる。
    const merged = mergeEnvRows(rows, parsed.entries)
    onChange(merged.rows)
    // 結果を、数で案内する。
    const parts = [`${merged.added} 件を追加`, `${merged.updated} 件を上書き`]
    if (merged.unchanged > 0) parts.push(`${merged.unchanged} 件は同じ値`)
    if (parsed.duplicates > 0) parts.push(`同じキーが重なっていた ${parsed.duplicates} 件は、後のものを使用`)
    setNotice({ tone: "ok", message: `${sourceName}: ${parts.join("、")}しました。${savedHint}`, problems: parsed.problems })
  }

  /**
   * ファイルを読み込む(ドロップと選択の、どちらでも使う)。
   *
   * @param files 選ばれたファイル。
   */
  async function importFiles(files: File[]) {
    for (const file of files) {
      // 大きすぎるファイルは、読まない。
      if (file.size > ENV_FILE_MAX_BYTES) {
        setNotice({ tone: "bad", message: `${file.name}: ファイルが大きすぎます(${Math.floor(ENV_FILE_MAX_BYTES / 1024)} KB まで)。`, problems: [] })
        return
      }
      // 文章として読んで、混ぜる(複数のファイルは、順に、混ぜていく)。
      importText(await file.text(), file.name)
    }
  }

  return (
    <div
      onDragOver={(event) => { if (disabled) return; event.preventDefault(); setDragging(true) }}
      onDragLeave={() => setDragging(false)}
      onDrop={(event) => {
        // 既定の動き(ファイルを開く)を止めて、ファイルを読む。
        event.preventDefault()
        setDragging(false)
        if (disabled) return
        void importFiles(Array.from(event.dataTransfer.files))
      }}
      style={{ border: `1.5px dashed ${dragging ? "var(--accent)" : "var(--line2)"}`, borderRadius: 12, padding: "12px 14px", background: dragging ? "color-mix(in srgb, var(--accent) 8%, transparent)" : "transparent", display: "flex", flexDirection: "column", gap: 10 }}
    >
      <div className="row" style={{ gap: 10 }}>
        <span className="mut grow" style={{ fontSize: 13 }}>
          {dragging ? "ここに、離してください" : ".env ファイルを、ここにドロップして読み込めます。"}
          {" "}<a href={docsUrl("env-file")} target="_blank" rel="noopener noreferrer" style={{ textDecoration: "underline" }}>書き方</a>
        </span>
        <button className="btn sm" type="button" onClick={() => fileInput.current?.click()} disabled={disabled}>ファイルを選ぶ</button>
        <button className="btn sm" type="button" onClick={() => setPasteOpen(!pasteOpen)} disabled={disabled}>貼り付け</button>
        <input ref={fileInput} type="file" multiple hidden onChange={(event) => { void importFiles(Array.from(event.target.files ?? [])); event.target.value = "" }} />
      </div>
      {pasteOpen && (
        <div style={{ display: "flex", flexDirection: "column", gap: 8 }}>
          <textarea className="inp mono" rows={6} value={pasteText} onChange={(event) => setPasteText(event.target.value)} placeholder={"KEY=value\nANOTHER=\"with spaces\""} aria-label=".env の文章" disabled={disabled} />
          <button className="btn sm" type="button" style={{ alignSelf: "flex-start" }} disabled={disabled || pasteText.trim() === ""} onClick={() => { importText(pasteText, "貼り付けた文章"); setPasteText(""); setPasteOpen(false) }}>読み込む</button>
        </div>
      )}
      {notice && (
        <div className={`badge ${notice.tone === "ok" ? "b-ok" : "b-bad"}`} role="status" style={{ whiteSpace: "normal", borderRadius: 10, padding: "8px 12px", display: "block" }}>
          {notice.message}
          {notice.problems.length > 0 && <ul style={{ margin: "6px 0 0", paddingLeft: 18 }}>{notice.problems.slice(0, 5).map((problem) => <li key={problem}>{problem}</li>)}{notice.problems.length > 5 && <li>ほか {notice.problems.length - 5} 件</li>}</ul>}
        </div>
      )}
    </div>
  )
}
