<script lang="ts">
  /**
   * A stack of betting chips, in 3D: one per entry, bottom first, each its
   * colour (a small batch blue, a big one red). The table's pot and seats,
   * the bet buttons and the size picker draw them with this, at the width
   * they need (`w`).
   */
  import type { Appetite } from '../lib/api';

  let { chips, w = '1.6rem' }: { chips: Appetite[]; w?: string } = $props();
</script>

<span class="chips" style:--w={w} aria-hidden="true">{#each chips as kind, i (i)}<i class="chip {kind}"></i>{/each}</span>

<style>
  .chips { display: inline-flex; flex-direction: column-reverse; align-items: center; vertical-align: middle; }
  /* A chip in 3D: a short cylinder seen from above and in front. Its side
     (the edge, shaded at the ends, with the white inserts real chips have)
     and, on top, its face: an inner ring and the inserts round the rim.
     Stacked, each chip sits on the face of the one below, so only the edges
     of the lower ones show; a stack is told by its height. Every size comes
     from the width (--w). */
  .chip {
    --f: calc(var(--w, 1.6rem) * 0.36); --e: calc(var(--w, 1.6rem) * 0.15);
    position: relative; display: block; flex: none; width: var(--w, 1.6rem); height: calc(var(--f) + var(--e));
    border-radius: 50% / calc(var(--f) / 2);
    background:
      linear-gradient(90deg, rgb(0 0 0 / 0.38), transparent 24%, transparent 76%, rgb(0 0 0 / 0.38)),
      repeating-linear-gradient(90deg, var(--c) 0 15%, #f4f1ea 15% 21%);
  }
  .chip::before {
    content: ''; position: absolute; inset: 0 0 auto; height: var(--f); border-radius: 50%;
    background:
      radial-gradient(ellipse closest-side, color-mix(in oklab, var(--c) 88%, white) 0 48%, rgb(255 255 255 / 0.85) 50% 55%, var(--c) 57% 72%, transparent 74%),
      repeating-conic-gradient(var(--c) 0 22.5deg, #f4f1ea 22.5deg 33.75deg);
    box-shadow: inset 0 0 0 1px rgb(0 0 0 / 0.2), inset 0 1px 0 rgb(255 255 255 / 0.3);
  }
  /* On the one below: its face hidden, its edge showing. A little off-centre,
     as a real stack is; the bottom one casts the shadow. */
  .chip:not(:first-child) { margin-bottom: calc(-1 * var(--f)); }
  .chip:first-child { box-shadow: 0 2px 3px -1px rgb(0 0 0 / 0.55); }
  .chip:nth-child(2n) { translate: 0.05rem 0; }
  .chip:nth-child(3n) { translate: -0.06rem 0; }

  .chip.small { --c: var(--chip-small, #2f7de1); }
  .chip.big { --c: var(--chip-big, #d9485f); }
</style>
