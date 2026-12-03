// The opt-in places of the left column (the Dump among them): off until the person turns them on,
// kept in the column's order, and nothing unknown survives a read.
import { afterAll, beforeAll, expect, test } from 'bun:test';

(globalThis as Record<string, unknown>).$state = <T>(v: T) => v;
// `api` reads localStorage when it is built; restored afterwards, by descriptor
// (another file may have left it read-only).
const prevLocalStorage = Object.getOwnPropertyDescriptor(globalThis, 'localStorage');
Object.defineProperty(globalThis, 'localStorage', {
  configurable: true,
  writable: true,
  value: { getItem: () => null, setItem: () => {}, removeItem: () => {} },
});

let sidebar: typeof import('../src/lib/sidebar.svelte')['sidebar'];
let api: typeof import('../src/lib/api')['api'];
const writes: unknown[] = [];
const saved: Record<string, PropertyDescriptor | undefined> = {};

beforeAll(async () => {
  ({ sidebar } = await import('../src/lib/sidebar.svelte'));
  ({ api } = await import('../src/lib/api'));
  const a = api as unknown as Record<string, unknown>;
  for (const k of ['setPrefs', 'me']) saved[k] = Object.getOwnPropertyDescriptor(a, k);
  a.setPrefs = async (p: unknown) => void writes.push(p);
  a.me = { id: 'ana', email: 'a@x', role: 'member' };
});

afterAll(() => {
  const a = api as unknown as Record<string, unknown>;
  for (const [k, d] of Object.entries(saved)) {
    if (d) Object.defineProperty(a, k, d);
    else delete a[k];
  }
  if (prevLocalStorage) Object.defineProperty(globalThis, 'localStorage', prevLocalStorage);
  else delete (globalThis as Record<string, unknown>).localStorage;
});

test('nothing optional shows before the person chooses', () => {
  sidebar.take('ana', undefined);
  expect(sidebar.shows('planner')).toBe(false);
  expect(sidebar.shows('flow')).toBe(false);
});

test('unknown ids are dropped on read', () => {
  sidebar.take('ana', ['flow', 'all', 'nonsense']);
  expect(sidebar.on).toEqual(['flow']);
});

test('turning places on keeps the column order and saves it', async () => {
  sidebar.take('ana', []);
  await sidebar.set('inventory', true);
  await sidebar.set('planner', true);
  expect(sidebar.on).toEqual(['planner', 'inventory']);
  await sidebar.set('inventory', false);
  expect(sidebar.on).toEqual(['planner']);
  expect(writes.at(-1)).toEqual({ sidebar: ['planner'] });
});

test('the Dump is one of them: off until chosen, first in the column', async () => {
  sidebar.take('ana', []);
  expect(sidebar.shows('dump')).toBe(false);
  await sidebar.set('flow', true);
  await sidebar.set('dump', true);
  expect(sidebar.on).toEqual(['dump', 'flow']);
  expect(writes.at(-1)).toEqual({ sidebar: ['dump', 'flow'] });
  sidebar.take('ana', ['dump']);
  expect(sidebar.shows('dump')).toBe(true);
});
