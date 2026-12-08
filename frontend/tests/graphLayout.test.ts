import { expect, test } from 'bun:test';
import { fitCamera, fitLabels, graphLayout, readableLayout, groupFontSize, pinchCamera, NODE_SPACING, type GraphGroup, type GraphNode } from '../src/lib/graph';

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

test('a phone held upright gets a portrait layout, still without touching', () => {
  const { groups } = graphLayout(nodes, blobs, 0.7);
  const list = [...groups.values()];
  const width = Math.max(...list.map((g) => g.x + g.radius)) - Math.min(...list.map((g) => g.x - g.radius));
  const height = Math.max(...list.map((g) => g.y + g.radius)) - Math.min(...list.map((g) => g.y - g.radius));
  expect(width / height).toBeLessThan(1);
  for (let i = 0; i < list.length; i++) {
    for (let j = i + 1; j < list.length; j++) {
      const a = list[i], b = list[j];
      expect(Math.hypot(a.x - b.x, a.y - b.y)).toBeGreaterThan(a.radius + b.radius + 40);
    }
  }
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

test('a pinch zooms around the fingers and follows them', () => {
  const cam = { x: 100, y: 50, scale: 1 };
  const a = { x: -50, y: 0 }, b = { x: 50, y: 0 };
  // Not moved: the same camera.
  expect(pinchCamera(cam, [a, b], [a, b])).toEqual(cam);
  // Spread to twice the gap around the centre: twice the scale, same centre.
  expect(pinchCamera(cam, [a, b], [{ x: -100, y: 0 }, { x: 100, y: 0 }])).toEqual({ x: 100, y: 50, scale: 2 });
  // Both moved 30 px right: the world moves with them.
  const moved = pinchCamera(cam, [a, b], [{ x: -20, y: 0 }, { x: 80, y: 0 }]);
  expect(moved.scale).toBe(1);
  expect(moved.x).toBe(70);
  // The scale stays within the camera's limits.
  expect(pinchCamera(cam, [a, b], [{ x: -1000, y: 0 }, { x: 1000, y: 0 }]).scale).toBe(4);
});

test('fitLabels keeps the heaviest of two names that collide, and both when apart', () => {
  const box = (id: string, x: number, top: number, weight: number) => ({ id, x, top, bottom: top + 30, width: 100, weight });
  expect([...fitLabels([box('a', 0, 0, 1), box('b', 50, 10, 5)])]).toEqual(['b']);
  expect(fitLabels([box('a', 0, 0, 1), box('b', 120, 0, 5)]).size).toBe(2);
  // stacked with room between them
  expect(fitLabels([box('a', 0, 0, 1), box('b', 0, 40, 5)]).size).toBe(2);
  // the gap counts
  expect(fitLabels([box('a', 0, 0, 1), box('b', 0, 34, 5)]).size).toBe(2);
  expect(fitLabels([box('a', 0, 0, 1), box('b', 0, 34, 5)], 6).size).toBe(1);
});

test('readableLayout gives names room at the zoom that fits a phone', () => {
  const groups = ['Flujo de checkout', 'Night shift fares', 'bw Report generation', 'Onboarding', 'Bolsa global']
    .map((name, i) => ({ id: 'g' + i, name }));
  const nodes = groups.map((g) => node(g.id + 'a', g.id, 'threads'));
  const W = 384, H = 560;
  const layout = readableLayout(nodes, groups, 0.8, W, H);
  const points = [...layout.positions.values(), ...[...layout.groups.values()].map((g) => ({ x: g.x, y: g.y - g.radius - 80 }))];
  const scale = fitCamera(points, W, H).scale;
  const fs = groupFontSize(scale);
  const boxes = groups.map((g) => {
    const a = layout.groups.get(g.id)!;
    return { id: g.id, x: a.x, weight: 1, top: a.y - a.radius - 38 / scale - fs, bottom: a.y - a.radius - 14 / scale,
      width: Math.max(g.name.length * fs * 0.55, 150 / scale) };
  });
  // every name, and the line under it, fits beside the others: none is hidden
  expect(fitLabels(boxes, 10 / scale).size).toBe(groups.length);
});
