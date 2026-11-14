#!/usr/bin/env bash
# Install `gh` where it is missing.
#
# Used by `release.yml` and `backmerge.yml`. GitHub-hosted runners have it; the
# reko-3 self-hosted runner does not, and that only shows when a release dies
# AFTER pushing its tag (it happened once). Downloads the official binary to
# $RUNNER_TEMP, without sudo or apt, so the runner is unchanged after the job.
set -euo pipefail

if command -v gh >/dev/null 2>&1; then
  gh --version | head -1
  exit 0
fi

# With the job's token: without it the GitHub API allows 60 requests an hour
# per IP, and other things on reko-3 share that IP.
auth=()
[[ -n "${GH_TOKEN:-}" ]] && auth=(-H "Authorization: Bearer $GH_TOKEN")
v="$(curl -fsSL "${auth[@]}" https://api.github.com/repos/cli/cli/releases/latest | jq -r .tag_name)"
v="${v#v}"
arch="$(dpkg --print-architecture)" # amd64 | arm64: gh's tarball names

dir="${RUNNER_TEMP:-/tmp}/gh"
mkdir -p "$dir"
curl -fsSL "https://github.com/cli/cli/releases/download/v${v}/gh_${v}_linux_${arch}.tar.gz" |
  tar xz -C "$dir" --strip-components=1
echo "$dir/bin" >> "$GITHUB_PATH"
"$dir/bin/gh" --version | head -1
