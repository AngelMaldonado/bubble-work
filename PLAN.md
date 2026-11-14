# Bubble Work — reshape plan

**Status:** rounds 1 and 2 answered (2026-11-14) · round 3 has four questions ·
phases 1–3 committed on `wip`, not pushed · nothing is released until v2.0.0.

The old `PLAN.md` (3,473 lines) is in git: `git show 0ed596f:PLAN.md`.

**How to answer round 3.** Write under each `✍️`. **"yes"** accepts the ➡️
recommendation; anything else, say what and why. Strike any line under
"Assumptions" you disagree with.

---

## Decision tree

```
Reshape
├── Product ........ ✅ sentence, goals, non-goals
├── Language
│   ├── ✅ English-native everywhere, now: docs, UI, server messages
│   ├── ✅ prompts ship in English and Spanish
│   └── ❓ T1  who flips the language: the instance, the person, or both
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
│   │   └── ❓ T3  its name, and what counts as "the plan" at a boundary
│   ├── ✅ integrations behind one provider-agnostic contract; GitHub first
│   │   └── ❓ T4  how far GitHub drives a thread
│   └── ✅ thread templates per team, offered, never enforced
├── Features ....... ✅ three tiers; MCP tools follow the switches
└── Last ........... ✅ one migration baseline at v2.0
```

---

## Settled

| Area | Decision |
|---|---|
| Product | The sentence, six goals and three non-goals stand as drafted; they open `docs/concepts.md`. |
| Language | English is native, now: docs, `AGENTS.md`, recipes, CI, UI source strings and server messages. Spanish becomes a catalogue. Prompts ship in both languages. |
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
| Lifecycle | `review` is added as a state group. Every state change is logged and never warms. `started` is set on a thread's first evidence. Old bubbles still sink exactly as today. |
| Review | Never mandatory. Whoever works a thread may ask for a review on that thread; otherwise it completes directly. Review waiting time is measured only on threads that asked. |
| Intervals | A lead sets a length (1 week, 2 weeks…) per team. Boundaries, commitment and interruptions are computed from the flow log; nobody presses anything. AYE Tec sets none. |
| Integrations | One provider-agnostic contract; GitHub is the first provider. A commit, branch or PR names a thread as `BW-3`. |
| Templates | A lead writes named templates per team. They are offered when a thread is created, to people and agents; nothing is enforced afterwards. |
| Features | Core / per-team switch / experimental, as in the round-2 table. MCP tools follow the switches. MCP is shared by every kind of team. |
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

## Round 3

**T1 — Who flips the language.** You wrote "offer the user both options to
toggle their instance". Two things have a language: what a person reads (UI,
messages) and what agents are told (prompts, shared by the whole team).
➡️ Both levels:
- The **instance** has a default language, set by the global lead. It decides
  which prompt version agents receive and what a new person sees first.
- Each **person** may override the UI language for themselves. It changes
  nothing for anyone else and nothing for agents.

✍️

**T2 — The self-hosted runner.** Two facts to weigh:
- This repo is public. A self-hosted runner that runs pull requests from forks
  lets a stranger run code on your machine.
- CI already lived on a self-hosted runner (`reko-ci`, a VM on the Mac mini)
  and left it because a PR sat queued forever while the VM was off.

➡️
- The runner is a container on **reko-3**, recreated for every job, with no
  access to the host's docker socket or to any instance's data.
- The workflow runs only for branches of this repository; a fork's PR is
  skipped, never queued on the runner.
- Both `check` and `release` use it. If the runner is offline, `just release`
  says so within a minute and stops; it does not fall back to hosted runners
  on its own.

✍️
Yes, lest's keep runner secure from 3rd parties

**T3 — The interval: its name, and what "the plan" is at a boundary.**
"Cycle" already means the rolling heat window (`cycle_hours`), which decides
buoyancy and which you asked me not to touch. A calendar interval is a
different thing.

➡️
- Call the new one an **iteration** (extreme programming's own word). The heat
  cycle keeps its name and its behaviour.
- A team sets an iteration length and the weekday it starts on.
- **The plan at a boundary** is every thread that is committed or started at
  that instant. It is read back from the flow log, never stored.
- **An interruption** is a thread that becomes committed or started during the
  iteration and was not in the plan. "Who asked" is an optional note on it.
- The sequence is not part of the definition, so a team that does not use the
  sequence still gets interruptions measured.

✍️

**T4 — How far GitHub drives a thread.** "Fully" could mean GitHub only adds
evidence, or that it also moves threads.

➡️ Every provider speaks one small set of facts: commit pushed, change opened,
review asked, review answered, change merged, deploy succeeded, deploy failed.
For a thread named with `BW-n`:

| GitHub says | Bubble Work does |
|---|---|
| commit pushed, PR opened | adds evidence (heat), sets `started` if it was not |
| review requested on the PR | thread enters `review` on its own |
| changes requested | thread goes back to `started` (counts as rework) |
| PR merged | adds evidence; the thread is **not** completed automatically |
| deploy failed, or a rollback | failed-deployment event on the workspace |

Connection is one webhook and a secret per linked repo, so another forge only
needs an adapter. Bubble Work writes nothing back to GitHub in this phase.

✍️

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

### Phase 4 — Language (waits on T1)

- [ ] Instance language and per-person override.
- [ ] UI strings: English source, Spanish catalogue.
- [ ] Server messages: the same catalogue mechanism.
- [ ] `prompts/en/` and `prompts/es/`; the instance language picks one.

Done when: the same instance reads fully in English or fully in Spanish, and an agent is addressed in the instance's language.

### Phase 5 — Feature tiers

- [ ] One switch per optional feature in `team_features`; experimental ones labelled.
- [ ] MCP tool list built from the team's switches; agent guide cut to the core.

Done when: a default agent session loads the core tools only.

### Phase 6 — Flow log and optional review

- [ ] Migration: the `review` group and state-change events.
- [ ] Every state change goes through the shared operation (REST and MCP) and is logged.
- [ ] `started` on first evidence; "ask for review" on a thread; reopen recorded.
- [ ] Test: no state change warms anything; buoyancy results are unchanged.

### Phase 7 — Iterations and metrics (waits on T3)

- [ ] Iteration length and start day per team.
- [ ] Pure functions over the flow log with `now` as a parameter: plan at a boundary, interruptions, and the six metrics.
- [ ] Metrics view per team, by iteration.

Done when: a week of real Cuby work shows cycle time, review wait and interruptions without anyone typing a number.

### Phase 8 — Integrations (waits on T4)

- [ ] The provider contract and the `BW-n` resolver through repo links.
- [ ] GitHub adapter: webhook, secret, the facts in T4.
- [ ] Deploy and rollback facts feed "failed deployments".

Done when: an agent finishes a thread with two Bubble calls and its commits show up as evidence on their own.

### Phase 9 — Thread templates

- [ ] Templates per team in Settings; offered at creation; default passed to agents.
- [ ] Docs updated: the document is free, the start is not blank.

### Phase 10 — Structure

- [ ] Split `internal/bubble` by domain and `mcpapi.go` by tool group.
- [ ] Port live checks to Go tests as areas are touched; `test.sh` shrinks.
- [ ] Sweep the remaining Spanish comments.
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
| Code | Go 20k lines (`internal/bubble` 10.7k, `mcpapi.go` 2,027); frontend 40k lines, 94 components; 70 migrations |
| Agents | 68 MCP tools, about 4k tokens of descriptions, plus a 15 KB guide |
| Language | UI and server messages hard-coded in Spanish; no language setting; prompts in Spanish |
| Switches | `team_features` covers sequence and roadmap; fury and personal space are global switches |
| Branches | `wip` contains `main` since `83440a5`; `release-preview` reads the tags again (next: `v1.7.0`). |
| Metrics | `events` has 6 kinds, none for state changes; threads have `completed_at`, no `started_at`, no review state |
