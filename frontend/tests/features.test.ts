import { expect, test } from 'bun:test';
import { effectiveFeatures, teamFeatureOn } from '../src/lib/features';
import type { Features } from '../src/lib/api';

// Only Code and the experimental features are switched.
const g: Features = { id: 'f', code: true, fury: false, grillme: false };

test('a team that says nothing inherits the department', () => {
  expect(teamFeatureOn(g, { features: {} }, 'code')).toBe(true);
  expect(teamFeatureOn(g, { features: { code: '' } }, 'fury')).toBe(false);
  expect(teamFeatureOn(g, undefined, 'code')).toBe(true);
  // an old server does not send `features`
  expect(teamFeatureOn(g, {}, 'code')).toBe(true);
});

test('what the team says wins, both ways', () => {
  expect(teamFeatureOn(g, { features: { code: 'off' } }, 'code')).toBe(false);
  expect(teamFeatureOn(g, { features: { fury: 'on' } }, 'fury')).toBe(true);
});

test('one team: its own', () => {
  const f = effectiveFeatures(g, [{ features: { code: 'off', grillme: 'on' } }]);
  expect(f).toMatchObject({ code: false, grillme: true, id: 'f' });
});

test('several teams (All teams): on if any of them has it', () => {
  const f = effectiveFeatures({ ...g, code: false }, [{ features: {} }, { features: { code: 'on' } }]);
  expect(f.code).toBe(true);
  expect(effectiveFeatures(g, [{ features: { fury: 'off' } }, { features: {} }]).fury).toBe(false);
});

test('no teams: the department', () => {
  expect(effectiveFeatures(g, [])).toMatchObject({ code: true, fury: false });
});
