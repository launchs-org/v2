/**
 * .env ファイルの読み取り(環境変数の入力の画面で、ファイルのドロップと貼り付けに使う)。
 *
 * 対応する書き方:
 *   - `KEY=value`、`export KEY=value`
 *   - 値は、そのまま、「"二重引用符"」、「'一重引用符'」
 *   - 二重引用符の中は、\n \r \t \" \\ を解釈する。一重引用符の中は、そのまま
 *   - 引用符の値は、複数行にまたがってよい
 *   - 引用符で囲まない値は、前後の空白を除き、" #" から後ろ(行の途中のコメント)を捨てる
 *   - 空行と、「#」で始まる行は、飛ばす
 * 対応しないもの: `${OTHER}` などの変数の展開(そのままの文字として読む)、`KEY` だけの行(値なし)。
 */

/** 環境変数の名前として使える形(英字か _ で始まり、英数字と _ . - が続く)。 */
const ENV_KEY_PATTERN = /^[A-Za-z_][A-Za-z0-9_.-]*$/

/** 1 回に読み取る、ファイルの大きさの上限(バイト)。 */
export const ENV_FILE_MAX_BYTES = 256 * 1024

/** 読み取りの結果。 */
export type DotenvResult = {
  /** 読み取れた、キーと値の組(ファイルでの出てきた順。同じキーは、最後のものだけ)。 */
  entries: [string, string][]
  /** 読み取れなかった行の説明(「3 行目: …」の形)。 */
  problems: string[]
  /** 同じキーが、2 回以上あった数(後のものを使った)。 */
  duplicates: number
}

/**
 * .env の文章を、キーと値の組にする。
 *
 * 処理の流れ: 行ごとに、空行・コメントを飛ばす → `export ` を外す → 最初の = でキーと値に分ける
 * → キーの形を確かめる → 値の引用符を解く(引用符が閉じていなければ、次の行へ続けて探す)。
 *
 * @param text .env の文章(改行は、LF でも CRLF でもよい)。
 * @returns 読み取った組と、読み取れなかった行の説明。
 */
export function parseDotenv(text: string): DotenvResult {
  // 先頭の BOM を取り、改行をそろえて、行に分ける。
  const lines = text.replace(/^\uFEFF/, "").split(/\r\n|\r|\n/)
  // キーごとの最後の値(出てきた順を保つために Map を使う)。
  const found = new Map<string, string>()
  const problems: string[] = []
  let duplicates = 0
  for (let index = 0; index < lines.length; index += 1) {
    const lineNumber = index + 1
    const trimmed = lines[index].trim()
    // 空行と、コメントだけの行は、飛ばす。
    if (trimmed === "" || trimmed.startsWith("#")) continue
    // 行頭の「export 」は、外す。
    const body = trimmed.replace(/^export\s+/, "")
    const equalAt = body.indexOf("=")
    if (equalAt <= 0) { problems.push(`${lineNumber} 行目: 「キー=値」の形ではありません`); continue }
    const key = body.slice(0, equalAt).trim()
    if (!ENV_KEY_PATTERN.test(key)) { problems.push(`${lineNumber} 行目: キー「${key}」は、英字か _ で始まり、英数字と _ . - だけにしてください`); continue }
    // = の右側を、値として読む。
    const rawValue = body.slice(equalAt + 1).trimStart()
    const quote = rawValue[0]
    let value: string
    if (quote === '"' || quote === "'") {
      // 引用符で囲まれた値: 閉じる引用符まで読む(閉じていなければ、次の行へ続ける)。
      let rest = rawValue.slice(1)
      let closedAt = findClosingQuote(rest, quote)
      let lastLine = index
      while (closedAt < 0 && lastLine + 1 < lines.length) {
        lastLine += 1
        rest += "\n" + lines[lastLine]
        closedAt = findClosingQuote(rest, quote)
      }
      if (closedAt < 0) { problems.push(`${lineNumber} 行目: 引用符が閉じていません`); continue }
      const inner = rest.slice(0, closedAt)
      value = quote === '"' ? unescapeDoubleQuoted(inner) : inner
      // 引用符が複数行にまたがったときは、読んだ分だけ、先へ進む。
      index = lastLine
    } else {
      // 引用符なし: 行の途中のコメント(空白 + #)を捨てて、前後の空白を除く。
      value = rawValue.replace(/\s+#.*$/, "").trim()
    }
    if (found.has(key)) duplicates += 1
    found.set(key, value)
  }
  return { entries: [...found.entries()], problems, duplicates }
}

/**
 * 引用符で囲まれた値の中で、閉じる引用符の位置を探す。
 *
 * @param text 開く引用符の次から後ろの文章。
 * @param quote 引用符(" か ')。
 * @returns 閉じる引用符の位置。見つからなければ -1。二重引用符では、バックスラッシュ付きの引用符は、閉じるものとして数えない。
 */
function findClosingQuote(text: string, quote: string): number {
  for (let at = 0; at < text.length; at += 1) {
    // 二重引用符の中のバックスラッシュは、次の 1 文字を飛ばす。
    if (quote === '"' && text[at] === "\\") { at += 1; continue }
    if (text[at] === quote) return at
  }
  return -1
}

/**
 * 二重引用符の中の、エスケープを解く(\n、\r、\t、\"、\\。それ以外のバックスラッシュは、そのまま)。
 *
 * @param text 引用符の中の文章。
 * @returns 解いた文章。
 */
function unescapeDoubleQuoted(text: string): string {
  return text.replace(/\\([nrt"\\])/g, (_whole, letter: string) => ({ n: "\n", r: "\r", t: "\t", '"': '"', "\\": "\\" })[letter] ?? letter)
}

/** 入力の欄の組(キー、値)に、読み取った組を混ぜた結果。 */
export type MergeResult = {
  rows: [string, string][]
  /** 新しく足した数。 */
  added: number
  /** すでにあるキーを、上書きした数(値が変わったものだけ)。 */
  updated: number
  /** すでにあるキーで、値が同じだった数。 */
  unchanged: number
}

/**
 * 入力の欄の組に、読み取った組を混ぜる。
 *
 * 同じキーは、その場所で上書きする(順番を保つ)。新しいキーは、末尾に足す。
 * キーも値も空の行(「+ 追加」で作っただけの行)は、取り除く。
 *
 * @param rows いまの入力の欄。
 * @param entries 読み取った組。
 * @returns 混ぜた結果と、数。
 */
export function mergeEnvRows(rows: [string, string][], entries: [string, string][]): MergeResult {
  // 空の行を取り除いてから、混ぜる。
  const next: [string, string][] = rows.filter(([key, value]) => key.trim() !== "" || value !== "").map(([key, value]) => [key, value])
  let added = 0
  let updated = 0
  let unchanged = 0
  for (const [key, value] of entries) {
    const at = next.findIndex(([existing]) => existing.trim() === key)
    if (at < 0) { next.push([key, value]); added += 1; continue }
    if (next[at][1] === value) { unchanged += 1; continue }
    next[at] = [next[at][0], value]
    updated += 1
  }
  return { rows: next, added, updated, unchanged }
}
