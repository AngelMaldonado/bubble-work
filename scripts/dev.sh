#!/usr/bin/env bash
# The dev session: every service in one tmux session, one window each.
#
# tmux rather than a foreground process because of what v0 learned: the second
# process is the one nobody remembers — left running against a server that was
# rebuilt out from under it. Both live in one session, `just dev stop` takes the whole
# thing down, and reattaching shows you both.
#
# Go has no hot reload: after a change to .go, `just dev` again. It rebuilds and
# replaces the running session rather than stacking a second one on the same port.
# shellcheck source=./env.sh
. "$(dirname "$0")/env.sh"
# shellcheck source=./seed/simulated.sh
. "$(dirname "$0")/seed/simulated.sh"

# Sub-verbs: everything about the local instance hangs off `just dev`.
usage() {
  cat >&2 <<'USAGE'
usage: just dev                      build and run everything in tmux
       just dev stop                 stop the session
       just dev seed [what]          example data (flow | tags | docs | fury | agents | artifacts)
       just dev users                list existing test accounts and sign-in hints
       just dev person <email> <password> [lead|member]
       just dev superuser upsert <email> <password>
       just dev migrate up | down 1 | history-sync
       just dev desktop [build|stop]  BubbleBar dev build, relaunched on change
       just dev firmware [build|stop] firmware/ built on ESP Build, rebuilt on change
       just dev build | bundle | install | clean
       just dev fury listen [port] | lab up|relay|test|state|logs|status|stop
       just dev hooks                run `just test` before every commit
USAGE
}
case "${1:-}" in
  "") ;;
  stop) exec scripts/stop.sh ;;
  seed) shift; exec scripts/seed/seed.sh "$@" ;;
  users) exec python3 scripts/users.py ;;
  person) shift; exec scripts/person.sh "$@" ;;
  superuser | migrate)
    cmd="$1"; shift
    scripts/build.sh
    exec "$BUBBLE_BIN" "$cmd" "$@" --dir "$BUBBLE_DATA"
    ;;
  desktop) shift; exec scripts/desktop.sh "$@" ;;
  firmware) shift; exec scripts/firmware.sh "$@" ;;
  build) exec scripts/build.sh ;;
  bundle) cd frontend && exec bun run build ;;
  install) cd frontend && exec bun install ;;   # bun, never npm
  clean) rm -rf dist; echo "removed dist/"; exit 0 ;;
  fury) shift; exec scripts/lab/fury.sh "$@" ;;
  hooks)
    git config core.hooksPath .githooks
    echo "hooks installed: \`just test\` now runs before every commit"
    exit 0
    ;;
  -h | --help | help) usage; exit 0 ;;
  *) usage; exit 2 ;;
esac

# Build FIRST, outside tmux. A compile error belongs on the terminal you are
# looking at, not buried in a pane you have to go find.
scripts/build.sh

# The superuser is part of starting the session, not a nicety beside it: without
# one there is no way into the dashboard, so a failure here ABORTS rather than
# warns. An earlier version sent this to /dev/null and carried on, which started a
# server nobody could sign in to and turned a one-line fix (`password: Must be at
# least 8 character(s)`) into a debugging session.
#
# `upsert` creates or updates, so this is safe to run on every start and is how a
# changed password in .env takes effect. Leave both variables blank to skip it —
# that is the deliberate "I manage superusers myself" case, and it is not an error.
if [[ -n "$BUBBLE_DEV_SUPERUSER_EMAIL" && -n "$BUBBLE_DEV_SUPERUSER_PASSWORD" ]]; then
  if out="$("$BUBBLE_BIN" superuser upsert \
      "$BUBBLE_DEV_SUPERUSER_EMAIL" "$BUBBLE_DEV_SUPERUSER_PASSWORD" \
      --dir "$BUBBLE_DATA" 2>&1)"; then
    echo "superuser  $BUBBLE_DEV_SUPERUSER_EMAIL  (from .env)"
    # And the PERSON, with the same credentials.
    #
    # They are two records in two collections and PocketBase keeps them apart —
    # same email, separate passwords. The superuser operates the box; the person
    # does the work, and is who a write gets attributed to. Creating only the
    # first is what left a fresh clone able to reach the dashboard and unable to
    # sign in to the UI at all.
    if scripts/person.sh "$BUBBLE_DEV_SUPERUSER_EMAIL" "$BUBBLE_DEV_SUPERUSER_PASSWORD" lead >/dev/null 2>&1; then
      echo "person     $BUBBLE_DEV_SUPERUSER_EMAIL  (role: lead)"
    fi
  else
    cat >&2 <<ERR

  the superuser in .env was NOT created or updated, so nothing would be able to
  sign in. Not starting.

      ${out##*: }

  fix BUBBLE_DEV_SUPERUSER_* in .env and run \`just dev\` again, or clear both to
  manage superusers yourself with \`just dev superuser\`.

ERR
    exit 1
  fi
fi

banner() {
  cat <<MSG

  UI         http://localhost:${BUBBLE_UI_PORT}/     <- open THIS one (hot reload)
  server     http://${BUBBLE_HTTP}/            (the last built bundle)
  dashboard  http://${BUBBLE_HTTP}/_/
  data       ${BUBBLE_DATA}
  repos      ${BUBBLE_REPOS}
  session    ${BUBBLE_TMUX}
MSG
}

if ! command -v tmux >/dev/null 2>&1; then
  # Still works without tmux, and says so rather than failing on a missing tool.
  echo "tmux not found — running the server in the foreground instead." >&2
  banner
  echo "  Ctrl-C stops it."; echo
  # Not `exec`: when it stops, the simulated people go with it (simulated.sh).
  trap : INT
  BUBBLE_DEV_DEMO=1 "$BUBBLE_BIN" serve --http "$BUBBLE_HTTP" --dir "$BUBBLE_DATA" --dev || true
  purge_simulated
  exit 0
fi

# A rebuild has to replace the running services, not race them for the port.
tmux kill-session -t "$BUBBLE_TMUX" 2>/dev/null || true
# The session that just went down takes its simulated people with it.
purge_simulated

# --dev prints logs and SQL into the pane, which is the whole reason to look at
# one. remain-on-exit keeps a crashed service's last output on screen instead of
# closing the window on the error you needed to read.
#
# When `serve` stops on its own —Ctrl-C in the pane, or a crash— the window
# purges the simulated people before showing its last output. `trap : INT`
# keeps the shell alive through Ctrl-C (a handler, not an ignore: `serve` still
# gets the signal). Killing the session skips this; stop.sh and the purge above
# cover that.
tmux new-session -d -s "$BUBBLE_TMUX" -n server \
  "trap : INT; BUBBLE_DEV_DEMO=1 BUBBLE_HTTP=$BUBBLE_HTTP BUBBLE_REPOS=$BUBBLE_REPOS $BUBBLE_BIN serve --http $BUBBLE_HTTP --dir $BUBBLE_DATA --dev; $BUBBLE_BIN simulated purge --dir $BUBBLE_DATA"
tmux set-option -t "$BUBBLE_TMUX" -w remain-on-exit on >/dev/null

# vite, in its own window. It proxies /api and /mcp back to the server, so there
# is one origin in development exactly as there is in production.
if [[ -d frontend/node_modules ]]; then
  tmux new-window -d -t "$BUBBLE_TMUX" -n ui -c "$PWD/frontend" \
    "BUBBLE_DEV_BACKEND=http://$BUBBLE_HTTP bun run dev --port $BUBBLE_UI_PORT"
  tmux set-option -t "$BUBBLE_TMUX:ui" -w remain-on-exit on >/dev/null
else
  echo "frontend/node_modules is missing — run \`just dev install\` for the UI window" >&2
fi

banner
cat <<MSG
  detach     Ctrl-b d          (services keep running)
  stop       just dev stop

MSG

# Attach only from a terminal, so this stays runnable from a script or CI. Inside
# an existing tmux, attaching would nest one session in another — switch instead.
if [[ ! -t 0 ]]; then
  echo "  (not a terminal — session left running detached)"; echo
elif [[ -n "${TMUX:-}" ]]; then
  tmux switch-client -t "$BUBBLE_TMUX"
else
  tmux attach-session -t "$BUBBLE_TMUX"
fi
