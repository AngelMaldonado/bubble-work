import { expect, test } from 'bun:test';
import { BUCKET, FADE_OPACITY, heads, regionOf, repeatSize, shown, unsortedOf, unsortedTeam } from '../src/lib/dumpMap';

const notes = [
  { id: 'a', team: 't', labels: { theme: 'th1', fade: 'fresh' as const } },
  { id: 'b', team: 't', labels: { theme: 'th1', signal: 'a', fade: 'fresh' as const } },
  { id: 'c', team: 't', labels: { fade: 'archived' as const } },
  { id: 'd', team: '', labels: { fade: 'faint' as const } },
  { id: 'e', team: 't', labels: { signal: 'gone', theme: 'old', fade: 'fresh' as const } },
];

test('archived notes are drawn only with "Include faded"', () => {
  expect(shown(notes, false).visible.map((n) => n.id)).toEqual(['a', 'b', 'd', 'e']);
  expect(shown(notes, false).hidden).toBe(1);
  expect(shown(notes, true).visible.length).toBe(5);
});

test('a repeat is not a dot of its own while its first item is drawn', () => {
  expect(heads(shown(notes, false).visible).map((n) => n.id)).toEqual(['a', 'd', 'e']);
});

test('each dot falls in its theme, the unsorted region or the bucket', () => {
  const themes = new Set(['th1']);
  expect(regionOf(notes[0], themes)).toBe('th1');
  expect(regionOf(notes[3], themes)).toBe(BUCKET);
  expect(regionOf(notes[4], themes)).toBe(unsortedOf('t'));
});

test('each team has its own unsorted region', () => {
  expect(unsortedOf('a')).not.toBe(unsortedOf('b'));
  expect(unsortedTeam(unsortedOf('a'))).toBe('a');
  expect(unsortedTeam('th1')).toBe('');
});

test('a sphere grows with its repeats, up to twice, and fades with age', () => {
  expect(repeatSize(0)).toBe(1);
  expect(repeatSize(4)).toBeCloseTo(1.7);
  expect(repeatSize(100)).toBe(2);
  expect(FADE_OPACITY.fresh).toBeGreaterThan(FADE_OPACITY.faint);
  expect(FADE_OPACITY.faint).toBeGreaterThan(FADE_OPACITY.archived);
});

test('the pool\'s search reads the text, the Dumper\'s title and the body', async () => {
  const { searchDump } = await import('../src/lib/dumpMap');
  const ns = [
    { id: '1', text: 'Login breaks', body: '' },
    { id: '2', text: 'x', labels: { title: 'Billing export' } },
    { id: '3', text: 'y', body: 'the LOGIN page again' },
  ];
  expect(searchDump(ns, '  ').map((n) => n.id)).toEqual(['1', '2', '3']);
  expect(searchDump(ns, 'login').map((n) => n.id)).toEqual(['1', '3']);
  expect(searchDump(ns, 'billing').map((n) => n.id)).toEqual(['2']);
});
