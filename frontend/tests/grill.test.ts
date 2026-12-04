// Grill Me's reading of a conversation: the recommended option, the open
// round and what was answered, who speaks, and the proposal's order.
import { expect, test } from 'bun:test';
import type { GrillBox, GrillMessage, GrillToolCall } from '../src/lib/api';
import {
  acceptAll, answerLines, answersOf, arrowPath, byPriority, chosenAnswers, depArrows, failedCalls, keptDrafts, lastSpeaker, openAsk,
  mergedDrafts, pickedChoice, recommendedChoice, restoredDrafts, restoredPicks, speakerHeads, stateOf, suggestedOf, suggestedPicks, toolArgs, visible, waitsFor, type Draft, type Gated, type Question,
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

// A grill artifact answered in the app: a question that depends on others waits
// for them, a parent answered in the draft unlocks it, and the draft goes out
// parents first.
const gq = (id: string, state: string, ...deps: string[]): Gated => ({ id, state, depends_on: deps });
const yes: Draft = { verdict: 'accepted', text: '' };

test('a question waits for its unanswered parents, and a drafted parent unlocks it', () => {
  const qs = [gq('Q1', 'frontier'), gq('Q2', 'answered'), gq('Q3', 'blocked', 'Q1', 'Q2'), gq('Q4', 'blocked', 'Q3')];
  expect(waitsFor(qs[2], qs, {})).toEqual(['Q1']);
  expect(stateOf(qs[2], qs, {})).toBe('blocked');
  expect(stateOf(qs[2], qs, { Q1: yes })).toBe('frontier');
  expect(stateOf(qs[3], qs, { Q1: yes })).toBe('blocked');
  expect(stateOf(qs[1], qs, {})).toBe('answered');
  // A dependency the artifact does not have does not block.
  expect(waitsFor(gq('Q5', 'frontier', 'Q9'), qs, {})).toEqual([]);
});

test('undoing a parent drops what it unlocked; an answered question keeps its draft only when reopened', () => {
  const qs = [gq('Q1', 'frontier'), gq('Q2', 'blocked', 'Q1'), gq('Q3', 'blocked', 'Q2'), gq('Q4', 'answered')];
  const all = { Q1: yes, Q2: yes, Q3: yes, Q4: yes };
  expect(Object.keys(keptDrafts(qs, all, { Q4: true }))).toEqual(['Q1', 'Q2', 'Q3', 'Q4']);
  expect(Object.keys(keptDrafts(qs, all))).toEqual(['Q1', 'Q2', 'Q3']);
  const { Q1: _gone, ...rest } = all;
  expect(Object.keys(keptDrafts(qs, rest))).toEqual([]);
  expect(Object.keys(keptDrafts(qs, { Q9: yes }))).toEqual([]);
});

test('«Accept all» walks the chain; the answers go out parents first', () => {
  const qs = [gq('Q1', 'frontier'), gq('Q2', 'blocked', 'Q1'), gq('Q3', 'blocked', 'Q2'), gq('Q4', 'answered')];
  const over: Draft = { verdict: 'override', text: '  mine  ' };
  expect(acceptAll(qs, { Q1: over })).toEqual({ Q1: over, Q2: yes, Q3: yes });
  // Drafted child-first, sent parent-first.
  expect(answersOf(qs, { Q3: yes, Q2: yes, Q1: over }).map((a) => a.question)).toEqual(['Q1', 'Q2', 'Q3']);
  expect(answersOf(qs, { Q1: over })[0]).toEqual({ question: 'Q1', verdict: 'override', text: 'mine' });
  expect(answersOf(qs, { Q1: { verdict: 'accepted', text: 'stale' } })[0].text).toBe('');
});

test('the option the recommendation names', () => {
  expect(recommendedChoice(['(a) Yes', '(b) No'], '(B) because')).toBe('(b) No');
  expect(recommendedChoice(['Ship it', 'Wait'], 'ship it, it is ready')).toBe('Ship it');
  // Never a «Sí» by default: one the recommendation does not name is not it.
  expect(recommendedChoice(['Sí, hazlo', 'No, espera'], 'No, espera: falta')).toBe('No, espera');
  expect(recommendedChoice(['A', 'B'], 'neither')).toBe('');
  expect(recommendedChoice(undefined, 'x')).toBe('');
});

test('the option lit on a card: the draft\'s, else the answer\'s, unless it is answered again', () => {
  const q = { choices: ['(a) Yes', '(b) No'], recommendation: '(a) because' };
  expect(pickedChoice(q, yes)).toBe('(a) Yes');
  expect(pickedChoice(q, { verdict: 'override', text: '(b) No' })).toBe('(b) No');
  expect(pickedChoice(q, { verdict: 'override', text: 'something else' })).toBe('');
  const answered = { ...q, answer: { verdict: 'override' as const, text: '(b) No' } };
  expect(pickedChoice(answered)).toBe('(b) No');
  expect(pickedChoice(answered, undefined, true)).toBe('');
  expect(pickedChoice(answered, yes, true)).toBe('(a) Yes');
  expect(pickedChoice(q)).toBe('');
});

test('unsent answers come back from the server, only what still makes sense', () => {
  const stored = { drafts: { Q1: yes, Q2: { verdict: 'override', text: 'mine' }, Q3: { verdict: 'maybe' }, Q9: yes }, reopened: { Q1: true, Q2: 'x' } };
  expect(restoredDrafts(['Q1', 'Q2', 'Q3'], stored)).toEqual({
    drafts: { Q1: yes, Q2: { verdict: 'override', text: 'mine' } }, reopened: { Q1: true },
  });
  // Before the questions are known, everything well formed comes back.
  expect(Object.keys(restoredDrafts(null, stored).drafts)).toEqual(['Q1', 'Q2', 'Q9']);
  expect(restoredDrafts(null, null)).toEqual({ drafts: {}, reopened: {} });
  expect(restoredDrafts(null, 'garbage')).toEqual({ drafts: {}, reopened: {} });
});

test('the kept draft comes back under what was picked here while it was read', () => {
  const saved = { drafts: { Q1: yes, Q2: { verdict: 'override' as const, text: 'kept' } }, reopened: { Q1: true } };
  const here = { drafts: { Q2: { verdict: 'override' as const, text: 'typed now' }, Q3: yes }, reopened: { Q4: true } };
  expect(mergedDrafts(saved, here)).toEqual({
    drafts: { Q1: yes, Q2: { verdict: 'override', text: 'typed now' }, Q3: yes }, reopened: { Q1: true, Q4: true },
  });
  expect(mergedDrafts(saved, { drafts: {}, reopened: {} })).toEqual(saved);
});

test('Grill Me: an open round\'s picks are the suggested ones, as the person changed them', () => {
  const qs: Question[] = [
    { id: 'Q1', title: '', choices: ['A', 'B'], suggested: 'A' },
    { id: 'Q2', title: '', choices: ['C', 'D'], suggested: 'C' },
    { id: 'Q3', title: '', choices: ['E', 'F'], suggested: 'E' },
  ];
  expect(restoredPicks(qs)).toEqual({ Q1: 'A', Q2: 'C', Q3: 'E' });
  // Changed, unpicked, and a value the round does not have (ignored).
  expect(restoredPicks(qs, { Q1: 'B', Q2: '', Q3: 'Z', Q9: 'A' })).toEqual({ Q1: 'B', Q2: '', Q3: 'E' });
});

test('dependency arrows: one per parent on screen, inner lanes for shorter spans', () => {
  const qs = [gq('Q1', 'answered'), gq('Q2', 'frontier', 'Q1'), gq('Q3', 'blocked', 'Q1', 'Q2', 'Q9'), gq('Q4', 'frontier')];
  const at = { Q1: 10, Q2: 110, Q3: 210, Q4: 310 };
  const arrows = depArrows(qs, at);
  // Q1>Q2 and Q2>Q3 touch at Q2, so they do not share a lane; Q1>Q3 spans both.
  expect(arrows.map((a) => `${a.from}>${a.to}@${a.lane}`)).toEqual(['Q1>Q2@0', 'Q1>Q3@2', 'Q2>Q3@1']);
  // Apart, they share one.
  const far = depArrows([gq('A', 'x'), gq('B', 'x', 'A'), gq('C', 'x'), gq('D', 'x', 'C')], { A: 0, B: 50, C: 100, D: 150 });
  expect(far.map((a) => a.lane)).toEqual([0, 0]);
  // A card not on screen draws nothing.
  expect(depArrows(qs, { Q1: 10 })).toEqual([]);
});

test('an arrow leaves the parent, runs down its lane and enters the child', () => {
  const path = arrowPath({ from: 'Q1', to: 'Q2', y1: 10, y2: 110, lane: 1 }, 30, 7);
  expect(path.startsWith('M 29 10 H ')).toBe(true);
  expect(path).toContain('V 106');
  expect(path.endsWith('H 27')).toBe(true);
  // Upwards when the child sits above (a later question in a lower round).
  expect(arrowPath({ from: 'Q2', to: 'Q1', y1: 110, y2: 10, lane: 0 }, 30)).toContain('V 14');
});

test('with a gap, an arrow leaves below the parent and enters above the child', () => {
  const out = arrowPath({ from: 'Q1', to: 'Q2', y1: 100, y2: 200, lane: 0 }, 30, 12, 15, 7);
  const into = arrowPath({ from: 'Q0', to: 'Q1', y1: 0, y2: 100, lane: 1 }, 30, 12, 15, 7);
  expect(out.startsWith('M 29 107 ')).toBe(true);
  expect(into.endsWith('Q 3 93 10 93 H 27')).toBe(true);
});
