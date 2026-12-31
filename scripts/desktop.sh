#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
export CGO_ENABLED=0
out=build/desktop
target=${1:-all}
case "$target" in
    all|windows|macos) ;;
    *) echo "Usage: bash scripts/desktop.sh [windows|macos|all]" >&2; exit 2 ;;
esac
if [[ "$target" != macos ]]; then
    mkdir -p "$out/windows"
    GOOS=windows GOARCH=amd64 go build -trimpath -buildvcs=false -ldflags="-s -w -H=windowsgui" -o "$out/windows/Luma.exe" ./cmd/luma
fi
if [[ "$target" == windows ]]; then
    exit 0
fi
app="$out/macos/Luma.app/Contents"
mkdir -p "$app/MacOS" "$app/Resources" "$out/slices"
if [[ -z "${LIPO:-}" ]]; then
    LIPO=$(command -v lipo || command -v llvm-lipo || true)
fi
if [[ -z "$LIPO" ]]; then
    echo '请安装 lipo 或 llvm-lipo，并通过 LIPO 指定工具路径' >&2
    exit 1
fi
for arch in arm64 amd64; do
    GOOS=darwin GOARCH="$arch" go build -trimpath -buildvcs=false -ldflags="-s -w" -o "$out/slices/Luma-$arch" ./cmd/luma
done
"$LIPO" -create "$out/slices/Luma-arm64" "$out/slices/Luma-amd64" -output "$app/MacOS/Luma"
chmod 755 "$out/macos/Luma.app" "$app" "$app/MacOS" "$app/Resources" "$app/MacOS/Luma"
install -m 644 desktop/Info.plist "$app/Info.plist"
install -m 644 desktop/Luma.icns "$app/Resources/Luma.icns"
"$LIPO" -archs "$app/MacOS/Luma"
if [[ "$(uname -s)" == Darwin ]]; then
    codesign --force --sign - "$out/macos/Luma.app"
    codesign --verify --strict "$out/macos/Luma.app"
fi
