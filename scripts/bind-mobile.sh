#!/usr/bin/env bash
# gomobile rewrites local module replacements to absolute paths, including in
# runtime/debug.ReadBuildInfo. Bind from a private, non-identifying source tree.
set -euo pipefail
cd "$(dirname "$0")/.."
target=$1
output=$2
case "$output" in /*) ;; *) output="$PWD/$output" ;; esac
scratch=$(mktemp -d /tmp/luma-bind.XXXXXXXX)
trap 'rm -rf -- "$scratch"' EXIT
PYTHONPATH=scripts python3 - "$scratch" <<'PY'
from pathlib import Path
import shutil
import sys
from artifacts import source_inputs
root = Path.cwd()
for src in source_inputs(root):
    rel = src.relative_to(root)
    if rel.parts[0] in {"go.mod", "go.sum", "internal", "mobile", "third_party"}:
        dest = Path(sys.argv[1]) / rel
        dest.parent.mkdir(parents=True, exist_ok=True)
        shutil.copyfile(src, dest)
PY
mkdir "$scratch/tmp"
export TMPDIR="$scratch/tmp" GOWORK=off
cd "$scratch"
case "$target" in
    ios) gomobile bind -trimpath -target=ios/arm64 -iosversion=16.0 -tags=with_low_memory,no_easytier,no_zerotier -ldflags="-s -w" -o "$output" ./mobile ;;
    android) gomobile bind -trimpath -target=android/arm64,android/arm,android/amd64 -androidapi 26 -ldflags="-s -w -extldflags=-Wl,-z,max-page-size=16384" -o "$output" ./mobile ;;
    *) exit 2 ;;
esac
