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

# bw, for every target: the server embeds it and serves it at /bw/install.
# Go's cache makes this quick when cmd/bw has not changed.
scripts/bwdist.sh "$VERSION"

go build -trimpath -ldflags "-X main.version=${VERSION}" -o "$BUBBLE_BIN" ./cmd/bubble
echo "built $BUBBLE_BIN  ($VERSION)"
