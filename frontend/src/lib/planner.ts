// The planner's reading of the board, apart from its drawing: which bubbles and
// threads pass the filters, in which order the cards go, and how much hangs
// from each bubble and objective. Pure: the rows and the filters are parameters.
import type { BubbleRecord, ThreadHeat } from './api';
import type { PlannerFilters } from './filters.svelte';

/** The bubbles that pass the filters. The band arrives with the heat and may
 *  take an instant longer than the row: while a bubble's is unknown, the band
 *  hides nothing (a board that flickers to empty on load is worse than one
 *  that filters half a second late). */
export function filterBubbles(bubbles: BubbleRecord[], f: PlannerFilters, bands: Record<string, string>): BubbleRecord[] {
  const q = f.q.trim().toLowerCase();
  return bubbles.filter(
    (b) =>
      (!q || b.name.toLowerCase().includes(q)) &&
      (!f.project || b.workspace === f.project) &&
      (!f.owner || (b.owners ?? []).includes(f.owner)) &&
      (!f.objective || (f.objective === 'none' ? !b.objective : b.objective === f.objective)) &&
      (!f.band || !bands[b.id] || bands[b.id] === f.band),
  );
}

/** The threads that pass the SAME filters, read on a thread: its project is
 *  its own, its owner is whoever it is assigned to, and its objective is its
 *  bubble's — a thread has no objective of its own, on purpose. */
export function filterThreads(threads: ThreadHeat[], bubbles: BubbleRecord[], f: PlannerFilters): ThreadHeat[] {
  const q = f.q.trim().toLowerCase();
  const objOf = (id?: string) => (id ? (bubbles.find((b) => b.id === id)?.objective ?? '') : '');
  return threads.filter(
    (t) =>
      (!q || t.name.toLowerCase().includes(q)) &&
      (!f.project || t.workspace === f.project) &&
      (!f.owner || (t.assignees ?? []).includes(f.owner)) &&
      (!f.objective || (f.objective === 'none' ? !objOf(t.bubble) : objOf(t.bubble) === f.objective)) &&
      (!f.band || t.heat.lifecycle === f.band),
  );
}

/** Bubbles in the order their priority derives (`prios`, by id), and by name
 *  on a tie, so two equals do not swap places between reloads. */
export function sortBubbles(rows: BubbleRecord[], prios: Record<string, string>): BubbleRecord[] {
  return [...rows].sort((a, b) => {
    const pa = prios[a.id] || 'P9';
    const pb = prios[b.id] || 'P9';
    if (pa !== pb) return pa < pb ? -1 : 1;
    return a.name.localeCompare(b.name);
  });
}

/** Threads by the priority the lead gave, then the sequence step, then the
 *  name: the two things that exist to say what goes first, and a tiebreak so
 *  two equals do not swap between reloads. */
export function sortTasks(rows: ThreadHeat[]): ThreadHeat[] {
  return [...rows].sort((a, b) => {
    const pa = a.priority || 'P9';
    const pb = b.priority || 'P9';
    if (pa !== pb) return pa < pb ? -1 : 1;
    const sa = a.sequence || Number.MAX_SAFE_INTEGER;
    const sb = b.sequence || Number.MAX_SAFE_INTEGER;
    if (sa !== sb) return sa - sb;
    return a.name.localeCompare(b.name);
  });
}

/** How many threads each bubble has, by bubble id. */
export function piecesOf(threads: { bubble?: string }[]): Record<string, number> {
  const n: Record<string, number> = {};
  for (const t of threads) if (t.bubble) n[t.bubble] = (n[t.bubble] ?? 0) + 1;
  return n;
}

/** What share of the bubbles (0–100, rounded) hang from an objective. Counted
 *  over BUBBLES, which is what an objective groups. */
export function objectiveShare(bubbles: { objective?: string }[], objective: string): number {
  return bubbles.length ? Math.round((bubbles.filter((b) => b.objective === objective).length / bubbles.length) * 100) : 0;
}

/** The objectives without the one numbered `n`, numbered again from 1: the
 *  number IS the priority order, so a gap in it would be a claim nobody made. */
export function dropNumbered<T extends { n: number }>(items: T[], n: number): T[] {
  return items.filter((o) => o.n !== n).map((o, i) => ({ ...o, n: i + 1 }));
}
