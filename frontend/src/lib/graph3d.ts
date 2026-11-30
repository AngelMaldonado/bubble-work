// The blobs' 3D view: layout and projection. Pure, so tests can pin it; the
// drawing lives in Graph3D.svelte.
//
// Each blob is a sphere of points (Fibonacci) around its centre, and the
// centres are spread over a bigger sphere. Deterministic: the same input gives
// the same figure, and filtering does not rearrange (computed over the universe).
import type { GraphGroup, GraphNode } from './graph';

export type Vec3 = { x: number; y: number; z: number };
export type Orbit = { yaw: number; pitch: number; dist: number };
export type Projected = { x: number; y: number; scale: number; depth: number };

const GOLDEN = Math.PI * (3 - Math.sqrt(5));

/** n points spread evenly over a sphere of radius r. */
export function fibonacciSphere(n: number, r: number): Vec3[] {
  if (n <= 0) return [];
  if (n === 1) return [{ x: 0, y: 0, z: 0 }];
  return Array.from({ length: n }, (_, i) => {
    const y = 1 - (i / (n - 1)) * 2;
    const ring = Math.sqrt(1 - y * y);
    const a = i * GOLDEN;
    return { x: Math.cos(a) * ring * r, y: y * r, z: Math.sin(a) * ring * r };
  });
}

/** Radius of a blob's sphere: grows with the cube root of its points, like a
 *  volume, so density looks alike across blobs. */
export const blobRadius = (n: number) => (n <= 1 ? 0 : 34 * Math.cbrt(n));

export function layout3d(nodes: readonly GraphNode[], groups: readonly GraphGroup[]) {
  const ids = [...groups.map((g) => g.id), ...nodes.map((n) => n.group).filter((id) => !groups.some((g) => g.id === id)).sort()];
  const unique = [...new Set(ids)].filter((id) => nodes.some((n) => n.group === id));
  const members = new Map(unique.map((id) => [id, nodes.filter((n) => n.group === id).sort((a, b) => a.id.localeCompare(b.id))]));
  const biggest = Math.max(0, ...unique.map((id) => blobRadius(members.get(id)!.length)));
  // The centres, far enough apart that two big blobs do not touch.
  const spread = Math.max(160, (biggest * 2 + 60) * Math.sqrt(unique.length) / 2);
  const centers = fibonacciSphere(unique.length, unique.length > 1 ? spread : 0);
  const positions = new Map<string, Vec3>();
  const blobs = new Map<string, Vec3 & { radius: number }>();
  unique.forEach((id, i) => {
    const c = centers[i];
    const list = members.get(id)!;
    const r = blobRadius(list.length);
    blobs.set(id, { ...c, radius: r });
    fibonacciSphere(list.length, r).forEach((p, j) => positions.set(list[j].id, { x: c.x + p.x, y: c.y + p.y, z: c.z + p.z }));
  });
  const extent = Math.max(1, ...[...blobs.values()].map((b) => Math.hypot(b.x, b.y, b.z) + b.radius));
  return { positions, blobs, extent };
}

/** Rotates and projects in perspective: `focal` is the focal length in pixels,
 *  (cx, cy) the screen centre. `null` if it falls behind the camera. */
export function project(p: Vec3, o: Orbit, focal: number, cx: number, cy: number): Projected | null {
  const cy0 = Math.cos(o.yaw), sy0 = Math.sin(o.yaw);
  const x1 = p.x * cy0 - p.z * sy0;
  const z1 = p.x * sy0 + p.z * cy0;
  const cp = Math.cos(o.pitch), sp = Math.sin(o.pitch);
  const y2 = p.y * cp - z1 * sp;
  const z2 = p.y * sp + z1 * cp;
  const w = o.dist - z2;
  if (w <= 1) return null;
  const scale = focal / w;
  return { x: cx + x1 * scale, y: cy + y2 * scale, scale, depth: z2 };
}

/** Only the camera's rotation, no perspective: for the gizmo. `x`/`y` on screen
 *  (y grows downwards) and `depth` towards the camera. */
export function rotate(p: Vec3, o: Pick<Orbit, 'yaw' | 'pitch'>): { x: number; y: number; depth: number } {
  const cy0 = Math.cos(o.yaw), sy0 = Math.sin(o.yaw);
  const x1 = p.x * cy0 - p.z * sy0;
  const z1 = p.x * sy0 + p.z * cy0;
  const cp = Math.cos(o.pitch), sp = Math.sin(o.pitch);
  return { x: x1, y: p.y * cp - z1 * sp, depth: p.y * sp + z1 * cp };
}

/** Where to look to see along an axis. The up one (Y) stays near the pitch
 *  limit, which does not reach vertical. */
export const AXIS_VIEWS = {
  x: { yaw: Math.PI / 2, pitch: 0 },
  y: { yaw: 0, pitch: -1.35 },
  z: { yaw: 0, pitch: 0 },
} as const;

/** The shortest turn from one angle to another (so it does not spin half a turn too many). */
export function nearestYaw(from: number, to: number): number {
  const turn = Math.PI * 2;
  return to + Math.round((from - to) / turn) * turn;
}

/** The camera distance that frames everything on a canvas whose short side is `side`. */
export function fitOrbit(extent: number, side: number, focal: number): number {
  // The figure's edge (extent) takes ~48 % of the short side, however it is
  // turned: the nearest face stays inside.
  return Math.max(extent * 1.2, (extent * focal) / (side * 0.48) + extent);
}
