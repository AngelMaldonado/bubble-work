/** A comment not yet sent: the quote and its context, to find it again when
 *  the document is redrawn. */
export type DraftComment = {
  id: string;
  /** The marked text, as it is in the index: to find it again. */
  quote: string;
  /** The same text as it reads, with its line breaks: to show it. */
  shown?: string;
  prefix: string;
  suffix: string;
  note: string;
};

/** A readable quote: no extra spaces, at most one blank line. */
export function readable(s: string): string {
  return s
    .replace(/\r/g, '')
    .replace(/[ \t\u00a0]+/g, ' ')
    .replace(/ *\n */g, '\n')
    .replace(/\n{3,}/g, '\n\n')
    .trim();
}

/**
 * Where the quote is in the text: the occurrence whose context matches best.
 * By quote and not by position, because the document changes between
 * commenting and sending (the AI rewrites it, the person corrects it).
 */
export function anchor(text: string, c: Pick<DraftComment, 'quote' | 'prefix' | 'suffix'>): [number, number] | null {
  if (!c.quote) return null;
  let best: [number, number] | null = null;
  let score = -1;
  for (let i = text.indexOf(c.quote); i !== -1; i = text.indexOf(c.quote, i + 1)) {
    const end = i + c.quote.length;
    let s = 0;
    while (s < c.prefix.length && text[i - 1 - s] === c.prefix[c.prefix.length - 1 - s]) s++;
    let t = 0;
    while (t < c.suffix.length && text[end + t] === c.suffix[t]) t++;
    if (s + t > score) {
      score = s + t;
      best = [i, end];
    }
  }
  return best;
}

// ---- what the AI changed when addressing comments ----------------------------
//
// A document is split into blocks (headings, paragraphs, list items, cells,
// diagrams) and each block is recognised by its text. What the AI left
// different is what is there after and was not before; that is highlighted.

const BLOCKS = 'h1, h2, h3, h4, h5, h6, p, li, blockquote, pre, td, th, .mermaid-diagram, .excalidraw-diagram';
const DIAGRAM = '.mermaid-diagram, .excalidraw-diagram';

const squash = (s: string) => s.replace(/\s+/g, ' ').trim();

/** How a block is recognised: a diagram, by its source (drawn or still a code
 *  block, it is the same); everything else, by its text. */
export function blockKey(el: Element): string {
  const src = (el as HTMLElement).dataset?.source;
  if (src !== undefined) return 'diagram:' + squash(src);
  const code = el.matches('pre') ? el.querySelector('code.language-mermaid, code.language-excalidraw') : null;
  if (code) return 'diagram:' + squash(code.textContent ?? '');
  return squash(el.textContent ?? '');
}

/** A document's blocks: the innermost ones, excluding what is inside a diagram. */
export function blocksOf(root: ParentNode): Element[] {
  return [...root.querySelectorAll(BLOCKS)].filter((el) => {
    if (el.parentElement?.closest(DIAGRAM)) return false;
    if (el.matches(DIAGRAM) || el.matches('pre')) return true;
    return !el.querySelector(BLOCKS);
  });
}

/** The blocks of an HTML string, without painting it (loads no images, runs nothing). */
export function blockKeysOfHtml(html: string): string[] {
  if (!html) return [];
  const body = new DOMParser().parseFromString(html, 'text/html').body;
  return blocksOf(body).map(blockKey).filter(Boolean);
}

/** What is there after and was not before. */
export function changedKeys(before: string[], after: string[]): string[] {
  const was = new Set(before);
  return [...new Set(after.filter((k) => !was.has(k)))];
}
