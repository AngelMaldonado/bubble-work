import { expect, test } from 'bun:test';
import { addHoliday, toggleDay, upcoming } from '../src/lib/checkout';

test('working days switch, stay in order, never none', () => {
  expect(toggleDay([1, 2, 3, 4, 5], 6)).toEqual([1, 2, 3, 4, 5, 6]);
  expect(toggleDay([1, 3], 1)).toEqual([3]);
  expect(toggleDay([3], 3)).toEqual([3]);
});

test('holidays: no repeats, in order, only days', () => {
  expect(addHoliday(['2026-12-25'], '2026-12-24')).toEqual(['2026-12-24', '2026-12-25']);
  expect(addHoliday(['2026-12-25'], '2026-12-25')).toEqual(['2026-12-25']);
  expect(addHoliday([], '')).toEqual([]);
  expect(upcoming(['2026-01-01', '2026-12-25', '2026-12-04'], '2026-12-04')).toEqual(['2026-12-04', '2026-12-25']);
});
