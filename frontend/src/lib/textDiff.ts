// The difference between a text and its proposed edit, for showing it in
// place: what was removed, what was added, what stayed. Blocks first
// (paragraphs, separated by blank lines), so what did not change can be
// drawn as it is; inside a changed block, word by word.

export type Piece = { kind: 'same' | 'del' | 'ins'; text: string };
export type Block = { kind: 'same'; text: string } | { kind: 'change'; pieces: Piece[] };

/** The longest common subsequence of two lists, as pieces in order. */
function lcs(a: string[], b: string[]): Piece[] {
  const n = a.length, m = b.length;
  // Too big to compare cell by cell: everything went and everything came.
  if (n * m > 4_000_000) return [{ kind: 'del', text: a.join('') }, { kind: 'ins', text: b.join('') }].filter((p) => p.text) as Piece[];
  const dp: Uint32Array[] = Array.from({ length: n + 1 }, () => new Uint32Array(m + 1));
  for (let i = n - 1; i >= 0; i--) for (let j = m - 1; j >= 0; j--) dp[i][j] = a[i] === b[j] ? dp[i + 1][j + 1] + 1 : Math.max(dp[i + 1][j], dp[i][j + 1]);
  const out: Piece[] = [];
  const push = (kind: Piece['kind'], text: string) => {
    const last = out[out.length - 1];
    if (last && last.kind === kind) last.text += text;
    else out.push({ kind, text });
  };
  let i = 0, j = 0;
  while (i < n && j < m) {
    if (a[i] === b[j]) { push('same', a[i]); i++; j++; }
    else if (dp[i + 1][j] >= dp[i][j + 1]) push('del', a[i++]);
    else push('ins', b[j++]);
  }
  while (i < n) push('del', a[i++]);
  while (j < m) push('ins', b[j++]);
  return out;
}

/** Words, the spaces between them and punctuation, each its own token. */
export function tokens(text: string): string[] {
  return text.match(/[\p{L}\p{N}_]+|\s+|[^\p{L}\p{N}_\s]/gu) ?? [];
}

/**
 * Changes read as phrases, not word salad: the spaces between two changes
 * count as removed AND added, so "la bienvenida" → "un abrazo" is one
 * removal and one addition, not four pieces. Both texts still rebuild exactly
 * from the pieces.
 */
function phrases(pieces: Piece[]): Piece[] {
  const out: Piece[] = [];
  let del = '', ins = '';
  const flush = () => {
    if (del) out.push({ kind: 'del', text: del });
    if (ins) out.push({ kind: 'ins', text: ins });
    del = ins = '';
  };
  pieces.forEach((p, k) => {
    if (p.kind === 'del') del += p.text;
    else if (p.kind === 'ins') ins += p.text;
    else if ((del || ins) && /^\s+$/.test(p.text) && pieces[k + 1] && pieces[k + 1].kind !== 'same') {
      del += p.text;
      ins += p.text;
    } else {
      flush();
      const last = out[out.length - 1];
      if (last?.kind === 'same') last.text += p.text;
      else out.push({ kind: 'same', text: p.text });
    }
  });
  flush();
  return out;
}

/** Word by word: what was removed and what was added, in order. */
export function diffWords(before: string, after: string): Piece[] {
  return phrases(lcs(tokens(before), tokens(after)));
}

/** Where the fenced code blocks are (``` or ~~~), as [start, end) ranges. */
function fences(text: string): [number, number][] {
  const out: [number, number][] = [];
  let at = 0, open = -1, mark = '';
  for (const line of text.split('\n')) {
    const m = line.match(/^\s{0,3}(`{3,}|~{3,})/);
    if (m) {
      if (open < 0) { open = at; mark = m[1][0]; }
      else if (m[1][0] === mark) { out.push([open, at + line.length]); open = -1; }
    }
    at += line.length + 1;
  }
  if (open >= 0) out.push([open, text.length]);
  return out;
}

/** Paragraphs (and the blank lines between them kept apart). A fenced code
 *  block is one paragraph, blank lines inside it and all. */
function blocks(text: string): string[] {
  const code = fences(text);
  const out: string[] = [];
  let from = 0;
  for (const m of text.matchAll(/\n\s*\n/g)) {
    const at = m.index ?? 0;
    if (code.some(([a, b]) => at > a && at < b)) continue;
    out.push(text.slice(from, at), m[0]);
    from = at + m[0].length;
  }
  out.push(text.slice(from));
  return out.filter((b) => b !== '');
}

/**
 * Block by block: the unchanged ones whole (joined where they run on), and
 * each run of changed ones compared word by word.
 */
export function diffBlocks(before: string, after: string): Block[] {
  const pieces = lcs(blocks(before).map((b) => b + '\u0000'), blocks(after).map((b) => b + '\u0000'));
  const out: Block[] = [];
  let del = '', ins = '';
  const flush = () => {
    if (del || ins) out.push({ kind: 'change', pieces: diffWords(del, ins) });
    del = ins = '';
  };
  for (const p of pieces) {
    const text = p.text.replaceAll('\u0000', '');
    if (p.kind === 'same') {
      flush();
      const last = out[out.length - 1];
      if (last?.kind === 'same') last.text += text;
      else out.push({ kind: 'same', text });
    } else if (p.kind === 'del') del += text;
    else ins += text;
  }
  flush();
  return out;
}

/** Whether two texts differ at all (a proposal that changes nothing). */
export const changed = (before: string, after: string) => before !== after;

/**
 * Where a text selected on the rendered page is in its Markdown: the one
 * place it appears (spaces and line breaks may differ). Null when it is not
 * there as it reads (markup inside it) or appears more than once: then the
 * whole text is what gets edited.
 */
export function locate(markdown: string, selected: string): { from: number; to: number } | null {
  const words = selected.trim().split(/\s+/).filter(Boolean);
  if (!words.length) return null;
  const pattern = new RegExp(words.map((w) => w.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')).join('\\s+'), 'g');
  const found = [...markdown.matchAll(pattern)];
  if (found.length !== 1) return null;
  const at = found[0].index ?? 0;
  return { from: at, to: at + found[0][0].length };
}

// ---- the proposal, rendered --------------------------------------------
//
// To show a change WITH its formatting, the changed words are wrapped in
// private-use characters the Markdown renderer passes through untouched, the
// whole proposal is rendered once, and the characters become <del>/<ins>
// afterwards. A marker never opens before a line's own syntax (a list's
// "- ", a heading's "# ", a quote's "> "), or the line would stop being a
// list item or a heading; and never inside a tag, where it would land in an
// attribute (a link's address).

const DEL_OPEN = '\uE000', DEL_CLOSE = '\uE001', INS_OPEN = '\uE002', INS_CLOSE = '\uE003';
// A changed code block or table is marked whole: a mark inside a fence or a
// table row would break it (a diagram would show as text). These stand as
// paragraphs of their own around it, and become a box.
const BLOCK_DEL_OPEN = '\uE004', BLOCK_DEL_CLOSE = '\uE005', BLOCK_INS_OPEN = '\uE006', BLOCK_INS_CLOSE = '\uE007';
const STRUCTURE = /^\s{0,3}(`{3,}|~{3,}|\|)/m;
const trimLines = (t: string) => t.replace(/^\n+|\n+$/g, '');
const LINE_SYNTAX = /^(\s*(?:#{1,6}\s+|[-*+]\s+(?:\[[ xX]\]\s+)?|\d+[.)]\s+|>\s*)*)/;

/** Each line of `text` wrapped on its own, after its line syntax. */
function markLines(text: string, open: string, close: string): string {
  return text
    .split('\n')
    .map((line) => {
      // A changed piece mid-line may start with "- " too: leaving that unmarked
      // costs nothing, and a line that does begin here keeps its syntax.
      const prefix = line.match(LINE_SYNTAX)?.[1] ?? '';
      const rest = line.slice(prefix.length);
      return rest.trim() ? prefix + open + rest + close : line;
    })
    .join('\n');
}

/** The proposal's Markdown with its removed and added words marked. */
export function markedMarkdown(before: string, after: string): string {
  return diffBlocks(before, after)
    .map((b) => {
      if (b.kind === 'same') return b.text;
      const was = trimLines(b.pieces.filter((p) => p.kind !== 'ins').map((p) => p.text).join(''));
      const is = trimLines(b.pieces.filter((p) => p.kind !== 'del').map((p) => p.text).join(''));
      if (STRUCTURE.test(was) || STRUCTURE.test(is)) {
        const box = (open: string, text: string, close: string) => (text.trim() ? `\n\n${open}\n\n${text}\n\n${close}\n\n` : '');
        return box(BLOCK_DEL_OPEN, was, BLOCK_DEL_CLOSE) + box(BLOCK_INS_OPEN, is, BLOCK_INS_CLOSE);
      }
      return b.pieces
        .map((p) => (p.kind === 'same' ? p.text : p.kind === 'del' ? markLines(p.text, DEL_OPEN, DEL_CLOSE) : markLines(p.text, INS_OPEN, INS_CLOSE)))
        .join('');
    })
    .join('');
}

/** The rendered HTML of `markedMarkdown`, with the marks made elements. */
export function markedHtml(html: string): string {
  // Inside a tag the renderer may have percent-encoded them (a link's href).
  const strip = /[\uE000-\uE007]|%EE%80%8[0-7]/gi;
  return html
    .replace(/<p>\uE004<\/p>/g, '<div class="ai-block ai-block-del">')
    .replace(/<p>\uE006<\/p>/g, '<div class="ai-block ai-block-ins">')
    .replace(/<p>[\uE005\uE007]<\/p>/g, '</div>')
    .replace(/<[^>]*>/g, (tag) => tag.replace(strip, ''))
    .replaceAll(DEL_OPEN, '<del class="ai-del">')
    .replaceAll(DEL_CLOSE, '</del>')
    .replaceAll(INS_OPEN, '<ins class="ai-ins">')
    .replaceAll(INS_CLOSE, '</ins>');
}
