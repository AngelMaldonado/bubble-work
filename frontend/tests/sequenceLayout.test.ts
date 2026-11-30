import { expect, test } from 'bun:test';
import { linkPath, parallelFrames, sequenceLinks } from '../src/lib/sequenceLayout';

/** The y values of an `M a C c1, c2, b`: [a, c1, c2, b]. */
const ys = (d: string) => [...d.matchAll(/(-?[\d.]+) (-?[\d.]+)/g)].map((m) => Number(m[2]));

const node = (id: string, x: number, y: number) => ({ id, x, y });
test('between two single-task steps, a direct arrow that stops short of the tip', () => {
  const { links, gaps } = sequenceLinks([[node('a', 0, 0)], [node('b', 0, 200)]], (p) => p, 200, 100);
  expect(links).toEqual([{ key: 'a>b', from: { x: 100, y: 114 }, to: { x: 100, y: 194 }, arrow: true, cut: 'b' }]);
  expect(gaps).toEqual([{ at: 1, x: 100, y: 154 }]);
});
test('between multi-task steps, m+n segments through a knot, not m×n arrows', () => {
  const rows = [[node('a', 0, 0), node('b', 300, 0), node('c', 600, 0)], [node('d', 0, 300), node('e', 600, 300)]];
  const { links, gaps } = sequenceLinks(rows, (p) => p, 200, 100);
  expect(links.length).toBe(5);
  expect(links.filter((l) => l.cut).map((l) => l.cut)).toEqual(['d', 'e']);
  expect(links.filter((l) => !l.arrow).length).toBe(3);
  expect(gaps).toEqual([{ at: 1, x: 400, y: 193 }]); // between the two frames
});
test('with steps close together, the knot stays between the ports and the tips', () => {
  // One task above and two in parallel right below: the frames' padding (22 +
  // 44 px) does not fit, and the knot ended up above the outgoing port.
  const rows = [[node('a', 0, 0)], [node('b', -150, 150), node('c', 150, 150)]];
  const { links, gaps } = sequenceLinks(rows, (p) => p, 200, 100);
  const port = 114, heads = 144;
  expect(gaps[0].y).toBeGreaterThan(port);
  expect(gaps[0].y).toBeLessThan(heads);
  for (const l of links) expect(l.to.y).toBeGreaterThan(l.from.y);
});
test('a short segment goes down without a loop: the control points do not cross', () => {
  // 14 px drop, like a task's port and its knot in the bug's screenshot: with
  // the 30 px minimum the first control point ended up below the target.
  const [a, c1, c2, b] = ys(linkPath({ x: 541, y: 213 }, { x: 463, y: 227 }));
  expect(a).toBeLessThanOrEqual(c1);
  expect(c1).toBeLessThanOrEqual(c2);
  expect(c2).toBeLessThanOrEqual(b);
});
test('a long segment keeps its curve and enters head-on', () => {
  expect(linkPath({ x: 0, y: 0 }, { x: 100, y: 200 })).toBe('M 0 0 C 0 100, 100 100, 100 200');
});
test('a single step has no arrows or gaps', () => {
  expect(sequenceLinks([[node('a', 0, 0)]], (p) => p, 200, 100)).toEqual({ links: [], gaps: [] });
});

test('a single-node step gets no parallel region', () => {
  expect(parallelFrames([[{ x: 0, y: 0 }]], (p) => p, 230, 112)).toEqual([]);
});
test('the region identifies the step and spans all its nodes with room for the label', () => {
  const rows = [[{ x: 0, y: 0 }], [{ x: -100, y: 200 }, { x: 200, y: 200 }]];
  expect(parallelFrames(rows, (p) => p, 230, 112)).toEqual([
    { step: 1, count: 2, x: -120, y: 156, width: 570, height: 192 },
  ]);
});
test('moving nodes to different heights does not change that they share a step', () => {
  const row = [{ x: 20, y: 100 }, { x: 280, y: 400 }];
  expect(parallelFrames([row], (p) => p, 230, 112)).toEqual([
    { step: 0, count: 2, x: 0, y: 56, width: 530, height: 492 },
  ]);
});

test('nodes nobody placed: a step per row, parallel ones centred, the unordered in a grid below', async () => {
  const { autoLayout } = await import('../src/lib/sequenceLayout');
  const layers = [[{ id: 'a' }], [{ id: 'b' }, { id: 'c' }]];
  const unordered = [{ id: 'u1' }, { id: 'u2' }, { id: 'u3' }, { id: 'u4' }];
  const l = autoLayout(layers, unordered, 200, 60);
  expect(l.looseCols).toBe(3);
  expect(l.looseTop).toBe(2 * 150 + 50);
  expect(l.position('a')).toEqual({ x: 0, y: 0 });
  expect(l.position('b')).toEqual({ x: -120, y: 150 });
  expect(l.position('c')).toEqual({ x: 120, y: 150 });
  expect(l.position('u1')).toEqual({ x: -240, y: 350 });
  expect(l.position('u4')).toEqual({ x: -240, y: 450 });
  expect(l.position('nobody')).toEqual({ x: 0, y: 0 });
  // Without steps, the loose grid starts at the top.
  expect(autoLayout([], [{ id: 'x' }], 200, 60).position('x')).toEqual({ x: 0, y: 0 });
});
