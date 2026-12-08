// The checkout: when a person's machines collect their Report by themselves
// (internal/bubble/checkout.go). Here only what its screens compute.

/** ISO weekdays, Monday (1) to Sunday (7). */
export const ISO_DAYS = [1, 2, 3, 4, 5, 6, 7];

/** The working days with `d` switched; never none. */
export function toggleDay(days: number[], d: number): number[] {
  const next = days.includes(d) ? days.filter((x) => x !== d) : [...days, d];
  return next.length ? next.sort((a, b) => a - b) : days;
}

/** A holiday added: no repeats, in order. */
export function addHoliday(list: string[], day: string): string[] {
  if (!/^\d{4}-\d{2}-\d{2}$/.test(day) || list.includes(day)) return list;
  return [...list, day].sort();
}

/** Holidays still to come (and today), in order; past ones only clutter. */
export function upcoming(list: string[], today: string): string[] {
  return list.filter((d) => d >= today).sort();
}

/** This browser's time zone, as the instance takes it. */
export function browserZone(): string {
  try {
    return Intl.DateTimeFormat().resolvedOptions().timeZone || '';
  } catch {
    return '';
  }
}

/** Every time zone the browser knows, for a picker; at least the given one. */
export function zones(current = ''): string[] {
  let all: string[] = [];
  try {
    all = (Intl as unknown as { supportedValuesOf(k: string): string[] }).supportedValuesOf('timeZone');
  } catch {
    all = [];
  }
  return current && !all.includes(current) ? [current, ...all] : all;
}
