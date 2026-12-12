#!/usr/bin/env bash
# BubbleBar's self-update, end to end, on this Mac (`just test bubblebar`).
#
# Isolated from the BubbleBar in use: its own bundle id, its own HOME (where it
# reads its logins), and a fake instance on 127.0.0.1. An "old" BubbleBar
# (v1.0.0, a DEBUG build: BUBBLEBAR_TEST_AUTOUPDATE skips the dialog) follows
# the fake instance, which serves a BubbleBar package v9.9.9. It must:
#   1. refuse a package whose checksum is wrong, and leave itself untouched;
#   2. install the right one, verified, replace itself and start again.
#
# The restarted copy is opened by LaunchServices, so it sees the real HOME
# and may ask once to send notifications: it is stopped as soon as it runs.
set -euo pipefail
cd "$(dirname "$0")/.."

if [[ "$(uname -s)" != Darwin ]] || ! command -v swift >/dev/null; then
  echo "BubbleBar's test needs macOS and Swift" >&2
  exit 1
fi

id=mx.cuby.bubblebar.updatetest
port="${BUBBLEBAR_TEST_PORT:-8799}"
lsr=/System/Library/Frameworks/CoreServices.framework/Frameworks/LaunchServices.framework/Support/lsregister
T="$(mktemp -d /tmp/bubblebar-update-XXXX)"
server=""
cleanup() {
  [[ -n "$server" ]] && kill "$server" 2>/dev/null || true
  pkill -f "$T/apps/BubbleBar.app/Contents/MacOS/BubbleBar" 2>/dev/null || true
  "$lsr" -u "$T/apps/BubbleBar.app" 2>/dev/null || true
  defaults delete "$id" >/dev/null 2>&1 || true
  rm -rf "$T"
}
trap cleanup EXIT
say() { echo "==> $*"; }
fail() { echo "FAIL: $*" >&2; sed 's/^/    /' "$T/log" >&2 2>/dev/null || true; exit 1; }
version_of() { /usr/libexec/PlistBuddy -c 'Print :BubbleWorkVersion' "$1/Contents/Info.plist"; }
# Its own bundle id, so nothing it stores is the real BubbleBar's; signed again.
retag() {
  /usr/libexec/PlistBuddy -c "Set :CFBundleIdentifier $id" "$1/Contents/Info.plist"
  codesign --force --deep --sign - "$1" >/dev/null 2>&1
}

say "the new BubbleBar: a release package, v9.9.9"
BUBBLEBAR_PACKAGE=1 BUBBLEBAR_VERSION=v9.9.9 desktop/macos/build.sh "$T/new" >/dev/null 2>&1
retag "$T/new/BubbleBar.app"
mkdir -p "$T/srv/api" "$T/srv/bw"
ditto -c -k --sequesterRsrc --keepParent "$T/new/BubbleBar.app" "$T/srv/bw/BubbleBar.zip"
printf '{"bw":"v1.0.0","bubblebar":"v9.9.9"}' >"$T/srv/bw/versions.json"

say "the old BubbleBar: v1.0.0, a debug build with the test hook"
BUBBLEBAR_PACKAGE=1 BUBBLEBAR_VERSION=v1.0.0 desktop/macos/build.sh "$T/apps" >/dev/null 2>&1
swift build -c debug --package-path desktop/macos >/dev/null 2>&1
cp "$(swift build -c debug --package-path desktop/macos --show-bin-path)/BubbleBar" "$T/apps/BubbleBar.app/Contents/MacOS/BubbleBar"
retag "$T/apps/BubbleBar.app"

say "a fake instance on 127.0.0.1:$port, followed from a HOME of its own, after one that is down"
(cd "$T/srv" && exec python3 -m http.server "$port" --bind 127.0.0.1 >/dev/null 2>&1) &
server=$!
disown "$server"
mkdir -p "$T/home/Library/Application Support/BubbleBar"
# The first saved instance answers nothing (port 9): the update must still
# come from the second, the one that serves it.
printf '{"logins":[{"endpoint":"http://127.0.0.1:9/mcp","token":"bw_test","source":"test"},{"endpoint":"http://127.0.0.1:%s/mcp","token":"bw_test","source":"test"}]}' "$port" \
  >"$T/home/Library/Application Support/BubbleBar/login.json"
for _ in $(seq 1 20); do curl -fs "http://127.0.0.1:$port/bw/versions.json" >/dev/null && break; /bin/sleep 0.25; done

# The old one runs until it has installed (and quits to restart) or failed.
run_old() {
  HOME="$T/home" BUBBLEBAR_TEST_AUTOUPDATE=1 "$T/apps/BubbleBar.app/Contents/MacOS/BubbleBar" >"$T/log" 2>&1 &
  local pid=$!
  for _ in $(seq 1 120); do kill -0 "$pid" 2>/dev/null || break; /bin/sleep 0.5; done
  if kill -0 "$pid" 2>/dev/null; then kill "$pid"; fail "the old BubbleBar did not finish in 60 s"; fi
  wait "$pid" || true
}

say "1. a package that does not match its checksum is refused"
printf '%064d  BubbleBar.zip\n' 0 >"$T/srv/bw/SHA256SUMS"
run_old
grep -q "update: v1.0.0 → v9.9.9" "$T/log" || fail "the update was not offered"
grep -q "update: failed: .*checksum" "$T/log" || fail "a wrong checksum was not refused"
[[ "$(version_of "$T/apps/BubbleBar.app")" == v1.0.0 ]] || fail "the app changed although the download was refused"
sed 's/^/    /' "$T/log"

say "2. the right package is installed, and BubbleBar restarts as v9.9.9"
(cd "$T/srv/bw" && shasum -a 256 BubbleBar.zip >SHA256SUMS)
run_old
grep -q "update: installed, relaunching" "$T/log" || fail "it did not install"
[[ "$(version_of "$T/apps/BubbleBar.app")" == v9.9.9 ]] || fail "the app on disk is not v9.9.9"
codesign --verify --deep --strict "$T/apps/BubbleBar.app" || fail "the installed app does not verify"
sed 's/^/    /' "$T/log"
restarted=""
for _ in $(seq 1 40); do
  restarted="$(pgrep -f "$T/apps/BubbleBar.app/Contents/MacOS/BubbleBar" || true)"
  [[ -n "$restarted" ]] && break
  /bin/sleep 0.25
done
[[ -n "$restarted" ]] || fail "BubbleBar did not start again"
kill "$restarted" 2>/dev/null || true
echo "    restarted from the same place (pid $restarted), now v9.9.9; stopped"
leftovers="$(find "$T/apps" -mindepth 1 -maxdepth 1 ! -name BubbleBar.app)"
[[ -z "$leftovers" ]] || fail "staging left behind: $leftovers"

say "BubbleBar's update works"
