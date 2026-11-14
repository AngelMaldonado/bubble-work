import { expect, test } from 'bun:test';
import { agentHealth, short } from '../src/lib/agentHealth';
import type { AgentToken } from '../src/lib/api';

const cur = { operators: 'aaaaaaaaaaaaaaaa', planner: 'pppppppppppppppp', connect: 'cccccccccccccccc' };
const base: AgentToken = {
  id: 't', owner: 'u', name: 'claude', prefix: 'bw_x', expires_at: '', revoked_at: '',
  created: '2026-10-01 00:00:00.000Z', last_used_at: '2026-10-21 10:00:00.000Z',
};
const keys = (t: Partial<AgentToken>, c: typeof cur | null = cur) =>
  agentHealth({ ...base, ...t }, c)?.chips.map((x) => x.key) ?? null;

test('unused, revoked or no server releases: says nothing', () => {
  expect(keys({ last_used_at: '' })).toBeNull();
  expect(keys({ revoked_at: '2026-10-20 00:00:00.000Z' })).toBeNull();
  expect(keys({}, null)).toBeNull();
});

test('used without reading agents_md', () => {
  expect(keys({})).toEqual(['never']);
});

test('up to date with its role\'s release', () => {
  expect(keys({ release_read: cur.operators, release_role: 'operators', connect_version: cur.connect })).toEqual(['current']);
  expect(keys({ release_read: cur.planner, release_role: 'planner' })).toEqual(['current']);
});

test('another role\'s release does not count as current', () => {
  expect(keys({ release_read: cur.operators, release_role: 'planner' })).toEqual(['stale']);
});

test('previous release, and an old install reported separately', () => {
  const h = agentHealth({ ...base, release_read: 'viejaviejavieja1', release_role: 'operators', connect_version: 'otra' }, cur)!;
  expect(h.release).toBe('stale');
  expect(h.install).toBe('old');
  expect(h.chips.map((c) => c.key)).toEqual(['stale', 'old']);
  expect(h.chips[0].hint).toContain(short(cur.operators));
});

test('without an install header nothing is invented', () => {
  const h = agentHealth({ ...base, release_read: cur.operators, release_role: 'operators' }, cur)!;
  expect(h.install).toBe('unknown');
  expect(h.chips.map((c) => c.key)).toEqual(['current']);
});

test('short is seven characters', () => {
  expect(short('0123456789abcdef')).toBe('0123456');
  expect(short(undefined)).toBe('');
});
