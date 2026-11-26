// The planner's reading of the board: filters, the cards' order, and what
// hangs from each bubble and objective.
import { expect, test } from 'bun:test';
import type { BubbleRecord, ThreadHeat } from '../src/lib/api';
import { dropNumbered, filterBubbles, filterThreads, objectiveShare, piecesOf, sortBubbles, sortTasks } from '../src/lib/planner';

const none = { q: '', project: '', owner: '', objective: '', band: '' };
const bubble = (id: string, extra: Partial<BubbleRecord> = {}) => ({ id, workspace: 'w1', name: id, ...extra }) as BubbleRecord;
const thread = (id: string, extra: Partial<ThreadHeat> = {}) =>
  ({ id, workspace: 'w1', name: id, heat: { lifecycle: 'hot' }, ...extra }) as unknown as ThreadHeat;

test('bubbles: by name, project, owner, objective (or none) and band', () => {
  const bs = [
    bubble('Alpha', { owners: ['ana'], objective: 'o1' }),
    bubble('Beta', { workspace: 'w2' }),
    bubble('Gamma', { objective: 'o2' }),
  ];
  const ids = (f: Partial<typeof none>, bands: Record<string, string> = {}) => filterBubbles(bs, { ...none, ...f }, bands).map((b) => b.id);
  expect(ids({})).toEqual(['Alpha', 'Beta', 'Gamma']);
  expect(ids({ q: ' alp ' })).toEqual(['Alpha']);
  expect(ids({ project: 'w2' })).toEqual(['Beta']);
  expect(ids({ owner: 'ana' })).toEqual(['Alpha']);
  expect(ids({ objective: 'none' })).toEqual(['Beta']);
  expect(ids({ objective: 'o2' })).toEqual(['Gamma']);
  // An unknown band hides nothing yet.
  expect(ids({ band: 'hot' }, { Alpha: 'hot', Beta: 'rip' })).toEqual(['Alpha', 'Gamma']);
});

test('threads: the same filters, the objective read from their bubble', () => {
  const bs = [bubble('b1', { objective: 'o1' }), bubble('b2')];
  const ts = [
    thread('one', { bubble: 'b1', assignees: ['ana'] }),
    thread('two', { bubble: 'b2', heat: { lifecycle: 'rip' } as never }),
    thread('three'),
  ];
  const ids = (f: Partial<typeof none>) => filterThreads(ts, bs, { ...none, ...f }).map((t) => t.id);
  expect(ids({ objective: 'o1' })).toEqual(['one']);
  expect(ids({ objective: 'none' })).toEqual(['two', 'three']);
  expect(ids({ owner: 'ana' })).toEqual(['one']);
  expect(ids({ band: 'rip' })).toEqual(['two']);
});

test('cards by priority, then step, then name; none last', () => {
  const bs = [bubble('b'), bubble('a'), bubble('c')];
  expect(sortBubbles(bs, { c: 'P1' }).map((b) => b.id)).toEqual(['c', 'a', 'b']);
  const ts = [
    thread('z', { priority: 'P2', sequence: 20 }),
    thread('y', { priority: 'P2', sequence: 10 }),
    thread('x', { priority: 'P2' }),
    thread('w'),
    thread('v', { priority: 'P1' }),
  ];
  expect(sortTasks(ts).map((t) => t.id)).toEqual(['v', 'y', 'z', 'x', 'w']);
  expect(ts[0].id).toBe('z'); // not mutated
});

test('pieces per bubble, an objective\'s share, and renumbering', () => {
  expect(piecesOf([{ bubble: 'a' }, { bubble: 'a' }, {}, { bubble: 'b' }])).toEqual({ a: 2, b: 1 });
  expect(objectiveShare([{ objective: 'o' }, {}, { objective: 'o' }], 'o')).toBe(67);
  expect(objectiveShare([], 'o')).toBe(0);
  expect(dropNumbered([{ n: 1, k: 'a' }, { n: 2, k: 'b' }, { n: 3, k: 'c' }], 2)).toEqual([{ n: 1, k: 'a' }, { n: 2, k: 'c' }]);
});
