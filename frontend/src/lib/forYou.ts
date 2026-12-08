// What waits on my answers ("for you"), and how the Brain and the HUD show it.
// Pure: the store that reads it lives in `forYou.svelte.ts`.
import type { Artifact, ArtifactPerson, ForYouItem } from './api';
import type { BrainEntry } from './brain';

const text = (v: unknown) => (typeof v === 'string' ? v : '');
const count = (v: unknown) => (typeof v === 'number' && Number.isFinite(v) && v > 0 ? Math.floor(v) : 0);

function person(raw: unknown): ArtifactPerson | null {
  if (!raw || typeof raw !== 'object') return null;
  const p = raw as Record<string, unknown>;
  const id = text(p.id);
  if (!id) return null;
  const out: ArtifactPerson = { id, name: text(p.name) };
  if (text(p.avatar)) out.avatar = text(p.avatar);
  if (text(p.avatar_url)) out.avatar_url = text(p.avatar_url);
  return out;
}

/** The server's answer narrowed to what the web reads. Anything else (an older
 *  server, a malformed row) is dropped, never thrown. Order is kept: newest first. */
export function forYouList(raw: unknown): ForYouItem[] {
  if (!Array.isArray(raw)) return [];
  const out: ForYouItem[] = [];
  for (const row of raw) {
    if (!row || typeof row !== 'object') continue;
    const r = row as Record<string, unknown>;
    if ((r.kind !== 'grill' && r.kind !== 'grillme') || !text(r.id)) continue;
    out.push({
      kind: r.kind, id: text(r.id), title: text(r.title), url: text(r.url), from: person(r.from),
      unanswered: count(r.unanswered), total: count(r.total), watched: r.watched === true, at: text(r.at),
    });
  }
  return out;
}

/** The Brain entry an item is: a grill is an artifact, a Grill Me chat a session. */
export const forYouKey = (item: Pick<ForYouItem, 'kind' | 'id'>) =>
  `${item.kind === 'grill' ? 'artifact' : 'session'}:${item.id}`;

/** A Brain entry's key, the same shape as `forYouKey`. */
export const entryKey = (entry: Pick<BrainEntry, 'kind' | 'id'>) => `${entry.kind}:${entry.id}`;

/** The Brain entries waiting on my answers, by `entryKey`, with what waits. */
export function activeEntries(entries: readonly BrainEntry[], items: readonly ForYouItem[]): Map<string, ForYouItem> {
  const wanted = new Map(items.map((item) => [forYouKey(item), item]));
  const out = new Map<string, ForYouItem>();
  for (const entry of entries) {
    const item = wanted.get(entryKey(entry));
    if (item) out.set(entryKey(entry), item);
  }
  return out;
}

/** Who is asking me right now, one face per person (their newest grill), at
 *  most `max`; `more` counts the people left out. */
export function askersOf(items: readonly ForYouItem[], max = 3): { shown: { person: ArtifactPerson; item: ForYouItem }[]; more: number } {
  const seen = new Map<string, { person: ArtifactPerson; item: ForYouItem }>();
  for (const item of items) {
    if (item.kind !== 'grill' || !item.from || seen.has(item.from.id)) continue;
    seen.set(item.from.id, { person: item.from, item });
  }
  const all = [...seen.values()];
  return { shown: all.slice(0, max), more: Math.max(0, all.length - max) };
}

/** Whoever addressed this grill to me (I answer it), or null. */
export function askedBy(art: Pick<Artifact, 'creator' | 'for' | 'from'>, me: string | undefined): ArtifactPerson | null {
  if (!me || !art.for || art.for.id !== me || art.creator === me) return null;
  return art.from ?? { id: art.creator, name: '' };
}

/** Whom I addressed this grill to (they answer it), or null. */
export function askedTo(art: Pick<Artifact, 'creator' | 'for'>, me: string | undefined): ArtifactPerson | null {
  if (!me || !art.for || art.creator !== me || art.for.id === me) return null;
  return art.for;
}

/** Only the creator deletes, pins or hands off a grill addressed to someone;
 *  on any other artifact the old rule holds (deleting: the creator or a lead). */
export function artifactRights(art: Pick<Artifact, 'creator' | 'for'>, me: { id?: string; role?: string } | null | undefined) {
  const mine = !!me?.id && art.creator === me.id;
  if (art.for) return { remove: mine, pin: mine };
  return { remove: mine || me?.role === 'lead', pin: true };
}
