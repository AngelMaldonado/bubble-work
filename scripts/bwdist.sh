#!/bin/sh
# Builds bw for every target into internal/bwdist/dist, with SHA256SUMS: the
# server embeds them and serves them at /bw/install. POSIX sh: the Dockerfile's
# build stage (Alpine) runs it too.
#
#   scripts/bwdist.sh <version>
set -eu
version="${1:-dev}"
out="internal/bwdist/dist"
mkdir -p "$out"
for target in darwin/arm64 darwin/amd64 linux/arm64 linux/amd64; do
  os="${target%/*}"; arch="${target#*/}"
  CGO_ENABLED=0 GOOS="$os" GOARCH="$arch" go build -trimpath \
    -ldflags "-s -w -X main.version=$version" -o "$out/bw-$os-$arch" ./cmd/bw
done
cd "$out"
set -- bw-*
if [ -f BubbleBar.zip ]; then set -- "$@" BubbleBar.zip; fi
if command -v sha256sum >/dev/null 2>&1; then sha256sum "$@" > SHA256SUMS; else shasum -a 256 "$@" > SHA256SUMS; fi
