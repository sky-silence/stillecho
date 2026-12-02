#!/bin/bash
set -euo pipefail

ROOT=$(cd "$(dirname "$0")/../.." && pwd -P)
GO_BIN=${GO_BIN:-"$ROOT/.local/toolchains/go1.27.4/bin/go"}
FNPACK_BIN=${FNPACK_BIN:-"$ROOT/.local/toolchains/fnpack-1.3.3/fnpack"}
export PATH="/opt/homebrew/bin:$PATH"
export GOTOOLCHAIN=local
export GOCACHE="$ROOT/.local/go-cache"
export GOMODCACHE="$ROOT/.local/go-mod-cache"
export PYTHONDONTWRITEBYTECODE=1

[ -x "$GO_BIN" ] || { printf 'Go 工具链不可用。\n' >&2; exit 1; }
[ -x "$FNPACK_BIN" ] || { printf 'fnpack 工具不可用。\n' >&2; exit 1; }
mkdir -p "$ROOT/.local/fnos-build"
BUILD_DIR=$(mktemp -d "$ROOT/.local/fnos-build/build-XXXXXXXX")
PACKAGE_DIR="$BUILD_DIR/package"
mkdir -p "$PACKAGE_DIR"
cp -R "$ROOT/packaging/fnos/package/." "$PACKAGE_DIR/"
mkdir -p "$PACKAGE_DIR/app/bin"

cd "$ROOT"
npm --prefix web run build
cp -R web/dist "$PACKAGE_DIR/app/web"
env GOOS=linux GOARCH=amd64 GOAMD64=v1 CGO_ENABLED=0 \
    "$GO_BIN" build -trimpath -buildvcs=false -ldflags='-s -w' \
    -o "$PACKAGE_DIR/app/bin/stillecho" ./cmd/stillecho
python3 packaging/fnos/metadata.py "$ROOT" "$PACKAGE_DIR/app/build-info.json"
"$GO_BIN" version -m "$PACKAGE_DIR/app/bin/stillecho" > "$BUILD_DIR/go-build-info.txt"
chmod 755 "$PACKAGE_DIR/app/bin/stillecho" "$PACKAGE_DIR"/cmd/*

cd "$BUILD_DIR"
"$FNPACK_BIN" build --directory "$PACKAGE_DIR" --nosign | tee fnpack.log
# fnpack 的格式校验失败也可能返回 0，必须检查新目录中是否实际产出包。
test -s stillecho-test.fpk
VERSION=$(awk -F= '{ gsub(/[[:space:]]/, "", $1); if ($1 == "version") {
    gsub(/[[:space:]]/, "", $2); print $2 } }' "$PACKAGE_DIR/manifest")
ARTIFACT="stillecho-test-$VERSION-linux-amd64.fpk"
mv stillecho-test.fpk "$ARTIFACT"
python3 "$ROOT/packaging/fnos/verify.py" "$BUILD_DIR/$ARTIFACT" > verification.json
shasum -a 256 "$ARTIFACT" > "$ARTIFACT.sha256"
printf '%s\n' "$BUILD_DIR/$ARTIFACT"
cat "$ARTIFACT.sha256"
