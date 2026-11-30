/**
 * A repetition, unfolded into the days that fall inside a window.
 *
 * ONE row is stored with its first date and how it repeats; the rest are
 * computed here. A row per occurrence would be a table that grows by itself
 * and someone has to prune, and moving the Monday meeting would mean rewriting
 * every future row instead of one.
 *
 * Everything in days, no hours and no time zones: what the calendar shows is
 * "the 30th", not "the 30th at 9". With hours we would have to decide whose
 * zone, and that is another decision and another field.
 */

/** How it repeats. Closed menu; see the `calendar_events` migration. */
export type Repeat = '' | 'daily' | 'weekly' | 'biweekly' | 'monthly';

/** At most how many occurrences are returned per event.
 *
 *  A cap and not an infinite window: a repetition has no end of series, so
 *  without this a daily one would fill memory as soon as someone navigated to
 *  2050. With the planner's window, 600 is over a year and a half of a daily. */
const MAX = 600;

const DAY = 86_400_000;

/** `2026-09-21` from a date, in local time: `toISOString` goes through UTC and
 *  in Mexico that moves the day back for six hours every night. */
export function isoDay(d: Date): string {
  const p = (n: number) => String(n).padStart(2, '0');
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())}`;
}

/** A `YYYY-MM-DD` as a local date, without the time zone shifting it a day. */
export function fromDay(day: string): Date {
  const [y, m, d] = day.slice(0, 10).split('-').map(Number);
  return new Date(y, (m ?? 1) - 1, d ?? 1);
}

/**
 * The days on which `start`, repeated, falls within `[from, to]` inclusive.
 *
 * Without repetition it returns the day itself if inside, and nothing if not:
 * a single date is a repetition of one.
 */
export function occurrences(start: string, repeat: Repeat, from: string, to: string): string[] {
  const first = fromDay(start);
  const end = fromDay(to);
  const begin = fromDay(from);
  if (Number.isNaN(first.getTime()) || Number.isNaN(end.getTime())) return [];
  if (!repeat) {
    const day = isoDay(first);
    return day >= from.slice(0, 10) && day <= to.slice(0, 10) ? [day] : [];
  }

  const out: string[] = [];
  if (repeat === 'monthly') {
    // The same day of the month. If the month lacks it — a 31st in February —
    // the last day is used: the alternative is skipping the whole month, and a
    // meeting that silently vanishes from February is worse than one on the 28th.
    const dom = first.getDate();
    let y = first.getFullYear();
    let mo = first.getMonth();
    for (let n = 0; n < MAX; n++) {
      const last = new Date(y, mo + 1, 0).getDate();
      const d = new Date(y, mo, Math.min(dom, last));
      if (d > end) break;
      if (d >= begin) out.push(isoDay(d));
      mo++;
      if (mo > 11) {
        mo = 0;
        y++;
      }
    }
    return out;
  }

  const step = { daily: 1, weekly: 7, biweekly: 14 }[repeat] * DAY;
  // Start at the first occurrence that reaches the window instead of counting
  // from the beginning: a weekly meeting from three years ago is 150 loops
  // before the first one to draw.
  let t = first.getTime();
  if (t < begin.getTime()) {
    t += Math.ceil((begin.getTime() - t) / step) * step;
  }
  for (let n = 0; n < MAX && t <= end.getTime(); n++, t += step) {
    out.push(isoDay(new Date(t)));
  }
  return out;
}
