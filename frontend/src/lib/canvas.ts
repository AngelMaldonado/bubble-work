// The arithmetic of a pannable, zoomable canvas (the sequence, My space):
// zooming around a point, framing a set of boxes, aligning and distributing
// them, and pushing down what a growing box would cover. Pure: the canvas's
// size and the boxes are parameters.

/** Where the canvas's origin is on screen (px) and its zoom. */
export type View = { x: number; y: number; z: number };
export type Box = { x: number; y: number; w: number; h: number };

export const clamp = (n: number, lo: number, hi: number) => Math.min(hi, Math.max(lo, n));

/** The view at zoom `z`, keeping the screen point (`px`, `py`) over the same
 *  spot of the canvas. */
export function zoomAround(view: View, px: number, py: number, z: number): View {
  return { x: px - ((px - view.x) * z) / view.z, y: py - ((py - view.y) * z) / view.z, z };
}

/** Two fingers (screen px from the canvas's top left): the view that keeps
 *  the canvas spot under their starting midpoint under their midpoint now,
 *  its zoom scaled by how far apart they moved, within [lo, hi]. */
export function pinchView(start: View, from: [Pt, Pt], to: [Pt, Pt], lo: number, hi: number): View {
  const gap = (p: [Pt, Pt]) => Math.max(1, Math.hypot(p[0].x - p[1].x, p[0].y - p[1].y));
  const mid = (p: [Pt, Pt]) => ({ x: (p[0].x + p[1].x) / 2, y: (p[0].y + p[1].y) / 2 });
  const z = clamp((start.z * gap(to)) / gap(from), lo, hi);
  const m0 = mid(from), m1 = mid(to);
  const wx = (m0.x - start.x) / start.z, wy = (m0.y - start.y) / start.z;
  return { x: m1.x - wx * z, y: m1.y - wy * z, z };
}
type Pt = { x: number; y: number };

/** A canvas point under the screen point (`cx`, `cy`), given where the canvas
 *  starts on screen. */
export function toWorld(view: View, cx: number, cy: number, originLeft: number, originTop: number) {
  return { x: (cx - originLeft - view.x) / view.z, y: (cy - originTop - view.y) / view.z };
}

/** The box around some boxes. */
export function bounds(boxes: Box[]) {
  return {
    x0: Math.min(...boxes.map((b) => b.x)), x1: Math.max(...boxes.map((b) => b.x + b.w)),
    y0: Math.min(...boxes.map((b) => b.y)), y1: Math.max(...boxes.map((b) => b.y + b.h)),
  };
}

/** The view that frames `b` in a `width` × `height` area whose top-left is at
 *  (`left`, `top`) on screen, centred across, its zoom within `zMin`…`zMax`. */
export function fitView(
  b: { x0: number; x1: number; y0: number; y1: number },
  area: { width: number; height: number; left: number; top: number },
  zMin: number, zMax: number,
): View {
  const z = clamp(Math.min(area.width / Math.max(1, b.x1 - b.x0), area.height / Math.max(1, b.y1 - b.y0)), zMin, zMax);
  return { z, x: area.left + (area.width - (b.x1 - b.x0) * z) / 2 - b.x0 * z, y: area.top - b.y0 * z };
}

/** A number that is not one (null, NaN, a field the server does not send yet)
 *  becomes `d`: a single one reaching a transform jams the whole canvas. */
export const num = (v: unknown, d: number) => (typeof v === 'number' && Number.isFinite(v) ? v : d);

/** A view anything can be drawn with: missing numbers at the origin, the zoom within bounds. */
export const saneView = (v: Partial<View> | null | undefined, zMin: number, zMax: number): View =>
  ({ x: num(v?.x, 0), y: num(v?.y, 0), z: clamp(num(v?.z, 1), zMin, zMax) });

/** Whether a stored view is whole and within bounds, as it was saved. */
export const healthyView = (v: Partial<View> | null, zMin: number, zMax: number) =>
  !!v && [v.x, v.y, v.z].every((k) => typeof k === 'number' && Number.isFinite(k)) && v.z! >= zMin && v.z! <= zMax;

export type Align = 'left' | 'hcenter' | 'right' | 'top' | 'vmiddle' | 'bottom' | 'hdist' | 'vdist';

/** Where each box goes to align against the box around them all; distributing
 *  leaves equal gaps between the outermost ones, which do not move. Needs two
 *  boxes (three to distribute); positions are rounded. */
export function alignBoxes<B extends Box & { id: string }>(bs: B[], kind: Align): Map<string, { x: number; y: number }> {
  const to = new Map<string, { x: number; y: number }>();
  if (bs.length < 2 || (kind.endsWith('dist') && bs.length < 3)) return to;
  const { x0, x1, y0, y1 } = bounds(bs);
  const spread = (axis: 'x' | 'y') => {
    const len = axis === 'x' ? 'w' : 'h';
    const sorted = [...bs].sort((a, b) => a[axis] - b[axis]);
    const gap = ((axis === 'x' ? x1 - x0 : y1 - y0) - sorted.reduce((t, b) => t + b[len], 0)) / (sorted.length - 1);
    let cur = axis === 'x' ? x0 : y0;
    for (const b of sorted) {
      to.set(b.id, axis === 'x' ? { x: Math.round(cur), y: b.y } : { x: b.x, y: Math.round(cur) });
      cur += b[len] + gap;
    }
  };
  if (kind === 'hdist') spread('x');
  else if (kind === 'vdist') spread('y');
  else for (const b of bs) {
    const x = kind === 'left' ? x0 : kind === 'right' ? x1 - b.w : kind === 'hcenter' ? (x0 + x1) / 2 - b.w / 2 : b.x;
    const y = kind === 'top' ? y0 : kind === 'bottom' ? y1 - b.h : kind === 'vmiddle' ? (y0 + y1) / 2 - b.h / 2 : b.y;
    to.set(b.id, { x: Math.round(x), y: Math.round(y) });
  }
  return to;
}

/** The new top of each box that `id`, having grown, now covers: pushed down,
 *  in cascade, to `gap` px below whatever covers it. Only boxes that start
 *  below the top edge of the one covering them and overlap it horizontally
 *  move; `skip` never does. */
export function pushBelow<B extends Box & { id: string }>(boxes: B[], id: string, gap: number, skip?: string): Map<string, number> {
  const ys = new Map<string, number>();
  const at = (b: B) => ({ ...b, y: ys.get(b.id) ?? b.y });
  const queue = [id];
  for (let guard = 0; queue.length && guard < 500; guard++) {
    const next = queue.shift();
    const a = boxes.find((x) => x.id === next);
    if (!a) continue;
    const A = at(a);
    for (const b of boxes) {
      if (b.id === a.id || b.id === id || b.id === skip) continue;
      const B = at(b);
      if (B.x >= A.x + A.w || A.x >= B.x + B.w) continue; // they do not overlap
      if (B.y < A.y || B.y >= A.y + A.h + gap) continue; // above, or already clear
      ys.set(b.id, Math.round(A.y + A.h + gap));
      queue.push(b.id);
    }
  }
  return ys;
}
