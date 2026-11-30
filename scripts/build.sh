#!/usr/bin/env bash
# Build the binary. One command, no toolchain but Go.
# shellcheck source=./env.sh
. "$(dirname "$0")/env.sh"

# -trimpath so the binary does not carry this machine's paths, and the version
# comes from git so a deployed binary can say what it is.
VERSION="$(git describe --tags --always --dirty 2>/dev/null || echo unknown)"

mkdir -p "$(dirname "$BUBBLE_BIN")"
# The browser bundle is embedded in the binary and is not committed. Build it
# when it is missing, or when asked (`BUBBLE_BUNDLE=1`): day to day the UI comes
# from Vite, so rebuilding it on every compile would only slow the loop down.
if [[ ! -f web/dist/index.html || "${BUBBLE_BUNDLE:-0}" == "1" ]]; then
  if ! command -v bun >/dev/null 2>&1; then
    echo "build: bun is needed to build the browser bundle (https://bun.sh)" >&2
    exit 1
  fi
  echo "==> bundle"
  (cd frontend && { [[ -d node_modules ]] || bun install --frozen-lockfile; } && bun run build)
fi

# Package the menu-bar app on a Mac with Swift available. Linux release builds
# receive the staged archive from the macOS job instead of compiling Swift.
if [[ "$(uname -s)" == Darwin ]] && xcrun --find swift >/dev/null 2>&1; then
  bar_zip=internal/bwdist/dist/BubbleBar.zip
  if [[ ! -f "$bar_zip" ]] || [[ -n "$(find desktop/macos/{Sources,Assets,Package.swift,build.sh,icns.sh,VERSION} scripts/bubblebar-dist.sh -type f -newer "$bar_zip" -print -quit)" ]]; then
    bash scripts/bubblebar-dist.sh
  fi
fi

# bw, for every target: the server embeds it and serves it at /bw/install.
# Go's cache makes this quick when cmd/bw has not changed. Its version is its
# own (cmd/bw/VERSION), not the server's.
scripts/bwdist.sh

go build -trimpath -ldflags "-X main.version=${VERSION}" -o "$BUBBLE_BIN" ./cmd/bubble
echo "built $BUBBLE_BIN  ($VERSION)"
