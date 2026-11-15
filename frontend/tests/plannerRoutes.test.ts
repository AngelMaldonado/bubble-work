import { expect, test } from 'bun:test';
import { allUrl, inboxUrl, parse, plannerUrl } from '../src/lib/routes';

test('the inbox has its own address', () => {
  expect(parse(inboxUrl)).toEqual({ kind: 'inbox' });
});

test('the planner keeps its role-based route', () => {
  expect(parse(plannerUrl)).toEqual({ kind: 'planner' });
});

test('Everything is an address', () => {
  expect(parse(allUrl)).toEqual({ kind: 'all' });
  expect(allUrl).toBe('/everything');
});
