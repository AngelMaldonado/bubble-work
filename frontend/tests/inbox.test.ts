import { expect, test } from 'bun:test';
import { sortBets } from '../src/lib/inbox';
import type { BetCard } from '../src/lib/api';

const card = (name: string, when: BetCard['when'], n: number, appetite: 'small' | 'big', ws: string, betAt: string): BetCard =>
  ({
    bubble: name, name, workspace: ws, workspace_name: ws, team: 't', team_name: 'T', when, owners: [], mine: false,
    closed: false, over_appetite: when === 'past', cycle: { number: n } as BetCard['cycle'],
    pitch: { appetite, bet_at: betAt, updated: betAt } as BetCard['pitch'],
  }) as BetCard;

const list = [
  card('Export', 'past', 2, 'small', 'Checkout', '2026-10-01'),
  card('Refactor', 'next', 4, 'big', 'App', '2026-11-20'),
  card('Billing', 'current', 3, 'small', 'Checkout', '2026-11-02'),
  card('Alerts', 'current', 3, 'big', 'Zeta', '2026-11-10'),
];
const names = (l: BetCard[]) => l.map((b) => b.name);

test('by cycle: the one under way, the next, then older ones; then by name', () => {
  expect(names(sortBets(list, 'cycle'))).toEqual(['Alerts', 'Billing', 'Refactor', 'Export']);
});

test('newest bet first', () => {
  expect(names(sortBets(list, 'newest'))).toEqual(['Refactor', 'Alerts', 'Billing', 'Export']);
});

test('the bigger bet first, by size', () => {
  expect(names(sortBets(list, 'size'))).toEqual(['Alerts', 'Refactor', 'Billing', 'Export']);
});

test('by name and by project', () => {
  expect(names(sortBets(list, 'name'))).toEqual(['Alerts', 'Billing', 'Export', 'Refactor']);
  expect(names(sortBets(list, 'project'))).toEqual(['Refactor', 'Billing', 'Export', 'Alerts']);
});

test('it does not reorder the list it was given', () => {
  const before = names(list);
  sortBets(list, 'name');
  expect(names(list)).toEqual(before);
});
