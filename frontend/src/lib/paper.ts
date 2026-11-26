// The paper a wrap-up is printed on: one of a few stocks, and a slight tilt,
// picked from the day (and a salt, the person) so it is the same all day and
// another one tomorrow. Pure: the sidebar note and the reading dialog ask it.

export const PAPERS = ['notebook', 'kraft', 'newsprint', 'postcard', 'graph', 'parchment'] as const;
export type Paper = (typeof PAPERS)[number];

/** FNV-1a, 32 bits: a stable number for a string. */
export function hashOf(s: string): number {
  let h = 0x811c9dc5;
  for (let i = 0; i < s.length; i++) {
    h ^= s.charCodeAt(i);
    h = Math.imul(h, 0x01000193);
  }
  return h >>> 0;
}

/** A local calendar day, `YYYY-MM-DD`. */
export function dayOf(d = new Date()): string {
  const p = (n: number) => String(n).padStart(2, '0');
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())}`;
}

/** Today's paper and tilt (degrees, never flat: between ±0.8 and ±2.4). */
export function paperOf(day: string, salt = ''): { paper: Paper; tilt: number } {
  const h = hashOf(`${day}|${salt}`);
  const paper = PAPERS[h % PAPERS.length];
  const step = (h >>> 8) % 3; // 0, 1, 2
  const sign = (h >>> 12) & 1 ? 1 : -1;
  return { paper, tilt: (sign * (8 + step * 8)) / 10 };
}

/** The first words of a Markdown text, plain, for a sheet's preview. */
export function gistOf(markdown: string, max = 180): string {
  const plain = markdown
    .replace(/```[\s\S]*?```/g, ' ')
    .replace(/^#{1,6}\s+/gm, '')
    .replace(/!\[[^\]]*\]\([^)]*\)/g, '')
    .replace(/\[([^\]]*)\]\([^)]*\)/g, '$1')
    .replace(/^\s*(?:[-*+]|\d+\.)\s+(?:\[[ xX]\]\s+)?/gm, '')
    .replace(/^>\s?/gm, '')
    .replace(/[*_`~]/g, '')
    .replace(/\s+/g, ' ')
    .trim();
  return plain.length > max ? plain.slice(0, max - 1).trimEnd() + '…' : plain;
}
