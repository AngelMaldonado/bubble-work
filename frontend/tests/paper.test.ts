import { expect, test } from 'bun:test';
import { PAPERS, dayOf, gistOf, paperOf } from '../src/lib/paper';

test('the same day gives the same paper and tilt', () => {
  expect(paperOf('2026-11-26', 'u1')).toEqual(paperOf('2026-11-26', 'u1'));
});

test('over a couple of months every paper shows up', () => {
  const seen = new Set<string>();
  const d = new Date(2026, 0, 1);
  for (let i = 0; i < 60; i++) {
    seen.add(paperOf(dayOf(d), 'u1').paper);
    d.setDate(d.getDate() + 1);
  }
  expect([...seen].sort()).toEqual([...PAPERS].sort());
});

test('it is never flat, and never crooked', () => {
  const d = new Date(2026, 0, 1);
  for (let i = 0; i < 100; i++) {
    const { tilt } = paperOf(dayOf(d), 'x');
    expect(Math.abs(tilt)).toBeGreaterThanOrEqual(0.8);
    expect(Math.abs(tilt)).toBeLessThanOrEqual(2.4);
    d.setDate(d.getDate() + 1);
  }
});

test('a day is the local calendar day', () => {
  expect(dayOf(new Date(2026, 10, 6, 23, 59))).toBe('2026-11-06');
});

test('a preview is the text without its Markdown', () => {
  expect(gistOf('## This week\n\n- **Alice** closed [#12](/w/a/t/12)\n- `code` moved')).toBe('This week Alice closed #12 code moved');
  expect(gistOf('x'.repeat(300), 20)).toHaveLength(20);
});
