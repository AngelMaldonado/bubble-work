#!/usr/bin/env bash
# Start the dev instance over.
#
#   just reset             delete the local data; restart dev if it was running
#   just reset --dummy     and then fill it with the whole sample (`just dev seed`)
#   just reset --yes       do not ask (also needed when not at a terminal)
#
# The database and the workspace repositories go TOGETHER: a database without
# its repos (or the other way round) is an instance that points at documents it
# does not have. The superuser and person from .env come back on the next start.
# shellcheck source=./env.sh
. "$(dirname "$0")/env.sh"

usage() { sed -n '4,6p' "$0" | sed 's/^# \{0,1\}//' >&2; }

dummy="" yes=""
for arg in "$@"; do
  case "$arg" in
    --dummy) dummy=1 ;;
    --yes | -y) yes=1 ;;
    -h | --help | help) usage; exit 0 ;;
    *) usage; exit 2 ;;
  esac
done

# Only the local instance: the seeds refuse anything else, and so does this.
host="${BUBBLE_HTTP%:*}"
case "$host" in
  127.0.0.1 | localhost | 0.0.0.0 | "") ;;
  *) echo "reset: BUBBLE_HTTP is $BUBBLE_HTTP, not a local server" >&2; exit 1 ;;
esac
for dir in "$BUBBLE_DATA" "$BUBBLE_REPOS"; do
  case "$dir" in
    "" | / | "$HOME" | .) echo "reset: refusing to delete '$dir'" >&2; exit 1 ;;
  esac
done
if [[ -n "$dummy" && ( -z "${BUBBLE_DEV_SUPERUSER_EMAIL:-}" || -z "${BUBBLE_DEV_SUPERUSER_PASSWORD:-}" ) ]]; then
  echo "reset: --dummy writes as the person in .env; set BUBBLE_DEV_SUPERUSER_EMAIL / _PASSWORD" >&2
  exit 1
fi

if [[ -z "$yes" ]]; then
  if [[ ! -t 0 ]]; then
    echo "reset: not a terminal; pass --yes to delete without asking" >&2
    exit 1
  fi
  read -r -p "This deletes $BUBBLE_DATA and $BUBBLE_REPOS. Type yes to continue: " answer
  [[ "$answer" == yes ]] || { echo "nothing deleted"; exit 1; }
fi

running=""
if tmux has-session -t "$BUBBLE_TMUX" 2>/dev/null; then
  running=1
  scripts/stop.sh
fi
rm -rf "$BUBBLE_DATA" "$BUBBLE_REPOS"
echo "deleted $BUBBLE_DATA and $BUBBLE_REPOS"

if [[ -z "$dummy" && -z "$running" ]]; then
  echo "\`just dev\` migrates a fresh one."
  exit 0
fi

# Start detached (stdin is not a terminal), so this script keeps going.
scripts/dev.sh </dev/null >/dev/null
api="http://${BUBBLE_HTTP/0.0.0.0/127.0.0.1}"
for _ in $(seq 1 120); do
  curl -fsS "$api/api/health" >/dev/null 2>&1 && break
  sleep 0.5
done
curl -fsS "$api/api/health" >/dev/null 2>&1 || {
  echo "reset: the server did not come up; see \`tmux attach -t $BUBBLE_TMUX\`" >&2
  exit 1
}
echo "dev running in tmux session $BUBBLE_TMUX ($api)"

if [[ -n "$dummy" ]]; then
  scripts/seed/seed.sh
fi

if [[ -t 0 && -t 1 ]]; then
  if [[ -n "${TMUX:-}" ]]; then tmux switch-client -t "$BUBBLE_TMUX"; else tmux attach-session -t "$BUBBLE_TMUX"; fi
else
  echo "attach: tmux attach -t $BUBBLE_TMUX"
fi
