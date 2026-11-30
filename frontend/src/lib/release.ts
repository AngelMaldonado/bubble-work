// The 2.0 welcome (ReleaseWelcome): the geometry of its big "2", the bubbles
// floating around it and the steps of its tour. Pure, so it is tested without
// a browser.
//
// The "2" is ONE path, used twice: the stroke that draws itself, and the line
// the pen-tip bubble rides (`pointAt`), so the tip is always at the ink's end.

/** The "2"'s drawing box, in its own units: 100 wide, 120 tall. */
export const TWO_W = 100;
export const TWO_H = 120;

export type Pt = { x: number; y: number };
type Seg = { kind: 'C'; p: [Pt, Pt, Pt, Pt] } | { kind: 'L'; p: [Pt, Pt] };

// The bowl rises from the left, turns over the top, falls into the neck, runs
// down the diagonal and out along the base. The neck's last tangent and the
// diagonal agree closely enough for a round join to hide the corner.
const SEGS: Seg[] = [
  { kind: 'C', p: [{ x: 21, y: 38 }, { x: 21, y: 18 }, { x: 36, y: 9 }, { x: 51, y: 9 }] },
  { kind: 'C', p: [{ x: 51, y: 9 }, { x: 68, y: 9 }, { x: 80, y: 20 }, { x: 80, y: 36 }] },
  { kind: 'C', p: [{ x: 80, y: 36 }, { x: 80, y: 52 }, { x: 67, y: 62 }, { x: 53, y: 74 }] },
  { kind: 'L', p: [{ x: 53, y: 74 }, { x: 22, y: 103 }] },
  { kind: 'L', p: [{ x: 22, y: 103 }, { x: 82, y: 103 }] },
];

function at(s: Seg, t: number): Pt {
  if (s.kind === 'L') {
    const [a, b] = s.p;
    return { x: a.x + (b.x - a.x) * t, y: a.y + (b.y - a.y) * t };
  }
  const [a, b, c, d] = s.p;
  const u = 1 - t;
  const w = [u * u * u, 3 * u * u * t, 3 * u * t * t, t * t * t];
  return { x: w[0] * a.x + w[1] * b.x + w[2] * c.x + w[3] * d.x, y: w[0] * a.y + w[1] * b.y + w[2] * c.y + w[3] * d.y };
}

/** The path for an SVG `d`, in the drawing box's units. */
export function twoPathD(): string {
  const f = (p: Pt) => `${p.x} ${p.y}`;
  let d = `M ${f(SEGS[0].p[0])}`;
  for (const s of SEGS) d += s.kind === 'C' ? ` C ${f(s.p[1])}, ${f(s.p[2])}, ${f(s.p[3])}` : ` L ${f(s.p[1])}`;
  return d;
}

// The path walked in small steps, with the distance covered at each: enough to
// place points by length, so bubbles sit evenly whatever a curve's speed.
const STEPS = 240;
const walk: { p: Pt; len: number }[] = (() => {
  const out = [{ p: at(SEGS[0], 0), len: 0 }];
  for (const s of SEGS) {
    for (let i = 1; i <= STEPS; i++) {
      const p = at(s, i / STEPS);
      const prev = out[out.length - 1];
      out.push({ p, len: prev.len + Math.hypot(p.x - prev.p.x, p.y - prev.p.y) });
    }
  }
  return out;
})();

/** The "2"'s length, in the drawing box's units. */
export const twoLength = (): number => walk[walk.length - 1].len;

/** The point a fraction `f` (0 to 1) of the way along the "2", by length. */
export function pointAt(f: number): Pt {
  const target = Math.max(0, Math.min(1, f)) * twoLength();
  let lo = 0;
  let hi = walk.length - 1;
  while (hi - lo > 1) {
    const mid = (lo + hi) >> 1;
    if (walk[mid].len < target) lo = mid;
    else hi = mid;
  }
  const a = walk[lo];
  const b = walk[hi];
  const k = b.len === a.len ? 0 : (target - a.len) / (b.len - a.len);
  return { x: a.p.x + (b.p.x - a.p.x) * k, y: a.p.y + (b.p.y - a.p.y) * k };
}

// A fixed scatter, not Math.random: a welcome that lays itself out differently
// on every play cannot be reviewed frame by frame.
const hash = (i: number) => {
  const v = Math.sin(i * 12.9898 + 78.233) * 43758.5453;
  return v - Math.floor(v);
};

// ---- the bubbles around the "2" ---------------------------------------------
// Offsets in px from the centre of the field the "2" stands in, y down.

export type Vec = { x: number; y: number };

/** How far above or below the horizontal a bubble may sit, on either side:
 *  straight above and below the "2" stay clear (the words are below). */
const ARC = (66 * Math.PI) / 180;

/** Where `n` bubbles rest, on the two sides of an ellipse of radii `rx`, `ry`:
 *  even ones on the left, odd ones on the right, so a throw alternates sides.
 *  Each side runs from top to bottom; the right is offset by half a slot, and
 *  each bubble sits nearer or farther (a fixed unevenness), so the two sides
 *  never mirror and they read as floating, not as a clock. */
export function orbitHomes(n: number, rx: number, ry: number): Vec[] {
  const left = Math.ceil(n / 2);
  const right = Math.floor(n / 2);
  return Array.from({ length: n }, (_, i) => {
    const onLeft = i % 2 === 0;
    const m = onLeft ? left : right;
    const k = Math.floor(i / 2);
    const slot = (2 * ARC) / Math.max(1, m);
    const phi = -ARC + slot * (k + (onLeft ? 0.35 : 0.65)) + (hash(i + 7) - 0.5) * slot * 0.25;
    const r = 0.82 + hash(i + 31) * 0.3;
    return { x: (onLeft ? -1 : 1) * Math.cos(phi) * rx * r, y: Math.sin(phi) * ry * r };
  });
}

/** A floating bubble: where it is, how fast it goes, how big it is. */
export type Body = { x: number; y: number; vx: number; vy: number; r: number };

// A spring home, under-damped so a thrown bubble overshoots once and settles
// (ζ ≈ 0.6); the pointer pushes up to about REPEL / SPRING px away.
export const SPRING = 60;
export const DAMP = 9;
export const REPEL = 6600;
export const REPEL_REACH = 130;

/** One step of `dt` seconds: pulled home, pushed by the pointer if near. */
export function stepBody(b: Body, home: Vec, pointer: Vec | null, dt: number): Body {
  let ax = (home.x - b.x) * SPRING - b.vx * DAMP;
  let ay = (home.y - b.y) * SPRING - b.vy * DAMP;
  if (pointer) {
    const dx = b.x - pointer.x;
    const dy = b.y - pointer.y;
    const d = Math.hypot(dx, dy) || 0.001;
    const reach = REPEL_REACH + b.r;
    if (d < reach) {
      const f = REPEL * (1 - d / reach);
      ax += (dx / d) * f;
      ay += (dy / d) * f;
    }
  }
  // Semi-implicit Euler: the velocity first, then the position with it.
  const vx = b.vx + ax * dt;
  const vy = b.vy + ay * dt;
  return { ...b, vx, vy, x: b.x + vx * dt, y: b.y + vy * dt };
}

/** Bubbles do not overlap: each overlapping pair is pushed apart, half each. */
export function separate(bs: Body[], gap = 6): Body[] {
  const out = bs.map((b) => ({ ...b }));
  for (let i = 0; i < out.length; i++) {
    for (let j = i + 1; j < out.length; j++) {
      const a = out[i];
      const b = out[j];
      const dx = b.x - a.x;
      const dy = b.y - a.y;
      const d = Math.hypot(dx, dy) || 0.001;
      const overlap = a.r + b.r + gap - d;
      if (overlap > 0) {
        const nx = (dx / d) * (overlap / 2);
        const ny = (dy / d) * (overlap / 2);
        a.x -= nx;
        a.y -= ny;
        b.x += nx;
        b.y += ny;
      }
    }
  }
  return out;
}

// ---- the tour --------------------------------------------------------------

export type Chapter = 'new' | 'coming';
export type StepKey = 'teams' | 'brain' | 'cycles' | 'reports' | 'agents' | 'bubblebar' | 'skills' | 'watch' | 'dumper' | 'collector';

/** What is still locked as "Coming soon" in Settings. */
export type Upcoming = { fury: boolean; watcher: boolean; dumper: boolean; devices: boolean };

/** The tour: what shipped, then what is still coming. A feature that stops
 *  being upcoming leaves the second chapter by itself; it is not promoted to
 *  the first, whose copy is written for what 2.0 shipped. */
export function releaseSteps(up: Upcoming): { key: StepKey; chapter: Chapter }[] {
  const coming: StepKey[] = [
    ...(up.fury || up.watcher ? (['watch'] as const) : []),
    ...(up.dumper ? (['dumper'] as const) : []),
    ...(up.devices ? (['collector'] as const) : []),
  ];
  return [
    ...(['teams', 'brain', 'cycles', 'reports', 'agents', 'bubblebar', 'skills'] as const).map((key) => ({ key, chapter: 'new' as const })),
    ...coming.map((key) => ({ key, chapter: 'coming' as const })),
  ];
}

// ---- who sees it ----------------------------------------------------------

/** The release this welcome is about. A person who has seen it carries it in
 *  `prefs.seen_release`; the next release's welcome changes this. */
export const RELEASE = '2.0';

/** Shown once, to people who were already here: onboarded, and not yet seen
 *  this release. Someone new gets the onboarding instead, and finishing it
 *  marks the release as seen (lib/onboarding), so they never get "what's new"
 *  about things they never knew. */
export function releaseDue(prefs: { onboarded_at?: string; seen_release?: string }, release = RELEASE): boolean {
  return !!prefs.onboarded_at && prefs.seen_release !== release;
}
