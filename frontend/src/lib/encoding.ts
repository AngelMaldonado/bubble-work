// What a bubble's size and colour say in the Blobs view (2D and 3D), and what
// is highlighted. Each person chooses; it is kept in their browser.
//
// Pure, so tests can pin it. It invents no data: a point lacking what is
// measured (no date, no owners) gets the base size and the "no data" colour,
// and the legend says so.
import type { GraphLink, GraphNode } from './graph';
import { t } from './i18n';

export type SizeBy = 'uniform' | 'heat' | 'priority' | 'links' | 'threads' | 'files' | 'text' | 'people' | 'due';
export type ColorBy = 'state' | 'priority' | 'project' | 'team' | 'tag' | 'due' | 'mine';
export type Preset = 'mine' | 'urgent' | 'ownerless' | 'due' | 'connected' | 'cold';
/** `size`: what decides the size; several add up. `['uniform']` is "Same". */
export type Encoding = { size: SizeBy[]; color: ColorBy; presets: Preset[]; text: string; mode: 'dim' | 'hide' };

export const DEFAULT_ENCODING: Encoding = { size: ['uniform'], color: 'state', presets: [], text: '', mode: 'dim' };

// Labels are getters so t() runs when they are read, not at module load.
export const SIZE_LABELS: Record<SizeBy, string> = {
  get uniform() { return t('Same'); },
  get heat() { return t('Heat'); },
  get priority() { return t('Priority'); },
  get links() { return t('Connections'); },
  get threads() { return t('Number of threads'); },
  get files() { return t('Files'); },
  get text() { return t('Text'); },
  get people() { return t('Owners'); },
  get due() { return t('Due date'); },
};
/** At which level each measure makes sense: a bubble's threads, in Bubbles;
 *  what a thread has written (files and text), in Threads. */
export function sizeApplies(k: SizeBy, level: 'bubbles' | 'threads') {
  if (k === 'threads') return level === 'bubbles';
  if (k === 'files' || k === 'text') return level === 'threads';
  return true;
}
/** Tick or untick a measure: "Same" excludes the others, and removing the
 *  last one goes back to "Same". */
export function toggleSize(current: readonly SizeBy[], k: SizeBy): SizeBy[] {
  if (k === 'uniform') return ['uniform'];
  const rest = current.filter((x) => x !== 'uniform');
  const next = rest.includes(k) ? rest.filter((x) => x !== k) : [...rest, k];
  return next.length ? next : ['uniform'];
}
export const COLOR_LABELS: Record<ColorBy, string> = {
  get state() { return t('State'); },
  get priority() { return t('Priority'); },
  get project() { return t('Project'); },
  get team() { return t('Team'); },
  get tag() { return t('Secondary tag'); },
  get due() { return t('Due date'); },
  get mine() { return t('Mine or others'); },
};
export const PRESET_LABELS: Record<Preset, string> = {
  get mine() { return t('My stuff'); },
  get urgent() { return t('Urgent P1–P2'); },
  get ownerless() { return t('No owner'); },
  get due() { return t('Overdue or due soon'); },
  get connected() { return t('Highly connected'); },
  get cold() { return t('Cold'); },
};

/** What a point needs to be encoded, besides what the graph gives. */
export type Facts = {
  score?: number;
  due?: string; // YYYY-MM-DD
  people?: number;
  mine?: boolean;
  tags?: string[];
  threads?: number; // in Bubbles: all its threads
  words?: number; // in Threads: words of its Markdown
  files?: number; // in Threads: pages and images cited
  teamName?: string;
};
export type Encodable = GraphNode & Facts;

/** A sphere colour: the three tones of Orb.svelte's gradient. */
export type Sphere = { key: string; label: string; g1: string; g2: string; g3: string };

// `label` is a getter so t() runs when it is read, not at module load.
export const STATE_SPHERE: Record<string, Sphere> = {
  hot: { key: 'hot', get label() { return t('Hot'); }, g1: 'oklch(0.82 0.16 40)', g2: 'oklch(0.64 0.21 15)', g3: 'oklch(0.55 0.2 350)' },
  dormant: { key: 'dormant', get label() { return t('Dormant'); }, g1: 'oklch(0.8 0.11 295)', g2: 'oklch(0.62 0.17 300)', g3: 'oklch(0.54 0.18 268)' },
  rip: { key: 'rip', get label() { return t('Rip'); }, g1: 'oklch(0.74 0.02 265)', g2: 'oklch(0.56 0.02 265)', g3: 'oklch(0.44 0.02 265)' },
  closed: { key: 'closed', get label() { return t('Closed'); }, g1: 'oklch(0.92 0.12 98)', g2: 'oklch(0.81 0.16 85)', g3: 'oklch(0.68 0.15 68)' },
};
const hue = (key: string, label: () => string, h: number, c = 0.17): Sphere => ({
  key, get label() { return label(); }, g1: `oklch(0.84 ${(c * 0.75).toFixed(3)} ${h + 22})`, g2: `oklch(0.66 ${c} ${h})`, g3: `oklch(0.52 ${(c * 0.95).toFixed(3)} ${h - 22})`,
});
const NONE = (label: string): Sphere => ({ key: 'none', label, g1: 'oklch(0.7 0.01 260)', g2: 'oklch(0.52 0.01 260)', g3: 'oklch(0.4 0.01 260)' });
const PRIORITY: Record<string, Sphere> = {
  P1: hue('P1', () => t('P1 · critical'), 25, 0.22), P2: hue('P2', () => t('P2 · high'), 60, 0.19), P3: hue('P3', () => t('P3 · normal'), 230, 0.14), P4: hue('P4', () => t('P4 · low'), 260, 0.05),
};
const DUE: Record<string, Sphere> = {
  overdue: hue('overdue', () => t('Overdue'), 25, 0.22), week: hue('week', () => t('This week'), 70, 0.18), later: hue('later', () => t('Later'), 160, 0.13),
};
const MINE: Record<string, Sphere> = { mine: hue('mine', () => t('Yours'), 200, 0.18), others: hue('others', () => t("Other people's"), 290, 0.12) };
// Categorical (project, team, tag): twelve well-separated hues, assigned by
// alphabetical order of the names present. Stable (independent of arrival
// order) and no hue repeats until past twelve.
const HUES = [25, 145, 265, 70, 205, 330, 105, 235, 0, 175, 295, 45];
function categorical(name: string, index: number): Sphere {
  const h = HUES[index % HUES.length];
  const c = index >= HUES.length ? 0.1 : 0.17; // from the 13th on, more muted
  return hue(`c:${name}`, () => name, h, c);
}

const DAY = 86_400_000;
export function dueStatus(due: string | undefined, now: Date): 'overdue' | 'week' | 'later' | 'none' {
  if (!due) return 'none';
  const t = Date.parse(`${due.slice(0, 10)}T23:59:59`);
  if (Number.isNaN(t)) return 'none';
  if (t < now.getTime()) return 'overdue';
  return t - now.getTime() <= 7 * DAY ? 'week' : 'later';
}

export function degrees(links: readonly GraphLink[]): Map<string, number> {
  const d = new Map<string, number>();
  for (const l of links) {
    d.set(l.source, (d.get(l.source) ?? 0) + l.count);
    d.set(l.target, (d.get(l.target) ?? 0) + l.count);
  }
  return d;
}

/** A point's raw measure for size; `null` if it has none. */
function measure(n: Encodable, by: SizeBy, deg: Map<string, number>, now: Date): number | null {
  switch (by) {
    case 'uniform': return null;
    case 'heat': return n.score ?? null;
    case 'priority': return n.priority ? 5 - Number(n.priority.slice(1)) : null; // P1 → 4 … P4 → 1
    case 'links': return deg.get(n.id) ?? 0;
    case 'threads': return n.kind === 'bubbles' ? (n.threads ?? 0) : null;
    case 'files': return n.kind === 'threads' ? (n.files ?? 0) : null;
    case 'text': return n.kind === 'threads' ? (n.words ?? 0) : null;
    case 'people': return n.people ?? 0;
    case 'due': {
      if (!n.due) return null;
      const days = (Date.parse(`${n.due.slice(0, 10)}T23:59:59`) - now.getTime()) / DAY;
      return Number.isNaN(days) ? null : Math.max(0, 30 - Math.min(30, Math.max(-30, days)));
    }
  }
}

function categoryOf(n: Encodable, by: ColorBy): string {
  return by === 'project' ? n.project : by === 'team' ? (n.teamName || n.team) : by === 'tag' ? (n.tags?.[1] ?? '') : '';
}

function sphereOf(n: Encodable, by: ColorBy, now: Date, cats: Map<string, number>): Sphere {
  switch (by) {
    case 'state': return STATE_SPHERE[n.life] ?? STATE_SPHERE.hot;
    case 'priority': return PRIORITY[n.priority] ?? NONE(t('No priority'));
    case 'project': return n.project ? categorical(n.project, cats.get(n.project)!) : NONE(t('No project'));
    case 'team': { const tm = n.teamName || n.team; return tm ? categorical(tm, cats.get(tm)!) : NONE(t('No team')); }
    case 'tag': return n.tags?.[1] ? categorical(n.tags[1], cats.get(n.tags[1])!) : NONE(t('No second tag'));
    case 'due': { const s = dueStatus(n.due, now); return s === 'none' ? NONE(t('No date')) : DUE[s]; }
    case 'mine': return n.mine ? MINE.mine : (n.people ?? 0) > 0 ? MINE.others : NONE(t('No one on it'));
  }
}

function presetMatch(n: Encodable, p: Preset, deg: Map<string, number>, connected: number, now: Date): boolean {
  switch (p) {
    case 'mine': return !!n.mine;
    case 'urgent': return n.priority === 'P1' || n.priority === 'P2';
    case 'ownerless': return (n.people ?? 0) === 0;
    case 'due': { const s = dueStatus(n.due, now); return s === 'overdue' || s === 'week'; }
    case 'connected': return (deg.get(n.id) ?? 0) >= connected;
    case 'cold': return n.life === 'dormant' || n.life === 'rip';
  }
}

const fold = (s: string) => s.normalize('NFD').replace(/\p{Diacritic}/gu, '').toLowerCase();

export type Look = {
  size: number; sphere: Sphere; match: boolean;
  /** how present it is, 0..1 (the Dump's fading items); absent is 1 */
  fade?: number;
};
export type Legend = { size: string; colors: Sphere[]; filtered: number; total: number };

/** What is drawn for each point: its size (factor over the base radius, 0.6
 *  to 2), its sphere and whether it passes the filters. Filters combine with AND. */
export function encode(nodes: readonly Encodable[], links: readonly GraphLink[], enc: Encoding, now = new Date()) {
  const deg = degrees(links);
  // "Highly connected": the top quartile of those with any connection.
  const ds = [...nodes].map((n) => deg.get(n.id) ?? 0).filter((d) => d > 0).sort((a, b) => a - b);
  const connected = ds.length ? Math.max(2, ds[Math.floor(ds.length * 0.75)]) : Infinity;
  // Each chosen measure is scaled 0 to 1 across the visible points and they add
  // up; the total over the number of measures gives the size. Those that do not
  // apply at this level do not count.
  const level = nodes[0]?.kind ?? 'bubbles';
  const active = enc.size.filter((k) => k !== 'uniform' && sizeApplies(k, level));
  const scales = active.map((k) => {
    const raw = new Map(nodes.map((n) => [n.id, measure(n, k, deg, now)]));
    const vs = [...raw.values()].filter((v): v is number => v !== null);
    return { raw, lo: Math.min(...vs), hi: Math.max(...vs) };
  });
  const sizeOf = (id: string) => {
    if (!active.length) return 1;
    let sum = 0, any = false;
    for (const { raw, lo, hi } of scales) {
      const v = raw.get(id);
      if (v === null || v === undefined || !Number.isFinite(lo)) continue;
      any = true;
      sum += hi === lo ? 0.5 : (v - lo) / (hi - lo);
    }
    // Area proportional to the measure: the radius goes with the square root.
    return any ? 0.7 + 1.3 * Math.sqrt(sum / active.length) : 0.8;
  };
  const cats = new Map([...new Set(nodes.map((n) => categoryOf(n, enc.color)).filter(Boolean))].sort((a, b) => a.localeCompare(b)).map((name, i) => [name, i]));
  const text = fold(enc.text.trim());
  const looks = new Map<string, Look>();
  const used = new Map<string, Sphere>();
  let filtered = 0;
  for (const n of nodes) {
    const size = sizeOf(n.id);
    const sphere = sphereOf(n, enc.color, now, cats);
    used.set(sphere.key, sphere);
    const hay = text ? fold([n.name, n.project, n.bubbleName ?? '', ...(n.tags ?? [])].join(' ')) : '';
    const match = enc.presets.every((p) => presetMatch(n, p, deg, connected, now)) && (!text || hay.includes(text));
    if (match) filtered++;
    looks.set(n.id, { size, sphere, match });
  }
  const order = (s: Sphere) => (s.key === 'none' ? 1 : 0);
  const legend: Legend = {
    size: active.length ? t('Size: {measures}', { measures: active.map((k) => SIZE_LABELS[k]).join(' + ') }) + (active.includes('due') ? t(' (due date: closer or past, bigger)') : '') : '',
    colors: [...used.values()].sort((a, b) => order(a) - order(b) || a.label.localeCompare(b.label)).slice(0, 12),
    filtered, total: nodes.length,
  };
  return { looks, legend };
}

/** Reads a saved encoding without trusting it. */
export function readEncoding(raw: unknown): Encoding {
  const v = (raw && typeof raw === 'object' ? raw : {}) as Partial<Encoding>;
  return {
    // It used to be a single measure (a string): read it as a list of one.
    size: (() => {
      const list = (Array.isArray(v.size) ? v.size : typeof v.size === 'string' ? [v.size] : []).filter((k): k is SizeBy => typeof k === 'string' && k in SIZE_LABELS);
      return !list.length || list.includes('uniform') ? ['uniform'] : [...new Set(list)];
    })(),
    color: v.color && v.color in COLOR_LABELS ? v.color : 'state',
    presets: Array.isArray(v.presets) ? v.presets.filter((p): p is Preset => p in PRESET_LABELS) : [],
    text: typeof v.text === 'string' ? v.text.slice(0, 80) : '',
    mode: v.mode === 'hide' ? 'hide' : 'dim',
  };
}
