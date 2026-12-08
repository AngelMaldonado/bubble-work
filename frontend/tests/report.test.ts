import { expect, test } from 'bun:test';
import { byProject, effectiveItems, minutesLeft } from '../src/lib/report';
import type { ReportItem, ReportQuestion } from '../src/lib/api';

const item = (id: string, ticks: string[] = []): ReportItem => ({
  id, title: id, kind: 'work', what: '', destination: 'thread', thread: 't1', proposed: { logbook: 'did ' + id, ticks },
});
const questions: ReportQuestion[] = [
  { id: 'q1', text: 'variants too?', required: true, recommendation: 'b', choices: [
    { id: 'a', label: 'yes', patch: [{ item: 'i1', ticks: ['sheet', 'variants'] }] },
    { id: 'b', label: 'no', patch: [] }] },
  { id: 'q2', text: 'keep?', required: false, recommendation: 'b', choices: [
    { id: 'a', label: 'keep', patch: [] },
    { id: 'b', label: 'drop', patch: [{ item: 'i2', include: false }] }] },
];

test('unanswered questions take their recommendation, and say so', () => {
  const out = effectiveItems({ items: [item('i1', ['sheet']), item('i2')], questions, answers: {} });
  expect(out[0].proposed.ticks).toEqual(['sheet']);
  expect(out[1].excluded).toBe(true);
  expect(out[1].byRecommendation).toBe(true);
});

test('an answer replaces what its choice names, and leaves the draft alone', () => {
  const items = [item('i1', ['sheet']), item('i2')];
  const out = effectiveItems({ items, questions, answers: { q1: 'a', q2: 'a' } });
  expect(out[0].proposed.ticks).toEqual(['sheet', 'variants']);
  expect(out[1].excluded).toBe(false);
  expect(items[0].proposed.ticks).toEqual(['sheet']);
});

test('minutes left', () => {
  expect(minutesLeft('2026-11-26 19:00:00.000Z', Date.parse('2026-11-26T18:30:00Z'))).toBe(30);
  expect(minutesLeft('2026-11-26 18:00:00.000Z', Date.parse('2026-11-26T18:30:00Z'))).toBe(0);
  expect(minutesLeft('')).toBeNull();
});

test('an answer in their own words keeps the draft and notes the words', () => {
  const out = effectiveItems({ items: [item('i1', ['sheet']), item('i2')], questions, answers: { q2: 'b' }, own_answers: { q1: 'half done' } });
  expect(out[0].proposed.ticks).toEqual(['sheet']);
  expect(out[0].proposed.logbook).toBe('did i1 (note: half done)');
  expect(out[0].byRecommendation).toBe(false);
  expect(out[1].excluded).toBe(true);
});

test('items group by project under its TL;DR, the rest last', () => {
  const r = {
    projects: [{ slug: 'core', name: 'Core', tldr: 'You built it.' }, { slug: 'web', name: 'Web' }],
    homes: { t1: 'core', t2: 'web', b1: 'web', hidden: 'secret' },
  };
  const items: ReportItem[] = [
    { ...item('i1'), thread: 't2' },
    { ...item('i2'), destination: 'dump' },
    item('i3'),
    { ...item('i4'), destination: 'new-thread', thread: undefined, new_thread_bubble: 'b1' },
    { ...item('i5'), destination: 'new-thread', thread: undefined, project: 'core' },
    { ...item('i6'), thread: 'hidden' },
  ];
  const g = byProject(items, r);
  expect(g.map((x) => [x.slug, x.items.map((i) => i.id)])).toEqual([
    ['web', ['i1', 'i4']], ['core', ['i3', 'i5']], ['', ['i2', 'i6']]]);
  expect(g[1].tldr).toBe('You built it.');
});

test('a scoped Report puts its unmatched items in its project', () => {
  const r = { projects: [{ slug: 'core', name: 'Core' }], homes: {}, scope: 'core' };
  const g = byProject([{ ...item('i1'), destination: 'unmatched', thread: undefined }], r);
  expect(g.map((x) => x.slug)).toEqual(['core']);
});
