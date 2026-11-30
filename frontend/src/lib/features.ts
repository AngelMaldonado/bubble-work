// The switched features: the department's (`features`), qualified by what each
// team decides (`team_features`). A team's value if it says one; otherwise the
// department's. Only Code and the experimental ones are switched: the views
// (planner, sequence, roadmap, flow, inventory, My space) are opt-in per
// person in their sidebar (lib/sidebar.svelte.ts), and artifacts are core.
import type { Features, Team, TeamFeatureKey } from './api';
import { t } from './i18n';

/** Per-team switches. `upcoming` locks the Settings controls without changing
 *  saved or effective values. Changing the language reloads the page. */
export const TEAM_FEATURES: { key: TeamFeatureKey; label: string; icon: string; experimental?: boolean; upcoming?: boolean; help: string }[] = [
  { key: 'code', label: t('Code'), icon: 'tools', help: t('linked repositories, GitHub and BW-n') },
  { key: 'fury', label: t('AI Fury'), icon: 'furious', experimental: true, upcoming: true, help: t('the important things that are breaking') },
  { key: 'grillme', label: t('Grill Me'), icon: 'search', experimental: true, help: t('planning with an AI on the server') },
  { key: 'watcher', label: t('Watcher'), icon: 'eyes', experimental: true, upcoming: true, help: t('wraps up each stretch of work and adds to the fury; needs AI fury') },
  { key: 'dumper', label: t('Dumper'), icon: 'dump', experimental: true, upcoming: true, help: t('labels what comes into the Dump and groups it into themes; needs the AI') },
  { key: 'betting', label: t('Betting table'), icon: 'chips', help: t('Shape Up planning: pitches, bets for a cycle, and an Inbox of bets. Off, the team plans by hand in Sequence and its Inbox is what was assigned and not seen') },
];

/** On for this team? Without a team, the department's value. */
export function teamFeatureOn(global: Features, team: Pick<Team, 'features'> | undefined, key: TeamFeatureKey): boolean {
  const v = team?.features?.[key];
  if (v === 'on') return true;
  if (v === 'off') return false;
  return !!global[key];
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
