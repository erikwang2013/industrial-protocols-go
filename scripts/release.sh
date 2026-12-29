#!/usr/bin/env bash
# 推送规则：获取最新版本 -> 校验 go.mod 内部依赖版本 -> 增量 bump -> 创建根+kernel+各协议模块 tags -> 只推送本次创建的 tags -> 有 gh 则建 release。
# 不做打包/构建（打包由发布方另行处理）。
set -euo pipefail

DRY_RUN="${1:-}"
REPO_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$REPO_DIR"

case "$DRY_RUN" in
  ""|"--dry-run") ;;
  *) echo "用法：$0 [--dry-run]" >&2; exit 2 ;;
esac

# 先同步远端标签，保证“最新版本”取的是远端已发布的最新版
if ! git fetch --tags origin; then
  echo "错误：无法同步远端标签（git fetch --tags origin 失败）" >&2
  exit 1
fi

latest_tag() {
  git tag -l 'v[0-9]*' --merged HEAD | sort -V | tail -1
}

bump_patch() {
  local v="$1" maj minor patch
  if [[ ! "$v" =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
    echo "错误：最新标签格式不支持: $v" >&2
    exit 1
  fi
  IFS='.' read -r maj minor patch <<< "${v#v}"
  printf 'v%d.%d.%d' "$((10#$maj))" "$((10#$minor))" "$((10#$patch + 1))"
}

MOD_PREFIX="github.com/erikwang2013/industrial-protocols-go/"

validate_go_mod_versions() {
  local target="$1" modfile reqpath reqver lineno fail=0
  while IFS= read -r modfile; do
    while read -r reqpath reqver lineno; do
      [ -n "$reqpath" ] || continue
      if [ "$reqver" != "$target" ]; then
        echo "错误：$modfile:$lineno 的 $reqpath 版本为 $reqver，与目标 $target 不一致；请先 bump 所有 go.mod 内部依赖后重试" >&2
        fail=1
      fi
    done < <(awk -v prefix="$MOD_PREFIX" '
      /^[[:space:]]*require[[:space:]]*\(/ { in_req=1; next }
      in_req && /^[[:space:]]*\)/ { in_req=0; next }
      /^[[:space:]]*module[[:space:]]/ { next }
      /=>/ { next }
      in_req && $1 ~ "^"prefix { print $1, $2, NR }
      /^[[:space:]]*require[[:space:]]/ && $2 ~ "^"prefix { print $2, $3, NR }
    ' "$modfile")
    case "$modfile" in
      ./protocols/*|./examples/*)
        if ! grep -Eq "^[[:space:]]*(require[[:space:]]+)?${MOD_PREFIX}kernel[[:space:]]" "$modfile"; then
          echo "错误：$modfile 缺少对 ${MOD_PREFIX}kernel 的 require" >&2
          fail=1
        fi
        ;;
    esac
  done < <(find . -name go.mod -not -path './.git/*' | sort)
  [ "$fail" -eq 0 ]
}

LATEST="$(latest_tag)"
[ -n "$LATEST" ] || { echo "错误：未找到已有版本标签" >&2; exit 1; }
NEW="$(bump_patch "$LATEST")"
echo "最新版本: $LATEST -> 新版本: $NEW"

if ! validate_go_mod_versions "$NEW"; then
  echo "错误：go.mod 内部依赖版本与目标版本 $NEW 不一致，请先更新所有 go.mod 后重试" >&2
  exit 1
fi

CREATED_TAGS=()
TAG_REFSPECS=()

create_tag() {
  local tag="$1"
  if git rev-parse -q --verify "refs/tags/$tag" >/dev/null; then
    echo "错误：标签已存在: $tag" >&2
    exit 1
  fi
  if [ "$DRY_RUN" = "--dry-run" ]; then
    echo "[dry-run] git tag -a $tag -m release $tag"
  else
    git tag -a "$tag" -m "release $tag"
  fi
  CREATED_TAGS+=("$tag")
  TAG_REFSPECS+=("refs/tags/$tag:refs/tags/$tag")
}

create_tag "$NEW"

# kernel 也被各协议模块 require，必须跟着发版（与 kernel/vX.Y.Z 模式一致）
create_tag "kernel/$NEW"

# 各协议模块增量打标签（与现有 protocols/<path>/vX.Y.Z 模式一致）
while IFS= read -r mod; do
  [ -n "$mod" ] || continue
  create_tag "protocols/$mod/$NEW"
done < <(find protocols -name go.mod -printf '%h\n' | sed 's|^protocols/||' | sort)

if [ "$DRY_RUN" = "--dry-run" ]; then
  echo "[dry-run] 标签将推送至 origin: git push origin ${TAG_REFSPECS[*]}"
  exit 0
fi

git push origin "${TAG_REFSPECS[@]}"

if command -v gh >/dev/null 2>&1; then
  gh release create "$NEW" --repo erikwang2013/industrial-protocols-go --title "$NEW" --generate-notes
else
  echo "提示：未安装 gh CLI，跳过 GitHub Release 创建（tags 已推送）。"
fi
