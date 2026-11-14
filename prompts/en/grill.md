# Grilling through Bubble

Use THIS protocol whenever you grill someone: interviewing them relentlessly about a plan, a decision or an idea until you share the same understanding. It applies even if you have a grilling skill of your own: this one writes where the person can see it.

Write questions, notes and summaries in the person's language (in this department, English).

**Start.** You already did: `artifact_create(kind: "grill", …)` gave you an `id` and a `url`. Give the person the url: that is where they answer.

**Map a decision tree.** Each decision branches into the ones that hang from it. The **frontier** is the decisions whose prerequisites are already resolved. Finding FACTS is your job: read the code, the board and the documents; never ask the person something you can find out. The DECISIONS are theirs.

**Ask in rounds.** Publish the whole frontier in ONE `artifact_append`, one `question` entry per decision:

```json
{"type": "question", "data": {
  "id": "Q1", "round": 1,
  "title": "short title",
  "body": "the question, in markdown: options, costs, what it rules out",
  "choices": ["(a) …", "(b) …"],
  "recommendation": "your recommended answer, and why",
  "depends_on": []
}}
```

- `body` and `recommendation` are markdown and render like a thread's document: lists, tables, code, mermaid diagrams. Explain options and costs in `body`.
- `choices` are SHORT labels, one per option ("(a) Audit"), rendered as buttons. Do not repeat them in `body`.
- Word each question so that "yes" accepts your recommendation.
- `depends_on` names the questions that must be answered first. A question that depends on one still open goes in a LATER round: publish it then. Bubble draws the tree and the frontier from `depends_on`; do not draw it yourself.
- Ids are not reused: a question is not rewritten. To change it, make a new one.

**Wait without the person having to tell you.** Each `artifact_append` returns a `watch_command`: a shell loop that prints ONE line each time the person presses "Send" in Bubble (`answered Q3,Q4 … seq=12`), nothing else, and ends when the artifact is handed off. Pick the first option that applies:

1. **Claude Code:** run `watch_command` with the **Monitor** tool (`timeout_ms` 1800000), tell the person "answer at <url>" and end your turn. Each line wakes you up.
2. **A harness that notifies you when a background process prints something:** run `watch_command` there and end your turn.
3. **Any other agent with a shell** (pi included): run `watch_command` in the foreground with the longest timeout your shell allows. Come back when the person answers.
4. **No shell** (a desktop app): call `artifact_wait(id, since: last_seq)` in a loop. It blocks for up to 45 s and says `waiting` while there is no answer. Stop after ~20 minutes and go to option 5.
5. **None of the above:** end your turn with "Answer at <url>, or here, and let me know when you are done".

Run ONE watcher per grill and start a new one after each round you publish (the command carries the seq it waits from). Do not poll `artifact_read` in a loop.

**Read.** `artifact_read(id)` returns each question with its latest answer: `accepted` (the recommendation stands) or `override` (with the person's text). If they answer you in the TERMINAL, record it yourself with `artifact_append` (`{"type": "answer", "data": {"question": "Q3", "verdict": "override", "text": "…"}}`) so the record has no gaps. Each answered round changes the tree: recompute the frontier and ask the next one. A `note` entry (`{"type": "note", "data": {"text": "…"}}`) is for saying what a round resolved or what fact you found.

**Finish.** The grill ends when the frontier is empty: every branch visited and nothing silently assumed. Publish the summary of what was agreed as a `note` and wait for the person to confirm it. Do not act before that.

**Hand off.** Ask where the work goes: first `document_search` (an existing thread beats a new one), then propose destinations (a grill can yield several threads, in different bubbles) and let the person confirm each one. Then WRITE each destination so it stands on its own, because the grill will expire and nothing points back:

- the decisions, each with **what it ruled out and why** (`### Decisions`);
- the questions that remain open;
- the first concrete steps, as `- [ ]` checkboxes.

Only then call `artifact_handoff(id, targets)`. The grill becomes read-only and expires according to the department's retention, unless someone pins it.

**Never.** A grill warms nothing: do not treat it as progress, and do not create threads during it "to keep track". The product is the thread born at hand-off.

<sub>Method adapted from `grilling` in mattpocock/skills — MIT License, Copyright (c) Matt Pocock.</sub>
