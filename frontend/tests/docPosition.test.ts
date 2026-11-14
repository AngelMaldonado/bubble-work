import { expect, test } from 'bun:test';
import { lineAt, topOf, type Block } from '../src/lib/docPosition';

// A heading on line 1 (40 px), a paragraph from line 3 to 6 (100 px) and a
// list on line 8 (60 px), stacked from y = 0.
const blocks: Block[] = [
  { line: 1, top: 0, height: 40 },
  { line: 3, top: 50, height: 100 },
  { line: 8, top: 160, height: 60 },
];

test('at the edge of a block, its line', () => {
  expect(lineAt(blocks, 0)).toBe(1);
  expect(lineAt(blocks, 50)).toBe(3);
  expect(lineAt(blocks, 45)).toBe(3); // in the gap between two: the one below
});
test('halfway down a block, proportional up to the next one', () => {
  expect(lineAt(blocks, 100)).toBe(5.5);
});
test('past the end, the last marked line', () => {
  expect(lineAt(blocks, 999)).toBe(8);
});
test('line to position and back lands in the same place', () => {
  expect(topOf(blocks, 3)).toBe(50);
  expect(topOf(blocks, 5.5)).toBe(100);
  expect(lineAt(blocks, topOf(blocks, 5.5)!)).toBe(5.5);
  expect(topOf(blocks, 0)).toBe(0);
});
test('without marks there is no mapping', () => {
  expect(lineAt([], 10)).toBeNull();
  expect(topOf([], 3)).toBeNull();
});
