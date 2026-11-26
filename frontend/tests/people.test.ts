import { expect, test } from 'bun:test';
import { matchingPeople, named } from '../src/lib/people';

test('uses the name, then only an already visible email, and finally the fallback', () => {
  expect(named({ display_name: 'Ángel', email: 'visible@example.test' })).toBe('Ángel');
  expect(named({ display_name: '', email: 'visible@example.test' })).toBe('visible@example.test');
  expect(named({ display_name: '' })).toBe('no name');
  expect(named({})).toBe('no name');
  expect(named(null)).toBe('no name');
  expect(named(undefined)).toBe('no name');
});

test('whitespace and null do not count as a name or an email', () => {
  expect(named({ display_name: '  ', email: '  ' })).toBe('no name');
  expect(named({ display_name: null, email: null })).toBe('no name');
  expect(named({ display_name: '  Ángela  ' })).toBe('Ángela');
});

test('keeps the deleted-person notice and each context\'s fallbacks', () => {
  expect(named({ display_name: 'Ana', deleted_at: '2026-10-19' })).toBe('Ana (deleted)');
  expect(named({ deleted_at: '2026-10-19' }, 'alguien')).toBe('alguien (deleted)');
  expect(named(undefined, 'alguien')).toBe('alguien');
  expect(named(undefined, '')).toBe('');
});

test('Todos regression: an empty name and an omitted email do not crash in toLowerCase', () => {
  const users = [{ id: 'hidden', display_name: '', avatar: 'cara.png' }];
  const before = users.map((p) => ({ id: p.id, name: p.display_name || (p as { email?: string }).email }));
  expect(() => before.filter((p) => p.name!.toLowerCase().includes(''))).toThrow(TypeError);

  const people = users.map((p) => ({ id: p.id, name: named(p), avatar: p.avatar }));
  expect(matchingPeople(people, '')).toEqual([{ id: 'hidden', name: 'no name', avatar: 'cara.png' }]);
  expect(matchingPeople(people, ' NO NAME ')).toHaveLength(1);
});

test('the picker tolerates incomplete options without losing anyone or mutating data', () => {
  const people = [
    { id: 'missing', avatar: '/cara.png', extra: 42 },
    { id: 'null', name: null },
    { id: 'empty', name: '' },
    { id: 'spaces', name: ' ' },
    { id: 'named', name: 'Ana' },
  ];
  const original = structuredClone(people);
  const options = matchingPeople(people, '');
  expect(options.map((p) => p.id)).toEqual(people.map((p) => p.id));
  expect(options.slice(0, 4).map((p) => p.name)).toEqual(Array(4).fill('no name'));
  expect(options[0]).toMatchObject({ avatar: '/cara.png', extra: 42 });
  expect(people).toEqual(original);
});

test('searching for the fallback keeps each identity even when labels collide', () => {
  const options = matchingPeople([{ id: 'one' }, { id: 'two', name: '' }, { id: 'three', name: 'Luz' }], 'name');
  expect(options.map((p) => p.id)).toEqual(['one', 'two']);
  expect(options.every((p) => typeof p.name === 'string')).toBe(true);
});

test('case-insensitive search, Unicode and empty lists', () => {
  const people = [{ id: 'one', name: 'Ángela' }, { id: 'two', name: '가나다' }];
  expect(matchingPeople(people, ' ÁN ')).toEqual([people[0]]);
  expect(matchingPeople(people, '가')).toEqual([people[1]]);
  expect(matchingPeople(people, 'nadie')).toEqual([]);
  expect(matchingPeople([], '')).toEqual([]);
});

test('a hue is derived from the id: stable, and within the wheel', async () => {
  const { hueOf } = await import('../src/lib/people');
  expect(hueOf('')).toBe(0);
  expect(hueOf('a')).toBe(97);
  expect(hueOf('person123456789')).toBe(hueOf('person123456789'));
  for (const id of ['x', 'abc', 'zzzzzzzzzzzzzzz']) {
    expect(hueOf(id)).toBeGreaterThanOrEqual(0);
    expect(hueOf(id)).toBeLessThan(360);
  }
});

test('initials and first name', async () => {
  const { initials, firstName } = await import('../src/lib/people');
  expect(initials('ana maría lópez')).toBe('AM');
  expect(initials('Bo')).toBe('B');
  expect(firstName('Ana María')).toBe('Ana');
  expect(firstName('Solo')).toBe('Solo');
});
