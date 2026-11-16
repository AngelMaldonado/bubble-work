#!/usr/bin/env bash
# Installs verified icons into frontend/public/i3d and says whether each name
# is registered in frontend/src/lib/icons.ts.
#
#   install.sh <dir> [replace]
#
# Refuses icons that fail verify.py, and refuses to overwrite an existing icon
# unless `replace` is given.
set -euo pipefail

here="$(cd "$(dirname "$0")" && pwd)"
root="$(git -C "$here" rev-parse --show-toplevel)"
[[ $# -ge 1 ]] || { sed -n '2,9p' "$0"; exit 2; }
dir="$1"; replace="${2:-}"
dest="$root/frontend/public/i3d"
icons_ts="$root/frontend/src/lib/icons.ts"

python3 -I "$here/verify.py" "$dir" || { echo; echo "not installed: fix what verify.py says first" >&2; exit 1; }

if [[ "$replace" != replace ]]; then
  clash=()
  for f in "$dir"/*.png; do [[ -e "$dest/$(basename "$f")" ]] && clash+=("$(basename "$f")"); done
  if (( ${#clash[@]} )); then
    echo "already in public/i3d: ${clash[*]}" >&2
    echo "pass \`replace\` to overwrite them" >&2
    exit 1
  fi
fi
cp "$dir"/*.png "$dest/"
echo "copied $(ls "$dir"/*.png | wc -l | tr -d ' ') files to frontend/public/i3d"

missing=()
for name in $(ls "$dir"/*.png | xargs -n1 basename | sed -E 's/-(clay|color|tint)\.png$//' | sort -u); do
  grep -q "'$name'" "$icons_ts" || missing+=("'$name'")
done
if (( ${#missing[@]} )); then
  echo
  echo "not in ICONS yet (frontend/src/lib/icons.ts), add:"
  (IFS=', '; echo "  ${missing[*]},")
  exit 1
fi
echo "every name is in ICONS: use <Icon of=\"name\" tint />"
