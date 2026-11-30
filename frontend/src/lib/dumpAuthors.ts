// Who sent each Dump item, to tell one's own from the team's and filter by it.
//
// `by` is the person a capture is signed by, and only when that is really who
// sent it: a WhatsApp message from a number nobody linked is signed by whoever
// linked the channel, and counting it as theirs would be false. Those are the
// unknown ones (migrations/1788577000_whatsapp_people.go).

export type Authored = { by?: string; byName?: string; unknown?: boolean };

/** The filter's value for "from a number nobody linked". */
export const UNKNOWN_SENDER = '?';

/** Who appears in these items, for the filter: each person once, by name; the
 *  person looking is left out (they have "Mine"), and the unknown go last. */
export function authorsOf(notes: Authored[], me: string): { id: string; name: string; n: number }[] {
  const by = new Map<string, { id: string; name: string; n: number }>();
  for (const x of notes) {
    const id = x.unknown || !x.by ? UNKNOWN_SENDER : x.by;
    if (id === me) continue;
    const row = by.get(id) ?? { id, name: id === UNKNOWN_SENDER ? '' : x.byName ?? '', n: 0 };
    row.n++;
    by.set(id, row);
  }
  return [...by.values()].sort((a, b) =>
    a.id === UNKNOWN_SENDER ? 1 : b.id === UNKNOWN_SENDER ? -1 : a.name.localeCompare(b.name));
}

/** The items from `who`: '' everyone, 'mine', UNKNOWN_SENDER, or a person's id. */
export function byAuthor<N extends Authored>(notes: N[], who: string, me: string): N[] {
  if (!who) return notes;
  if (who === UNKNOWN_SENDER) return notes.filter((x) => x.unknown || !x.by);
  const id = who === 'mine' ? me : who;
  return notes.filter((x) => !x.unknown && x.by === id);
}

// ---- where it came from ----------------------------------------------------

/** The filter's value for what was written in the app (an empty `source`):
 *  by a person, or by an agent through the MCP, which no source tells apart. */
export const APP_SOURCE = 'app';

/** The sources these items came by, each once: the app first, then the
 *  channels and integrations by name. */
export function sourcesOf(notes: { source?: string }[]): { id: string; n: number }[] {
  const by = new Map<string, number>();
  for (const x of notes) {
    const id = x.source || APP_SOURCE;
    by.set(id, (by.get(id) ?? 0) + 1);
  }
  return [...by.entries()]
    .map(([id, n]) => ({ id, n }))
    .sort((a, b) => (a.id === APP_SOURCE ? -1 : b.id === APP_SOURCE ? 1 : a.id.localeCompare(b.id)));
}

/** The items that came by `source` ('' any, APP_SOURCE, or a channel's name). */
export function bySource<N extends { source?: string }>(notes: N[], source: string): N[] {
  if (!source) return notes;
  return notes.filter((x) => (x.source || APP_SOURCE) === source);
}
