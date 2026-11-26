/**
 * What the four priorities mean, and the map that decides them.
 *
 * NOT in `mock.ts`, where these used to live: they are not invented data. The
 * server derives a thread's priority from impact × urgency with exactly this
 * table (`internal/bubble` — `thread_priority`), and this is the copy a person
 * reads before choosing an impact and an urgency. A legend that disagrees with
 * the rule it explains is worse than no legend, so when one moves, both do.
 */

import { t } from './i18n';

/** code · name · what it is · what happens. Evaluated at load: changing the
 *  language reloads the page. */
export const priorityMeaning: [string, string, string, string][] = [
  ['P1', t('Critical'), t('Operation stopped'), t('Interrupts any work')],
  ['P2', t('High'), t('Strong impact, but there is a workaround'), t('Handled quickly')],
  ['P3', t('Normal'), t('Normal necessary work'), t('Goes into planning')],
  ['P4', t('Low'), t('Improvement, nice-to-have'), 'Backlog'],
];

/** Impact × urgency, the same square the server computes from. */
export const priorityMap = {
  cols: [t('High urgency'), t('Medium urgency'), t('Low urgency')],
  rows: [
    [t('High impact'), 'P1', 'P2', 'P3'],
    [t('Medium impact'), 'P2', 'P2', 'P3'],
    [t('Low impact'), 'P3', 'P3', 'P4'],
  ],
};

/** The map's levels, in the words the server stores for `impact` and
 *  `urgency`, in the map's order (rows top to bottom, columns left to right).
 *  Read by POSITION, not by label: the labels are display text and change with
 *  the language. */
export const LEVELS = ['high', 'mid', 'low'] as const;

/** The priority impact × urgency gives on the map; empty without both. */
export function priorityOf(impact?: string, urgency?: string): string {
  if (!impact || !urgency) return '';
  const r = LEVELS.indexOf(impact as (typeof LEVELS)[number]);
  const c = LEVELS.indexOf(urgency as (typeof LEVELS)[number]);
  if (r < 0 || c < 0) return '';
  return priorityMap.rows[r][c + 1];
}
