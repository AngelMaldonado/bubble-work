import { expect, test } from 'bun:test';
import type { Artifact, ForYouItem, GrillSession } from '../src/lib/api';
import { brainFeed } from '../src/lib/brain';
import { activeEntries, artifactRights, askedBy, askedTo, askersOf, entryKey, forYouKey, forYouList } from '../src/lib/forYou';

const ana = { id: 'ana', name: 'Ana', avatar: 'ana.png', avatar_url: 'https://x/ana.png' };
const bea = { id: 'bea', name: 'Bea' };
const item = (kind: ForYouItem['kind'], id: string, from: ForYouItem['from'] = null): ForYouItem => ({
  kind, id, title: id, url: `/x/${id}`, from, unanswered: 1, total: 2, watched: false, at: '2026-12-01T10:00:00Z',
});
const artifact = (id: string, extra: Partial<Artifact> = {}): Artifact => ({
  id, kind: 'grill', status: 'open', title: id, creator: 'me', touched_at: '2026-12-01 10:00:00.000Z', pinned: false,
  live: false, watched: false, total: 2, answered: 1, waiting: 1, ...extra,
});
const session = (id: string): GrillSession => ({
  id, mode: 'plan', team: 't', title: id, created: '2026-12-01 09:00:00.000Z', updated: '2026-12-01 09:00:00.000Z',
  status: 'idle', error: '', boxes: 0, spec: false,
});

test('the server answer is narrowed, never thrown on', () => {
  expect(forYouList(null)).toEqual([]);
  expect(forYouList({ message: 'Not found.' })).toEqual([]);
  const list = forYouList([
    { kind: 'grill', id: 'g1', title: 'Pick a DB', url: 'u', from: { ...ana, extra: 1 }, unanswered: 3, total: 5, watched: true, at: 'a' },
    { kind: 'grillme', id: 'c1', title: 'Plan', url: 'u', from: null, unanswered: 2, total: 2, watched: false, at: 'b' },
    { kind: 'other', id: 'x' }, { kind: 'grill' }, 'junk',
    { kind: 'grill', id: 'g2', from: { name: 'no id' }, unanswered: -1, total: 'lots' },
  ]);
  expect(list.map((i) => i.id)).toEqual(['g1', 'c1', 'g2']);
  expect(list[0]).toEqual({ kind: 'grill', id: 'g1', title: 'Pick a DB', url: 'u', from: ana, unanswered: 3, total: 5, watched: true, at: 'a' });
  expect(list[2]).toMatchObject({ from: null, unanswered: 0, total: 0, watched: false, title: '' });
});

test('a for-you item and its Brain entry share a key', () => {
  expect(forYouKey(item('grill', 'g1'))).toBe('artifact:g1');
  expect(forYouKey(item('grillme', 'c1'))).toBe('session:c1');
  const feed = brainFeed({
    thoughts: [], notes: [], reports: [],
    artifacts: [artifact('g1'), artifact('g2'), artifact('md', { kind: 'markdown' })],
    sessions: [session('c1'), session('c2')],
  });
  const active = activeEntries(feed.entries, [item('grill', 'g1'), item('grillme', 'c1'), item('grill', 'not in the Brain')]);
  expect([...active.keys()].sort()).toEqual(['artifact:g1', 'session:c1']);
  expect(feed.entries.filter((e) => active.has(entryKey(e))).every((e) => e.section === 'grills')).toBe(true);
  expect(activeEntries(feed.entries, []).size).toBe(0);
});

test('askers: one face per person, newest grill first, at most three and the rest counted', () => {
  const people = ['p1', 'p2', 'p3', 'p4', 'p5'].map((id) => ({ id, name: id }));
  const items = [
    item('grillme', 'c1'), item('grill', 'mine'),
    item('grill', 'a', people[0]), item('grill', 'b', people[1]), item('grill', 'a-older', people[0]),
    item('grill', 'c', people[2]), item('grill', 'd', people[3]), item('grill', 'e', people[4]),
  ];
  const out = askersOf(items);
  expect(out.shown.map((s) => [s.person.id, s.item.id])).toEqual([['p1', 'a'], ['p2', 'b'], ['p3', 'c']]);
  expect(out.more).toBe(2);
  expect(askersOf([item('grill', 'mine')])).toEqual({ shown: [], more: 0 });
});

test('who asked whom: the addressee sees the requester, the creator sees the addressee', () => {
  const addressed = artifact('g', { creator: 'ana', for: { id: 'me', name: 'Me' }, from: ana });
  expect(askedBy(addressed, 'me')).toEqual(ana);
  expect(askedTo(addressed, 'me')).toBeNull();
  const mine = artifact('g', { creator: 'me', for: bea, from: { id: 'me', name: 'Me' } });
  expect(askedBy(mine, 'me')).toBeNull();
  expect(askedTo(mine, 'me')).toEqual(bea);
  // Not addressed, addressed to oneself, or signed out: nobody.
  for (const a of [artifact('g'), artifact('g', { for: { id: 'me', name: 'Me' }, from: { id: 'me', name: 'Me' } })]) {
    expect(askedBy(a, 'me')).toBeNull();
    expect(askedTo(a, 'me')).toBeNull();
  }
  expect(askedBy(addressed, undefined)).toBeNull();
});

test('only the creator deletes or pins an addressed grill; elsewhere the old rule holds', () => {
  const addressed = artifact('g', { creator: 'ana', for: { id: 'me', name: 'Me' }, from: ana });
  expect(artifactRights(addressed, { id: 'me', role: 'lead' })).toEqual({ remove: false, pin: false });
  expect(artifactRights(addressed, { id: 'ana' })).toEqual({ remove: true, pin: true });
  expect(artifactRights(artifact('g', { creator: 'ana' }), { id: 'me', role: 'lead' })).toEqual({ remove: true, pin: true });
  expect(artifactRights(artifact('g', { creator: 'ana' }), { id: 'me' })).toEqual({ remove: false, pin: true });
  expect(artifactRights(artifact('g'), { id: 'me' })).toEqual({ remove: true, pin: true });
});
