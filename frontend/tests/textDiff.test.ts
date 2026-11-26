import { describe, expect, test } from 'bun:test';
import { diffBlocks, diffWords, locate, markedHtml, markedMarkdown, tokens } from '../src/lib/textDiff';

describe('text diff', () => {
  test('tokens keep words, spaces and punctuation apart, in any script', () => {
    expect(tokens('¡Hola, mundo!')).toEqual(['¡', 'Hola', ',', ' ', 'mundo', '!']);
  });
  test('word by word: removed, added and kept', () => {
    expect(diffWords('Te damos la bienvenida', 'Te damos un abrazo')).toEqual([
      { kind: 'same', text: 'Te damos ' },
      { kind: 'del', text: 'la bienvenida' },
      { kind: 'ins', text: 'un abrazo' },
    ]);
  });
  test('rejoining the pieces gives back both texts', () => {
    const a = 'Uno dos tres.\n\nCuatro cinco.', b = 'Uno tres cuatro.\n\nCuatro cinco seis.';
    const p = diffWords(a, b);
    expect(p.filter((x) => x.kind !== 'ins').map((x) => x.text).join('')).toBe(a);
    expect(p.filter((x) => x.kind !== 'del').map((x) => x.text).join('')).toBe(b);
  });
  test('unchanged paragraphs stay whole; a changed one is compared word by word', () => {
    const before = '# Título\n\nUn párrafo igual.\n\nEste cambia poco.';
    const after = '# Título\n\nUn párrafo igual.\n\nEste cambia mucho.';
    const out = diffBlocks(before, after);
    expect(out[0]).toEqual({ kind: 'same', text: '# Título\n\nUn párrafo igual.\n\n' });
    expect(out[1]).toEqual({ kind: 'change', pieces: [{ kind: 'same', text: 'Este cambia ' }, { kind: 'del', text: 'poco' }, { kind: 'ins', text: 'mucho' }, { kind: 'same', text: '.' }] });
  });
  test('an added paragraph is a change with only insertions', () => {
    const out = diffBlocks('Uno.', 'Uno.\n\nDos.');
    expect(out.some((b) => b.kind === 'change' && b.pieces.every((p) => p.kind === 'ins'))).toBe(true);
  });
});

describe('locate a rendered selection in the Markdown', () => {
  test('the one place it appears, line breaks aside', () => {
    const md = '# Hola\n\nTe damos la\nbienvenida a este espacio.';
    const at = locate(md, 'Te damos la bienvenida');
    expect(at).not.toBeNull();
    expect(md.slice(at!.from, at!.to)).toBe('Te damos la\nbienvenida');
  });
  test('nothing when it repeats or is not there as it reads', () => {
    expect(locate('uno dos uno dos', 'uno dos')).toBeNull();
    expect(locate('una **palabra** fuerte', 'una palabra fuerte')).toBeNull();
    expect(locate('texto', '   ')).toBeNull();
  });
});

describe('the proposal, rendered', () => {
  test('changed words are marked; a list item stays a list item', () => {
    const md = markedMarkdown('- uno\n- dos', '- uno\n- tres');
    expect(md).toBe('- uno\n- \uE000dos\uE001\uE002tres\uE003');
  });
  test('an added line is marked after its syntax', () => {
    const md = markedMarkdown('# Título\n\nTexto.', '# Título\n\nTexto.\n\n- nuevo');
    expect(md).toContain('- \uE002nuevo\uE003');
    expect(md.startsWith('# Título')).toBe(true);
  });
  test('marks become elements in text, and vanish inside tags', () => {
    const html = '<p><a href="https://x/\uE000a\uE001\uE002b\uE003">\uE000viejo\uE001\uE002nuevo\uE003</a></p>';
    expect(markedHtml(html)).toBe('<p><a href="https://x/ab"><del class="ai-del">viejo</del><ins class="ai-ins">nuevo</ins></a></p>');
    expect(markedHtml('<a href="https://x/%EE%80%80a%EE%80%81">l</a>')).toBe('<a href="https://x/a">l</a>');
  });
});

describe('code blocks and tables in a proposal', () => {
  const fence = '```mermaid\nflowchart TD\n  A --> B\n\n  B --> C\n```';
  test('a fenced block is one paragraph, blank lines inside and all', () => {
    const out = diffBlocks('Antes.\n\n' + fence, 'Antes.\n\n' + fence + '\n\nDespués.');
    expect(out[0]).toEqual({ kind: 'same', text: 'Antes.\n\n' + fence });
  });
  test('an added diagram is boxed whole: its fence is untouched', () => {
    const md = markedMarkdown('Texto.', 'Texto.\n\n' + fence);
    expect(md).toContain('\uE006\n\n' + fence + '\n\n\uE007');
    expect(md).not.toContain('\uE002```');
  });
  test('a changed table row boxes the table, before and after', () => {
    const md = markedMarkdown('| a | b |\n|---|---|\n| 1 | 2 |', '| a | b |\n|---|---|\n| 1 | 3 |');
    expect(md).toContain('\uE004');
    expect(md).toContain('\uE006');
    expect(md).not.toMatch(/[\uE000-\uE003]/);
  });
  test('the boxes become elements', () => {
    expect(markedHtml('<p>\uE006</p>\n<pre><code class="language-mermaid">x</code></pre>\n<p>\uE007</p>'))
      .toBe('<div class="ai-block ai-block-ins">\n<pre><code class="language-mermaid">x</code></pre>\n</div>');
  });
});
