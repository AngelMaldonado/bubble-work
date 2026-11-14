// The piece that represents an inventory item.
//
// A single set: the 3dicons renders, in their two themes. There was a second —
// hand-drawn SVGs for server, cloud, database, domain and network, which that
// set does not cover — and it was removed: two visual families in the same
// gallery look like two apps glued together, and having the exact concept does
// not make up for the grid breaking in half. Where the literal object is
// missing, the recognisable one wins: a computer for a VPS, a padlock for a
// credential.
//
// The piece's NAME is stored, never the image: the image is already on
// everyone's disk, and storing it per row would be a copy per group of
// something that does not change.

/** When nobody chose anything: a box. Having a generic one is what keeps the
 *  gallery from looking broken the day someone invents a group called
 *  "other". */
const ANY = 'cube';

/** What is drawn on a tile.
 *
 *  Two kinds, not one with exceptions: a RENDER is an image that already
 *  carries its volume and colour, and a BRAND is a monochrome silhouette the
 *  screen gives both. Mixing them into one type forced the tile to guess which
 *  one it had by looking at the path. */
export type Piece =
  | { kind: 'render'; still: string; lit: string }
  | { kind: 'brand'; mask: string; hex: string };

/** `si:cloudflare` is a brand; anything else, a 3dicons piece. The prefix is in
 *  the same field on purpose: it is the same decision — what this represents —
 *  and two columns for one decision are two places to end up half-done. */
export function piece(art: string, hex = ''): Piece {
  if (art.startsWith('si:')) {
    const slug = art.slice(3);
    return { kind: 'brand', mask: `/logos/${slug}.svg`, hex: hex || '888888' };
  }
  return { kind: 'render', still: still(art), lit: lit(art) };
}

/** At rest: the volume without colour. Forty painted pieces compete with each
 *  other and none reads; in clay, what reads is the shape and the name. */
export const still = (art: string) => `/3dicons/clay/${art || ANY}.png`;

/** And on hover, the same piece painted — the one you are looking at and only
 *  that one. */
export const lit = (art: string) => `/3dicons/color/${art || ANY}.png`;

/** When nobody chose: the word decides. A group called "Domains" should not
 *  also have to pick an icon, and this list's order is part of the answer —
 *  "mail servers" gets the first one that matches. The patterns match names
 *  people write, in Spanish and English: they are data, not UI text. */
const GUESS: [RegExp, string][] = [
  [/dominio|dns|domain|url/i, 'link'],
  [/vps|servidor|server|host|maquina|máquina|computad|equipo|laptop/i, 'computer'],
  [/nube|cloud|aws|azure|gcp|sphere/i, 'sphere'],
  [/base de datos|database|postgres|mysql|sqlite|almacen|storage|bucket|s3|disco/i, 'locker'],
  [/red|network|cdn|proxy|balance|wifi|internet/i, 'wifi'],
  [/licencia|licen|clave|llave|token|credencial|suscrip/i, 'key'],
  [/correo|mail|smtp|buzon|buzón/i, 'mail'],
  [/certificad|ssl|tls|seguridad|firewall/i, 'sheild'],
  [/respaldo|backup|copia|archivo|carpeta/i, 'folder'],
  [/servicio|saas|api|integrac|herramienta/i, 'setting'],
  [/pago|cobro|tarjeta|factura|costo/i, 'card'],
  [/monitor|metric|grafica|gráfica|reporte/i, 'chart'],
  [/tiempo|renovac|vence|calendario/i, 'calender'],
];

export const guess = (text: string) =>
  (GUESS.find(([re]) => re.test(text)) ?? [null, ANY])[1] as string;
