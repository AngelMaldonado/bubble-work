// What the minimap (components/Minimap.svelte) lists: sections, each a jump,
// with their entries as coloured dashes. The board's sections are its bands;
// a grill's are its rounds.
import type { Lifecycle } from './api';
import { bandFace, bandName, bandOrder } from './bands';
import { t } from './i18n';

/** One dash: the element it jumps to (by id) and what it says on hover. */
export type MapEntry = { anchor: string; name: string; dot?: string };
/** A heading with its dashes; `dot` colours the dashes that bring none. */
export type MapSection = { key: string; anchor: string; label: string; icon?: string; dot: string; items: MapEntry[] };

/** The board's bands, buoyancy order. Empty bands are dropped: a dash
 *  column with a gap in it just looks broken. */
export function bandSections(items: { id: string; name: string; life: Lifecycle }[]): MapSection[] {
  return bandOrder
    .map((band) => ({
      key: band,
      anchor: 'band-' + band,
      label: bandName(band),
      icon: bandFace(band),
      dot: `var(--${band})`,
      items: items.filter((i) => i.life === band).map((i) => ({ anchor: 'bw-' + i.id, name: i.name })),
    }))
    .filter((s) => s.items.length > 0);
}

export type GrillState = 'answered' | 'frontier' | 'blocked';
/** The grill's colours: the same as its cards and decision tree. */
export const grillDot: Record<GrillState, string> = { answered: '#22c55e', frontier: '#f97316', blocked: '#475569' };

/** A grill's rounds, in order, each question a dash coloured by its state
 *  (`stateOf`, so a parent answered in the draft already unlocks its child).
 *  A round takes the colour of what is left in it: something to answer now,
 *  else waiting, else all answered. */
export function roundSections<Q extends { id: string; title: string; round: number }>(
  questions: Q[],
  stateOf: (q: Q) => GrillState,
): MapSection[] {
  const rounds = [...new Set(questions.map((q) => q.round))].sort((a, b) => a - b);
  return rounds.map((r) => {
    const qs = questions.filter((q) => q.round === r);
    const states = qs.map(stateOf);
    const left: GrillState = states.includes('frontier') ? 'frontier' : states.includes('blocked') ? 'blocked' : 'answered';
    return {
      key: 'round-' + r,
      anchor: 'round-' + r,
      label: t('Round {r}', { r }),
      dot: grillDot[left],
      items: qs.map((q, i) => ({ anchor: 'q-' + q.id, name: `${q.id} · ${q.title}`, dot: grillDot[states[i]] })),
    };
  });
}
