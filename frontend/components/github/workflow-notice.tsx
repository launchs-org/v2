/**
 * GitHub のリポジトリをつなぐ前に出す注意書き。利用者のリポジトリに、launchs がコミットすることを知らせる。
 *
 * ウィザードの最初のページと、アカウント設定の「GitHub」で使う。
 */
export function WorkflowNotice() {
  return (
    <div className="badge b-warn" role="note" style={{ whiteSpace: "normal", borderRadius: 10, padding: "10px 12px", display: "block", lineHeight: 1.7 }}>
      <b>注意:</b> 公開すると、選んだリポジトリの、選んだブランチに <span className="mono">.github/workflows/launchs.yml</span> が<b>コミットされます</b>。ビルドしたイメージは、誰でも取得できる状態になります。
    </div>
  )
}
