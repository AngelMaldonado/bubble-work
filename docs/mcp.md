# MCP

Agents work in Bubble Work through its MCP server, as the person who owns the
token. What an agent writes is signed with that person's name, and it sees only
what that person sees.

## Connecting

| | |
|---|---|
| Transport | Streamable HTTP |
| URL | `https://<host>/mcp` |
| Auth | `Authorization: Bearer <token>` |
| Optional | `X-Bubble-Connect: <version>`, the version of the connect prompt the agent installed |

Connect the MCP server first. It's enough for routine work and targeted edits,
even across several pages. No CLI or skill installation is required. Create a
token in **Settings → Tokens**. The screen copies a ready prompt
(`prompts/<lang>/connect.md`) that configures **only that client** and checks
that `agents_md` is listed. With separate approval, the agent adds or replaces
a short section naming the project in its `CLAUDE.md`, `AGENTS.md` or equivalent.

A token acts as its owner. Revoke a leaked one from the same screen. The
Tokens screen flags outdated setup. Copy the current prompt with the existing
token to refresh it; reading the guide never changes local configuration.

All teams inherit the shared `AGENTS.md` guidelines. A published Planner or
Operator version still takes precedence for its role. Read the text in
**Prompts → Agents**.

### Profiles

A token opens a selected surface, chosen when it is created and changeable
later (`POST /api/tokens/{id}/profile`):

- **Work**, the default for new tokens: Lean's discovery and capture tools, with
  `work_open` instead of `thread_get`, plus `team_context`, `bet_lookup`,
  `inventory_list`, `artifact_create`, `artifact_append`, `artifact_read`,
  `artifact_wait`, `artifact_handoff`, `thread_create`, `document_edit`,
  `thread_update`, `evidence_add`, `submit_review`, and `report_collect`. It supports
  planning, delivery, and review without a CLI.
- **Lean**: fifteen tools (`agents_md`,
  `project_list`, `project_board`, `document_search`, `document_read`,
  `thread_get`, `sequence_next`, `dump_capture`, `for_you`, `team_list`,
  `cycle_cut`, `cycle_summary`, `todo_list`, `checkout_get`, `checkout_set`).
  The agent can find and read work but cannot edit threads over this
  connection. BubbleBar reads `for_you`, `team_list`, `cycle_cut`,
  `cycle_summary`, `todo_list` and `checkout_get`, and says "not today" with
  `checkout_set`.
- **Full**: the broader toolset, including tools to shape pitches.
  `bw login` issues a Full token for `bw` itself. Existing tokens retain their profiles.

A browser session (no token) is always full. A lean token that calls a tool it
does not list gets an unknown-tool error.

### Install the skills and native tools

**Operator** (`bubble-work`) delivers within an assigned bet or approved request.
**Lead** (`bubble-work-lead`) shapes pitches and prepares the betting table; a
person places the bet in Planner. **Grill Me** (`bubble-work-grill`) is shared
by both: it stress-tests decisions and teaches the private MCP grill workflow.
Hosted Grill Me uses the same decision guidelines. **Collect** (`/collect`) is
an explicit, local-session workflow for both roles. It publishes verified work
for one shared project without a draft or expiry. Matches add a Logbook line;
unmatched work stays in the Report. Run it once per day: it does not replace an
existing Report, including one created by `bw collect`. It only opens a private
grill for a consequential fact it cannot verify. Local history access and
forking depend on the assistant; raw transcripts never go to Bubble.
Installing a skill does not change a token or grant a team role.

Copy the **Bubble Work skill** install command in **Settings → Tokens**, or
run it directly from your trusted Bubble instance:

```sh
curl -fsSL https://<host>/skill/install.sh | bash
```

To try the client menu, approval prompts, and editor without changing your
skill or instructions files:

```sh
curl -fsSL https://<host>/skill/install.sh | bash -s -- --preview
```

Without a terminal, `--preview` just prints the install paths and guidance.

- **Claude Code and local Claude Desktop Code**: installs `bubble-work` under
  `~/.claude/skills/` and offers a small addition to `~/.claude/CLAUDE.md`.
- **Codex CLI and desktop**: installs it under `~/.agents/skills/` and offers
  the addition to `~/.codex/AGENTS.md` (or the active user override).
- **Claude Desktop chat and ChatGPT Desktop**: download the Operator and Grill
  Me ZIPs and the optional Lead or Collect ZIP. Import them in the app's Skills
  settings if supported; the installer does not change the chat apps.

The interactive picker preselects Claude Code and Codex when it finds their
commands, and detects Claude, ChatGPT, and Codex app bundles in macOS Applications
folders. Use the arrow keys and Space (or the numbered menu) to change the
selection. Operator and Grill Me are included. Lead and `/collect` are offered
separately and each defaults to Yes. The installer also offers the optional
[`bw`](bw.md) CLI on supported macOS and Linux builds and the **BubbleBar**
menu-bar app on macOS 13+ when the instance ships it. Use `--skills-only` to skip native
tools. Use `--with-lead` or `--operator-only` to skip the Lead prompt.
Use `--with-collect` or `--without-collect` to skip the `/collect` prompt.

Review the paths, then press Enter to approve or `n` to cancel. Existing skills
and an existing `~/Applications/BubbleBar.app` are left alone. Replacing `~/.bubble/bin/bw` is
shown in the review. The native files are checked against the instance's
SHA-256 manifest before installing. The menu-bar app is ad-hoc signed, not
notarized. Launch it yourself; installation never enables launch at login.
From then on BubbleBar updates itself. Its version is its own
(`desktop/macos/VERSION`, apart from the server's; bump it when the app
changes), and each instance says which one it serves in `/bw/versions.json`.
When an instance it follows serves a later one, its menu offers **Update
BubbleBar to vX.Y.Z…**, which checks
the download against the same manifest and its signature, replaces the app in
place and restarts it.

Guidance is separate: `e` edits the proposed text, `y` appends it, and `n`
leaves instructions unchanged. If the instructions file is a symlink, the
installer shows the resolved path before asking. It appends only to a writable
regular file you own and leaves the symlink in place. The installer never changes MCP credentials,
shell configuration, agent permissions, or project instructions. Connect MCP
in **Settings → Tokens** (Work for routine use, Full for pitch drafting). If
you want the CLI, `bw login <instance>` is a separate browser-approved sign-in.

See the [`bw` reference](bw.md) for local checkout and authorized CLI use.
Private grills use MCP. The desktop chat ZIPs contain no native tools.

## What the agent reads first

Agents are addressed in the instance's language: prompts, tool descriptions
and server messages come in English or Spanish.

- **Server instructions**, sent on connect: release identifiers and a pointer to
  `agents_md` before writing.
- **`agents_md`** (also the `bubble-work` MCP prompt): a shared orientation, short
  profile-specific guidance, and the department's current Planner or Operator
  rules. The old `compact` argument is accepted; all profiles now read the
  short guide by default. Do not copy live rules into local files.
- **Prompts → System** holds the detailed **Agent reference** (also `/api/guide`)
  and **Writing Markdown**. Discover callable tools through the MCP client or browse
  the catalog in **Prompts → MCP tools**.

**Prompts** is read-only. Shipped prompts are embedded in the binary; existing
published overrides remain in force.

## Tools

The full profile's tools, grouped by what they touch. A session lists every tool except Code's
(`repo_*`), which it lists only when Code is on in one of the person's teams. A
fresh instance has Code off. Inventory tools still answer only to whoever has
access.

| Group | Tools |
|---|---|
| Orientation | `agents_md`, `team_list` (each team with its cycle), `cycle_cut` (how a cycle ended: what Super Cut closed, done against open), `cycle_summary` (your own work in a cycle so far), `checkout_get` / `checkout_set` (when your Report is collected by itself, the days a machine still owes; your own time, zone, "not today"), `people_list`, `project_list`, `project_board`, `change_list` |
| Planning | `team_context`, `bet_lookup`, `sequence_next`, `sequence_set`, `objective_list`, `objective_create`, `objective_update` |
| Workspaces and bubbles | `project_create`, `bubble_create`, `bubble_update`, `bubble_close`, `bubble_reopen` |
| Delivery workflows | `work_open`, `submit_review` |
| Threads | `thread_create`, `thread_get`, `thread_update`, `thread_complete`, `thread_history`, `thread_relate`, `thread_unrelate`, `evidence_add` |
| Documents | `document_list`, `document_search`, `document_read`, `document_edit`, `document_replace`, `checkbox_toggle`, `todo_list` (the checkboxes of some threads, with the index and hash a tick needs), `document_delete` |
| Attachments | `attachment_list`, `attachment_read`, `attachment_upload` |
| Dump | `dump_list` (`faded` for the archived), `dump_read`, `dump_capture`, `dump_update`, `dump_triage`, `dump_delete` (also under their old `inbox_*` names for one release) |
| Pitches | `pitch_list`, `pitch_read`, `pitch_write`, `hand_craft` (leads; no tool bets) |
| Reports | `report_collect` (direct publish), `report_context`, `report_submit` (what `bw collect` calls), `report_get`, `report_answer` (a choice, or `text` in your own words), `report_publish`, `report_list` |
| Devices | `device_list` (your collectors; claiming one is done in the app) |
| Ephemeral artifacts | `artifact_create` (`for`: a grill another person answers), `artifact_append`, `artifact_read`, `artifact_wait`, `artifact_handoff`, `artifact_list`, `artifact_pin`, `artifact_delete`, `for_you` (what waits on you: grills to answer, open Grill Me rounds; every token) |
| Personal | `brain_capture`, `pin_list`, `pin_add`, `pin_remove`, `space_note_list`, `space_note_create`, `space_note_update`, `space_note_arrange`, `space_note_delete` |
| Repositories and inventory | `repo_list`, `repo_link`, `repo_unlink`, `inventory_list`, `inventory_group_*`, `inventory_item_*` |

Administration (people, roles, tokens, teams, memberships, channels, prompts)
has no tools on purpose; it is done in the app.

In tools and JSON a workspace is `project` (parameters) or `workspace` (data),
and a bubble is `bubble`. The UI says *proyecto* and *módulo*.

## Opening an assignment and requesting review

`work_open` accepts a same-instance thread URL, `project#number`, or an id. It
returns a bounded document excerpt, the current hash, state, assignees and
indexed checklist items. Use `document_read` when you need another page or more
of the brief.

Start delivery with `thread_update(state: "started")`. `submit_review` takes
the current hash and can record exact edits, explicitly identified delivery
checks, and external evidence together before moving the thread into review.
It does not select checklist items or approve work on the reviewer's behalf.
If a write fails, reopen the thread before retrying: the git document and the
database are separate stores.

Under **Prompts → MCP tools**, each tool has a technical reference with its
input schema, a JSON-RPC call, and an abbreviated fictional result. Examples
are never executed there. **In-app agents** shows the prompts used by Watcher,
Dumper, Grill Me, and Edit with AI. **Skills** shows the exact installed text.

## Creating a thread

`thread_create` starts the document from the team's default template, if it
has one. `template` picks another by name, or `none` for a blank document. The
answer says which template was used and which exist.

## Writing documents

A document is addressed by `thread` (the thread id), by `thread` + `path` (one
of the thread's other files, relative to its folder: `notes.md` is
`threads/14-checkout/notes.md`), or by `project` + `path`. A path that leaves
the thread's folder is refused, never redirected to its document.
Reading the document names its other files in the header. When available,
`thread_get` also lists them as `pages`.

- Every write carries **`base`**, the hash returned by the last read. If the
  file changed since, the write is refused with the current hash. Re-read and
  apply the change to the new text; never retry with the same base.
- **`document_edit`** applies surgical `{old, new}` replacements. Prefer it.
  `old` must appear exactly once unless `all: true`. Set `compact: true` to
  get only the document path and new hash instead of the Markdown body.
- **`document_replace`** rewrites the whole file: for new documents or
  deliberate rewrites only.
- **`checkbox_toggle`** ticks a box by index; `text` guards against a moved box.
- Every write returns the new hash, so edits can be chained without re-reading.
- `document_read` takes `from` and `lines`; `document_search` returns line
  numbers and, with `around`, context to quote in an edit.

Only `.md` and `.excalidraw` files under `README.md`, `threads/` and `docs/`,
and images under `assets/`, can be written.

See **Prompts → Agents** for the live rules, and [Concepts](concepts.md) for
Bubble Work's model.
