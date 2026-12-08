import { describe, expect, test } from 'bun:test';
import { cycleNow, cyclePhase, endedCycle, tallyCards } from '../src/lib/cycle';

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

// 2026-11-02 + 6 weeks: the cycle ends on 2026-12-14 at 00:00 UTC.
describe('cyclePhase', () => {
  const phase = (iso: string, days?: number) => cyclePhase(cycleNow('2026-11-02', 6, 2, at(iso)), days, at(iso));

  test('building until the last days', () => {
    expect(phase('2026-12-10T23:59:00Z')).toBe('building');
  });

  test('about to end in the last 3 days by default', () => {
    expect(phase('2026-12-11T00:00:00Z')).toBe('ending');
    expect(phase('2026-12-13T23:59:00Z')).toBe('ending');
  });

  test("the team's own number of days", () => {
    expect(phase('2026-12-08T00:00:00Z', 7)).toBe('ending');
    expect(phase('2026-12-12T00:00:00Z', 1)).toBe('building');
    expect(phase('2026-12-13T00:00:00Z', 1)).toBe('ending');
  });

  test('cooldown after the end', () => {
    expect(phase('2026-12-14T00:00:00Z')).toBe('cooldown');
  });

  test('no cycle, no phase', () => {
    expect(cyclePhase(null)).toBeNull();
  });
});

describe('endedCycle', () => {
  test('in a cooldown, the cycle it follows', () => {
    expect(endedCycle(cycleNow('2026-11-02', 6, 2, at('2026-12-15T00:00:00Z')))).toBe(1);
  });
  test('in a cycle, none', () => {
    expect(endedCycle(cycleNow('2026-11-02', 6, 2, at('2026-12-01T00:00:00Z')))).toBeNull();
  });
});

describe('tallyCards', () => {
  test('one card per kind, in order, with the share done', () => {
    const cards = tallyCards({ bets: { done: 3, open: 1 }, bubbles: { done: 0, open: 0 }, threads: { done: 9, open: 3 }, grills: { done: 2, open: 2 } });
    expect(cards.map((c) => c.key)).toEqual(['bets', 'bubbles', 'threads', 'grills']);
    expect(cards[0]).toEqual({ key: 'bets', done: 3, open: 1, total: 4, share: 0.75 });
    expect(cards[1].share).toBe(0);
    expect(cards[2].share).toBe(0.75);
  });
  test('no stats, no cards', () => {
    expect(tallyCards(undefined)).toEqual([]);
  });
});
