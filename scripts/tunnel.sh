#!/usr/bin/env bash
# `just dev tunnel`: a public https URL for the dev UI, through a Cloudflare
# quick tunnel (no account), in the window `tunnel` of the dev session. For
# what must reach the instance from outside, such as GitHub's webhooks, which
# refuse localhost: open the app at that URL and a webhook registered from it
# points there. The URL changes every time the tunnel starts; a webhook
# registered from an old one stops arriving, so link the repository again.
#   just dev tunnel        start it, or print the URL of the one running
#   just dev tunnel stop   close it
# shellcheck source=./env.sh
. "$(dirname "$0")/env.sh"

win="$BUBBLE_TMUX:tunnel"

if [ "${1:-}" = stop ]; then
  if tmux kill-window -t "$win" 2>/dev/null; then echo "tunnel closed"; else echo "no tunnel is running"; fi
  exit 0
fi
[ -z "${1:-}" ] || { echo "usage: just dev tunnel [stop]" >&2; exit 2; }

command -v cloudflared >/dev/null 2>&1 || { echo "tunnel: cloudflared is not installed (brew install cloudflared)" >&2; exit 1; }
tmux has-session -t "$BUBBLE_TMUX" 2>/dev/null || { echo "tunnel: the dev session is not running; start it with just dev" >&2; exit 1; }

url() {
  tmux list-panes -t "$win" -F '#{pane_id}' 2>/dev/null |
    while IFS= read -r pane; do tmux capture-pane -p -J -S - -t "$pane" 2>/dev/null; done |
    grep -oE 'https://[a-z0-9-]+\.trycloudflare\.com' | tail -1
}

if ! tmux list-windows -t "$BUBBLE_TMUX" -F '#{window_name}' | grep -qx tunnel; then
  tmux new-window -d -t "$BUBBLE_TMUX" -n tunnel \
    "cloudflared tunnel --no-autoupdate --url http://localhost:$BUBBLE_UI_PORT"
  tmux set-option -t "$win" -w remain-on-exit on
fi

for _ in $(seq 1 120); do
  u=$(url)
  if [ -n "$u" ]; then
    # Add the pinned QR banner pane when the tunnel window only has cloudflared.
    if [ "$(tmux list-panes -t "$win" 2>/dev/null | wc -l | tr -d ' ')" -eq 1 ] && command -v bun >/dev/null 2>&1; then
      tmux split-window -v -b -l 70% -t "$win" -c "$PWD" \
        "bun scripts/lib/qr.ts --banner --hold $u http://localhost:$BUBBLE_UI_PORT/" 2>/dev/null || true
    fi
    echo "$u"
    if command -v qrencode >/dev/null 2>&1; then
      echo >&2
      qrencode -t ANSIUTF8 -m 2 "$u" >&2
      echo >&2
    elif command -v bun >/dev/null 2>&1; then
      qr_out=$(bun scripts/lib/qr.ts "$u" 2>/dev/null || true)
      if [ -n "$qr_out" ]; then
        printf '\n%s\n\n' "$qr_out" >&2
      fi
    fi
    echo "  the dev UI, public; scan the QR on mobile or register GitHub webhooks from it" >&2
    echo "  close it: just dev tunnel stop   its log: tmux attach -t $BUBBLE_TMUX (window tunnel)" >&2
    exit 0
  fi
  /bin/sleep 0.5
done
echo "tunnel: no URL within 60 s; look at its window: tmux attach -t $BUBBLE_TMUX (window tunnel)" >&2
exit 1
