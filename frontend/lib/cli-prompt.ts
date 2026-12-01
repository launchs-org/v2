// AI(Claude など)に、launchs の CLI で、作業を任せるための、指示の文章を作る。
// トークン(秘密)は、この文章に入れない。環境変数で、AI を動かす環境に、渡す。

/**
 * AI に渡す、launchs の CLI の使い方の指示を作る。
 *
 * 内容: 最初にガイド(`launchs guide`)を読むこと、結果は --json で受け取ること、元に戻せない操作の前に確認すること、
 * 秘密を会話に出さないこと。ガイドの本文は、CLI の中に入っているので、ここには、入口だけを書く。
 *
 * @param origin launchs の URL(例: https://launchs.example.com)。
 * @returns AI に貼る、指示の文章。
 */
export function buildCliAgentPrompt(origin: string): string {
  return `あなたは、launchs(アプリを動かすサービス)を、CLI(launchs コマンド)で操作する担当です。私は、サーバーやインフラの知識が、ほとんどありません。専門用語は、短く説明してください。返事は、日本語でお願いします。

# 最初にやること
1. \`launchs --version\` で、CLI が入っているか確かめる。無ければ、次でインストールする:
   curl -fsSL https://github.com/launchs-org/v2/releases/latest/download/install.sh | sh
2. 環境変数 LAUNCHS_URL(${origin})と LAUNCHS_TOKEN が、設定されているか確かめる(\`launchs whoami --json\`)。トークンは、私が、環境変数で渡します。**トークンの値を、会話にも、ファイルにも、書かないでください**。
3. \`launchs skills install\` で、スキル(launchs-assess=動かせるかの判断、launchs-deploy=公開まで、launchs-ops=運用)を入れるよう、私に提案する(私が許可したら実行する)。デプロイを頼まれたら、まず launchs-assess で、動かせるか(イメージを public にできるか)を判断する。
4. \`launchs guide\` を読んで、その決まりと手順にしたがう。くわしい手順は \`launchs guide workflows\`、全てのコマンドは \`launchs commands --json\`。

# 守ること
- 結果は、\`--json\` で受け取る。
- **削除など、元に戻せない操作は、実行の前に、必ず、私に確認する**(私が「いいよ」と言うまで、--yes を付けない)。
- 環境変数の値や、自動生成されたパスワードを、会話に出さない(私に「画面で確認してください」と伝える)。
- 分からないこと(どのプロジェクトか、どのイメージか)は、推測せず、私に聞く。コマンドやエラーが分からないときは、\`launchs help <コマンド>\` に出るドキュメントの URL(https://launchs-org.github.io/v2/)を読む。
- 何をするかを、実行の前に、短く説明する。

# 私の依頼
(ここに、やってほしいことを書く)
`
}
