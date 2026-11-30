#!/usr/bin/env bash
# Release notes, written by the commits in the release.
#
#   scripts/release/notes.sh [previous-tag]
#
# Grouped by type with each subject kept intact: only the prefix is stripped.
# GitHub release notes are the changelog; there is no hand-written one.
#
# A release that needs words for people (a major one: what changed for them,
# what is still switched off, what to do before updating) may carry an intro
# in `scripts/release/intro/<version>.md`; it goes above the generated list.
# The version is RELEASE_VERSION when the caller knows it (CI, which may be
# finishing a tag), otherwise the next one from the commits.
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

version="${RELEASE_VERSION:-$(scripts/release/version.sh || true)}"
intro="scripts/release/intro/${version}.md"
if [[ -n "$version" && -f "$intro" ]]; then
  cat "$intro"
  echo
  echo "## Every change"
  echo
fi

breaking="$(git log --format='%s%n%b%n--' "$range" | sed -nE 's/^BREAKING CHANGE: (.*)/- \1/p')"
if [[ -n "$breaking" ]]; then
  echo "### Breaking"
  echo
  echo "$breaking"
  echo
  echo "This is a self-hosted binary, so what can hurt is your database and your"
  echo "agents: a migration that cannot be undone, or an MCP tool that is gone."
  echo "Back up before updating."
  echo
fi

section "New" "feat"
section "Fixed" "fix|perf"
section "Internal" "refactor|build|ci|test"

# The FIRST release has no previous tag, so it says nothing rather than invent one.
if [[ -n "$last" ]]; then
  echo "Since \`$last\`."
fi

# Explicit, for the same reason: the last command is the exit code, and having
# nothing to say is success.
exit 0
