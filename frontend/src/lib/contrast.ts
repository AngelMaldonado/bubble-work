// Colour arithmetic for the backdrop: how much of a colour the background can
// take before text stops being readable, and the text tones that go with it.
//
// Pure functions, no DOM: the same numbers the CSS produces (app.css mixes in
// OKLab and composites the soft pools over the base), computed ahead so the
// slider's 100% is "as strong as it gets while every text keeps 4.5:1"
// (WCAG AA), per colour and per mode, instead of a fixed percentage.

type Lab = [number, number, number];
type Rgb = [number, number, number]; // linear sRGB, 0–1

export type Mode = 'light' | 'dark';

/** Text tones, as OKLCH lightness; the hue and a little chroma come from the
 *  chosen colour, so text harmonises with its background. */
const INK: Record<Mode, { text: number; muted: number; faint: number }> = {
  light: { text: 0.24, muted: 0.37, faint: 0.43 },
  dark: { text: 0.97, muted: 0.85, faint: 0.76 },
};

/** The theme's own backgrounds (bubble.css surface-100/200 and 950/dark bg-2). */
const BASE: Record<Mode, { top: Lab; bottom: Lab }> = {
  light: { top: lch(0.97, 0.008, 265), bottom: lch(0.93, 0.012, 265) },
  dark: { top: lch(0.18, 0.02, 265), bottom: lch(0.14, 0.02, 265) },
};

/** The soft pools' strength relative to the base mix (app.css). */
export const POOL = { top: 1.4, bottom: 1.1 };
/** The most any colour may take, readable or not: past this it stops being a
 *  tint and becomes a wall. */
export const MAX_MIX = 0.32;
/** The least the slider's 0 gives. */
export const MIN_MIX = 0.03;
const AA = 4.5;
/** The light grain's strongest opacity (lib/backdrop.svelte.ts), and how much
 *  it darkens the page on average at that opacity. Its dark specks multiply
 *  (noise ~82% white) and its light specks screen back most of it; a margin is
 *  kept for what is left. The ceiling assumes the most grain, so moving the
 *  grain slider never breaks contrast. */
export const LIGHT_GRAIN_MAX = 0.8;
const LIGHT_GRAIN_DARKEN = 0.09 * LIGHT_GRAIN_MAX;

function lch(l: number, c: number, h: number): Lab {
  const r = (h * Math.PI) / 180;
  return [l, c * Math.cos(r), c * Math.sin(r)];
}

function toLinear(v: number) {
  return v <= 0.04045 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4;
}
function toGamma(v: number) {
  return v <= 0.0031308 ? 12.92 * v : 1.055 * v ** (1 / 2.4) - 0.055;
}

function hexToRgb(hex: string): Rgb {
  const n = parseInt(hex.slice(1), 16);
  return [toLinear(((n >> 16) & 255) / 255), toLinear(((n >> 8) & 255) / 255), toLinear((n & 255) / 255)];
}

function rgbToLab([r, g, b]: Rgb): Lab {
  const l = Math.cbrt(0.4122214708 * r + 0.5363143132 * g + 0.0514459929 * b);
  const m = Math.cbrt(0.2119034982 * r + 0.6806335145 * g + 0.1073710877 * b);
  const s = Math.cbrt(0.0883024619 * r + 0.2817188376 * g + 0.6299787005 * b);
  return [
    0.2104542553 * l + 0.793617785 * m - 0.0040720468 * s,
    1.9779984951 * l - 2.428592205 * m + 0.4505937099 * s,
    0.0259040371 * l + 0.7827717662 * m - 0.808675766 * s,
  ];
}

function labToRgb([L, a, b]: Lab): Rgb {
  const l = (L + 0.3963377774 * a + 0.2158037573 * b) ** 3;
  const m = (L - 0.1055613458 * a - 0.0638541728 * b) ** 3;
  const s = (L - 0.0894841775 * a - 1.291485548 * b) ** 3;
  const clip = (v: number) => Math.min(1, Math.max(0, v));
  return [
    clip(4.0767416621 * l - 3.3077115913 * m + 0.2309699292 * s),
    clip(-1.2684380046 * l + 2.6097574011 * m - 0.3413193965 * s),
    clip(-0.0041960863 * l - 0.7034186147 * m + 1.707614701 * s),
  ];
}

/** `color-mix(in oklab, x p, y)`. */
function mix(x: Lab, y: Lab, p: number): Lab {
  return [x[0] * p + y[0] * (1 - p), x[1] * p + y[1] * (1 - p), x[2] * p + y[2] * (1 - p)];
}

/** A colour at `alpha` painted over `under`, as the browser composites
 *  (in gamma-encoded sRGB). */
function over(top: Lab, alpha: number, under: Lab): Rgb {
  const t = labToRgb(top).map(toGamma);
  const u = labToRgb(under).map(toGamma);
  return t.map((v, i) => toLinear(v * alpha + u[i] * (1 - alpha))) as Rgb;
}

function luminance([r, g, b]: Rgb) {
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
}

export function contrast(a: Rgb, b: Rgb) {
  const [x, y] = [luminance(a), luminance(b)].sort((p, q) => q - p);
  return (x + 0.05) / (y + 0.05);
}

/** The colour's hue and chroma, in OKLCH. */
export function hueOf(hex: string): { h: number; c: number } {
  const [, a, b] = rgbToLab(hexToRgb(hex));
  return { h: ((Math.atan2(b, a) * 180) / Math.PI + 360) % 360, c: Math.hypot(a, b) };
}

/** The three text tones for a colour in a mode, as CSS. */
export function inks(hex: string, mode: Mode): { text: string; muted: string; faint: string } {
  const { h, c } = hueOf(hex);
  // A whisper of the hue: enough to belong to the colour, never enough to
  // read as coloured text. A grey pick keeps grey text.
  const k = Math.min(0.035, c * 0.25);
  const f = (l: number, scale: number) => `oklch(${l} ${(k * scale).toFixed(4)} ${h.toFixed(1)})`;
  const L = INK[mode];
  return { text: f(L.text, 0.6), muted: f(L.muted, 1), faint: f(L.faint, 1) };
}

/** The background at its most tinted spots for a given mix: under each pool. */
function worstBackgrounds(tint: Lab, p: number, mode: Mode): Rgb[] {
  const top = mix(tint, BASE[mode].top, p);
  const bottom = mix(tint, BASE[mode].bottom, p * 0.8);
  return [
    labToRgb(top),
    over(tint, Math.min(1, p * POOL.top), top),
    over(tint, Math.min(1, p * POOL.bottom), bottom),
  ];
}

/** Does every text tone keep AA over the whole background at this mix? */
export function readable(hex: string, p: number, mode: Mode): boolean {
  const tint = rgbToLab(hexToRgb(hex));
  const { h, c } = hueOf(hex);
  const k = Math.min(0.035, c * 0.25);
  const L = INK[mode];
  const tones = [L.text, L.muted, L.faint].map((l) => labToRgb(lch(l, k, h)));
  const dim = mode === 'light' ? 1 - LIGHT_GRAIN_DARKEN : 1;
  return worstBackgrounds(tint, p, mode)
    .map((bg) => bg.map((v) => v * dim) as Rgb)
    .every((bg) => tones.every((tone) => contrast(tone, bg) >= AA));
}

/** The strongest mix of this colour that stays readable in this mode. */
export function maxMix(hex: string, mode: Mode): number {
  if (readable(hex, MAX_MIX, mode)) return MAX_MIX;
  let lo = 0;
  let hi = MAX_MIX;
  for (let i = 0; i < 20; i++) {
    const mid = (lo + hi) / 2;
    if (readable(hex, mid, mode)) lo = mid;
    else hi = mid;
  }
  return lo;
}

/** The slider (0–100) as a mix for this colour and mode: 100 is the readable
 *  ceiling, never past it. */
export function mixFor(hex: string, intensity: number, mode: Mode): number {
  const top = maxMix(hex, mode);
  const floor = Math.min(MIN_MIX, top);
  return Math.min(top, floor + ((top - floor) * Math.max(0, Math.min(100, intensity))) / 100);
}

// ---- the controls' colour ----
//
// Buttons, switches, sliders, checkboxes and focus rings read the theme's
// `primary` scale. It is generated from the backdrop's colour —same hue, the
// theme's lightness steps— with two floors that keep the UI accessible in
// both modes:
//   - text on a filled control: 4.5:1 (white or near-black, whichever holds);
//   - a control against the page behind it: 3:1 (WCAG's non-text minimum).
// A grey pick stays grey: the floors are met with lightness, not saturation.

export const STEPS = [50, 100, 200, 300, 400, 500, 600, 700, 800, 900, 950] as const;
/** The theme's lightness per step (bubble.css), and each step's share of the
 *  peak chroma. */
const STEP_L = [0.96, 0.92, 0.86, 0.79, 0.72, 0.64, 0.56, 0.47, 0.39, 0.31, 0.24];
const STEP_C = [0.16, 0.26, 0.42, 0.63, 0.84, 1, 0.89, 0.74, 0.58, 0.42, 0.26];
/** The steps controls are drawn with: 500 everywhere, 400 for the dark mode's
 *  switches, 600 for links and hovers. They get the floors. */
const CONTROL_STEPS = new Set([400, 500, 600]);
const NON_TEXT = 3;
const ON_LIGHT = lch(0.2, 0.02, 265); // near-black text on a light control
const ON_DARK = lch(0.99, 0.004, 265); // near-white text on a dark control

const css = ([L, a, b]: Lab) => {
  const c = Math.hypot(a, b);
  const h = ((Math.atan2(b, a) * 180) / Math.PI + 360) % 360;
  return `oklch(${L.toFixed(3)} ${c.toFixed(4)} ${h.toFixed(1)})`;
};

export type ControlScale = { steps: Record<number, string>; contrast: Record<number, string> };

/** The page behind the controls, at this backdrop. */
function pageAt(hex: string, intensity: number, mode: Mode): Rgb {
  return labToRgb(mix(rgbToLab(hexToRgb(hex)), BASE[mode].top, mixFor(hex, intensity, mode)));
}

export function controlScale(hex: string, intensity: number, mode: Mode): ControlScale {
  const { h, c } = hueOf(hex);
  const peak = Math.min(c, 0.2);
  const page = pageAt(hex, intensity, mode);
  const steps: Record<number, string> = {};
  const contrastOf: Record<number, string> = {};
  STEPS.forEach((step, i) => {
    const chroma = peak * STEP_C[i];
    const at = (L: number) => lch(L, chroma, h);
    const textOn = (L: number) => {
      const bg = labToRgb(at(L));
      const dark = contrast(labToRgb(ON_LIGHT), bg);
      const light = contrast(labToRgb(ON_DARK), bg);
      return dark >= light ? { ink: ON_LIGHT, ratio: dark } : { ink: ON_DARK, ratio: light };
    };
    let L = STEP_L[i];
    if (CONTROL_STEPS.has(step)) {
      // The nearest lightness to the theme's that meets both floors.
      const ok = (x: number) => textOn(x).ratio >= AA && contrast(labToRgb(at(x)), page) >= NON_TEXT;
      if (!ok(L)) {
        let best = L;
        for (let d = 0.01; d <= 0.7; d += 0.01) {
          if (L - d >= 0.15 && ok(L - d)) { best = L - d; break; }
          if (L + d <= 0.95 && ok(L + d)) { best = L + d; break; }
        }
        L = best;
      }
    }
    steps[step] = css(at(L));
    contrastOf[step] = css(textOn(L).ink);
  });
  return { steps, contrast: contrastOf };
}

/** For tests: does a step meet both floors? */
export function controlOk(hex: string, intensity: number, mode: Mode, step: number): boolean {
  const s = controlScale(hex, intensity, mode);
  const parse = (v: string) => {
    const [L, C, H] = v.slice(6, -1).split(' ').map(Number);
    return labToRgb(lch(L, C, H));
  };
  const fill = parse(s.steps[step]);
  return contrast(parse(s.contrast[step]), fill) >= AA && contrast(fill, pageAt(hex, intensity, mode)) >= NON_TEXT;
}
