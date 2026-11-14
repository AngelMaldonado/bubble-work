#!/usr/bin/env bash
# Example data in the DEVELOPMENT server.
#
#   just dev seed              everything below, in order (`just reset --dummy` does it on a fresh instance)
#   just dev seed flow         "Demo Flow": the 2.0 features with data in them (states, iterations,
#                          templates, roadmap, inbox, inventory, My space)
#   just dev seed tags         "Demo" teams, projects and threads with tags, for the Blobs view
#   just dev seed docs         the same at scale: ~450 documents with frontmatter in 3 teams
#   just dev seed fury         "Demo Furia": threads and bubbles at every fury level, and
#                          turns fury on in the dev server
#   just dev seed agents       simulated people and agents (@simulado.test) for Users and
#                          Tokens; purged when the dev server stops (`bubble simulated purge`)
#   just dev seed artifacts    a grill and an ephemeral markdown "Demo: …"
#
# Writes through the local server's API (BUBBLE_HTTP) as the person in .env,
# never against another instance. Running it again duplicates nothing.
# shellcheck source=./env.sh
. "$(dirname "$0")/../env.sh"

export BUBBLE_HTTP
export BUBBLE_DEV_SUPERUSER_EMAIL="${BUBBLE_DEV_SUPERUSER_EMAIL:-}"
export BUBBLE_DEV_SUPERUSER_PASSWORD="${BUBBLE_DEV_SUPERUSER_PASSWORD:-}"

ALL=(flow tags docs fury agents artifacts)

one() {
  case "$1" in
    flow) python3 scripts/seed/seed_flow.py ;;
    tags) python3 scripts/seed/seed_tags.py ;;
    docs) python3 scripts/seed/seed_docs.py ;;
    fury) python3 scripts/seed/seed_fury.py ;;
    agents) python3 scripts/seed/seed_agents.py ;;
    artifacts) python3 scripts/seed/seed_artifacts.py ;;
    *)
      echo "usage: just dev seed [${ALL[*]// / | }]" >&2
      exit 1
      ;;
  esac
}

if [[ $# -eq 0 ]]; then
  for what in "${ALL[@]}"; do
    echo "==> seed $what"
    one "$what"
  done
else
  for what in "$@"; do one "$what"; done
fi
