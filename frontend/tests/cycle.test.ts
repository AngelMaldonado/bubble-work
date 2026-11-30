import { describe, expect, test } from 'bun:test';
import { cycleNow } from '../src/lib/cycle';

const at = (iso: string) => new Date(iso);

describe('cycleNow', () => {
  test('in a 6-week cycle', () => {
    const c = cycleNow('2026-11-02', 6, 2, at('2026-11-18T12:00:00Z'))!;
    expect(c.kind).toBe('cycle');
    expect(c.number).toBe(1);
    expect(c.week).toBe(3);
    expect(c.weeks).toBe(6);
    expect(c.daysLeft).toBe(26);
    expect(c.progress).toBeCloseTo(16.5 / 42, 3);
  });

  test('in the cooldown that follows', () => {
    const c = cycleNow('2026-11-02', 6, 2, at('2026-12-21T09:00:00Z'))!;
    expect(c.kind).toBe('cooldown');
    expect(c.number).toBe(1);
    expect(c.week).toBe(2);
    expect(c.weeks).toBe(2);
  });

  test('the next cycle begins after the cooldown', () => {
    const c = cycleNow('2026-11-02', 6, 2, at('2026-12-28T00:00:00Z'))!;
    expect(c.kind).toBe('cycle');
    expect(c.number).toBe(2);
    expect(c.week).toBe(1);
    expect(c.progress).toBe(0);
  });

  test('a PocketBase date works as the anchor', () => {
    expect(cycleNow('2026-11-02 00:00:00.000Z', 1, 1, at('2026-11-03T00:00:00Z'))?.week).toBe(1);
  });

  test('before the first cycle, or without one, there is none', () => {
    expect(cycleNow('2026-11-02', 6, 2, at('2026-11-01T00:00:00Z'))).toBeNull();
    expect(cycleNow(undefined, 6, 2)).toBeNull();
    expect(cycleNow('2026-11-02', 0, 2)).toBeNull();
  });
});
