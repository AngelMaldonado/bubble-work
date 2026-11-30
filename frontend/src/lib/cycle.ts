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
