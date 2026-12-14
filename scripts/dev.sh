#!/usr/bin/env bash
# `just dev`: the dev session (scripts/dev.ts, a terminal pipeline) and the
# sub-verbs for everything about the local instance.
# shellcheck source=./env.sh
. "$(dirname "$0")/env.sh"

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
       just dev desktop [build|stop]  only BubbleBar Dev (just dev runs it too)
       just dev tunnel [stop]        public https URL + QR for the UI (just dev runs it too)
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
  tunnel) shift; exec scripts/tunnel.sh "$@" ;;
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

# The session itself (build, accounts, tmux) is a terminal pipeline in Bun:
# scripts/dev.ts. Its dependencies are pinned by scripts/bun.lock; installing
# them is a no-op when they already are.
export BUBBLE_DEV_SUPERUSER_EMAIL BUBBLE_DEV_SUPERUSER_PASSWORD BUBBLE_DEV_DESKTOP BUBBLE_DEV_TUNNEL BUBBLE_DEV_PUBLIC_BOARD_TOKEN
command -v bun >/dev/null 2>&1 || { echo "dev: bun is not installed (https://bun.sh)" >&2; exit 1; }
bun install --cwd scripts --frozen-lockfile --silent
exec bun scripts/dev.ts
