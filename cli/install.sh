#!/bin/sh
# launchs CLI のインストールスクリプト。
# 使い方: curl -fsSL https://github.com/launchs-org/v2/releases/latest/download/install.sh | sh
#   (このスクリプトは、リリースに添えて配られる。リリースごとに、そのリリースの版が、既定の版として入る)
#   版を決めるとき: ... | LAUNCHS_VERSION=0.1.0 sh   (その版のスクリプト: https://github.com/launchs-org/v2/releases/download/cli-v0.1.0/install.sh)
#   場所を決めるとき: ... | LAUNCHS_INSTALL_DIR=$HOME/bin sh
#   取り先を替えるとき(ミラー、試験): LAUNCHS_RELEASE_BASE=https://example.com/releases/cli-v0.1.0(その下の launchs-<OS>-<CPU>.tar.gz と SHA256SUMS を取る。file:// も可)
# GitHub Releases から、自分の OS 向けのバイナリを取って、チェックサムを確かめてから、置く。
set -eu

repo="launchs-org/v2"
install_dir="${LAUNCHS_INSTALL_DIR:-}"

# OS と CPU を調べる。
case "$(uname -s)" in
  Linux) os="linux" ;;
  Darwin) os="darwin" ;;
  *) echo "このスクリプトは、Linux と macOS 向けです。Windows は、リリースの zip を取ってください: https://github.com/${repo}/releases" >&2; exit 1 ;;
esac
case "$(uname -m)" in
  x86_64 | amd64) arch="amd64" ;;
  arm64 | aarch64) arch="arm64" ;;
  *) echo "対応していない CPU です: $(uname -m)" >&2; exit 1 ;;
esac

# 版を決める(指定がなければ、最新の cli-v… のリリース)。
# 既定の版は、リリースのときに、この行の印(下の __LAUNCHS_VERSION__)が、そのリリースの版に置き換わる(.github/workflows/cli-release.yml)。
# 置き換わっていない(リポジトリから直接取った)ときは、最新のリリースを調べる。
default_version="__LAUNCHS_VERSION__"
case "$default_version" in __*) default_version="" ;; esac
version="${LAUNCHS_VERSION:-$default_version}"
if [ -z "$version" ] && [ -n "${LAUNCHS_RELEASE_BASE:-}" ]; then
  version="custom"
fi
if [ -z "$version" ]; then
  version="$(curl -fsSL "https://api.github.com/repos/${repo}/releases?per_page=30" | grep -o '"tag_name": *"cli-v[^"]*"' | head -n 1 | sed 's/.*"cli-v\([^"]*\)"/\1/')"
  if [ -z "$version" ]; then
    echo "最新の版を調べられませんでした。LAUNCHS_VERSION=0.1.0 のように、版を指定してください" >&2
    exit 1
  fi
fi

name="launchs-${os}-${arch}.tar.gz"
base="${LAUNCHS_RELEASE_BASE:-https://github.com/${repo}/releases/download/cli-v${version}}"
workdir="$(mktemp -d)"
trap 'rm -rf "$workdir"' EXIT

if [ "$version" = "custom" ]; then
  echo "launchs(${os}/${arch})を、${LAUNCHS_RELEASE_BASE} から取ります…"
else
  echo "launchs ${version}(${os}/${arch})を取ります…"
fi
curl -fsSL "${base}/${name}" -o "${workdir}/${name}"
curl -fsSL "${base}/SHA256SUMS" -o "${workdir}/SHA256SUMS"

# チェックサムを確かめる(合わなければ、置かない)。
expected="$(grep " ${name}\$" "${workdir}/SHA256SUMS" | awk '{print $1}')"
if [ -z "$expected" ]; then
  echo "チェックサムが見つかりません: ${name}" >&2
  exit 1
fi
if command -v sha256sum >/dev/null 2>&1; then
  actual="$(sha256sum "${workdir}/${name}" | awk '{print $1}')"
else
  actual="$(shasum -a 256 "${workdir}/${name}" | awk '{print $1}')"
fi
if [ "$expected" != "$actual" ]; then
  echo "チェックサムが合いません。置きません(期待: ${expected} / 実際: ${actual})" >&2
  exit 1
fi

# 置き場所を決める(書き込めれば /usr/local/bin、だめなら ~/.local/bin)。
tar -xzf "${workdir}/${name}" -C "$workdir"
if [ -z "$install_dir" ]; then
  if [ -w /usr/local/bin ]; then install_dir="/usr/local/bin"; else install_dir="${HOME}/.local/bin"; fi
fi
mkdir -p "$install_dir"
install -m 0755 "${workdir}/launchs" "${install_dir}/launchs"

echo "インストールしました: ${install_dir}/launchs"
case ":${PATH}:" in
  *":${install_dir}:"*) ;;
  *) echo "注意: ${install_dir} が PATH に入っていません。シェルの設定に、export PATH=\"${install_dir}:\$PATH\" を足してください" ;;
esac
echo "次は: launchs login --url https://<あなたの launchs> --token-stdin  または  launchs guide"
