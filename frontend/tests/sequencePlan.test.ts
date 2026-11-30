import { expect, test } from 'bun:test';
import { connectSequence, insertStep, sequenceChanges, sequenceLayers, rankChanges } from '../src/lib/sequencePlan';
const row = (id: string, sequence = 0, done = false) => ({ id, sequence, done });

test('the first node starts step 1', () => {
  expect(sequenceChanges([row('a')], [['a']])).toEqual([{ id: 'a', sequence: 10 }]);
});
test('A → B → C makes three steps', () => {
  const rows = connectSequence(connectSequence([['a']], 'a', 'b'), 'b', 'c');
  expect(rows).toEqual([['a'], ['b'], ['c']]);
  expect(sequenceChanges([row('a', 10)], rows)).toEqual([
    { id: 'b', sequence: 20 }, { id: 'c', sequence: 30 },
  ]);
});
test('two links from A make a parallel step', () => {
  expect(connectSequence([['a'], ['b']], 'a', 'c')).toEqual([['a'], ['b', 'c']]);
});
test('relinking an earlier node moves its step, it does not create a cycle', () => {
  expect(connectSequence([['a'], ['b'], ['c']], 'c', 'a')).toEqual([['b'], ['c'], ['a']]);
});
test('does not allow linking a node to itself, nor mutate the original', () => {
  const rows = [['a'], ['b', 'c']];
  expect(connectSequence(rows, 'b', 'b')).toEqual(rows);
  connectSequence(rows, 'a', 'c');
  expect(rows).toEqual([['a'], ['b', 'c']]);
});
test('a new source joins at the end', () => {
  expect(connectSequence([['a']], 'b', 'c')).toEqual([['a'], ['b'], ['c']]);
});
test('a loose task linked to one in the line goes right before it, without moving it', () => {
  expect(connectSequence([['a'], ['b']], 'x', 'a')).toEqual([['x'], ['a'], ['b']]);
  expect(connectSequence([['a'], ['b', 'c'], ['d']], 'x', 'c')).toEqual([['a'], ['x'], ['b', 'c'], ['d']]);
});
test('inserting into a gap creates a step between two', () => {
  expect(insertStep([['a'], ['b']], 'x', 1)).toEqual([['a'], ['x'], ['b']]);
  expect(insertStep([['a'], ['b']], 'x', 0)).toEqual([['x'], ['a'], ['b']]);
  expect(insertStep([['a'], ['b']], 'x', 2)).toEqual([['a'], ['b'], ['x']]);
});
test('inserting something already present takes it out of its step, and the empty step disappears', () => {
  expect(insertStep([['a'], ['b'], ['c']], 'c', 1)).toEqual([['a'], ['c'], ['b']]);
  expect(insertStep([['a'], ['b', 'c'], ['d']], 'c', 2)).toEqual([['a'], ['b'], ['c'], ['d']]);
  const rows = [['a'], ['b']];
  insertStep(rows, 'a', 2);
  expect(rows).toEqual([['a'], ['b']]);
});
test('removing a node compacts gaps without changing finished steps', () => {
  expect(sequenceChanges([row('a', 10), row('b', 20), row('c', 30), row('d', 40, true)], [['a'], [], ['c']]))
    .toEqual([{ id: 'c', sequence: 20 }, { id: 'b', sequence: 0 }]);
});
test('Now is the first open step; unlinked nodes stay out', () => {
  expect(sequenceLayers([row('b', 40), row('a', 10, true), row('c', 40), row('d')]))
    .toEqual([[row('b', 40), row('c', 40)]]);
});
test('emits no writes when the order does not change', () => {
  expect(sequenceChanges([row('a', 10), row('b', 20)], [['a'], ['b']])).toEqual([]);
});

test('a parallel step comes in the lead\'s order: the ranked first, then the rest as they came', () => {
  const rows = [
    { id: 'a', sequence: 10, done: false },
    { id: 'b', sequence: 10, done: false, rank: 2 },
    { id: 'c', sequence: 10, done: false, rank: 1 },
    { id: 'd', sequence: 20, done: false },
  ];
  expect(sequenceLayers(rows).map((l) => l.map((t) => t.id))).toEqual([['c', 'b', 'a'], ['d']]);
  expect(rows.map((t) => t.id)).toEqual(['a', 'b', 'c', 'd']); // not mutated
});

test('moving one to a place numbers the whole step, and writes only what changes', () => {
  const step = [{ id: 'a' }, { id: 'b' }, { id: 'c' }];
  // c first: the step becomes c, a, b.
  expect(rankChanges(step, 'c', 1)).toEqual([
    { id: 'c', rank: 1 },
    { id: 'a', rank: 2 },
    { id: 'b', rank: 3 },
  ]);
  // Already ranked c, a, b: moving b to 2 changes only a and b.
  const ranked = [{ id: 'a', rank: 2 }, { id: 'b', rank: 3 }, { id: 'c', rank: 1 }];
  expect(rankChanges(ranked, 'b', 2)).toEqual([{ id: 'b', rank: 2 }, { id: 'a', rank: 3 }]);
  // A place past the end is the end.
  expect(rankChanges(ranked, 'c', 9).map((c) => c.id)).toEqual(['a', 'b', 'c']);
});
