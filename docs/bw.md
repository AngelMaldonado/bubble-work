# bw

`bw` is Bubble Work's CLI for agents and people. An agent reads a thread in a
few lines, edits its document as local files and pushes it back, so the
documents and the tool traffic never enter its context. It ships with the
`/bubble` skill, which tells agents how to use it.

```sh
curl -fsSL https://<instance>/bw/install | sh   # into ~/.bubble/bin, checked against SHA256SUMS
bw login <instance>                               # approve the code in the browser
```

The instance serves the `bw` built with it (`internal/bwdist`), so `bw update`
always brings the one that matches the server. `bw` is a client of the MCP
endpoint: every operation is a server tool, and nothing bypasses a rule.

## Commands

| Command | What it does |
|---|---|
| `bw login <instance>` | Device flow: bw shows a code, the person approves it at `/bw/<code>` signed in, and bw receives a **full** token named `bw · <host>` (90 days) |
| `bw fetch [thread]` | The card, the document's outline, the open checkboxes, the comments, the local copy |
| `bw checkout <thread>` | The document and its pages on disk |
| `bw push [thread]` | Sends what changed; merges what does not overlap (`git merge-file`) and stops with markers on what does |
| `bw new <project> <name>` | Opens a thread (its creator owns it) and checks it out |
| `bw state [thread] <state>` | Moves it, by state name or group |
| `bw status`, `bw doctor` | What is checked out and unpushed; whether bw can work here |
| `bw collect now [--dry]` | The checkout collect: drafts today's [Report](concepts.md) from this machine and submits it (`--dry` prints the draft instead) |
| `bw collect schedule HH:MM`, `unschedule`, `status` | Runs it every day at that time (a launchd agent or a systemd user timer) |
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
| `state/` | each checkout's bases, the repository bindings, what `install` changed, the collect's repositories and last run (`collect.json`), the shell history (`history.log`) |
| `logs/collect.log` | what the scheduled collect printed |
| `skill/bubble/SKILL.md` | the skill |

A checkout unused for its TTL is removed on the next command, **unless it has
changes not pushed**. A push never deletes a file on the server.

## The checkout collect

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
with the server's prompt (`collect`, editable in Prompts) and shape, with no
tools and no saved session; the draft is submitted (`report_submit`), and bw
prints the link to answer it. The sources stay on the machine.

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
