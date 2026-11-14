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
