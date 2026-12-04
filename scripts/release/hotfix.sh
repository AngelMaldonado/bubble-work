#!/usr/bin/env bash
# Fix what is released without touching work in progress on `wip`.
#
#   scripts/release/hotfix.sh start   -> the `hotfix` worktree (../bubble-work-hotfix),
#                                        clean and on origin/main
#   scripts/release/hotfix.sh ship    -> push `hotfix` and open (or show) the PR to main
#
# The whole path:
#
#   start ─▶ `fix:` commits ─▶ ship ─▶ PR hotfix→main (check) ─▶ merge
#         ─▶ release (CI) ─▶ PR main→wip (CI, backmerge.yml) ─▶ merge when convenient
#
# A worktree, not `git switch` in the same directory: work in progress on `wip`
# is neither stashed nor moved.
#
# The worktree gets its own `.env` with other ports and another tmux session, so
# `just dev` and the commit hook can run in both at once.
set -euo pipefail

main_wt="$(git worktree list --porcelain | awk 'NR==1 {print $2}')"
default_wt="$(dirname "$main_wt")/$(basename "$main_wt")-hotfix"

# Where `hotfix` is checked out right now, if anywhere.
hotfix_wt() {
  git worktree list --porcelain |
    awk '/^worktree / {wt=$2} /^branch refs\/heads\/hotfix$/ {print wt}'
}

die() { echo "hotfix: $*" >&2; exit 1; }

# Has what `hotfix` carries over main landed? Judged by a merged PR with THIS
# tip, not by ancestry: a squash leaves the commits out of main even though the
# fix is in.
landed() {
  local tip; tip="$(git rev-parse hotfix)"
  [[ -z "$(git rev-list origin/main..hotfix)" ]] && return 0
  command -v gh >/dev/null 2>&1 || return 1
  [[ "$(gh pr list --head hotfix --base main --state merged \
         --json headRefOid --jq "map(select(.headRefOid == \"$tip\")) | length")" -gt 0 ]]
}

start() {
  git fetch --quiet origin main
  local wt; wt="$(hotfix_wt)"

  if [[ -z "$wt" ]]; then
    if git show-ref --verify --quiet refs/heads/hotfix; then
      landed || die "the hotfix branch has commits that are not on main; close it by hand before starting another"
      git worktree add "$default_wt" hotfix
    else
      # No upstream: a bare `git push` has nowhere to go, least of all main.
      # `ship` sets the upstream to origin/hotfix.
      git worktree add --no-track -b hotfix "$default_wt" origin/main
    fi
    wt="$default_wt"
  fi

  [[ -z "$(git -C "$wt" status --porcelain)" ]] ||
    die "$wt has uncommitted changes; finish or discard them first"
  landed || die "hotfix has commits that have not reached main: \`just deploy hotfix ship\`, or discard them by hand"

  git -C "$wt" reset --quiet --hard origin/main

  # Other ports and another tmux session. Written once: if it exists, it
  # belongs to whoever edited it.
  if [[ ! -f "$wt/.env" ]]; then
    {
      [[ -f "$main_wt/.env" ]] && grep -v -E '^BUBBLE_(HTTP|UI_PORT|TMUX|TEST_PORT)=' "$main_wt/.env"
      printf '\n# ---- hotfix worktree: do not collide with %s ----\n' "$main_wt"
      echo "BUBBLE_HTTP=127.0.0.1:8091"
      echo "BUBBLE_UI_PORT=5174"
      echo "BUBBLE_TMUX=bubble-hotfix"
      echo "BUBBLE_TEST_PORT=8109"
      echo "BUBBLE_DEV_DESKTOP=0"   # one BubbleBar Dev: the main worktree's
    } > "$wt/.env"
    chmod 600 "$wt/.env"
  fi

  # Without node_modules the hook skips svelte-check; CI does not.
  if [[ ! -d "$wt/frontend/node_modules" ]] && command -v bun >/dev/null 2>&1; then
    (cd "$wt/frontend" && bun install --frozen-lockfile)
  fi

  echo "hotfix at $(git -C "$wt" log --oneline -1)"
  echo "  cd $wt"
}

ship() {
  local wt; wt="$(hotfix_wt)"
  [[ -n "$wt" ]] || die "no hotfix worktree: \`just deploy hotfix start\`"
  [[ -z "$(git -C "$wt" status --porcelain)" ]] || die "$wt has uncommitted changes"

  git fetch --quiet origin main
  [[ -n "$(git rev-list origin/main..hotfix)" ]] || die "hotfix has nothing on top of main"

  # Say what the release will do before opening the PR: a hotfix written as
  # `chore:` merges and releases nothing.
  local next; next="$(cd "$wt" && scripts/release/version.sh || true)"
  if [[ -n "$next" ]]; then
    echo "on merge, CI releases $next"
  else
    echo "on merge, CI releases NOTHING: no commit is fix:/perf:/feat:/breaking"
  fi

  # `--force-with-lease`: `start` rebuilds the branch on main, so origin/hotfix
  # may carry the previous hotfix's history. It is overwritten only if it is
  # what was seen last time.
  git -C "$wt" push --force-with-lease -u origin hotfix

  local url; url="$(gh pr list --head hotfix --base main --state open --json url --jq '.[0].url')"
  if [[ -n "$url" ]]; then
    echo "PR already open: $url"
  else
    (cd "$wt" && gh pr create --base main --head hotfix --fill)
  fi
}

case "${1:-}" in
  start) start ;;
  ship)  ship ;;
  *) echo "usage: just deploy hotfix start|ship" >&2; exit 2 ;;
esac
