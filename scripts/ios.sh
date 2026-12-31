#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
export PATH="$(go env GOPATH)/bin:$PATH"
go install golang.org/x/mobile/cmd/gobind golang.org/x/mobile/cmd/gomobile
bash scripts/bind-mobile.sh ios ios/Mobile.xcframework
(cd ios && xcodegen generate)
