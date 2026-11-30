// The betting table's arithmetic: where each pitch is, what changed between
// two reads, the seats on the felt, the hand's overlap and a pot's progress.
import { describe, expect, test } from 'bun:test';
import type { Pitch } from '../src/lib/api';
import { appetiteUsed, countdown, dealInto, handOverlap, keepSlots, ownerTeams, pitchChanges, pitchGist, seatOrder, seatPosition, tableOf, teamPicked, toggleTeam, workCount } from '../src/lib/betting';

const DAY = 86_400_000;
const pitch = (id: string, status: Pitch['status'], extra: Partial<Pitch> = {}) => ({ id, status, title: id, ...extra }) as Pitch;
const cycle = (number: number) => ({ number, start: '2026-01-01', end: '2026-02-12' });

test('each pitch is in the hand, on the felt, in the pot or in the side pot', () => {
  const ps = [
    pitch('d', 'draft'), pitch('r', 'ready'),
    pitch('n', 'bet', { bet_cycle: 5 }), pitch('c', 'bet', { bet_cycle: 4 }),
    pitch('closed', 'bet', { bet_cycle: 5, closed: true }),
  ];
  const t = tableOf(ps, { current: cycle(4), next: cycle(5) });
  expect(t.hand.map((p) => p.id)).toEqual(['d']);
  expect(t.board.map((p) => p.id)).toEqual(['r']);
  expect(t.pot.map((p) => p.id)).toEqual(['n']);
  expect(t.sidePot.map((p) => p.id)).toEqual(['c']);
  // Without cycles nothing is in a pot; without a cycle in play, no side pot.
  expect(tableOf(ps, undefined).pot).toEqual([]);
  expect(tableOf(ps, { next: cycle(5) }).sidePot).toEqual([]);
});

test('what changed between two reads: bet, passed, put on the table, dealt', () => {
  const before = [pitch('a', 'ready'), pitch('b', 'ready'), pitch('c', 'draft'), pitch('same', 'draft')];
  const after = [pitch('a', 'bet'), pitch('b', 'draft'), pitch('c', 'ready'), pitch('same', 'draft'), pitch('new', 'draft')];
  expect(pitchChanges(before, after).map((x) => `${x.pitch.id}:${x.change}`)).toEqual(['a:bet', 'b:passed', 'c:table', 'new:dealt']);
  // A bet going back to a draft is none of those.
  expect(pitchChanges([pitch('x', 'bet')], [pitch('x', 'draft')])).toEqual([]);
});

test('you sit first, the rest by name', () => {
  const ms = [{ user: 'b', name: 'Bea' }, { user: 'me', name: 'Zoe' }, { user: 'a', name: 'Ana' }];
  expect(seatOrder(ms, 'me').map((m) => m.user)).toEqual(['me', 'a', 'b']);
  expect(ms[0].user).toBe('b'); // not mutated
});

test('seats go round the felt, you at the bottom centre, none in the gap at the top', () => {
  const me = seatPosition(0, 5, true);
  expect(me.x).toBeCloseTo(50);
  expect(me.y).toBeCloseTo(95);
  for (let i = 0; i < 8; i++) {
    const { x, y } = seatPosition(i, 8, true);
    expect(x).toBeGreaterThanOrEqual(3);
    expect(x).toBeLessThanOrEqual(97);
    // The plaque's gap: nobody right at the top centre.
    expect(y > 10 || Math.abs(x - 50) > 10).toBe(true);
  }
  // Both sides get their share around you.
  const xs = [1, 2, 3, 4].map((i) => seatPosition(i, 5, true).x);
  expect(xs.filter((x) => x < 50).length).toBe(2);
});

test('the hand overlaps more as the room shrinks, within bounds', () => {
  expect(handOverlap(1, 500, 112)).toBe(26);
  expect(handOverlap(5, 0, 112)).toBe(26);
  expect(handOverlap(3, 2000, 112)).toBe(26);
  expect(handOverlap(10, 400, 112)).toBeCloseTo((10 * 112 - 352) / 9);
  expect(handOverlap(40, 200, 112)).toBe(94);
});

test('a countdown in days and hours, or hours and minutes', () => {
  const now = Date.parse('2026-01-01T00:00:00Z');
  expect(countdown('2026-01-03T05:30:00Z', now)).toBe('2d 5h');
  expect(countdown('2026-01-01T05:30:00Z', now)).toBe('5h 30m');
  expect(countdown('2025-12-31T00:00:00Z', now)).toBe('');
  expect(countdown('not a date', now)).toBe('');
});

test('a bet\'s threads by state group, cancelled ones left out', () => {
  const ths = ['completed', 'completed', 'review', 'started', 'backlog', 'unstarted', undefined, 'cancelled']
    .map((g) => ({ state_group: g as never }));
  expect(workCount(ths)).toEqual({ done: 2, review: 1, started: 1, todo: 3, total: 7 });
  expect(workCount([]).total).toBe(0);
});

test('a small batch uses two weeks; a big one, the cycle', () => {
  const start = 0, end = 42 * DAY;
  expect(appetiteUsed('small', start, end, 7 * DAY)).toBeCloseTo(0.5);
  expect(appetiteUsed('big', start, end, 21 * DAY)).toBeCloseTo(0.5);
  expect(appetiteUsed('small', start, end, 30 * DAY)).toBe(1);
  expect(appetiteUsed('big', start, end, -DAY)).toBe(0);
});

test('a pitch\'s gist is its first section with text, flattened', () => {
  const body = '## Problem\n\n## Appetite\r\nTwo **weeks**, `small`.\n> really\n## Solution\nx';
  expect(pitchGist(body)).toBe('Two weeks, small. really');
  expect(pitchGist(undefined)).toBe('');
  expect(pitchGist('## A\n' + 'w '.repeat(200)).length).toBe(220);
});

describe('the hand keeps its slots', () => {
  test('a card stays where it is; a new one joins at the end; one that left frees its slot', () => {
    expect(keepSlots(['a', 'b', 'c'], ['c', 'a', 'b'])).toEqual(['a', 'b', 'c']);
    expect(keepSlots(['a', 'b', 'c'], ['d', 'c', 'a'])).toEqual(['a', 'c', 'd']);
    expect(keepSlots([], ['x', 'y'])).toEqual(['x', 'y']);
  });
  test('a draw puts each dealt card in a thrown slot, in order', () => {
    expect(dealInto(['a', 'b', 'c', 'd'], ['b', 'd'], ['x', 'y'])).toEqual(['a', 'x', 'c', 'y']);
  });
  test('more dealt than thrown: the rest at the end; fewer: the leftover slots close', () => {
    expect(dealInto(['a', 'b'], ['a'], ['x', 'y', 'z'])).toEqual(['x', 'b', 'y', 'z']);
    expect(dealInto(['a', 'b', 'c'], ['a', 'c'], ['x'])).toEqual(['x', 'b']);
    expect(dealInto(['a', 'b'], [], [])).toEqual(['a', 'b']);
  });
});

test('a bet taken back is its own change', () => {
  const p = { id: 'a', status: 'bet' } as unknown as Pitch;
  expect(pitchChanges([p], [{ ...p, status: 'ready' } as Pitch])).toEqual([{ pitch: { ...p, status: 'ready' } as Pitch, change: 'unbet' }]);
});

describe('teams among a bet\'s owners', () => {
  const team = { id: 'flow', name: 'Flow', members: [{ user: 'ana' }, { user: 'bo' }, { user: 'cy' }] };
  const others = [
    { id: 'ops', name: 'Ops', members: [{ user: 'bo' }, { user: 'zed' }] },
    { id: 'me', name: 'Mine', personal: true, members: [{ user: 'ana' }] },
    { id: 'far', name: 'Far', members: [{ user: 'zed' }] },
    { id: 'app', name: 'App', members: [{ user: 'ana' }, { user: 'cy' }] },
  ];

  test('the pitch\'s team first and whole, then those sharing people, by name', () => {
    expect(ownerTeams(team, [team, ...others])).toEqual([
      { id: 'flow', name: 'Flow', people: ['ana', 'bo', 'cy'], whole: true },
      { id: 'app', name: 'App', people: ['ana', 'cy'], whole: true },
      { id: 'ops', name: 'Ops', people: ['bo'], whole: false },
    ]);
  });

  test('picking a team brings all its people in, picking it again takes them out', () => {
    expect(toggleTeam(['bo'], ['ana', 'bo', 'cy'])).toEqual(['bo', 'ana', 'cy']);
    expect(toggleTeam(['ana', 'bo', 'cy', 'dee'], ['ana', 'cy'])).toEqual(['bo', 'dee']);
  });

  test('how much of a team is picked', () => {
    expect(teamPicked([], ['a', 'b'])).toBe('none');
    expect(teamPicked(['a'], ['a', 'b'])).toBe('some');
    expect(teamPicked(['b', 'a'], ['a', 'b'])).toBe('all');
  });
});
