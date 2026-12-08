// A pannable, zoomable canvas: zooming around a point, framing boxes,
// aligning them and pushing down what a growing one covers.
import { expect, test } from 'bun:test';
import { alignBoxes, bounds, fitView, healthyView, num, pinchView, pushBelow, saneView, toWorld, zoomAround } from '../src/lib/canvas';

test('zooming keeps the point under the cursor in place', () => {
  const v = { x: 100, y: 50, z: 1 };
  const z = zoomAround(v, 300, 250, 2);
  expect(z.z).toBe(2);
  const before = toWorld(v, 300, 250, 0, 0), after = toWorld(z, 300, 250, 0, 0);
  expect(after.x).toBeCloseTo(before.x);
  expect(after.y).toBeCloseTo(before.y);
  expect(toWorld({ x: 10, y: 20, z: 2 }, 110, 120, 50, 50)).toEqual({ x: 25, y: 25 });
});

test('framing boxes centres them across, within the zoom bounds', () => {
  const b = bounds([{ x: 0, y: 0, w: 100, h: 50 }, { x: 200, y: 100, w: 100, h: 50 }]);
  expect(b).toEqual({ x0: 0, x1: 300, y0: 0, y1: 150 });
  const v = fitView(b, { width: 600, height: 600, left: 24, top: 100 }, 0.3, 1.2);
  expect(v.z).toBe(1.2);
  expect(v.x).toBeCloseTo(24 + (600 - 360) / 2);
  expect(v.y).toBe(100);
  expect(fitView(b, { width: 30, height: 600, left: 0, top: 0 }, 0.3, 1.2).z).toBe(0.3);
});

test('a stored view is made drawable, and judged whole or not', () => {
  expect(num(NaN, 4)).toBe(4);
  expect(num('1', 4)).toBe(4);
  expect(saneView({ x: NaN, y: 3, z: 9 }, 0.3, 2)).toEqual({ x: 0, y: 3, z: 2 });
  expect(saneView(null, 0.3, 2)).toEqual({ x: 0, y: 0, z: 1 });
  expect(healthyView({ x: 1, y: 2, z: 1 }, 0.3, 2)).toBe(true);
  expect(healthyView({ x: 1, y: 2, z: 3 }, 0.3, 2)).toBe(false);
  expect(healthyView({ x: 1, z: 1 }, 0.3, 2)).toBe(false);
  expect(healthyView(null, 0.3, 2)).toBe(false);
});

test('aligning against the box around the selection; distributing keeps the ends', () => {
  const bs = [
    { id: 'a', x: 0, y: 0, w: 10, h: 10 },
    { id: 'b', x: 50, y: 20, w: 20, h: 10 },
    { id: 'c', x: 100, y: 5, w: 10, h: 30 },
  ];
  expect(alignBoxes(bs, 'left').get('b')).toEqual({ x: 0, y: 20 });
  expect(alignBoxes(bs, 'right').get('a')).toEqual({ x: 100, y: 0 });
  expect(alignBoxes(bs, 'bottom').get('a')).toEqual({ x: 0, y: 25 });
  expect(alignBoxes(bs, 'hcenter').get('b')).toEqual({ x: 45, y: 20 });
  const d = alignBoxes([bs[0], { ...bs[1], x: 20 }, bs[2]], 'hdist');
  expect(d.get('a')).toEqual({ x: 0, y: 0 });
  expect(d.get('b')).toEqual({ x: 45, y: 20 });
  expect(d.get('c')).toEqual({ x: 100, y: 5 });
  expect(alignBoxes(bs.slice(0, 2), 'vdist').size).toBe(0);
  expect(alignBoxes(bs.slice(0, 1), 'left').size).toBe(0);
});

test('a growing box pushes down, in cascade, what it covers', () => {
  const boxes = [
    { id: 'grew', x: 0, y: 0, w: 100, h: 200 },
    { id: 'under', x: 50, y: 100, w: 100, h: 100 },
    { id: 'chain', x: 120, y: 250, w: 50, h: 50 },
    { id: 'aside', x: 300, y: 100, w: 50, h: 50 },
    { id: 'above', x: 0, y: -50, w: 100, h: 40 },
  ];
  const ys = pushBelow(boxes, 'grew', 16);
  expect(ys.get('under')).toBe(216);
  expect(ys.get('chain')).toBe(332);
  expect(ys.has('aside')).toBe(false);
  expect(ys.has('above')).toBe(false);
  // What is being written never moves.
  expect(pushBelow(boxes, 'grew', 16, 'under').size).toBe(0);
});

test('a pinch keeps the spot between the fingers under them, and zooms by their spread', () => {
  const v = { x: 100, y: 50, z: 1 };
  const a = { x: 200, y: 300 }, b = { x: 300, y: 300 };
  expect(pinchView(v, [a, b], [a, b], 0.35, 1.8)).toEqual(v);
  const spread = pinchView(v, [a, b], [{ x: 175, y: 300 }, { x: 325, y: 300 }], 0.35, 1.8);
  expect(spread.z).toBeCloseTo(1.5);
  const before = toWorld(v, 250, 300, 0, 0), after = toWorld(spread, 250, 300, 0, 0);
  expect(after.x).toBeCloseTo(before.x);
  expect(after.y).toBeCloseTo(before.y);
  // Moved together: a pan.
  expect(pinchView(v, [a, b], [{ x: 210, y: 320 }, { x: 310, y: 320 }], 0.35, 1.8)).toEqual({ x: 110, y: 70, z: 1 });
  // Within the limits.
  expect(pinchView(v, [a, b], [{ x: 0, y: 300 }, { x: 900, y: 300 }], 0.35, 1.8).z).toBe(1.8);
});
