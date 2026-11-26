import { expect, test } from 'bun:test';
import { allUrl, chatUrl, dumpUrl, inboxUrl, parse, plannerUrl } from '../src/lib/routes';

test('the Dump and the Inbox have their own addresses', () => {
  expect(parse(dumpUrl)).toEqual({ kind: 'dump' });
  expect(parse(inboxUrl)).toEqual({ kind: 'inbox' });
});

test('the planner keeps its role-based route', () => {
  expect(parse(plannerUrl)).toEqual({ kind: 'planner' });
});

test('Everything is an address', () => {
  expect(parse(allUrl)).toEqual({ kind: 'all' });
  expect(allUrl).toBe('/everything');
});

test('a chat has its own address, outside the planner', () => {
  expect(parse(chatUrl())).toEqual({ kind: 'chat', id: '' });
  expect(parse(chatUrl('abc123'))).toEqual({ kind: 'chat', id: 'abc123' });
  expect(parse('/chats/')).toEqual({ kind: 'chat', id: '' });
});
