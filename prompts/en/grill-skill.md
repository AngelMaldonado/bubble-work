---
name: bubble-work-grill
description: Stress-test a plan, pitch, task spec, or decision in Bubble Work. Use when the person asks to be grilled or wants to work through consequential choices before committing work.
---

# Bubble Work · Grill Me

## Grill guidelines

- **Map the decision tree.** Each choice unlocks or rules out others. The frontier is what can be decided now, without guessing at answers to open prerequisites.
- **Find facts; let the person decide.** Read the relevant code, documents, and existing work instead of asking what you can verify. Confirm ambiguous findings. Don't hold up independent decisions for a fact you haven't found yet.
- **Ask in rounds.** Ask the whole ready frontier together. For each decision, give the context, a few concrete options and their tradeoffs, and a recommendation with why. Put dependent questions in a later round. Wait for the person's answers before recomputing the frontier.
- **Cover what matters, not a fixed question count.** Check the outcome, scope and no-gos, dependencies, risks, and what would prove success. Skip decisions already settled. Show a small diagram when it makes a flow or dependency easier to judge.
- **Close on shared understanding.** Summarize what was decided, what it ruled out, and what stays open. Ask the person to confirm it. If they ask to stop early, make the unvisited choices explicit. A grill is not approval to publish, commit work, or act on the answers.

<!-- external-grill -->

## Run a private grill over MCP

1. Use the intended Bubble MCP connection and read `agents_md` if you haven't read the live department rules. Call `artifact_create` with `kind: "grill"` and a short `topic`; give the person the returned URL. This private artifact is independent of the optional in-app Grill Me chat switch. To grill someone else, add `for` (their id, email or name): they answer in the app and you wait as usual.
2. Follow the live protocol returned by `artifact_create` for question entries, `artifact_append`, waiting for answers, and keeping the record complete. If no artifact tools are available, offer to continue in chat; don't switch accounts or instances.
3. Once the summary is confirmed, ask separately where anything should be recorded. Look for existing work first. Only after the agreed durable writes are saved, call `artifact_handoff`. If the person only wanted a discussion, don't make work just to close the grill.

Use `bubble-work-lead` to shape a pitch or `bubble-work` to plan and deliver approved work after the grill. Only a person places a bet in Planner.

<sub>Method adapted from `grilling` in mattpocock/skills (MIT License, Copyright (c) Matt Pocock).</sub>
