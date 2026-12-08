# Architecture

One Go binary. PocketBase is embedded as a framework and carries the SQLite
database, identity, API rules, realtime and the admin dashboard. Bubble Work's
model is mounted on top of it, and the web app is embedded in the binary.

```
                 browser (Svelte SPA)          agent (MCP client)
                        │  REST + realtime            │  /mcp, Bearer token
                        ▼                             ▼
   ┌──────────────────────────── bubble serve ────────────────────────────┐
   │  PocketBase routes + rules        internal/mcpapi  (tools)            │
   │                │                          │                           │
   │                └──────► internal/bubble ◄─┘   one operation, two doors│
   │                          │        │                                   │
   │            internal/tree │        │ events, rows                      │
   │       (file + git commit)│        ▼                                   │
   │                          ▼     pb_data/  (SQLite, uploads, backups)   │
   │                       repos/<workspace>/  (one git repo each)         │
   └───────────────────────────────────────────────────────────────────────┘
```

## Code layout

| Path | What lives there |
|---|---|
| `cmd/bubble/` | `main.go` (PocketBase plus Bubble's hooks), `boot` (launcher), `person`, `simulated`, `POST /api/update`, the WhatsApp channel registration |
| `internal/bubble` | The operations both REST and MCP call (`ops.go`), plus teams, people, tokens, sequence, planner, fury, webhooks, artifacts, prompts |
| `internal/mcpapi` | The MCP tools on `/mcp`, and an in-process client for Grill Me |
| `internal/tree` | The markdown store: path → entity, a lock per path, one git commit per write |
| `internal/md` | Markdown regions, checkboxes, surgical edits |
| `internal/heat` | Heat, bands and priority as pure functions; `now` is a parameter |
| `internal/fury` | The AI fury classifier |
| `internal/grillme` | The server-side planning chat, through an OpenAI-compatible proxy |
| `internal/dumper` | The Dumper: labels each Dump item through the model, finds repeats by embedding (vectors in `dump_vectors`, searched in memory) and tidies `dump_themes` daily |
| `internal/watcher` | The Watcher: on a schedule, gathers each team's window of work and wraps it up through the model (`watch_runs`, `watch_reports`) |
| `internal/aiedit` | Edit with AI: the model's proposal for a Markdown text or a selected passage of it (`POST /api/ai/edit`). It never writes: the person applies it through the screen's own save |
| `internal/llm` | The one model client: the instance's OpenAI-compatible proxy (Settings → AI), a forced-tool `Call` for structured answers, transcription, images (project mascots), and a `Fake` for tests |
| `internal/channels` | Dump channels compiled into the binary (WhatsApp; build with `-tags nowhatsapp` to leave it out) |
| `internal/boot`, `internal/release` | Launch, health check, rollback; download and SHA256 check of a release |
| `migrations/` | Versioned PocketBase migrations: the schema and every API rule |
| `prompts/` | What agents are told (the guide, connect prompt, grill protocols), embedded and editable by a lead in the app |
| `frontend/` | Svelte 5, Tailwind 4 and Skeleton, built with bun into `web/dist`. Installable (manifest); a build also writes `sw.js` (`pwa/sw.js`), which keeps the app's own files and shows `offline.html` without a network: never data, nothing written offline |
| `web/` | Embeds `web/dist`. The bundle is built, never committed. |
| `docker/` | The image, the compose files, and the fury lab |
| `scripts/` | Everything `just` calls: `release/`, `seed/`, `lab/` and the top-level dev scripts |

## Rules the code keeps

- **One operation, two doors.** REST handlers and MCP tools call the same
  function in `internal/bubble`. A rule or a log entry goes there, once. A
  declared operation (`opdecl.go`) makes it structural: one `Op[In, Out]`
  carries its input type, its routes and its tool, and both doors mount it.
- **One guard, typed errors.** Who may act is asked through `Act(…)` (a
  person, a team, a lead, a switch); errors carry a kind and `Fail` turns it
  into the status (400, 403, 404, 409). The message stays translatable: the
  language middleware renders it at the edge.
- **Derived, never stored.** Heat, priority, lifecycle and fury are computed
  from rows plus `now`. No column lets anyone write the verdict over its inputs.
  The Watcher's assessment is a row like any other input: it expires
  (`valid_until`), and a person's light reads it on top of the rules
  (`internal/bubble/watchfactor.go`).
- **Events are the record of what happened.** Every write appends to `events`;
  heat and webhooks read that table instead of keeping their own count.
- **Groups, not names.** Thread states are matched by group (`backlog`,
  `unstarted`, `started`, `completed`, `cancelled`), never by their label.
- **Rules are proved live.** API rules live in migrations and are tested
  against a running server (`scripts/test.sh`), not assumed.

## Data on disk

```
pb_data/                 PocketBase: data.db, uploaded files, backups
repos/<workspace-slug>/  one git repository per workspace
  README.md                the workspace's front page and conventions
  threads/                 one .md per thread, plus an optional folder beside it
  docs/                    the wiki, nested freely
    <repo>/                  a linked GitHub repository's docs/, synced; while one syncs, all of docs/ is read-only
  assets/                  images, flat
    github/<repo>/           the images of a synced repository's docs/, mirrored
bin/                     (deployed only) binaries managed by `boot`
```

Any other path in a workspace is refused, and only `.md`, `.excalidraw` and
images under `assets/` can be written. The markdown file is the record; the
database holds its path and metadata. Back up `pb_data` and `repos` **together**,
because a commit without its row, or a row without its file, means nothing.

## Writing a document

1. The caller sends the edit with `base`, the hash it read.
2. `internal/tree` takes the path lock and compares hashes. If the file changed,
   the write is refused and the error carries the current hash.
3. The file is written and committed, and an event is appended. Events under
   `threads/` warm the thread; events under `docs/` and `README.md` do not.
4. Realtime subscribers (open tabs) receive the change.

A folder synced from GitHub (`internal/bubble/wiki_github.go`) is refused to
every write, rename and delete in `internal/bubble`, whichever door it came
through. The sync itself writes through `tree.Batch`: the whole change in one
commit, then one `doc-changed` event on the workspace. It runs in the
background after the push webhook answers; a failure is retried by a cron.

## Boot and updates

The installed binary runs `bubble boot`, which serves nothing itself. It keeps
versions under `BUBBLE_BIN_DIR` (`versions/`, `current`, `last-good`,
`failed`), launches the current one as a child and watches `/api/version`. If a
new version never answers, it goes back to the last good one. The in-app update
button (`POST /api/update`, global lead) downloads a release, checks its SHA256,
copies the database and restarts the child. An image carrying a newer version
than the volume's is adopted on start the same way.

Migrations run when the child starts and are one-way: a rollback restores the
binary, not the schema. That is why an update copies the database first.

## Configuration

The binary reads four environment variables. Everything else is set in the app.

| Variable | Default | Meaning |
|---|---|---|
| `BUBBLE_HTTP` | `127.0.0.1:8090` | Listen address for `boot` (`serve` takes `--http`) |
| `BUBBLE_DATA` | `./pb_data` | PocketBase data directory for `boot` (`serve` takes `--dir`) |
| `BUBBLE_REPOS` | `./repos` | Where workspace repositories live |
| `BUBBLE_BIN_DIR` | `bin/` beside the data directory | Where `boot` keeps versions |
