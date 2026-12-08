#!/usr/bin/env bash
# The checks.
#
#   scripts/check.sh fast   tidy, gofmt, vet, Go tests, fury receiver test,
#                           svelte-check, frontend tests. Seconds, not minutes:
#                           what `just test` and the pre-commit hook run.
#   scripts/check.sh all    fast, then build and the live suite. What CI gates.
#   scripts/check.sh live   only the live suite (scripts/test.sh), after a build.
#
# No argument means `all`, so a CI step that just calls this script gets the
# full gate.
# shellcheck source=./env.sh
. "$(dirname "$0")/env.sh"

mode="${1:-all}"
case "$mode" in
  fast|all) ;;
  live) scripts/build.sh; exec scripts/test.sh ;;
  *) echo "usage: just test [all|live]" >&2; exit 2 ;;
esac

# Run tidy and REFUSE if it changed anything, rather than tidying silently. A
# pre-commit hook that edits go.mod after the files are staged would commit the
# untidy version while the working tree holds the fixed one.
echo "==> go mod tidy"
before="$(cat go.mod go.sum 2>/dev/null | shasum)"
go mod tidy
after="$(cat go.mod go.sum 2>/dev/null | shasum)"
if [[ "$before" != "$after" ]]; then
  echo "go.mod/go.sum were not tidy. They have been fixed — stage them and run again." >&2
  exit 1
fi

echo "==> gofmt"
# go.mod's toolchain's own gofmt, not whichever is on the PATH: its output
# changes between patch releases. The tree's Go files: tracked or new, not
# ignored (agent worktrees under .claude/ are not this tree), and still on
# disk (a deleted one is not checked).
unformatted="$(git ls-files -z --cached --others --exclude-standard -- '*.go' |
  while IFS= read -r -d '' f; do [[ -e "$f" ]] && printf '%s\0' "$f"; done |
  xargs -0 "$(go env GOROOT)/bin/gofmt" -l || true)"
if [[ -n "$unformatted" ]]; then
  echo "not gofmt'd:"; echo "$unformatted"; exit 1
fi

echo "==> go vet"; go vet ./...

# The UI is checked when the toolchain is present, and skipped (loudly) when it
# is not, so a Go-only contributor can still run the checks on a fresh clone.
# CI always installs it.
if [[ -d frontend/node_modules ]]; then
  echo "==> svelte-check"
  (cd frontend && bun run check && bun test tests) || exit 1
else
  echo "==> svelte-check (skipped: frontend/node_modules missing — \`just dev install\`)"
fi

# The terminal pipelines' pure parts (`just dev`, `just deploy`): no dependencies.
if command -v bun >/dev/null 2>&1; then
  echo "==> pipeline script tests"
  bun test scripts/lib scripts/release || exit 1
fi

if [[ "$mode" == fast ]]; then
  echo "==> simulated fury gateway"
  PYTHONDONTWRITEBYTECODE=1 python3 scripts/lab/test_fury_receiver.py || exit 1
  echo "==> go test"
  go test ./...
  exit 0
fi

# `all`: the live suite runs the fury receiver test and `go test -race` itself.
echo "==> build"; scripts/build.sh
scripts/test.sh
