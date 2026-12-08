# Score a welcome

Use this before choosing assets or writing a component. The brief and score can live in the task's existing document or review artifact. There is no separate build registry to keep up to date.

## Brief

```text
Kind (first run / release / welcome back / milestone / splash / scroll story):
Audience and how they arrive (or preview only):
Eligibility, dismissal and replay:
Verified facts shown, with source pointers:
Omitted or gated items:
Memory line: It's the app/update where ...
Ending: primary destination / notes or docs / Skip:
Visual references and existing assets:
Platform and motion tools already in the project:
Open decisions or delegated assumptions:
```

## Motion score

For each beat, say what the viewer should **feel**, then what they **learn**, then choose the device that causes it. The peak gets more contrast, not necessarily more speed or travel distance. Every beat must still read when paused.

| Beat | Feeling and takeaway | Composition and motion | Stop / static state |
|---|---|---|---|
| Opening | What they recognize, or what they're promised | Focal subject, background, first readable line | Stable opening composition |
| Signature moment | What clicks, and why now | One meaningful before/after: what moves, what overlaps, what stays anchored | Fully legible result of the reveal |
| Close | What they can do next | The scene settles into a recognizable destination, action, or label | Complete final composition with a real action |

Choose **time** for a quick first-look reveal. Choose **scroll** for a voluntary story with enough content to need pacing. Never combine a forced wait with a long scroll.

- Time-driven: note rough durations and the hold state.
- Scroll-driven: mark the start, threshold, and end positions, and define what happens in reverse.

Either way, plan the portrait composition and the reduced-motion version before implementing.

Rough timing for a time-driven welcome: opening hold 0.4–0.8 s, signature move 0.6–1.2 s, then a hold until the person acts. A launch splash fits the whole thing in about 1.5 s and hands off to the first real screen without a blank frame.

## Example: a release welcome, one possible direction

An illustration only: a notes-and-tasks app whose release unifies scattered inboxes.

> It's the update where my notes, questions, and reports finally live in one place.

| Beat | Feeling and takeaway | Composition and motion | Stop / static state |
|---|---|---|---|
| Familiar desk | Recognition: I've worked with these | Three recognizable samples on separate planes: a note, a question, a report. Hold the shot before anything moves. | Readable labels live in the DOM, not in the artwork. |
| One home | Delight, then clarity: they come together | The samples converge into three rows of the new panel, keeping their labels and shapes. The silhouette changes once. The real nav icon stays anchored so people can find it again. | The same items sit in the finished panel layout. No real user data. |
| Back to work | Confidence: I know where they are | Everything settles. The primary action is **Open it**; release notes are secondary. | The motion-off version has the same actions; Skip returns to the original route. |

For a **first run**, the same shape becomes: promise (a glimpse of the finished outcome), signature (the one move that produces it), close (the first real action, already set up for them).

Reuse the product's existing icons and textures before making new artwork. On a narrow screen, stack short cards in normal reading order instead of squeezing the desktop planes. Don't imply behaviour the product doesn't have (for example, that private items become shared). Other changes belong in the notes unless they strengthen this story.

## Last pass

- Do the middle frames look deliberate, or only the opening and the ending?
- Is the subject clear even if the viewer skips the motion or never sees it?
- If an asset is late or missing, are the copy and destinations still usable?
- Can the person explain what they saw and find it again after the welcome closes?
