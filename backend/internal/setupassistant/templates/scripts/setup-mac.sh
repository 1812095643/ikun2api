#!/bin/bash
set -euo pipefail
action=${1:-start}
case "$action" in start|check) ;; *) exit 2 ;; esac
# Only check application bundles. Never inspect browser profiles or agent credentials.
has_app() {
  local root binary
  for root in /Applications "$HOME/Applications"; do
    for binary in "$root/$1.app/Contents/MacOS/"*; do
      if [[ -f "$binary" && -x "$binary" ]]; then return 0; fi
    done
  done
  return 1
}
client=missing
if has_app 'CC Switch' || has_app 'CC-Switch' || has_app 'CCSwitch'; then client=ccswitch
elif has_app magpie || has_app Magpie; then client=magpie
fi
echo "client=$client"
[[ "$action" == start ]] || exit 0
if [[ "$client" == missing ]]; then
  url='https://github.com/farion1231/cc-switch/releases/download/v4.0.59/CC-Switch-v4.0.59-macOS.dmg'
  digest=29b20f82c0ea21bad40c85b0400cb946ea74ec2aa43e67e7deaa965e88262062
  mkdir -p "$HOME/Downloads"
  folder=$(mktemp -d "$HOME/Downloads/CC-Switch.XXXXXXXX")
  target="$folder/CC-Switch.dmg"
  if ! curl --proto '=https' --proto-redir '=https' --fail --location --silent --show-error --max-time 300 "$url" -o "$target" ||
     [[ "$(shasum -a 256 "$target" | cut -d ' ' -f 1)" != "$digest" ]]; then
    rm -f "$target"
    echo '下载或校验失败，请从 https://github.com/farion1231/cc-switch/releases/latest 安装后再运行。' >&2
    exit 1
  fi
  open "$target"
  echo '请把 CC Switch 拖入应用程序并打开，确认后再导入。'
  client=ccswitch
fi
open "@@START@@&client=$client"
