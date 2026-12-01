/** 利用者向けのドキュメント(docs/ を GitHub Pages に公開したもの)の入口。 */
export const DOCS_BASE_URL = "https://launchs-org.github.io/v2/"

/**
 * ドキュメントのページの URL を作る。
 *
 * @param page ページ名(拡張子なし。例: "deploy"。docs/nav.yaml のページ名)。省略すると、トップ。
 * @param anchor 見出しの印(# の後ろ。省略可)。
 * @returns 絶対の URL。
 */
export function docsUrl(page?: string, anchor?: string): string {
  if (!page) return DOCS_BASE_URL
  return `${DOCS_BASE_URL}${page}.html${anchor ? `#${anchor}` : ""}`
}
