#!/usr/bin/env bash
# AI fury from the terminal.
#
#   just dev fury listen [port]     example receiver for the traffic-light webhook:
#                               checks the signature and shows one light per person.
#                               The secret goes in BUBBLE_FURY_SECRET.
#   just dev fury lab up|relay|test|state|logs|status|stop   HTTPS lab on reko-3.
set -euo pipefail
cd "$(dirname "$0")/../.."
case "${1:-}" in
  listen) shift; exec python3 scripts/lab/fury_receiver.py "$@" ;;
  lab)
    shift
    # shellcheck source=scripts/env.sh
    . scripts/env.sh
    exec python3 scripts/lab/fury_lab.py "$@"
    ;;
  *) echo "usage: just dev fury listen [puerto] | lab up|relay|test|state|logs|status|stop" >&2; exit 1 ;;
esac
