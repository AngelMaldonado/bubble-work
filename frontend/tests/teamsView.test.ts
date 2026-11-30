// «All teams»: a view that merges the shared teams one belongs to. Personal
// teams stay out (their own included), it never goes into `prefs.team`, and
// entering a team leaves the view.
import { afterAll, beforeAll, beforeEach, describe, expect, test } from 'bun:test';

// Via the descriptor, not by assignment: another test file may have left
// `localStorage` as a read-only property, and an assignment then fails depending
// on the order bun runs the files in (on Linux it is not alphabetical).
const prevLocalStorage = Object.getOwnPropertyDescriptor(globalThis, 'localStorage');
// The store uses runes; outside the Svelte compiler, `$state` is the value.
(globalThis as Record<string, unknown>).$state = <T>(v: T) => v;
const store = new Map<string, string>();
Object.defineProperty(globalThis, 'localStorage', {
  configurable: true,
  writable: true,
  value: {
    getItem: (k: string) => store.get(k) ?? null,
    setItem: (k: string, v: string) => void store.set(k, v),
    removeItem: (k: string) => void store.delete(k),
  },
});

type Mod = typeof import('../src/lib/teams.svelte');
let teams: Mod['teams'];
let api: typeof import('../src/lib/api')['api'];
const prefsWrites: unknown[] = [];
// `api` is a singleton other test files use: it is restored as it was.
const saved: Record<string, unknown> = {};

const TEAMS = [
  { id: 'ti', name: 'TI', personal: false, role: 'lead' as const, implicit: true },
  { id: 'ops', name: 'Operaciones', personal: false, role: 'lead' as const, implicit: true },
  { id: 'mine', name: 'Personal · Carol', personal: true, owner: 'carol', role: 'lead' as const },
];

beforeAll(async () => {
  ({ teams } = await import('../src/lib/teams.svelte'));
  ({ api } = await import('../src/lib/api'));
  const a = api as unknown as Record<string, unknown>;
  for (const k of ['teams', 'prefs', 'setPrefs', 'me']) saved[k] = Object.getOwnPropertyDescriptor(a, k);
  a.teams = async () => ({ teams: TEAMS, default: 'ti' });
  a.prefs = async () => ({ team: 'ops' });
  a.setPrefs = async (p: unknown) => void prefsWrites.push(p);
});

afterAll(() => {
  const a = api as unknown as Record<string, unknown>;
  for (const [k, d] of Object.entries(saved)) {
    if (d) Object.defineProperty(a, k, d as PropertyDescriptor);
    else delete a[k];
  }
  if (prevLocalStorage) Object.defineProperty(globalThis, 'localStorage', prevLocalStorage);
  else delete (globalThis as Record<string, unknown>).localStorage;
});

beforeEach(async () => {
  store.clear();
  prefsWrites.length = 0;
  (api as unknown as { me: unknown }).me = { id: 'carol', email: 'c@x', role: 'lead' };
  await teams.load();
});

describe('All teams', () => {
  test('is offered to a global lead with two shared teams', () => {
    expect(teams.canAll).toBe(true);
    expect(teams.sharedTeams.map((t) => t.id)).toEqual(['ti', 'ops']);
  });

  test('is offered to a member in two shared teams, and keeps what they were invited to', async () => {
    (api as unknown as { me: unknown }).me = { id: 'bob', email: 'b@x', role: 'member' };
    await teams.load();
    teams.showAll(true);
    expect(teams.canAll).toBe(true);
    expect(teams.viewing).toBe(true);
    expect(teams.inScope({ team: 'ti' })).toBe(true);
    // a team missing from a member's list is a project they were invited to
    expect(teams.inScope({ team: 'elsewhere' })).toBe(true);
  });

  test('is not offered with only one shared team', async () => {
    const a = api as unknown as Record<string, unknown>;
    const before = a.teams;
    a.teams = async () => ({ teams: [TEAMS[0], TEAMS[2]], default: 'ti' });
    (api as unknown as { me: unknown }).me = { id: 'bob', email: 'b@x', role: 'member' };
    await teams.load();
    teams.showAll(true);
    expect(teams.canAll).toBe(false);
    expect(teams.viewing).toBe(false);
    a.teams = before;
  });

  test('merges the shared teams and leaves personal ones out, their own included', () => {
    teams.showAll(true);
    expect(teams.inScope({ team: 'ti' })).toBe(true);
    expect(teams.inScope({ team: 'ops' })).toBe(true);
    expect(teams.inScope({ team: 'mine' })).toBe(false);
    // a team missing from a global lead's list is someone else's personal team
    expect(teams.inScope({ team: 'personal-de-gina' })).toBe(false);
    expect(teams.inScope({})).toBe(true);
    expect(teams.inView('ops')).toBe(true);
    expect(teams.inView('mine')).toBe(false);
    expect(teams.inView(undefined)).toBe(false);
  });

  test('outside the view, only the chosen team and what was shared from another', () => {
    expect(teams.current).toBe('ops');
    expect(teams.inScope({ team: 'ops' })).toBe(true);
    expect(teams.inScope({ team: 'ti' })).toBe(false);
    expect(teams.inScope({ team: 'mine' })).toBe(false);
    expect(teams.inScope({ team: 'personal-de-gina' })).toBe(true);
    expect(teams.inView('ops')).toBe(true);
    expect(teams.inView('ti')).toBe(false);
  });

  test('never goes into prefs.team, and is remembered separately per person', async () => {
    teams.showAll(true);
    expect(prefsWrites).toEqual([]);
    expect(teams.current).toBe('ops');
    expect(store.get('bw.team-view.carol')).toBe('all');
    await teams.load();
    expect(teams.viewing).toBe(true);
  });

  test('picking where new items go keeps the view open', async () => {
    teams.showAll(true);
    await teams.pick('ti');
    expect(teams.viewing).toBe(true);
    expect(teams.current).toBe('ti');
    expect(prefsWrites).toEqual([{ team: 'ti' }]);
  });

  test('entering a team leaves the view, even the one that was already current', async () => {
    teams.showAll(true);
    await teams.set('ops');
    expect(teams.viewing).toBe(false);
    expect(prefsWrites).toEqual([]);
    teams.showAll(true);
    await teams.set('ti');
    expect(teams.viewing).toBe(false);
    expect(prefsWrites).toEqual([{ team: 'ti' }]);
  });
});
