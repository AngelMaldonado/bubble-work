#!/usr/bin/env bash
# `just dev firmware`: build firmware/ (an ESP-IDF project) on ESP Build
# (https://esp.cubytest.space, reko-3) and rebuild it when its sources change,
# in its own tmux session. Nothing ESP-IDF is installed here.
#
# Flashing happens on the ESP Build web page (Chrome/Edge, Web Serial), with the
# board on your own USB: open the project there and press Flashear on the build.
#
# Needs your own ESP Build user and a project you are a member of, in .env:
# ESP_BUILD_USER, ESP_BUILD_PASSWORD, ESP_BUILD_PROJECT (ESP_BUILD_URL and
# ESP_BUILD_TARGET are optional; the target defaults to the project's).
# shellcheck source=./env.sh
. "$(dirname "$0")/env.sh"
# shellcheck source=./watch.sh
. "$(dirname "$0")/watch.sh"

src="firmware"
session="$BUBBLE_TMUX-firmware"
url="${ESP_BUILD_URL:-https://esp.cubytest.space}"

usage() {
  cat >&2 <<'USAGE'
usage: just dev firmware             build on ESP Build, rebuild on change, in tmux
       just dev firmware build       build once and wait for the result
       just dev firmware stop        stop the session (cancels a build in progress)
USAGE
}

preflight() {
  [[ -f "$src/CMakeLists.txt" ]] || { echo "no $src/CMakeLists.txt — firmware/ must be an ESP-IDF project" >&2; return 1; }
  local v missing=()
  for v in ESP_BUILD_USER ESP_BUILD_PASSWORD ESP_BUILD_PROJECT; do [[ -n "${!v:-}" ]] || missing+=("$v"); done
  if (( ${#missing[@]} )); then
    echo "set ${missing[*]} in .env (your own ESP Build user, see .env.example)" >&2
    return 1
  fi
  command -v jq >/dev/null || { echo "jq not found" >&2; return 1; }
}

# The credential goes through curl's config on stdin, never on a command line.
api() {
  local cred="$ESP_BUILD_USER:$ESP_BUILD_PASSWORD"
  cred="${cred//\\/\\\\}"; cred="${cred//\"/\\\"}"
  printf 'user = "%s"\n' "$cred" | curl -sS --fail-with-body -K - "$@"
}

build_id=""

# One build: upload, follow the log, report. Returns non-zero unless it succeeded.
build_once() {
  local tmp zip name status since=0 next resp
  tmp="$(mktemp -d)"; zip="$tmp/firmware.zip"
  # build/, managed_components/ and the generated sdkconfig are the builder's to make.
  (cd "$src" && zip -qr "$zip" . -x 'build/*' 'managed_components/*' '.git/*' \
    'sdkconfig' 'sdkconfig.old' '*.DS_Store') || { rm -rf "$tmp"; return 1; }
  name="bubble-work $(git rev-parse --short HEAD 2>/dev/null || echo dev)"
  [[ -n "$(git status --porcelain -- "$src" 2>/dev/null)" ]] && name+="+dirty"

  if ! resp="$(api -F "project=@$zip" -F "name=$name" \
      ${ESP_BUILD_TARGET:+-F "target=$ESP_BUILD_TARGET"} \
      "$url/api/projects/$ESP_BUILD_PROJECT/builds")"; then
    echo "upload failed: $resp" >&2; rm -rf "$tmp"; return 1
  fi
  build_id="$(jq -r '.id // empty' <<<"$resp")"
  [[ -n "$build_id" ]] || { echo "unexpected answer: $resp" >&2; rm -rf "$tmp"; return 1; }
  echo "build $build_id queued ($name)"

  # Status first, then the log: once the status is final, the log read after it is complete.
  while :; do
    status="$(api "$url/api/builds/$build_id" | jq -r .status)" || status="unknown"
    if api -D "$tmp/headers" -o "$tmp/log" "$url/api/builds/$build_id/log?since=$since"; then
      cat "$tmp/log"
      next="$(awk 'tolower($1)=="x-log-offset:"{print $2}' "$tmp/headers" | tr -d '\r')"
      since="${next:-$since}"
    fi
    case "$status" in queued | running | unknown) sleep 2 ;; *) break ;; esac
  done
  rm -rf "$tmp"
  local id="$build_id"
  build_id=""
  if [[ "$status" == success ]]; then
    printf '\n\033[32mbuild %s: success\033[0m — flash it from %s (project %s)\n' "$id" "$url" "$ESP_BUILD_PROJECT"
    return 0
  fi
  printf '\n\033[31mbuild %s: %s\033[0m\n' "$id" "$status"
  return 1
}

# A build still queued or running when the loop stops is cancelled, so stopping
# the session never leaves work behind on the builder.
cancel_build() {
  [[ -n "$build_id" ]] || return 0
  api -X DELETE "$url/api/builds/$build_id" >/dev/null 2>&1 && echo "cancelled build $build_id"
  build_id=""
}

watch() {
  local marker
  marker="$(mktemp)"
  trap 'cancel_build; rm -f "$marker"' EXIT
  trap 'exit 130' INT HUP TERM
  while :; do
    touch "$marker"
    printf '\n\033[1m── build %s\033[0m\n' "$(date +%T)"
    build_once || echo "waiting for a change in $src"
    wait_for_change "$marker" "$src"
  done
}

case "${1:-}" in
  "") ;;
  watch) preflight && watch; exit ;;
  build)
    preflight || exit 1
    trap 'cancel_build' EXIT; trap 'exit 130' INT HUP TERM
    build_once; exit ;;
  stop)
    # SIGHUP reaches the loop, whose trap cancels a build in progress.
    if tmux kill-session -t "$session" 2>/dev/null; then echo "stopped $session"; else echo "$session is not running"; fi
    exit 0 ;;
  -h | --help | help) usage; exit 0 ;;
  *) usage; exit 2 ;;
esac

preflight || exit 1
command -v tmux >/dev/null || { echo "tmux not found — run \`just dev firmware build\` instead" >&2; exit 1; }

tmux kill-session -t "$session" 2>/dev/null || true
# The pane starts from the tmux server's environment, not this shell's: pass on
# the settings in effect (so `ESP_BUILD_PROJECT=x just dev firmware` holds). Not
# the credentials: they would show in the process list; the pane reads .env.
pass=()
for v in ESP_BUILD_URL ESP_BUILD_PROJECT ESP_BUILD_TARGET; do
  [[ -n "${!v:-}" ]] && pass+=(-e "$v=${!v}")
done
tmux new-session -d -s "$session" -n build -c "$PWD" ${pass[@]+"${pass[@]}"} "scripts/firmware.sh watch"
tmux set-option -t "$session" -w remain-on-exit on >/dev/null

cat <<MSG

  builds on  $url (project $ESP_BUILD_PROJECT)
  rebuilds   on every change in $src/
  flash      from $url, Flashear on the build (Chrome/Edge, board on your USB)
  session    $session
  detach     Ctrl-b d
  stop       just dev firmware stop

MSG
attach_session "$session"
