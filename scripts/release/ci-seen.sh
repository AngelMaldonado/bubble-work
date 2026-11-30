#!/usr/bin/env bash
# Has this tree already passed `scripts/check.sh` in CI?
#
# Writes `tree`, `ref` (where the mark lives) and `hit=1` to $GITHUB_OUTPUT if
# the mark exists and points at a commit with THIS tree. CI leaves the mark on
# success by pushing `HEAD` to `refs/ci/check/<tree>`: a ref a normal clone does
# not fetch, on the same remote as the code, that a push to main can read even
# if a PR wrote it.
set -euo pipefail

tree="$(git rev-parse 'HEAD^{tree}')"
ref="refs/ci/check/$tree"
hit=0

if marked="$(git ls-remote --exit-code origin "$ref" 2>/dev/null | cut -f1)" && [[ -n "$marked" ]]; then
  # Existing is not enough: check that the marked commit really has this tree.
  # A ref with the right name pointing at something else is not a check that
  # passed.
  if git fetch --quiet --no-tags origin "$ref" &&
     [[ "$(git rev-parse 'FETCH_HEAD^{tree}')" == "$tree" ]]; then
    hit=1
    echo "tree $tree already passed the check at $marked; not repeating it"
  fi
fi

[[ "$hit" == 1 ]] || echo "tree $tree has not passed the check yet"

{
  echo "tree=$tree"
  echo "ref=$ref"
  echo "hit=$hit"
} >> "${GITHUB_OUTPUT:-/dev/stdout}"
