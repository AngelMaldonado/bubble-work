// The manifest's PNG icons, generated from the same drawing as the favicon.
//
// Why generate them instead of drawing them: the favicon is an SVG with two
// radial gradients, and a hand-made PNG beside it drifts from the SVG as soon as
// someone touches either one. This computes the same gradients pixel by pixel,
// so the installed icon and the tab icon are literally the same drawing.
//
// Why PNG and not the SVG in the manifest: Chrome accepts an SVG, but iOS does
// not — `apple-touch-icon` must be a bitmap, and without it the icon of the app
// installed on an iPhone is a screenshot.
//
// No dependencies: `zlib` ships with node, and an unfiltered PNG is a header,
// the deflated data and a CRC. Run it by hand when the drawing changes
// (`node scripts/icons.mjs`), not on every build: these are four files that
// never change.
import { deflateSync } from 'node:zlib';
import { mkdirSync, writeFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const OUT = join(dirname(fileURLToPath(import.meta.url)), '..', 'public', 'icons');

/** The same stops as `favicon.svg`, in the same order. */
const BODY = [
  [0.0, [0xff, 0x8a, 0x5c]],
  [0.55, [0xf2, 0x55, 0x1f]],
  [1.0, [0xc9, 0x3c, 0x12]],
];

/** Interpolates a gradient of stops at `t` ∈ [0,1]. */
function ramp(stops, t) {
  const x = Math.min(1, Math.max(0, t));
  for (let i = 1; i < stops.length; i++) {
    const [p0, c0] = stops[i - 1];
    const [p1, c1] = stops[i];
    if (x <= p1) {
      const k = p1 === p0 ? 0 : (x - p0) / (p1 - p0);
      return c0.map((v, j) => v + (c1[j] - v) * k);
    }
  }
  return stops.at(-1)[1];
}

/** One channel over another, with alpha. */
const over = (dst, src, a) => dst.map((v, i) => src[i] * a + v * (1 - a));

/**
 * The drawing, at `size` pixels.
 *
 * `pad` leaves room around it for a «maskable» icon: Android crops the icon to
 * whatever shape the launcher wants, and a sphere touching the edge comes out
 * bitten. `bg` paints the background instead of leaving it transparent, which
 * is what that same crop needs.
 */
function draw(size, { pad = 0, bg = null } = {}) {
  const px = Buffer.alloc(size * size * 4);
  // The SVG draws on a 64 canvas with a centred sphere of radius 28.
  const unit = size * (1 - pad * 2);
  const off = size * pad;
  const cx = off + unit * 0.5;
  const cy = off + unit * 0.5;
  const r = (unit * 28) / 64;
  // Centres and radii of the two gradients, as fractions of the circle's BOX,
  // which is what an SVG `radialGradient` resolves them against.
  const box = r * 2;
  const g = [
    { cx: cx - r + box * 0.38, cy: cy - r + box * 0.34, r: box * 0.72 },
    { cx: cx - r + box * 0.34, cy: cy - r + box * 0.3, r: box * 0.26 },
  ];

  for (let y = 0; y < size; y++) {
    for (let x = 0; x < size; x++) {
      const i = (y * size + x) * 4;
      let rgb = bg ? [...bg] : [0, 0, 0];
      let a = bg ? 1 : 0;

      // Antialias by distance to the edge: a hard-pixel circle looks jagged
      // precisely at the size people look at most, the small one.
      const d = Math.hypot(x + 0.5 - cx, y + 0.5 - cy);
      const cover = Math.min(1, Math.max(0, r + 0.5 - d));
      if (cover > 0) {
        const body = ramp(BODY, Math.hypot(x + 0.5 - g[0].cx, y + 0.5 - g[0].cy) / g[0].r);
        const sheen = Math.min(
          1,
          Math.max(0, 1 - Math.hypot(x + 0.5 - g[1].cx, y + 0.5 - g[1].cy) / g[1].r),
        );
        const lit = over(body, [255, 255, 255], sheen * 0.85);
        rgb = a ? over(rgb, lit, cover) : lit;
        a = a + (1 - a) * cover;
      }
      px[i] = Math.round(rgb[0]);
      px[i + 1] = Math.round(rgb[1]);
      px[i + 2] = Math.round(rgb[2]);
      px[i + 3] = Math.round(a * 255);
    }
  }
  return px;
}

function crc32(buf) {
  let c = ~0;
  for (const b of buf) {
    c ^= b;
    for (let k = 0; k < 8; k++) c = (c >>> 1) ^ (0xedb88320 & -(c & 1));
  }
  return ~c >>> 0;
}

function chunk(type, data) {
  const head = Buffer.alloc(8);
  head.writeUInt32BE(data.length, 0);
  head.write(type, 4, 'ascii');
  const crc = Buffer.alloc(4);
  crc.writeUInt32BE(crc32(Buffer.concat([head.subarray(4), data])), 0);
  return Buffer.concat([head, data, crc]);
}

function png(size, px) {
  const ihdr = Buffer.alloc(13);
  ihdr.writeUInt32BE(size, 0);
  ihdr.writeUInt32BE(size, 4);
  ihdr[8] = 8; // 8 bits per channel
  ihdr[9] = 6; // RGBA
  // Each row is prefixed by its filter byte, and ours is 0: no filter.
  const raw = Buffer.alloc(size * (size * 4 + 1));
  for (let y = 0; y < size; y++) {
    raw[y * (size * 4 + 1)] = 0;
    px.copy(raw, y * (size * 4 + 1) + 1, y * size * 4, (y + 1) * size * 4);
  }
  return Buffer.concat([
    Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]),
    chunk('IHDR', ihdr),
    chunk('IDAT', deflateSync(raw, { level: 9 })),
    chunk('IEND', Buffer.alloc(0)),
  ]);
}

mkdirSync(OUT, { recursive: true });
const made = [
  ['icon-192.png', 192, {}],
  ['icon-512.png', 512, {}],
  // `maskable` gets padding and background: the launcher crops to any shape it wants.
  ['icon-maskable-512.png', 512, { pad: 0.12, bg: [0xff, 0xff, 0xff] }],
  // iOS handles neither SVG nor transparency gracefully: solid background, no padding.
  ['apple-touch-icon.png', 180, { bg: [0xff, 0xff, 0xff] }],
];
for (const [name, size, opts] of made) {
  writeFileSync(join(OUT, name), png(size, draw(size, opts)));
  console.log(`${name}  ${size}x${size}`);
}
