import { expect, test } from 'bun:test';
import { allUrl, dumpUrl, parse, plannerUrl } from '../src/lib/routes';

test('the Dump has its own address, and the old inbox one lands there', () => {
  expect(parse(dumpUrl)).toEqual({ kind: 'dump' });
  expect(parse('/inbox')).toEqual({ kind: 'dump' });
});

test('the planner keeps its role-based route', () => {
  expect(parse(plannerUrl)).toEqual({ kind: 'planner' });
});

test('Everything is an address', () => {
  expect(parse(allUrl)).toEqual({ kind: 'all' });
  expect(allUrl).toBe('/everything');
});
