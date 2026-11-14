# Bubble Work: four verbs. Each one is a thin call into scripts/, so the same
# thing runs from a terminal, CI or an editor task.
#
# Configuration comes from .env (see .env.example); scripts/env.sh holds the
# defaults, so none of this needs a .env.

set positional-arguments

[private]
default:
    @just --list

# Run the app locally. `just dev help` lists the sub-verbs: stop, seed, person…
dev *args:
    @scripts/dev.sh "$@"

# Delete the local instance's data and start over. `--dummy`: then seed the whole sample. `--yes`: do not ask.
reset *args:
    @scripts/reset.sh "$@"

# Fast checks, as the pre-commit hook runs them. `all`: plus build and live suite, as CI. `live`: the live suite alone.
test mode="fast":
    @scripts/check.sh "$@"

# Publish wip: PR to main, wait for green, fast-forward main. Also `preview` and `hotfix start|ship`.
release *args:
    @scripts/release/release.sh "$@"
