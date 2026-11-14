# Roadmap

What is being built next, in order. Nothing here is shipped until it moves to
the other docs.

## English and Spanish

- English becomes the source language of the UI and server messages; Spanish
  becomes a catalogue.
- Agent prompts ship in both languages.

## Feature tiers

- Every optional feature gets a switch per team; experimental ones are
  labelled.
- The MCP tool list follows the team's switches, so a default agent session
  loads the core tools only.

## Thread templates

- A lead writes named templates per team. They are offered when a thread is
  created, to people and agents; nothing is enforced afterwards.

## Structure

- Split `internal/bubble` by domain and the MCP tools by group.
- Port live checks to Go tests as areas are touched.
- One migration baseline at v2.0.
