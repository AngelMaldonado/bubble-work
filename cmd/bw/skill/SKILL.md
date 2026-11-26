---
name: bubble
description: Work on Bubble Work threads with the `bw` CLI — read a thread's brief, check out its document, edit it with your own file tools, push it back, create a thread or move its state. Use whenever the person mentions Bubble, a thread (an id or project#number such as bubble-work#14), planning or tracking a task, or types /bubble.
---

# Bubble Work through `bw`

Bubble Work is where the person's department plans its work and records it in **threads**, each with a markdown document (why it exists, the plan as `- [ ]` checkboxes, a Logbook). `bw` talks to it for you, so documents never pass through your context and you never handle a token.

## Do not report progress step by step

At the end of the day the person's checkout collect drafts their Report from git and this session, and they confirm it. Do the work; write in the thread only what the work itself needs (the plan, a decision, a checkbox that is really done).

## Commands

| Need | Command |
|---|---|
| The thread in a few lines: state, outline, open checkboxes, comments, local copy | `bw fetch <thread>` |
| Its document and pages on disk, to edit | `bw checkout <thread>` (prints the paths) |
| Send the edits back | `bw push` |
| A new thread (you own it) | `bw new <project> <name>` (checks it out) |
| Move it: `committed`, `started`, `review`, `completed`, or a state's name | `bw state <state>` |
| What is checked out, what is unpushed | `bw status` |
| Something fails | `bw doctor` |

A thread is its id or `project#number`. After `bw checkout` in a repository, later commands there need no thread: they use the one checked out from that repository and branch.

## How to work

1. **Search before creating.** `bw fetch` the thread the person names. If they name none, ask, or use the lean MCP tools (`sequence_next`, `document_search`) to find the half-done thread that already exists.
2. `bw checkout <thread>`, then edit the printed files with your normal file tools. A new file in the pages folder becomes one of the thread's pages.
3. Tick a checkbox (`- [x]`) only when that step is really done.
4. `bw push`. If it says **conflict**, someone else changed the same lines: resolve the `<<<<<<<` markers in the file, then `bw push` again. Never delete their text to make the conflict go away.
5. When the work is done, `bw state review` (someone checks it) or `bw state completed`.

## Writing the document

- Write it in the shape the work has: no template is required. `## Definition of Done` (verifiable facts) and `## Logbook` are optional, at most once each.
- Checkboxes count anywhere in the document; only real `- [ ]` lines.
- Keep it current and short: it is where the next person starts.

## When bw is missing or fails

`bw doctor` says what is wrong (not logged in, a lean token, the instance unreachable). Tell the person what it said; do not look for another way to write.
