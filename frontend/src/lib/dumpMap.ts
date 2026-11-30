// The Dump map's grouping, pure so it can be tested: which notes are drawn
// (archived ones only with "Include faded"), one dot per signal (an item and
// its repeats count once), and the region each dot falls in.
import type { DumpKind, DumpLabels } from './api';
import type { Sphere } from './encoding';
import { t } from './i18n';

export const UNSORTED = '__unsorted';
export const BUCKET = '__bucket';

export type MapNote = { id: string; team?: string; labels?: Pick<DumpLabels, 'signal' | 'theme' | 'fade'> };

/** What is drawn, and how many were left out for being archived. */
export function shown<N extends MapNote>(notes: N[], faded: boolean) {
  const visible = notes.filter((n) => faded || n.labels?.fade !== 'archived');
  return { visible, hidden: notes.length - visible.length };
}

/** One dot per signal: a repeat whose first item is drawn is not drawn again. */
export function heads<N extends MapNote>(visible: N[]): N[] {
  const ids = new Set(visible.map((n) => n.id));
  return visible.filter((n) => !n.labels?.signal || !ids.has(n.labels.signal));
}

/** The region of a dot: its theme, its team's "unsorted", or the global
 *  bucket. Unsorted is per team: with several teams on the map, each has one. */
export function regionOf(n: MapNote, themes: ReadonlySet<string>) {
  if (!n.team) return BUCKET;
  return n.labels?.theme && themes.has(n.labels.theme) ? n.labels.theme : unsortedOf(n.team);
}

export const unsortedOf = (team: string) => `${UNSORTED}:${team}`;
/** The team of an "unsorted" region, or '' for any other. */
export const unsortedTeam = (region: string) => (region.startsWith(UNSORTED + ':') ? region.slice(UNSORTED.length + 1) : '');

// The spheres of the Blobs view (lib/encoding), one per kind of capture.
const sphere = (key: string, label: () => string, h: number, c = 0.17): Sphere => ({
  key, get label() { return label(); },
  g1: `oklch(0.84 ${(c * 0.75).toFixed(3)} ${h + 22})`, g2: `oklch(0.66 ${c} ${h})`, g3: `oklch(0.52 ${(c * 0.95).toFixed(3)} ${h - 22})`,
});
export const KIND_SPHERE: Record<DumpKind | 'none', Sphere> = {
  bug: sphere('bug', () => t('bug'), 25),
  request: sphere('request', () => t('request'), 250),
  idea: sphere('idea', () => t('idea'), 85, 0.15),
  question: sphere('question', () => t('question'), 300),
  chore: sphere('chore', () => t('chore'), 220, 0.03),
  none: sphere('none', () => t('not read yet'), 200, 0.02),
};

/** How present a dot is: fresh whole, faint half, archived barely. */
export const FADE_OPACITY = { fresh: 1, faint: 0.5, archived: 0.25 } as const;

/** A dot's size over the base: grows with how often it was said, up to 2×. */
export const repeatSize = (repeats = 0) => Math.min(2, 1 + 0.35 * Math.sqrt(repeats));

/** The notes whose text, Dumper title or body contain `q` (any case); all of
 *  them with an empty search. */
export function searchDump<N extends { text: string; body?: string; labels?: { title?: string } }>(notes: N[], q: string): N[] {
  const s = q.trim().toLowerCase();
  return notes.filter((n) => !s || `${n.text} ${n.labels?.title ?? ''} ${n.body ?? ''}`.toLowerCase().includes(s));
}
