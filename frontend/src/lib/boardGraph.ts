// From the board the server sends to the points of the Blobs view.
//
// Pure, so tests can pin it. Blobs are TAGS: those in the frontmatter of each
// thread's document, written by the person and their AI. No catalogue to
// maintain.
// - Threads: one point per thread, in the blob of its FIRST tag (the one its
//   author put first). Without tags, "No tags".
// - Bubbles: one point per bubble, in the blob most repeated as first tag
//   among its threads (tie: the first alphabetically). Without tagged threads,
//   "No tags". A bubble has no document of its own in git.
// - A tag is a word, not a record with an owner: in "All teams" the same tag
//   from two teams is the same blob. Edges still do not cross teams.
// - Fury: there is no evaluator yet, so every point is `calm`. It is never
//   inferred from heat.
import type { Board } from './api';
import type { GraphGroup, GraphLink, MapKind } from './graph';
import type { Encodable } from './encoding';
import { t as tr } from './i18n';

export type BoardGraph = {
  bubbles: Encodable[];
  threads: Encodable[];
  /** the server's relations, as edges between threads */
  relations: GraphLink[];
  /** the blobs, most populated first, and "No tags" last */
  groups: GraphGroup[];
};

/** A bubble's blob: the most common first tag among its threads. */
export function bubbleGroup(firstTags: readonly string[]): string {
  const count = new Map<string, number>();
  for (const t of firstTags) if (t) count.set(t, (count.get(t) ?? 0) + 1);
  let best = '';
  for (const [tag, n] of count) {
    const m = count.get(best) ?? 0;
    if (n > m || (n === m && tag < best)) best = tag;
  }
  return best;
}

/** The most common second tag (to colour a bubble by "secondary tag"). */
function commonSecond(lists: readonly (readonly string[])[]): string | undefined {
  const count = new Map<string, number>();
  for (const l of lists) if (l[1]) count.set(l[1], (count.get(l[1]) ?? 0) + 1);
  return [...count].sort((a, b) => b[1] - a[1] || a[0].localeCompare(b[0]))[0]?.[0];
}

export function boardGraph(
  board: Board,
  projectOf: (workspace: string) => string,
  { me = '', teamName = (t: string) => t }: { me?: string; teamName?: (team: string) => string } = {},
): BoardGraph {
  const teamOf = new Map((board.workspaces ?? []).map((w) => [w.id, w.team ?? '']));
  const bubbleName = new Map(board.bubbles.map((b) => [b.id, b.name]));
  const firsts = new Map<string, string[]>();
  const tagLists = new Map<string, string[][]>();
  const threadCount = new Map<string, number>();
  const threads: Encodable[] = board.threads.map((t) => {
    const group = t.tags?.[0] ?? '';
    const team = teamOf.get(t.workspace) ?? '';
    if (t.bubble) {
      firsts.set(t.bubble, [...(firsts.get(t.bubble) ?? []), group]);
      tagLists.set(t.bubble, [...(tagLists.get(t.bubble) ?? []), t.tags ?? []]);
      threadCount.set(t.bubble, (threadCount.get(t.bubble) ?? 0) + 1);
    }
    return {
      id: t.id, name: t.name, team, teamName: team ? teamName(team) : '', project: projectOf(t.workspace),
      group, life: t.heat.lifecycle, level: 'calm', priority: t.priority ?? '', kind: 'threads',
      bubbleId: t.bubble || undefined, bubbleName: t.bubble ? bubbleName.get(t.bubble) : undefined,
      score: t.heat.score, due: t.due_date?.slice(0, 10) || undefined, people: t.assignees?.length ?? 0,
      mine: !!me && !!t.assignees?.includes(me), tags: t.tags ?? [], words: t.words ?? 0, files: t.files ?? 0,
    };
  });
  const bubbles: Encodable[] = board.bubbles.map((b) => {
    const team = teamOf.get(b.workspace) ?? '';
    const group = bubbleGroup(firsts.get(b.id) ?? []);
    const second = commonSecond(tagLists.get(b.id) ?? []);
    return {
      id: b.id, name: b.name, team, teamName: team ? teamName(team) : '', project: projectOf(b.workspace),
      group, life: b.heat.lifecycle, level: 'calm', priority: b.priority ?? '', kind: 'bubbles',
      score: b.heat.score, due: b.due_date?.slice(0, 10) || undefined, people: b.owners?.length ?? 0,
      mine: !!me && !!b.owners?.includes(me), tags: group ? [group, ...(second ? [second] : [])] : [],
      threads: threadCount.get(b.id) ?? 0,
    };
  });
  const relations: GraphLink[] = (board.links ?? []).map((l) => ({ source: l.from, target: l.to, kind: l.kind, count: 1 }));
  // Blob order: most populated first (counting threads), then by name. Stable
  // for the layout: it does not depend on the filter.
  const size = new Map<string, number>();
  for (const t of threads) if (t.group) size.set(t.group, (size.get(t.group) ?? 0) + 1);
  for (const b of bubbles) if (b.group && !size.has(b.group)) size.set(b.group, 0);
  const groups: GraphGroup[] = [...size.keys()]
    .sort((a, b) => (size.get(b)! - size.get(a)!) || a.localeCompare(b))
    .map((tag) => ({ id: tag, name: tag }));
  groups.push({ id: '', name: tr('No tags') });
  return { bubbles, threads, relations, groups };
}

/** What a level shows: no closed ones, unless asked for. */
export function visibleNodes(g: BoardGraph, kind: MapKind, closed: boolean): Encodable[] {
  return (kind === 'bubbles' ? g.bubbles : g.threads).filter((n) => closed || n.life !== 'closed');
}
