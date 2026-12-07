#!/usr/bin/env bash
# ------------------------------------------------------------------
# 从上游 v0.29.7 源码构建打了补丁的 headscale 二进制。
#
# 补丁修的是两个真实缺陷，不打的话自建控制面会踩：
#
#   1. headscale-stun-endpoint.patch
#      NAT 后的节点之间连不上：headscale 把 STUN 端点判为"不值得广播"，
#      不下发给 peer，节点只能绕 DERP 中继。上游注释说"disco 会兜底"，
#      但客户端全树没有 addDerpAddr，实际兜不住。补丁改成：只要 STUN 端点
#      带公网地址就广播，peer 能主动连过来。
#
#   2. headscale-derp-resilience.patch
#      拉不到公共 DERP map 时 headscale 直接退出，整个 tailnet 跟着断。
#      补丁后：单个来源失败只告警，其余来源顶上；所有来源都失败且没开
#      内嵌 DERP 时才报错。另外本地 map 文件支持直接用控制面下发的 JSON
#      ——上游只用 YAML 解析器，而 yaml.v3 按小写字段名匹配，解析 JSON
#      不会报错，但会得到 0 个区域。
#
#   3. headscale-fork-version.patch
#      源码构建拿不到 VCS 信息，版本会显示成 "dev"。这个补丁让二进制
#      自述 v0.29.7+stun-patch，运维一眼能看出这不是官方版。版本检查只
#      比对 major/minor，"+build" 后缀会被剥掉，不影响数据库版本校验。
#
# 依赖: curl、tar、go (>= 1.24)、git 或 patch
# 用法:
#   ./build-patched-headscale.sh [输出目录]
#   # 默认输出到本目录下的 out/headscale
#   # 装到目标机（跟官方部署脚本同一个入口）:
#   #   sudo bash deploy-headscale.sh --binary ./out/headscale
# ------------------------------------------------------------------
set -euo pipefail

HS_VERSION="${HEADSCALE_VERSION:-0.29.7}"
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
OUT_DIR="${1:-$HERE/out}"
OUT_BIN="$OUT_DIR/headscale"
WORK="$(mktemp -d)"
trap 'rm -rf "$WORK"' EXIT

PATCHES=(
  headscale-stun-endpoint.patch
  headscale-derp-resilience.patch
  headscale-fork-version.patch
)

for p in "${PATCHES[@]}"; do
  if [ ! -f "$HERE/$p" ]; then
    echo "缺少补丁文件: $HERE/$p" >&2
    exit 1
  fi
done

command -v go >/dev/null 2>&1 || { echo "缺少 go 工具链" >&2; exit 1; }

echo "==> 下载 headscale v${HS_VERSION} 源码"
curl -fL --retry 3 "https://github.com/juanfont/headscale/archive/refs/tags/v${HS_VERSION}.tar.gz" -o "$WORK/src.tar.gz"
tar xzf "$WORK/src.tar.gz" -C "$WORK"
SRC="$WORK/headscale-${HS_VERSION}"
[ -d "$SRC" ] || { echo "源码目录结构异常: $SRC" >&2; exit 1; }

cd "$SRC"

echo "==> 应用补丁"
for p in "${PATCHES[@]}"; do
  if command -v git >/dev/null 2>&1; then
    git apply -p1 --whitespace=nowarn "$HERE/$p"
  else
    patch -p1 --forward <"$HERE/$p"
  fi
  echo "    已应用 $p"
done

echo "==> 编译"
mkdir -p "$OUT_DIR"
go build -o "$OUT_BIN" ./cmd/headscale

echo "==> 产物"
"$OUT_BIN" version
echo "    $OUT_BIN"
