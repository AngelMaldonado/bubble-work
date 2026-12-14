---
name: bubble-work
description: Plan delivery, delegate threads, edit documents, and hand off approved work for review in Bubble Work. For shaping cycle bets, use bubble-work-lead.
---

# Bubble Work · Operator

## Use the MCP server first

Use the configured Bubble Work MCP connection for the intended instance and person. Read the live rules with `agents_md` if you haven't already.

Don't install, log in, change credentials, or guess the identity. After a write error, check whether it took effect before retrying; never switch connections or credentials to bypass a denial.

## Open and deliver

1. **Open.** Pass a thread link, `project#number`, or id to `work_open` for the state, brief, checklist, and `base`. With no reference, search narrowly with `document_search`, or use `sequence_next` when asked what's next. Only read more of the brief if you need it. On servers without `work_open`, use `thread_get` and a bounded `document_read`.
2. **Start.** When approved work actually begins, use `thread_update` with `state: "started"`. Starting does not change the document hash.
3. **Hand off.** Use `submit_review` to combine the pending checkpoint update and other outstanding main-document edits with the handoff. The update states the outcome, not the implementation; don't reword the brief or its checks. Include the main document's `base`, exact `edits` as `[{"old":"…","new":"…"}]`, and verified delivery `checks` as `[{"index":0,"text":"…"}]`, quoting the original checkbox text. Optional `evidence` is `[{"url":"https://…","title":"…"}]` for actual external work, never a link to the thread itself. Don't save the same edits separately. Review is not approval: leave reviewer checks open. Share the review link from the receipt.

## Targeted edits over MCP

A few exact changes are still targeted even when the files are large or spread across pages.

1. **Read a small range.** If you don't know the line, use `document_search` with a specific phrase and a small `limit` and `around`. Read only the needed lines with `document_read({ thread: "<id>", path: "notes.md", from: 42, lines: 8 })`. Omit `path` for the main document. Take the file's hash from the response header as `base`.
2. **Send only the change.** Use `document_edit({ thread: "<id>", path: "notes.md", base: "<hash>", edits: [{ old: "Check every 30 minutes.", new: "Check every 20 minutes." }], compact: true })`. Quote the exact old text, with just enough context to make it unique. Batch edits to the same file. Use each file's own hash, and reuse the new hash returned by `compact: true` for later edits to that file. Don't replace or reload the whole file to change a few lines.
3. **Verify narrowly and hand off.** If you need to verify the saved text, read just the changed lines. On a stale hash, reread that range and reconcile with the new text before editing again. For edits already saved on other pages, use the main document's `base` with `submit_review` to mark verified checks and request review; don't resend the page edits.

## When to use `bw`

Use MCP for targeted edits regardless of file size or page count. Check out with `bw` for a broad rewrite, repeated editing passes, a local diff, or a merge conflict. Inspect the diff before pushing and use MCP for the final handoff if connected.

If MCP is not configured, an existing authorized `bw` login can handle supported tasks. Verify the instance and person with `bw status`, read live rules with `bw guide`, and use `bw help` for commands. Never use a fallback to bypass a denial.

## Track a request

To track or note something, search the project first, `document_search` and `project_board` in one turn, and continue a thread that already covers it. Otherwise create each thread with its `bubble` and its `document` in one `thread_create`; `bubble_create` first, with its outcome, if no bubble fits. The document is a brief and its TODOs (`## TODOs`), or milestone sections for long work (`## M1 · <what works>`, `Done when:`, its TODOs), as the live rules describe. A breakdown the person already agreed (milestones, tasks) is tracking too, created directly: milestones of one piece of work become sections of its thread; only separate deliverables, people or finish lines become separate threads. Team and bet context are for planning a cycle, not for this.

## Plan delivery

For work still to be planned against the team's cycle or a bet.

- Use `team_context` for the exact team or project. Refresh it when the team, period, or permissions change.
- **Betting on:** use `bet_lookup` for the pitch, appetite, owners, cycle and bubble. Plan within the agreed outcome and no-gos; if it won't fit, surface what to cut. Don't change the bet or reorder the sequence.
- **Betting off:** start from the approved request and `sequence_next`. `now`, `then`, and `mine` describe execution order, not the cycle plan. A proposed plan is not a commitment.
- Draft the smallest useful breakdown: outcome, scope, parallel work and dependencies, agreed owners and acceptance checks. Publish a private Markdown proposal in Bubble when the person wants to review it (`artifact_create`, then follow its returned protocol); use `bubble-work-grill` when the person wants to stress-test decisions. Neither is committed work.
- After approval, update existing threads and create only the missing ones in the agreed bubble. Use `thread_create`. Use named assignees only when authorized and their identities are known; don't expand project membership by guesswork. Record acceptance checks and handoff instructions in each thread. Call `artifact_handoff` only after the durable targets exist, then share their thread links.

## Infrastructure or a decision to grill

Use `inventory_list` only for relevant infrastructure. A vault URL is a pointer, not a credential. For the decision tree, rounds, and private handoff, use `bubble-work-grill`. If it isn't installed, follow the live protocol from `artifact_create` with `kind: "grill"`.
