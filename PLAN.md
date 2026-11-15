# Bubble Work — reshape plan

**Status:** rounds 1–3 answered (2026-11-14) ·
phases 1–3 committed on `wip`, not pushed · nothing is released until v2.0.0.

The old `PLAN.md` (3,473 lines) is in git: `git show 0ed596f:PLAN.md`.

---

## Decision tree

```
Reshape
├── Product ........ ✅ sentence, goals, non-goals
├── Language
│   ├── ✅ English-native everywhere, now: docs, UI, server messages
│   ├── ✅ prompts ship in English and Spanish
│   └── ✅ T1  the global lead sets the instance default; each person may override their UI
├── Docs ........... ✅ no decision log; README, AGENTS, docs/ incl. roadmap.md
├── Repo
│   ├── ✅ MIT · web/dist untracked · three recipes · stray files out
│   ├── ✅ one docker/ directory; updates stay opt-in, as they work today
│   ├── ✅ pre-commit runs the fast checks only
│   └── ✅ /theme, /theme/mock, /theme/model and the prototypes are removed
├── Release
│   ├── ✅ wip stays; `just release` opens a PR to main and waits for green or red
│   ├── ✅ the merge triggers the release workflow; no :edge
│   └── ✅ T2  main's Runner Fleet runner on reko-3 stays; fork PRs are skipped
├── Model
│   ├── ✅ flow log; `started` on first evidence; buoyancy untouched
│   ├── ✅ review is optional, per thread, chosen by whoever works it
│   ├── ✅ intervals are automatic: the lead sets a length, the rest is computed
│   │   └── ✅ T3  an *iteration*; the plan is what is committed or started at a boundary
│   ├── ✅ integrations behind one provider-agnostic contract; GitHub first
│   │   └── ✅ T4  GitHub adds evidence and moves review; it never completes a thread
│   └── ✅ thread templates per team, offered, never enforced
├── Features ....... ✅ tiers; views opt-in per person; MCP tools follow the switches
└── Last ........... ✅ one migration baseline at v2.0
```

---

## Settled

| Area | Decision |
|---|---|
| Product | The sentence, six goals and three non-goals stand as drafted; they open `docs/concepts.md`. |
| Language | English is native, now: docs, `AGENTS.md`, recipes, CI, UI source strings and server messages. Spanish becomes a catalogue. Prompts ship in both languages. The **global lead** sets the instance's default language, which picks the prompts agents receive and what a new person sees; **each person** may choose their own UI language, which changes nothing for anyone else or for agents. Existing instances are migrated to Spanish (nothing changes for Cuby or AYE Tec); a fresh install starts in English. UI routes become English (`/planner`, `/sequence`, `/settings`, `/inventory`, `/space`, `/artifact`, `/all`) **without redirects**: old links break, knowingly. |
| Docs | No decision log, no `CHANGELOG.md` (GitHub release notes are the changelog). `docs/` holds `concepts.md`, `architecture.md`, `self-hosting.md`, `mcp.md`, `development.md`, `roadmap.md`. This file is deleted when the last phase closes. |
| Licence | MIT. |
| Bundle | `web/dist` is no longer committed; CI and the image build it. |
| Layout | Binary in `cmd/bubble/`. One `docker/` directory. `deploy/` disappears. |
| Updates | Opt-in, as today: AYE Tec presses "Pull latest and restart" in Coolify; Cuby presses the in-app button. The daily pull (`update.sh`, timers) is removed. |
| Recipes | `just dev`, `just test`, `just release`; the rest are sub-verbs or binary subcommands. |
| Pre-commit | Fast checks only (go test, svelte-check, bun test). |
| Prototypes | `/theme`, `/theme/mock`, `/theme/model`, `prototypes/`, `mock.ts`, `mockmd.ts`, `docs/prototypes/`, `docs/grill/` are removed. |
| Release | `wip` stays. `just release` opens the PR to `main`, loops until checks are green or red, and the merge triggers the release workflow. All tests and checks run on a self-hosted runner. No `:edge`. |
| Runner | Kept secure from third parties. The Runner Fleet runner `bubble-work` on reko-3 (DinD, `RUNS_ON`) stays as it is on `main`. A fork's PR is **skipped**, never run on reko-3 or on GitHub-hosted runners. If the runner is offline, `just release` says so and stops. |
| Backup | Backup-by-default is deferred. |
| Lifecycle | `review` is added as a state group. Every state change is logged and never warms, not even as pulse. A thread moves to `started` on its own on its first evidence: a **Committed** thread on any evidence (document edit, ticked box, link); a **backlog** thread only on a link (a commit or PR), never on writing its document, because refining the backlog is planning. Old bubbles still sink exactly as today. |
| Review | Never mandatory. Whoever works a thread may ask for a review on that thread; otherwise it completes directly. Review waiting time is measured only on threads that asked. |
| Iterations | Called **iterations**; the heat *cycle* keeps its name and behaviour. A lead sets a length and a start weekday per team. A thread is **committed** when it enters the new *Committed* state (group `unstarted`), which every workspace gets, new and existing. **The plan at a boundary** is every thread committed or started at that instant, read back from the flow log, never stored. **An interruption** is a thread that becomes committed or started during the iteration and was not in the plan; "who asked" is an optional note. The sequence is not part of the definition. AYE Tec sets none. |
| Integrations | One provider-agnostic contract; GitHub is the first provider, connected by one webhook and secret per linked repo. Facts: commit pushed, change opened, review asked, review answered, change merged, deploy succeeded, deploy failed. For a thread named `BW-n`: a commit or PR adds evidence and sets `started`; a review request moves it to `review`; changes requested move it back to `started` (rework); a merge adds evidence and **never** completes it; a failed deploy or rollback is a failed-deployment event on the workspace. Nothing is written back to GitHub. |
| Templates | A lead writes named templates per team. They are offered when a thread is created, to people and agents; nothing is enforced afterwards. |
| Features | MCP tools follow the switches; MCP is shared by every kind of team. **Core** (always): teams, projects, bubbles, threads, documents, comments, evidence, inbox, people, objectives, personal pins, iterations/flow, thinking artifacts. **Views**, no switch, opt-in per person in their sidebar: planner and flow (leads), sequence, roadmap, inventory (with access), My space; Everything, Inbox and Focus view always show. **Per-team switch** (off hides the screen and its MCP tools): code (repos, GitHub, `BW-n`). **Experimental** (per-team switch, labelled, off on new instances): AI fury, Grill Me. |
| Migrations | One baseline at v2.0, last. |
| Version | The reshape ships as **v2.0.0**, in one release when Angel says it is done. Until then: commit on `wip` as each piece finishes, never push, never release. The release needs a `BREAKING CHANGE:` footer (the migration baseline is one) so `version.sh` jumps to 2.0.0. |

### Assumptions I took from your answers — strike any that is wrong

- **Comments.** "Now" covers docs, UI and server messages. Code comments are
  translated in every file a phase touches, and whatever is left is swept in
  the last phase, not in one giant commit up front.
- **Instances and the `docker/` move.** Neither instance reads compose files
  from the repo at update time: AYE Tec's compose is pasted into Coolify, and
  Cuby updates through the button. So the move needs no change on either box.
- **Merging.** When the PR is green, `just release` fast-forwards `main` to
  `wip`; GitHub marks the PR merged. History stays linear and `wip` never
  diverges from `main`. On red it stops, prints the failing job and leaves the
  PR open; the next `just release` reuses it.
- **Prompts a lead already edited** stay as written, in the language they were
  written in. The English and Spanish versions are the shipped defaults.
- **Lifecycle.** You did not object to `started` being set automatically on
  first evidence, so it is in.

---

## Questions

Rounds 1–3 are answered and folded into "Settled". Follow-ups are asked in
the session and folded in the same way.

---

## Action plan

Work happens on `wip` in small commits; `just release` publishes once phase 2
exists. Phases 1–3 change nothing for people using the product, apart from the
removed routes.

### Phase 1 — Hygiene (done, `f5f2f2b`)

- [x] `LICENSE` (MIT).
- [x] `.gitignore`: `__pycache__/`, `.pi/`, `.claude/`, `skills-lock.json`; drop the two tracked `.pyc`. Angel moves `hosted.md` out.
- [x] Remove `/theme`, `/theme/mock`, `/theme/model`, the prototypes and their fixtures, `docs/prototypes/`, `docs/grill/`.
- [x] Untrack `web/dist`; the image and CI build it; `just dev` builds it locally.
- [x] `main.go`, `cmd_*.go`, `channels_whatsapp.go` → `cmd/bubble/`.
- [x] `Dockerfile` and both compose files → `docker/`; update `release.yml`.
- [x] Remove `scripts/update.sh`, the timers and the launchd agent.
- [x] Group `scripts/` into `release/`, `seed/`, `lab/` (`simulated.sh` went to `seed/`: dev and stop source it to purge what `seed agents` creates).
- [x] Image built from `docker/Dockerfile` on reko-3 and smoke-tested (`/api/version`, UI served); suite 1036/0.

Done when: the root holds docs, `go.mod`, `go.sum`, `justfile`, `.env.example` and directories only; an image builds from `docker/Dockerfile`; the whole suite passes.

### Phase 2 — Recipes and release

- [x] `justfile` with three verbs and their sub-verbs (`just dev help` lists them).
- [x] Pre-commit runs the fast `just test` (~16 s); `just test all` is what CI runs.
- [x] Commit phases 1 and 3 on `wip`, merge `origin/main` (`83440a5`), re-run the suite (1036/0).
- [x] Workflows keep the reko-3 runner; fork PRs skipped instead of sent to GitHub.
- [x] `just release`: guards, version and notes as the PR title and body, wait for green or red, fast-forward `main`.
- [ ] First real `just release`: the v2.0.0 release, when Angel says the reshape is done.

Done when: pushing `wip` releases nothing, and one `just release` ends with a published version or a named failing job.

### Phase 3 — Docs in English (done, `b90c432`)

- [x] `README.md`, 120 lines or fewer (103).
- [x] `docs/concepts.md` (opens with the product definition), `architecture.md`, `self-hosting.md` (absorbs `deploy/*.md`), `mcp.md`, `development.md`, `roadmap.md`.
- [x] `AGENTS.md` rewritten to match; `deploy/` removed.
- [ ] The README's compose URL points at `main/docker/compose.yml`, which exists only after the next release.

Done when: a newcomer installs it and connects an agent from the README alone. (Install steps verified against `:stable` on reko-3; connecting an agent not yet tried from the README.)

### Phase 4 — Language (done)

- [x] Agent guide cut to the core; optional features explained only when on (from Phase 5): `<!-- if:feature -->` blocks, `CutGuide`.
- [x] UI routes in English, no redirects (`/planner`, `/sequence`, `/settings/<tab>`, `/inventory`, `/space`, `/artifact/<id>`, `/all`).
- [x] Instance language (`features.language`; existing instances `es`, fresh `en`) and per-person override (prefs; Ajustes → Mi usuario). The app reloads when the language changes.
- [x] UI strings: English source, Spanish catalogue (`t()`, `lib/i18n/es/*.ts`); a test fails on a key translated two ways.
- [x] Server messages: the same catalogue mechanism (`i18n.Errorf`, `internal/i18n/es_*.go`), rendered at the edge for REST and MCP; MCP descriptions too.
- [x] `prompts/en/` and `prompts/es/`; the instance language picks one.

Done when: the same instance reads fully in English or fully in Spanish, and an agent is addressed in the instance's language. (The live suite runs in Spanish and checks Spanish text word for word; English was not walked through in a browser.)

### Phase 5 — Feature tiers (done)

- [x] One switch per optional feature in `team_features` (+ department defaults in `features`); experimental ones labelled. Fury moved from global to per team.
- [x] MCP tool list built from the person's teams' switches (one cached server per set). Cutting the agent guide to the core moves to Phase 4, with the prompt rewrite.

Done when: a default agent session loads the core tools only.

### Phase 6 — Flow log and optional review (done)

- [x] Migration: the `review` group, a *Committed* state (group `unstarted`) in every workspace, and state-change events. Seeded names are Spanish (*Comprometido*, *En revisión*) like the founding states; Phase 4 decides how state names follow the language.
- [x] Every state change is logged once, by the model hooks on `threads` (any door: app, MCP, Grill Me), with from/to groups and the actor.
- [x] `started` on first evidence (committed: any; backlog: links); commit / ask for review / request changes in the thread menu and via `thread_update state: committed|review|started`; reopen is a logged move out of `completed`.
- [x] Test: no state change warms anything or counts as pulse (`internal/bubble/flowlog_test.go`, verified to fail if the view counts it); migration seeding and down (`migrations/flow_log_test.go`); REST door in the live suite.

### Phase 7 — Iterations and metrics (built; real-data check pending)

- [x] Iteration length and start day per team (`teams.iteration_weeks`, `teams.iteration_start`; set in Ajustes → Equipos).
- [x] Pure functions over the flow log with `now` as a parameter: plan at a boundary, interruptions, and the six metrics (`internal/flow`). Existing threads get a *baseline* move so current work counts in the plan.
- [x] Metrics view per team, by iteration (`/flow`, `GET /api/teams/{id}/flow`). Not yet looked at in a browser.

Done when: a week of real Cuby work shows cycle time, review wait and interruptions without anyone typing a number.

### Phase 8 — Integrations (built; real-repo check pending)

- [x] The provider contract and the `BW-n` resolver through repo links (`internal/bubble/forge.go`).
- [x] GitHub adapter: webhook, secret, the facts in "Settled → Integrations". A lead connects a repo with ⚡; the secret is hidden from the API and shown once.
- [x] Deploy failures (`deployment_status` failure/error) feed "failed deployments". GitHub sends no rollback event; a rollback counts only if it reports as a failed deployment.

Done when: an agent finishes a thread with two Bubble calls and its commits show up as evidence on their own.

### Phase 9 — Thread templates (done)

- [x] Templates per team in Settings; offered at creation (app picker; `thread_create template`); the default applies through both doors; a template never overwrites a written document.
- [x] Docs updated: the document is free, the start is not blank.

### Phase 10 — Structure

- [x] Split `internal/bubble` by domain (`ops.go` → `ops_*.go`, `agentops.go` gone) and `mcpapi.go` by tool group (`tools_*.go`). Same packages, no behaviour change; separate packages were not attempted.
- [x] Port live checks to Go tests as areas are touched; `test.sh` shrinks. The reshape's checks live in `internal/apitest` (real router and API rules); `test.sh` is in English (1034 checks; expected Spanish server messages stay, the suite runs its instance in Spanish).
- [x] Sweep the remaining Spanish comments, test names and log lines. Left on purpose: the 70 migrations (the baseline replaces them), fixture data, strings tests and the fake AI proxy match, git commit subjects written to workspaces, and `antes-de-<tag>.zip`.
- [ ] Migration baseline at v2.0, with both instances on the same version and backed up.
- [ ] Delete this file.

---

## Facts this plan rests on (measured 2026-11-14)

| Area | Fact |
|---|---|
| Docs | `README.md` 568 lines; old `PLAN.md` 3,473 |
| Bundle | `web/dist` 3,992 tracked files; git pack 92 MiB |
| Scripts | 25 files; `test.sh` 3,313 lines, run by the pre-commit hook |
| Release | 19 releases between 2026-09-10 and 2026-11-10, each published as `:stable` on push to `main` |
| Update | In-app button exists (`POST /api/update`, global lead); daily pull timer also exists |
| CI | Self-hosted runner `bubble-work` on reko-3 via Runner Fleet, DinD, chosen by repo variable `RUNS_ON` (unset → `ubuntu-latest`); fork PRs go to GitHub. Moved there 2026-11-09 after hosted jobs stopped over a $0 Actions budget. `main` also has `just hotfix start\|ship` and `backmerge.yml` (main→wip PR after each push to main). |
| Heat | The heat cycle is a rolling window (`cycle_hours`), not a calendar interval |
| Code (start of reshape) | Go 20k lines (`internal/bubble` 10.7k, `mcpapi.go` 2,027); frontend 40k lines, 94 components; 70 migrations |
| Agents | 68 MCP tools, about 4k tokens of descriptions, plus a 15 KB guide |
| Language | UI and server messages hard-coded in Spanish; no language setting; prompts in Spanish |
| Switches | `team_features` covers sequence and roadmap; fury and personal space are global switches |
| Branches | `wip` contains `main` since `83440a5`; `release-preview` reads the tags again (next: `v1.7.0`). |
| Heat bug (fixed 2026-11-14) | `AddLink` (MCP `evidence_add`) recorded `link-added` twice; now once, through the `thread_links` hook. Earlier double rows stay in history. |
| Metrics | `events` has 6 kinds, none for state changes; threads have `completed_at`, no `started_at`, no review state |
