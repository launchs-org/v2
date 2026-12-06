#!/usr/bin/env bash
# プルリクエストの内容を、検証環境(Argo CD の Application)に反映する / main に戻す。
#
#   bash deploy/preview.sh on <PR番号>   … DB をバックアップして、PR の内容に切り替える
#   bash deploy/preview.sh off           … main に戻す(DB の migration は戻らない)
#
# DB が main より進んでいる間の off は、migrate のイメージだけ、プレビューのものを残す。
# (golang-migrate は、DB の版の SQL を持たないと失敗し、backend と auth が起動できなくなるため)
#
# 環境変数: APPLICATION(既定 launchs-prod)、BACKUP_DIR(既定 ~/launchs-backups)、DRY_RUN=1(変更せず、内容を表示)
set -euo pipefail
# $( ) の中の失敗でも、止まるようにする。
shopt -s inherit_errexit

APPLICATION="${APPLICATION:-launchs-prod}"
BACKUP_DIR="${BACKUP_DIR:-$HOME/launchs-backups}"
REPOSITORY="launchs-org/v2"
IMAGES=(backend worker watcher auth logcollector accessstats exporter tunnel admin github frontend migrate)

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

# 指定の ref にある、DB(app / auth)の migration の、一番大きい番号を出す。
max_migration() {
  local ref="$1" database="$2" name
  name="$(gh api "repos/$REPOSITORY/contents/migrations/$database?ref=$ref" --jq '.[].name' | grep '\.up\.sql$' | sort | tail -n 1)"
  # 先頭の 0 を、8 進数とみなさないように、10 進数として読む。
  echo "$((10#${name%%_*}))"
}

# クラスターの DB に、適用済みの migration の番号を出す。途中で失敗した状態(dirty)なら、中止する。
database_version() {
  local database="$1" row
  # 変数は、コンテナの中で展開する。
  row="$(kubectl -n launchs exec postgres-0 -- sh -c 'psql -U "${POSTGRES_USER:-postgres}" -d "$1" -Atc "select version, dirty from schema_migrations"' sh "$database")"
  [ "${row#*|}" = "f" ] || { echo "$database の migration が、失敗した状態(dirty)です。先に直してください。" >&2; return 1; }
  echo "${row%|*}"
}

# main に戻すための patch を出す。DB が main より進んでいれば、今の migrate のイメージを残す。
off_patch() {
  local database current target ahead="" behind="" migrate_image
  for database in app auth; do
    current="$(database_version "$database")"
    target="$(max_migration main "$database")"
    [ "$current" -le "$target" ] || ahead+=" $database($current > main の $target)"
    [ "$current" -ge "$target" ] || behind+=" $database($current < main の $target)"
  done
  # 進んでいなければ、イメージの上書きを、全部外す(patches など、他の kustomize の指定は、残す)。
  if [ -z "$ahead" ]; then
    echo '{"spec":{"source":{"targetRevision":"main","kustomize":{"images":null}}}}'
    return
  fi
  # 片方が進み、片方が遅れていると、1 つの migrate イメージでは、合わせられない。
  [ -z "$behind" ] || { echo "DB が main より進んでいる$ahead 一方で、遅れている$behind ため、自動では戻せません。" >&2; return 1; }
  migrate_image="$(kubectl -n argocd get application "$APPLICATION" -o jsonpath='{.spec.source.kustomize.images[*]}' | tr ' ' '\n' | grep "/migrate:" || true)"
  [ -n "$migrate_image" ] || { echo "DB が main より進んでいます$ahead が、残す migrate のイメージがありません。" >&2; return 1; }
  echo "DB が main より進んでいるので$ahead、migrate は $migrate_image のままにします。main が追いついたら、もう一度 off を実行してください。" >&2
  echo "{\"spec\":{\"source\":{\"targetRevision\":\"main\",\"kustomize\":{\"images\":[\"$migrate_image\"]}}}}"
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
    # DB より古い migration しか持たない内容には、切り替えない(migrate が失敗するため)。
    for database in app auth; do
      current="$(database_version "$database")"
      target="$(max_migration "$sha" "$database")"
      [ "$current" -le "$target" ] ||
        { echo "$database の DB($current)が、PR の migration($target)より進んでいます。PR を develop の最新に合わせてください。" >&2; exit 1; }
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
    patch="$(off_patch)"
    [ "${DRY_RUN:-}" = "1" ] || confirm "$APPLICATION を main に戻します。"
    apply_source "$patch"
    ;;
  *)
    usage
    ;;
esac
