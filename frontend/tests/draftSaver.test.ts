import { expect, test } from 'bun:test';

import { draftSaver, refused } from '../src/lib/draftSaver';

const sleep = (ms: number) => new Promise((r) => setTimeout(r, ms));

/** A write that records what reached the server and how many were out at once. */
function server(opts: { ms?: number; fail?: (v: number) => unknown } = {}) {
  const got: number[] = [];
  let out = 0, most = 0;
  const write = async (v: number) => {
    out++;
    most = Math.max(most, out);
    await sleep(opts.ms ?? 1);
    out--;
    const err = opts.fail?.(v);
    if (err) throw err;
    got.push(v);
  };
  return { got, write, most: () => most };
}

test('a burst of changes is one write, of the last value', async () => {
  const s = server();
  const save = draftSaver(s.write, { delay: 10 });
  save.set(1);
  save.set(2);
  save.set(3);
  expect(s.got).toEqual([]);
  await sleep(40);
  expect(s.got).toEqual([3]);
});

test('one write at a time, and the latest value wins', async () => {
  const s = server({ ms: 20 });
  const save = draftSaver(s.write, { delay: 1 });
  save.set(1);
  await sleep(5); // 1 is being written
  save.set(2);
  save.set(3);
  await save.flush();
  expect(s.got).toEqual([1, 3]);
  expect(s.most()).toBe(1);
});

test('a failed write is tried again, with whatever is newest', async () => {
  let down = true;
  const s = server({ fail: () => (down ? new Error('offline') : null) });
  const save = draftSaver(s.write, { delay: 1, retry: 10 });
  save.set(1);
  await sleep(5);
  expect(s.got).toEqual([]);
  save.set(2); // changed while it was failing
  down = false;
  await sleep(40);
  expect(s.got).toEqual([2]);
});

test('flush stops waiting on a server that keeps failing; the retry stays scheduled', async () => {
  let down = true;
  const s = server({ fail: () => (down ? new Error('offline') : null) });
  const save = draftSaver(s.write, { delay: 1000, retry: 10 });
  save.set(7);
  await save.flush();
  expect(s.got).toEqual([]);
  down = false;
  await sleep(40);
  expect(s.got).toEqual([7]);
});

test('a refused value is not tried again', async () => {
  let calls = 0;
  const save = draftSaver(async () => { calls++; throw new Error('400'); }, { delay: 1, retry: 5, giveUp: () => true });
  save.set(1);
  await sleep(40);
  expect(calls).toBe(1);
});

test('what the server already has is not written again', async () => {
  const s = server();
  const save = draftSaver<unknown>(async (v) => s.write(v as number), { delay: 1 });
  save.known(4);
  save.set(4);
  await save.flush();
  expect(s.got).toEqual([]);
  save.set(5);
  save.set(4); // changed back before 5 went out: still nothing to write
  await save.flush();
  expect(s.got).toEqual([]);
});

test('refused: what the server meant, not what went wrong on the way', () => {
  expect(refused({ status: 400 })).toBe(true);
  expect(refused({ status: 404 })).toBe(true);
  expect(refused({ status: 408 })).toBe(false);
  expect(refused({ status: 429 })).toBe(false);
  expect(refused({ status: 502 })).toBe(false);
  expect(refused(new TypeError('Failed to fetch'))).toBe(false);
  expect(refused(null)).toBe(false);
});

test('flush writes now; cancel forgets what is pending', async () => {
  const s = server();
  const save = draftSaver(s.write, { delay: 1000 });
  save.set(1);
  await save.flush();
  expect(s.got).toEqual([1]);
  save.set(2);
  save.cancel();
  await sleep(10);
  await save.flush();
  expect(s.got).toEqual([1]);
});
