// Brand logos, written to disk from `simple-icons`.
//
// They are GENERATED, not versioned — the honest difference from the 3dicons
// renders: those were downloaded once from someone else's CDN and live here
// because that CDN may move; these come from a dependency pinned in
// package.json, and three and a half thousand files in the repository would
// dirty every diff for nothing a single line cannot reproduce.
//
// One monochrome file per brand. The screen sets the colour: the tile draws the
// SVG as a MASK and paints its background — grey at rest, the brand colour on
// hover. With a plain image it would take two files per logo for the same
// effect.
//
// The SVGs are licensed CC0; the BRAND still belongs to its owner. Showing the
// Cloudflare logo to say «this runs on Cloudflare» is nominative use, which is
// exactly what it is for.
import { copyFileSync, mkdirSync, readdirSync, writeFileSync, rmSync } from 'node:fs';
import * as si from 'simple-icons';

const OUT = new URL('../public/logos/', import.meta.url);
rmSync(OUT, { recursive: true, force: true });
mkdirSync(OUT, { recursive: true });

const index = [];
for (const key of Object.keys(si)) {
  const icon = si[key];
  if (!icon?.slug || !icon?.path) continue;
  writeFileSync(
    new URL(`${icon.slug}.svg`, OUT),
    `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><path d="${icon.path}"/></svg>`,
  );
  index.push({ slug: icon.slug, title: icon.title, hex: icon.hex });
}
// Brands simple-icons does not carry (Codex, Antigravity): versioned beside this
// script, from LobeHub's icons (`@lobehub/icons-static-svg`, MIT). Same shape —
// one monochrome SVG per brand, drawn as a mask — so the screen cannot tell them
// apart. Not added to the index: they are client logos, not searchable brands.
const EXTRA = new URL('./logos-extra/', import.meta.url);
for (const file of readdirSync(EXTRA)) {
  if (file.endsWith('.svg')) copyFileSync(new URL(file, EXTRA), new URL(file, OUT));
}
// The index is loaded whole so it can be searched; that is why it holds only
// what search needs, and the drawing is fetched separately when it must be drawn.
writeFileSync(new URL('index.json', OUT), JSON.stringify(index));
console.log(`${index.length} logos in public/logos`);
