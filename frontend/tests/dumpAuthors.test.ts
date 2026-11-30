import { expect, test } from 'bun:test';
import { APP_SOURCE, authorsOf, byAuthor, bySource, sourcesOf, UNKNOWN_SENDER } from '../src/lib/dumpAuthors';

const notes = [
  { id: '1', by: 'ana', byName: 'Ana' },
  { id: '2', by: 'me', byName: 'you' },
  { id: '3', by: 'beto', byName: 'Beto' },
  { id: '4', by: 'ana', byName: 'Ana' },
  // From a number nobody linked: signed by the channel's owner (ana), but not hers.
  { id: '5', by: 'ana', unknown: true },
];

test('the filter lists each sender once, without the viewer, the unknown last', () => {
  expect(authorsOf(notes, 'me')).toEqual([
    { id: 'ana', name: 'Ana', n: 2 },
    { id: 'beto', name: 'Beto', n: 1 },
    { id: UNKNOWN_SENDER, name: '', n: 1 },
  ]);
});

test('mine, a person, or nobody linked', () => {
  expect(byAuthor(notes, '', 'me').map((n) => n.id)).toEqual(['1', '2', '3', '4', '5']);
  expect(byAuthor(notes, 'mine', 'me').map((n) => n.id)).toEqual(['2']);
  // The channel owner's own items do not include what they merely signed.
  expect(byAuthor(notes, 'ana', 'me').map((n) => n.id)).toEqual(['1', '4']);
  expect(byAuthor(notes, UNKNOWN_SENDER, 'me').map((n) => n.id)).toEqual(['5']);
});

test('sources: the app first, then each channel once; filtering by one', () => {
  const items = [{ source: 'whatsapp' }, {}, { source: '' }, { source: 'github' }, { source: 'whatsapp' }];
  expect(sourcesOf(items)).toEqual([
    { id: APP_SOURCE, n: 2 },
    { id: 'github', n: 1 },
    { id: 'whatsapp', n: 2 },
  ]);
  expect(bySource(items, '')).toHaveLength(5);
  expect(bySource(items, APP_SOURCE)).toHaveLength(2);
  expect(bySource(items, 'whatsapp')).toHaveLength(2);
});
