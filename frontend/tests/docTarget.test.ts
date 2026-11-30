import { expect, test } from 'bun:test';
import { DocBases, docKey, splitDocKey } from '../src/lib/docTarget';

test('a key goes back to its workspace and path, slashes and all', () => {
  expect(splitDocKey(docKey('ws1', 'threads/8-x/notes.md'))).toEqual({ workspace: 'ws1', path: 'threads/8-x/notes.md' });
  expect(splitDocKey('')).toBeNull();
  expect(splitDocKey('ws1/')).toBeNull();
  expect(splitDocKey('/threads/8-x.md')).toBeNull();
});

test('a text read from a page is written to that page, with its own hash', () => {
  const bases = new DocBases();
  bases.seen({ workspace: 'ws1', path: 'threads/8-x/notes.md', hash: 'page-hash' });
  // The thread's own document is opened while the page's text still travels.
  bases.seen({ workspace: 'ws1', path: 'threads/8-x.md', hash: 'main-hash' });
  expect(bases.target(docKey('ws1', 'threads/8-x/notes.md'))).toEqual({
    workspace: 'ws1',
    path: 'threads/8-x/notes.md',
    base: 'page-hash',
  });
});

test('a document never read here is never written', () => {
  const bases = new DocBases();
  bases.seen({ workspace: 'ws1', path: 'threads/8-x.md', hash: 'main-hash' });
  expect(bases.target(docKey('ws1', 'threads/8-x/notes.md'))).toBeNull();
  expect(bases.target('')).toBeNull();
});

test('the hash follows the last write', () => {
  const bases = new DocBases();
  bases.seen({ workspace: 'ws1', path: 'docs/a.md', hash: 'h1' });
  bases.seen({ workspace: 'ws1', path: 'docs/a.md', hash: 'h2' });
  expect(bases.target(docKey('ws1', 'docs/a.md'))?.base).toBe('h2');
});
