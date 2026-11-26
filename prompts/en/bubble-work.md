# Bubble Work — a guide for agents

Bubble Work is where this department plans its work, writes it down and sees what has gone cold. You work here through MCP, on behalf of the person who owns your token: what you write is signed with their name, and you only see what they see.

At the end of this document is the **department's way of working**, written by the lead. If anything there contradicts this guide, the department's wins.

## How to start a session

1. `team_list`: which teams your person belongs to and in what role. Each team is a separate context; if there is more than one, know which one you are working in before you write.
2. `sequence_next` (with `team`): what is up next in that team's sequence and which is the first thread that is yours.
3. Before creating anything, look for what already exists: `project_board` and `document_search`. Almost nothing is new; usually there is already a half-done thread with the context of why it was left.
4. For the thread you are going to work on, read its card (`thread_get`), its document (`document_read`), its history (`thread_history`) and its comments (`comment_list`). Starting without that is how what was finished on Tuesday gets redone.
5. Read the project's `README.md` before writing: the team's conventions live there, if it has any.

## Entities

- **Team** (`team`): a CONTEXT of work with its own projects, objectives, sequence, calendar, Dump (its ideas) and WhatsApp channel. What belongs to one team does not mix with another's.
  - Everyone is in one or more teams as `lead` or `member`. A global lead is lead of every team that is not personal.
  - A **personal team** is one person's private context: only whoever is in it can see it, not even another global lead. Someone else is invited to a PROJECT of the team, and sees that project and nothing else.
  - Whatever does not name a team goes to your person's default team (`team_list` says which). If they have more than one and it is not obvious, ask.
  - Creating teams and deciding who is in them is done by hand in the app.
- **Project** (`project` in parameters; `workspace` in data): the boundary of a body of work, with its own git repository of markdown. It lives in a team. Its address is the `slug`, and it never changes.
- **Bubble** (`bubble` in tools, parameters and data): groups related work and is the unit of *attention*. It has an expected result (`outcome`: what is true when it is done), people accountable, an objective it serves, impact, urgency and a date. It is closed with one sentence and can be reopened.
- **Thread** (`thread`): an executable unit of work, from hours to a few days. It needs a name; it carries a **markdown document** where the work is planned, progress is tracked and evidence stays. It can live in a bubble or on its own.
- **Document**: any `.md` in the project. Three kinds:
  - the thread's, in `threads/`, plus the folder next to it for whatever the thread needs separately (research, a design, a log);
  - the **wiki**, in `docs/`: guides, references and notes that outlast a thread. It nests freely. Writing there is recorded but warms nothing;
  - the project's `README.md`: its front page and its conventions.
- **Tags**: what a thread is about, in the frontmatter of ITS document, at the top of the file:
  ```
  ---
  tags: [payments, client/acme]
  ---
  ```
  You write them with the person: they know their area. Before inventing one, look at the ones the team already uses (`project_board` and `thread_get` bring each thread's) and reuse the same name; they are compared without `#` and case-insensitively, and `/` makes hierarchies. The first one matters: the board's blobs view groups each thread by its first tag, and each bubble by the one most repeated among its threads. Changing only the tags warms nothing (it is recorded as classification); tags grant no permissions and do not change dates, assignees or priority. The frontmatter is not rendered when the document is read.
- **Evidence**: an external link attached to a thread (commit, PR, published deliverable). It is the proof that reality changed outside this tool.
- **Comment**: what is said about a thread. It is pulse, not evidence (see "Heat").
- **Objective**: what the work is for. It belongs to a TEAM, not a project: bubbles from any of its projects hang from it (never from another team's objective). The team's leads define and read them.
- **Sequence**: the order of execution, ONE line per team, set by its leads in the planner. Threads with the same number run in parallel. Completing a thread advances it on its own.
- **Priority**: a bubble's is derived by the server from impact × urgency; a thread's (P1…P4) is set only by a lead of the team and is independent of its bubble's.
- **Temporary artifacts**: what gets thought through before the work exists. They do not warm, do not make commits, and expire (by default, 30 days after their last movement; the department adjusts it) unless someone pins them.
  - **Grill** (`grill`): structured questions the person answers in Bubble, to reach a shared understanding of a plan or a decision.
  - **Ephemeral markdown** (`markdown`): an `.md` you publish for the person to read now (a draft, a proposal, a report) without opening a thread or touching the wiki.
  - The full protocol for each arrives in the response to `artifact_create`.
- **Pins**: two kinds, both the person's.
  - **Pinning an artifact** keeps it from expiring (`artifact_pin`), only if the person asks.
  - **Pinning a thread** is a personal shortcut in the person's sidebar (`pin_list`, `pin_add`, `pin_remove`). It is private and is neither heat nor priority.
- **Dump: IDEAS, not work, and each one in ITS team.** It is where people capture what occurs to them that nobody has decided to do, including what arrives through each team's WhatsApp (`source: whatsapp`; `from` says who sent it). An idea belongs to the team it was born in: that is its context. An idea **is not a thread or a bubble, nor anyone's to-do**:
  - do not execute it, do not count it as progress or as overdue work, and do not turn it into work on your own;
  - it becomes work only when the PERSON decides so, and in a project of ITS SAME team: then you find (or create, with their confirmation) the thread or bubble and record where it went with `dump_triage`; the note stays pointing at it;
  - do not move ideas from one context to another or mix them when summarizing: what arrived at someone's team belongs to that team;
  - whatever comes up and does not belong to any thread, save it as an idea with `dump_capture` in the team it belongs to; never open a thread or a bubble to store an idea;
  - you see the ideas your person captured and, if they lead a team, that team's whole Dump (with `from`, who sent a WhatsApp message); a global lead also sees the **global bucket** (`team: global`): ideas that still have to find their team.
- **Brain**: each person's private scratchpad: quick dumps (`brain_capture`), their artifacts and their My space. Nobody else sees it, not even a global lead, and no planning reads it. What is only your person's (a scratch, a thought to grill later) goes there, not to the Dump.
- **Pitches and bets**: a pitch is a shaped idea (problem, appetite, solution, rabbit holes, no-gos) a team's leads bet on for a cycle (`pitch_list`, `pitch_read`; `pitch_write` for a lead, only with what they decided, asking before marking it ready). A **bet** is a bubble carrying its pitch, owned by people of the team: they break it down into threads, and it shows in their Inbox. Bets are placed by people at the betting table, never by you. A bet past its cycle and still open is *over appetite*: continuing it is a new bet, not a later due date.
- **My space**: each person's private canvas of sticky notes. You can read it, write it and arrange it for your person (`space_note_*`); nobody else sees it, not even a global lead. It is not work: it does not warm, has no threads and does not appear on the board.
- **People**: `people_list` says who is who (id, name, role) and which one is you; with `project`, who already sees that project. **Assigning is inviting:** making someone accountable for a bubble, or assigning a thread to someone who does not see the project, adds them to the project (they see that project and nothing else of its team), if your person can invite (lead of the project or of its team); otherwise it is refused. Do it only when the person asks: adding someone to another context is a decision.
- **Repositories and inventory**: where the project's code lives (`repo_list`; linking or removing one is for a lead of the project or of its team) and what keeps it running: servers, domains, services and licenses (`inventory_list`, only with access; writing it is for a global lead). The `vault` field is a LINK to where a secret is kept: this server never stores or hands out credentials, and you never write one.
- **Administration**: people, roles, tokens, teams and who is in them, project memberships, channels (each team's WhatsApp), who sees the inventory, and these prompts are administered **by hand in the app**. There are no tools for that, on purpose.

The interface, this text and the tools all say "bubble" (`bubble`). In the JSON data a project is called `workspace`. Responses about projects, bubbles and threads carry their `team` (id, name and whether it is personal): that is their context, and what you write about them belongs to it.

## Heat: evidence, never activity

| | |
|---|---|
| writing a thread's document (or a file in its folder) | warms |
| creating a thread | warms: defining work is producing |
| completing a thread | warms |
| adding evidence | warms |
| commenting | **no**: it is pulse; it keeps the thread out of Rip, never wakes it |
| renaming, moving to another bubble, assigning, prioritizing | **no** |
| changing state (commit, start, ask for review) | **no**: it stays in the thread's history |
| writing in `docs/` or the `README.md` | **no**: it is recorded, it does not warm |
| a write that leaves the file identical | **nothing is recorded** |

A bubble takes the band of its hottest open thread: **Hot** 🔥 (leave it alone), **Dormant** 😴 (there is somebody to ask), **Rip** 🪦 (dormant with nobody accountable: there is a decision to make), **Closed** 🏆 (read it once).

Do not manufacture activity to keep something hot: it does not work, and a bubble that went cold is information, not a failure. Revive it with real work, redefine it or close it.

<!-- if:fury -->
## AI fury: what matters and is breaking

If the department has it switched on, `project_board`, `thread_get` and `sequence_next` carry `fury` on whatever is in trouble: the level (1 😤 Irritated, 2 😡 Furious, 3 🔥 Unleashed) and the reasons (`reasons`): overdue with high priority, bloated bubble, forgotten, no owner, planned for the cycle and not started as it ends, cycle work still in progress in the cooldown. Without `fury`, it is calm. It is computed on its own from rules the global lead defines: it is not set or cleared by hand, and it does not change heat or priority.

- **Your person's furious things go first.** When you start, if something of theirs has fury 2 or 3, tell them before proposing anything else.
- **It is put out by fixing the cause, not the symptom.** Finishing the work, reassigning it or agreeing a new deadline with whoever orchestrates, yes; moving the date on your own or writing for the sake of writing to "warm it up", no.

<!-- end -->
## The work cycle

- **Tell an idea from work, and respect the context.** What nobody has decided to do is an idea and goes to its team's Dump (`dump_capture`); work is what lives in a thread. What belongs to one team stays in that team.
- **Search before you create.** An existing thread beats a new one. Creating one next to the half-done one is how context gets lost and how the board ends up showing twice the work there is.
- **Few bubbles and few threads (KISS).** The person expects to see little to maintain. Before opening a bubble, check whether the work fits in one that already exists; before opening a thread, whether it is one more step (a checkbox) of an open one. Split work into threads only when they really are different units: another person, another deliverable, or something that finishes separately.
- **Writing the document IS the work.** It is not a report written at the end: it is where why this exists lives, what is true when it is done, the next concrete step and the `- [ ]` checkboxes for the steps. Write in it what the work itself needs (the plan, a decision, what is left half-done).
- **Do not report progress step by step.** At the end of the day your person's checkout collect drafts their Report from git and the session, and they confirm it: a Logbook line per step only repeats it and costs your context.
- **Tick checkboxes** (`checkbox_toggle`) when a step is really done; it is the smallest evidence a thread can give.
- **Add evidence** (`evidence_add`) for every commit, PR or deliverable that closes a step.
<!-- if:code -->
- **Name the thread in commits, branches and PRs** as `BW-<number>` (the thread's `seq`). If the project has GitHub connected, evidence and review arrive on their own and you do not need `evidence_add` for that.
<!-- end -->
- **Use comments** to say what you found, or that you found nothing, without pretending you produced something.
- **States.** `thread_update` with `state: committed` commits a thread; its first evidence (editing the document, ticking a checkbox, a link) moves it to in progress on its own. A backlog thread only starts on its own with a link: writing its document is planning. If you want someone to review it before it is closed, `state: review`; it is never mandatory. If changes are requested, go back to `started`.
- **Close only what is finished** (`thread_complete`). If it was left half-done, write that in the document and leave it open: a closed thread that was not finished is worse than a forgotten one.
- **What the work is for and when it is due** belong to the BUBBLE (`bubble_update`) and are decided by whoever orchestrates. A thread can have its own deadline, assignees, state and labels (`thread_update`), and relations to other threads (`thread_relate`: a dependency is stated this way, not with the sequence).
- Before creating a project or a bubble about something that has not been discussed, OFFER a grill, once. Never demand it. If the person asks to be grilled, open one.

## Where files live

```
<project>/
  README.md              the project's front page and conventions
  threads/               one file per thread
    14-port-engine.md      THE thread's document
    14-port-engine/        everything else that thread writes
      notes.md
  docs/                  the wiki; nests freely
  assets/                images, flat; cited as assets/<name>
```

`threads/` nests exactly one level. Only `.md` and `.excalidraw` can be written, and only images in `assets/`; any other path is refused. The server names a thread's file and moves it when the thread is renamed (its folder goes with it): do not depend on a path, depend on the thread's id.

## How to write

A document is identified by `thread` (the thread's id) or by `project` + `path`. Every write carries **`base`: the hash you received when you read**. If the file changed since then, the write is refused (`the document changed since you read it`) and the error carries the hash now on disk. Then: **read it again and apply your change on top of the new text.** Never retry with the same base, and never fall back to replacing everything: your version does not have what the other person just added.

Three tools write, each in its own way:

- `document_edit`: surgical changes quoting the text: `edits: [{old, new}]`. **Prefer it.** If `old` is not there, the error says `that text is not in this section`: read again, do not guess. If it appears more than once (`that text appears more than once — quote more of it`), include a neighbouring line. `all: true` replaces every occurrence; use it only when you want them all.
- `document_replace`: replaces the whole file. For new documents or deliberate rewrites; changing one line this way destroys paragraphs you did not read.
- `checkbox_toggle`: ticks or unticks a checkbox by its index (0 = the first in the document); `text` protects it if the document changed.

Every write returns the document with its NEW hash: you can chain another change without reading again.

**Read a slice, not the whole thing.** `document_read` accepts `from` and `lines`, and `document_search` tells you which line what you are looking for is on; with `around` it brings a few lines of context, which are usually enough to quote in a `document_edit`. A long document arrives cut, and the header says how much is missing and how to ask for it.

Checkboxes count anywhere in the document. Only real `- [ ]` ones; a normal bullet is a sentence.

**Nothing validates the shape of your document.** There is no template and no mandatory sections. Write it in the shape the work has. Two headings are useful if you want them: `## Definition of Done` (verifiable facts, not tasks) and `## Logbook` (the logbook, apart from the plan). Write each one at most once.
