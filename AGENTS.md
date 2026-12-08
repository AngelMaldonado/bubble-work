# AGENTS.md

Rules for coding agents working on this repository. Claude Code loads it
through `CLAUDE.md`; Codex reads it directly.

Read [README.md](README.md) and [docs/concepts.md](docs/concepts.md) before
non-trivial work, and [docs/architecture.md](docs/architecture.md) before
touching the server.

## The model, in five rules

- **Heat is evidence, never motion.** Only these warm: a write to a thread's
  document, creating a thread, reaching a `completed` state, linking evidence.
  Comments, state changes, renames, labels, tags, relations, presence, wiki
  writes and identical saves never do.
- **Buoyancy does not change by accident.** Heat, the four bands and the heat
  window (`cycle_hours`) are behaviour people rely on. Anything new you add
  must not warm anything, nor count as pulse in the `thread_evidence` view;
  prove it with a test (see `internal/bubble/flowlog_test.go`).
- **Derived, never stored.** Heat, priority, lifecycle and fury are pure
  functions of rows plus `now` (a parameter). Do not add a column that stores a
  verdict over its inputs. Three stored AI-written things are allowed. The Watcher's
  assessment (`watch_reports`): an input row with a `valid_until`, written only
  by `internal/watcher`, that moves a person's light by at most one level. And
  the Dumper's labels and themes (`dump_items` title/kind/summary/theme/signal,
  `dump_themes`), written only by `internal/dumper`, describing inputs; a
  person's edit always wins. And a person's Reports (`reports`), written only
  by `internal/report`: an AI on their machine drafts it, they confirm it; the
  draft is kept apart from their answers and what expiry applied is marked
  `by_expiry`. None of them touches heat, priority or a thread's or bubble's
  fury: publishing a Report writes through the normal operations, and those
  warm. A Dump item's fade is derived, never stored.
- **One operation, two doors.** REST and MCP call the same function in
  `internal/bubble`. Put a rule or a log entry there, once.
- **Groups, not names.** Thread states are matched by group (`backlog`,
  `unstarted`, `started`, `review`, `completed`, `cancelled`), never by label.
- **The flow log is the model hooks.** Every thread state change is logged as
  `state-changed` by the hooks in `internal/bubble/events.go`, whatever door it
  came through. Go code that changes a state calls `setActor` before saving.

Threads carry a document, not a template: a name is required, nothing else.
A bubble or thread always starts with an owner, a person: its creator, unless
people are named (`ownedByCreator`, `internal/bubble/ops_people.go`). Only
people own; fury and buoyancy read people.
`## Definition of Done` and `## Logbook` are optional and appear at most once.

## Commands

| Need | Command |
|---|---|
| Run everything | `just dev` (tmux session `bubble`; Vite :5173, Go :8090). Re-run after a `.go` change. |
| Start the local data over | `just reset` (`just reset dummy`: with the whole sample) |
| Everything CI runs | `just test`: on reko-5 in a container (`scripts/remote-test.sh`); `just test local` runs it here |
| Fast checks | `just test fast` (also the pre-commit hook) |
| Live suite | `just test live` (builds first; on reko-5 it has its own container, so no port to pick) |
| Publish | `just deploy`, only when asked (`just deploy plan` to see what it would do) |

The shell may be zsh: quote globs such as `--include='*.go'`. Use bun, never
npm. If `.codegraph/` exists, use `codegraph explore "<question>"` before
grepping.

## Changing things

- **Schema:** a new migration in `migrations/`; never edit an applied one. API
  rules live there and are proved in the live suite.
- **A new operation is declared once** (`bubble.Declare(Op[In, Out]{…})`,
  `internal/bubble/opdecl.go`; see `pitch_ops.go`): its input type, its REST
  routes and its MCP tool (name, description, switch) in one place, mounted on
  both doors. Older operations still register by hand in `internal/mcpapi`
  and their route file; move one when you touch it. A tool never writes rows
  itself.
- **Checks go through a guard** (`bubble.Act(app, auth).Team(t).Lead(why).Feature("betting")`,
  `guard.go`), and **errors carry a kind** (`Forbidden`, `Invalid`,
  `NotFound`, or the sentinels `ErrDenied`, `ErrConflict`): a route answers
  `bubble.Fail(e, err)`, which picks the status. Not a lead is 403; a team's
  own thing hidden from a non-lead is `ErrDenied` (404).
- **`bw`** (`cmd/bw`, [docs/bw.md](docs/bw.md)) is a client of the MCP
  endpoint, standard library only: a new verb calls existing tools, never a
  route of its own. The server embeds it (`internal/bwdist`, built by
  `scripts/bwdist.sh` before the server) and serves it at `/bw/install`.
- **Prompts:** `prompts/*.md` are embedded defaults; a lead may have edited them
  in the app, so the file is not always what agents receive.
- **UI:** `frontend/`. `web/dist` is built, never committed. Which screen a
  route shows, to whom, lives in one table (`ROUTES`, `src/lib/routes.ts`).
  Pure computation (grouping, layout math, formatting) goes in a
  `src/lib/*.ts` module with a bun test, not inside a component.
- **Lead or not is per team in view.** A screen whose shape depends on being
  a lead (tabs, write controls, whole views) asks `teams.leadsHere` (the team
  picked in the sidebar; in "All teams", leading all of them), never the
  global role nor "leads some team": the same person leads one team and is a
  member of another.
- **3D icons** (`frontend/public/i3d`): follow the `i3d-icon` skill
  (`.agents/skills/i3d-icon`): Codex generates, its scripts verify and install.
- **Instances:** never touch a live instance from here. Production work happens
  in a tmux pane the owner can see.

## Writing

- English for code, comments, docs and commit messages. Translate the comments
  of a file you edit; do not sweep unrelated files.
- **Text a person or agent reads is English in the code, with a Spanish
  catalogue.** UI: `t('English text', { var })` from `lib/i18n.ts`, Spanish in
  `frontend/src/lib/i18n/es/<area>.ts`. Server: `i18n.Errorf("English %q", x)`
  (rendered in the caller's language at the edge) and `i18n.Sprintf(lang, …)`,
  Spanish in `internal/i18n/es_<area>.go`. MCP descriptions are English in
  code and rendered in the instance's language. Prompts live in `prompts/en/`
  and `prompts/es/`.
- Docs are short and current. No decision log, no changelog, no long rationale
  documents: code and docs speak. A doc never describes an intention as if it
  shipped; plans go in [docs/roadmap.md](docs/roadmap.md).
- [Conventional Commits](https://www.conventionalcommits.org); the type decides
  whether there is a release and suggests its number; the person deploying
  confirms the number (see [docs/development.md](docs/development.md)).

## Git

- Work on `wip`. Never push to `main` by hand: `main` moves only through
  `just deploy`, and that publishes.
- Commit or push only when asked.
- `v0-reko/` holds a copy of v0 data: it is gitignored and must never be
  committed. v0 itself is archived at the tag `v0-plane-as-record`.

## Tracking

Work on this repository is tracked in its own Bubble Work instance over MCP,
workspace `bubble-work` (see [CLAUDE.md](CLAUDE.md)). Search for the existing
thread before opening one, keep its document current, link commits as
evidence, and complete it only when it is done.
