# Private grill protocol

Share the artifact URL. Find the facts you can verify and ask the person to decide only questions whose prerequisites are settled. Use the person's language.

If you opened it with `for`, another person answers it: it is in their Brain and they answer in the app. Ask, wait and read as below; only they answer, so do not record answers for them.

**Ask.** Send the ready questions in one `artifact_append`, with one `question` entry per decision:

```json
{"type":"question","data":{"id":"Q1","round":1,"title":"Decision","body":"Context and tradeoffs in Markdown","choices":["Option A","Option B"],"recommendation":"Option A, because…","depends_on":[]}}
```

Use unique ids, short choice labels, and a recommendation with its reason. `depends_on` names the earlier questions that unlocked this one. Do not edit a prior question; append a new one instead.

**Wait.** Use one returned `watch_command` per round. In Claude Code use Monitor and end your turn; in other shells, use a notifying background tool or wait in the foreground. With no shell, use `artifact_wait(id, since: last_seq)` while it returns `waiting`, for at most about 20 minutes. If you cannot wait, ask the person to answer at the URL or in chat and tell you when ready. Do not poll `artifact_read`.

**Read.** After notification, use `artifact_read` for the latest answers: `accepted` uses the recommendation; `override` supplies the person's answer. If they answer in chat, record it with `artifact_append`, for example `{"type":"answer","data":{"question":"Q1","verdict":"override","text":"…"}}`. Ask the next ready round.

**Confirm and hand off.** Record the agreed decisions, tradeoffs and open questions in a `note` and ask the person to confirm. Ask separately whether and where to save them. Reuse existing threads where possible and save agreed work before calling `artifact_handoff(id, targets)`. A discussion need not create work. The handoff makes the artifact read-only; the durable destinations must stand on their own after it expires.
