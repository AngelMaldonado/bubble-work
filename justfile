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

# Delete the local instance's data and start over. `dummy`: then seed the whole sample. `yes`: do not ask.
reset *args:
    @scripts/reset.sh "$@"

# Every check, on reko-5 in a container (BUBBLE_TEST_HOST), as CI runs them.
# `fast`: without the build and the live suite, as the pre-commit hook runs them. `live`: the live suite alone. `local …`: the same here.
# `bubblebar`: BubbleBar's self-update end to end, on this Mac.
test *args:
    @scripts/remote-test.sh "$@"

# Publish wip: ask the version, show what goes out, PR to main, wait for green, tag, fast-forward main. `yes <version>`: do not ask. `plan [version]`: what it would do, touching nothing. Also `hotfix start|ship`.
deploy *args:
    @scripts/release/deploy.sh "$@"
