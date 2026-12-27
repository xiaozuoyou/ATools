#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/.."

fail() {
    echo "发布中止：$*" >&2
    exit 1
}

[[ $(uname -s) == Darwin ]] || fail '请在 macOS 上运行。'
dry_run=${DRY_RUN-0}
stable=${STABLE-0}
[[ $dry_run =~ ^[01]$ && $stable =~ ^[01]$ ]] || fail 'DRY_RUN 和 STABLE 只能为 0 或 1。'
version=$(cat VERSION)
tag=${TAG-$version}
[[ $tag == "$version" ]] || fail "标签 $tag 与 VERSION ($version) 不一致。"
head=$(git rev-parse HEAD)

check_source() {
    local changes
    changes=$(git status --porcelain)
    [[ -z $changes ]] || fail '请先提交或移走工作区改动。'
    [[ $(git rev-parse HEAD) == "$head" ]] || fail '打包期间 HEAD 已更改。'
    [[ $(git rev-parse -q --verify "refs/tags/$tag^{commit}") == "$head" ]] ||
        fail "请确认本地标签 $tag 存在且指向当前提交。"
}

if [[ $dry_run == 0 ]]; then
    check_source
fi
notes_file=$(mktemp "${TMPDIR:-/tmp}/atools-release-notes.XXXXXX")
trap 'rm -f "$notes_file"' EXIT
awk -v ver="$tag" '
    $0 ~ "^## \\[" ver "\\]" { found = 1; next }
    found && /^## \[/ { exit }
    found { print }
' CHANGELOG.md > "$notes_file"
[[ -s $notes_file ]] || fail "CHANGELOG.md 中未找到 $tag 的更新说明，请先按发版流程补充 CHANGELOG.md。"
arch=$(go env GOARCH)
short=${version#v}
build=build/darwin-$arch
archive=atools-$short-darwin-$arch.tar.gz
manifest=update-darwin-$arch.json
channel=beta
if [[ $stable == 1 ]]; then channel=stable; fi
(
    if [[ -z ${MYGO_UPDATER_PRIVATE_KEY:-} ]]; then
        key_file="$HOME/Library/Application Support/mygo/update-keys/ATools/mygo-update.key"
        [[ -s $key_file ]] || fail "缺少更新私钥 $key_file，请从备份恢复或设置 MYGO_UPDATER_PRIVATE_KEY。"
        MYGO_UPDATER_PRIVATE_KEY=$(cat "$key_file")
        export MYGO_UPDATER_PRIVATE_KEY
    fi
    export MYGO_LDFLAGS="-X atools/internal/updates.channel=$channel"
    rm -f "$build/$archive" "$build/$manifest"
    make build-dmg
)
[[ -s $build/$archive && -s $build/$manifest ]] || fail '缺少签名更新包或清单。'
app=$build/ATools.app/Contents
for key in CFBundleShortVersionString CFBundleVersion; do
    actual=$(/usr/libexec/PlistBuddy -c "Print :$key" "$app/Info.plist")
    [[ $actual == "$short" ]] || fail "$key 为 ${actual}，预期 ${short}。"
done
binary_version=$("$app/MacOS/ATools" -version)
[[ $binary_version == "ATools $version" ]] || fail "包内版本异常：${binary_version}，预期 ATools ${version}。"

out=build/release
dmg=atools-$short-$arch.dmg
zip=atools-$short-darwin-$arch.app.zip
[[ -s $build/$dmg ]] || fail "找不到有效镜像 $build/${dmg}。"
mkdir -p "$out"
cp "$build/$dmg" "$build/$archive" "$build/$manifest" "$out/"
ditto -c -k --sequesterRsrc --keepParent "$build/ATools.app" "$out/$zip"
(
    cd "$out"
    shasum -a 256 "$dmg" "$zip" "$archive" "$manifest" > SHA256SUMS.txt
    echo "产物目录：${PWD}（校验文件：SHA256SUMS.txt）"
    cat SHA256SUMS.txt
)
if [[ $dry_run == 1 ]]; then
    echo '演练完成，未上传。'
    exit 0
fi

check_source
if ! command -v gh >/dev/null || ! gh auth status --hostname github.com >/dev/null 2>&1; then
    fail "请安装 GitHub CLI 并运行 gh auth login，或在 GitHub Releases 选择 ${tag}，手动上传 $out 下的 ${dmg}、$zip、$archive、SHA256SUMS.txt 和 $manifest。"
fi
repo=xiaozuoyou/ATools
remote=$(gh api "repos/$repo/commits/refs%2Ftags%2F$tag" --jq .sha) ||
    fail "无法读取 $repo 的标签 ${tag}，请检查权限及标签是否已手动推送。"
[[ $remote == "$head" ]] || fail "远端标签 $tag 不指向当前提交。"

title="ATools $tag Beta"
prerelease=true
latest=false
if [[ $stable == 1 ]]; then
    title="ATools $tag"
    prerelease=false
    latest=true
fi
assets=("$out/$dmg" "$out/$zip" "$out/$archive" "$out/SHA256SUMS.txt")
if gh release view "$tag" --repo "$repo" >/dev/null 2>&1; then
    gh release upload "$tag" --repo "$repo" "${assets[@]}" --clobber
    gh release upload "$tag" --repo "$repo" "$out/$manifest" --clobber
    gh release edit "$tag" --repo "$repo" --title "$title" --prerelease="$prerelease" --latest="$latest" --notes-file "$notes_file"
else
    gh release create "$tag" --repo "$repo" "${assets[@]}" "$out/$manifest" --verify-tag --notes-file "$notes_file" \
        --title "$title" --prerelease="$prerelease" --latest="$latest"
fi
