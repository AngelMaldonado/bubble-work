import { expect, test } from 'bun:test';
import { effectiveFeatures, teamFeatureOn } from '../src/lib/features';
import type { Features } from '../src/lib/api';

const g: Features = { id: 'f', sequence: true, roadmap: false, space: true };

test('a team that says nothing inherits the department', () => {
  expect(teamFeatureOn(g, { features: {} }, 'sequence')).toBe(true);
  expect(teamFeatureOn(g, { features: { sequence: '' } }, 'roadmap')).toBe(false);
  expect(teamFeatureOn(g, undefined, 'sequence')).toBe(true);
  // an old server does not send `features`
  expect(teamFeatureOn(g, {}, 'sequence')).toBe(true);
});

test('what the team says wins, both ways', () => {
  expect(teamFeatureOn(g, { features: { sequence: 'off' } }, 'sequence')).toBe(false);
  expect(teamFeatureOn(g, { features: { roadmap: 'on' } }, 'roadmap')).toBe(true);
});

test('one team: its own; My space still follows the department', () => {
  const f = effectiveFeatures(g, [{ features: { sequence: 'off', roadmap: 'on' } }]);
  expect(f).toMatchObject({ sequence: false, roadmap: true, space: true, id: 'f' });
});

test('several teams (All teams): on if any of them has it', () => {
  const f = effectiveFeatures({ ...g, sequence: false }, [{ features: {} }, { features: { sequence: 'on' } }]);
  expect(f.sequence).toBe(true);
  expect(effectiveFeatures(g, [{ features: { roadmap: 'off' } }, { features: {} }]).roadmap).toBe(false);
});

test('no teams: the department', () => {
  expect(effectiveFeatures(g, [])).toMatchObject({ sequence: true, roadmap: false });
});
