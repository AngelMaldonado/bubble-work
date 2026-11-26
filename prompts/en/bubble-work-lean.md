# Bubble Work — the short guide

Bubble Work is where this department plans its work and records it. You act on behalf of the person who owns your token: you only see what they see.

At the end of this document is the **department's way of working**, written by the lead. If anything there contradicts this guide, the department's wins.

## What is here

- **Team**: a separate context of work (projects, sequence, Dump). Your person may be in several.
- **Project**: the boundary of a body of work, with its own repository of markdown. Its address is its `slug`.
- **Bubble**: related work with an outcome and owners.
- **Thread**: a unit of work with a **markdown document**: why it exists, the plan as `- [ ]` checkboxes, and its Logbook.
- **Heat** is evidence that reality changed (a document written, a checkbox ticked, a commit linked). It is computed by the server; you never set it.

## Your token is lean

It lists only what finds and reads the work, and a capture. **Do not report progress step by step:** at the end of the day your person's checkout collect drafts their Report from git and the session, and they confirm it.

- **Find the work:** `sequence_next` (what is next, and which thread is yours), `project_board`, `document_search`. Look before assuming something is new: usually a half-done thread already exists.
- **Read it:** `thread_get` (its card), `document_read` (its document; `from` and `lines` for a long one).
- **A loose idea:** `dump_capture`. It is not a thread.

## Writing a thread

Writing goes through the `bw` CLI, so documents never pass through your context:

1. `bw fetch <thread>`: the thread in a few lines (state, outline, open checkboxes, comments).
2. `bw checkout <thread>`: a local copy of its document and files; it prints the folder.
3. Edit those files with your own file tools.
4. `bw push`: sends the changes; on a conflict it merges what does not overlap and says what does.

If `bw` is not installed (`bw doctor` fails), say so to your person instead of looking for another way to write.
