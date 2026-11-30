import { describe, expect, test } from 'bun:test';
import { ROUTES, parse, ruleOf, type Who } from '../src/lib/routes';

const lead: Who = { signedIn: true, me: true, leadsHere: true, hasProject: true };
const member: Who = { ...lead, leadsHere: false };
const out: Who = { signedIn: false, me: false, leadsHere: false, hasProject: false };

describe('route rules', () => {
  test('the planner is the leads of the team in view', () => {
    expect(ROUTES.planner.screen(lead)).toBe('planner');
    expect(ROUTES.planner.screen(member)).toBe('readPlanner');
    expect(ROUTES.planner.leadsOnly).toBe('/dump');
    expect(ROUTES.dump.screen(member)).toBe('readPlanner');
    expect(ROUTES.dump.readPlanning?.(member)).toBe(true);
    expect(ROUTES.dump.readPlanning?.(lead)).toBe(false);
  });
  test('signed-out people get the shell (and its sign-in)', () => {
    for (const k of ['inventory', 'prompts', 'settings', 'artifact', 'planner', 'dump'] as const) expect(ROUTES[k].screen(out)).toBe('shell');
    expect(ROUTES.settings.screen({ ...lead, me: false })).toBe('shell');
  });
  test('team views have no project in view; the sequence reads the planner', () => {
    for (const k of ['sequence', 'roadmap', 'flow', 'space', 'inbox'] as const) {
      expect(ROUTES[k].projectless).toBe(true);
      expect(ROUTES[k].shell).toBe(true);
    }
    expect(ROUTES.sequence.readPlanning?.(lead)).toBe(true);
  });
  test('a wiki page needs a project', () => {
    expect(ROUTES.wiki.screen(lead)).toBe('wiki');
    expect(ROUTES.wiki.screen({ ...lead, hasProject: false })).toBe('shell');
  });
  test('the sidebar entry a route lights', () => {
    expect(ruleOf({ kind: 'all' }).pin).toBe('all');
    expect(ruleOf({ kind: 'board' }).pin).toBeUndefined();
    expect(ruleOf({ kind: 'thread', slug: 'x', seq: 1 }).pin).toBeUndefined();
  });
});

test('a bw login code has its page, signed in only', () => {
  expect(parse('/bw/abcd-efgh')).toEqual({ kind: 'bwlogin', code: 'ABCD-EFGH' });
  expect(parse('/bw/install').kind).not.toBe('bwlogin');
  expect(ruleOf({ kind: 'bwlogin', code: 'X' }).screen({ signedIn: false, me: false, leadsHere: false, hasProject: false })).toBe('shell');
  expect(ruleOf({ kind: 'bwlogin', code: 'X' }).screen({ signedIn: true, me: true, leadsHere: false, hasProject: false })).toBe('bwlogin');
});

test('a Report has its page, by id or the newest', () => {
  expect(parse('/report')).toEqual({ kind: 'report', id: '' });
  expect(parse('/report/abc123')).toEqual({ kind: 'report', id: 'abc123' });
  expect(ruleOf({ kind: 'report', id: '' }).screen({ signedIn: true, me: true, leadsHere: false, hasProject: false })).toBe('report');
});
