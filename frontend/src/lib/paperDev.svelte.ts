// Development only: the demo panel's say over the wrap-up sheet. Which paper
// it is printed on (empty: today's) and a counter that shows it again even
// when read. WrapUpNote reads it only under `vite dev`; in a build it is inert.
import type { Paper } from './paper';

const KEY = 'bubble.demo.paper';

export const paperDev = $state({
  /** the paper forced from the demo panel; empty: today's */
  paper: (() => { try { return (localStorage.getItem(KEY) ?? '') as Paper | ''; } catch { return '' as const; } })(),
  /** bumped to show the sheet again, read or not */
  shown: 0,
});

export function forcePaper(p: Paper | '') {
  paperDev.paper = p;
  try {
    if (p) localStorage.setItem(KEY, p);
    else localStorage.removeItem(KEY);
  } catch { /* this visit only */ }
}

export function showWrapUpAgain() {
  paperDev.shown++;
}
