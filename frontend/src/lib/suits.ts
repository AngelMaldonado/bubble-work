// A pitch's card: the suit is the kind that weighs most among its Dump notes,
// the rank how strongly the Dump says it (both derived on the server). A pitch
// with no notes is a wild card, ★: a lead's own.
import { t } from './i18n';

const SUIT: Record<string, string> = { bug: '♥', request: '♦', idea: '♣', chore: '♠', question: '♠' };

export const suitOf = (p: { kind?: string }) => (p.kind && SUIT[p.kind]) || '★';
export const rankOf = (p: { rank?: string }) => p.rank || '';

/** What a suit says, for a tooltip. */
export function suitName(p: { kind?: string }) {
  switch (p.kind) {
    case 'bug': return t('♥ mostly bugs');
    case 'request': return t('♦ mostly requests');
    case 'idea': return t('♣ mostly ideas');
    case 'chore': case 'question': return t('♠ mostly chores and questions');
    default: return t('★ a wild card: a lead’s own');
  }
}
