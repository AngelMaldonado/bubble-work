# Development

## Setup

Requires Go 1.27, [bun](https://bun.sh) (never npm), [just](https://just.systems),
tmux, git and Python 3 (for the seed and lab scripts).

```sh
cd frontend && bun install && cd ..
just hooks    # once per clone: pre-commit runs `just check`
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

Go has no hot reload: after a `.go` change, run `just dev` again. `just stop`
ends the session. `just seed` fills the dev server with example data.

## Recipes

| Recipe | What it does |
|---|---|
| `just dev` / `just stop` | Run or stop the dev session |
| `just check` | `go mod tidy` check, gofmt, vet, build, svelte-check, frontend tests, live suite |
| `just test` | Go tests plus the live suite |
| `just build` | Binary to `dist/bubble`; builds the bundle first if `web/dist` is empty |
| `just bundle` | Rebuild the SPA into `web/dist` |
| `just migrate up\|down 1\|history-sync` | Migrations against `BUBBLE_DATA` |
| `just person <email> <password> [lead\|member]` | Create a person |
| `just superuser upsert <email> <password>` | Create or update a superuser |
| `just seed [tags\|docs\|fury\|agents\|artifacts]` | Example data in the dev server |
| `just fury listen\|lab …` | Fury webhook receiver and the HTTPS lab on reko-3 |
| `just release-preview` | The next version and its notes; publishes nothing |
| `just hotfix start\|ship` | Fix what is released in a separate worktree (see below) |
| `just reset` | Delete the local database (asks first) |

Every recipe is a thin call into `scripts/`:

```
scripts/
  build.sh check.sh dev.sh stop.sh env.sh person.sh test.sh
  release/   version.sh, notes.sh, ci-seen.sh
  seed/      seed.sh, seed_*.py, simulated.sh
  lab/       fury webhook receiver and lab, webhook and AI proxy fakes
```

## Tests

| Command | Scope |
|---|---|
| `go test ./...` | Go unit tests |
| `cd frontend && bun run check && bun test tests` | Types and frontend tests |
| `scripts/build.sh && BUBBLE_TEST_PORT=8197 scripts/test.sh` | The live suite |

The live suite starts a throwaway server and proves API rules, MCP tools and
heat over HTTP. It uses `dist/bubble` as it finds it and only builds when the
binary is missing, so **build first** or a stale binary gives false failures.
`BUBBLE_TEST_PORT` (default 8099) sets the port and the scratch directories,
so two suites can run side by side.

Heat, buoyancy and anything derived must stay pure functions of rows plus
`now`; test them with a fixed `now`.

## Conventions

- English in code, comments, docs and commit messages. The UI and server
  messages are Spanish until the language work lands.
- [Conventional Commits](https://www.conventionalcommits.org). The type decides
  the release: `feat` minor, `fix`/`perf` patch, `!` or `BREAKING CHANGE` major;
  `docs`, `chore`, `style`, `refactor`, `test` release nothing.
- A schema change is a new file in `migrations/`, never an edit to an old one.
- `web/dist` is built, never committed.

## CI

Three workflows. They run wherever the repository variable `RUNS_ON` says
(Settings → Secrets and variables → Actions → Variables). Today that is
`["self-hosted","Linux","X64"]`: the runner `bubble-work` on reko-3, managed
by Runner Fleet, running as an unprivileged user with its own Docker-in-Docker.
Without the variable, jobs fall back to `ubuntu-latest`, so deleting it moves CI
back to GitHub without a commit. A pull request from a fork never runs on
reko-3.

- **`check.yml`** runs `scripts/check.sh` on pull requests to `main`.
- **`release.yml`** runs on pushes to `main`: it checks the tree (unless
  already seen), and when the commits since the last tag contain a `feat` or
  `fix`, it tags the next version, builds the bundle and the binaries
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

Work happens on `wip`. `main` only moves through a release: merging to `main`
is what publishes. Do not push to `main` by hand.

A fix to what is released, while `wip` is mid-work, goes through a hotfix
worktree:

```sh
just hotfix start   # ../bubble-work-hotfix, clean, on origin/main, own ports and tmux session
# commit fix: … there
just hotfix ship    # push `hotfix`, open the PR hotfix → main
```

The merge releases as usual (it must be `fix:` or `perf:` to publish), and
`backmerge.yml` then opens the `main → wip` pull request.
