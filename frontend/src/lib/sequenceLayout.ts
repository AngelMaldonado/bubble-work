// Visual regions, not new dependencies: a step with several nodes is parallel
// even if the person moved them to different heights on the canvas.
export type Point = { x: number; y: number };

/** An arrow segment. `cut` is the task at its tip: cutting the segment takes
 *  it out of the sequence. Segments from a task into a knot have no tip, so
 *  they are not cut. */
export type Link = { key: string; from: Point; to: Point; arrow: boolean; cut?: string };
/** Between step `at - 1` and step `at`: dropping there creates a new step in between. */
export type Gap = { at: number; x: number; y: number };

/** The arrows between consecutive steps.
 *
 *  The record says "everything in step i goes before everything in i+1".
 *  Drawing it from each task to each task is m×n crossing arrows; with a knot
 *  in between it is m+n, saying the same. Between two single-task steps, a
 *  direct arrow. The knot (or the arrow's middle) is also the gap where a step
 *  is inserted. */
export function sequenceLinks<T extends { id: string }>(
  layers: T[][], at: (t: T) => Point, width: number, height: number,
): { links: Link[]; gaps: Gap[] } {
  const links: Link[] = [];
  const gaps: Gap[] = [];
  const out = (t: T) => { const p = at(t); return { x: p.x + width / 2, y: p.y + height + 14 }; };
  const into = (t: T) => { const p = at(t); return { x: p.x + width / 2, y: p.y - 6 }; };
  for (let i = 0; i + 1 < layers.length; i++) {
    const up = layers[i], down = layers[i + 1];
    const tails = up.map(out), heads = down.map(into);
    const all = [...tails, ...heads];
    // A parallel step sits inside its frame (see `parallelFrames`: 44 px above
    // for the label, 36 below). The knot goes between frames, not inside one,
    // so it does not land on the "In parallel" label.
    const lo = Math.max(...tails.map((p) => p.y));
    const hi = Math.min(...heads.map((p) => p.y));
    let y = (lo + (up.length > 1 ? 22 : 0) + hi - (down.length > 1 ? 44 : 0)) / 2;
    // With the steps close together — someone moved them by hand, or a freshly
    // connected task fell into its automatic spot next to moved ones — the
    // frames' margin does not fit, and the knot ended up stuck to a port or
    // above it: the segments into it looped around. Then, halfway across what
    // room there is.
    if (!(y > lo && y < hi)) y = (lo + hi) / 2;
    const j = { x: all.reduce((s, p) => s + p.x, 0) / all.length, y };
    gaps.push({ at: i + 1, x: j.x, y: j.y });
    if (up.length === 1 && down.length === 1) {
      links.push({ key: `${up[0].id}>${down[0].id}`, from: tails[0], to: heads[0], arrow: true, cut: down[0].id });
      continue;
    }
    up.forEach((t, k) => links.push({ key: `${t.id}>@${i}`, from: tails[k], to: j, arrow: false }));
    down.forEach((t, k) => links.push({ key: `@${i}>${t.id}`, from: j, to: heads[k], arrow: true, cut: t.id }));
  }
  return { links, gaps };
}
/** A segment's path: leaves `a` downwards and enters `b` downwards.
 *
 *  Each control point is offset by half the height difference, no more: with a
 *  fixed minimum (it was 30 px), two points less than 60 px apart crossed their
 *  controls and the curve looped — the "runaway" arrow by the knot when steps
 *  sit close. Tangents stay vertical, so the tip enters head-on even when the
 *  segment is short.
 *
 *  Upwards (only with the arrow being dragged, or cards out of order) there is
 *  no way to leave and enter downwards without going around: there the 30 px
 *  detour stays. */
export function linkPath(a: Point, b: Point): string {
  const span = b.y - a.y;
  const dy = span >= 0 ? span / 2 : 30;
  return `M ${a.x} ${a.y} C ${a.x} ${a.y + dy}, ${b.x} ${b.y - dy}, ${b.x} ${b.y}`;
}

export function parallelFrames<T>(layers: T[][], at: (t: T) => Point, width: number, height: number) {
  return layers.flatMap((row, step) => {
    if (row.length < 2) return [];
    const ps = row.map(at);
    const left = Math.min(...ps.map((p) => p.x));
    const top = Math.min(...ps.map((p) => p.y));
    const right = Math.max(...ps.map((p) => p.x + width));
    const bottom = Math.max(...ps.map((p) => p.y + height));
    return [{ step, count: row.length, x: left - 20, y: top - 44,
      width: right - left + 40, height: bottom - top + 80 }];
  });
}

/** Where each node goes when nobody placed it by hand (`position`): a step
 *  per row (`height` + 90 apart), its parallel tasks side by side and centred;
 *  the unordered ones in a grid of `looseCols` (at least three) starting at
 *  `looseTop`, below the last step. Anything else, at the origin. */
export function autoLayout(layers: { id: string }[][], unordered: { id: string }[], width: number, height: number) {
  const layerOf = new Map(layers.flatMap((l, i) => l.map((t) => [t.id, i] as [string, number])));
  const looseCols = Math.max(3, ...layers.map((l) => l.length));
  const looseTop = layers.length ? layers.length * (height + 90) + 50 : 0;
  const position = (id: string): Point => {
    const li = layerOf.get(id);
    const u = li === undefined ? unordered.findIndex((x) => x.id === id) : -1;
    if (u >= 0) {
      const cols = Math.min(looseCols, unordered.length);
      return { x: ((u % cols) - (cols - 1) / 2) * (width + 40), y: looseTop + Math.floor(u / cols) * (height + 40) };
    }
    if (li === undefined) return { x: 0, y: 0 };
    const row = layers[li];
    const i = row.findIndex((x) => x.id === id);
    return { x: (i - (row.length - 1) / 2) * (width + 40), y: li * (height + 90) };
  };
  return { position, looseCols, looseTop };
}
