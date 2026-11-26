// The pure heart of `resource()`: only the newest read lands, and a failure is
// an outcome (its message), never a throw.
import { afterAll, beforeAll, expect, test } from 'bun:test';

// `resource.svelte.ts` reaches `api` through `live`, and `api` reads
// localStorage when it is built; restored afterwards, by descriptor (another
// file may have left it read-only).
const prevLocalStorage = Object.getOwnPropertyDescriptor(globalThis, 'localStorage');
let Sequence: typeof import('../src/lib/resource.svelte')['Sequence'];
let errorText: typeof import('../src/lib/resource.svelte')['errorText'];

beforeAll(async () => {
  Object.defineProperty(globalThis, 'localStorage', {
    configurable: true,
    writable: true,
    value: { getItem: () => null, setItem: () => {}, removeItem: () => {} },
  });
  ({ Sequence, errorText } = await import('../src/lib/resource.svelte'));
});
afterAll(() => {
  if (prevLocalStorage) Object.defineProperty(globalThis, 'localStorage', prevLocalStorage);
  else delete (globalThis as Record<string, unknown>).localStorage;
});

/** A promise settled by hand. */
function later<T>() {
  let resolve!: (v: T) => void, reject!: (e: unknown) => void;
  const promise = new Promise<T>((res, rej) => { resolve = res; reject = rej; });
  return { promise, resolve, reject };
}

test('an older answer that arrives last is dropped', async () => {
  const seq = new Sequence();
  const seen: unknown[] = [];
  const slow = later<string>(), fast = later<string>();
  const a = seq.run(() => slow.promise, (o) => seen.push(o));
  const b = seq.run(() => fast.promise, (o) => seen.push(o));
  fast.resolve('new');
  slow.resolve('old');
  expect(await b).toBe(true);
  expect(await a).toBe(false);
  expect(seen).toEqual([{ ok: true, value: 'new' }]);
});

test('drop() discards every read in flight', async () => {
  const seq = new Sequence();
  const seen: unknown[] = [];
  const p = later<number>();
  const run = seq.run(() => p.promise, (o) => seen.push(o));
  seq.drop();
  p.resolve(1);
  expect(await run).toBe(false);
  expect(seen).toEqual([]);
  // A read started after the drop lands as usual.
  expect(await seq.run(async () => 2, (o) => seen.push(o))).toBe(true);
  expect(seen).toEqual([{ ok: true, value: 2 }]);
});

test('a failure becomes its message, sync or async, and never throws', async () => {
  const seq = new Sequence();
  const seen: unknown[] = [];
  await seq.run(() => Promise.reject(new Error('down')), (o) => seen.push(o));
  await seq.run(() => { throw new Error('at once'); }, (o) => seen.push(o));
  expect(seen).toEqual([{ ok: false, error: 'down' }, { ok: false, error: 'at once' }]);
});

test('a stale failure does not overwrite a newer success', async () => {
  const seq = new Sequence();
  const seen: unknown[] = [];
  const slow = later<string>();
  const a = seq.run(() => slow.promise, (o) => seen.push(o));
  await seq.run(async () => 'ok', (o) => seen.push(o));
  slow.reject(new Error('late'));
  expect(await a).toBe(false);
  expect(seen).toEqual([{ ok: true, value: 'ok' }]);
});


test('errorText: the message, else something readable', () => {
  expect(errorText(new Error('boom'))).toBe('boom');
  expect(errorText(new TypeError(''))).toBe('TypeError');
  expect(errorText('plain')).toBe('plain');
  expect(errorText(42)).toBe('42');
});
