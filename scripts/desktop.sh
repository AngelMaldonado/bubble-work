#!/usr/bin/env bash
# BubbleBar (desktop/macos) in a debug build that rebuilds and relaunches itself
# when its sources change. `just dev` runs it as its session's `desktop` window
# (BUBBLE_DEV_DESKTOP=0 leaves it out); `just dev desktop` runs only it, in a
# session of its own.
#
# The dev build is a separate app, "BubbleBar Dev" (mx.cuby.bubblebar.dev), in
# desktop/macos/.build/dev: its own preferences, and it never replaces the one
# `desktop/macos/build.sh` installs in ~/Applications. If that one is running too,
# there are two icons in the menu bar.
#
# It has to be a .app even in development: UNUserNotificationCenter aborts in a
# bare executable. Running the binary inside the bundle directly (not `open`)
# keeps its output in the pane.
#
# It shares the release build's login (Login.swift), so it talks to whatever
# instance that is; for `just dev`'s server, log in to http://127.0.0.1:8090.
# shellcheck source=./env.sh
. "$(dirname "$0")/env.sh"
# shellcheck source=./watch.sh
. "$(dirname "$0")/watch.sh"

pkg="desktop/macos"
app="$pkg/.build/dev/BubbleBar Dev.app"
session="$BUBBLE_TMUX-desktop"

usage() {
  cat >&2 <<'USAGE'
usage: just dev desktop              build, run and rebuild on change, in tmux
       just dev desktop build        build the dev app once
       just dev desktop stop         stop the session (and the app)
       just dev desktop menu         open the dev app's menu where a screenshot sees it
USAGE
}

build_app() {
  swift build --package-path "$pkg" || return 1
  local bin
  bin="$(swift build --package-path "$pkg" --show-bin-path)/BubbleBar" || return 1
  mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources"
  # No BubbleWorkVersion: without a release stamped, the dev app is never
  # offered one. BubbleBarSourceVersion is only what its menu shows ("v1.0.1 dev").
  local source_version
  source_version="$(tr -d ' \n' < "$pkg/VERSION")"
  cat > "$app/Contents/Info.plist" <<PLIST
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>CFBundleIdentifier</key><string>mx.cuby.bubblebar.dev</string>
	<key>CFBundleName</key><string>BubbleBar Dev</string>
	<key>CFBundleDisplayName</key><string>BubbleBar Dev</string>
	<key>CFBundleExecutable</key><string>BubbleBar</string>
	<key>CFBundleIconFile</key><string>AppIcon</string>
	<key>CFBundlePackageType</key><string>APPL</string>
	<key>CFBundleVersion</key><string>0.0.0</string>
	<key>CFBundleShortVersionString</key><string>0.0.0-dev</string>
	<key>BubbleBarSourceVersion</key><string>$source_version</string>
	<key>LSUIElement</key><true/>
	<key>LSMinimumSystemVersion</key><string>13.0</string>
	<!-- macOS 15+ asks before an app reaches the local network: an instance on a LAN
	     address (192.168.x.x) fails as "offline" without it. -->
	<key>NSLocalNetworkUsageDescription</key><string>BubbleBar talks to Bubble Work instances on your local network.</string>
</dict>
</plist>
PLIST
  cp "$bin" "$app/Contents/MacOS/BubbleBar" || return 1
  # The icon and menu-bar images. The .icns is what macOS shows for the app
  # (notification prompts, Finder), so it is made too, only when the PNG changed.
  cp "$pkg"/Assets/*.png "$app/Contents/Resources/" || return 1
  # The notification sound (UNNotificationSound reads it from Resources).
  cp "$pkg"/Assets/*.caf "$app/Contents/Resources/" || return 1
  local icns="$pkg/.build/dev/AppIcon.icns"
  if [[ ! -s "$icns" || "$pkg/Assets/AppIcon.png" -nt "$icns" ]]; then
    "$pkg/icns.sh" "$pkg/Assets/AppIcon.png" "$icns" || return 1
  fi
  cp "$icns" "$app/Contents/Resources/AppIcon.icns" || return 1
  codesign --force --sign - "$app" 2>/dev/null || return 1
  # Register it, so LaunchServices knows its icon rather than the generic one.
  touch "$app"
  /System/Library/Frameworks/CoreServices.framework/Frameworks/LaunchServices.framework/Support/lsregister -f "$app" 2>/dev/null || true
}

# The loop the tmux pane runs. A failed build waits for the next change instead
# of ending the session, so the error stays on screen until you fix it.
watch() {
  local marker pid=""
  marker="$(mktemp)"
  # `wait` on a killed app returns 143: not an error, and set -e must not end the loop.
  stop_app() { if [[ -n "$pid" ]]; then kill "$pid" 2>/dev/null; wait "$pid" 2>/dev/null || true; fi; pid=""; }
  trap 'stop_app; rm -f "$marker"' EXIT
  trap 'exit 130' INT HUP TERM
  while :; do
    touch "$marker"
    printf '\n\033[1m── build %s\033[0m\n' "$(date +%T)"
    if build_app; then
      "$app/Contents/MacOS/BubbleBar" &
      pid=$!
      echo "running BubbleBar Dev (pid $pid) — edit $pkg to rebuild"
    else
      echo "build failed — waiting for a change in $pkg"
    fi
    wait_for_change "$marker" "$pkg/Sources" "$pkg/Assets" "$pkg/Package.swift"
    stop_app
  done
}

case "${1:-}" in
  "") ;;
  watch) watch; exit ;;
  build) build_app && echo "built: $app"; exit ;;
  menu)
    osascript -l JavaScript -e 'ObjC.import("Foundation"); $.NSDistributedNotificationCenter.defaultCenter.postNotificationNameObjectUserInfoDeliverImmediately("mx.cuby.bubblebar.dev.menu", $(), $(), true)' >/dev/null
    exit ;;
  stop)
    if tmux kill-session -t "$session" 2>/dev/null; then echo "stopped $session"; else echo "$session is not running"; fi
    exit 0 ;;
  -h | --help | help) usage; exit 0 ;;
  *) usage; exit 2 ;;
esac

command -v swift >/dev/null || { echo "swift not found — install Xcode Command Line Tools: xcode-select --install" >&2; exit 1; }
command -v tmux >/dev/null || { echo "tmux not found — run \`scripts/desktop.sh watch\` in the foreground instead" >&2; exit 1; }

# Build once outside tmux: a compile error belongs on the terminal you are
# looking at. The pane rebuilds (a no-op) and launches.
build_app
tmux kill-session -t "$session" 2>/dev/null || true
tmux new-session -d -s "$session" -n app -c "$PWD" "scripts/desktop.sh watch"
tmux set-option -t "$session" -w remain-on-exit on >/dev/null

cat <<MSG

  app        $app   (menu bar, top-right)
  rebuilds   on every change in $pkg/Sources, Assets or Package.swift
  session    $session
  detach     Ctrl-b d
  stop       just dev desktop stop

MSG
attach_session "$session"
