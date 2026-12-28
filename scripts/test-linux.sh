#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/.."

fail() {
    echo "test-linux 失败：$*" >&2
    exit 1
}

command -v docker >/dev/null 2>&1 || fail "未安装 docker CLI，无法运行 Linux 容器测试。"
docker info >/dev/null 2>&1 || fail "Docker 守护进程未运行，请先启动 Docker Desktop 或 OrbStack。"

dockerfile="scripts/Dockerfile.linux-test"
[[ -f $dockerfile ]] || fail "缺少 $dockerfile。"

hash=$(shasum -a 256 "$dockerfile" | cut -c1-12)
base_image="atools-linux-test:base-${hash}"
cjk_image="atools-linux-test:cjk-${hash}"

pkg="${LINUX_TEST_PKG:-./...}"
flags="${LINUX_TEST_FLAGS:-}"
run_race="${LINUX_TEST_RACE:-1}"
run_cjk="${LINUX_TEST_CJK:-1}"
rebuild="${REBUILD:-0}"

ensure_image() {
    local target=$1
    local image=$2
    if [[ $rebuild == 1 ]] || ! docker image inspect "$image" >/dev/null 2>&1; then
        echo "==> 构建 Linux 测试镜像 ${image}（target=${target}）"
        docker build --target "$target" -t "$image" -f "$dockerfile" scripts
    fi
}

run_in_container() {
    local image=$1
    local cmd=$2
    docker run --rm \
        -v "${PWD}:/src:ro" \
        -v "atools-linux-gomodcache:/go/pkg/mod" \
        -v "atools-linux-gocache:/root/.cache/go-build" \
        -w /src \
        "$image" \
        bash -c "$cmd"
}

ensure_image base "$base_image"

echo "==> [Linux base / 无 CJK，对齐 ubuntu-latest] CGO_ENABLED=0 go test ${pkg}"
if [[ $pkg == "./..." ]]; then
    run_in_container "$base_image" "CGO_ENABLED=0 go vet ./... && CGO_ENABLED=0 go test -count=1 ${flags} ${pkg}"
else
    run_in_container "$base_image" "CGO_ENABLED=0 go test -count=1 ${flags} ${pkg}"
fi

if [[ $run_race == 1 ]]; then
    echo "==> [Linux base / 无 CJK] go test -race ${pkg}"
    run_in_container "$base_image" "go test -race -count=1 ${flags} ${pkg}"
fi

if [[ $run_cjk == 1 ]]; then
    ensure_image cjk "$cjk_image"
    echo "==> [Linux CJK / fonts-noto-cjk] CGO_ENABLED=0 go test ${pkg}"
    run_in_container "$cjk_image" "CGO_ENABLED=0 go test -count=1 ${flags} ${pkg}"
fi

echo "==> Linux 容器测试全部通过"
