#!/usr/bin/env bash
# The next version the commits suggest.
#
#   scripts/release/version.sh  -> prints the next tag, or NOTHING when there is
#                                  nothing to release
#
# `just deploy` offers it and a person confirms or types another; CI uses it
# only when a release arrives untagged (a hotfix merged on GitHub).
#
# Conventional Commits decide the bump:
# `BREAKING CHANGE` or `type!:` bumps major, `feat:` minor, `fix:` and `perf:`
# patch.
#
# The series starts at `v1.0.0`, not 0.x: real instances already depend on it.
# `v0-plane-as-record` is a NAMED tag (the archive of an older implementation),
# not version 0 of this one.
#
# Silent on purpose when there is nothing: `docs:`, `chore:` and `style:` do not
# change the binary, and a release that changes nothing teaches people to ignore
# releases.
set -euo pipefail
cd "$(dirname "$0")/../.."

# The pattern has all three numbers: `v[0-9]*` would also match
# `v0-plane-as-record`, which is a named tag, not a version.
last="$(git describe --tags --abbrev=0 --match 'v[0-9]*.[0-9]*.[0-9]*' 2>/dev/null || true)"

range="HEAD"
[[ -n "$last" ]] && range="$last..HEAD"

# The body too: the convention puts `BREAKING CHANGE:` there.
log="$(git log --format='%s%n%b%n--' "$range" 2>/dev/null || true)"
[[ -z "$log" ]] && exit 0

bump=""
while IFS= read -r line; do
  case "$line" in
    *"BREAKING CHANGE"*) bump="major" ;;
  esac
  # `type(scope)!: …` and `type!: …`
  if [[ "$line" =~ ^[a-z]+(\([^\)]+\))?\!: ]]; then bump="major"; fi
  if [[ -z "$bump" || "$bump" == "patch" ]]; then
    if [[ "$line" =~ ^feat(\([^\)]+\))?: ]]; then bump="minor"; fi
  fi
  if [[ -z "$bump" ]]; then
    if [[ "$line" =~ ^(fix|perf)(\([^\)]+\))?: ]]; then bump="patch"; fi
  fi
done <<< "$log"

[[ -z "$bump" ]] && exit 0

# The first release is 1.0.0 whatever the commit says: there is nothing to bump
# from.
if [[ -z "$last" ]]; then
  echo "v1.0.0"
  exit 0
fi

if [[ "$last" =~ ^v([0-9]+)\.([0-9]+)\.([0-9]+)$ ]]; then
  ma="${BASH_REMATCH[1]}"; mi="${BASH_REMATCH[2]}"; pa="${BASH_REMATCH[3]}"
  case "$bump" in
    major) echo "v$(( ma + 1 )).0.0" ;;
    minor) echo "v${ma}.$(( mi + 1 )).0" ;;
    patch) echo "v${ma}.${mi}.$(( pa + 1 ))" ;;
  esac
  exit 0
fi

# A tag this script cannot read fails loudly instead of being guessed at:
# releasing on top of a series it does not understand skips or reuses a number.
echo "cannot read the last tag: $last" >&2
exit 1
