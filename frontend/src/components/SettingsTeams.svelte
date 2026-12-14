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
  import { api, type Features, type Person, type Team, type TeamFeatureKey, type TeamFeatureValue, type TeamSettings } from '../lib/api';
  import { ISO_DAYS, addHoliday, toggleDay, upcoming } from '../lib/checkout';
  import { WEEKDAYS } from '../lib/week';
  import { TEAM_FEATURES, teamFeatureOn } from '../lib/features';
  import TeamTemplates from './TeamTemplates.svelte';
  import TeamPublicBoard from './TeamPublicBoard.svelte';
  import { teams } from '../lib/teams.svelte';
  import Confirm, { type Doom } from './Confirm.svelte';
  import Loading from './Loading.svelte';
  import Icon from './Icon.svelte';
  import PersonTile from './PersonTile.svelte';
  import DueDate from './DueDate.svelte';
  import InfoIcon from '@lucide/svelte/icons/info';
  import { Portal, Slider, Tooltip } from '@skeletonlabs/skeleton-svelte';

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

  // A team's people, five per page (each team pages on its own).
  const MEMBERS_PER_PAGE = 5;
  let memberPage = $state<Record<string, number>>({});

  // The cycle: every team has one. While the slider is dragged its value is a
  // draft; it is saved when it is let go.
  let draftWeeks = $state<Record<string, number>>({});
  // Today in this browser, for the holidays still to come.
  const todayISO = (() => { const d = new Date(); return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`; })();
  function setCycle(tm: Team, patch: TeamSettings) {
    run(`cycle:${tm.id}`, () => api.setTeamCycle(tm.id, patch));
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
    {@const weeks = draftWeeks[tm.id] ?? tm.cycle_weeks ?? 6}
    {@const cool = tm.cooldown_weeks ?? 2}
    {@const members = tm.members ?? []}
    {@const mPages = Math.max(1, Math.ceil(members.length / MEMBERS_PER_PAGE))}
    {@const mPage = Math.min(memberPage[tm.id] ?? 0, mPages - 1)}
    <div class="set-card team">
      <!-- The name, with what the team is right under it; the actions on the
           right: where you work, and deleting last. -->
      <header class="head">
        <div class="title">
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
          <div class="badges">
            <span class="badge">{tm.personal ? t('personal') : t('shared')}</span>
            <span class="badge">{tm.implicit ? 'lead (global)' : tm.role}</span>
          </div>
        </div>
        <div class="head-acts">
          {#if tm.id === teams.current && !teams.viewing}<span class="badge here">{t('working here')}</span>{:else}
            <button class="btn btn-sm preset-tonal-surface" onclick={() => teams.set(tm.id)}>{t('Work here')}</button>{/if}
          {#if lead && (tm.personal || isAdmin)}
            <button class="btn btn-sm preset-tonal-error" aria-label={t('Delete the team {name}', { name: tm.name })} onclick={() => askDelete(tm)}>
              <Icon of="trash" danger /> {t('Delete')}
            </button>
          {/if}
        </div>
      </header>

      <!-- Which parts of the product this team has. Undecided, the department's
           (Settings → Features). -->
      <h4 class="block-title">{t('Features')}</h4>
      <div class="feats">
        {#each TEAM_FEATURES as f (f.key)}
          {@const own = tm.features?.[f.key] ?? ''}
          {@const on = teamFeatureOn(features, tm, f.key)}
          <!-- One card per feature: the icon in colour if on, in clay if not;
               below, who decides it. -->
          <div class="feat" class:on title={f.upcoming ? t('Coming soon') : undefined}>
            <Icon of={f.icon} tint={on} clay={!on} size="2.4rem" />
            <div class="feat-body">
              <b class="feat-name">{f.label}{#if f.upcoming}<span class="exp">{t('Coming soon')}</span>{:else if f.experimental}<span class="exp">{t('experimental')}</span>{/if}</b>
              <span class="feat-state">
                {on ? (own ? t('On by the team') : t('On, inherited')) : own ? t('Off by the team') : t('Off, inherited')}
              </span>
              {#if lead}
                <span class="seg" role="radiogroup" aria-label={t('{feature} in {team}', { feature: f.label, team: tm.name })}>
                  {#each CHOICES as c (c.value)}
                    <button type="button" role="radio" aria-checked={own === c.value} class:sel={own === c.value}
                      disabled={f.upcoming || !!busy} onclick={() => setFeature(tm, f.key, c.value)}>{c.label}</button>
                  {/each}
                </span>
              {/if}
            </div>
          </div>
        {/each}
      </div>

      <!-- The cycle, as in Shape Up: every team has one. Weeks of building, then
           a cooldown, from the day the first one started. Flow measures each. -->
      <div class="cycle">
        <div class="cycle-head">
          <h4 class="block-title iter-title">{t('Cycle')}
            <Tooltip positioning={{ placement: 'top' }} openDelay={120} closeDelay={60}>
              <Tooltip.Trigger class="info" aria-label={t('What a cycle is')}>
                <InfoIcon class="size-4" />
              </Tooltip.Trigger>
              <Portal>
                <Tooltip.Positioner>
                  <Tooltip.Content class="iter-help">
                    <p>{t('Every team works in cycles, as in Shape Up: some weeks to build (1 to 8), then a cooldown (1 or 2 weeks) to fix, explore and decide what comes next.')}</p>
                    <p>{t('Cycles measures each cycle and each cooldown: what was committed when it started, what got done, what slipped and how long reviews waited. Cycles change nothing about buoyancy: heat keeps its own heat window.')}</p>
                  </Tooltip.Content>
                </Tooltip.Positioner>
              </Portal>
            </Tooltip>
          </h4>
          <span class="faint text-sm">
            {weeks === 1 ? t('1 week') : t('{n} weeks', { n: weeks })} + {cool === 1 ? t('1 week of cooldown') : t('{n} weeks of cooldown', { n: cool })}{#if tm.cycle_start} · {t('since {start}', { start: tm.cycle_start })}{/if} · {t('about to end {n} days before', { n: tm.ending_days ?? 3 })} · {t('Reports wait {n} min', { n: tm.report_expiry_minutes ?? 60 })}{#if tm.checkout_time} · {t('checkout at {time}', { time: tm.checkout_time })}{/if}
          </span>
        </div>
        {#if lead}
          <div class="cycle-edit" class:off={!!busy}>
            <Slider value={[weeks]} min={1} max={8} step={1}
              onValueChange={(e: { value: number[] }) => (draftWeeks[tm.id] = e.value[0])}
              onValueChangeEnd={(e: { value: number[] }) => {
                const w = e.value[0];
                delete draftWeeks[tm.id];
                if (w !== tm.cycle_weeks) setCycle(tm, { cycle_weeks: w });
              }}>
              <div class="slider-head">
                <Slider.Label class="name">{t('Building')}</Slider.Label>
                <span class="said">{weeks === 1 ? t('1 week') : t('{n} weeks', { n: weeks })}</span>
              </div>
              <Slider.Control>
                <Slider.Track><Slider.Range /></Slider.Track>
                <Slider.Thumb index={0} aria-label={t('Weeks of building in {team}', { team: tm.name })}><Slider.HiddenInput /></Slider.Thumb>
              </Slider.Control>
              <Slider.MarkerGroup>
                {#each [1, 2, 3, 4, 5, 6, 7, 8] as m (m)}<Slider.Marker value={m}>{m}</Slider.Marker>{/each}
              </Slider.MarkerGroup>
            </Slider>
            <div class="cycle-row">
              <span class="name">{t('Cooldown')}</span>
              <span class="seg" role="radiogroup" aria-label={t('Cooldown in {team}', { team: tm.name })}>
                {#each [1, 2] as c (c)}
                  <button type="button" role="radio" aria-checked={cool === c} class:sel={cool === c}
                    onclick={() => cool !== c && setCycle(tm, { cooldown_weeks: c })}>{c === 1 ? t('1 week') : t('{n} weeks', { n: c })}</button>
                {/each}
              </span>
              <span class="faint text-sm iter-start">{t('the first one started on')}
                <DueDate quiet value={tm.cycle_start ?? ''} label={t('the first one started on')}
                  onchange={(d) => d && d !== tm.cycle_start && setCycle(tm, { cycle_start: d })} />
              </span>
            </div>
            <!-- How many days before the end the cycle is "about to end": the
                 screen gets a pulsing frame then (CycleFrame). -->
            <div class="cycle-row">
              <span class="name">{t('About to end')}</span>
              <span class="seg" role="radiogroup" aria-label={t('When the cycle is about to end in {team}', { team: tm.name })}>
                {#each [1, 2, 3, 5, 7, 14] as d (d)}
                  {@const cur = tm.ending_days ?? 3}
                  <button type="button" role="radio" aria-checked={cur === d} class:sel={cur === d}
                    onclick={() => cur !== d && setCycle(tm, { ending_days: d })}>{d === 1 ? t('1 day') : t('{n} days', { n: d })}</button>
                {/each}
              </span>
            </div>
            <!-- How long a Report waits for its person's answers after the
                 checkout, before it publishes itself with the recommendations.
                 Someone in several teams gets the shortest. -->
            <div class="cycle-row">
              <span class="name">{t('Reports wait')}</span>
              <span class="seg" role="radiogroup" aria-label={t('How long Reports wait in {team}', { team: tm.name })}>
                {#each [15, 30, 60, 90, 120, 180] as m (m)}
                  {@const cur = tm.report_expiry_minutes ?? 60}
                  <button type="button" role="radio" aria-checked={cur === m} class:sel={cur === m}
                    onclick={() => cur !== m && setCycle(tm, { report_expiry_minutes: m })}>{t('{n} min', { n: m })}</button>
                {/each}
              </span>
            </div>
            <!-- The checkout: when its people's Reports are collected by
                 themselves, on the machines that opted in (bw collect
                 schedule auto, BubbleBar). Each person may set their own. -->
            <div class="cycle-row">
              <span class="name">{t('Checkout')}</span>
              <input class="input time" type="time" value={tm.checkout_time ?? ''} aria-label={t('Checkout time in {team}', { team: tm.name })}
                onchange={(e) => e.currentTarget.value !== (tm.checkout_time ?? '') && setCycle(tm, { checkout_time: e.currentTarget.value })} />
              {#if tm.checkout_time}
                <button type="button" class="btn btn-sm preset-tonal-surface" onclick={() => setCycle(tm, { checkout_time: '' })}>{t('None')}</button>
              {/if}
              <span class="faint text-sm">{tm.checkout_time ? t('Reports are collected then, on the machines that opted in.') : t('No checkout: Reports are collected only by hand.')}</span>
            </div>
            <div class="cycle-row">
              <span class="name">{t('Working days')}</span>
              <span class="seg" role="group" aria-label={t('Working days in {team}', { team: tm.name })}>
                {#each ISO_DAYS as d (d)}
                  {@const days = tm.checkout_days ?? [1, 2, 3, 4, 5]}
                  <button type="button" role="checkbox" aria-checked={days.includes(d)} class:sel={days.includes(d)} title={WEEKDAYS[d % 7]}
                    onclick={() => setCycle(tm, { checkout_days: toggleDay(days, d) })}>{WEEKDAYS[d % 7].slice(0, 3)}</button>
                {/each}
              </span>
            </div>
            <div class="cycle-row holidays">
              <span class="name">{t('Holidays')}</span>
              {#each upcoming(tm.holidays ?? [], todayISO) as h (h)}
                <span class="holiday">{h}<button type="button" aria-label={t('Remove {day}', { day: h })}
                  onclick={() => setCycle(tm, { holidays: (tm.holidays ?? []).filter((x) => x !== h) })}>×</button></span>
              {/each}
              <input class="input date" type="date" min={todayISO} aria-label={t('Add a holiday in {team}', { team: tm.name })}
                onchange={(e) => {
                  const next = addHoliday(tm.holidays ?? [], e.currentTarget.value);
                  e.currentTarget.value = '';
                  if (next !== (tm.holidays ?? [])) setCycle(tm, { holidays: next });
                }} />
            </div>
          </div>
        {/if}
      </div>

      <TeamTemplates team={tm.id} {lead} />

      {#if lead && !tm.personal}
        <TeamPublicBoard team={tm.id} teamName={tm.name} />
      {/if}

      <!-- Who is in the team, five at a time. -->
      <h4 class="block-title users-title">{t('Users')}{#if !tm.personal && members.length}<span class="count">{members.length}</span>{/if}</h4>
      {#if tm.personal}
        <p class="faint text-sm">{t('Only you. To work with someone here, invite them to a project of the team.')}</p>
      {:else}
        <ul class="members">
          {#each members.slice(mPage * MEMBERS_PER_PAGE, (mPage + 1) * MEMBERS_PER_PAGE) as m (m.user)}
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
        {#if mPages > 1}
          <nav class="pager" aria-label={t('Pages')}>
            <span class="faint text-xs">{t('{from}–{to} of {n}', { from: mPage * MEMBERS_PER_PAGE + 1, to: Math.min(members.length, (mPage + 1) * MEMBERS_PER_PAGE), n: members.length })}</span>
            <span class="grow"></span>
            <button type="button" class="btn btn-sm preset-tonal-surface" disabled={mPage === 0} onclick={() => (memberPage[tm.id] = mPage - 1)} aria-label={t('Previous page')}>‹</button>
            {#each Array.from({ length: mPages }, (_, i) => i) as i (i)}
              <button type="button" class="btn btn-sm pg" class:preset-filled-primary-500={i === mPage} class:preset-tonal-surface={i !== mPage}
                aria-current={i === mPage ? 'page' : undefined} onclick={() => (memberPage[tm.id] = i)}>{i + 1}</button>
            {/each}
            <button type="button" class="btn btn-sm preset-tonal-surface" disabled={mPage === mPages - 1} onclick={() => (memberPage[tm.id] = mPage + 1)} aria-label={t('Next page')}>›</button>
          </nav>
        {/if}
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
  .head { display: flex; align-items: flex-start; flex-wrap: wrap; gap: 0.75rem; }
  .title { display: flex; flex-direction: column; align-items: flex-start; gap: 0.4rem; min-width: 0; }
  .badges { display: flex; flex-wrap: wrap; gap: 0.35rem; }
  .head-acts { display: flex; align-items: center; flex-wrap: wrap; gap: 0.5rem; margin-left: auto; }
  /* Every section of a team —features, cycle, templates, users— opens the same
     way: the same room above its title, the same below it. */
  .team { --section-gap: 1.75rem; --title-gap: 0.6rem; }
  .block-title { margin: var(--section-gap) 0 var(--title-gap); font-size: 1.05rem; font-weight: 700; }
  /* The team's name in the display face, large: it is the heading of its
     card. Editing keeps the same face and size, so the name does not jump
     when clicked. One weight only (see `.display` in app.css). */
  .name, .name-edit { font-family: var(--font-display); font-size: 1.65rem; font-weight: 400; line-height: 1.15; letter-spacing: 0.01em; }
  .name { margin: 0; }
  .name.editable { padding: 0.1rem 0.4rem; margin-left: -0.4rem; border-radius: 8px; cursor: text; }
  .name.editable:hover { background: var(--hover); box-shadow: inset 0 0 0 1px var(--line); }
  .name-edit { width: min(22rem, 100%); padding: 0.1rem 0.4rem; margin-left: -0.4rem; }
  /* Bigger than before: they say what the team is and what you are in it. */
  .badge { padding: 0.2rem 0.65rem; border-radius: 999px; font-size: 0.88rem; font-weight: 700; background: var(--hover); color: var(--muted); }
  .badge.here { background: color-mix(in oklab, var(--accent) 18%, transparent); color: var(--text); }
  .members { margin: 0; padding: 0; list-style: none; }
  /* Apart from the templates above: a rule and room, then the title. */
  .users-title { display: flex; align-items: center; gap: 0.5rem; }
  .users-title .count { padding: 0.05rem 0.5rem; border-radius: 999px; background: var(--hover); color: var(--muted); font-size: 0.8rem; font-weight: 700; }
  .pager { display: flex; align-items: center; gap: 0.35rem; margin-top: 0.7rem; }
  .pager .grow { flex: 1; }
  .pager .pg { min-width: 2.2rem; justify-content: center; }
  .role-pick { width: 9rem; flex: 0 1 9rem; }
  .role-fixed { padding: 0.2rem 0.6rem; border-radius: 999px; background: var(--hover); color: var(--muted); font-size: 0.88rem; font-weight: 700; }
  .grow { flex: 1; min-width: 0; }
  /* The new team's name keeps a usable width: on a phone the button drops below it. */
  .create .grow { flex-basis: 12rem; }
  .iter-title { display: inline-flex; align-items: center; gap: 0.35rem; }
  .cycle { display: grid; gap: var(--title-gap); margin-top: var(--section-gap); }
  .cycle-head { display: flex; align-items: baseline; flex-wrap: wrap; gap: 0.4rem 0.8rem; }
  .cycle-head .block-title { margin: 0; }
  .cycle-edit { display: grid; gap: 0.9rem; max-width: 40rem; }
  .cycle-edit.off { opacity: 0.55; pointer-events: none; }
  .cycle-edit :global([data-scope='slider'][data-part='marker-group']) { position: relative; height: 1.1rem; margin-top: 0.15rem; }
  .slider-head { display: flex; align-items: baseline; margin-bottom: 0.35rem; }
  .cycle-edit :global(.name), .cycle-row .name { font-size: 1rem; font-weight: 600; }
  .said { margin-left: auto; font-size: 0.92rem; font-weight: 700; }
  .cycle-row { display: flex; align-items: center; flex-wrap: wrap; gap: 0.6rem 1rem; }
  .cycle-row .input.time { width: 7.5rem; }
  .cycle-row .input.date { width: 10rem; }
  .holiday { display: inline-flex; align-items: center; gap: 0.25rem; padding: 0.1rem 0.25rem 0.1rem 0.6rem; border-radius: 999px; background: var(--line); font-size: 0.84rem; font-variant-numeric: tabular-nums; }
  .holiday button { width: 1.3rem; height: 1.3rem; border-radius: 999px; color: var(--muted); line-height: 1; }
  .holiday button:hover { background: var(--hover); color: var(--text); }
  .cycle :global(.info) { display: grid; place-content: center; width: 24px; height: 24px; border-radius: 999px; color: var(--muted); }
  .cycle :global(.info:hover), .cycle :global(.info[data-state='open']) { background: var(--hover); color: var(--text); }
  :global([data-scope='tooltip'][data-part='content'].iter-help) { display: grid; gap: 0.4rem; width: 20rem; max-width: 85vw; white-space: normal; font-weight: 500; line-height: 1.45; text-align: left; }
  .iter-start { display: inline-flex; align-items: center; gap: 0.5rem; }
  .exp { font-size: 0.75rem; font-weight: 500; padding: 0.05rem 0.4rem; border-radius: 999px; border: 1px solid var(--line); color: var(--muted); }
  .feats { display: grid; grid-template-columns: repeat(auto-fill, minmax(15rem, 1fr)); gap: 0.6rem; }
  .feat { display: flex; align-items: flex-start; gap: 0.7rem; padding: 0.7rem 0.8rem; border-radius: 12px; border: 1px solid var(--line); background: var(--hover); }
  .feat.on { background: color-mix(in oklab, var(--color-success-500) 9%, transparent); }
  .feat-body { display: grid; gap: 0.2rem; min-width: 0; }
  .feat-name { display: inline-flex; align-items: center; flex-wrap: wrap; gap: 0.45rem; font-size: 1rem; }
  .feat-state { color: var(--muted); font-size: 0.82rem; }
  .seg { display: inline-flex; margin-top: 0.25rem; padding: 2px; border-radius: 999px; background: var(--line); justify-self: start; }
  .seg button { padding: 0.15rem 0.7rem; border-radius: 999px; color: var(--muted); font-size: 0.84rem; }
  .seg button.sel { background: var(--surface, #fff); color: var(--text); font-weight: 700; box-shadow: 0 1px 2px rgb(0 0 0 / 0.12); }
  .seg button:not(.sel):hover { color: var(--text); }
</style>
