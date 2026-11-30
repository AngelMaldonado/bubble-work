// The roadmap's geometry: time in lanes, tiles in each lane's places, the
// road through the lanes and the lens over it.
import { expect, test } from 'bun:test';
import { addDays, daysBetween, fall, laneGrid, lanesOf, lensed, quarterOf, roadPath, roadSamples, spread, timeLanes } from '../src/lib/roadmap';
import { isoDay } from '../src/lib/repeat';

// A Wednesday; the week starts on Monday (1).
const today = new Date(2026, 10, 25);

test('date helpers work on local days', () => {
  expect(isoDay(addDays(today, 7))).toBe('2026-12-02');
  expect(daysBetween(today, new Date(2026, 11, 25))).toBe(30);
  expect(isoDay(quarterOf(today))).toBe('2026-10-01');
});

test('"Week" view: a lane per day', () => {
  const l = timeLanes('day', today, 1);
  expect(isoDay(l.start(0))).toBe('2026-11-25');
  expect(l.index('2026-11-27')).toBe(2);
  expect(l.index('2026-11-24')).toBe(-1);
  expect(l.slot('2026-11-27', 2)).toBe(0);
});

test('"Month" view: a lane per week, a place per weekday', () => {
  const l = timeLanes('week', today, 1);
  expect(isoDay(l.start(0))).toBe('2026-11-23');
  expect(isoDay(l.start(1))).toBe('2026-11-30');
  expect(l.index('2026-11-29')).toBe(0);
  expect(l.index('2026-11-30')).toBe(1);
  expect(l.slot('2026-11-23', 0)).toBe(0);
  expect(l.slot('2026-11-29', 0)).toBe(6);
  // A week starting on Sunday moves the lanes.
  expect(timeLanes('week', today, 0).index('2026-11-29')).toBe(1);
});

test('"Year" view: a lane per quarter, a place per week of it', () => {
  const l = timeLanes('quarter', today, 1);
  expect(isoDay(l.start(0))).toBe('2026-10-01');
  expect(isoDay(l.start(1))).toBe('2027-01-01');
  expect(l.index('2027-02-10')).toBe(1);
  expect(l.index('2026-03-01')).toBe(-3);
  expect(l.slot('2026-10-01', 0)).toBe(0);
  expect(l.slot('2026-12-31', 0)).toBe(13);
});

test('tiles fall in their lane and place, work before signs', () => {
  const tiles = [
    { day: '2026-11-25', kind: 'event', name: 'b' },
    { day: '2026-11-25', kind: 'thread', name: 'z' },
    { day: '2026-11-29', kind: 'bubble', name: 'a' },
    { day: '2027-06-01', kind: 'bubble', name: 'far' },
  ];
  const g = laneGrid(tiles, timeLanes('week', today, 1), 'week', -2, 4, 3);
  expect([...g.keys()]).toEqual([0]);
  const slots = g.get(0)!;
  expect(slots.length).toBe(7);
  expect(slots[2].map((t) => t.name)).toEqual(['z', 'b']);
  expect(slots[6].map((t) => t.name)).toEqual(['a']);
  // In "Week" the tiles fill the places in turn.
  const d = laneGrid(tiles.slice(0, 2), timeLanes('day', today, 1), 'day', 0, 0, 5);
  expect(d.get(0)!.map((s) => s.map((t) => t.name))).toEqual([['z'], ['b']]);
});

test('lanes alternate direction, and the road turns between them', () => {
  const ls = lanesOf(-1, 1, 100);
  expect(ls.map((l) => [l.i, l.y, l.mid, l.forward])).toEqual([[-1, 24, 74, false], [0, 124, 174, true], [1, 224, 274, false]]);
  expect(roadPath(ls.slice(0, 2), 10, 90, 20)).toBe('M 90 74 L 10 74 C -10 74 -10 174 10 174 L 10 174 L 90 174');
  const s = roadSamples(ls.slice(1, 2), 0, 60, 20);
  expect(s[0]).toEqual({ x: 0, y: 174, nx: 0, ny: 1 });
  expect(s[s.length - 1]).toEqual({ x: 60, y: 174, nx: 0, ny: 1 });
  expect(s.length).toBe(11);
  // A turn is sampled with its normals, and tagged.
  const turn = roadSamples(ls.slice(0, 2), 0, 60, 20).filter((p) => p.curve);
  expect(turn.length).toBe(28);
  for (const p of turn) expect(Math.hypot(p.nx, p.ny)).toBeCloseTo(1);
});

test('the lens: strongest at its centre, nothing past its edge, never past the lane', () => {
  expect(fall(0)).toBe(1);
  expect(fall(1)).toBe(0);
  expect(spread(1)).toBeCloseTo(8 / 15);
  expect(spread(0.999)).toBeCloseTo(8 / 15, 2);
  const shape = { grow: 0.45, along: 200, across: 70, left: 0, right: 1000 };
  expect(lensed(300, 50, 50, { x: 0, y: 0, k: 0 }, shape)).toEqual({ x: 300, y: 50, s: 1 });
  const at = lensed(500, 50, 50, { x: 500, y: 50, k: 1 }, shape);
  expect(at.s).toBeCloseTo(1.45);
  expect(at.x).toBe(500);
  const beside = lensed(560, 60, 50, { x: 500, y: 50, k: 1 }, shape);
  expect(beside.x).toBeGreaterThan(560);
  expect(beside.y).toBeGreaterThan(60);
  expect(lensed(990, 50, 50, { x: 900, y: 50, k: 1 }, shape).x).toBe(990);
  expect(lensed(950, 50, 50, { x: 900, y: 50, k: 1 }, shape).x).toBeLessThanOrEqual(986);
});
