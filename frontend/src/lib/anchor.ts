/** Un comentario todavía sin mandar: la cita y su contexto, para volver a
 *  encontrarla cuando el documento se vuelva a dibujar. */
export type DraftComment = {
  id: string;
  /** El texto marcado, tal como está en el índice: para volver a encontrarlo. */
  quote: string;
  /** El mismo texto como se lee, con sus saltos de línea: para mostrarlo. */
  shown?: string;
  prefix: string;
  suffix: string;
  note: string;
};

/** Una cita legible: sin espacios de sobra, a lo más una línea en blanco. */
export function readable(s: string): string {
  return s
    .replace(/\r/g, '')
    .replace(/[ \t\u00a0]+/g, ' ')
    .replace(/ *\n */g, '\n')
    .replace(/\n{3,}/g, '\n\n')
    .trim();
}

/**
 * Dónde está la cita en el texto: la aparición cuyo contexto se parece más.
 * Por cita y no por posición, porque el documento cambia entre que se comenta
 * y se manda (la IA lo reescribe, la persona lo corrige).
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

// ---- lo que la IA cambió al atender comentarios ------------------------------
//
// Un documento se parte en bloques (títulos, párrafos, renglones de una lista,
// celdas, diagramas) y cada bloque se reconoce por su texto. Lo que la IA dejó
// distinto es lo que está después y no estaba antes; eso se resalta.

const BLOCKS = 'h1, h2, h3, h4, h5, h6, p, li, blockquote, pre, td, th, .mermaid-diagram, .excalidraw-diagram';
const DIAGRAM = '.mermaid-diagram, .excalidraw-diagram';

const squash = (s: string) => s.replace(/\s+/g, ' ').trim();

/** Cómo se reconoce un bloque: un diagrama, por su fuente (dibujado o todavía
 *  como bloque de código, es la misma); lo demás, por su texto. */
export function blockKey(el: Element): string {
  const src = (el as HTMLElement).dataset?.source;
  if (src !== undefined) return 'diagram:' + squash(src);
  const code = el.matches('pre') ? el.querySelector('code.language-mermaid, code.language-excalidraw') : null;
  if (code) return 'diagram:' + squash(code.textContent ?? '');
  return squash(el.textContent ?? '');
}

/** Los bloques de un documento: los de más adentro, sin lo de dentro de un diagrama. */
export function blocksOf(root: ParentNode): Element[] {
  return [...root.querySelectorAll(BLOCKS)].filter((el) => {
    if (el.parentElement?.closest(DIAGRAM)) return false;
    if (el.matches(DIAGRAM) || el.matches('pre')) return true;
    return !el.querySelector(BLOCKS);
  });
}

/** Los bloques de un HTML, sin pintarlo (no carga imágenes ni corre nada). */
export function blockKeysOfHtml(html: string): string[] {
  if (!html) return [];
  const body = new DOMParser().parseFromString(html, 'text/html').body;
  return blocksOf(body).map(blockKey).filter(Boolean);
}

/** Lo que está después y no estaba antes. */
export function changedKeys(before: string[], after: string[]): string[] {
  const was = new Set(before);
  return [...new Set(after.filter((k) => !was.has(k)))];
}
