#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
mkdir -p build
work=$(mktemp -d "$PWD/build/recovery.XXXXXX")
trap 'rm -rf -- "$work"' EXIT
javac --release 8 -d "$work" android/app/src/main/java/app/luma/client/{RecoveryPolicy,UpdatePolicy}.java \
    android/app/src/test/java/app/luma/client/UpdatePolicyTest.java \
    android/app/src/test/java/app/luma/client/RecoveryPolicyTest.java
java -ea -cp "$work" app.luma.client.RecoveryPolicyTest
java -ea -cp "$work" app.luma.client.UpdatePolicyTest
