import { api } from './api';
import { ALL_TEAMS } from './teams.svelte';
import { inks, mixFor, controlScale, STEPS, LIGHT_GRAIN_MAX, type Mode } from './contrast';
import { PALETTE } from './palette';

// The app's backdrop: a colour with grain, chosen by each person for each team
// (`prefs.team_themes`, keyed by team id; "All teams" has its own, under
// ALL_TEAMS). The same colour reads right in light and dark: it is mixed into
// the theme's own background (app.css), never painted as is, so a vivid pick
// becomes a pastel by day and a deep tint by night.

export type Backdrop = {
  /** the colour, as a hex string */
  color: string;
  /** how much of it shows, 0–100 */
  intensity: number;
  /** how much grain, 0–100 */
  grain: number;
};

export { PALETTE };

export const DEFAULT: Backdrop = { color: PALETTE[0], intensity: 100, grain: 100 };

const HEX = /^#[0-9a-f]{6}$/i;
const clamp = (n: unknown, d: number) => (typeof n === 'number' && n >= 0 && n <= 100 ? Math.round(n) : d);

function valid(b: Partial<Backdrop> | undefined): Backdrop {
  return {
    color: typeof b?.color === 'string' && HEX.test(b.color) ? b.color : DEFAULT.color,
    intensity: clamp(b?.intensity, DEFAULT.intensity),
    grain: clamp(b?.grain, DEFAULT.grain),
  };
}

/** The most grain each mode takes. Dark blends it soft-light, which does not
 *  dim the page, so it can be strong. Light multiplies a white-biased grain:
 *  it darkens a little on average, which lib/contrast.ts counts (LIGHT_GRAIN). */
const GRAIN_MAX = { light: LIGHT_GRAIN_MAX, dark: 0.95 };
/** The slider's curve: the eye notices grain late, so the low end rises
 *  faster and the whole range is visible. */
const grainAt = (g: number, mode: Mode) => GRAIN_MAX[mode] * Math.pow(Math.max(0, Math.min(100, g)) / 100, 0.6);

/** The CSS custom properties a backdrop sets, one set per mode (app.css picks
 *  by `data-mode`). Intensity 100 is the strongest mix that keeps every text
 *  readable (lib/contrast.ts), and text takes the colour's hue. */
export function backdropVars(b: Backdrop): Record<string, string> {
  const out: Record<string, string> = { '--tint': b.color };
  for (const mode of ['light', 'dark'] as Mode[]) {
    const m = mode === 'light' ? 'l' : 'd';
    const ink = inks(b.color, mode);
    out[`--tint-mix-${m}`] = `${(mixFor(b.color, b.intensity, mode) * 100).toFixed(1)}%`;
    out[`--grain-${m}`] = grainAt(b.grain, mode).toFixed(3);
    out[`--ink-${m}`] = ink.text;
    out[`--ink-muted-${m}`] = ink.muted;
    out[`--ink-faint-${m}`] = ink.faint;
  }
  return out;
}

class Backdrops {
  themes = $state<Record<string, Backdrop>>({});

  /** From preferences already read (the app reads them once at start). */
  take(value?: Record<string, Partial<Backdrop>>) {
    const out: Record<string, Backdrop> = {};
    for (const [k, v] of Object.entries(value ?? {})) if (k) out[k] = valid(v);
    this.themes = out;
  }

  /** A team's backdrop (or "All teams"' with ALL_TEAMS). */
  of(team: string): Backdrop {
    return this.themes[team] ?? DEFAULT;
  }

  /** Show it without saving: while a slider is being dragged. */
  preview(team: string, b: Backdrop) {
    this.themes = { ...this.themes, [team]: valid(b) };
  }

  async set(team: string, b: Backdrop) {
    this.themes = { ...this.themes, [team]: valid(b) };
    await api.setPrefs({ team_themes: this.themes });
  }

  async reset(team: string) {
    const next = { ...this.themes };
    delete next[team];
    this.themes = next;
    await api.setPrefs({ team_themes: next });
  }
}
export const backdrops = new Backdrops();

/** The theme's `primary` scale, generated from the backdrop for one mode
 *  (lib/contrast.ts): buttons, switches, sliders and focus follow the colour,
 *  with accessible floors. */
export function controlVars(b: Backdrop, mode: Mode): Record<string, string> {
  const { steps, contrast } = controlScale(b.color, b.intensity, mode);
  const out: Record<string, string> = {};
  for (const step of STEPS) {
    out[`--color-primary-${step}`] = steps[step];
    out[`--color-primary-contrast-${step}`] = contrast[step];
  }
  return out;
}

let painted: Backdrop | null = null;
let watching = false;
const modeNow = (): Mode => (document.documentElement.dataset.mode === 'dark' ? 'dark' : 'light');

/** Paint the page with a backdrop: the background (both modes' values, picked
 *  by CSS) and the controls' scale (the current mode's, repainted when the
 *  mode changes). */
export function applyBackdrop(b: Backdrop) {
  if (typeof document === 'undefined') return;
  painted = b;
  const root = document.documentElement;
  for (const [k, v] of Object.entries({ ...backdropVars(b), ...controlVars(b, modeNow()) })) root.style.setProperty(k, v);
  paintBars();
  if (!watching) {
    watching = true;
    new MutationObserver(() => {
      if (!painted) return;
      for (const [k, v] of Object.entries(controlVars(painted, modeNow()))) root.style.setProperty(k, v);
      paintBars();
    }).observe(root, { attributes: true, attributeFilter: ['data-mode'] });
  }
}

/** The phone's own bars (Android's status and navigation bars, the browser's
 *  toolbar) in the backdrop's colour at the top of the page, as `theme-color`
 *  says. Resolved through the page's own CSS (the mix depends on the mode),
 *  then to hex through a canvas, which every browser reads in that meta. */
function paintBars() {
  const meta = document.querySelector<HTMLMetaElement>('meta[name="theme-color"]');
  if (!meta || !document.body) return;
  const probe = document.createElement('i');
  probe.style.cssText = 'position:absolute;width:0;height:0;background:color-mix(in oklab, var(--tint) var(--tint-mix), var(--bg))';
  document.body.append(probe);
  const color = getComputedStyle(probe).backgroundColor;
  probe.remove();
  const ctx = document.createElement('canvas').getContext('2d');
  if (!ctx || !color) return;
  ctx.fillStyle = color;
  ctx.fillRect(0, 0, 1, 1);
  const [r, g, b] = ctx.getImageData(0, 0, 1, 1).data;
  meta.content = '#' + [r, g, b].map((n) => n.toString(16).padStart(2, '0')).join('');
}

export { ALL_TEAMS };
