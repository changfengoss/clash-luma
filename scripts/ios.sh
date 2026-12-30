#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
export PATH="$(go env GOPATH)/bin:$PATH"
go install golang.org/x/mobile/cmd/gobind golang.org/x/mobile/cmd/gomobile
gomobile bind -target=ios/arm64 -iosversion=16.0 -tags=with_low_memory,no_easytier,no_zerotier -ldflags="-s -w" -o ios/Mobile.xcframework ./mobile
(cd ios && xcodegen generate)
