import { describe, expect, test } from 'bun:test';
import { anchor, readable } from '../src/lib/anchor';

describe('anchor', () => {
  const text = 'El cobro va al final. Luego cocina. El cobro va al final del turno.';
  test('finds the quote', () => {
    expect(anchor('hola mundo', { quote: 'mundo', prefix: '', suffix: '' })).toEqual([5, 10]);
  });
  test('with two occurrences, the one matching its context wins', () => {
    const second = text.lastIndexOf('El cobro');
    expect(anchor(text, { quote: 'El cobro va al final', prefix: 'cocina. ', suffix: ' del turno' })).toEqual([second, second + 20]);
    expect(anchor(text, { quote: 'El cobro va al final', prefix: '', suffix: '. Luego' })).toEqual([0, 20]);
  });
  test('survives the document changing around it', () => {
    const changed = 'Nuevo párrafo arriba. ' + text;
    expect(anchor(changed, { quote: 'Luego cocina', prefix: 'al final. ', suffix: '. El' })).toEqual([changed.indexOf('Luego'), changed.indexOf('Luego') + 12]);
  });
  test('if the quote is gone, it does not invent one', () => {
    expect(anchor(text, { quote: 'pago en línea', prefix: '', suffix: '' })).toBeNull();
    expect(anchor(text, { quote: '', prefix: '', suffix: '' })).toBeNull();
  });
});

test('a readable quote keeps its paragraphs and drops the rest', () => {
  expect(readable('  Historias de usuario \n\n\n\n Como operador,\t quiero\u00a0algo  \r\n')).toBe('Historias de usuario\n\nComo operador, quiero algo');
});

test('the change is what is there after and was not before, without repeats', async () => {
  const { changedKeys } = await import('../src/lib/anchor');
  expect(changedKeys(['a', 'b', 'diagram:x'], ['a', 'b2', 'diagram:y', 'b2', 'nuevo'])).toEqual(['b2', 'diagram:y', 'nuevo']);
  expect(changedKeys(['a'], ['a'])).toEqual([]);
});
