import { describe, expect, test } from 'bun:test';
import { formatEdit } from '../src/lib/formatEdit';
import { COMMANDS } from '../src/lib/slashmenu.svelte';

describe('inline formatting', () => {
  test('wraps the selection and keeps it selected', () => {
    const r = formatEdit('hola mundo', 5, 10, '**');
    expect(r.text).toBe('**mundo**');
    expect([r.anchor, r.head]).toEqual([7, 12]);
  });
  test('without a selection, leaves markers ready to type in', () => {
    const r = formatEdit('ab', 1, 1, '++', 'texto');
    expect(r.text).toBe('++texto++');
  });
  test('applying it again removes it, with the markers outside or inside', () => {
    const doc = 'x **y** z';
    expect(formatEdit(doc, 4, 5, '**')).toMatchObject({ from: 2, to: 7, text: 'y' });
    expect(formatEdit(doc, 2, 7, '**')).toMatchObject({ from: 2, to: 7, text: 'y' });
  });
  test('the / menu offers the three formats without splitting the line', () => {
    for (const id of ['bold', 'italic', 'underline']) expect(COMMANDS.find((c) => c.id === id)?.inline).toBe(true);
  });
});
