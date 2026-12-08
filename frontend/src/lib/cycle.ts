// Where a team is in its cycle, now: the same arithmetic as the server's
// `flow.Cycles` (internal/flow), for the HUD's badge. Pure: `now` is a
// parameter, as in the server.

const DAY = 86_400_000;
const WEEK = 7 * DAY;

export type CycleNow = {
  kind: 'cycle' | 'cooldown';
  /** the cycle's number (a cooldown carries its cycle's) */
  number: number;
  /** the current week of the period, from 1 */
  week: number;
  /** the period's length in weeks */
  weeks: number;
  /** how much of the period has gone, 0–1 */
  progress: number;
  /** whole days until the period ends, at least 1 while it lasts */
  daysLeft: number;
  start: Date;
  end: Date;
};

/** `start` is the cycle's anchor (YYYY-MM-DD or a full date, UTC). Null
 *  before the first cycle, or without a cycle. */
export function cycleNow(start: string | undefined, weeks: number | undefined, cooldown: number | undefined, now = new Date()): CycleNow | null {
  if (!start || !weeks || weeks < 1) return null;
  const anchor = Date.parse(/^\d{4}-\d{2}-\d{2}$/.test(start) ? `${start}T00:00:00Z` : start.replace(' ', 'T'));
  if (Number.isNaN(anchor) || now.getTime() < anchor) return null;
  const cool = Math.max(0, cooldown ?? 0);
  const build = weeks * WEEK;
  const period = build + cool * WEEK;
  const k = Math.floor((now.getTime() - anchor) / period);
  const cycleStart = anchor + k * period;
  const inCooldown = now.getTime() >= cycleStart + build && cool > 0;
  const s = inCooldown ? cycleStart + build : cycleStart;
  const len = inCooldown ? cool : weeks;
  const e = s + len * WEEK;
  const gone = now.getTime() - s;
  return {
    kind: inCooldown ? 'cooldown' : 'cycle',
    number: k + 1,
    week: Math.min(len, Math.floor(gone / WEEK) + 1),
    weeks: len,
    progress: Math.min(1, Math.max(0, gone / (e - s))),
    daysLeft: Math.max(1, Math.ceil((e - now.getTime()) / DAY)),
    start: new Date(s),
    end: new Date(e),
  };
}

/** What the screen's frame shows (CycleFrame): a cycle's last `endingDays`
 *  are "ending", a cooldown is "cooldown", the rest of a cycle "building". */
export type CyclePhase = 'building' | 'ending' | 'cooldown';

export function cyclePhase(c: CycleNow | null, endingDays = 3, now = new Date()): CyclePhase | null {
  if (!c) return null;
  if (c.kind === 'cooldown') return 'cooldown';
  return c.end.getTime() - now.getTime() <= Math.max(1, endingDays) * DAY ? 'ending' : 'building';
}

/** The cycle whose end the Super Cut scene shows: in a cooldown, the cycle it
 *  follows (Super Cut closed that cycle's bets still open). Null otherwise. */
export function endedCycle(c: CycleNow | null): number | null {
  return c?.kind === 'cooldown' ? c.number : null;
}

export type TallyCard = { key: 'bets' | 'bubbles' | 'threads' | 'grills'; done: number; open: number; total: number; share: number };

/** The Super Cut scene's stats, one card per kind in a fixed order: done,
 *  open, their total and the share done (0 with nothing to count). */
export function tallyCards(stats: Record<TallyCard['key'], { done: number; open: number }> | undefined): TallyCard[] {
  if (!stats) return [];
  return (['bets', 'bubbles', 'threads', 'grills'] as const).map((key) => {
    const done = Math.max(0, stats[key]?.done ?? 0);
    const open = Math.max(0, stats[key]?.open ?? 0);
    const total = done + open;
    return { key, done, open, total, share: total ? done / total : 0 };
  });
}
