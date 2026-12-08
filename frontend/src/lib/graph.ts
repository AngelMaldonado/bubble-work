// The Blobs view's graph: types, layout and edges.
//
// Pure: no Svelte, no network, so the real board and the prototypes draw with
// the same geometry and tests pin it. A point is a bubble or a thread depending
// on the level; a blob is a tag: a named constellation with no heat of its own.
// Position comes from the visible universe, not from the search: filtering
// rearranges nothing. Edges are declared relations, never "share a tag".
import type { Lifecycle } from './api';
import { t } from './i18n';

export type MapKind = 'bubbles' | 'threads';
/** A point's fury. Until there is an evaluator, everything is `calm`. */
export type Level = 'calm' | 'warning' | 'angry' | 'furious';
/** A blob: a tag and its name. `''` is "No tags". */
export type GraphGroup = { id: string; name: string };
export type GraphNode = {
  id: string;
  name: string;
  /** its project's team */
  team: string;
  project: string;
  /** its blob (a tag); `''` is "No tags" */
  group: string;
  life: Lifecycle;
  level: Level;
  priority: string;
  kind: MapKind;
  /** at the Threads level, its bubble */
  bubbleId?: string;
  bubbleName?: string;
};
export type GraphLink = { source: string; target: string; kind: 'dependency' | 'related'; count: number };

// Getters so t() runs when a label is read, not at module load.
export const levels: Record<Level, string> = {
  get calm() { return t('No alert'); },
  get warning() { return t('Warning'); },
  get angry() { return t('Angry'); },
  get furious() { return t('Furious'); },
};
export const rank: Record<Level, number> = { calm: 0, warning: 1, angry: 2, furious: 3 };

export type Point = { x: number; y: number };
export type Camera = Point & { scale: number };
export type GroupPosition = Point & { id: string; radius: number };

/** Approximate distance between neighbours in a constellation, in world
 *  units. */
export const NODE_SPACING: Record<MapKind, number> = { bubbles: 110, threads: 46 };

/** A blob's name and its line under it, as a box in world units. */
export type LabelBox = { id: string; x: number; top: number; bottom: number; width: number; weight: number };

/** Which names to draw so none lands on another: the heaviest first, each
 *  kept if its box (with `gap` around it) is clear of those kept before. Zoomed
 *  out on a phone the names stay 15 px while the blobs shrink, so without this
 *  they pile into one smear; zooming in brings the hidden ones back. */
export function fitLabels(boxes: LabelBox[], gap = 0): Set<string> {
  const kept: LabelBox[] = [];
  const order = [...boxes].sort((a, b) => b.weight - a.weight || a.id.localeCompare(b.id));
  for (const b of order) {
    const clear = kept.every((k) =>
      Math.abs(k.x - b.x) * 2 >= k.width + b.width + gap * 2 || b.bottom + gap <= k.top || k.bottom + gap <= b.top);
    if (clear) kept.push(b);
  }
  return new Set(kept.map((k) => k.id));
}

/** On-screen size of a blob's name: grows with zoom between 15 and 28 px.
 *  Returned in world units, which is what the SVG wants. */
export function groupFontSize(scale: number) {
  return Math.min(28, Math.max(15, 30 * scale)) / scale;
}

// What a constellation takes up in the world: the circle, its name above and
// its points' names below. The name's width is estimated (no DOM here) with
// its font size at scale 1.
const NAME_CHAR = 11;
const ABOVE = 80;
const BELOW = 50;
const GAP = 70;
/** Width/height sought for the whole: landscape, like a screen. A phone held
 *  upright passes its own (portrait), so the rows do not shrink to a strip. */
const ASPECT = 1.7;
/** The line under a blob's name ("3 threads open"), 12 px on screen: about
 *  this wide in most languages. */
export const META_PX = 150;

/** Deterministic spatial layout. Computed over the universe, not the search:
 * filtering does not reshuffle nodes. No continuous simulation.
 *
 * Each blob is a sunflower whose radius grows with its points, at
 * `NODE_SPACING` distance. Constellations are laid out in rows, in blob order,
 * with each one's size and its name's width: a big one does not invade its
 * neighbour. It used to be two fixed columns, and with a dozen groups the map
 * was a narrow strip with overlapping names. */
export function graphLayout(nodes: readonly GraphNode[], groups: readonly GraphGroup[], aspect = ASPECT, nameChar = NAME_CHAR, minLabel = 0) {
  const ids = [...groups.map((c) => c.id), ...nodes.map((n) => n.group).filter((id) => !groups.some((c) => c.id === id)).sort()];
  const unique = [...new Set(ids)];
  const positions = new Map<string, Point>();
  const placed = new Map<string, GroupPosition>();

  const boxes = unique.map((id) => {
    const members = nodes.filter((n) => n.group === id).sort((a, b) => a.id.localeCompare(b.id));
    const spacing = NODE_SPACING[members[0]?.kind ?? 'bubbles'];
    // In a sunflower of N points and radius R, the distance between neighbours
    // is ~R·√(π/N); solve for R at the wanted distance.
    const radius = Math.max(60, spacing * Math.sqrt(members.length / Math.PI) * 1.1);
    const label = groups.find((x) => x.id === id)?.name ?? (id || t('No tags'));
    const width = Math.max(2 * radius + 2 * spacing, label.length * nameChar + 40, minLabel) + GAP;
    const height = ABOVE + 2 * radius + BELOW + GAP;
    return { id, members, radius, width, height };
  });

  // Rows of a width such that the whole stays close to the aspect.
  const area = boxes.reduce((s, b) => s + b.width * b.height, 0);
  const target = Math.max(...boxes.map((b) => b.width), Math.sqrt(area * aspect));
  const rows: (typeof boxes)[] = [];
  for (const box of boxes) {
    const row = rows.at(-1);
    const used = row?.reduce((s, b) => s + b.width, 0) ?? Infinity;
    if (row && used + box.width <= target) row.push(box);
    else rows.push([box]);
  }
  const total = rows.reduce((s, r) => s + Math.max(...r.map((b) => b.height)), 0);
  let top = -total / 2;
  let index = 0;
  for (const row of rows) {
    const rowHeight = Math.max(...row.map((b) => b.height));
    let left = -row.reduce((s, b) => s + b.width, 0) / 2;
    for (const box of row) {
      const x = left + box.width / 2;
      const y = top + ABOVE + GAP / 2 + box.radius + (rowHeight - box.height) / 2;
      placed.set(box.id, { id: box.id, x, y, radius: box.radius });
      const n = box.members.length;
      box.members.forEach((node, i) => {
        const angle = i * Math.PI * (3 - Math.sqrt(5)) + index * 0.71;
        const r = n === 1 ? 0 : box.radius * Math.sqrt((i + 0.5) / n);
        positions.set(node.id, { x: x + Math.cos(angle) * r, y: y + Math.sin(angle) * r });
      });
      left += box.width;
      index++;
    }
    top += rowHeight;
  }
  return { positions, groups: placed };
}

/** A layout whose names fit at the zoom that shows it whole on a `width` ×
 *  `height` screen. `graphLayout` budgets a name at its size at zoom 1; on a
 *  phone the fit zooms out to ~0.4 while a name never drops below 15 px, so
 *  it is twice as wide as budgeted and lands on its neighbour's. Lay out
 *  again with the width a character has at that fit, until it settles (it
 *  does: each round the budget changes by less than the last). */
export function readableLayout(nodes: readonly GraphNode[], groups: readonly GraphGroup[], aspect: number, width: number, height: number, metaPx = META_PX) {
  let char = NAME_CHAR, meta = 0;
  let layout = graphLayout(nodes, groups, aspect, char, meta);
  for (let i = 0; i < 5; i++) {
    const points = [...layout.positions.values(), ...[...layout.groups.values()].map((g) => ({ x: g.x, y: g.y - g.radius - ABOVE }))];
    const scale = fitCamera(points, width, height).scale;
    // The name at its size there, and the line under it (fixed on screen).
    const wantChar = Math.min(40, groupFontSize(scale) * 0.55), wantMeta = Math.min(1200, (metaPx + 16) / scale);
    if (wantChar <= char * 1.05 && wantMeta <= meta * 1.05) break;
    char = Math.max(char, wantChar);
    meta = Math.max(meta, wantMeta);
    layout = graphLayout(nodes, groups, aspect, char, meta);
  }
  return layout;
}

export function fitCamera(points: readonly Point[], width: number, height: number): Camera {
  if (!points.length) return { x: 0, y: 0, scale: 1 };
  const xs = points.map((p) => p.x), ys = points.map((p) => p.y);
  const left = Math.min(...xs) - 100, right = Math.max(...xs) + 100;
  const top = Math.min(...ys) - 120, bottom = Math.max(...ys) + 90;
  return { x: (left + right) / 2, y: (top + bottom) / 2, scale: Math.max(0.2, Math.min(2, width / (right - left), height / (bottom - top))) };
}

/** Zoom keeping the point under the cursor. */
export function zoomCamera(camera: Camera, factor: number, dx = 0, dy = 0): Camera {
  const scale = Math.max(0.2, Math.min(4, camera.scale * factor));
  return { x: camera.x + dx / camera.scale - dx / scale, y: camera.y + dy / camera.scale - dy / scale, scale };
}

/** Two fingers: the camera that keeps the world point that was under their
 *  midpoint under it now, scaled by how far apart they moved. Points are in
 *  screen px from the canvas's centre; `from` is where the pinch started. */
export function pinchCamera(start: Camera, from: [Point, Point], to: [Point, Point]): Camera {
  const gap = (p: [Point, Point]) => Math.max(1, Math.hypot(p[0].x - p[1].x, p[0].y - p[1].y));
  const mid = (p: [Point, Point]) => ({ x: (p[0].x + p[1].x) / 2, y: (p[0].y + p[1].y) / 2 });
  const scale = Math.max(0.2, Math.min(4, start.scale * gap(to) / gap(from)));
  const m0 = mid(from), m1 = mid(to);
  const wx = start.x + m0.x / start.scale, wy = start.y + m0.y / start.scale;
  return { x: wx - m1.x / scale, y: wy - m1.y / scale, scale };
}

/** The visible level's edges. Only declared relations between threads, with
 * both ends visible and in the same team; in Bubbles, those of their threads,
 * projected and counted. Sharing a tag creates none. */
export function projectLinks(kind: MapKind, visible: readonly GraphNode[], allThreads: readonly GraphNode[], relations: readonly GraphLink[]): GraphLink[] {
  const ids = new Set(visible.map((p) => p.id));
  const byThread = new Map(allThreads.map((p) => [p.id, p]));
  const result = new Map<string, GraphLink>();
  for (const edge of relations) {
    const from = byThread.get(edge.source), to = byThread.get(edge.target);
    if (!from || !to || from.team !== to.team) continue;
    let source = kind === 'bubbles' ? from.bubbleId ?? '' : from.id;
    let target = kind === 'bubbles' ? to.bubbleId ?? '' : to.id;
    if (!source || !target || source === target || !ids.has(source) || !ids.has(target)) continue;
    if (edge.kind === 'related' && source > target) [source, target] = [target, source];
    const key = `${source}/${target}/${edge.kind}`;
    const existing = result.get(key);
    if (existing) existing.count += 1;
    else result.set(key, { source, target, kind: edge.kind, count: 1 });
  }
  return [...result.values()];
}

/** The blobs to draw for a set of points: those that have any, in the given
 *  order, and "No tags" at the end if needed. */
export function groupsFor(nodes: readonly GraphNode[], groups: readonly GraphGroup[]): GraphGroup[] {
  const used = new Set(nodes.map((n) => n.group));
  const out = groups.filter((c) => c.id && used.has(c.id));
  if (used.has('') || nodes.some((n) => n.group && !out.some((c) => c.id === n.group))) {
    out.push({ id: '', name: t('No tags') });
  }
  return out;
}
