# Bubble Work — `bw`, Reports and the collector

**Status:** grilled 2026-11-26, four rounds answered · nothing built yet ·
ships with v2.0 together with BubbleBar (`feat/desktop`).

The previous plan (the reshape, phases 1–10) is in git: `git show 326b03fa:PLAN.md`.

**Goal:** agents stop paying context to report progress. MCP keeps a lean
surface; a skill (`/bubble`) and a binary (`bw`) do the heavy lifting off the
model's context; reporting moves to a scheduled **collect** that drafts a
**Report** the person confirms. A personal ESP collector beeps when a Report
needs answers.

---

## Decision tree

```
bw + Reports
├── Binary ......... ✅ separate Go CLI `bw` (macOS + Linux), an MCP client over HTTP
│   ├── ✅ everything under ~/.bubble; outside it only the OS timer, skill symlinks,
│   │      agents' allowed-folder entry, BubbleBar.app — `bw uninstall` removes all
│   ├── ✅ no resident daemon: the OS timer runs `bw collect`
│   └── ✅ BubbleBar reads bw's login instead of scraping agent configs
├── In session
│   ├── ✅ `bw checkout <thread>` / `bw push`, local copies with a configurable TTL
│   ├── ✅ copies in ~/.bubble/checkouts; `bw install` allows that folder in each agent
│   ├── ✅ `/bubble fetch`: bounded context, never the whole document
│   └── ✅ agents do not report step by step: the collect reports
├── MCP ............ ✅ lean profile by default + full on request (bw, or a header)
├── Collect
│   ├── ✅ "checkout" = two verbs: thread checkout, and an end-of-day checkout time
│   ├── ✅ health-checks the AI CLIs on the machine (claude, codex, …) and spawns one
│   ├── ✅ sources: git in linked repos, AI transcripts, local copies, shell/app activity
│   └── ✅ raw sources never leave the machine
├── Report (new entity)
│   ├── ✅ one per person per day; each machine's collect adds a part
│   ├── ✅ grill-style questions, each `required` or `optional` to publish
│   ├── ✅ expires the same day, 60 min after checkout: recommendations applied
│   ├── ✅ readers: the person + the leads of their team
│   └── ✅ the Watcher reads it; /flow is unchanged (per team, from the flow log)
├── Answering ...... ✅ BubbleBar, web app; the ESP device beeps to ask for answers
└── Device
    ├── ✅ MQTT, broker embedded in Bubble (mochi-mqtt); external EMQX optional by env
    ├── ✅ claim + Wi-Fi from the browser over USB (Improv over Web Serial)
    └── ✅ per-device secret over TLS, hashed like bw_ tokens; revoke kicks
```

## Settled

### `bw`, the binary

- Go, `cmd/bw`, cross-compiled for darwin/linux (arm64, amd64). Named `bw`
  because the server binary is already `bubble`; the skill is still `/bubble`.
- Speaks MCP JSON-RPC over plain HTTP to `/mcp`, as BubbleBar does: `bw_`
  tokens only open `/mcp` and `/api/integrations` (`internal/bubble/tokens.go`),
  and "one operation, two doors" stays — `bw` is a client, not a third door.
  The JSON never reaches the model: `bw` prints one line, `--json` on request,
  hints on stderr, meaningful exit codes (0 ok · 1 failure · 2 usage · 4 not
  found or denied).
- `bw login`: approved in the browser (device flow), creates a `bw_` token,
  saved 0600 in `~/.bubble`. Never a token on argv. Several instances at once.
- `bw doctor`: the instance answers, the token is valid, which AI CLIs exist,
  are logged in and answer.
- Writes stamp the client: signed as the person, "via Claude Code · bw".

### Layout of `~/.bubble`

```
~/.bubble/
  bin/bw                      the binary (on PATH via one line the installer prints)
  config.toml                 instances, checkout TTL, checkout time, AI CLI order, sources
  login.json                  logins (0600) — BubbleBar reads it too
  checkouts/<instance>/<project>/<seq>-<slug>/   thread copies (document + pages + .base)
  collect/<date>/             journal: what each run read, the draft it sent
  skill/                      the /bubble skill (symlinked into each agent's skills dir)
  logs/
```

Outside it, and only these: the launchd plist (`~/Library/LaunchAgents`) or the
systemd user unit; one symlink per agent skills dir; each agent's allowed-folder
entry for `~/.bubble/checkouts` (Claude Code's `additionalDirectories` and the
like); BubbleBar.app. `bw uninstall` removes them, then `~/.bubble`.

### In session: the skill

- `/bubble fetch [thread]`: name, state, owner, outline, unticked checkboxes,
  open comments, review state, related threads. Bounded, like Display's
  `get-metadata`; `bw read <thread> --section X` for one part.
- `/bubble checkout <thread>`: copies the document and its pages; binds the
  current repo + branch to the thread so later verbs need no id. The agent edits
  with its own file tools (paths are unambiguous: fixes the "wrong file" problem
  for good).
- `/bubble push`: sends the changes with the stored `base`; on a conflict it
  merges what does not overlap and stops on what does. Never retries blindly.
- `/bubble publish <file.md>`: an ephemeral markdown artifact, same URL on every
  publish (Display's model); the content goes from disk, not through the model.
- **TTL:** configurable (`checkout_ttl`, default 7 days). Purged on every
  collect run and on `bw` start; a copy with unpushed changes is never purged.
  A purged thread is fetched again by `bw checkout`.
- The skill tells agents **not** to report progress: the collect does it.

### MCP: lean profile

- Default `tools/list` for model-facing connections: a short guide and about
  eight tools (search, read, thread_get, capture, …; exact list open).
- `bw` (or a connection that asks, e.g. a header) sees and calls every tool.
- Shell-less clients (Claude Desktop, ChatGPT, claude.ai) keep working with
  the lean set; the full guide is one call away.
- The guide splits: a short core, the full text on demand.

### Collect

- `bw collect schedule 18:30` installs the OS timer at the person's checkout
  time; `bw collect now` runs one by hand.
- Each run: health-check the AI CLIs (order from config) → gather sources since
  the last run → spawn the AI headless (`claude -p`, `codex exec`, …) with the
  collect prompt → send the draft as this machine's part of today's Report →
  purge expired checkouts.
- Sources: git (commits and uncommitted diffs in repos linked to projects via
  `repo_link`), AI session transcripts (`~/.claude/projects`, `~/.codex`, …),
  unpushed local copies, shell history and app activity. App activity needs
  something resident: on macOS BubbleBar samples the frontmost app; Linux
  machines have git, transcripts and shell only.
- Raw sources stay on the machine. Only the draft reaches the server.

### Report

A person's account of a stretch of work: an **input**, like a document.

- One per person per day; every machine's collect adds a part (the same commit
  seen twice counts once).
- Period: since the person's last Report up to the checkout.
- Items, per thread: what was done; proposed changes (Logbook line, checkboxes
  to tick, state move, commit/PR evidence). Work outside any thread: offered to
  the Dump or as a new thread. Blockers and decisions.
- Questions, grill protocol (`id`, `choices`, `recommendation`, `depends_on`)
  plus `required` | `optional` to publish. Each choice carries the concrete
  changes it implies, so publishing is deterministic and needs no AI.
- Lifecycle: `drafting → waiting → ready → published`.
- **Expiry:** the same day, 60 minutes after checkout (per-team setting, capped).
  Unanswered questions take the recommended choice and everything publishes;
  those items are marked **by expiry**, visible to the person, the leads and
  the Watcher.
- Publishing applies the chosen changes through the normal operations, so they
  warm as evidence does today. The Report itself warms nothing and counts as no
  pulse (prove it, as in `internal/bubble/flowlog_test.go`).
- Readers: the person and the leads of their team (`teams.leadsHere` in the UI).
- AI-drafted text is labelled until the person edits it (as the Dumper's labels).
- Events (server → clients): `report.waiting`, `report.reminder`,
  `report.published`, `report.expired`.

### Watcher

- The wrap-up and the per-person assessment read published Reports next to the
  flow log: what a person says they did beside what the log shows.
- /flow metrics do not change: per team, never per person, from the flow log.

### Answering

- **BubbleBar:** a notification, then a small native form.
- **Web app:** a questions view.
- **ESP device:** beeps when a Report is waiting (0, 20, 40 min after checkout);
  it does not answer questions.

### Device: MQTT attachment

Modelled on Cuby's EMQX setup (`~/dev/work/cuby.work`, `docker/emqx/`,
`apps/backend/src/v1/mqtt-devices/`), made self-serve.

- **Broker:** mochi-mqtt embedded in the Bubble binary, auth and ACL through
  hooks (`OnConnectAuthenticate`, `OnACLCheck`) against PocketBase; one TLS
  listener. `BUBBLE_MQTT_URL` (or similar) points at an external broker
  instead — EMQX, users managed over its REST API, as Cuby does.
- **Topics** (no retain; QoS 1; ACL by username):

  ```
  bw/<device>/out/state   {online, fw, cfg}     hello on connect; LWT {online:false}
  bw/<device>/out/button  {msg_id, press}
  bw/<device>/in/report   {msg_id, report, waiting, expires_at}   beep + OLED
  bw/<device>/in/beep     {pattern}
  bw/<device>/in/ack      {msg_id}
  bw/<device>/in/ota      {url, sha256, expires_at}               later
  ```

- **Claim:** Settings → Devices → "Claim a collector": USB + Web Serial
  (Improv Wi-Fi) sends the Wi-Fi credentials and a single-use claim token
  (short TTL, like Cuby's print-USB pairing). The device trades the token for its
  broker credentials. One owner per device.
- **Auth:** a per-device secret issued once, kept in NVS, stored hashed; TLS
  with the server name (SNI). Revoke deletes it and kicks the session.
- Kinds as rows (`collector` first), so another kind needs no deploy.
- Lessons from Cuby: subscribe on every connect with `resubscribe` off; a denied
  subscribe comes back as QoS 128; denied publishes drop silently; connect by
  hostname; mind the ESP32's TLS buffer limits; broker users must be in the
  backups (with the embedded broker they are: PocketBase).

## Rules this changes (settled 2026-11-26)

- [x] **AGENTS.md, stored judgements:** Reports are a third allowed AI-written
      thing, beside the Watcher's assessment and the Dumper's labels: an input
      row written only by `internal/report`. AI-drafted text stays labelled
      until the person edits it; items applied at expiry are marked **by
      expiry**; a Report never touches heat, priority or fury directly.
- [x] **The guide's "write it down as you go" goes, for every agent:** the
      collect reports. MCP-only clients (Claude Desktop, ChatGPT) report nothing
      during the session either; what they did shows up only through a collect.
- [x] **Shell and app activity are read by default**, like the other sources;
      a person turns them off in `~/.bubble/config.toml`. Raw data never leaves
      the machine.

## Open questions

- The collect prompt: how it matches work to threads, when it asks.
- The exact lean MCP tool set, and how a connection asks for the full one.
- Whether the device needs more than the BOOT button (snooze?).
- How `bw` is distributed and updated (`bw update`; the instance serving it?).
- Where the web questions view lives (Inbox, beside the wrap-up note).
- Per-team expiry setting: who sets it, and the cap.

## Action plan

### Phase 1 — `bw` core and the lean MCP (built 2026-11-26, not committed)

- [x] `cmd/bw` (standard library only): `login` (device flow), `logout`, `status`, `doctor`, `~/.bubble` layout, `config.json`
- [x] `fetch` (bounded brief), `checkout`, `push` (3-way merge with `git merge-file`, markers on overlap), TTL purge that never drops unpushed changes; also `new` and `state`
- [ ] `read --section` (not needed yet: the checkout has the whole document)
- [ ] `publish` for ephemeral markdown, same URL
- [x] Token profiles: lean (8 tools, short guide `agents_guide_lean`) by default for new tokens, full on request per token; existing tokens migrated to full
- [x] The instance serves bw: embedded in the server (`internal/bwdist`), `/bw/install`, `/bw/download/{os}/{arch}`, `SHA256SUMS`, `bw update`
- [x] the `/bubble` skill (embedded in bw); `bw install` / `bw uninstall` (skill symlinks, Claude Code's `additionalDirectories`, recorded and undone exactly)
- [x] BubbleBar follows `~/.bubble/login.json` at launch (and as its first detection source)
- [x] UI: the approval page `/bw/<code>`; the profile in Settings → Tokens (on create, a chip, switch in the menu)

Measured on the local dev instance (characters ÷ 4): a 4-step session on a
4.7 KB thread costs ~34,800 tokens over today's MCP (79 schemas ~15.4k, the
guide ~7.3k, each reported step ~2.6k because every write echoes the whole
document); with a lean token and bw, ~4,000 fixed (8 schemas, short guide,
instructions, the skill) plus ~200 for fetch and checkout, and no reporting.

Deviations and findings:
- `config.json`, not `config.toml`: bw stays standard library only.
- Lean must ship together with the collect (Phase 2): until then lean agents
  report nothing during a session.
- Deleting a thread leaves its pages folder empty on disk (git tracks no
  folders): a small server gap, not fixed.
- `bw uninstall` leaves an agent's `skills/` folder if install created it empty.

### Phase 2 — Collect and Report (built 2026-11-26, not committed)

- [x] migration: `reports` (one per person per day; parts, items, questions, answers, outcome, `by_expiry`); no API rules, read through the operations
- [x] declared ops in `internal/report` (its only writer): `report_context`, `report_submit`, `report_get`, `report_answer`, `report_publish`, `report_list`
- [x] publishing through the normal operations (`Apply`, `SetThread`, `CreateThread`, `Capture`); each choice's `patch` makes it deterministic; submitting logs no event (tested)
- [x] expiry job: every minute, 60 min after the checkout, recommendations applied, Logbook lines say "by expiry"
- [x] the `collect` prompt (en, es; editable in Prompts) and the answer's schema, served by `report_context`
- [x] `bw collect now [--dry]`, `schedule HH:MM` (launchd / systemd user timer), `unschedule`, `status`; `bw hook zsh|bash` for the shell with its directory; sources scoped to the repositories you check out from; secrets redacted
- [x] web: `/report[/<id>]` (questions, the items as the answers leave them, publish) and a banner in the Inbox
- [x] the Watcher's wrap-up reads published Reports (`reports` in its bundle and prompt)
- [x] docs: concepts.md (Report), bw.md (the collect), mcp.md, AGENTS.md (a third stored AI-written thing), the guide (no step-by-step reporting, for every agent)
- [ ] BubbleBar: a notification and a native form (roadmap)
- [ ] events for the device (`report.waiting`…): with Phase 3
- [ ] per-team expiry setting (a constant 60 min for now)
- [ ] app activity sampled on macOS (BubbleBar)

End to end on the local dev instance with the real `claude` CLI and today's
bubble-work sources: the dry draft in 38 s matched every item to its thread
with exact ticks, turned the earlier session's work into one new completed
thread, asked a required question about uncommitted work, and turned the
test-2 miss ("owners people first" on the People-picker decoy) into a question.
Published through the API: ticks, Logbook lines and the new thread landed.

Findings: a lead of any of a person's teams reads their whole Report (items of
other teams included); the fury webhook's delayed push crashed Go tests when
it outlived the app (fixed: stopped on terminate, recovers).

### Phase 3 — Device (built and tried on the board 2026-11-26, not committed)

- [x] embedded mochi-mqtt (`internal/devices`), TLS always: the instance's certificate, or a CA of its own under `just dev` / `BUBBLE_MQTT_SELFSIGNED=1`; device logins and topics checked against `devices` (only the secret's hash kept)
- [x] claim: Settings → Devices, over Web Serial; the signed-in browser claims and hands the device its Wi-Fi, id, secret, broker and CA in one `BW:` line (not Improv: Improv carries only the Wi-Fi); a claim the device does not confirm is undone
- [x] Report events: a beep when a Report starts waiting and at +20 and +40 min (from the checkout, nothing stored), a clear when published, the current state on hello
- [x] firmware 0.1.1 (ESP-IDF 5.5): NVS settings, Wi-Fi WPA2/WPA3 with PMF and the drop reason on screen, MQTT over TLS (the instance's CA; the name is not checked on top of a private CA), OLED states, buzzer; BOOT silences, held 5 s forgets
- [x] simulated-device test over real TLS (login, ACL, hello, beep, revoke)
- [x] on the real board (ESP32-D0WD-V3): flashed through ESP Build's MCP, claimed from the browser, online on the broker, beeped and showed "1 question waits", cleared on publish

Findings: the office network `cuby24` refused the board at 2.4 GHz with
reason 202 (auth failed) until it was set up right; the firmware now shows
why on the OLED. The app is 984 KB: the default 1 MB partition would not have
fit (`sdkconfig.defaults` takes the large single-app one).

## Facts this plan rests on (measured 2026-11-26)

- `feat/desktop` (`~/dev/bubble-work-desktop`) has no commits beyond `wip`;
  its work is uncommitted: BubbleBar (Swift, `desktop/macos`, ~1,300 lines,
  read-only menu bar over MCP JSON-RPC, token detection from ~12 agents'
  configs), firmware (`firmware/`, an ESP32 wiring test: OLED, buzzer, BOOT
  button), `just dev desktop` and `just dev firmware` (built on ESP Build).
- MCP today: 73 tools, ~16 KB of descriptions; the guide (`prompts/en/bubble-work.md`)
  is ~2,950 words. Every document write needs `base`, so each step reads the
  whole document back into the model's context.
- Claude Code defers MCP tool schemas; the schema cost is mostly other clients'.
- Display (display.dev): bounded `read`/`search` over MCP, full `export` from
  the CLI; `--base-version` writes; actor type and name; same URL with versions;
  comments the agent reads and resolves.
- Cuby's MQTT (`~/dev/work/cuby.work`, all branches merged into main): EMQX
  5.8, mTLS + password per device, ACL by `${username}`, credentials issued
  once by an admin, no self-serve claim, no Wi-Fi provisioning in the repo.
- mochi-mqtt (Go) is embeddable, with auth and ACL hooks.

## Collect test (2026-11-26, by hand, no thread list)

`claude -p --tools "" --strict-mcp-config --no-session-persistence --json-schema …`
over one day of bubble-work sources: git, three Claude Code sessions (prompts and
replies only, capped), 32 shell lines (redacted). Opus 5.5, about 19k tokens in,
about 3.9k out, 34 s, $0.17. Scripts and output in `/tmp/bw-collect/`.

- **Good:** accurate summary and hashes, factual past-tense Logbook lines, one
  item per piece of work inside one commit, other organisations' shell lines
  dropped silently, a sensible "can't tell" question about files no session wrote.
- **Without threads it proposes a new thread per item** (7): matching against a
  real thread list is still untested, and the prompt needs a rule for work that
  is already done outside any thread (attach to a bubble? a new thread created
  completed? the Dump?).
- **It gendered the person** ("He …"): the prompt must address the person as "you"
  and keep Logbook lines impersonal.
- **One small invention** ("BLE" in the device research): drafts need the person's
  review; required questions should cover anything only inferred.
- **Shell history is nearly useless as it stands:** zsh records no working
  directory, so it can't be scoped to an instance. `bw` should record its own
  history with the working directory (a shell hook writing to `~/.bubble`).
- **Recurring questions:** the collector should remember a person's answers
  (e.g. "these untracked plan files are mine, leave them out") so it doesn't ask
  the same thing every day: a small collect memory in `~/.bubble`.

### Second run (with a thread list)

A throwaway `bubble-work` project on the local dev instance (4 bubbles, 9
threads with real checkboxes, decoys included), purged afterwards. Prompt v1
below; $0.21, 55 s, about 20k tokens in, 5.7k out.

- **Matching:** 7 of 8 items in the right place. The miss: "owners by default"
  and "pitch owners people first" lumped into one item and attached to the
  closest decoy (#4 "People picker in pitches"), with no ticks. Fix: one item
  per thread, and a question when a match is only partial.
- **Ticks:** 11 ticked, all correct, no false tick. Three true ticks withheld
  and turned into optional questions recommending "not sure": under-reporting,
  never false, which is the right failure with "recommendations applied".
- **Decoys untouched**; finished work with no thread became one new thread
  in the right bubble, created `completed`; inferred work ("flashed to the
  board") got a required question; "you" in the summary.
- **Gather commit bodies, not only subjects:** two of the four questions are
  answered by the commit messages.

### Collect prompt v1 (draft)

```text
You are Bubble Work's collector. At the end of a person's work day you read the
sources gathered on their machine and draft their **Report** for ONE Bubble
instance. The person confirms it; what they confirm is published to their
threads under their name. You never publish anything yourself.

Rules:
- **Scope.** Only work on the projects in scope. The shell history mixes every
  project and organisation the person works on: drop whatever is not in scope,
  and never mention it.
- **Evidence, not activity.** An item is something that changed: a commit, a
  file written, a decision agreed, a blocker hit. Exploring, chatting, running
  tests or reading are not items by themselves; they support one.
- **Threads.** Match each item to an open thread when one fits (only those
  listed). If none fits, leave `thread` null and say where it should go:
  `new-thread` (give a name) or `dump` (a loose idea).
- **Proposed changes** are what would be published: a Logbook line (one
  sentence, past tense, factual, with the commit hash when there is one),
  checkboxes to tick (only ones that exist), a state move by group (`started`,
  `review`, `completed`), evidence (commit hashes).
- **Questions** only where you are unsure AND the answer changes what gets
  published. At most 5. Each choice states its effect on the Report. The
  recommendation is one of the choices. `required: true` when publishing your
  recommendation unasked could put something false under the person's name;
  otherwise `optional`. Unanswered questions take the recommendation when the
  Report expires, so recommend the safest true thing.
- **Ticks** must quote an open checkbox exactly, and only when the sources show
  that step is really done. Related work is not a tick.
- **Work that is done but fits no thread:** if it is a step of an open thread,
  attach it there. Otherwise group what belongs together into as few new threads
  as possible, each in the bubble it belongs to (`new_thread_bubble`), with
  state `completed` when the work is finished. Only a loose idea goes to the Dump.
- **Inferred is not known.** When an item rests on inference (no commit, no
  explicit statement), lower its confidence and ask a required question.
- Address the person as "you" in the summary; Logbook lines are impersonal
  ("Fixed …", not "Angel fixed …").
- Short, plain English. Never copy secrets, tokens or credentials.
```

Output schema: `summary`; `items[]` {id, title, kind work|decision|blocker,
what, thread|null, destination thread|new-thread|dump, new_thread_name,
new_thread_bubble, proposed {logbook, ticks[], state, evidence[]}, sources[],
confidence}; `questions[]` (≤5) {id, text, why, choices[] {id, label, effect},
recommendation, required, depends_on[]}.

