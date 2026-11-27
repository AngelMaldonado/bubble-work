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

Create a token in **Ajustes → Tokens**. The screen copies a ready prompt
(`prompts/connect.md`) that tells the agent to:

1. add the server to **its own** config (and no other client's),
2. list the tools to confirm it works,
3. call `agents_md` and read it in full,
4. append a short "Bubble Work" section, naming the workspace, to the
   project's `CLAUDE.md`, `AGENTS.md` or equivalent.

A token acts as its owner. Revoke a leaked one from the same screen. The
Tokens screen also shows which agents installed an outdated connect prompt.

### Profiles

A token opens one of two surfaces, chosen when it is created and changeable
later (`POST /api/tokens/{id}/profile`):

- **Lean**, the default for new tokens: eight tools (`agents_md`,
  `project_list`, `project_board`, `document_search`, `document_read`,
  `thread_get`, `sequence_next`, `dump_capture`) and the short guide
  (`prompts/<lang>/bubble-work-lean.md`). The agent finds and reads the work;
  it writes threads through [`bw`](bw.md), so documents never pass through its
  context.
- **Full**: every tool and the whole guide, for assistants that cannot run
  `bw` (Claude Desktop, ChatGPT). `bw login` issues a full token for `bw`
  itself, and tokens created before profiles are full.

A browser session (no token) is always full. A lean token that calls a tool it
does not list gets an unknown-tool error.

## What the agent reads first

Agents are addressed in the instance's language: prompts, tool descriptions
and server messages come in English or Spanish.

- **Server instructions** (`prompts/<lang>/instructions.md`), sent on connect: the
  release, the connect version, and the four rules that matter most.
- **`agents_md`**: the guide (`prompts/<lang>/bubble-work.md`: entities, how to
  write, every tool by category; optional features are explained only when one
  of the person's teams has them on) followed by the team's **way of working**, which a
  lead writes in the app. It is read live; agents should not copy it.

Prompts are embedded in the binary and a global lead can edit them under
**Prompts**; edited versions are kept in `prompt_versions`.

## Tools

The full profile's tools, grouped by what they touch. A session lists every tool except Code's
(`repo_*`), which it lists only when Code is on in one of the person's teams. A
fresh instance has Code off. Inventory tools still answer only to whoever has
access.

| Group | Tools |
|---|---|
| Orientation | `agents_md`, `team_list`, `people_list`, `project_list`, `project_board`, `change_list` |
| Planning | `sequence_next`, `sequence_set`, `objective_list`, `objective_create`, `objective_update` |
| Workspaces and bubbles | `project_create`, `bubble_create`, `bubble_update`, `bubble_close`, `bubble_reopen` |
| Threads | `thread_create`, `thread_get`, `thread_update`, `thread_complete`, `thread_history`, `thread_relate`, `thread_unrelate`, `evidence_add` |
| Documents | `document_list`, `document_search`, `document_read`, `document_edit`, `document_replace`, `checkbox_toggle`, `document_delete` |
| Comments and files | `comment_list`, `comment_create`, `attachment_list`, `attachment_read`, `attachment_upload` |
| Dump | `dump_list` (`faded` for the archived), `dump_read`, `dump_capture`, `dump_update`, `dump_triage`, `dump_delete` (also under their old `inbox_*` names for one release) |
| Pitches | `pitch_list`, `pitch_read`, `pitch_write`, `hand_craft` (leads; no tool bets) |
| Reports | `report_context`, `report_submit` (what `bw collect` calls), `report_get`, `report_answer` (a choice, or `text` in your own words), `report_publish`, `report_list` |
| Devices | `device_list` (your collectors; claiming one is done in the app) |
| Ephemeral artifacts | `artifact_create`, `artifact_append`, `artifact_read`, `artifact_wait`, `artifact_handoff`, `artifact_list`, `artifact_pin`, `artifact_delete` |
| Personal | `brain_capture`, `pin_list`, `pin_add`, `pin_remove`, `space_note_list`, `space_note_create`, `space_note_update`, `space_note_arrange`, `space_note_delete` |
| Repositories and inventory | `repo_list`, `repo_link`, `repo_unlink`, `inventory_list`, `inventory_group_*`, `inventory_item_*` |

Administration (people, roles, tokens, teams, memberships, channels, prompts)
has no tools on purpose; it is done in the app.

In tools and JSON a workspace is `project` (parameters) or `workspace` (data),
and a bubble is `bubble`. The UI says *proyecto* and *módulo*.

## Creating a thread

`thread_create` starts the document from the team's default template, if it
has one. `template` picks another by name, or `none` for a blank document. The
answer says which template was used and which exist.

## Writing documents

A document is addressed by `thread` (the thread id), by `thread` + `path` (one
of the thread's other files, relative to its folder: `notes.md` is
`threads/14-checkout/notes.md`), or by `project` + `path`. A path that leaves
the thread's folder is refused, never redirected to its document.
`thread_get` lists the thread's other files as `pages`, and reading its
document names them in the header.

- Every write carries **`base`**, the hash returned by the last read. If the
  file changed since, the write is refused with the current hash. Re-read and
  apply the change to the new text; never retry with the same base.
- **`document_edit`** applies surgical `{old, new}` replacements. Prefer it.
  `old` must appear exactly once unless `all: true`.
- **`document_replace`** rewrites the whole file: for new documents or
  deliberate rewrites only.
- **`checkbox_toggle`** ticks a box by index; `text` guards against a moved box.
- Every write returns the new hash, so edits can be chained without re-reading.
- `document_read` takes `from` and `lines`; `document_search` returns line
  numbers and, with `around`, context to quote in an edit.

Only `.md` and `.excalidraw` files under `README.md`, `threads/` and `docs/`,
and images under `assets/`, can be written.

## Working rules agents are given

- Search before creating: an existing thread beats a new one.
- An idea nobody decided to do goes to the team's Dump (`dump_capture`), not
  into a thread; what is only the person's goes to their Brain (`brain_capture`).
- Writing the document is the work: plan, next action and checkboxes live there.
- Tick boxes and add evidence as steps really finish; complete a thread only
  when it is done.
- Heat is evidence. Comments warm nothing; never write just to keep something
  warm.
