// The roadmap's geometry, apart from its drawing: time cut into lanes (a day,
// a week or a quarter each), the tiles laid out in each lane's places, the
// road that snakes through the lanes, and the lens that widens it under the
// cursor. Pure: today and the week's first day are parameters.
import { fromDay } from './repeat';
import { dayInWeek, startOfWeek } from './week';

const DAY = 86_400_000;

export type LaneUnit = 'day' | 'week' | 'quarter';

export const addDays = (d: Date, n: number) => new Date(d.getFullYear(), d.getMonth(), d.getDate() + n);
export const daysBetween = (a: Date, b: Date) => Math.round((b.getTime() - a.getTime()) / DAY);
export const quarterOf = (d: Date) => new Date(d.getFullYear(), Math.floor(d.getMonth() / 3) * 3, 1);

/** How many places a lane has when it is not "Week" (where the tiles decide). */
export const FIXED_SLOTS = { week: 7, quarter: 14 } as const;

/** Time in lanes of `unit`, lane 0 being the one containing `today`; `first`
 *  is the day the week starts on (0 = Sunday). */
export function timeLanes(unit: LaneUnit, today: Date, first: number) {
  const week0 = startOfWeek(today, first);
  const q0 = quarterOf(today);
  /** where lane `i` starts */
  function start(i: number): Date {
    if (unit === 'day') return addDays(today, i);
    if (unit === 'week') return addDays(week0, 7 * i);
    return new Date(q0.getFullYear(), q0.getMonth() + 3 * i, 1);
  }
  /** which lane a day (YYYY-MM-DD) falls in */
  function index(day: string): number {
    const d = fromDay(day);
    if (unit === 'day') return daysBetween(today, d);
    if (unit === 'week') return Math.round(daysBetween(week0, startOfWeek(d, first)) / 7);
    return d.getFullYear() * 4 + Math.floor(d.getMonth() / 3) - (q0.getFullYear() * 4 + Math.floor(q0.getMonth() / 3));
  }
  /** which place of lane `lane` a day falls in (in "Week" the order decides: 0) */
  function slot(day: string, lane: number): number {
    const d = fromDay(day);
    if (unit === 'week') return dayInWeek(d, first);
    if (unit === 'quarter') return Math.min(13, Math.floor(daysBetween(start(lane), d) / 7));
    return 0;
  }
  return { start, index, slot };
}

export type GridTile = { day: string; kind: string; name: string };

/** lane → places → tiles, for the lanes `lo`…`hi`: sorted by day, work before
 *  signs, then by name. In "Week" (`unit` 'day') the tiles fill `daySlots`
 *  places in turn; otherwise each goes to its day's place. */
export function laneGrid<T extends GridTile>(
  tiles: T[], lanes: ReturnType<typeof timeLanes>, unit: LaneUnit, lo: number, hi: number, daySlots: number,
): Map<number, T[][]> {
  const byLane = new Map<number, T[]>();
  for (const t of tiles) {
    const i = lanes.index(t.day);
    if (i < lo || i > hi) continue;
    if (!byLane.has(i)) byLane.set(i, []);
    byLane.get(i)!.push(t);
  }
  const g = new Map<number, T[][]>();
  for (const [i, ts] of byLane) {
    ts.sort((a, b) => a.day.localeCompare(b.day) || Number(a.kind === 'event') - Number(b.kind === 'event') || a.name.localeCompare(b.name));
    const n = unit === 'day' ? Math.min(daySlots, ts.length) : FIXED_SLOTS[unit];
    const slots: T[][] = Array.from({ length: n }, () => []);
    ts.forEach((t, j) => slots[unit === 'day' ? j % n : lanes.slot(t.day, i)].push(t));
    g.set(i, slots);
  }
  return g;
}

/** A lane on screen: its index, its top, its centre line, and which way it runs. */
export type Lane = { i: number; y: number; mid: number; forward: boolean };

/** The lanes `lo`…`hi`, `laneH` tall each, under a 24px margin; even ones run
 *  left to right. */
export function lanesOf(lo: number, hi: number, laneH: number): Lane[] {
  const out: Lane[] = [];
  for (let i = lo; i <= hi; i++) {
    const y = 24 + (i - lo) * laneH;
    out.push({ i, y, mid: y + laneH / 2, forward: ((i % 2) + 2) % 2 === 0 });
  }
  return out;
}

/** The road as an SVG path: along each lane between `left` and `right`, and a
 *  cubic turn to the next one that bulges `curve` px out. */
export function roadPath(lanes: Lane[], left: number, right: number, curve: number): string {
  const parts: string[] = [];
  lanes.forEach((ln, k) => {
    const a = ln.forward ? left : right;
    const b = ln.forward ? right : left;
    parts.push(k === 0 ? `M ${a} ${ln.mid}` : `L ${a} ${ln.mid}`);
    parts.push(`L ${b} ${ln.mid}`);
    const next = lanes[k + 1];
    if (next) {
      const bulge = curve * (ln.forward ? 1 : -1);
      parts.push(`C ${b + bulge} ${ln.mid} ${b + bulge} ${next.mid} ${b} ${next.mid}`);
    }
  });
  return parts.join(' ');
}

/** A point of the road's centre line with its normal; `curve` is the turn it is on. */
export type RoadSample = { x: number; y: number; nx: number; ny: number; curve?: number };

/** The road's centre line sampled (every ~6px along a lane, 28 points per
 *  turn): the same path as `roadPath`, to widen it under the cursor. */
export function roadSamples(lanes: Lane[], left: number, right: number, curve: number): RoadSample[] {
  const out: RoadSample[] = [];
  const STEP = 6;
  lanes.forEach((ln, k) => {
    const a = ln.forward ? left : right;
    const b = ln.forward ? right : left;
    // The normal always comes from the road's direction (−dy, dx), straight
    // or curved: if one pointed opposite to the other, the shape would twist
    // at the joint and leave a gap.
    const ny = b >= a ? 1 : -1;
    const n = Math.max(1, Math.ceil(Math.abs(b - a) / STEP));
    for (let j = 0; j < n; j++) out.push({ x: a + ((b - a) * j) / n, y: ln.mid, nx: 0, ny });
    const next = lanes[k + 1];
    if (!next) { out.push({ x: b, y: ln.mid, nx: 0, ny }); return; }
    // The curve: the same cubic `roadPath` draws.
    const c = b + curve * (ln.forward ? 1 : -1);
    const P = [[b, ln.mid], [c, ln.mid], [c, next.mid], [b, next.mid]];
    const N = 28;
    for (let j = 0; j < N; j++) {
      const t = j / N, m = 1 - t;
      const x = m ** 3 * P[0][0] + 3 * m * m * t * P[1][0] + 3 * m * t * t * P[2][0] + t ** 3 * P[3][0];
      const y = m ** 3 * P[0][1] + 3 * m * m * t * P[1][1] + 3 * m * t * t * P[2][1] + t ** 3 * P[3][1];
      let dx = 3 * m * m * (P[1][0] - P[0][0]) + 6 * m * t * (P[2][0] - P[1][0]) + 3 * t * t * (P[3][0] - P[2][0]);
      let dy = 3 * m * m * (P[1][1] - P[0][1]) + 6 * m * t * (P[2][1] - P[1][1]) + 3 * t * t * (P[3][1] - P[2][1]);
      const len = Math.hypot(dx, dy) || 1;
      dx /= len; dy /= len;
      out.push({ x, y, nx: -dy, ny: dx, curve: k + 1 });
    }
  });
  return out;
}

// ---- the lens ------------------------------------------------------------------
// Where the cursor is, the road widens and what is on it grows, in a gradient:
// at the centre, the most; at the lens's edge, nothing.

/** The lens's falloff: 1 at its centre, 0 from its edge (`u` ≥ 1) out. */
export const fall = (u: number) => (u >= 1 ? 0 : (1 - u * u) ** 2);
/** ∫₀ᵘ fall: how much the lane has opened up to `u` */
export const spread = (u: number) => (u >= 1 ? 8 / 15 : u - (2 * u ** 3) / 3 + u ** 5 / 5);

export type Lens = { x: number; y: number; k: number };
export type LensShape = {
  /** how much the tiles grow under the cursor */
  grow: number;
  /** the lens's radius along the road, and across it (px) */
  along: number; across: number;
  /** the lane's ends, which nothing is pushed past */
  left: number; right: number;
};

/** Where something of a lane (at `x`, `y`, on the lane whose centre is `mid`)
 *  shows with the lens over it, and at what scale. The lane's tiles open like
 *  the Dock —each gap grows as much as the tiles, so they do not overlap—
 *  without leaving the lane. */
export function lensed(x: number, y: number, mid: number, lens: Lens, shape: LensShape) {
  const k = lens.k;
  const v = k < 0.004 ? 0 : fall(Math.abs(mid - lens.y) / shape.across) * k;
  if (v < 0.004) return { x, y, s: 1 };
  const t = x - lens.x;
  const u = Math.abs(t) / shape.along;
  const s = 1 + shape.grow * v * fall(u);
  // It opens sideways, and gives way before reaching the lane's end.
  const push = shape.grow * v * shape.along * spread(u);
  const room = Math.max(0, t >= 0 ? shape.right - 14 - x : x - shape.left - 14);
  const moved = room > 0 ? (push * room) / (room + push) : 0;
  return { x: x + Math.sign(t) * moved, y: mid + (y - mid) * s, s };
}
