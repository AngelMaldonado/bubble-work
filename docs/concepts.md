# Concepts

## What Bubble Work is

> Bubble Work is where a small team turns ideas into a plan, executes it with
> its AI agents, and sees from evidence (not status reports) what is moving,
> what is stuck, and how fast work really flows.

Goals:

1. **One loop:** capture, plan, execute and review in one place.
2. **Evidence over reporting:** state is derived from what happened; nobody
   narrates progress, human or agent.
3. **Measurable flow:** cycle time, active item age, review waiting time,
   rework, escaped defects and failed deployments, post-commitment
   interruptions.
4. **The plan bends:** an interruption is a traced event, not a failure of the
   plan.
5. **Work-agnostic core:** tech extras (repos, commits, CI) are a module. MCP is
   shared by every kind of team.
6. **Each team sets its rhythm:** every team works in cycles, as in Shape Up
   (a few weeks of building, then a cooldown), short or long as it needs.

Non-goals: time tracking or surveillance · configurable workflows in the Jira
sense · agents reporting continuously.

What is still to come is in the [roadmap](roadmap.md).

## Vocabulary

| Term | Meaning |
|---|---|
| **Team** | A context of work: its workspaces, objectives, sequence, calendar, Dump and channel. A **personal team** is private to one person, even from a global lead. |
| **Workspace** | The boundary of a body of work (a project) inside one team. It is one git repository of markdown. The UI calls it *proyecto*. |
| **Mascot** | A project's character, drawn by the instance's image model (Settings → AI) in the app's soft 3D look, only when someone asks: first from the project's name (or a description), then by edits asked in words, each one an iteration kept with the project. A chosen one has four variants, one per band (hot, dormant, rip, closed), and the sidebar shows the one of the project's band instead of the band icon. Drawn and chosen by whoever may rename the project (step 2 of creating one, or "Avatar…" in its menu). Each drawing runs on the server in the background, one per project at a time: closing the modal does not stop it, and the sidebar shows a spinner on the project meanwhile. It is decoration: it warms nothing. |
| **Bubble** | A durable grouping of related threads: the unit of *attention*. It has an outcome, owners (people: its creator unless others are named), impact, urgency and a due date, and it can be closed. The UI calls it *módulo*. |
| **Thread** | One executable unit of work, from hours to a few days, with one markdown document. Its assignees carry it: its creator unless others are named. |
| **Heat** | Evidence that reality changed, counted inside the heat window. |
| **Heat window** | The rolling window (`cycle_hours` in the tuning, a week by default) that heat is measured against. Always "the last N days up to now", never a calendar interval. Set in Settings → Buoyancy. |
| **Evidence** | A link on a thread to something outside the tool: a commit, a PR, a published deliverable. |
| **Wiki** | A workspace's `docs/` folder: reference material that outlives any thread. A linked GitHub repository's own `docs/` can be synced into it; while one is, the whole wiki is read-only here and changed with commits there (see Integrations). |

People belong to teams as **lead** or **member**. A **global lead** leads every
shared team and administers people, tokens, prompts and settings. Settings →
Users shows each person as member, **team lead** (leads at least one shared
team, by their row in it) or global lead, and sets it.

## Heat and buoyancy

Every write goes through the server, which appends a row to `events`. These
event kinds warm:

| Event | Why it counts |
|---|---|
| a thread's document changes | writing is the work |
| a thread is created | defining work is production |
| a thread reaches a `completed` state | the outcome happened |
| evidence is linked | proof that reality changed outside the tool |

These are recorded and warm nothing: state changes, renames, labels,
tags, relations, assignments, priority, presence, writes to the wiki or a
workspace `README.md`. A save that leaves the file identical records nothing.

Thread comments were removed. The upgrade kept their text as notes in each
author's My space, one per thread (the thread's first assignee keeps those of
somebody who left). Their events still count as historical pulse, not heat.

Heat, priority and lifecycle are **never stored**. They are pure functions of
the stored rows and the current time (`internal/heat`).

### The four bands

| Band | Meaning | What to do |
|---|---|---|
| **Hot** 🔥 | Evidence inside the heat window | Leave it alone |
| **Dormant** 😴 | Quiet, and somebody is accountable | Ask them |
| **Rip** 🪦 | Quiet, and nobody is accountable | Decide: revive, redefine or close |
| **Closed** 🏆 | Outcome reached | Read it once |

A bubble takes the band of its hottest **open** thread. A bubble with no
threads is Dormant. A new thread is hot from its first moment.

Never manufacture activity to keep something warm. Revive it with real work,
redefine it, or close it.

## Threads and their documents

A thread needs a **name**. Nothing about its document's shape is enforced, but
its start need not be blank: a team lead writes **thread templates** for the
team (Ajustes → Equipos), one of them the default. A new thread starts from the
default unless whoever creates it, person or agent, picks another or a blank
one; `{{name}}` becomes the thread's name. Nothing checks the document against
its template afterwards. Worth
writing anyway: why it exists, what is true when it is done, the next concrete
action, and `- [ ]` checkboxes for the steps. Ticking a box is the smallest
piece of evidence; boxes count anywhere in the document.

Two headings carry machinery and are optional. Write each one **at most once**,
because a second copy would make the first unreachable, so that write is refused:

- `## Definition of Done`: its open items are reported when the thread is
  completed. Write verifiable facts, not tasks.
- `## Logbook`: its own addressable region, so the plan can be rewritten without
  touching it.

What kind of work a thread is, where its evidence lives and what it depends on
are labels, links and relations (`relates_to`, `duplicate`, `blocking`,
`blocked_by`), never fields in a template. **Tags** go in the document's
frontmatter (`tags: [payments, customer/acme]`) and group threads on the board's
Blobs view.

States are rows per workspace in six groups: `backlog`, `unstarted`
(*Committed*), `started`, `review`, `completed`, `cancelled`. Code matches on
the group, never the name.

Every state change is logged in `events` as `state-changed` (from, to, both
groups, who). It never warms and is not a pulse, so it cannot change buoyancy.
A thread starts on its own on its first evidence: a committed thread on any
evidence, a backlog thread only on a link, because writing a backlog item's
document is planning. Review is optional: whoever works a thread may ask for
one; otherwise it completes directly.

## Planning

| Piece | What it is |
|---|---|
| **Objective** | What the work is for. Belongs to a team; bubbles from any of its workspaces hang from it. |
| **Priority** | A bubble's is derived from impact × urgency. A thread's (P1–P4) is set by a team lead. |
| **Sequence** | The team's execution order, one line per team; equal numbers run in parallel, and inside a parallel step a lead may number which goes first (1, 2, 3…), which `sequence_next` follows. Completing a thread advances it. |
| **Dump** | Ideas nobody has decided to do, per team, including messages from the team's WhatsApp group, what agents dump (`dump_capture`) and ⌘K captures. A WhatsApp **voice note** is kept and transcribed in the background when the instance's AI has a voice model (Settings → AI); a message in **any** chat that the linked account reacts to with 💡 (configurable) is captured too, quietly. For that the channel keeps what arrives, in memory, for two days. Each member sees what they captured; the team's leads see the whole Dump (and who sent each WhatsApp message). A person who links their own WhatsApp number (Settings → My user, seen only by them) signs what they send to the team's WhatsApp, and claims what they sent before; from a number nobody linked, a capture stays signed by whoever linked the channel, marked as from an unknown sender. A global lead also dumps into the **global bucket**, ideas that still have to find their team. An idea becomes work only when a person triages it into a thread or bubble of the same team. |
| **Pitch** | A shaped idea, Shape Up style: problem, appetite (a **small batch** of up to two weeks, or a **big batch**, the whole cycle), solution, rabbit holes, no-gos. A team's leads write it, often from Dump ideas ("Shape a pitch"). A draft is the leads'; a **ready** one is at the betting table and the whole team reads it. |
| **Betting table** | A tab of the Planner, for the team's leads (the global lead among them): a ready pitch is **bet** on for the cycle under way or the next one, or **passed**, back to draft. Nothing is queued. |
| **Hand** | The leads' drafts at the betting table, at most 10. **Craft hand** fills it from the Dump, deterministically: the deck is the team's themes with open notes and its notes said twice or more, strongest signal first (kind × fade × repeats); the crafted drafts not held are thrown to the bottom of the deck, and come up again once the rest was drawn. A draft a person wrote or edited is never thrown away. A card's suit is what its notes mostly are (♥ bugs, ♦ requests, ♣ ideas, ♠ chores and questions; ★ a lead's own) and its rank how strongly the Dump says it, both derived. |
| **Bet** | A bubble carrying its pitch, the cycle it was bet for and its appetite, in a project of the team, owned by one or more people of it and due at the cycle's end. When its cycle ends still open, **Super Cut** closes it: the server, within minutes, through the same close a person makes, with a closure sentence, dated at the cycle's end so it files into that cycle. Its threads keep their states and nothing warms. A person may reopen it, and it stays open (**over appetite**, derived); continuing is betting again. |
| **Inbox** | What is yours and new, as cards. In a team with the **betting table** (a per-team switch, on by default): the bets you own (a lead also sees their team's), each showing what was bet as chips; a card reads its pitch, and the cards sort by cycle, newest, size, name or project. In a team without it, which plans by hand in Sequence: the threads assigned to you that you have not opened yet; opening one takes it out, being assigned again brings it back. |
| **Report** | A person's account of a day, one per person per day. At their checkout `bw collect` reads, on their machine, git in their repositories, their AI sessions (Claude Code, Codex), `bw`'s shell history and their unpushed thread copies, and an AI CLI there drafts it: a TL;DR per project it touches, and per item what changed and what publishing writes (a Logbook line, checkboxes, a state, a new thread, the Dump), with up to 5 questions where it is unsure, each **required** or optional. The raw sources never leave the machine. The person answers at `/report` (the Inbox shows a waiting one), or from BubbleBar, with a choice or in their own words (the question's items then keep their draft, with the words on their Logbook line), and publishes it (the page groups the items by project under their TL;DR; what the reader does not see, and the Dump, go under Elsewhere); unanswered, it publishes itself an hour after the checkout with the recommendations, marked **by expiry**. Publishing writes through the normal operations, so it warms as they do; the Report itself warms nothing. It is read by its person and the leads of their teams, and the Watcher reads published ones next to the flow log. |
| **Checkout** | When a person's Report is collected, held by the instance. A lead sets each team's checkout time, working days and holidays (**Settings → Teams**); the person may set their own time and their time zone, and say "not today" (**Settings → My user**, BubbleBar). With several teams, the earliest time counts, and a working day or holiday of any of them. A machine collects at it only if its person opted in there (`bw collect schedule auto`, or BubbleBar's "Collect my Report at checkout"): `bw collect due` asks the instance every few minutes what is owed. A machine asleep at the checkout collects on waking, and the next morning it also collects the last working day it missed, under that day. Two machines each send their part, merged into one Report. |
| **`/collect`** | An optional skill that publishes the person's Report directly from verified work in one shared project. It adds Logbook lines to matching threads and keeps unmatched work only in the Report. It never creates threads or changes their state. The person and leads of the project's team can read it. It uses the same daily Report slot as `bw collect`. |
| **Collector** | A person's own small device (an ESP32 with a screen and a buzzer) that beeps when their Report waits for answers: when it starts waiting and 20 and 40 minutes later, and it clears once published. Claimed in **Settings → Devices** over USB; it hears only about its person's Reports. BOOT silences it; held 5 s, it forgets its settings. |
| **Edit with AI** | A one-line request under every Markdown editor (a thread's document and pages, the wiki, a pitch, a module's description, notes): the instance's AI proposes the edit (of what is selected, or the whole text), shown in place against the text, and the person reverts it or applies it. Applying it is saving it as if it had been typed; the AI itself writes nothing. |
| **Grill Me** | Optional server-side AI chats (`/chats`), off by default. The team switch also gates the chat API. A chat can propose bubbles and threads, and nothing is written until the person accepts. This switch does not affect MCP planning or grill artifacts. |
| **Roadmap** | A per-team view of bubbles over time. |
| **Everything** | Every bubble and thread of the projects you can see, in the team you are in. Anyone in two or more shared teams can also open it over **All teams**. |
| **Focus view** | A per-person switch: Everything and the boards show only your threads that are committed, in progress or in review, the bubbles that hold them and the open bubbles you own. It hides; it changes nothing. |
| **Cycle** | Every team has one, as in Shape Up: 1–8 weeks of building (6 by default), then a **cooldown** of 1–2 weeks (2 by default), repeating from the day the first one started (a Monday by default). Set per team in Settings → Teams, with how many days before the end it is **about to end** (3 by default). In those days the screen's edges darken and breathe; in the cooldown a frosted frame rests there, and the first time each person opens the app in it they see the cycle cut: its bets, bubbles, threads and their own grills, done against open. BubbleBar shows a tile per team in either (the team picked in its switcher, always), with the person's own work in that cycle under it: their bets, bubbles, threads and grills, each as worked on and done (`cycle_summary`). It notifies each once per cycle: when its last days begin, and when Super Cut has closed it (`team_list`, `cycle_cut`). It measures delivery; it does not touch heat, which keeps its own heat window. |

## Flow metrics

**Cycles** (`/flow`) measures each cycle, and each cooldown after it, from the
flow log; nobody types a number.

- **The plan** is every thread committed, started or in review when the
  cycle begins (a cooldown has no plan). An **interruption** is a thread that becomes committed or
  started during it without being in the plan (including a reopened one).
- **Cycle time:** first entering `started` to completing.
- **Active item age:** how long what is in progress has been.
- **Review waiting time:** entering `review` to leaving it.
- **Rework:** moves from `review` back to `started` (changes requested).
- **Escaped defects and failed deployments:** completed threads reopened, plus
  failed deployments reported by an integration.
- **Post-commitment interruptions:** as above, against the size of the plan.

Threads that existed before the flow log got one *baseline* move to where they
were: they count in the plan, but have no known start, so no age or cycle time.
Metrics are per team, never per person.

**Ephemeral artifacts** are thinking before the work: a *grill* (structured
questions a person answers) or a temporary markdown document an agent
publishes. They live in their creator's Brain, warm nothing, are not
committed, and expire after 30 days of inactivity unless pinned.
What a person picks in a grill, or in a Grill Me round, and has not sent yet
is kept on the server for them alone until it is sent, so another browser
finds it; it is not an answer, the agent does not see it, and it warms nothing.

A grill can be **addressed to another person** (`artifact_create` with `for`:
their id, email or name). It is then in their Brain too: they read it, answer
it in the app and keep their own unsent picks, while the creator's agent waits
for their answers as usual. Only the creator asks, hands off, pins or deletes
it; nobody else sees it, a global lead included, and the records API shows it
to its creator only.

**For you** (`GET /api/for-you`, the `for_you` tool, open to every token) is
what waits on a person now, newest first: the open grills they answer (theirs,
or addressed to them, with who it is `from`) that still have unanswered
questions, and their Grill Me chats whose last round of questions they have
not answered. It is read from the rows each time, never stored, and warms
nothing.

**The Brain** (the brain in the corner) brings together a person's thoughts,
grills, temporary artifacts, My space notes and recent Reports, newest first.
The dock counts grills, temporary artifacts and notes. Agents use
`brain_capture` for thoughts, `artifact_create` for grills or temporary
Markdown, and `space_note_create` for notes, where their token allows it.
These are private and warm nothing. *Send to Dump* shares a copy of a thought
with the team; *Make it a note* puts it on the canvas. Reports, including
`/collect` Reports, keep their existing sharing rules.

## Integrations

A lead connects a linked repository to GitHub (⚡ on the repository): Bubble
Work shows a webhook URL and a secret, once. A commit, branch or pull request
that names a thread as `BW-12` (thread 12 of that workspace) then reports on
its own:

| GitHub says | Bubble Work does |
|---|---|
| commit pushed, PR opened | adds evidence; a backlog or committed thread starts |
| review requested | the thread moves to `review` |
| changes requested | back to `started` (counts as rework) |
| PR merged | adds evidence; never completes the thread |
| deployment failed | a failed deployment on the workspace (a flow metric) |

Every provider speaks the same small set of facts (`internal/bubble/forge.go`),
so another forge only needs an adapter. The instance must be reachable from
GitHub for the webhook to arrive.

### GitHub with a token

A project lead can instead paste a GitHub token for the project (**Connect
GitHub** in the code box). It is stored on the server, never sent back (the box
shows whose it is and its last four characters), and it never passes through
MCP. It needs to read the repositories' contents and manage their webhooks.
With it:

- **Add from GitHub** lists the repositories the token sees (filter box).
  Picking one links it and registers its webhook on GitHub through the API:
  the same events and a generated secret, so nothing is pasted by hand. ⚡ on a
  github.com repository linked earlier does the same.
- **Its `docs/` becomes part of the wiki**, as `docs/<repository name>/`
  (`docs/<owner>-<name>/` when that folder is taken by another linked
  repository or by pages written here). Markdown and `.excalidraw` files come
  over, nested as they are; images under `docs/` come over into
  `assets/github/<repository name>/`, and the pages' relative image links
  (and `/docs/…` ones) find them there. The pages themselves are not
  rewritten. It is pulled when
  linked and again on every push to the default branch: one commit in the
  project's tree, authored by GitHub, and one wiki event, which warms nothing.
  A sync that fails is retried every few minutes with a growing wait.
- **While a repository syncs, the whole wiki is read-only here**, through
  the app and through agents alike: no page under `docs/` is written,
  created, renamed or deleted, whether it came from GitHub or not. The wiki is
  changed with commits to the repository. Synced pages say where they come
  from. The project's `README.md` and threads' documents are not the wiki and
  stay editable.
- **Disconnecting or unlinking** deletes the webhook on GitHub and stops
  the sync; the pages stay, as ordinary pages, and once no repository syncs
  the wiki is editable again. Unlinking can also delete the repository's
  wiki folder (`docs/<repository name>/`), when asked (`purge`): one commit
  and one wiki event, which warms nothing. Forgetting the
  token keeps the webhooks reporting and pauses the sync until a token is set
  again.

The only thing Bubble Work writes to GitHub is its own webhook in the
repository's settings (created on connecting, deleted on disconnecting or
unlinking). It never writes code, files, issues or comments.

### Public board

A lead of a shared team can enable a read-only **Public board** in **Settings →
Teams** (never for personal teams). It issues a team-scoped `pb_…` token (stored
only as its SHA-256 hash, shown once and rotatable) that serves a live derived
JSON snapshot of the team's active projects (`GET /api/public/board`,
`Authorization: Bearer pb_…`), filtered by band and optional excluded projects.
A **standalone public view** (`/public/<token>`) is enabled by default alongside
it and can be turned off independently while keeping the JSON feed active.
Configuring or polling a public board never writes to `events` or warms
anything.

## Feature tiers

| Tier | Features |
|---|---|
| **Core**, always on | teams, projects, bubbles, threads, documents, evidence, Dump, people, objectives, personal pins, cycles, flow, thinking artifacts (grills, ephemeral markdown), the Brain |
| **Views**, opt-in per person | planner and flow (leads only), sequence, roadmap, inventory (with a lead's invitation), My space |
| **Per-team switch** | code (repos, GitHub, `BW-n`) |
| **Ways of working**, per team | the betting table (pitches, bets, the Inbox of bets); on by default |
| **Experimental**, per team, labelled | AI fury, Grill Me, the Watcher, the Dumper |

Views have no switch: each person turns on the ones they want in their sidebar
(**Settings → My user**), the Dump included; Everything, Inbox and Focus view
are always there.
For the switched ones, a global lead sets the default in **Settings →
Features** and a team lead overrides it for the team in **Settings → Teams**. A
switch that is off hides the screen **and** its MCP tools: an agent is only
offered what its person's teams use. A fresh instance starts with them off.

**AI fury** flags important work that is going wrong (overdue at high priority,
an inflated bubble, forgotten, no owner) at levels 1–3. Two rules read the
team's cycle: high-priority work planned for the cycle that nobody started in
its last days (7 by default), and work from the cycle's plan still in progress
once the cooldown begins (Shape Up's circuit breaker; any priority). Rules are set by a
global lead. Fury never changes heat or priority, and it is cleared by fixing
the cause, not by touching the thread.

**The Watcher** is an AI that wakes on a schedule (every 1, 2 or 7 days at a
time of day, set by a global lead in **Settings → Watcher**) and wraps up what
each team did in that stretch. Stretches count from the start of the team's
cycle and never cross into its cooldown. It needs AI fury on for the team and
the instance's AI proxy. Three steps, each a call to the model:

1. **Wrap-up**, per team: what moved, from the flow log, the documents'
   changes and the rules' fury. A team where nothing moved costs no
   call.
2. **Assessment**, per team: each person's factor, −1, 0 or +1, added to the
   rules' level on their light and their AI head (clamped to Zen…Unleashed).
   A factor needs a reason and the threads that show it; it lasts until the
   next wrap-up, and in a cooldown it is always 0. With **Summary for leads**
   on, the same call writes an overview for the team's leads and the global
   leads, shown on their wrap-up sheet and in Cycles.
3. **Member message**, per person: their wrap-up across their teams, in their
   language and tone. The tone is their **SOUL.md**: a style from the
   personality catalogue or their own text, in **Settings → My user**. It never
   changes the facts or the factor.

A new wrap-up shows as a **sheet of paper** at the foot of the sidebar,
tilted and half tucked behind its menu's line; under the pointer it slides up
and shows more. Once opened (or put away) it is read and goes, until a newer
one comes. The paper (notebook, kraft, newsprint, postcard, graph,
parchment) changes every day.

A person always sees why the Watcher moved their light. Nobody else reads
their message or their SOUL.md. The Watcher only reads Bubble and writes its
own reports: it never warms anything nor changes a thread.

**The Dumper** is an AI that keeps a team's Dump in order (a team lead turns it
on; the global lead sets its models and schedule in **Settings → Dumper**).
When something lands in the Dump it suggests a title, a **kind** (bug,
request, idea, question, chore), a summary and the team it seems to belong to.
It notices a **repeat** — the same thing said again — and joins it to the
first one: a **signal** with a count. It groups the Dump into **themes**, and
tidies them once a day (merges what is one topic, renames what drifted).
Repeats are found by meaning when the instance has an embedding model, among
the latest items otherwise. Anyone in the team can change a kind or a theme,
or rename or pin a theme; from then on the Dumper leaves it alone.

The Dump is drawn as a **map**: a region per theme, sized by what is in it,
and a dot per signal, ringed with its count when it came back. Dragging a dot
onto another region moves it there; a region's panel renames, pins or (for
leads) merges it, and **shapes a pitch** from the whole theme: each signal
once, with its repeats, and its ideas attached. The floating pool is still one
click away.

What nobody repeats **fades**, derived from the team's cycle: faint after one
cycle (building plus cooldown), archived after two, unless its theme is pinned
or got something new, or it is in a pitch. Archived items stay searchable.
The Dumper never touches heat, priority or fury, and never reads a Brain.
