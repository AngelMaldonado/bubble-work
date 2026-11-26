# shellcheck shell=bash
# Sourced by the `just dev desktop|firmware` loops. Not executable on its own.
#
# Polling rather than fswatch/entr, so the dev loops need nothing installed. A
# second of latency is nothing next to a Swift or ESP-IDF build. Deleting a file
# is not seen until something else changes: an accepted gap.

# wait_for_change <marker> <path>…: return once a file under the paths is newer
# than the marker. Build outputs are skipped so a build never retriggers itself.
wait_for_change() {
  local marker="$1"; shift
  while :; do
    if [[ -n "$(find "$@" -type f -newer "$marker" \
        -not -path '*/.build/*' -not -path '*/build/*' \
        -not -path '*/managed_components/*' -not -name '.DS_Store' \
        -print -quit 2>/dev/null)" ]]; then
      return 0
    fi
    sleep 1
  done
}

# attach_session <session>: attach from a terminal, switch inside tmux, or say
# how to get there, as `just dev` does.
attach_session() {
  if [[ ! -t 0 ]]; then
    echo "  (not a terminal — session left running detached: tmux attach -t $1)"; echo
  elif [[ -n "${TMUX:-}" ]]; then
    tmux switch-client -t "$1"
  else
    tmux attach-session -t "$1"
  fi
}
