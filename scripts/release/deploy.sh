#!/usr/bin/env bash
# `just deploy`: the pipeline lives in deploy.ts (Bun, @clack/prompts); this
# routes `hotfix` to hotfix.sh and makes sure the pipeline's dependencies are
# installed (pinned by bun.lock; a no-op when they already are).
#
#   just deploy [version] | yes <version> | plan [version]   scripts/release/deploy.ts
#   just deploy hotfix start|ship                            scripts/release/hotfix.sh
set -euo pipefail
cd "$(dirname "$0")/../.."

if [[ "${1:-}" == hotfix ]]; then
  shift
  exec scripts/release/hotfix.sh "$@"
fi

command -v bun >/dev/null 2>&1 || { echo "deploy: bun is not installed" >&2; exit 1; }
bun install --cwd scripts/release --frozen-lockfile --silent
exec bun scripts/release/deploy.ts "$@"
