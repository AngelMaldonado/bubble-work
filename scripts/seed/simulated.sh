#!/usr/bin/env bash
# The simulated people from `just dev seed agents` (@simulado.test) live as long
# as the dev server: they are deleted when it goes down. Three doors, because
# dev goes down three ways:
#
#   - `just dev stop` and `just dev` (which replaces the session) call
#     `purge_simulated` after killing the session;
#   - the server window runs `bubble simulated purge` when `serve` ends on its
#     own: Ctrl-C in the pane, or a crash.
#
# The purge runs WITHOUT a server, against the data directory: that is why it
# waits for the port to be free. Repeating it does nothing.

# Waits until nothing listens on BUBBLE_HTTP (up to ~5 s), then purges.
purge_simulated() {
  local port="${BUBBLE_HTTP##*:}" _
  for _ in $(seq 1 50); do
    lsof -nP -iTCP:"$port" -sTCP:LISTEN >/dev/null 2>&1 || break
    sleep 0.1
  done
  [[ -x "$BUBBLE_BIN" && -d "$BUBBLE_DATA" ]] || return 0
  "$BUBBLE_BIN" simulated purge --dir "$BUBBLE_DATA" || echo "  (could not delete the simulated people)" >&2
}
