// Going from reading to writing — and back — without losing your place.
//
// The server marks each top-level block of the render with `data-line`: the
// document line where it starts. With that the mapping is exact at block
// edges, and inside a block it is spread in proportion to its height. Without
// marks (a document that does not carry them) there is no mapping: the caller
// keeps what it had.

export type Block = { line: number; top: number; height: number };

/** The marked blocks, with their vertical position relative to the same origin
 *  as `viewTop` (the screen). */
export function blocksOf(root: HTMLElement): Block[] {
  const out: Block[] = [];
  for (const el of root.querySelectorAll<HTMLElement>('[data-line]')) {
    const line = Number(el.dataset.line);
    if (!Number.isFinite(line)) continue;
    const r = el.getBoundingClientRect();
    out.push({ line, top: r.top, height: r.height });
  }
  return out;
}

/** Which document line is at `viewTop`. Can be fractional: halfway down a
 *  four-line paragraph that starts at line 10, it is 12. */
export function lineAt(blocks: Block[], viewTop: number): number | null {
  if (!blocks.length) return null;
  for (let i = 0; i < blocks.length; i++) {
    const b = blocks[i];
    if (b.top + b.height <= viewTop) continue;
    if (b.top >= viewTop) return b.line;
    const next = blocks[i + 1]?.line ?? b.line + 1;
    return b.line + ((viewTop - b.top) / Math.max(1, b.height)) * (next - b.line);
  }
  return blocks[blocks.length - 1].line;
}

/** Where (in the same origin as the blocks) line `line` starts. */
export function topOf(blocks: Block[], line: number): number | null {
  if (!blocks.length) return null;
  let i = 0;
  while (i + 1 < blocks.length && blocks[i + 1].line <= line) i++;
  const b = blocks[i];
  if (line <= b.line) return b.top;
  const next = blocks[i + 1];
  const span = (next?.line ?? b.line + 1) - b.line;
  const into = Math.min(1, (line - b.line) / Math.max(1, span));
  return b.top + into * b.height;
}
