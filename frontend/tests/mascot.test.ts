import { expect, test } from 'bun:test';
import {
  drawingProjects,
  elapsedSeconds,
  initialPick,
  jobLive,
  JOB_WINDOW_MS,
  mascotFor,
  mascotFromIteration,
  mascotFromRow,
  missingBands,
  newestFirst,
  parseTime,
  pendingJob,
  thumb,
  upsert,
  type MascotIteration,
} from '../src/lib/mascot';

const it = (id: string, created: string, variants: MascotIteration['variants'] = {}): MascotIteration => ({
  id, prompt: '', created, base: `/b/${id}.png`, variants,
});
const full = { hot: '/h.png', dormant: '/d.png', rip: '/r.png', closed: '/c.png' };

test('a set needs its four variants', () => {
  expect(mascotFromRow({ id: 'a', base: 'b.png', hot: 'h.png', dormant: 'd.png', rip: 'r.png' })).toBeUndefined();
  expect(mascotFromRow(undefined)).toBeUndefined();
  const set = mascotFromRow({ id: 'a', base: 'b.png', hot: 'h.png', dormant: 'd.png', rip: 'r.png', closed: 'c.png' });
  expect(set?.hot).toBe('/api/files/project_avatars/a/h.png');
  expect(set?.base).toBe('/api/files/project_avatars/a/b.png');
  expect(mascotFromIteration(it('x', '1', { hot: '/h.png' }))).toBeUndefined();
  expect(mascotFromIteration(it('x', '1', full))?.closed).toBe('/c.png');
});

test('the picture for a band, with fallbacks', () => {
  const set = mascotFromIteration(it('x', '1', full))!;
  expect(mascotFor(set, 'rip')).toBe('/r.png');
  expect(mascotFor(set, undefined)).toBe('/d.png');
  expect(mascotFor({ ...set, hot: '' }, 'hot')).toBe('/b/x.png');
  expect(mascotFor(undefined, 'hot')).toBe('');
  expect(thumb('/r.png', '64x64')).toBe('/r.png?thumb=64x64');
  expect(thumb('', '64x64')).toBe('');
});

test('iterations: newest first, and which shows first', () => {
  const list = [it('a', '2026-01-01 10:00:00'), it('c', '2026-01-03 10:00:00'), it('b', '2026-01-03 10:00:00')];
  expect(newestFirst(list).map((x) => x.id)).toEqual(['c', 'b', 'a']);
  expect(initialPick(list, 'a')).toBe('a');
  expect(initialPick(list, 'gone')).toBe('c');
  expect(initialPick([], '')).toBe('');
  expect(upsert(list, it('d', '2026-01-04 10:00:00')).map((x) => x.id)).toEqual(['d', 'c', 'b', 'a']);
  expect(upsert(list, { ...it('a', '2026-01-01 10:00:00'), variants: full })).toHaveLength(3);
});

test('what is still to draw', () => {
  expect(missingBands(it('a', '1', { hot: '/h.png', rip: '/r.png' }))).toEqual(['dormant', 'closed']);
  expect(missingBands(it('a', '1', full))).toEqual([]);
  expect(missingBands(undefined)).toEqual([]);
});

test('a drawing job: live for five minutes, then stale', () => {
  const at = '2026-12-07 10:00:00.000Z';
  const t0 = Date.parse('2026-12-07T10:00:00Z');
  expect(parseTime(at)).toBe(t0);
  expect(parseTime('2026-12-07T10:00:00Z')).toBe(t0);
  expect(Number.isNaN(parseTime(''))).toBe(true);
  expect(jobLive('draw', at, t0 + 60_000)).toBe(true);
  expect(jobLive('variants', at, t0 + JOB_WINDOW_MS - 1)).toBe(true);
  expect(jobLive('draw', at, t0 + JOB_WINDOW_MS)).toBe(false);
  expect(jobLive('', at, t0)).toBe(false);
  expect(jobLive('draw', '', t0)).toBe(false);
  expect(elapsedSeconds(at, t0 + 42_400)).toBe(42);
  expect(elapsedSeconds(at, t0 - 3_000)).toBe(0);
  expect(elapsedSeconds(undefined, t0)).toBe(0);
});

test('which iteration and which projects are drawing', () => {
  expect(pendingJob([it('a', '1'), { ...it('b', '2'), job: 'variants' }])?.id).toBe('b');
  expect(pendingJob([it('a', '1'), { ...it('b', '2'), job: '' }])).toBeUndefined();
  const t0 = Date.parse('2026-12-07T10:00:00Z');
  const rows = [
    { id: '1', workspace: 'w1', job: 'draw', job_started: '2026-12-07 09:59:00.000Z' },
    { id: '2', workspace: 'w2', job: 'variants', job_started: '2026-12-07 09:50:00.000Z' },
    { id: '3', workspace: 'w3', job: '', job_started: '2026-12-07 09:59:30.000Z' },
  ];
  expect([...drawingProjects(rows, t0)]).toEqual(['w1']);
  expect(drawingProjects([], t0).size).toBe(0);
});
