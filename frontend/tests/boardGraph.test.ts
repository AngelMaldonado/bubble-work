// From the real board to the Blobs view: which blob (tag) each point lands in
// and which edges are drawn.
import { expect, test } from 'bun:test';
import { boardGraph, bubbleGroup, visibleNodes } from '../src/lib/boardGraph';
import { projectLinks } from '../src/lib/graph';
import type { Board } from '../src/lib/api';

const heat = (lifecycle: 'hot' | 'dormant' | 'rip' | 'closed') => ({ lifecycle, score: 0.5, reason: '', code: '' });
const board: Board = {
  workspace: '', at: '', tuning: {},
  workspaces: [
    { id: 'wa', slug: 'a', name: 'Alfa', team: 'ta' },
    { id: 'wb', slug: 'b', name: 'Beta', team: 'tb' },
  ],
  bubbles: [
    { id: 'b1', workspace: 'wa', name: 'Facturación', heat: heat('hot'), closed: false, priority: 'P1' },
    { id: 'b2', workspace: 'wa', name: 'Respaldo', heat: heat('dormant'), closed: false },
    { id: 'b3', workspace: 'wb', name: 'Red', heat: heat('rip'), closed: false },
    { id: 'b4', workspace: 'wa', name: 'Vieja', heat: heat('closed'), closed: true },
  ] as Board['bubbles'],
  threads: [
    { id: 't1', seq: 1, workspace: 'wa', name: 'Reglas', bubble: 'b1', heat: heat('dormant'), pulse: false, priority: 'P3', tags: ['pagos', 'clientes'] },
    { id: 't2', seq: 2, workspace: 'wa', name: 'Cobro', bubble: 'b1', heat: heat('hot'), pulse: false, tags: ['pagos'] },
    { id: 't3', seq: 3, workspace: 'wa', name: 'Suelto', heat: heat('hot'), pulse: false },
    { id: 't4', seq: 1, workspace: 'wb', name: 'Switch', bubble: 'b3', heat: heat('rip'), pulse: false, tags: ['infra'] },
    { id: 't5', seq: 4, workspace: 'wa', name: 'Copia', bubble: 'b2', heat: heat('hot'), pulse: false, tags: ['infra'] },
  ] as Board['threads'],
  links: [
    { from: 't1', to: 't2', kind: 'dependency' },
    { from: 't2', to: 't5', kind: 'related' },
    { from: 't1', to: 't5', kind: 'dependency' },
    { from: 't3', to: 't4', kind: 'related' },
  ],
};
const g = boardGraph(board, (w) => w === 'wa' ? 'Alfa' : 'Beta');

test('each thread goes to the blob of its first tag; without tags, to Sin tags', () => {
  expect(Object.fromEntries(g.threads.map((t) => [t.id, t.group]))).toEqual({ t1: 'pagos', t2: 'pagos', t3: '', t4: 'infra', t5: 'infra' });
});

test('each bubble goes to the first most common tag of its threads; with no tagged threads, to Sin tags', () => {
  expect(Object.fromEntries(g.bubbles.map((b) => [b.id, b.group]))).toEqual({ b1: 'pagos', b2: 'infra', b3: 'infra', b4: '' });
  expect(bubbleGroup(['b', 'a', 'b', ''])).toBe('b');
  expect(bubbleGroup(['b', 'a'])).toBe('a');
  expect(bubbleGroup(['', ''])).toBe('');
});

test('the same tag in two teams is the same blob', () => {
  const infra = g.threads.filter((t) => t.group === 'infra');
  expect(new Set(infra.map((t) => t.team))).toEqual(new Set(['ta', 'tb']));
});

test('threads keep their own heat and priority, not their bubble\'s', () => {
  const t1 = g.threads.find((t) => t.id === 't1')!;
  expect([t1.life, t1.priority, t1.bubbleName]).toEqual(['dormant', 'P3', 'Facturación']);
});

test('blobs go from most to least populated, with Sin tags last', () => {
  expect(g.groups.map((c) => c.id)).toEqual(['infra', 'pagos', '']);
});

test('without a fury evaluator, everything is calm', () => {
  expect(new Set([...g.bubbles, ...g.threads].map((n) => n.level))).toEqual(new Set(['calm']));
});

test('closed ones show only when asked for', () => {
  expect(visibleNodes(g, 'bubbles', false).map((n) => n.id)).not.toContain('b4');
  expect(visibleNodes(g, 'bubbles', true).map((n) => n.id)).toContain('b4');
});

test('in Bubbles, relations are projected from the threads and counted; never across teams', () => {
  const links = projectLinks('bubbles', visibleNodes(g, 'bubbles', false), g.threads, g.relations);
  expect(links).toEqual([
    { source: 'b1', target: 'b2', kind: 'related', count: 1 },
    { source: 'b1', target: 'b2', kind: 'dependency', count: 1 },
  ]);
  // t1→t2 stays inside b1 (not an edge); t3 has no bubble; t3–t4 crosses teams.
});

test('in Threads, only between visible endpoints', () => {
  const visible = visibleNodes(g, 'threads', false).filter((n) => n.id !== 't5');
  const links = projectLinks('threads', visible, g.threads, g.relations);
  expect(links).toEqual([{ source: 't1', target: 't2', kind: 'dependency', count: 1 }]);
});
