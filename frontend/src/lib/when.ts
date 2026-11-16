// How long ago, in words, and how much of a window is left.
//
// The server sends instants, never phrases: "2 d ago" is a sentence in a
// language, and the API does not have one. It lives here rather than in the
// component that draws it because the drawer, the board and the thread all say
// the same thing and should say it the same way.

import { t } from './i18n';

/** PocketBase writes a date as `2026-09-09 15:05:07.654Z` and our own routes as
 *  RFC3339 with a `T`. Both are the same instant; only one of them parses in
 *  every browser, so the space becomes a `T` before anybody reads it. */
export function when(iso: string): number {
  if (!iso) return NaN;
  const s = iso.replace(' ', 'T');
  return Date.parse(/[Zz]|[+-]\d\d:?\d\d$/.test(s) ? s : s + 'Z');
}

/** A stretch of time as people read it, in UTC like the Watcher's schedule:
 *  "Nov 14, 18:00 – Nov 15, 18:00 UTC". */
export function span(start: string, end: string, lang?: string): string {
  const f = (iso: string) =>
    new Date(when(iso)).toLocaleString(lang, { month: 'short', day: 'numeric', hour: '2-digit', minute: '2-digit', timeZone: 'UTC' });
  return `${f(start)} – ${f(end)} UTC`;
}

/** "now", "3 h ago", "12 d ago". Coarse on purpose: the question a row
 *  answers is whether this is stale, and minutes past the first hour are noise. */
export function ago(iso: string, now = Date.now()): string {
  if (!iso) return '';
  const then = when(iso);
  if (Number.isNaN(then)) return '';
  const mins = Math.floor((now - then) / 60000);
  if (mins < 2) return t('now');
  if (mins < 60) return t('{n} min ago', { n: mins });
  const hours = Math.floor(mins / 60);
  if (hours < 24) return t('{n} h ago', { n: hours });
  const days = Math.floor(hours / 24);
  if (days < 60) return t('{n} d ago', { n: days });
  return t('{n} months ago', { n: Math.floor(days / 30) });
}

/** What is LEFT of the cycle since something last produced, as 0..100 and as a
 *  phrase. `null` when nothing has produced yet: a bar filled with a number
 *  nobody computed is worse than no bar, which is what the drawer already says.
 */
export function cycleLeft(
  warmAt: string,
  cycleHours: number,
  now = Date.now(),
): { pct: number; words: string } | null {
  if (!warmAt || !cycleHours) return null;
  const then = when(warmAt);
  if (Number.isNaN(then)) return null;
  const spentHours = (now - then) / 3600000;
  const leftHours = cycleHours - spentHours;
  const pct = Math.max(0, Math.min(100, Math.round((leftHours / cycleHours) * 100)));
  if (leftHours <= 0) return { pct: 0, words: t('the heat window ran out') };
  if (leftHours < 48) return { pct, words: t('{n} h left', { n: Math.max(1, Math.round(leftHours)) }) };
  return { pct, words: t('{n} d left', { n: Math.round(leftHours / 24) }) };
}
