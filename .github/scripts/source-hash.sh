#!/usr/bin/env bash
# イメージを作る材料のハッシュを出す。同じ値のイメージがあれば、作り直さずに、タグを付けるだけにする(preview.yml)。
#
#   bash .github/scripts/source-hash.sh <名前>   … backend などの Go のサービス、frontend、migrate
#
# Go のサービスは、そのコンテナがコンパイルする、このリポジトリのファイル(埋め込むファイルを含む)と、
# go.mod、go.sum、ビルドの設定。frontend と migrate は、フォルダー全体(dockerfile が、そこだけをコピーする)。
set -euo pipefail

name="${1:?名前を指定してください}"
root="$(git rev-parse --show-toplevel)"
cd "$root"

# 作り方が変わったら、作り直す。
common=(.github/workflows/preview.yml .github/scripts/source-hash.sh)
[ -f .ko.yaml ] && common+=(.ko.yaml)

# 材料のファイルを、1 行に 1 つ出す。
list_files() {
  case "$name" in
    frontend) git ls-files frontend ;;
    migrate) git ls-files migrations ;;
    *)
      echo go.mod
      echo go.sum
      # 外部の依存は go.sum で分かるので、このリポジトリのパッケージだけを並べる。
      CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go list -deps -f \
        '{{if and .Module .Module.Main}}{{$dir := .Dir}}{{range .GoFiles}}{{$dir}}/{{.}}{{"\n"}}{{end}}{{range .SFiles}}{{$dir}}/{{.}}{{"\n"}}{{end}}{{range .EmbedFiles}}{{$dir}}/{{.}}{{"\n"}}{{end}}{{end}}' \
        "./${name}/src" | sed "s|^${root}/||"
      ;;
  esac
  printf '%s\n' "${common[@]}"
}

# 失敗を見逃さないように、いったん変数に受ける。
files="$(list_files)"
# パスと中身の両方を、ハッシュに含める。
printf '%s\n' "$files" | sed '/^$/d' | LC_ALL=C sort -u | tr '\n' '\0' | xargs -0 sha256sum | sha256sum | cut -c1-32
