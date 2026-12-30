#!/usr/bin/env bash
# Install a launcher for this extracted folder. No privilege or protocol claims.
set -euo pipefail
cd "$(dirname "$0")"
bin="$PWD/luma"
test -x "$bin" || { echo "请在解压后的 Luma 文件夹中运行此脚本"; exit 1; }
case "$bin" in *['"$`%\']*|*$'\n'*|*$'\r'*) echo '请将 Luma 放在不含特殊符号的目录'; exit 1;; esac
share="${XDG_DATA_HOME:-$HOME/.local/share}"
entry="$share/applications/app.luma.client.Launcher.desktop"
if [[ -e "$entry" ]] && ! grep -Fxq 'X-Luma-Managed=true' "$entry"; then
    echo '已存在其他应用管理的快捷方式，未覆盖'; exit 1
fi
mkdir -p "$share/applications"
install -Dm644 mark.svg "$share/icons/hicolor/scalable/apps/app.luma.client.svg"
tmp=$(mktemp "$share/applications/.luma.XXXXXX")
trap 'rm -f -- "$tmp"' EXIT
{
    grep -vE '^(Exec|TryExec)=' app.luma.client.Launcher.desktop
    printf 'X-Luma-Managed=true\nExec="%s"\n' "$bin"
} > "$tmp"
chmod 644 "$tmp"
mv -fT "$tmp" "$entry"
echo "已创建应用菜单入口。请保留当前目录。"
