<script lang="ts">
  import FilterPick from './FilterPick.svelte';
  import { t } from '../lib/i18n';
  // Teams: the CONTEXTS of work.
  //
  // A team has its projects, objectives, sequence, calendar, inbox and channel;
  // one team's things do not mix with another's. A global lead is lead of every
  // team that is not personal. A personal team is one person's private context:
  // only they see it. Someone else is invited to a PROJECT of the team, not to
  // the team.
  import { api, type Features, type Person, type Team, type TeamFeatureKey, type TeamFeatureValue } from '../lib/api';
  import { TEAM_FEATURES, teamFeatureOn } from '../lib/features';
  import TeamTemplates from './TeamTemplates.svelte';
  import { teams } from '../lib/teams.svelte';
  import Confirm, { type Doom } from './Confirm.svelte';
  import Loading from './Loading.svelte';
  import Icon from './Icon.svelte';
  import PersonTile from './PersonTile.svelte';

  // `features`: the department's, to say what a team inherits.
  let { me, features }: { me: Person; features: Features } = $props();
  const isAdmin = $derived(me.role === 'lead');

  let people = $state<Person[]>([]);
  let error = $state('');
  let busy = $state('');
  let doom = $state<Doom>(null);
  let newName = $state('');
  let adding = $state<Record<string, string>>({});
  let renaming = $state<Record<string, string>>({});

  const hasPersonal = $derived(teams.list.some((tm) => tm.personal && tm.owner === me.id));

  async function load() {
    try {
      const [ps] = await Promise.all([api.people(), teams.load()]);
      people = ps.filter((p) => !('deleted_at' in p && (p as { deleted_at?: string }).deleted_at));
      error = '';
    } catch (e) {
      error = (e as Error).message;
    }
  }
  load();

  async function run(what: string, p: () => Promise<unknown>) {
    busy = what;
    error = '';
    try {
      await p();
      await teams.load();
    } catch (e) {
      error = (e as Error).message;
    } finally {
      busy = '';
    }
  }

  const nameOf = (p: Person) => p.display_name || p.email;
  const byId = $derived(new Map(people.map((p) => [p.id, p])));

  // Renaming: the name IS the field. A click opens it, Enter or leaving saves,
  // Escape leaves it as it was.
  function commitRename(tm: Team) {
    const n = (renaming[tm.id] ?? '').trim();
    delete renaming[tm.id];
    if (n && n !== tm.name) run(`ren:${tm.id}`, () => api.renameTeam(tm.id, n));
  }
  const ROLES = [{ value: 'member', label: 'member' }, { value: 'lead', label: 'lead' }];
  const outside = (tm: Team) => people.filter((p) => !tm.members?.some((m) => m.user === p.id));

  function createShared() {
    const name = newName.trim();
    if (!name) return;
    run('new', async () => {
      await api.createTeam(name);
      newName = '';
    });
  }

  // Features per team: inherits (the department's), on or off.
  const CHOICES: { value: TeamFeatureValue; label: string }[] = [
    { value: '', label: t('Inherits') },
    { value: 'on', label: t('Yes') },
    { value: 'off', label: t('No') },
  ];
  function setFeature(tm: Team, key: TeamFeatureKey, value: TeamFeatureValue) {
    if ((tm.features?.[key] ?? '') === value) return;
    run(`feat:${tm.id}`, () => api.setTeamFeature(tm.id, key, value));
  }

  // Iterations: a length, and the day the first one started (its weekday is
  // the day each one starts). Choosing a length without a day starts from the
  // most recent Monday.
  function lastMonday() {
    const d = new Date();
    d.setDate(d.getDate() - ((d.getDay() + 6) % 7));
    return d.toISOString().slice(0, 10);
  }
  function setIteration(tm: Team, weeks: number, start: string) {
    const day = weeks ? start || tm.iteration_start || lastMonday() : '';
    run(`iter:${tm.id}`, () => api.setTeamIteration(tm.id, weeks, day));
  }

  function askDelete(tm: Team) {
    doom = {
      title: t('Delete the team «{name}»?', { name: tm.name }),
      body: t('Only a team without projects can be deleted. Its objectives, dates, ideas and channel go with it.'),
      verb: t('Delete'),
      go: () => run(`del:${tm.id}`, () => api.deleteTeam(tm.id)),
    };
  }
</script>

<section class="set-section">

  {#if error}<p class="set-err" role="alert">{error}</p>{/if}

  {#if isAdmin}
    <div class="set-card create">
      <h3>{t('New team')}</h3>
      <form class="set-row" onsubmit={(e) => { e.preventDefault(); createShared(); }}>
        <input class="input grow" placeholder={t('Team name (e.g. Operations)')} bind:value={newName}
          autocomplete="off" data-1p-ignore data-lpignore="true" data-bwignore data-form-type="other" />
        <button class="btn btn-sm preset-filled-primary-500" disabled={!newName.trim() || !!busy}>
          {#if busy === 'new'}<Loading compact label={t('Creating')} />{:else}{t('Create team')}{/if}
        </button>
      </form>
      {#if !hasPersonal}
        <div class="set-row personal">
          <span class="faint text-sm">{t('Your private context, for your own projects.')}</span>
          <button class="btn btn-sm preset-tonal-primary" disabled={!!busy}
            onclick={() => run('personal', () => api.createPersonalTeam())}>
            {#if busy === 'personal'}<Loading compact label={t('Creating')} />{:else}🔒 {t('Create my personal team')}{/if}
          </button>
        </div>
      {/if}
    </div>
  {/if}

  {#each teams.list as tm (tm.id)}
    {@const lead = tm.role === 'lead'}
    <div class="set-card team">
      <header class="head">
        {#if lead && renaming[tm.id] !== undefined}
          <input class="input name-edit" bind:value={renaming[tm.id]} aria-label={t('Team name')}
            {@attach (el: HTMLInputElement) => { el.focus(); el.select(); }}
            onblur={() => commitRename(tm)}
            onkeydown={(e) => { if (e.key === 'Enter') commitRename(tm); if (e.key === 'Escape') delete renaming[tm.id]; }}
            autocomplete="off" data-1p-ignore data-lpignore="true" data-bwignore data-form-type="other" />
        {:else if lead}
          <!-- The name is edited by clicking it, like a project's in the column. -->
          <button class="name editable" title={t('Rename')} onclick={() => (renaming[tm.id] = tm.name)}>
            {tm.personal ? '🔒 ' : ''}{tm.name}
          </button>
        {:else}
          <h3 class="name">{tm.personal ? '🔒 ' : ''}{tm.name}</h3>
        {/if}
        <span class="badge">{tm.personal ? t('personal') : t('shared')}</span>
        <span class="badge">{tm.implicit ? 'lead (global)' : tm.role}</span>
        {#if tm.id === teams.current && !teams.viewing}<span class="badge here">{t('working here')}</span>{:else}
          <button class="btn btn-sm preset-tonal-surface" onclick={() => teams.set(tm.id)}>{t('Work here')}</button>{/if}
        {#if lead && (tm.personal || isAdmin)}
          <button class="btn btn-sm preset-tonal-error ml-auto" aria-label={t('Delete the team {name}', { name: tm.name })} onclick={() => askDelete(tm)}>
            <Icon of="trash" danger /> {t('Delete')}
          </button>
        {/if}
      </header>

      <!-- Which parts of the product this team has. Undecided, the department's
           (Settings → Features). -->
      <div class="feats">
        {#each TEAM_FEATURES as f (f.key)}
          {@const own = tm.features?.[f.key] ?? ''}
          {@const on = teamFeatureOn(features, tm, f.key)}
          <!-- One card per feature: the icon in colour if on, in clay if not;
               below, who decides it. -->
          <div class="feat" class:on>
            <Icon of={f.icon} tint={on} clay={!on} size="2.4rem" />
            <div class="feat-body">
              <b class="feat-name">{f.label}{#if f.experimental} <span class="exp">experimental</span>{/if}</b>
              <span class="feat-state">
                {on ? (own ? t('On by the team') : t('On, inherited')) : own ? t('Off by the team') : t('Off, inherited')}
              </span>
              {#if lead}
                <span class="seg" role="radiogroup" aria-label={t('{feature} in {team}', { feature: f.label, team: tm.name })}>
                  {#each CHOICES as c (c.value)}
                    <button type="button" role="radio" aria-checked={own === c.value} class:sel={own === c.value}
                      disabled={!!busy} onclick={() => setFeature(tm, f.key, c.value)}>{c.label}</button>
                  {/each}
                </span>
              {/if}
            </div>
          </div>
        {/each}
      </div>

      <!-- Without iterations, nothing is measured per iteration: the flow says so. -->
      <div class="iter">
        <b>{t('Iterations')}</b>
        {#if lead}
          <select value={tm.iteration_weeks ?? 0} disabled={!!busy} aria-label={t('Iteration length of {team}', { team: tm.name })}
            onchange={(e) => setIteration(tm, Number(e.currentTarget.value), tm.iteration_start ?? '')}>
            <option value={0}>{t('None')}</option>
            {#each [1, 2, 3, 4] as w (w)}
              <option value={w}>{w === 1 ? t('1 week') : t('{n} weeks', { n: w })}</option>
            {/each}
          </select>
          {#if tm.iteration_weeks}
            <label class="faint text-sm">{t('the first one started on')}
              <input type="date" value={tm.iteration_start ?? ''} disabled={!!busy}
                onchange={(e) => e.currentTarget.value && setIteration(tm, tm.iteration_weeks ?? 0, e.currentTarget.value)} />
            </label>
          {/if}
        {:else}
          <span class="faint text-sm">
            {tm.iteration_weeks ? (tm.iteration_weeks === 1 ? t('1 week, since {start}', { start: tm.iteration_start ?? '' }) : t('{n} weeks, since {start}', { n: tm.iteration_weeks, start: tm.iteration_start ?? '' })) : t('none')}
          </span>
        {/if}
      </div>

      <TeamTemplates team={tm.id} {lead} />

      {#if tm.personal}
        <p class="faint text-sm">{t('Only you. To work with someone here, invite them to a project of the team.')}</p>
      {:else}
        <ul class="members">
          {#each tm.members ?? [] as m (m.user)}
            {@const p = byId.get(m.user)}
            <PersonTile person={p} name={m.name || t('Person')} you={m.user === me.id}>
              {#snippet meta()}{p?.display_name ? p.email : ''}{/snippet}
              {#snippet actions()}
                {#if m.global}
                  <!-- A global lead is lead of every shared team: their row does not
                       change that, so changing it is not offered. -->
                  <span class="role-fixed" title={t('Lead of every shared team')}>{t('global lead')}</span>
                {:else if lead}
                  <span class="role-pick">
                    <FilterPick items={ROLES} value={m.role} allowEmpty={false} label={t('Role of {name} in {team}', { name: m.name, team: tm.name })}
                      onchange={(r) => r && r !== m.role && run(`role:${tm.id}`, () => api.setTeamMember(tm.id, m.user, r as 'lead' | 'member'))} />
                  </span>
                  <button class="btn btn-sm preset-tonal-surface" aria-label={t('Remove {name} from {team}', { name: m.name, team: tm.name })}
                    onclick={() => run(`rm:${tm.id}`, () => api.removeTeamMember(tm.id, m.user))}>{t('Remove')}</button>
                {:else}
                  <span class="role-fixed">{m.role}</span>
                {/if}
              {/snippet}
            </PersonTile>
          {:else}
            <li class="faint text-sm">{t('Nobody yet.')}</li>
          {/each}
        </ul>
        {#if lead && outside(tm).length}
          <form class="set-row add" onsubmit={(e) => { e.preventDefault(); const u = adding[tm.id]; if (u) run(`add:${tm.id}`, () => api.setTeamMember(tm.id, u, 'member')); adding[tm.id] = ''; }}>
            <span class="grow">
              <!-- Function binding, not plain `adding[tm.id]`: a freshly created team
                   has no key yet, and binding `undefined` to a prop with a default
                   (`$bindable('')`) is a Svelte error that takes Settings down. -->
              <FilterPick items={outside(tm).map((p) => ({ value: p.id, label: nameOf(p) }))}
                bind:value={() => adding[tm.id] ?? '', (v) => (adding[tm.id] = v)}
                any={t('Add someone…')} label={t('Add to {team}', { team: tm.name })} />
            </span>
            <button class="btn btn-sm preset-tonal-primary" disabled={!adding[tm.id] || !!busy}>{t('Add member')}</button>
          </form>
        {/if}
      {/if}
    </div>
  {/each}
</section>

<Confirm bind:ask={doom} />

<style>
  .create { display: grid; gap: 0.6rem; }
  .personal { justify-content: space-between; flex-wrap: wrap; gap: 0.5rem; }
  .team { display: grid; gap: 0.6rem; }
  .head { display: flex; align-items: center; flex-wrap: wrap; gap: 0.5rem; }
  .name { margin: 0; font-size: 1.1rem; font-weight: 700; }
  .name.editable { padding: 0.1rem 0.35rem; margin-left: -0.35rem; border-radius: 8px; cursor: text; }
  .name.editable:hover { background: var(--hover); box-shadow: inset 0 0 0 1px var(--line); }
  .name-edit { width: min(18rem, 100%); font-size: 1rem; font-weight: 700; }
  /* Bigger than before: they say what the team is and what you are in it. */
  .badge { padding: 0.2rem 0.65rem; border-radius: 999px; font-size: 0.8rem; font-weight: 700; background: var(--hover); color: var(--muted); }
  .badge.here { background: color-mix(in oklab, var(--accent) 18%, transparent); color: var(--text); }
  .members { margin: 0; padding: 0; list-style: none; }
  .role-pick { width: 9rem; flex: 0 1 9rem; }
  .role-fixed { padding: 0.2rem 0.6rem; border-radius: 999px; background: var(--hover); color: var(--muted); font-size: 0.8rem; font-weight: 700; }
  .grow { flex: 1; min-width: 0; }
  .iter { display: flex; align-items: center; flex-wrap: wrap; gap: 0.6rem; margin-top: 0.7rem; }
  .iter select, .iter input { padding: 0.2rem 0.4rem; border: 1px solid var(--line); border-radius: 8px; background: var(--surface); }
  .exp { font-size: 0.68rem; font-weight: 500; padding: 0.05rem 0.4rem; border-radius: 999px; border: 1px solid var(--line); color: var(--muted); }
  .feats { display: grid; grid-template-columns: repeat(auto-fill, minmax(15rem, 1fr)); gap: 0.6rem; }
  .feat { display: flex; align-items: flex-start; gap: 0.7rem; padding: 0.7rem 0.8rem; border-radius: 12px; border: 1px solid var(--line); background: var(--hover); }
  .feat.on { background: color-mix(in oklab, var(--color-success-500) 9%, transparent); }
  .feat-body { display: grid; gap: 0.2rem; min-width: 0; }
  .feat-name { font-size: 0.92rem; }
  .feat-state { color: var(--muted); font-size: 0.76rem; }
  .seg { display: inline-flex; margin-top: 0.25rem; padding: 2px; border-radius: 999px; background: var(--line); justify-self: start; }
  .seg button { padding: 0.15rem 0.7rem; border-radius: 999px; color: var(--muted); font-size: 0.78rem; }
  .seg button.sel { background: var(--surface, #fff); color: var(--text); font-weight: 700; box-shadow: 0 1px 2px rgb(0 0 0 / 0.12); }
  .seg button:not(.sel):hover { color: var(--text); }
</style>
