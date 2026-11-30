#!/usr/bin/env bash
# `just test` on the test host (reko-5 by default): the working tree as it is,
# committed or not, is copied there, and scripts/check.sh runs in a container
# with the project's toolchain (scripts/testenv/Dockerfile).
#
#   just test [all|fast|live]          on the test host (all by default)
#   just test local [all|fast|live]    here, on this machine
#   just test bubblebar                BubbleBar's self-update, here (macOS only)
#
# BUBBLE_TEST_HOST picks another host; `local` runs here. The copy leaves out
# everything git ignores (node_modules, dist, pb_data…) and, always, .env:
# secrets never leave this machine. The Go and bun caches stay on the host
# between runs, and so does the host's own frontend/node_modules.
set -euo pipefail
cd "$(dirname "$0")/.."

mode="${1:-all}"
if [[ "$mode" == bubblebar ]]; then
  exec scripts/bubblebar-update-test.sh
fi
if [[ "$mode" == local ]]; then
  exec scripts/check.sh "${2:-all}"
fi
host="${BUBBLE_TEST_HOST:-reko-5}"
if [[ "$host" == local ]]; then
  exec scripts/check.sh "$mode"
fi
case "$mode" in
  fast | all | live) ;;
  *) echo "usage: just test [local] [all|fast|live] | just test bubblebar" >&2; exit 2 ;;
esac

# Where it lives on the host, under the home of whoever we log in as.
dir="${BUBBLE_TEST_DIR:-dev-angel/bubble-work}"
cache="${BUBBLE_TEST_CACHE:-dev-angel/.cache/bubble-work-test}"

echo "==> $host"
if ! ssh -o ConnectTimeout=5 -o BatchMode=yes "$host" true; then
  echo "$host is not reachable: \`just test local\` runs the checks here" >&2
  exit 1
fi
read -r home ids < <(ssh "$host" 'echo "$HOME $(id -u):$(id -g)"')
ssh "$host" "mkdir -p '$dir' '$cache/gomod' '$cache/gocache' '$cache/bun' '$cache/home'"

echo "==> copy the working tree to $host:~/$dir"
# What git ignores, as rsync excludes anchored at the top (git's own answer:
# .gitignore's syntax is not rsync's). Excluded paths are also kept on the host.
skip="$(mktemp)"
trap 'rm -f "$skip"' EXIT
{
  echo "+ /.env.example"
  echo "/.env"
  echo "/.env.*"
  git ls-files -z --others --ignored --exclude-standard --directory | tr '\0' '\n' | sed 's|^|/|'
} > "$skip"
rsync -az --delete --exclude-from="$skip" ./ "$host:$dir/"

# The image, built once per version of its Dockerfile.
tag="bubble-work-test:$(shasum scripts/testenv/Dockerfile | cut -c1-12)"
if ! docker --context "$host" image inspect "$tag" >/dev/null 2>&1; then
  echo "==> build the test image $tag on $host"
  docker --context "$host" build -q -t "$tag" scripts/testenv >/dev/null
fi

echo "==> scripts/check.sh $mode, on $host"
docker --context "$host" run --rm --init --name "bubble-work-test-$mode-$$" \
  --user "$ids" \
  -e HOME=/cache/home -e GOMODCACHE=/cache/gomod -e GOCACHE=/cache/gocache -e BUN_INSTALL_CACHE_DIR=/cache/bun \
  -e BUBBLE_TEST_PORT="${BUBBLE_TEST_PORT:-8099}" \
  -v "$home/$dir:/src" -v "$home/$cache:/cache" -w /src \
  "$tag" \
  bash -c 'cd frontend && bun install --frozen-lockfile >/dev/null && cd .. && exec scripts/check.sh "$0"' "$mode"
