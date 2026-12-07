package report

import (
	"strconv"
	"strings"
)

// draftSchema is the shape the collector's AI answers in (a JSON Schema; the
// collector passes it to the AI CLI, e.g. `claude -p --json-schema`). Kept
// strict: an answer that does not fit is refused, not guessed at.
const draftSchema = `{
  "type": "object", "additionalProperties": false, "required": ["summary", "projects", "items", "questions"],
  "properties": {
    "summary": {"type": "string", "description": "two or three sentences, addressed to the person as you: the day in this scope"},
    "projects": {"type": "array", "maxItems": 20, "description": "one per project the items touch", "items": {
      "type": "object", "additionalProperties": false, "required": ["project", "tldr"],
      "properties": {
        "project": {"type": "string", "description": "the project's slug, as in the lists"},
        "tldr": {"type": "string", "description": "the gist of the day in that project: one or two sentences, addressed to the person as you"}}}},
    "items": {"type": "array", "maxItems": 40, "items": {
      "type": "object", "additionalProperties": false,
      "required": ["id", "title", "kind", "what", "destination", "proposed", "sources", "confidence"],
      "properties": {
        "id": {"type": "string", "description": "i1, i2…"},
        "title": {"type": "string"},
        "kind": {"type": "string", "enum": ["work", "decision", "blocker"]},
        "what": {"type": "string", "description": "what was done, 1-3 sentences"},
        "destination": {"type": "string", "enum": ["thread", "new-thread", "dump"]},
        "thread": {"type": "string", "description": "an open thread's id, from the list; only with destination thread"},
        "new_thread_name": {"type": "string"},
        "new_thread_bubble": {"type": "string", "description": "a bubble's id, from the list"},
        "project": {"type": "string", "description": "a project's slug, for a new thread with no bubble"},
        "proposed": {"type": "object", "additionalProperties": false, "required": ["logbook"], "properties": {
          "logbook": {"type": "string", "description": "one impersonal sentence, past tense, with the commit hash when there is one"},
          "ticks": {"type": "array", "items": {"type": "string"}, "description": "open checkboxes of that thread, quoted exactly"},
          "state": {"type": "string", "enum": ["", "started", "review", "completed"]},
          "evidence": {"type": "array", "items": {"type": "string"}}}},
        "sources": {"type": "array", "items": {"type": "string", "enum": ["git", "transcript", "shell", "local-copy"]}},
        "confidence": {"type": "string", "enum": ["high", "medium", "low"]}}}},
    "questions": {"type": "array", "maxItems": 5, "items": {
      "type": "object", "additionalProperties": false, "required": ["id", "text", "choices", "recommendation", "required"],
      "properties": {
        "id": {"type": "string", "description": "q1, q2…"},
        "text": {"type": "string"},
        "why": {"type": "string"},
        "choices": {"type": "array", "minItems": 2, "maxItems": 4, "items": {
          "type": "object", "additionalProperties": false, "required": ["id", "label", "patch"],
          "properties": {
            "id": {"type": "string", "description": "a, b…"},
            "label": {"type": "string"},
            "effect": {"type": "string", "description": "what it does to the Report, in words"},
            "patch": {"type": "array", "description": "exactly what this answer changes; empty keeps the items as drafted", "items": {
              "type": "object", "additionalProperties": false, "required": ["item"],
              "properties": {
                "item": {"type": "string", "description": "an item's id"},
                "include": {"type": "boolean", "description": "false leaves the item out"},
                "thread": {"type": "string", "description": "send the item to this open thread instead"},
                "logbook": {"type": "string"},
                "ticks": {"type": "array", "items": {"type": "string"}},
                "state": {"type": "string", "enum": ["", "started", "review", "completed"]}}}}}}},
        "recommendation": {"type": "string", "description": "the id of the safest true choice: it is applied if nobody answers"},
        "required": {"type": "boolean", "description": "true when publishing the recommendation unasked could put something false under the person's name"},
        "depends_on": {"type": "array", "items": {"type": "string"}}}}}}
}`

func itoa(n int) string { return strconv.Itoa(n) }

func splitLines(s string) []string { return strings.Split(strings.TrimSuffix(s, "\n"), "\n") }
