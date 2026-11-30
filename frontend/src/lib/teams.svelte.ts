// The team being worked in: a CONTEXT.
//
// Each team has its projects, objectives, sequence, calendar, inbox and
// channel, and one's things do not mix with another's. The choice is stored in
// `prefs.team`, which is exactly what the server uses as the default team —
// also for the AI —: what is shown here is where anything without a team goes.
//
// "All teams" is something else: a VIEW that gathers the shared teams one
// belongs to, to read them at once — anyone in two or more has it. It is not a team, so it never goes to
// `prefs.team` (the server would keep sending team-less things to the last
// real team) and is never a creation target: creating asks for a concrete
// team. Personal teams — yours too — are left out. It is remembered per person
// in this browser, apart from the preference.
import { api, type Team, type Workspace } from './api';

const viewKey = (owner: string) => `bw.team-view.${owner}`;

/** What the team picker sends when "All teams" is chosen. It is not a
 *  PocketBase id (15 chars a-z0-9): no team is called that. */
export const ALL_TEAMS = '*all';

class Teams {
  list = $state<Team[]>([]);
  current = $state('');
  owner = '';
  /** asked for the "All teams" view; counts only if allowed to have it */
  all = $state(false);
  /** is a global lead: the only one who leads all shared teams */
  global = $state(false);

  /** The chosen team, or the first one. */
  get team(): Team | undefined {
    return this.list.find((t) => t.id === this.current) ?? this.list[0];
  }

  /** The teams included in "All teams": the non-personal ones. */
  get sharedTeams(): Team[] {
    return this.list.filter((t) => !t.personal);
  }

  /** Is the view offered? To anyone with at least two shared teams to gather. */
  get canAll() {
    return this.sharedTeams.length > 1;
  }

  /** Is "All teams" being viewed? */
  get viewing() {
    return this.all && this.canAll;
  }

  async load() {
    const owner = api.me?.id ?? '';
    if (!owner) return;
    const [out, prefs] = await Promise.all([api.teams(), api.prefs(true).catch(() => ({}) as { team?: string })]);
    if (api.me?.id !== owner) return;
    this.owner = owner;
    this.global = api.me?.role === 'lead';
    this.list = out.teams;
    const want = prefs.team && out.teams.some((t) => t.id === prefs.team) ? prefs.team : out.default;
    this.current = want || out.teams[0]?.id || '';
    try {
      this.all = localStorage.getItem(viewKey(owner)) === 'all';
    } catch {
      this.all = false;
    }
  }

  /** Entering a team: leaves "All teams" and makes it the current one. */
  async set(id: string) {
    this.showAll(false);
    if (id === this.current) return;
    this.current = id;
    await api.setPrefs({ team: id }).catch(() => {});
  }

  /** Pick the team new things go to, WITHOUT leaving "All teams": the
   *  planner offers it while the view is open. It is the same preference as
   *  entering a team (the server's and the AI's default team). */
  async pick(id: string) {
    if (id === this.current) return;
    this.current = id;
    await api.setPrefs({ team: id }).catch(() => {});
  }

  /** Open or close "All teams". Does not touch `prefs.team`. */
  showAll(on: boolean) {
    this.all = on;
    try {
      if (this.owner) localStorage.setItem(viewKey(this.owner), on ? 'all' : 'team');
    } catch {
      // without storage, the view lasts as long as the tab
    }
  }

  mine(teamId?: string) {
    return !!teamId && this.list.some((t) => t.id === teamId);
  }

  leads(teamId?: string) {
    return this.list.find((t) => t.id === teamId)?.role === 'lead';
  }

  /** Does this person lead what is in view? One team: that team. "All
   *  teams": any team gathered there — and a lead's screen then gathers the
   *  teams they lead (`ledInView`; for the global lead, all). Any screen whose
   *  shape depends on being a lead asks THIS, not the global role nor "leads
   *  some team": the same person is a lead in one team and a member in
   *  another. */
  get leadsHere(): boolean {
    if (this.viewing) return this.sharedTeams.some((t) => t.role === 'lead');
    return this.leads(this.current);
  }

  /** Is this team's stuff in a LEAD's screen (the planner)? One team: the
   *  chosen one. "All teams": the shared teams they lead. */
  ledInView(teamId?: string) {
    if (this.viewing) return !!teamId && this.sharedTeams.some((t) => t.id === teamId && t.role === 'lead');
    return teamId === this.current;
  }

  /** The teams a lead's screen gathers (see `ledInView`). */
  get ledTeams(): string[] {
    if (this.viewing) return this.sharedTeams.filter((t) => t.role === 'lead').map((t) => t.id);
    return this.current ? [this.current] : [];
  }

  name(teamId?: string) {
    return this.list.find((t) => t.id === teamId)?.name ?? '';
  }

  /** Is this team's stuff in what is being viewed? In "All teams", if it is a
   *  shared one; otherwise, if it is the chosen one. For things that have a
   *  team and are not a project: events, objectives. */
  inView(teamId?: string) {
    if (this.viewing) return !!teamId && this.sharedTeams.some((t) => t.id === teamId);
    return teamId === this.current;
  }

  /** Is this project in the view? One without a team always is. In "All
   *  teams", those of shared teams; a team not in your list is, for a global
   *  lead, someone else's personal one (left out), and for anyone else a
   *  project you were invited to (kept). Outside that view, those of the
   *  chosen team, and those of a team that is not yours (you were invited to
   *  THAT project) always, apart. */
  inScope(w: Pick<Workspace, 'team'>) {
    if (!w.team) return true;
    if (this.viewing) return this.mine(w.team) ? this.inView(w.team) : !this.global;
    return !this.mine(w.team) || w.team === this.current;
  }

  shared(w: Pick<Workspace, 'team'>) {
    return !!w.team && !this.mine(w.team);
  }
}

export const teams = new Teams();
