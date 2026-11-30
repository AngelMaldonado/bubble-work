#!/usr/bin/env bash
# Generates 3D icons with Codex CLI's image tool, in the app's pattern, then
# verifies them.
#
#   generate.sh <spec.md> <out-dir> [extra-reference.png ...]
#
# <spec.md> lists the icons: names and what each variant shows (see SKILL.md).
# <out-dir> is a scratch directory (never the repo): the icons land in
# <out-dir>/icons, Codex's log in <out-dir>/codex.log. Extra references (an
# icon of the same family already made) keep a series consistent.
set -euo pipefail

here="$(cd "$(dirname "$0")" && pwd)"
root="$(git -C "$here" rev-parse --show-toplevel)"
[[ $# -ge 2 ]] || { sed -n '2,11p' "$0"; exit 2; }
spec="$1"; out="$2"; shift 2
[[ -f "$spec" ]] || { echo "no spec at $spec" >&2; exit 2; }
case "$(cd "$(dirname "$out")" 2>/dev/null && pwd)/" in
  "$root"/*) echo "the out dir must be outside the repo: Codex writes freely in it" >&2; exit 2 ;;
esac
command -v codex >/dev/null || { echo "codex CLI not found" >&2; exit 1; }
# Read the whole list first: under pipefail, grep -q closing the pipe early
# would make codex die of SIGPIPE and the check fail while the feature is on.
features=$(codex features list 2>/dev/null || true)
grep -Eq '^image_generation +[a-z ]+ +true' <<<"$features" ||
  { echo "Codex's image_generation feature is off: codex features list" >&2; exit 1; }

mkdir -p "$out/refs" "$out/icons"
for r in calendar-clay calendar-color calendar-tint numbers-tint bubble-tint; do
  cp "$root/frontend/public/i3d/$r.png" "$out/refs/"
done
for x in "$@"; do cp "$x" "$out/refs/"; done

refs=()
for r in "$out"/refs/*.png; do refs+=(-i "$r"); done
prompt="$(cat "$here/style.md")

$(cat "$spec")"

echo "generating in $out (log: $out/codex.log); this takes minutes"
# -s workspace-write: Codex writes only in $out. `--` ends the -i list, which
# takes several values. `< /dev/null`: with stdin open, codex exec waits for
# more input forever ("Reading additional input from stdin...").
if ! codex exec -s workspace-write --skip-git-repo-check -C "$out" "${refs[@]}" -- "$prompt" \
    < /dev/null > "$out/codex.log" 2>&1; then
  tail -20 "$out/codex.log"
  exit 1
fi
python3 -I "$here/verify.py" "$out/icons"
