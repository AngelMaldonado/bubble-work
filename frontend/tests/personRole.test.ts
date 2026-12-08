import { expect, test } from 'bun:test';
import { deptRole, ledTeamsByPerson } from '../src/lib/personRole';

const teams = [
  { id: 'ti', personal: false, members: [
    { user: 'bea', name: 'Bea', role: 'lead' as const },
    { user: 'cal', name: 'Cal', role: 'member' as const },
    { user: 'ana', name: 'Ana', role: 'lead' as const, global: true },
  ] },
  { id: 'ops', personal: false, members: [
    { user: 'bea', name: 'Bea', role: 'lead' as const },
    { user: 'dan', name: 'Dan', role: 'member' as const },
  ] },
  // Whoever owns a personal team leads it: that is not leading a team.
  { id: 'mine', personal: true, members: [{ user: 'dan', name: 'Dan', role: 'lead' as const }] },
  { id: 'empty', personal: false },
];

test('the shared teams each person leads by their own row', () => {
  expect(ledTeamsByPerson(teams)).toEqual({ bea: ['ti', 'ops'], ana: ['ti'] });
});

test('global lead, team lead or member', () => {
  const led = ledTeamsByPerson(teams);
  expect(deptRole({ id: 'ana', role: 'lead' }, led)).toBe('lead');
  expect(deptRole({ id: 'bea', role: 'member' }, led)).toBe('team_lead');
  expect(deptRole({ id: 'cal', role: 'member' }, led)).toBe('member');
  // Leading only their personal team leaves them a member.
  expect(deptRole({ id: 'dan', role: 'member' }, led)).toBe('member');
  // Someone in no team at all.
  expect(deptRole({ id: 'eve' }, led)).toBe('member');
});
