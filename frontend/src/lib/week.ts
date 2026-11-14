// The week, by the day it starts on. Each person chooses it (Settings → My
// user → Calendar); by default, Monday.
//
// `first` is a `Date.getDay()` day: 0 Sunday, 1 Monday … 6 Saturday.
import { i18n } from './i18n';

/** Day names in the UI's language, Sunday first (2024-09-01 was a Sunday).
 *  Evaluated at load: changing the language reloads the page. */
const dayName = new Intl.DateTimeFormat(i18n.lang, { weekday: 'long' });
export const WEEKDAYS = [0, 1, 2, 3, 4, 5, 6].map((i) => dayName.format(new Date(2024, 8, 1 + i)));
export const DEFAULT_WEEK_START = 1;

/** a valid weekday, or the usual one */
export function validWeekStart(v: unknown): number {
  return typeof v === 'number' && Number.isInteger(v) && v >= 0 && v <= 6 ? v : DEFAULT_WEEK_START;
}

const at = (y: number, m: number, d: number) => new Date(y, m, d);

/** the first day of the week containing `d` (at local midnight) */
export function startOfWeek(d: Date, first: number): Date {
  return at(d.getFullYear(), d.getMonth(), d.getDate() - ((d.getDay() - first + 7) % 7));
}

/** where `d` falls in its week: 0 the first day, 6 the last */
export function dayInWeek(d: Date, first: number): number {
  return (d.getDay() - first + 7) % 7;
}

const daysBetween = (a: Date, b: Date) => Math.round((b.getTime() - a.getTime()) / 86_400_000);

/** The number of the week containing `d`.
 *  Starting on Monday, ISO 8601's (week 1 holds the year's first Thursday):
 *  the one used almost everywhere weeks start on Monday. Starting on another
 *  day, week 1 is the one containing 1 January (the US rule, and that of
 *  almost everyone who starts on Sunday or Saturday). */
export function weekNumber(d: Date, first: number): number {
  if (first === 1) {
    const thu = at(d.getFullYear(), d.getMonth(), d.getDate() + 3 - ((d.getDay() + 6) % 7));
    const jan4 = at(thu.getFullYear(), 0, 4);
    return 1 + Math.round((daysBetween(jan4, thu) - 3 + ((jan4.getDay() + 6) % 7)) / 7);
  }
  const s = startOfWeek(d, first);
  const end = at(s.getFullYear(), s.getMonth(), s.getDate() + 6);
  if (end.getFullYear() > s.getFullYear()) return 1; // contains the coming 1 January
  return 1 + Math.round(daysBetween(startOfWeek(at(s.getFullYear(), 0, 1), first), s) / 7);
}
