// The demo bubble's state and its hook into every API call. Development only:
// main.ts imports this under `vite dev`, and a build never does.
//
// Two layers, real first:
//   - REAL: look as another person (a team lead, a member, a member of two
//     teams, a newcomer), switch a team's features, turn on the demo AI and run
//     the Watcher. The dev server does it (internal/devdemo, BUBBLE_DEV_DEMO=1),
//     always as the person in .env (the "home" token), whoever the app is
//     signed in as.
//   - OVERRIDES: what real data reaches slowly or not at all: the AI head at any
//     level, a Watcher adjustment, a wrap-up in any personality, lead summaries,
//     a slow or failing server. Kept in localStorage; changing one reloads the
//     page, so every screen reads it from its first request.
import { api, ApiError, devHook, type FuryLevel, type LeadSummary, type MemberWrapUp, type Soul, type WatcherNote } from './api';
import { t } from './i18n';
import { teams } from './teams.svelte';

const KEY = 'bubble.demo';
const HOME = 'bubble.demo.home';
const AS = 'bubble.demo.as';
const TOKEN = 'bubble.token';

export type Overrides = {
  /** the AI head's level, whatever the rules say */
  fury?: 0 | 1 | 2 | 3;
  /** the Watcher's say on me: none, or an adjustment */
  watcher?: 'none' | 1 | -1;
  /** my wrap-up, written in this style of the catalogue */
  style?: string;
  /** lead summaries even when none was written */
  leads?: boolean;
  /** seconds every request waits; -1 never answers */
  slow?: number;
  /** every request fails like this */
  fail?: 'errors' | 'offline';
  /** the Dumper's avatar, whatever it is really doing */
  dumper?: 'working' | 'asleep' | 'error';
  /** the Watcher's avatar, likewise */
  watcherMood?: 'working' | 'asleep' | 'error';
};

function read<T>(key: string, fallback: T): T {
  try {
    const v = localStorage.getItem(key);
    return v ? (JSON.parse(v) as T) : fallback;
  } catch {
    return fallback;
  }
}

export const demo = $state({
  o: read<Overrides>(KEY, {}),
  /** whom the app is signed in as, when it is not you */
  as: (() => { try { return localStorage.getItem(AS) ?? ''; } catch { return ''; } })(),
});

/** How many overrides are on: the bubble's badge. */
export const active = () => Object.values(demo.o).filter((v) => v !== undefined).length;

/** Sets (or, with undefined, clears) overrides, and reloads. */
export function override(patch: Overrides) {
  const next = { ...demo.o, ...patch };
  for (const k of Object.keys(next) as (keyof Overrides)[]) if (next[k] === undefined) delete next[k];
  try { localStorage.setItem(KEY, JSON.stringify(next)); } catch { /* private mode */ }
  location.reload();
}

export function clearOverrides() {
  try { localStorage.removeItem(KEY); } catch { /* private mode */ }
  location.reload();
}

/** The token of the person in .env: what every demo route is called with. */
function home() {
  try { return localStorage.getItem(HOME) || localStorage.getItem(TOKEN) || ''; } catch { return api.token; }
}

/** A call to the dev server's demo kit, as yourself. */
export async function dev<T>(path: string, body?: unknown): Promise<T> {
  const res = await fetch(path, {
    method: body === undefined ? 'GET' : 'POST',
    headers: { Authorization: home(), 'Content-Type': 'application/json' },
    body: body === undefined ? undefined : JSON.stringify(body),
  });
  const out = await res.json().catch(() => ({}));
  if (!res.ok) throw new ApiError(out?.message || `HTTP ${res.status}`, res.status);
  return out as T;
}

/** Look at the app as one of the demo people: the page starts over as them. */
export async function lookAs(key: string, team = '') {
  const r = await dev<{ token: string; name: string }>('/api/dev/demo/persona', { key, team });
  try {
    if (!localStorage.getItem(HOME)) localStorage.setItem(HOME, localStorage.getItem(TOKEN) ?? '');
    localStorage.setItem(TOKEN, r.token);
    localStorage.setItem(AS, r.name);
  } catch { /* private mode */ }
  location.assign('/');
}

/** Back to yourself. */
export function backHome() {
  try {
    const mine = localStorage.getItem(HOME);
    if (mine) localStorage.setItem(TOKEN, mine);
    localStorage.removeItem(HOME);
    localStorage.removeItem(AS);
  } catch { /* private mode */ }
  location.assign('/');
}

// ---- the hook ----

/** Never slowed nor failed: signing in, and the bubble's own routes. */
const spared = (path: string) => path.startsWith('/api/dev/') || path.startsWith('/api/collections/users/auth-');

let levels: FuryLevel[] | null = null;
let souls: Soul[] | null = null;

const FALLBACK: FuryLevel[] = [
  { level: 0, name: 'Zen', emoji: '😌', color: 'green', blink: false },
  { level: 1, name: 'Irritated', emoji: '😤', color: 'yellow', blink: false },
  { level: 2, name: 'Furious', emoji: '😡', color: 'red', blink: false },
  { level: 3, name: 'Unleashed', emoji: '🔥', color: 'red', blink: true },
];

async function levelOf(n: number): Promise<FuryLevel> {
  if (!levels) levels = await api.furyRules().then((r) => r.levels).catch(() => FALLBACK);
  return levels[n] ?? FALLBACK[n];
}

type MyFury = Awaited<ReturnType<typeof api.myFury>>;

async function furyMe(real: MyFury): Promise<MyFury> {
  const out: MyFury = { ...real, on: true };
  const o = demo.o;
  if (o.fury !== undefined) {
    out.level = await levelOf(o.fury);
    if (o.fury > 0 && !out.items.length) {
      out.items = [{
        kind: 'thread', id: 'demo', name: t('Demo: payments checkout'), workspace: 'demo', seq: 1,
        fury: { ...out.level, reasons: [{ rule: 'overdue', level: o.fury, text: t('overdue by 9 days · P1') }] },
      }];
    }
  }
  if (o.watcher === 'none') delete out.watcher;
  else if (o.watcher === 1 || o.watcher === -1) {
    const first = out.items.find((x) => x.kind === 'thread');
    const note: WatcherNote = {
      factor: o.watcher,
      reason: o.watcher > 0
        ? t('Payments has been in progress for two weeks and the document still lists open questions.')
        : t('The date moved, but everyone agreed to it and the work is on its way.'),
      team: teams.current ?? '', team_name: teams.team?.name ?? '', window_end: new Date().toISOString(),
      threads: first ? [{ ref: `${first.workspace}#${first.seq}`, workspace: first.workspace, seq: first.seq ?? 1, name: first.name }] : [],
    };
    out.watcher = note;
    if (o.fury === undefined) out.level = await levelOf(Math.min(3, Math.max(0, (real.level?.level ?? 0) + o.watcher)));
  }
  return out;
}

async function wrapUp(style: string): Promise<{ message: MemberWrapUp }> {
  if (!souls) souls = await api.watcherSouls().then((r) => r.souls).catch(() => []);
  const s = souls.find((x) => x.key === style) ?? souls[0];
  const now = new Date();
  const body = [
    s?.sample ?? '',
    '',
    `- ${t('Payments moved to review.')}`,
    `- ${t('Checkout is still blocked on the bank\'s sandbox.')}`,
    '',
    t('Next: get the sandbox keys today.'),
  ].join('\n');
  return { message: { body, teams: [teams.team?.name ?? 'Demo'], window_start: new Date(now.getTime() - 86_400_000).toISOString(), window_end: now.toISOString(), created: now.toISOString() } };
}

function leadSamples(real: { summaries: LeadSummary[] }) {
  if (real.summaries.length) return real;
  const now = new Date();
  const summaries = teams.list.filter((tm) => !tm.personal).slice(0, 3).map((tm) => ({
    team: tm.id, team_name: tm.name,
    window_start: new Date(now.getTime() - 86_400_000).toISOString(), window_end: now.toISOString(),
    body: `**${t('3 threads moved, 1 shipped.')}**\n\n- ${t('Payments is in review.')}\n- ${t('Refunds is planned and has not started: at risk in the cycle.')}\n\n${t('Who may need help: whoever holds Refunds.')}`,
  }));
  return { summaries };
}

devHook.run = async (path, init, go) => {
  const o = demo.o;
  if (spared(path)) return go();
  if (o.slow) await new Promise((done) => (o.slow! < 0 ? undefined : setTimeout(done, o.slow! * 1000)));
  if (o.fail === 'offline') throw new TypeError('Failed to fetch');
  if (o.fail === 'errors') throw new ApiError(t('Demo: the server failed (forced from the demo bubble).'), 500);
  const get = !init.method || init.method === 'GET';
  if (get && path === '/api/fury/me' && (o.fury !== undefined || o.watcher !== undefined)) return furyMe((await go()) as MyFury);
  if (get && path === '/api/watcher/me' && o.style) return wrapUp(o.style);
  if (get && path.startsWith('/api/watcher/leads') && o.leads) return leadSamples((await go()) as { summaries: LeadSummary[] });
  if (get && path.startsWith('/api/watcher/status') && o.watcherMood) {
    const real = (await go()) as Record<string, unknown>;
    return {
      ...real, on: true, working: o.watcherMood === 'working', failed: o.watcherMood === 'error',
      error: o.watcherMood === 'error' ? t('the proxy answered 401: invalid api key') : undefined,
    };
  }
  if (get && path.startsWith('/api/dumper/status') && o.dumper) {
    const real = (await go()) as Record<string, unknown>;
    return {
      ...real, on: true,
      working: o.dumper === 'working' ? 3 : 0,
      error: o.dumper === 'error' ? t('the proxy answered 401: invalid api key') : undefined,
      error_at: o.dumper === 'error' ? new Date().toISOString() : undefined,
    };
  }
  return go();
};
