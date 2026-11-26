#!/bin/bash
# icns.sh <icon.png> <out.icns>: a multi-resolution macOS icon from one square
# PNG (1024 px). Used by build.sh and by `just dev desktop`.
set -euo pipefail
src="$1"; out="$2"
tmp="$(mktemp -d)"; trap 'rm -rf "$tmp"' EXIT
iconset="$tmp/AppIcon.iconset"; mkdir -p "$iconset"
for s in 16 32 128 256 512; do
  sips -z "$s" "$s"             "$src" --out "$iconset/icon_${s}x${s}.png"    >/dev/null
  sips -z "$((s*2))" "$((s*2))" "$src" --out "$iconset/icon_${s}x${s}@2x.png" >/dev/null
done
iconutil -c icns "$iconset" -o "$out"
