import { expect, test } from 'bun:test';
import { type Body, orbitHomes, pointAt, RELEASE, releaseDue, releaseSteps, REPEL, SPRING, separate, stepBody, twoLength, twoPathD } from '../src/lib/release';

test('the 2 starts on the bowl and ends at the right of the base', () => {
  expect(pointAt(0)).toEqual({ x: 21, y: 38 });
  const end = pointAt(1);
  expect(end.x).toBeCloseTo(82, 5);
  expect(end.y).toBeCloseTo(103, 5);
  expect(twoPathD().startsWith('M 21 38 C')).toBe(true);
});

test('pointAt walks the 2 by length, evenly', () => {
  const n = 40;
  const gap = twoLength() / n;
  for (let i = 1; i <= n; i++) {
    const a = pointAt((i - 1) / n);
    const b = pointAt(i / n);
    const d = Math.hypot(b.x - a.x, b.y - a.y);
    // Never more than the length between them; shorter only across the sharp
    // corner where the diagonal meets the base.
    expect(d).toBeLessThanOrEqual(gap + 1e-6);
    expect(d).toBeGreaterThan(gap * 0.5);
  }
});

test('the bubbles flank the 2 on both sides, never straight above or below it', () => {
  const rx = 300;
  const ry = 220;
  const homes = orbitHomes(9, rx, ry);
  expect(homes).toHaveLength(9);
  for (const [i, h] of homes.entries()) {
    // Near the ellipse, some nearer and some farther.
    const e = Math.hypot(h.x / rx, h.y / ry);
    expect(e).toBeGreaterThan(0.8);
    expect(e).toBeLessThan(1.13);
    // Alternating sides: a throw goes left, then right.
    expect(Math.sign(h.x)).toBe(i % 2 === 0 ? -1 : 1);
    // Off the vertical axis: the 2 stands there, the words below it.
    expect(Math.abs(Math.atan2(h.y / ry, Math.abs(h.x) / rx))).toBeLessThan((72 * Math.PI) / 180);
  }
  // Each side spreads from high to low.
  const ys = homes.map((h) => h.y);
  expect(Math.min(...ys)).toBeLessThan(-ry * 0.5);
  expect(Math.max(...ys)).toBeGreaterThan(ry * 0.5);
  // The two sides do not mirror each other.
  expect(homes[1].y).not.toBeCloseTo(homes[0].y, 0);
  // The same on every play.
  expect(orbitHomes(9, rx, ry)).toEqual(homes);
});

const run = (b: Body, home: { x: number; y: number }, pointer: { x: number; y: number } | null, seconds: number) => {
  for (let t = 0; t < seconds; t += 1 / 60) b = stepBody(b, home, pointer, 1 / 60);
  return b;
};

test('a thrown bubble overshoots once and settles home', () => {
  const home = { x: 200, y: -150 };
  let b: Body = { x: 0, y: 200, vx: 300, vy: -600, r: 30 };
  let farthest = 0;
  for (let t = 0; t < 3; t += 1 / 60) {
    b = stepBody(b, home, null, 1 / 60);
    farthest = Math.min(farthest, b.y);
  }
  expect(farthest).toBeLessThan(home.y); // it went past home
  expect(Math.hypot(b.x - home.x, b.y - home.y)).toBeLessThan(1);
});

test('the pointer pushes a bubble away, and it comes back when it leaves', () => {
  const home = { x: 0, y: 0 };
  const pushed = run({ x: 0, y: 0, vx: 0, vy: 0, r: 30 }, home, { x: -20, y: 0 }, 3);
  expect(pushed.x).toBeGreaterThan(30);
  expect(pushed.x).toBeLessThan(REPEL / SPRING + 1);
  const back = run(pushed, home, null, 3);
  expect(Math.hypot(back.x, back.y)).toBeLessThan(1);
});

test('overlapping bubbles are pushed apart', () => {
  const [a, b] = separate([{ x: 0, y: 0, vx: 0, vy: 0, r: 30 }, { x: 10, y: 0, vx: 0, vy: 0, r: 30 }], 6);
  expect(b.x - a.x).toBeCloseTo(66, 5);
  expect(a.x + b.x).toBeCloseTo(10, 5); // half each
});

test('the tour shows what shipped, then only what is still upcoming', () => {
  const all = releaseSteps({ fury: true, watcher: true, dumper: true, devices: true });
  expect(all.map((s) => s.key)).toEqual(['teams', 'brain', 'cycles', 'reports', 'agents', 'bubblebar', 'skills', 'watch', 'dumper', 'collector']);
  expect(all.filter((s) => s.chapter === 'coming').map((s) => s.key)).toEqual(['watch', 'dumper', 'collector']);

  const shipped = releaseSteps({ fury: false, watcher: false, dumper: false, devices: false });
  expect(shipped.every((s) => s.chapter === 'new')).toBe(true);
  expect(shipped).toHaveLength(7);

  // The Watcher alone still keeps the step that names both.
  expect(releaseSteps({ fury: false, watcher: true, dumper: false, devices: false }).map((s) => s.key)).toContain('watch');
});

test('the welcome is due once, to people already onboarded', () => {
  // Returning, never seen it: due.
  expect(releaseDue({ onboarded_at: '2026-01-02T00:00:00Z' })).toBe(true);
  // Seen this release: not again.
  expect(releaseDue({ onboarded_at: '2026-01-02T00:00:00Z', seen_release: RELEASE })).toBe(false);
  // Seen an older one: due for this one.
  expect(releaseDue({ onboarded_at: '2026-01-02T00:00:00Z', seen_release: '1.6' })).toBe(true);
  // New, not onboarded yet: the onboarding comes first, never both.
  expect(releaseDue({})).toBe(false);
});
