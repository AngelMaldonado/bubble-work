/**
 * How much width there is, as reactive state.
 *
 * A `matchMedia` and not a `resize`: the browser already knows when the
 * threshold is crossed and says so once, whereas listening to `resize` is
 * recomputing on every pixel of a drag to answer a question that has only two
 * answers.
 *
 * There is one threshold, on purpose. "Narrow" here means one concrete thing —
 * a navigation column and a panel do not fit at once — not a scale of sizes.
 * When a second one is needed it will be because there is a second decision to
 * make, and then it will have its own name.
 */

/** Below this, the navigation column and the content do not fit together. */
const NARROW = '(max-width: 720px)';

function media(query: string) {
  // Without `window` — during a test, or if this were rendered on a server —
  // the answer is "not narrow": the case the app already knows how to draw,
  // and failing here would leave the screen blank over a media query.
  const mq = typeof window === 'undefined' ? null : window.matchMedia(query);
  let on = $state(mq?.matches ?? false);
  mq?.addEventListener('change', (e) => (on = e.matches));
  return {
    get on() {
      return on;
    },
  };
}

export const narrow = media(NARROW);

/** Where the HUD is a row across the bottom that scrolls sideways (app.css,
 *  `.hud-row`): a phone, and a touch screen up to a tablet's width, whose
 *  finger-sized buttons do not fit a desktop's floating corner. Keep in step
 *  with that media query. */
export const HUD_ROW = '(max-width: 720px), (pointer: coarse) and (max-width: 1366px)';
export const hudRow = media(HUD_ROW);

/** A finger rather than a mouse: no hover, no right click to count on. */
export const touch = media('(pointer: coarse)');

/**
 * Where a screen's filter button goes on a phone: the slot each HUD carries
 * (`hudSlot.attach`). A canvas's filters (PopButton) move there, so on a phone
 * every filter is behind one HUD item instead of over the canvas.
 */
class HudSlot {
  el = $state<HTMLElement | null>(null);
  attach = (el: HTMLElement) => {
    this.el = el;
    return () => { if (this.el === el) this.el = null; };
  };
}
export const hudSlot = new HudSlot();
