import { expect, test } from 'bun:test';
import { graphLayout, groupFontSize, NODE_SPACING, type GraphGroup, type GraphNode } from '../src/lib/graph';

const node = (id: string, group: string, kind: GraphNode['kind'] = 'bubbles'): GraphNode => ({
  id, name: id, team: 't', project: 'p', group, life: 'hot', level: 'calm', priority: '', kind,
});

// Twelve blobs of 1 to 12 points and «Sin tags» with 15: what the seed
// exposed, when two fixed columns made the large groups overlap.
const blobs: GraphGroup[] = [
  ...Array.from({ length: 12 }, (_, i) => ({ id: `c${i}`, name: i % 2 ? `tag número ${i} · largo/de/verdad` : `tag ${i}` })),
  { id: '', name: 'Sin tags' },
];
const nodes = [
  ...blobs.slice(0, 12).flatMap((c, i) => Array.from({ length: i + 1 }, (_, j) => node(`${c.id}-${j}`, c.id))),
  ...Array.from({ length: 15 }, (_, j) => node(`none-${j}`, '')),
];

test('constellations do not touch, even with very different sizes', () => {
  const { groups } = graphLayout(nodes, blobs);
  const list = [...groups.values()];
  expect(list.length).toBe(13);
  for (let i = 0; i < list.length; i++) {
    for (let j = i + 1; j < list.length; j++) {
      const a = list[i], b = list[j];
      expect(Math.hypot(a.x - b.x, a.y - b.y)).toBeGreaterThan(a.radius + b.radius + 40);
    }
  }
});

test('the whole layout is landscape, not a strip', () => {
  const { groups } = graphLayout(nodes, blobs);
  const list = [...groups.values()];
  const width = Math.max(...list.map((g) => g.x + g.radius)) - Math.min(...list.map((g) => g.x - g.radius));
  const height = Math.max(...list.map((g) => g.y + g.radius)) - Math.min(...list.map((g) => g.y - g.radius));
  expect(width / height).toBeGreaterThan(1);
  expect(width / height).toBeLessThan(3.5);
});

test('each point lands inside its blob, and neighbours keep their distance', () => {
  const { groups, positions } = graphLayout(nodes, blobs);
  for (const n of nodes) {
    const g = groups.get(n.group)!, p = positions.get(n.id)!;
    expect(Math.hypot(p.x - g.x, p.y - g.y)).toBeLessThanOrEqual(g.radius + 1e-9);
  }
  const big = nodes.filter((n) => n.group === '').map((n) => positions.get(n.id)!);
  const nearest = big.map((p, i) => Math.min(...big.filter((_, j) => j !== i).map((q) => Math.hypot(p.x - q.x, p.y - q.y))));
  expect(Math.min(...nearest)).toBeGreaterThan(NODE_SPACING.bubbles * 0.45);
});

test('a blob name measures between 15 and 28 px on screen', () => {
  for (const scale of [0.2, 0.5, 1, 2, 4]) {
    const px = groupFontSize(scale) * scale;
    expect(px).toBeGreaterThanOrEqual(15);
    expect(px).toBeLessThanOrEqual(28);
  }
});
