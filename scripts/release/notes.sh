#!/usr/bin/env bash
# Release notes, written by the commits in the release.
#
#   scripts/release/notes.sh [previous-tag]
#
# Grouped by type with each subject kept intact: only the prefix is stripped.
# GitHub release notes are the changelog; there is no hand-written one.
set -euo pipefail
cd "$(dirname "$0")/../.."

last="${1:-$(git describe --tags --abbrev=0 --match 'v[0-9]*.[0-9]*.[0-9]*' 2>/dev/null || true)}"
range="HEAD"
[[ -n "$last" ]] && range="$last..HEAD"

# `if`, not `[[ … ]] && { … }`: under `set -e` a function whose LAST command is
# a false `[[ ]]` returns 1 and kills the script. An empty section (no `fix:` in
# this release, say) is normal, and it once aborted a whole release.
section() { # $1 title, $2 regex of types
  local body
  body="$(git log --format='%s' "$range" | sed -nE "s/^($2)(\([^)]+\))?!?: (.*)/- \3/p")"
  if [[ -n "$body" ]]; then
    echo "### $1"
    echo
    echo "$body"
    echo
  fi
}

breaking="$(git log --format='%s%n%b%n--' "$range" | sed -nE 's/^BREAKING CHANGE: (.*)/- \1/p')"
if [[ -n "$breaking" ]]; then
  echo "### Rompe algo"
  echo
  echo "$breaking"
  echo
  echo "Esto es un binario autoalojado, así que lo que puede doler es tu base de"
  echo "datos y tus agentes: una migración que no se puede revertir, o una tool de"
  echo "MCP que desapareció. Haz una copia antes de actualizar."
  echo
fi

section "Nuevo" "feat"
section "Arreglado" "fix|perf"
section "Por dentro" "refactor|build|ci|test"

# The FIRST release has no previous tag, so it says nothing rather than invent one.
if [[ -n "$last" ]]; then
  echo "Desde \`$last\`."
fi

# Explicit, for the same reason: the last command is the exit code, and having
# nothing to say is success.
exit 0
