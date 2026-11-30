#!/usr/bin/env bash
# Stage the signed universal BubbleBar app for the server's native installer.
# Its version is desktop/macos/VERSION (build.sh reads it).
set -euo pipefail

out=internal/bwdist/dist
staging=$(mktemp -d)
trap 'rm -rf -- "$staging"' EXIT
BUBBLEBAR_PACKAGE=1 desktop/macos/build.sh "$staging"
app="$staging/BubbleBar.app"
archs=$(lipo -archs "$app/Contents/MacOS/BubbleBar")
for arch in arm64 x86_64; do
  if [[ " $archs " != *" $arch "* ]]; then
    echo "BubbleBar is missing the $arch architecture." >&2
    exit 1
  fi
done
codesign --verify --deep --strict "$app"
ditto -c -k --sequesterRsrc --keepParent "$app" "$staging/BubbleBar.zip"
mkdir -p "$out"
mv -f "$staging/BubbleBar.zip" "$out/BubbleBar.zip"
