import { describe, expect, test } from 'bun:test';
import { publicBoardCurl, toggleBand, toggleExcluded } from '../src/lib/publicBoard';
import { parse, publicBoardUrl, ruleOf } from '../src/lib/routes';

describe('publicBoard helpers', () => {
  test('toggleBand keeps canonical band order', () => {
    expect(toggleBand(['hot', 'dormant'], 'rip')).toEqual(['hot', 'dormant', 'rip']);
    expect(toggleBand(['hot', 'dormant'], 'hot')).toEqual(['dormant']);
    expect(toggleBand(['closed'], 'hot')).toEqual(['hot', 'closed']);
  });

  test('toggleExcluded adds and removes workspace ids', () => {
    expect(toggleExcluded([], 'ws1')).toEqual(['ws1']);
    expect(toggleExcluded(['ws1', 'ws2'], 'ws1')).toEqual(['ws2']);
  });

  test('publicBoardCurl formats Bearer header and endpoint', () => {
    expect(publicBoardCurl('https://bubble.test/api/public/board', 'pb_abc')).toBe(
      'curl -H "Authorization: Bearer pb_abc" "https://bubble.test/api/public/board"',
    );
  });

  test('routes parse /public/<token> as standalone publicBoard without auth', () => {
    const r = parse(publicBoardUrl('pb_dev_token_123'));
    expect(r).toEqual({ kind: 'publicBoard', token: 'pb_dev_token_123' });
    const rule = ruleOf(r);
    expect(rule.ownPage).toBe(true);
    expect(rule.screen({ signedIn: false, me: false, leadsHere: false, hasProject: false })).toBe('publicBoard');
  });
});
