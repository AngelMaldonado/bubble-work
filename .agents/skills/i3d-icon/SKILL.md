---
name: i3d-icon
description: Make a new 3D icon for Bubble Work's UI in the app's pattern (soft inflated 3D renders in frontend/public/i3d, in clay, color and tint variants), generated with Codex CLI's image tool and verified by script. Use whenever the app needs a new icon, a set or series of icons (numbers, states, views), or a redo of one, including when someone asks for "an asset like our 3D ones", "a 3D icon", "generate icons with codex" or a new HUD/menu/float button image.
---

# 3D icons in the app's pattern

The app draws its icons from `frontend/public/i3d/<name>-<variant>.png`
through `<Icon of="name" />` (`frontend/src/lib/icons.ts`). Every icon is:

| Rule | Value |
|---|---|
| Look | soft, inflated, rounded 3D (balloon or soft clay toy), matte with gentle highlights, slight three-quarter view, one object, no ground shadow |
| File | 128×128 RGBA PNG, fully transparent background |
| Framing | trimmed, centred, the object fills ~86% by its longer side |
| `-clay` | everything in light white-grey clay: at rest |
| `-color` | everything in the brand gradient, aqua-green to blue: on hover |
| `-tint` | the object's natural colours: always lit (floating buttons, menus, bands) |

`scripts/verify.py` checks all of this except the look, which a person or
agent judges on the contact sheet.

## Workflow

Scripts are in this skill's `scripts/`. Work in a scratch directory outside
the repo (`$TMPDIR/i3d/...`): Codex writes freely there.

1. **Name it.** Lowercase, hyphenated, a thing rather than a place
   (`graph3d`, `cooldown-2`). Check it is free:
   `ls frontend/public/i3d | grep '^<name>-'`.
2. **Write a spec** (markdown): one bullet per icon, naming its three files
   and saying what each shows. Describe the object once and the tint's colours
   explicitly; clay and color follow from the style. Example:

   ```markdown
   - `layers-clay`, `layers-color`, `layers-tint`: three soft rounded slabs
     stacked with a little gap, the top one slightly smaller. Tint: coral,
     sunny yellow and blue slabs, like numbers-tint.png.
   ```

   For a series, say it is one family and generate one member first.
3. **Pilot one icon**, then the rest:

   ```bash
   scripts/generate.sh spec-pilot.md "$TMPDIR/i3d/pilot"
   ```

   It copies the anchor references (calendar ×3, numbers-tint, bubble-tint),
   runs Codex, and ends with `verify.py`. Then look:

   ```bash
   python3 -I scripts/sheet.py "$TMPDIR/i3d/sheet.png" "$TMPDIR/i3d/pilot/icons" --with calendar,numbers
   ```

   and read the PNG. Judge: same finish as its neighbours? the three variants
   one object? readable at 24 px? Adjust the spec and rerun until it is right.
4. **The rest**, with the pilot as an extra reference so the set stays one
   family. Independent batches can run in parallel (separate out dirs):

   ```bash
   scripts/generate.sh spec-rest.md "$TMPDIR/i3d/rest" "$TMPDIR/i3d/pilot/icons/"*-tint.png
   ```

   Then the contact sheet again, with every new icon.
5. **Install**:

   ```bash
   scripts/install.sh "$TMPDIR/i3d/pilot/icons"
   scripts/install.sh "$TMPDIR/i3d/rest/icons"
   ```

   It verifies again, refuses to overwrite an existing icon unless given
   `replace`, copies into `frontend/public/i3d`, and lists names missing from
   `ICONS` in `frontend/src/lib/icons.ts`.
6. **Register and use**: add the names to `ICONS` (with a comment saying what
   they are for), an emoji alias in `byEmoji` only if data carries that emoji,
   and draw it with `<Icon of="name" tint />` (or no variant for clay at rest,
   colour on hover). Run `just test`.

## What verify.py says

`ok`, `warn` or `FAIL` per file, and a total; exit 1 on any failure (and on
warnings unless `--loose`). Failures: wrong size or mode, a background left
behind (opaque border), off centre, too small or too big, a coloured clay, a
grey color. Warnings: a variant missing, a near-colourless tint, a very thin
object. The existing set passes with four known warnings (the silver `link`
and `paperclip`, the thin `question`, `scroll` without a tint); a new icon
should have none.

## Codex CLI notes (0.167)

- `codex exec -s workspace-write`, not `--full-auto` (gone).
- `--` before the prompt: `-i` takes several files and would swallow it.
- `< /dev/null`: with stdin open (any background run), `codex exec` waits for
  more input forever, printing "Reading additional input from stdin...".
- The image tool needs `image_generation` on (`codex features list`).
- About a minute per image; a batch of 12 takes several minutes.
- Wide shapes (2, 3, 4, 5) fitted by width look a little smaller than tall
  ones (1, 7) at the same 86%; that is accepted.
