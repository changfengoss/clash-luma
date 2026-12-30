#!/bin/sh
# Convenience launcher for developers building from source.
set -eu
cd "$(dirname "$0")/.."
exec /usr/bin/open build/desktop/macos/Luma.app
