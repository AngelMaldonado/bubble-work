---
name: bubble
description: Work on Bubble Work threads with the `bw` CLI — read a thread's brief, check out its document, edit it with your own file tools, push it back, create a thread or move its state. Use whenever the person mentions Bubble, a thread (an id or project#number such as bubble-work#14), planning or tracking a task, or types /bubble.
---

# Bubble Work through `bw`

The `bubble-work` Operator skill explains when to use MCP or a local checkout. Before writing with `bw`, confirm the instance and person with `bw status` and read the live rules with `bw guide` if needed.

## Commands

| Need | Command |
|---|---|
| The thread in a few lines: state, outline, open checkboxes, local copy | `bw fetch <thread>` |
| Its document and pages on disk, to edit | `bw checkout <thread>` (prints the paths) |
| Send the edits back | `bw push` |
| A new thread (you own it) | `bw new <project> <name> [--bubble <id\|name>]` (checks it out; `--bubble` takes a bubble id or the name of an open bubble) |
| Move it: `committed`, `started`, `review`, `completed`, or a state's name | `bw state <state>` |
| What is checked out, what is unpushed | `bw status` |
| Something fails | `bw doctor` |

A thread is its id or `project#number`. After `bw checkout` in a repository, later commands there need no thread: they use the one checked out from that repository and branch.

## How to work

1. `bw fetch` opens the named thread. If you don't have a reference, ask or search narrowly with MCP if connected.
2. `bw checkout <thread>`, then edit the printed files with your normal file tools. A new thread's document is a short brief and `## TODOs` (`- [ ]` steps), or milestone sections (`## M1 · <what works>`, each with its TODOs) for long work. A new file in the pages folder becomes one of the thread's pages.
3. Tick a checkbox (`- [x]`) only when that step is really done.
4. `bw push`. If it says **conflict**, someone else changed the same lines: resolve the `<<<<<<<` markers in the file, then `bw push` again. Never delete their text to make the conflict go away.
5. For a review handoff, use `submit_review` over MCP if connected, or `bw review` when using the CLI. A request for review does not approve or complete the thread.

## When bw is missing or fails

`bw doctor` says what is wrong (not logged in, a lean token, the instance unreachable). Tell the person what it said; do not look for another way to write.
