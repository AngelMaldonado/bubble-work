# Ephemeral Markdown documents

A temporary `.md` you publish for the person to read now in Bubble (a draft, a proposal, a report) without opening a thread or writing in the wiki. Bubble runs no model: you publish from your harness.

- You already opened it: `artifact_create(kind: "markdown", …)` gave you an `id` and a `url`. Give the person the url.
- Publish with `artifact_append(id, entries=[{type: "document", data: {filename: "proposal.md", markdown: "full text", base: 0}}])`.
- To replace it, first call `artifact_read` and use `document.seq` as `base`. Each publication is a complete, immutable revision. If the base changed, read again and reconcile: never overwrite blindly.
- `artifact_read` returns the current document even if `since` excludes its entry from the history. Only you publish; the person reads in Bubble. Its checkboxes are illustrative, not editable.
- Follow the department's Markdown guide. Do not include secrets: whoever created it and the leads of its note's team can read it.
- It is ephemeral: it expires with the same retention as grills, unless someone pins it. It produces no heat and no commits. It lives in the person's Brain.
- If the result deserves to live, first write it as a standalone document in its thread or bubble, and then use `artifact_handoff` with those destinations. Do not make lasting work depend on a link that will expire.
- An `.md` does not wait for answers: do not start a watcher. To converse with structured questions, open a grill (`kind: "grill"`).
