// The features on show: the department's (`features`), qualified by what each
// team decides (`team_features`). A team's value if it says one; otherwise the
// department's. My space does not belong to a team: always global.
import type { Features, Team, TeamFeatureKey } from './api';
import { t } from './i18n';

/** Per-team switches. `experimental` ones are labelled so and start off on a
 *  new instance. Core features have no switch. Evaluated at load: changing
 *  the language reloads the page. */
export const TEAM_FEATURES: { key: TeamFeatureKey; label: string; icon: string; experimental?: boolean; help: string }[] = [
  { key: 'sequence', label: t('Sequence'), icon: 'compass', help: t("the team's execution order") },
  { key: 'roadmap', label: t('Roadmap'), icon: 'map', help: t('the calendar as a road') },
  { key: 'code', label: t('Code'), icon: 'tools', help: t('linked repositories, GitHub and BW-n') },
  { key: 'artifacts', label: t('Artifacts'), icon: 'question', help: t("agents' grills and ephemeral markdown") },
  { key: 'inventory', label: t('Inventory'), icon: 'key', help: t('servers, domains and services') },
  { key: 'fury', label: t('AI Fury'), icon: 'furious', experimental: true, help: t('the important things that are breaking') },
  { key: 'grillme', label: t('Grill Me'), icon: 'search', experimental: true, help: t('planning with an AI on the server') },
];

/** On for this team? Without a team, the department's value. */
export function teamFeatureOn(global: Features, team: Pick<Team, 'features'> | undefined, key: TeamFeatureKey): boolean {
  const v = team?.features?.[key];
  if (v === 'on') return true;
  if (v === 'off') return false;
  return !!global[key];
}

/** The ids of the teams that have a feature switched on. */
export function teamsWith(global: Features, teams: (Pick<Team, 'features'> & { id: string })[], key: TeamFeatureKey): string[] {
  return teams.filter((t) => teamFeatureOn(global, t, key)).map((t) => t.id);
}

/** The features as the viewer sees them: the current team's or, in "All
 *  teams", on if any team in view has it. */
export function effectiveFeatures(global: Features, teams: Pick<Team, 'features'>[]): Features {
  const out: Features = { ...global };
  for (const { key } of TEAM_FEATURES) {
    out[key] = teams.length ? teams.some((t) => teamFeatureOn(global, t, key)) : !!global[key];
  }
  return out;
}
