---
title: "AI に任せて、かんたんにデプロイする"
nav: "AI に任せてデプロイ"
lead: "インフラの知識が無くても大丈夫です。トークンを作って、スキルを入れたら、あとは AI(Claude Code)の案内にしたがうだけです。"
crumb: "使い方"
---

> 貼るだけで始められる、最短の道は、[ゼロから始める](start-with-ai.md)です。

## どんな方法?

自分のアプリ(GitHub のリポジトリ)を、**AI に頼むだけで**、launchs に動かせます。

1. **トークンを発行する**(AI に、操作してよい範囲を渡す)
2. **スキルをインストールする**(AI に、launchs の使い方を教える)
3. **設定する**(AI に、接続先とトークンを渡す)
4. **あとは、AI に従う**(「launchs にデプロイして」と頼む)

AI は、まず、「このアプリは、launchs で動かせるか」を調べ、結果を表で見せます。動かせるときだけ、ビルドから公開まで、進めます。**削除など、元に戻せないことは、あなたに確認してから**です。

:::note info 先に知っておくこと
launchs で動かせるのは、**公開されたイメージだけ**です。プライベートのリポジトリでも、イメージ(ghcr.io など)を **public にできる**なら、動かせます(ソースは入りませんが、ビルドしたものは、誰でも取得できます)。公開できないものは、AI が、最初に「できません」と教えてくれます。公開(URL)にできるのは、**HTTP(S) のアプリだけ**です。
:::

## 準備: CLI を入れる

AI は、`launchs` コマンドを使います。先に、入れておきます。

### Mac と Linux

```
curl -fsSL https://github.com/launchs-org/v2/releases/latest/download/install.sh | sh
launchs --version
```

### Windows {#windows}

Windows は、**PowerShell** で行います(スタートメニューで「PowerShell」を検索)。

:::steps
1. **ダウンロードする**

   [リリースのページ](https://github.com/launchs-org/v2/releases)から、`launchs-windows-amd64.zip` を取ります(Arm の PC は `launchs-windows-arm64.zip`)。迷ったら、amd64 です。

2. **置く**

   zip を開いて、中の `launchs.exe` を、新しいフォルダ(例: `C:\Users\あなたの名前\launchs\bin`)に置きます。次の PowerShell でも作れます。

   ```
   New-Item -ItemType Directory -Force "$HOME\launchs\bin"
   Expand-Archive -Force "$HOME\Downloads\launchs-windows-amd64.zip" "$HOME\launchs\bin"
   ```

3. **パスを通す**(どのフォルダからでも、`launchs` と打てるようにします)

   PowerShell で、次を 1 回だけ実行します。

   ```
   [Environment]::SetEnvironmentVariable("Path", [Environment]::GetEnvironmentVariable("Path", "User") + ";$HOME\launchs\bin", "User")
   ```

   画面でするときは、[[スタート]]で「環境変数」と検索 →「環境変数を編集」→ ユーザー環境変数の `Path` →「編集」→「新規」→ `C:\Users\あなたの名前\launchs\bin` を足して、OK。

4. **PowerShell を、開き直して、確かめる**

   ```
   launchs --version
   ```

   版が出れば、成功です。「認識されません」と出るときは、PowerShell を閉じて、開き直します(パスは、開き直すまで、反映されません)。それでも出なければ、手順 3 のフォルダが、`launchs.exe` の場所と合っているか、確かめます。
:::

:::note warn Windows で、「このアプリは危険」と出たら
署名の無い実行ファイルなので、SmartScreen が、警告を出すことがあります。出どころ(`launchs-org/v2` のリリース)を確かめたうえで、「詳細情報」→「実行」を選びます。
:::

## 手順 1: トークンを発行する

トークンは、AI が、あなたの代わりに操作するための、**合鍵**です。

:::steps
1. 画面の [[アカウント設定]] → [[API トークン]] → [[トークンを発行]]。

2. **権限は「全ての操作」**を選びます(AI が、作成や更新をするため。DB のデータの流し込み=手元からの接続も、できます)。有効期間は、無期限にもできます(使わなくなったら、画面から失効させます)。

3. **有効期間を、短く**(例: 7 日)します。対象のプロジェクトを、決めてあれば、そのプロジェクトだけに絞ります。

4. 表示されたトークン(`lkt_…`)を、**コピーします**(表示は、1 回だけです)。
:::

:::note warn トークンは、パスワードと同じ秘密です
チャットに貼ったり、Git に入れたりしないでください。次の手順で、AI を動かす環境にだけ、渡します。使わなくなったら、[[API トークン]]で、**失効**させます。
:::

## 手順 2: スキルをインストールする

スキルは、AI に、launchs の使い方と、安全の決まりを、教えるものです。**4 つ**入ります。

| スキル | AI がすること |
|---|---|
| `launchs-assess` | デプロイの前に、**動かせるかを判断**する(イメージを公開できるか、HTTP か、構成、上限) |
| `launchs-deploy` | イメージのビルドから、**公開まで**を行う |
| `launchs-ops` | デプロイしたあとの、**運用**(ログ、調査、更新、台数、DB への接続) |
| `launchs` | 基本の決まり(結果は `--json`、削除の前に確認、秘密を出さない) |

```
launchs skills install
```

- 自分の、全てのプロジェクトで使えます。いまのフォルダだけにするなら `launchs skills install --scope project`。
- 置くのは、ファイルだけです(サーバーには、何も送りません)。中身は、`launchs skills show launchs-assess` のように、先に確かめられます。
- **Windows** でも、同じです(`C:\Users\あなたの名前\.claude\skills` に置かれます)。
- CLI を更新したあとは、`launchs skills install --force` で更新します。

## 手順 3: 設定する

AI に、**接続先**と**トークン**を、環境変数で渡します。

### Mac と Linux

```
export LAUNCHS_URL=https://あなたの-launchs-の-URL
export LAUNCHS_TOKEN=lkt_…
launchs whoami
```

### Windows(PowerShell)

```
$env:LAUNCHS_URL = "https://あなたの-launchs-の-URL"
$env:LAUNCHS_TOKEN = "lkt_…"
launchs whoami
```

- この設定は、**その PowerShell を閉じるまで**です。ずっと使うなら、`launchs login --url https://あなたの-launchs-の-URL --token-stdin` を実行して、トークンを貼り、Enter、Ctrl+Z、Enter(Mac と Linux は Ctrl+D)。トークンが、あなただけが読めるファイルに保存されます。
- `launchs whoami` で、あなたの名前が出れば、成功です。

## 手順 4: あとは、AI に従う

デプロイしたいアプリのフォルダで、Claude Code を開きます(`claude`)。そして、頼みます。

```
このアプリを、launchs にデプロイして。
```

AI は、次の順に進めます。

1. **判断する**(`launchs-assess`): 動かせるかを調べて、表で見せます。「できる」「条件つきでできる」「できない」。できないときは、理由と、代わりの案を言って、止まります。
2. **あなたに、いくつか聞く**: プロジェクトの名前、イメージを公開してよいか、DB も作るか、既存の本番に触らない前提でよいか、など。**分からなければ、「おすすめで」と答えて大丈夫です。**
3. **デプロイする**(`launchs-deploy`): イメージを作り、アプリを動かし、URL を出します。
4. **確かめる**: 動いているかを、確認して、結果を教えます。
5. **自動デプロイを、望んだとき**: push のたびに更新する仕組み(GitHub Actions)も作ります。そのためのトークンは、**画面でしか発行できない**ので、AI が、手順を案内します。

動き出したあと、「ログを見て」「新しい版に更新して」「台数を 2 にして」「DB にデータを入れて」も、同じように頼めます(`launchs-ops`)。

### あなたがやること

AI が、頼むことがあります。

- **イメージを public にする**: GitHub の画面(パッケージの設定 → Change visibility)。AI には、できません。
- **シークレットの登録**: 自動デプロイのトークンを、リポジトリのシークレットに登録する。
- **確認に答える**: 削除など、元に戻せない操作の前に、AI が聞きます。「いいよ」と答えるまで、実行されません。

## AI が、分からなくなったら

AI は、コマンドの使い方や、エラーの意味が分からないとき、**推測せず、ドキュメントを調べる**ように、スキルに書いてあります。

- `launchs help <コマンド>` に、関係するドキュメントの URL が出ます(`launchs help` は、はじめに読むページの一覧)。
- AI が、このドキュメント(`https://launchs-org.github.io/v2/`)を、取得して読みます。
- それでも分からなければ、あなたに聞きます。

あなたが詰まったときも、`launchs help` に出る URL から、ドキュメントを開けます。

## 安全のために

- **権限と期間を、絞ります**。短い有効期間で、使い終わったら、失効させます。
- **削除は、AI が勝手にしません**。`--yes` が無いと、実行されません。
- **秘密は、会話に出しません**。パスワードや環境変数の値は、AI が、ファイルに保存して使い、会話に書かないよう、スキルに書いてあります。
- **既存の本番には、触りません**。「触らない前提でよいか」を、最初に聞きます。
- AI のやったことは、画面の [[タスク]]に、操作の履歴として、残ります。

## うまくいかないとき

- **`launchs` が、認識されない** — Windows は、パスを通したあと、PowerShell を開き直します(上の「Windows」の手順 3、4)。Mac と Linux は、`/usr/local/bin` か `~/.local/bin` が、`PATH` に入っているか確かめます。
- **`launchs whoami` が、失敗する** — URL とトークンが、合っているか。トークンが、失効していないか(終了コード 3)。
- **Claude Code が、スキルを使わない** — `launchs skills install` のあと、Claude Code を、開き直します。`/skills` で、`launchs-assess` などが、見えるか確かめます。
- **「できない」と言われた** — 多くは、イメージを public にできない場合です。AI の挙げた、代わりの案を、見てください。
- そのほかは、[困ったとき(FAQ)](faq.md)、[CLI の使い方](cli.md)。
