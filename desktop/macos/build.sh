#!/bin/bash
#
# build.sh: build the signed BubbleBar menu-bar app from the Swift package
# next to this script (Package.swift, Sources/BubbleBar).
#
# Usage:
#   desktop/macos/build.sh [dest-dir]     # default dest: ~/Applications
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

here="$(cd "$(dirname "$0")" && pwd)"
app="$dest/$name.app"
lsr="/System/Library/Frameworks/CoreServices.framework/Frameworks/LaunchServices.framework/Support/lsregister"

command -v swift >/dev/null || { echo "swift not found — install Xcode Command Line Tools: xcode-select --install"; exit 1; }

mkdir -p "$dest"
tmp="$(mktemp -d)"; trap 'rm -rf "$tmp"' EXIT

# Assemble the bundle
"$lsr" -u "$app" 2>/dev/null || true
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
	<key>CFBundleVersion</key><string>1.0.0</string>
	<key>CFBundleShortVersionString</key><string>1.0.0</string>
	<key>LSUIElement</key><true/>
	<key>LSMinimumSystemVersion</key><string>13.0</string>
</dict>
</plist>
PLIST

# Compile
swift build -c release --package-path "$here"
cp "$(swift build -c release --package-path "$here" --show-bin-path)/$exe" "$app/Contents/MacOS/$exe"

# App icon and menu-bar images from Assets/ (Assets/src/make.py makes them).
# Without Assets/AppIcon.png, the binary renders the plain orb headlessly.
cp "$here"/Assets/*.png "$app/Contents/Resources/" 2>/dev/null || true
# The notification sound (UNNotificationSound reads it from Resources).
cp "$here"/Assets/*.caf "$app/Contents/Resources/" 2>/dev/null || true
icon="$here/Assets/AppIcon.png"
if [ ! -s "$icon" ]; then
  icon="$tmp/orb.png"
  "$app/Contents/MacOS/$exe" --export-icon "$icon"
fi
[ -s "$icon" ] && "$here/icns.sh" "$icon" "$app/Contents/Resources/AppIcon.icns"

# Ad-hoc sign (stable id for SMAppService + UserNotifications)
codesign --force --deep --sign - "$app"

# Register
touch "$app"
"$lsr" -f "$app" 2>/dev/null || true

echo "Built: $app"
echo "Open:  open \"$app\""
echo "(the menu-bar icon appears top-right; without a login, use Detectar sesión in its menu)"
