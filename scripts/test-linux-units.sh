#!/usr/bin/env bash
# Offline validation only. No host service is installed or started.
set -euo pipefail
cd "$(dirname "$0")/.."
root=$(mktemp -d)
trap 'rm -rf -- "$root"' EXIT
units="$root/usr/lib/systemd/system"
mkdir -p "$units" "$root/usr/bin" "$root/etc" "$root/run" "$root/verify"
cp desktop/luma-tun@.{service,socket} "$units/"
install -m755 "${LUMA_BIN:-build/luma}" "$root/usr/bin/luma"
printf '[Unit]\nDescription=Test socket target\n' >"$units/sockets.target"
systemctl --root="$root" enable luma-tun@1000.socket
link="$root/etc/systemd/system/sockets.target.wants/luma-tun@1000.socket"
test "$(readlink "$link")" = /usr/lib/systemd/system/luma-tun@.socket
systemctl --root="$root" disable luma-tun@1000.socket
test ! -L "$link"
# Use the user manager parser in unprivileged CI. Only the absolute
# executable path is relocated. Validate the original path independently.
grep -Fx 'ExecStart=/usr/bin/luma -tun-helper resident:%i' "$units/luma-tun@.service"
sed "s@^ExecStart=/usr/bin/luma @ExecStart=$root/usr/bin/luma @" "$units/luma-tun@.service" >"$root/verify/luma-tun@.service"
cp "$units/luma-tun@.socket" "$root/verify/"
XDG_RUNTIME_DIR="$root/run" SYSTEMD_UNIT_PATH="$root/verify:" systemd-analyze --user --man=no --generators=no verify luma-tun@1000.service luma-tun@1000.socket
echo "Systemd syntax and offline enable/disable passed"
