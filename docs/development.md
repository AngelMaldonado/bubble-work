# Development

## Setup

Requires Go 1.27, [bun](https://bun.sh) (never npm), [just](https://just.systems),
tmux, git and Python 3 (for the seed and lab scripts).

```sh
just dev install   # frontend toolchain
just dev hooks     # once per clone: pre-commit runs `just test fast`
just dev
```

`just dev` builds the binary, creates or updates the dev superuser and person
from `.env` (defaults in `scripts/env.sh`; copy `.env.example` to change them),
and opens tmux session `bubble`:

| URL | What |
|---|---|
| <http://localhost:5173> | Vite with hot reload. Use this one. |
| <http://127.0.0.1:8090> | The Go server with the last built bundle |
| <http://127.0.0.1:8090/_/> | PocketBase dashboard |

Go has no hot reload: after a `.go` change, run `just dev` again.
`just dev stop` ends the session; `just dev seed` fills it with example data.
`just reset` deletes the local database and repositories and starts over;
`just reset dummy` then seeds the whole sample (about a minute and a half).

## Recipes

Four verbs; everything else is a sub-verb.

| Recipe | What it does |
|---|---|
| `just dev` | Build and run the dev session: server, UI, a Cloudflare quick tunnel with a scannable QR code (window `tunnel`, `BUBBLE_DEV_TUNNEL=0` leaves it out) and, on macOS, BubbleBar Dev (window `desktop`, rebuilt on every change; `BUBBLE_DEV_DESKTOP=0` leaves it out, `just dev desktop` runs only it) |
| `just dev stop \| seed \| person \| superuser \| migrate` | Manage the local instance (`just dev help` lists them) |
| `just dev tunnel [stop]` | Print the running dev tunnel's public https URL and QR code, or start one if stopped (Cloudflare quick tunnel, window `tunnel`). Open the app there on mobile or to link a repository with a GitHub token: GitHub refuses webhooks to localhost. The URL changes on every start; link the repository again after one. |
| `just dev users` | List existing seeded/demo users and the configured dev account, with roles, deleted status and passwords or credential locations (read-only; server not required) |
| `just reset [dummy] [yes]` | Delete the local data and start over; `dummy` seeds the whole sample |
| `just dev build \| bundle \| install \| clean \| hooks \| fury` | Build, toolchain, hooks, the fury lab |
| `just test` | Everything: the fast checks, then build and the live suite. What CI runs. |
| `just test fast` | Fast checks: tidy, gofmt, vet, Go tests, svelte-check, frontend tests. The pre-commit hook. |
| `just test live` | Build and run the live suite alone |
| `just test local [fast\|live]` | The same, on this machine instead of the test host |
| `just deploy [version]` | Publish `wip` (below): asks the version, shows what goes out and asks to go |
| `just deploy yes <version>` | The same without asking (no terminal: agents) |
| `just deploy plan [version]` | The guards, the next version, its notes and what the deploy would do on GitHub; touches nothing |
| `just deploy hotfix start \| ship` | Fix what is released in a separate worktree (below) |

`just test` runs on the test host (reko-5, or `BUBBLE_TEST_HOST`): it copies
the working tree there, committed or not, and runs `scripts/check.sh` in a
container built from `scripts/testenv/Dockerfile`. What git ignores stays
here, and `.env` always does. `BUBBLE_TEST_HOST=local` runs everything here.

Under `just dev` the device broker listens on `:8883` with a CA of its own
(`pb_data/mqtt/`, covering this machine's LAN addresses). `just dev firmware
build` compiles `firmware/` on ESP Build; flash it from its page (or its MCP),
then claim the board in Settings → Devices.

Every recipe is a thin call into `scripts/`. `build.sh` builds `bw` for every
target first (`bwdist.sh`, into `internal/bwdist/dist`, gitignored, with
`versions.json`: bw and BubbleBar carry their own versions in `cmd/bw/VERSION`
and `desktop/macos/VERSION`, bumped by hand when they change): the server
embeds it and serves it at `/bw/install`.

```
scripts/
  build.sh bwdist.sh check.sh dev.sh → dev.ts stop.sh env.sh person.sh test.sh
  lib/       cli-pipeline.ts, format.ts: the terminal pipelines (Bun, @clack/prompts;
             package.json and bun.lock in scripts/)
  release/   deploy.sh → deploy.ts, version.ts, version.sh, notes.sh,
             ci-seen.sh, ci-gh.sh, hotfix.sh
  seed/      seed.sh, seed_*.py, simulated.sh
  lab/       fury webhook receiver and lab, webhook and AI proxy fakes
```

## The demo bubble

Under `vite dev` a 🫧 floats in the bottom-right corner: one place to see the
app in different use cases without setting them up by hand.

| Section | What it does | How |
|---|---|---|
| Who is looking | Sign in as a team lead, a member, a member of two teams or a newcomer; "Back to me" | Real people (`@demo.test`), made on first use in the team in view |
| Features | A team's switches (inherit, on, off), all or no sidebar views, theme, language | Real, as the person in `.env` |
| Fury and the Watcher | The demo AI on or off; wrap up the team's last 14 days | Real: an AI inside the dev server, a full Watcher run |
| | The AI head at any level, a Watcher adjustment, a wrap-up in any personality, sample lead summaries, the wrap-up sheet's paper (or today's) and showing it again after reading | Forced in the browser |
| Edge states | A slow server, server errors, offline, the newcomer, a team with long names | Forced in the browser, except the long-names team (real) |

Demo accounts can also sign in at the normal app login with password
`demo1234` (`@simulado.test` accounts use `simulado1234`). Run `just dev users`
to list existing accounts. Older demo accounts had random passwords; the
command prints the `just dev person` commands to reset them. Deleted accounts
cannot sign in, and the PocketBase dashboard requires a separate superuser.

The real part is `internal/devdemo`, mounted only when `just dev` sets
`BUBBLE_DEV_DEMO=1`, and it answers only to a global lead. The forced part is
`frontend/src/lib/demo.svelte.ts`, a hook in `api.call` that a build never
installs. Forced states stay in `localStorage` until "Clear forced states";
the badge counts them.

## Tests

| Command | Scope |
|---|---|
| `just test fast` | Everything except the live suite |
| `just test live` | The live suite, after a build |
| `BUBBLE_TEST_PORT=8197 just test local live` | The live suite here, on another port (on the test host each run has its own container) |

The live suite starts a throwaway server and proves API rules, MCP tools and
heat over HTTP. Called directly, `scripts/test.sh` uses `dist/bubble` as it
finds it, so a stale binary gives false failures; `just test live` builds first.
`BUBBLE_TEST_PORT` (default 8099) sets the port and the scratch directories,
so two suites can run side by side.

Heat, buoyancy and anything derived must stay pure functions of rows plus
`now`; test them with a fixed `now`.

## Conventions

- English in code, comments, docs and commit messages. The UI and server
  messages are Spanish until the language work lands.
- [Conventional Commits](https://www.conventionalcommits.org). The type decides
  whether there is a release and suggests its number: `feat` minor, `fix`/`perf`
  patch, `!` or `BREAKING CHANGE` major; `docs`, `chore`, `style`, `refactor`,
  `test` release nothing. `just deploy` asks for the number, prefilled with the
  suggestion.
- A schema change is a new file in `migrations/`, never an edit to an old one.
- `web/dist` is built, never committed.

## CI

Three workflows. They run wherever the repository variable `RUNS_ON` says
(Settings → Secrets and variables → Actions → Variables). Today that is
`["self-hosted","Linux","X64"]`: the runner `bubble-work` on reko-3, managed
by Runner Fleet, running as an unprivileged user with its own Docker-in-Docker.
Without the variable, jobs fall back to `ubuntu-latest`, so deleting it moves CI
back to GitHub without a commit.

- **`check.yml`** runs `scripts/check.sh all` on pull requests to `main`. A
  pull request from a fork is skipped.
- **`release.yml`** runs on pushes to `main`: it checks the tree (unless
  already seen), and publishes the version `just deploy` tagged on HEAD; a
  release that arrives untagged (a hotfix) gets the next version from its
  commits. It builds the bundle and the binaries
  (`linux/amd64`, `linux/arm64`, `darwin/arm64`, plus `SHA256SUMS`), publishes a
  GitHub release with the generated notes, and pushes the image as `:vX.Y.Z`
  and `:stable` for amd64 and arm64.
- **`backmerge.yml`** runs on pushes to `main`. If `main` has commits `wip`
  lacks (merges aside), it opens or updates a `main → wip` pull request. It
  needs "Allow GitHub Actions to create and approve pull requests" enabled.

The runner has no `gh`; `scripts/release/ci-gh.sh` downloads it into the job's
temp directory before anything can push a tag.

**A passed tree is not checked twice.** After a pass, CI pushes `HEAD` to
`refs/ci/check/<tree-hash>`. Before checking, `scripts/release/ci-seen.sh` looks
for that ref and skips the job if it points at a commit with the same tree, so
a merge whose tree equals the tested PR is not re-run. Only CI writes the mark.

```sh
git ls-remote origin 'refs/ci/check/*'              # trees that passed
git push origin --delete refs/ci/check/<tree-hash>  # forget one
```

## Branches and releases

Work happens on `wip`; pushing it releases nothing. `main` only moves through
`just deploy`, a terminal pipeline in five numbered steps (`just deploy plan`
runs the first two and lists the rest, touching nothing):

```
guards ─▶ runner online? ─▶ version, what goes out, ask ─▶ push wip ─▶ PR wip → main ─▶ checks
   green ─▶ tag the version ─▶ main fast-forwards to wip ─▶ release.yml ─▶ "released vX.Y.Z <url>"
   red   ─▶ failing job and step named; PR stays open; fix on wip, run again
```

- **Guards:** on `wip`, nothing uncommitted, `wip` contains `origin/main` and
  `origin/wip`, and at least one `feat`, `fix` or `perf` since the last tag.
- **Runner:** if `RUNS_ON` names the self-hosted runner and it is offline, it
  stops at once (or within a minute, if it goes offline while it waits).
- **Waiting:** no time limit, for the checks or for `release.yml`: the line
  shows how long it has waited. It stops only on a failed or cancelled check,
  a failed release, or the runner offline.
- **Version:** typed by the person, prefilled with what the commits suggest
  (`version.sh`). It must read X.Y.Z, come after the last tag and be free.
- **Ask:** the commit count and the notes, then yes or no. Without a terminal
  it stops and names `just deploy yes <version>`.
- **Tag:** after green, the deploy tags the version on the tested commit and
  pushes the tag before `main` moves; `release.yml` publishes that tag instead
  of counting its own. If `main` cannot move, the tag is taken back.
- **PR:** title `release vX.Y.Z`, body from the release notes. An open PR is
  reused.
- **Merge:** a fast-forward push of `main`, not GitHub's merge button, so
  history stays linear and `wip` never diverges. GitHub marks the PR merged.

A fix to what is released, while `wip` is mid-work, goes through a hotfix
worktree:

```sh
just deploy hotfix start   # ../bubble-work-hotfix, clean, on origin/main, own ports and tmux session
# commit fix: … there
just deploy hotfix ship    # push `hotfix`, open the PR hotfix → main
```

The merge releases as usual (it must be `fix:` or `perf:` to publish). Nobody
runs `just deploy` for it, so CI counts its number: the next patch. Then
`backmerge.yml` opens the `main → wip` pull request.
