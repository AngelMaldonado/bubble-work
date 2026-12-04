#!/bin/bash
#
# build.sh: build the signed BubbleBar menu-bar app from the Swift package
# next to this script (Package.swift, Sources/BubbleBar).
#
# Usage:
#   desktop/macos/build.sh [dest-dir]     # default dest: ~/Applications
#   BUBBLEBAR_PACKAGE=1 desktop/macos/build.sh <staging-dir>  # universal, no registration
#   BUBBLEBAR_VERSION=v9.9.9 …            # another version than VERSION (tests)
#
# BubbleBar's version is its own (VERSION, next to this script), apart from the
# server's: bump it when the app changes. A followed instance that serves a
# later one is offered as an update (Sources/BubbleBar/Updater.swift).
#
# BubbleBar lives in the macOS status bar (top-right, like Drive / Tailscale):
# an icon that changes with Bubble Work's activity, and a native dropdown that
# lists each workspace's open bubbles and threads — clicking one opens it in the
# web app. Endpoint + token: detected from the agents' MCP configs on this Mac,
# or typed in from the menu (Sources/BubbleBar/Login.swift).
#
# A long-lived .accessory app: its icon and menu-bar images come from Assets/.
# It is ad-hoc signed and registered, which SMAppService (the optional "open at
# login" toggle), the notification prompt's icon and a stable bundle id all want.

set -euo pipefail

name="BubbleBar"
bundleid="mx.cuby.bubblebar"
exe="BubbleBar"
dest="${1:-$HOME/Applications}"
package="${BUBBLEBAR_PACKAGE:-0}"
if [[ "$package" == 1 && $# == 0 ]]; then
  echo 'Packaging requires a staging directory.' >&2
  exit 1
fi

here="$(cd "$(dirname "$0")" && pwd)"
version="${BUBBLEBAR_VERSION:-$(tr -d ' \n' < "$here/VERSION")}"
# macOS wants numbers in CFBundle*Version; the tag itself goes in BubbleWorkVersion.
if [[ "$version" =~ ^v([0-9]+\.[0-9]+\.[0-9]+)$ ]]; then short="${BASH_REMATCH[1]}"; else short="0.0.0"; fi
app="$dest/$name.app"
lsr="/System/Library/Frameworks/CoreServices.framework/Frameworks/LaunchServices.framework/Support/lsregister"

command -v swift >/dev/null || { echo "swift not found — install Xcode Command Line Tools: xcode-select --install"; exit 1; }

mkdir -p "$dest"
tmp="$(mktemp -d)"; trap 'rm -rf "$tmp"' EXIT

# Assemble the bundle
if [[ "$package" != 1 ]]; then "$lsr" -u "$app" 2>/dev/null || true; fi
rm -rf "$app"
mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources"
cat > "$app/Contents/Info.plist" <<PLIST
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>CFBundleIdentifier</key><string>$bundleid</string>
	<key>CFBundleName</key><string>$name</string>
	<key>CFBundleDisplayName</key><string>$name</string>
	<key>CFBundleExecutable</key><string>$exe</string>
	<key>CFBundleIconFile</key><string>AppIcon</string>
	<key>CFBundleIconName</key><string>AppIcon</string>
	<key>CFBundlePackageType</key><string>APPL</string>
	<key>CFBundleVersion</key><string>$short</string>
	<key>CFBundleShortVersionString</key><string>$short</string>
	<key>BubbleWorkVersion</key><string>$version</string>
	<key>LSUIElement</key><true/>
	<key>LSMinimumSystemVersion</key><string>13.0</string>
	<!-- macOS 15+ asks before an app reaches the local network: an instance on a LAN
	     address (192.168.x.x) fails as "offline" without it. -->
	<key>NSLocalNetworkUsageDescription</key><string>BubbleBar talks to Bubble Work instances on your local network.</string>
</dict>
</plist>
PLIST

# Compile
if [[ "$package" == 1 ]]; then
  for arch in arm64 x86_64; do
    swift build -c release --package-path "$here" --arch "$arch"
    bin_dir=$(swift build -c release --package-path "$here" --arch "$arch" --show-bin-path)
    cp "$bin_dir/$exe" "$tmp/$arch"
  done
  lipo -create "$tmp/arm64" "$tmp/x86_64" -output "$app/Contents/MacOS/$exe"
else
  swift build -c release --package-path "$here"
  cp "$(swift build -c release --package-path "$here" --show-bin-path)/$exe" "$app/Contents/MacOS/$exe"
fi

# App icon and menu-bar images from Assets/ (Assets/src/make.py makes them).
# Without Assets/AppIcon.png, the binary renders the plain orb headlessly.
cp "$here"/Assets/*.png "$app/Contents/Resources/" 2>/dev/null || true
# The notification sound (UNNotificationSound reads it from Resources).
cp "$here"/Assets/*.caf "$app/Contents/Resources/"   # notify.caf (classic) and notify-<sound>.caf
icon="$here/Assets/AppIcon.png"
if [ ! -s "$icon" ]; then
  icon="$tmp/orb.png"
  "$app/Contents/MacOS/$exe" --export-icon "$icon"
fi
[ -s "$icon" ] && "$here/icns.sh" "$icon" "$app/Contents/Resources/AppIcon.icns"

# Ad-hoc sign (stable id for SMAppService + UserNotifications)
codesign --force --deep --sign - "$app"

echo "Built: $app"
if [[ "$package" != 1 ]]; then
  touch "$app"
  "$lsr" -f "$app" 2>/dev/null || true
  echo "Open:  open \"$app\""
fi
