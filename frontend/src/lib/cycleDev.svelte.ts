// Development only: the demo bubble's say over the cycle's moments. The frame
// can be forced to a phase, and the Super Cut scene played again, with sample
// bets, as a clean cut or with what was really cut. CycleFrame reads it only
// under `vite dev`; in a build it is inert.
import type { CyclePhase } from './cycle';

const KEY = 'bubble.demo.cycle';

export type SuperCutReplay = 'sample' | 'clean' | 'real';

export const cycleDev = $state({
  /** the phase forced from the demo panel; empty: the real one */
  phase: (() => { try { return (localStorage.getItem(KEY) ?? '') as CyclePhase | ''; } catch { return '' as const; } })(),
  /** bumped to play the Super Cut scene again */
  play: 0,
  /** what the replayed scene lists */
  replay: 'sample' as SuperCutReplay,
});

export function forcePhase(p: CyclePhase | '') {
  cycleDev.phase = p;
  try {
    if (p) localStorage.setItem(KEY, p);
    else localStorage.removeItem(KEY);
  } catch { /* this visit only */ }
}

export function playSuperCut(what: SuperCutReplay) {
  cycleDev.replay = what;
  cycleDev.play++;
}
