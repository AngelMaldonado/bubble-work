import { describe, expect, test } from 'bun:test';
import { fitTabs } from '../src/lib/tabsFit';

const keys = ['a', 'b', 'c', 'd', 'e'];
const widths = [100, 100, 100, 100, 100];

describe('fitTabs', () => {
  test('all shown when they fit, no «…»', () => {
    expect(fitTabs(keys, widths, 600, 40, 4, 'a', 20)).toEqual(keys);
  });

  test('what fits next to the «…» tile', () => {
    // 40 + 4+100 + 4+100 + 4+100 = 352 ≤ 360; a fourth would be 456
    expect(fitTabs(keys, widths, 360, 40, 4, 'a', 20)).toEqual(['a', 'b', 'c']);
  });

  test('a hidden chosen tab goes in the tile, which grows: the row keeps its order', () => {
    // tile 100+20 = 120; 120 + 4+100 + 4+100 = 328 ≤ 360; a third would be 432
    expect(fitTabs(keys, widths, 360, 40, 4, 'e', 20)).toEqual(['a', 'b']);
  });

  test('at least one tab beside the bare tile, even with no room', () => {
    expect(fitTabs(keys, widths, 10, 40, 4, 'a', 20)).toEqual(['a']);
  });

  test('with no room and a hidden choice, only the tile holding it', () => {
    expect(fitTabs(keys, widths, 10, 40, 4, 'd', 20)).toEqual([]);
  });
});
