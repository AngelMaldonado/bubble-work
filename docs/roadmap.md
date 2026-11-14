# Roadmap

What is being built next, in order. Nothing here is shipped until it moves to
the other docs.

## Release flow

- Three recipes: `just dev`, `just test`, `just release`. The pre-commit hook
  runs the fast checks only.
- `just release` opens a pull request from `wip` to `main`, waits for checks to
  go green or red, and the merge publishes the release.
- Checks and releases run on a self-hosted runner.

## English and Spanish

- English becomes the source language of the UI and server messages; Spanish
  becomes a catalogue.
- Agent prompts ship in both languages.

## Feature tiers

- Every optional feature gets a switch per team; experimental ones are
  labelled.
- The MCP tool list follows the team's switches, so a default agent session
  loads the core tools only.

## Flow log and optional review

- Every thread state change is logged, through the same operation for REST and
  MCP. State changes never warm anything; buoyancy is unchanged.
- A thread is marked started on its first evidence.
- Review becomes a state group. It is never mandatory: whoever works a thread
  may ask for one.

## Intervals and flow metrics

- A lead sets an interval length per team (a week, two weeks…). Boundaries,
  the plan and interruptions are computed from the flow log; nobody presses
  anything.
- Metrics per team and interval: cycle time, active item age, review waiting
  time, rework, escaped defects and failed deployments, post-commitment
  interruptions.

## Integrations

- One provider-agnostic contract for facts from outside: commits, changes,
  reviews, merges, deploys. GitHub is the first provider.
- A commit, branch or pull request names a thread as `BW-3`, and its facts
  become evidence on their own.

## Thread templates

- A lead writes named templates per team. They are offered when a thread is
  created, to people and agents; nothing is enforced afterwards.

## Structure

- Split `internal/bubble` by domain and the MCP tools by group.
- Port live checks to Go tests as areas are touched.
- One migration baseline at v2.0.
