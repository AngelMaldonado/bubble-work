// The backdrop's 100% is the strongest tint that keeps every text readable
// (4.5:1, WCAG AA), for every colour and in both modes.
import { expect, test } from 'bun:test';
import { MAX_MIX, maxMix, mixFor, readable, type Mode } from '../src/lib/contrast';
import { PALETTE } from '../src/lib/palette';

const MODES: Mode[] = ['light', 'dark'];
const EXTREMES = ['#ffff00', '#00ffff', '#ff00ff', '#000000', '#ffffff', '#ff0000', '#0000ff'];

test('every colour stays readable at 100%, in both modes', () => {
  for (const hex of [...PALETTE, ...EXTREMES]) {
    for (const mode of MODES) {
      expect(readable(hex, mixFor(hex, 100, mode), mode)).toBe(true);
    }
  }
});

test('the palette still tints visibly at 100%', () => {
  for (const hex of PALETTE) {
    for (const mode of MODES) expect(maxMix(hex, mode)).toBeGreaterThan(0.08);
  }
});

test('never past the design ceiling, and 0 is the floor', () => {
  for (const hex of PALETTE) {
    for (const mode of MODES) {
      expect(mixFor(hex, 100, mode)).toBeLessThanOrEqual(MAX_MIX);
      expect(mixFor(hex, 0, mode)).toBeLessThanOrEqual(0.03);
    }
  }
});

test('controls meet the floors: text on them 4.5:1, them on the page 3:1', async () => {
  const { controlOk } = await import('../src/lib/contrast');
  for (const hex of [...PALETTE, ...EXTREMES]) {
    for (const mode of MODES) {
      for (const intensity of [0, 50, 100]) {
        for (const step of [400, 500, 600]) {
          if (!controlOk(hex, intensity, mode, step)) throw new Error(`${hex} ${mode} ${intensity}% step ${step}`);
        }
      }
    }
  }
});
