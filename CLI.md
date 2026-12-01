# CLI(`launchs`)のはじめ方

launchs を、ターミナルから操作する CLI です。人にも、Claude などの AI にも、使えます。

- 利用者向けの、くわしい使い方: [docs/cli.md](docs/cli.md)(公開: https://launchs-org.github.io/v2/cli.html)
- 設計と実装のメモ(開発者向け): [dev-docs/cli.md](dev-docs/cli.md)
- コードは `cli/src/`、AI 向けのガイドの原稿は `cli/src/guide/*.md`

## いまの状態

| できること | 状態 |
|---|---|
| ソースからビルドして使う | 使える(`task cli:build`) |
| 偽の API に対する試験 | 通っている(`task cli:test`) |
| **本物の launchs に対する通し** | **まだ確認していない** |
| `install.sh` と、リリース(タグ `cli-v<版>`) | まだ(リリースが、まだ出ていない)。`install.sh` は、**リリースに添えて配る**(入口: `https://github.com/launchs-org/v2/releases/latest/download/install.sh`)。偽のリリースでの通しは、Linux で確認済み(Mac は未確認) |
| `forward`(Pod のポートにつなぐ) | 本番に `tunnel` を入れてから(RBAC の追加と、コンテナの起動が先) |

## ビルドして、試す

```bash
task cli:build                       # dist/launchs ができる(コンテナの中でビルドする)
export LAUNCHS_URL=https://あなたの-launchs-の-URL
export LAUNCHS_TOKEN=lkt_…           # 画面の「アカウント設定 → API トークン」で発行(最初は「読み取り専用」で)
./dist/launchs whoami                # つながること、トークンの種類を確かめる
./dist/launchs projects ls
./dist/launchs deploys ls --project <プロジェクトの名前>
```

最初は、**読み取り専用のトークン**で試すのが安全です(削除などは、できません)。

## 試験

```bash
task cli:test                        # cli/ の試験(偽の API に対する通し)
```

## AI(Claude など)に使わせる

```bash
launchs guide                        # AI 向けの使い方(最初に読ませる)
launchs commands --json              # 全てのコマンドを、機械が読める形で
launchs skills install               # Claude Code のスキルとして入れる(~/.claude/skills/launchs)
```

- 結果は `--json`、失敗は終了コード(0〜8)で分かります。
- **元に戻せない操作(削除)は、`--yes` が無いと実行されません**。AI には、実行の前に、利用者に確認させます(ガイドに書いてあります)。
- 渡すトークンは、**対象のプロジェクトを絞って、期限を短く**します。トークンを、会話やファイルに書かせません。

## コマンドやガイドを変えたら

- `cli/src/guide/*.md`(AI 向けのガイドと、スキルの `SKILL.md`)と、`docs/cli.md` も直します。
- 元に戻せないコマンドには、`Destructive` を付けます(試験が確かめます)。
- 配布するときは、タグ `cli-v<版>` を打ちます(`.github/workflows/cli-release.yml`。公開の Releases に出るので、打つ前に、確認します)。
