#!/usr/bin/env bash
# 打包 InkFlow Studio：单二进制 + 用户说明，产出 dist/ 下的压缩包。
# 用法: ./scripts/package.sh            # 三个平台
#       VER=0.2.0 ./scripts/package.sh  # 指定版本
set -euo pipefail
cd "$(dirname "$0")/.."

VER="${VER:-$(git describe --tags --always --dirty 2>/dev/null || echo dev)}"
OUT="dist"
rm -rf "$OUT"
mkdir -p "$OUT"

build() {
  local os="$1" arch="$2" ext=""
  [ "$os" = "windows" ] && ext=".exe"
  local dir="$OUT/inkflow-studio-$VER-$os-$arch"
  mkdir -p "$dir"
  echo "  building $os/$arch ..."
  CGO_ENABLED=0 GOOS="$os" GOARCH="$arch" \
    go build -trimpath -ldflags "-s -w -X main.version=$VER" -o "$dir/inkflow$ext" ./cmd/inkflow
  cp packaging/README.txt "$dir/README.txt"
  python3 - "$OUT" "inkflow-studio-$VER-$os-$arch" <<'PY'
import os, sys, zipfile
out, name = sys.argv[1], sys.argv[2]
base = os.path.join(out, name)
with zipfile.ZipFile(os.path.join(out, name + ".zip"), "w", zipfile.ZIP_DEFLATED) as z:
    for f in sorted(os.listdir(base)):
        z.write(os.path.join(base, f), os.path.join(name, f))
PY
  rm -rf "$dir"
}

build linux amd64
build windows amd64
build darwin arm64

echo ""
echo "  产物:"
ls -lh "$OUT"/*.zip | awk '{print "   "$9"  "$5}'
