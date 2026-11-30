import { expect, test } from 'bun:test';
import { dayInWeek, startOfWeek, validWeekStart, weekNumber } from '../src/lib/week';
const parts = (d: Date) => [d.getFullYear(), d.getMonth() + 1, d.getDate()];

test('the week start follows the chosen day', () => {
  const sat = new Date(2026, 9, 17); // Saturday 17 Oct 2026
  expect(parts(startOfWeek(sat, 1))).toEqual([2026, 10, 12]); // Monday
  expect(parts(startOfWeek(sat, 0))).toEqual([2026, 10, 11]); // Sunday
  expect(parts(startOfWeek(sat, 6))).toEqual([2026, 10, 17]); // Saturday: itself
  expect(dayInWeek(sat, 1)).toBe(5);
  expect(dayInWeek(sat, 0)).toBe(6);
  expect(dayInWeek(sat, 6)).toBe(0);
});

test('starting Monday, the week is the ISO 8601 one', () => {
  expect(weekNumber(new Date(2026, 9, 12), 1)).toBe(42);
  expect(weekNumber(new Date(2026, 0, 1), 1)).toBe(1); // Thursday: week 1
  expect(weekNumber(new Date(2027, 0, 1), 1)).toBe(53); // Friday: still week 53 of 2026
  expect(weekNumber(new Date(2024, 11, 30), 1)).toBe(1); // a Monday already in 2025
});

test('starting any other day, week 1 is the one containing January 1', () => {
  expect(weekNumber(new Date(2026, 0, 1), 0)).toBe(1);
  expect(weekNumber(new Date(2025, 11, 28), 0)).toBe(1); // Sunday 28 Dec: its week holds January 1
  expect(weekNumber(new Date(2026, 0, 4), 0)).toBe(2);
  expect(weekNumber(new Date(2026, 9, 11), 0)).toBe(42);
});

test('an odd value in the preferences falls back to Monday', () => {
  expect(validWeekStart(0)).toBe(0);
  expect(validWeekStart(6)).toBe(6);
  expect(validWeekStart(7)).toBe(1);
  expect(validWeekStart('0')).toBe(1);
  expect(validWeekStart(undefined)).toBe(1);
});
