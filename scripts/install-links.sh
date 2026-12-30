#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
bin="$PWD/luma"
if [[ ! -x "$bin" ]]; then bin="$PWD/../build/luma"; fi
[[ -x "$bin" ]] || { echo '请将脚本放在 luma 可执行文件旁。'; exit 1; }
case "$bin" in *['"$`%\']*|*$'\n'*) echo '请换用不含特殊符号的安装路径'; exit 1;; esac
apps="${XDG_DATA_HOME:-$HOME/.local/share}/applications"
mkdir -p "$apps"
cat > "$apps/app.luma.client.desktop" <<EOF
[Desktop Entry]
Type=Application
Name=Luma
Exec="$bin" -import %u
NoDisplay=true
Terminal=false
MimeType=x-scheme-handler/luma;x-scheme-handler/clash;
EOF
if command -v update-desktop-database >/dev/null; then update-desktop-database "$apps"; fi
for scheme in luma clash; do
 if ! xdg-mime query default "x-scheme-handler/$scheme" | grep -q .; then
  xdg-mime default app.luma.client.desktop "x-scheme-handler/$scheme"
 fi
done
echo 'Luma 链接入口已注册。其他客户端的默认关联保持不变。'
