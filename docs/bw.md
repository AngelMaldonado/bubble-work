# bw

Use the [Bubble Work MCP server](mcp.md#connecting) for routine work and
precise edits, even across several pages. `bw` is the optional CLI: check out
Markdown files for a broad rewrite, repeated editing passes, a local diff, or
a merge conflict. It can also handle supported tasks when MCP is unavailable.

The [agent installer](mcp.md#install-the-skills-and-native-tools) offers `bw`
and, on macOS, BubbleBar. It writes the CLI at `~/.bubble/bin/bw` (`BW_HOME`
overrides `~/.bubble`) without editing your shell or agent settings.

```sh
curl -fsSL https://<instance>/skill/install.sh | bash
"$HOME/.bubble/bin/bw" login <instance>   # approve in the browser
```

The separate legacy `/bw/install` still installs the `/bubble` skill and
configures Claude Code's checkout directory. The combined installer does not
run that legacy setup.

The instance serves the `bw` built with it (`internal/bwdist`), so `bw update`
always brings the one that matches the server. `bw` has a version of its own
(`cmd/bw/VERSION`, apart from the server's; bump it when bw changes), and the
instance says which one it serves in `/bw/versions.json`. When it serves a
later one, bw says so once a day after a command, on stderr, with the command
to run: only at a terminal, never in CI or into a pipe (an agent's
context), and `BW_NO_UPDATE_NOTIFIER=1` silences it. `bw doctor` reports it
too. `bw` is a client of the MCP endpoint: every operation is a server tool,
and nothing bypasses a rule.

## Commands

| Command | What it does |
|---|---|
| `bw login <instance>` | Device flow: bw shows a code, the person approves it at `/bw/<code>` signed in, and bw receives a **full** token named `bw · <host>` (90 days) |
| `bw guide`, `bw open <thread>` | Compact department guide; a thread's brief, checks, state and hash (link, id or `project#number`) |
| `bw review <thread-id>` | Submit verified work for review: JSON on stdin with `base`, optional exact `edits`, `checks`, and `evidence` |
| `bw context --team <team>`, `bw bets <team> [bet-id]` | Read the team's planning context and assigned bets; `context --project <slug>` also works |
| `bw pitch list <team>`, `bw pitch read <id>`, `bw pitch draft <team>` | Compare pitches or create a draft from `title`, `body`, and `appetite` on JSON stdin; never places a bet |
| `bw fetch [thread]` | The card, the document's outline, the open checkboxes, the local copy |
| `bw checkout <thread>` | The document and its pages on disk |
| `bw push [thread]` | Sends what changed; merges what does not overlap (`git merge-file`) and stops with markers on what does |
| `bw new <project> <name> [--bubble <id\|name>]` | Opens a thread (its creator owns it), in a bubble by its id or the name of an open one, and checks it out |
| `bw state [thread] <state>` | Moves it, by state name or group |
| `bw status`, `bw doctor` | What is checked out and unpushed; whether bw can work here |
| `bw collect now [--dry] [--day YYYY-MM-DD]` | The checkout collect: drafts today's [Report](concepts.md) (or a past day's) from this machine and submits it (`--dry` prints the draft instead) |
| `bw collect schedule auto`, `HH:MM`, `unschedule`, `status` | Runs it by itself: `auto` when the instance says your checkout has come, or every day at a fixed time here (a launchd agent or a systemd user timer) |
| `bw collect due` | Collects each day the instance says this machine owes (what `auto` runs every five minutes) |
| `bw hook zsh\|bash` | The shell snippet that records each command with its directory, for the collect (`eval "$(bw hook zsh)"` in your rc) |
| `bw install`, `bw update`, `bw uninstall` | The skill, the binary, everything bw put on the machine |

A thread is its id or `project#number`. After a checkout inside a git
repository, commands there without a thread use the one checked out from that
repository and branch.

## On disk

Everything is under `~/.bubble` (`BW_HOME` overrides it):

| Path | What |
|---|---|
| `bin/bw` | the binary |
| `login.json` | logins (0600); BubbleBar follows them too |
| `config.json` | `checkout_ttl_days` (default 7), `collect_repos`, `ai` (default `["claude", "codex"]`) |
| `checkouts/<host>/<project>/` | `14-x.md` and its pages folder `14-x/`, as in the project's repository |
| `state/` | the last update check (`update-check.json`), each checkout's bases, the repository bindings, what `install` changed, the collect's repositories and last run (`collect.json`), the shell history (`history.log`) |
| `logs/collect.log` | what the scheduled collect printed |
| `skill/bubble/SKILL.md` | the skill |

A checkout unused for its TTL is removed on the next command, **unless it has
changes not pushed**. A push never deletes a file on the server.

## The checkout collect

This draft-and-review workflow is separate from the on-demand [`/collect` skill](mcp.md#install-the-skills-and-native-tools), which publishes directly. They share the same one-Report-per-day slot.

`bw collect now` reads, since the last collect (at most today), only what
belongs to the repositories you work in: those you ran `bw checkout` in, plus
`collect_repos` in `config.json`.

- **git**: your commits there (by your author email) and what is uncommitted;
- **AI sessions**: Claude Code's and Codex's transcripts of those repositories,
  prompts and replies only;
- **the shell**: `bw`'s own history (`state/history.log`, from `bw hook`), which
  records the directory, so other projects' commands are left out;
- **unpushed thread copies**.

Secrets are redacted before the AI reads anything. The first AI CLI in `ai`
(`config.json`, default `claude` then `codex`) that answers drafts the Report
with the server's prompt (`collect`, visible in Prompts) and shape, with no
tools and no saved session; the draft is submitted (`report_submit`), and bw
prints the link to answer it. The sources stay on the machine.

**By itself, at the checkout.** The checkout time lives on the instance: a
team's (Settings → Teams, with its working days and holidays) or your own (your
profile), read in your time zone. A machine collects by itself only once you
opt in there: `bw collect schedule auto` (or BubbleBar's "Collect my Report at
checkout"). Then every five minutes, and at login, `bw collect due` asks the
instance (`checkout_get`) which days this machine owes: the last working day,
if it was missed (a machine asleep at its checkout collects it the next
morning, under that day), and today once its checkout has come. Weekends,
holidays and days you said "not today" are skipped; a day already in that
day's Report from this machine is not collected again; days before you opted
in are left alone. Each day is tried once (`state/collect.json`, `tried`);
`bw collect now --day` tries again by hand. A past day is read whole, from its
start (or its last collect) to its end, and still gets the whole wait for
answers.

Outside `~/.bubble`, `bw install` adds only a symlink to the skill in each
agent's skills folder (`~/.claude/skills`, `~/.codex/skills`, `~/.agents/skills`,
where the agent exists) and `~/.bubble/checkouts` to Claude Code's
`permissions.additionalDirectories`; `bw collect schedule` adds the launchd
agent (`~/Library/LaunchAgents/space.bubble.bw.collect.plist`) or the systemd
user units (`bw-collect.service`, `bw-collect.timer`). `bw uninstall` removes exactly those, then
what bw made in `~/.bubble` (`bin/bw`, `login.json`, `skill/`, `state/`,
`checkouts/`, `logs/`), and the folder only if nothing else is left in it:
another program's files there, and your `config.json`, stay. Tokens are
revoked in the app.
