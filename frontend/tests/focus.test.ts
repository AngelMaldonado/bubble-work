import { expect, test } from 'bun:test';
import type { Board, BubbleHeat, ThreadHeat } from '../src/lib/api';
import { focusBoard } from '../src/lib/focus';

const heat = { lifecycle: 'hot' as const, score: 1, reason: '', code: '' };
const th = (id: string, group: ThreadHeat['state_group'], assignees: string[], bubble = ''): ThreadHeat =>
  ({ id, seq: 1, workspace: 'w', name: id, bubble, heat, pulse: false, state_group: group, assignees }) as ThreadHeat;
const bu = (id: string, owners: string[] = [], closed = false): BubbleHeat =>
  ({ id, workspace: 'w', name: id, owners, closed, heat }) as BubbleHeat;

const board: Board = {
  workspace: '', at: '', tuning: {}, workspaces: [],
  bubbles: [bu('b1'), bu('b2', ['me']), bu('b3', ['me'], true), bu('b4')],
  threads: [
    th('committed', 'unstarted', ['me'], 'b1'),
    th('doing', 'started', ['me', 'ana']),
    th('review', 'review', ['me'], 'b1'),
    th('todo', 'backlog', ['me'], 'b4'),
    th('done', 'completed', ['me'], 'b4'),
    th('theirs', 'started', ['ana'], 'b4'),
    th('nostate', undefined, ['me'], 'b4'),
  ],
  links: [
    { from: 'committed', to: 'review', kind: 'related' },
    { from: 'committed', to: 'theirs', kind: 'dependency' },
  ],
};

test('keeps my committed, started and review threads only', () => {
  expect(focusBoard(board, 'me').threads.map((t) => t.id)).toEqual(['committed', 'doing', 'review']);
});

test('keeps the bubbles holding them and the open bubbles I own', () => {
  expect(focusBoard(board, 'me').bubbles.map((b) => b.id)).toEqual(['b1', 'b2']);
});

test('drops links to threads out of focus', () => {
  expect(focusBoard(board, 'me').links).toEqual([{ from: 'committed', to: 'review', kind: 'related' }]);
});

test('leaves the board itself untouched', () => {
  focusBoard(board, 'me');
  expect(board.threads).toHaveLength(7);
});
