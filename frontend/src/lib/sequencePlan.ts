// The view can be a canvas; the record is still ordered steps.
// Same number = parallel. No independent edges are stored.
export type SequenceRow = { id: string; sequence: number; done: boolean };

export function sequenceLayers<T extends SequenceRow>(items: T[]): T[][] {
  const by = new Map<number, T[]>();
  for (const t of items) {
    if (!t.sequence || t.done) continue;
    by.set(t.sequence, [...(by.get(t.sequence) ?? []), t]);
  }
  return [...by.entries()].sort((a, b) => a[0] - b[0]).map(([, ts]) => ts);
}

/** B goes after A, alongside whatever already holds that step. Does not mutate
 *  the rows.
 *
 *  If A is not in the line yet and B is, B stays where it is and A enters as
 *  its own step just before. A used to enter at the end and B went behind it:
 *  linking a new task to the first one sent it to the end. */
export function connectSequence(layers: string[][], a: string, b: string): string[][] {
  if (a === b) return layers.map((r) => [...r]);
  const ib = layers.findIndex((r) => r.includes(b));
  if (ib >= 0 && !layers.some((r) => r.includes(a))) {
    const rows = layers.map((r) => [...r]);
    rows.splice(ib, 0, [a]);
    return rows;
  }
  const rows = layers.map((r) => r.filter((id) => id !== b)).filter((r) => r.length);
  let ia = rows.findIndex((r) => r.includes(a));
  if (ia < 0) { rows.push([a]); ia = rows.length - 1; }
  if (ia + 1 < rows.length) rows[ia + 1].push(b);
  else rows.push([b]);
  return rows;
}

/** `id` as its own step in gap `at` (0 = before the first, n = at the end),
 *  counted over the rows passed in. If it was already in the line it leaves its
 *  step; if that step is left empty, it disappears. Does not mutate the rows. */
export function insertStep(layers: string[][], id: string, at: number): string[][] {
  const marked: (string[] | null)[] = layers.map((r) => [...r]);
  marked.splice(Math.max(0, Math.min(at, layers.length)), 0, null);
  return marked
    .map((r) => (r === null ? [id] : r.filter((x) => x !== id)))
    .filter((r) => r.length);
}

/** Compacts gaps and emits only changes; what is done keeps its history. */
export function sequenceChanges(items: SequenceRow[], layers: string[][]) {
  const now = new Map(items.map((t) => [t.id, t.sequence]));
  const want = new Map<string, number>();
  layers.filter((r) => r.length).forEach((r, i) => r.forEach((id) => want.set(id, (i + 1) * 10)));
  const changes: { id: string; sequence: number }[] = [];
  for (const [id, seq] of want) if ((now.get(id) ?? 0) !== seq) changes.push({ id, sequence: seq });
  for (const t of items) {
    if (t.sequence && !t.done && !want.has(t.id)) changes.push({ id: t.id, sequence: 0 });
  }
  return changes;
}
