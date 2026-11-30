// How the Inbox orders the bets it shows. Pure: the screen keeps the choice.
import type { BetCard } from './api';

export type BetSort = 'cycle' | 'newest' | 'size' | 'name' | 'project';
export const BET_SORTS: BetSort[] = ['cycle', 'newest', 'size', 'name', 'project'];

/** The cycle under way first, then the next, then older ones still open. */
const whenRank: Record<BetCard['when'], number> = { current: 0, next: 1, past: 2 };
const byName = (a: BetCard, b: BetCard) => a.name.localeCompare(b.name);
const byCycle = (a: BetCard, b: BetCard) => whenRank[a.when] - whenRank[b.when] || a.cycle.number - b.cycle.number;
const betAt = (b: BetCard) => b.pitch.bet_at || b.pitch.updated || '';

/** The bets in the chosen order; ties fall back to the cycle, then the name. */
export function sortBets(list: BetCard[], by: BetSort): BetCard[] {
  const cmp: Record<BetSort, (a: BetCard, b: BetCard) => number> = {
    cycle: (a, b) => byCycle(a, b) || byName(a, b),
    newest: (a, b) => betAt(b).localeCompare(betAt(a)) || byCycle(a, b) || byName(a, b),
    size: (a, b) => (a.pitch.appetite === b.pitch.appetite ? 0 : a.pitch.appetite === 'big' ? -1 : 1) || byCycle(a, b) || byName(a, b),
    name: (a, b) => byName(a, b) || byCycle(a, b),
    project: (a, b) => a.workspace_name.localeCompare(b.workspace_name) || byCycle(a, b) || byName(a, b),
  };
  return [...list].sort(cmp[by] ?? cmp.cycle);
}

export const isBetSort = (v: unknown): v is BetSort => BET_SORTS.includes(v as BetSort);
