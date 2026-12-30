#!/usr/bin/env bash
# Run the real window under a private X display, D-Bus and dconf database.
# Use a disposable user session. Never point this script at a live profile.
set -euo pipefail
cd "$(dirname "$0")/.."
bin=$(realpath "${LUMA_BIN:-build/luma}")
test -x "$bin"
for cmd in dbus-run-session xvfb-run xdotool gsettings dconf timeout; do command -v "$cmd" >/dev/null; done
home=$(mktemp -d)
trap 'rm -rf -- "$home"' EXIT
export HOME="$home" XDG_RUNTIME_DIR="$home/runtime" XDG_CONFIG_HOME="$home/.config"
export XDG_CACHE_HOME="$home/.cache" XDG_DATA_HOME="$home/.local/share" XDG_CURRENT_DESKTOP=GNOME
mkdir -m700 "$XDG_RUNTIME_DIR" "$XDG_CONFIG_HOME"
unset DBUS_SESSION_BUS_ADDRESS DBUS_STARTER_ADDRESS WAYLAND_DISPLAY DCONF_PROFILE GSETTINGS_BACKEND
export GDK_BACKEND=x11 NO_AT_BRIDGE=1
timeout 90 dbus-run-session -- xvfb-run -a -s '-screen 0 1280x920x24' bash -seu -- "$bin" <<'SMOKE'
bin=$1
dir="$HOME/conf"
schema=org.gnome.system.proxy
gsettings set "$schema" mode "'auto'"
gsettings set "$schema.http" host "'before.invalid'"
gsettings set "$schema.http" port 3333
gsettings set "$schema.http" use-authentication true
gsettings set "$schema" ignore-hosts "['localhost','*.invalid']"
gsettings set "$schema" autoconfig-url "'https://before.invalid/pac'"
start() {
    "$bin" -dir "$dir" &
    pid=$!
    id=$(timeout 20 xdotool search --sync --onlyvisible --name '^Luma$' | head -1)
    test -n "$id"
    xdotool windowfocus "$id"
    "$bin" -dir "$dir"
    # Default layout, 1100x760, switch center in the GNOME toggle.
    sleep 4
    xdotool mousemove --window "$id" 598 528 click 1
    for _ in {1..80}; do
        if [[ $(gsettings get "$schema" mode) == "'manual'" ]]; then break; fi
        sleep .2
    done
    test "$(gsettings get "$schema" mode)" = "'manual'"
    for scheme in http https socks; do
        test "$(gsettings get "$schema.$scheme" host)" = "'127.0.0.1'"
        test "$(gsettings get "$schema.$scheme" port)" = 7890
    done
    test "$(gsettings get "$schema.http" use-authentication)" = false
    test -f "$dir/proxy-restore.json"
}
stop() {
    xdotool key ctrl+q
    wait "$pid"
    test ! -e "$dir/proxy-restore.json"
    test "$(gsettings get "$schema" ignore-hosts)" = "['localhost', '*.invalid']"
    test "$(gsettings get "$schema" autoconfig-url)" = "'https://before.invalid/pac'"
}
start
stop
test "$(gsettings get "$schema" mode)" = "'auto'"
test "$(gsettings get "$schema.http" host)" = "'before.invalid'"
test "$(gsettings get "$schema.http" port)" = 3333
test "$(gsettings get "$schema.http" use-authentication)" = true
start
gsettings set "$schema" mode "'none'"
stop
test "$(gsettings get "$schema" mode)" = "'none'"
echo "Linux GTK launch, second instance, GNOME lease, restoration and external edits OK"
SMOKE
