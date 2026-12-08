"use client"

import { buildCliAgentPrompt } from "@/lib/cli-prompt"
import { docsUrl } from "@/lib/docs"
import { CopyButton } from "@/components/api-token-section"

/** Claude Code のスキルを入れるコマンド(CLI を入れたあと)。 */
const SKILL_COMMAND = "launchs skills install"

/** インストールのコマンド(Mac と Linux)。 */
const INSTALL_COMMAND = "curl -fsSL https://github.com/launchs-org/v2/releases/latest/download/install.sh | sh"

/**
 * アカウント設定の「CLI と AI から使う」。
 *
 * ターミナルから操作する CLI(launchs)の、インストールとログインの案内と、Claude などの AI に渡す指示のコピー。
 * 指示には、トークン(秘密)は入れない(AI を動かす環境の、環境変数で渡す)。
 */
export function CliSection() {
  // 指示に入れる、この launchs の URL。
  const origin = typeof window === "undefined" ? "" : window.location.origin
  // 自分のパソコン向け: URL を渡して、トークンは、聞かれたときに貼る(画面に出ない。設定ファイルに保存される)。
  const loginCommand = `launchs login ${origin}`
  // AI・スクリプト向け: 環境変数(ファイルにも履歴にも残らない)。
  const login = `export LAUNCHS_URL=${origin}\nexport LAUNCHS_TOKEN=lkt_…   # 上の「API トークン」で発行したもの`
  const prompt = buildCliAgentPrompt(origin)
  return (
    <div className="card pad col" style={{ gap: 14 }}>
      <div className="row"><h2 className="h2 grow">CLI と AI から使う</h2><a className="btn sm" href={docsUrl("cli")} target="_blank" rel="noopener noreferrer">くわしい使い方</a></div>
      <div className="mut" style={{ fontSize: 13 }}>ターミナルから、画面と同じ操作ができます。Claude などの AI に、まかせることもできます。ログインには、上の「API トークン」で発行したトークンを使います(AI に渡すものは、プロジェクトを絞ってください。使わなくなったトークンは、失効させます)。</div>
      <div className="col" style={{ gap: 6 }}>
        <div className="row"><b style={{ fontSize: 13 }}>① インストール(Mac・Linux)</b><span className="grow" /><CopyButton text={INSTALL_COMMAND} /></div>
        <pre className="codebox" style={{ margin: 0, whiteSpace: "pre-wrap", wordBreak: "break-all" }}>{INSTALL_COMMAND}</pre>
      </div>
      <div className="col" style={{ gap: 6 }}>
        <div className="row"><b style={{ fontSize: 13 }}>② ログイン(自分のパソコン)</b><span className="grow" /><CopyButton text={loginCommand} /></div>
        <div className="faint" style={{ fontSize: 12.5 }}>実行すると、承認のリンクが表示されます。開いて「許可する」を押すと、トークンをコピーできるので、ターミナルに貼り付けてください(画面には表示されません)。上の「API トークン」で発行したものを貼り付けても構いません。ブラウザーのないサーバーでも、同じ方法で使えます。</div>
        <pre className="codebox" style={{ margin: 0, whiteSpace: "pre-wrap", wordBreak: "break-all" }}>{loginCommand}</pre>
      </div>
      <div className="col" style={{ gap: 6 }}>
        <div className="row"><b style={{ fontSize: 13 }}>ログイン(AI・スクリプト向け。環境変数。トークンを、ファイルや履歴に残しません)</b><span className="grow" /><CopyButton text={login} /></div>
        <pre className="codebox" style={{ margin: 0, whiteSpace: "pre-wrap", wordBreak: "break-all" }}>{login}</pre>
      </div>
      <div className="col" style={{ gap: 6 }}>
        <div className="row"><b style={{ fontSize: 13 }}>Claude Code を使っているなら、スキルとして入れる(指示を、毎回貼らなくて済みます)</b><span className="grow" /><CopyButton text={SKILL_COMMAND} /></div>
        <pre className="codebox" style={{ margin: 0 }}>{SKILL_COMMAND}</pre>
      </div>
      <div className="col" style={{ gap: 6 }}>
        <div className="row"><b style={{ fontSize: 13 }}>③ AI に渡す指示</b><span className="grow" /><CopyButton text={prompt} label="指示をコピー" /></div>
        <div className="faint" style={{ fontSize: 12.5 }}>この指示に、トークンは入っていません。AI が、最初に <span className="mono">launchs guide</span> を読んで、決まりにしたがいます(削除の前に、確認を取る、など)。</div>
        <pre className="codebox" style={{ margin: 0, maxHeight: 200, overflow: "auto", whiteSpace: "pre-wrap" }}>{prompt}</pre>
      </div>
    </div>
  )
}
