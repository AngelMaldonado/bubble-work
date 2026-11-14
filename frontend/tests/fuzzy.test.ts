import { expect, test } from 'bun:test';
import { match } from '../src/lib/fuzzy';

test('text that grows when folded does not crash', () => {
  // Hangul decomposes into jamo: the folded text is longer than the original.
  // «가가가» is 3 letters, 6 once folded: the third vowel lands at 5, past the original.
  expect(() => match('\u1161\u1161\u1161', '가가가')).not.toThrow();
  expect(match('\u1161\u1161\u1161', '가가가')).not.toBeNull();
});

test('text in NFD (decomposed accents) is still found', () => {
  expect(match('cafe', 'cafe\u0301 con leche')).not.toBeNull();
});
