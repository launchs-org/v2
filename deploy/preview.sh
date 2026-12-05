#!/usr/bin/env bash
# プルリクエストの内容を、検証環境(Argo CD の Application)に反映する / main に戻す。
#
#   bash deploy/preview.sh on <PR番号>   … DB をバックアップして、PR の内容に切り替える
#   bash deploy/preview.sh off           … main に戻す(DB の migration は戻らない)
#
# 環境変数: APPLICATION(既定 launchs-prod)、BACKUP_DIR(既定 ~/launchs-backups)、DRY_RUN=1(変更せず、内容を表示)
set -euo pipefail

APPLICATION="${APPLICATION:-launchs-prod}"
BACKUP_DIR="${BACKUP_DIR:-$HOME/launchs-backups}"
REPOSITORY="launchs-org/v2"
IMAGES=(backend worker watcher auth logcollector accessstats exporter tunnel admin frontend migrate)

# 使い方を出して、終わる。
usage() {
  echo "使い方: bash deploy/preview.sh on <PR番号> | off" >&2
  exit 2
}

# 内容を確かめてもらい、yes 以外なら中止する。
confirm() {
  local answer
  read -r -p "$1 よければ yes と入力: " answer
  [ "$answer" = "yes" ] || { echo "中止しました。"; exit 1; }
}

# Application の参照先を書き換えて、同期を始める(不要になった資源の削除=prune はしない)。
apply_source() {
  local patch="$1"
  if [ "${DRY_RUN:-}" = "1" ]; then
    echo "$patch"
    return
  fi
  kubectl -n argocd patch application "$APPLICATION" --type merge -p "$patch"
  kubectl -n argocd patch application "$APPLICATION" --type merge -p '{"operation":{"sync":{}}}'
  echo "同期を始めました。状態: kubectl -n argocd get application $APPLICATION"
}

# DB の全体を、ファイルに書き出す(本人だけが読める)。
backup_database() {
  umask 077
  mkdir -p "$BACKUP_DIR"
  local file
  file="$BACKUP_DIR/launchs-$(date +%Y%m%d-%H%M%S).sql.gz"
  # 変数は、コンテナの中で展開する。
  kubectl -n launchs exec postgres-0 -- sh -c 'pg_dumpall -U "${POSTGRES_USER:-postgres}"' | gzip > "$file"
  gzip -t "$file"
  echo "DB のバックアップ: $file"
}

case "${1:-}" in
  on)
    number="${2:-}"
    [[ "$number" =~ ^[0-9]+$ ]] || usage
    sha="$(gh api "repos/$REPOSITORY/pulls/$number" --jq .head.sha)"
    tag="pr-$number-${sha:0:7}"
    # 全部のイメージが出ているかを、先に確かめる(途中の状態で切り替えない)。
    for name in "${IMAGES[@]}"; do
      docker manifest inspect "ghcr.io/$REPOSITORY/$name:$tag" >/dev/null 2>&1 ||
        { echo "イメージがありません: $name:$tag(preview ラベルと、Actions の完了を確かめてください)" >&2; exit 1; }
    done
    overrides=""
    for name in "${IMAGES[@]}"; do
      overrides+="\"ghcr.io/$REPOSITORY/$name:$tag\","
    done
    patch="{\"spec\":{\"source\":{\"targetRevision\":\"$sha\",\"kustomize\":{\"images\":[${overrides%,}]}}}}"
    if [ "${DRY_RUN:-}" != "1" ]; then
      echo "PR #$number($sha)に切り替えます。DB の migration は、main に戻しても残ります。"
      confirm "$APPLICATION を切り替えます。"
      backup_database
    fi
    apply_source "$patch"
    ;;
  off)
    [ "${DRY_RUN:-}" = "1" ] || confirm "$APPLICATION を main に戻します。"
    apply_source '{"spec":{"source":{"targetRevision":"main","kustomize":null}}}'
    ;;
  *)
    usage
    ;;
esac
