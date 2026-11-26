// Grill Me's reading of a conversation: the recommended option, the open
// round and what was answered, who speaks, and the proposal's order.
import { expect, test } from 'bun:test';
import type { GrillBox, GrillMessage, GrillToolCall } from '../src/lib/api';
import {
  answerLines, byPriority, chosenAnswers, failedCalls, lastSpeaker, openAsk, speakerHeads, suggestedOf, suggestedPicks, toolArgs, visible, type Question,
} from '../src/lib/grill';
import { LEVELS, priorityOf } from '../src/lib/priority';

const call = (id: string, name: string, args: unknown = {}): GrillToolCall => ({ id, type: 'function', function: { name, arguments: JSON.stringify(args) } });
const msg = (id: string, role: GrillMessage['role'], extra: Partial<GrillMessage> = {}): GrillMessage => ({ id, role, content: '', created: '', ...extra });

test('a tool call\'s arguments, or nothing when they are not JSON', () => {
  expect(toolArgs(call('1', 'x', { a: 1 }))).toEqual({ a: 1 });
  expect(toolArgs({ id: '1', type: 'function', function: { name: 'x', arguments: '{oops' } })).toEqual({});
  expect(toolArgs({ id: '1', type: 'function', function: { name: 'x', arguments: '' } })).toEqual({});
});

test('the recommended option: `suggested`, a lettered choice, the start of the recommendation, or the «Sí»', () => {
  const q = (extra: Partial<Question>): Question => ({ id: 'Q1', title: 't', choices: ['(a) Sí, hazlo', '(b) No'], ...extra });
  expect(suggestedOf(q({ suggested: '(b) No' }))).toBe('(b) No');
  expect(suggestedOf(q({ suggested: 'not a choice', recommendation: '(B) because' }))).toBe('(b) No');
  expect(suggestedOf({ id: 'Q', title: '', choices: ['Ship it now', 'Wait'], recommendation: 'ship it now, it is ready' })).toBe('Ship it now');
  expect(suggestedOf({ id: 'Q', title: '', choices: ['No', 'Sí, claro'] })).toBe('Sí, claro');
  expect(suggestedOf({ id: 'Q', title: '', choices: ['A', 'B'] })).toBe('');
  expect(suggestedPicks([q({ suggested: '(b) No' }), { id: 'Q2', title: '', choices: ['A'] }])).toEqual({ Q1: '(b) No' });
});

test('an answer says each pick, and which took the suggestion; the record reads back', () => {
  const qs: Question[] = [
    { id: 'Q1', title: 'Scope', choices: ['Small', 'Big'], suggested: 'Small' },
    { id: 'Q2', title: 'When', choices: ['Now', 'Later'], suggested: 'Now' },
    { id: 'Q3', title: 'Skipped', choices: ['x'] },
  ];
  const lines = answerLines(qs, { Q1: 'Small', Q2: 'Later' }, 'the suggested one');
  expect(lines).toEqual(['- Q1 · Scope → Small (the suggested one)', '- Q2 · When → Later']);
  const ms = [msg('a', 'assistant', { data: { tool_calls: [call('ask1', 'ask_user')] } }), msg('u', 'user', { content: lines.join('\n') })];
  expect(chosenAnswers(ms, 'ask1')).toEqual({ Q1: 'Small', Q2: 'Later' });
  // Old Spanish sessions keep their tag.
  expect(chosenAnswers([ms[0], msg('u', 'user', { content: '- Q1 · Alcance → Poco (la sugerida)' })], 'ask1')).toEqual({ Q1: 'Poco' });
});

test('the open round is the last ask, unless somebody wrote after it', () => {
  const ask = call('ask1', 'ask_user');
  const asked = [msg('1', 'user'), msg('2', 'assistant', { data: { tool_calls: [ask] } }), msg('3', 'tool')];
  expect(openAsk(asked)?.id).toBe('ask1');
  expect(openAsk([...asked, msg('4', 'user')])).toBeNull();
  expect(openAsk([])).toBeNull();
});

test('failed calls, what is drawn, and who speaks first in each run', () => {
  const ms = [
    msg('u1', 'user', { html: 'hi' }),
    msg('a1', 'assistant', { html: 'text' }),
    msg('a2', 'assistant', { data: { tool_calls: [call('c1', 'project_list')] } }),
    msg('t1', 'tool', { html: 'x', data: { tool_call_id: 'c1', failed: true } }),
    msg('a3', 'assistant'),
    msg('u2', 'user', { html: 'ok' }),
  ];
  expect([...failedCalls(ms)]).toEqual(['c1']);
  expect(ms.map(visible)).toEqual([true, true, true, false, false, true]);
  expect([...speakerHeads(ms)]).toEqual(['u1', 'a1', 'u2']);
  expect(lastSpeaker(ms)).toBe('user');
  expect(lastSpeaker(ms.slice(1, 3))).toBe('assistant');
  expect(lastSpeaker([])).toBe('');
});

test('impact × urgency on the map, and boxes most urgent first', () => {
  expect(LEVELS).toEqual(['high', 'mid', 'low']);
  expect(priorityOf('high', 'high')).toBe('P1');
  expect(priorityOf('mid', 'low')).toBe('P3');
  expect(priorityOf('low', 'low')).toBe('P4');
  expect(priorityOf('high', '')).toBe('');
  expect(priorityOf('high', 'bogus')).toBe('');
  const box = (key: string, impact = '', urgency = '') => ({ key, title: key, project: {}, items: [], impact, urgency }) as GrillBox;
  expect(byPriority([box('none'), box('p4', 'low', 'low'), box('p1', 'high', 'high')]).map((b) => b.key)).toEqual(['p1', 'p4', 'none']);
});
