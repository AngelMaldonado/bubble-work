#!/bin/sh
# Builds bw for every target into internal/bwdist/dist, with SHA256SUMS and
# versions.json: the server embeds them and serves them under /bw/. POSIX sh:
# the Dockerfile's build stage (Alpine) runs it too.
#
#   scripts/bwdist.sh
#
# bw and BubbleBar have versions of their own (cmd/bw/VERSION,
# desktop/macos/VERSION), apart from the server's: bump one when that client
# changes. versions.json says which ones this instance serves; bw and BubbleBar
# compare themselves with it to offer an update.
set -eu
bw_version="$(tr -d ' \n' < cmd/bw/VERSION)"
bar_version="$(tr -d ' \n' < desktop/macos/VERSION)"
out="internal/bwdist/dist"
mkdir -p "$out"
for target in darwin/arm64 darwin/amd64 linux/arm64 linux/amd64; do
  os="${target%/*}"; arch="${target#*/}"
  CGO_ENABLED=0 GOOS="$os" GOARCH="$arch" go build -trimpath \
    -ldflags "-s -w -X main.version=$bw_version" -o "$out/bw-$os-$arch" ./cmd/bw
done
cd "$out"
set -- bw-*
if [ -f BubbleBar.zip ]; then
  set -- "$@" BubbleBar.zip
  printf '{"bw":"%s","bubblebar":"%s"}\n' "$bw_version" "$bar_version" > versions.json
else
  printf '{"bw":"%s"}\n' "$bw_version" > versions.json
fi
if command -v sha256sum >/dev/null 2>&1; then sha256sum "$@" > SHA256SUMS; else shasum -a 256 "$@" > SHA256SUMS; fi
