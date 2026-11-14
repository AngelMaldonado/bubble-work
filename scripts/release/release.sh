#!/usr/bin/env bash
# Publish what is on wip.
#
#   just release                     push wip, open (or reuse) the PR wip → main
#                                    and wait for its checks. Green: fast-forward
#                                    main to wip, wait for the release workflow
#                                    and print the version. Red: name the failing
#                                    job and stop; the PR stays open and the next
#                                    run reuses it.
#   just release preview             the version and notes that would be published
#   just release hotfix start|ship   fix what is released without touching wip
#
# main only ever fast-forwards to wip, so history stays linear and wip never
# diverges from main. The merge happens here, not in GitHub's button: every
# GitHub merge method writes a new commit.
set -euo pipefail
cd "$(dirname "$0")/../.."

die() { echo "release: $*" >&2; exit 1; }
say() { echo "==> $*"; }

case "${1:-}" in
  "") ;;
  preview)
    next="$(scripts/release/version.sh || true)"
    echo "next: ${next:-(nothing to release)}"
    scripts/release/notes.sh
    exit 0
    ;;
  hotfix) shift; exec scripts/release/hotfix.sh "$@" ;;
  *) echo "usage: just release [preview | hotfix start|ship]" >&2; exit 2 ;;
esac

command -v gh >/dev/null 2>&1 || die "gh is not installed"
gh auth status >/dev/null 2>&1 || die "gh is not signed in: gh auth login"
repo="$(gh repo view --json nameWithOwner -q .nameWithOwner)"

# ---- guards: stop before anything leaves this machine

branch="$(git branch --show-current)"
[[ "$branch" == wip ]] || die "releases go from wip; you are on ${branch:-a detached HEAD}"
if ! git diff --quiet || ! git diff --cached --quiet; then
  die "uncommitted changes: commit or stash them first"
fi
git fetch -q origin
git merge-base --is-ancestor origin/main HEAD ||
  die "main has commits wip lacks: git merge origin/main (or merge the open main → wip PR) first"
if git rev-parse -q --verify origin/wip >/dev/null && ! git merge-base --is-ancestor origin/wip HEAD; then
  die "origin/wip has commits this wip lacks: git pull first"
fi
sha="$(git rev-parse HEAD)"
[[ "$sha" != "$(git rev-parse origin/main)" ]] || die "main is already at wip: nothing to release"
next="$(scripts/release/version.sh)"
[[ -n "$next" ]] || die "nothing to release: no feat, fix or perf commit since the last tag (just release preview)"

# CI runs where the repository variable RUNS_ON says. On the self-hosted runner,
# a job waits forever if the runner is off, so say so now instead.
runner_online() {
  local runs_on
  runs_on="$(gh variable get RUNS_ON --repo "$repo" 2>/dev/null || true)"
  [[ "$runs_on" == *self-hosted* ]] || return 0
  [[ "$(gh api "repos/$repo/actions/runners" --jq '[.runners[] | select(.status == "online")] | length')" -gt 0 ]]
}
runner_online || die "the self-hosted runner is offline: start it on reko-3, or delete the RUNS_ON variable to use GitHub's runners"

# The failing steps of a workflow run, by job.
failed_steps() {
  gh run view "$1" --repo "$repo" --json jobs --jq '
    .jobs[] | select(.conclusion == "failure") | .name as $job | .url as $url
    | (.steps[] | select(.conclusion == "failure") | "  \($job) › \(.name)"), "  \($url)"'
}

# ---- the pull request

say "$next from ${sha:0:7}"
git push -q origin HEAD:refs/heads/wip

title="release $next"
body="$(scripts/release/notes.sh)"
pr="$(gh pr list --repo "$repo" --head wip --base main --state open --json number -q '.[0].number')"
if [[ -n "$pr" ]]; then
  gh pr edit "$pr" --repo "$repo" --title "$title" --body "$body" >/dev/null
  say "PR #$pr (reused)"
else
  url="$(gh pr create --repo "$repo" --base main --head wip --title "$title" --body "$body")"
  pr="${url##*/}"
  say "PR #$pr opened"
fi

# ---- wait for green or red

say "waiting for checks"
start=$SECONDS
while :; do
  elapsed=$((SECONDS - start))
  # Until GitHub has seen the push, the PR still reports the previous head.
  head="$(gh pr view "$pr" --repo "$repo" --json headRefOid -q .headRefOid)"
  lines=""
  if [[ "$head" == "$sha" ]]; then
    lines="$(gh pr checks "$pr" --repo "$repo" --json bucket,name,link \
      --jq '.[] | [.bucket, .name, .link] | @tsv' 2>/dev/null || true)"
  fi

  if [[ -z "$lines" ]]; then
    ((elapsed < 120)) || die "no check started on PR #$pr after 2 minutes: https://github.com/$repo/pull/$pr/checks"
  else
    red="$(awk -F'\t' '$1 == "fail" || $1 == "cancel" { print $3 }' <<<"$lines")"
    if [[ -n "$red" ]]; then
      echo "red:" >&2
      while IFS= read -r link; do
        run="$(sed -E 's#.*/runs/([0-9]+).*#\1#' <<<"$link")"
        failed_steps "$run" >&2 || echo "  $link" >&2
      done <<<"$red"
      die "fix it on wip and run just release again; PR #$pr stays open"
    fi
    awk -F'\t' '$1 == "pending" { found = 1 } END { exit !found }' <<<"$lines" || break
    if ((elapsed > 60)) && ! runner_online; then
      die "checks are queued and the self-hosted runner went offline; PR #$pr stays open"
    fi
  fi
  ((elapsed < 2700)) || die "checks still running after 45 minutes: https://github.com/$repo/pull/$pr/checks"
  sleep 10
done
say "green"

# ---- fast-forward main, then wait for the release

# A plain push: it is refused unless it is a fast-forward. GitHub then marks the
# PR as merged on its own.
git push -q origin "$sha:refs/heads/main" || die "could not fast-forward main to ${sha:0:7}"
say "main is at ${sha:0:7}; waiting for the release workflow"

run=""
for _ in $(seq 1 30); do
  run="$(gh run list --repo "$repo" --workflow release.yml --commit "$sha" --json databaseId -q '.[0].databaseId' 2>/dev/null || true)"
  [[ -n "$run" ]] && break
  sleep 4
done
[[ -n "$run" ]] || die "main moved but no release run started: https://github.com/$repo/actions"

if gh run watch "$run" --repo "$repo" --exit-status --interval 15 >/dev/null 2>&1; then
  url="$(gh release view "$next" --repo "$repo" --json url -q .url 2>/dev/null || true)"
  say "released $next ${url}"
else
  echo "the release workflow failed:" >&2
  failed_steps "$run" >&2 || true
  die "main is at ${sha:0:7} and $next is not published; fix forward on wip and run just release again"
fi
