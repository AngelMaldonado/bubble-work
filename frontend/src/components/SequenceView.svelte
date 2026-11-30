<script lang="ts">
  import { api, avatarUrl, type Board, type Person } from '../lib/api';
  import { resource } from '../lib/resource.svelte';
  import { lastOpenBubble } from '../lib/filters.svelte';
  import SequenceCanvas from './SequenceCanvas.svelte';
  import type { SeqThread } from './SequencePane.svelte';
  import PopButton from './PopButton.svelte';
  import { teams } from '../lib/teams.svelte';
  import { t } from '../lib/i18n';

  // `onTeams`: in "All teams", the teams in view; the others are not offered.
  let { me, onopen, onopenboard, onTeams }: { me: Person; onopen?: (slug: string, seq: number) => void; onopenboard?: (slug: string) => void; onTeams?: string[] } = $props();
  const seqTeams = $derived(onTeams ? teams.sharedTeams.filter((t) => onTeams.includes(t.id)) : teams.sharedTeams);
  // Everyone's line is for the leads of the team in view; the rest see theirs.
  const isLead = $derived(teams.leadsHere);
  // svelte-ignore state_referenced_locally
  let scope = $state<'all' | 'mine'>(teams.leadsHere ? 'all' : 'mine');
  let mode = $state<'tasks' | 'bubbles'>('tasks');
  $effect(() => { if (!isLead) scope = 'mine'; });
  // A lead reads everyone's board; the rest, their own. Another person, role
  // or view starts empty and reads again.
  // In "All teams" personal work does not even travel: the server trims it.
  const seq = resource(
    () => Promise.all([isLead ? api.allBoard(teams.viewing ? 'shared' : '') : api.readPlanner().then((d) => d.board), api.people()])
      .then(([b, ps]) => ({ board: b as Board | null, people: Object.fromEntries(ps.map((p) => [p.id, { name: p.display_name || p.email, avatar: avatarUrl(p, '64x64') }])) })),
    { key: () => [me.id, isLead, teams.viewing], initial: { board: null, people: {} }, watch: ['threads', 'bubbles', 'memberships'], debounce: 180 },
  );
  const board = $derived(seq.data.board);
  const people = $derived<Record<string, { name: string; avatar: string }>>(seq.data.people);
  const error = $derived(seq.error);
  const load = () => seq.reload();
  // The sequence belongs to ONE team: its projects (those of another team you
  // were invited to never enter any line of yours).
  const teamOf = (ws: string) => board?.workspaces.find((w) => w.id === ws)?.team;
  const inTeam = (ws: string) => !teams.current || teamOf(ws) === teams.current;
  const own = (id?: string) => !!board?.bubbles.find((b) => b.id===id)?.owners?.includes(me.id);
  const mine = (t: { assignees?: string[]; bubble?: string }) => !!t.assignees?.includes(me.id) || own(t.bubble);
  function persons(ids: string[]) { return ids.map((id) => ({id,name:people[id]?.name ?? t('Person unavailable'),avatar:people[id]?.avatar || undefined})); }
  // "All teams": the sequence of ONE team at a time, on the whole canvas; the
  // title is the menu to switch team. No global line mixes them, and
  // reordering belongs to whoever enters the team. Which one is shown is kept
  // by the browser: it does not touch `prefs.team`.
  const pickKey = $derived(`bubble.sequence.team.${me.id}`);
  let picked = $state('');
  $effect(() => { try { picked = localStorage.getItem(pickKey) ?? ''; } catch { picked = ''; } });
  function pick(id: string) { picked = id; try { localStorage.setItem(pickKey, id); } catch { /* no storage: this visit only */ } }
  const shown = $derived(teams.viewing
    ? (seqTeams.find((t) => t.id === picked) ?? seqTeams[0] ?? null)
    : null);
  const shownRows = $derived(shown ? rowsWhere((ws) => teamOf(ws) === shown.id) : []);
  const rows = $derived<SeqThread[]>(rowsWhere(inTeam));
  function rowsWhere(inTeam: (ws: string) => boolean): SeqThread[] { return mode==='tasks'
    ? (board?.threads ?? []).filter((t) => inTeam(t.workspace) && (scope==='all' || mine(t))).map((t) => ({id:t.id,seq:t.seq,name:t.name,project:board?.workspaces.find((w) => w.id===t.workspace)?.name ?? '',workspace:t.workspace,bubble:board?.bubbles.find((b) => b.id===t.bubble)?.name ?? '',priority:t.priority,sequence:t.sequence ?? 0,rank:t.sequence_rank ?? 0,step:t.step,done:t.heat.lifecycle==='closed',review:t.state_group==='review',due:t.due_date?.slice(0,10),assignees:persons(t.assignees ?? [])}))
    : (board?.bubbles ?? []).filter((b) => inTeam(b.workspace)).filter((b) => scope==='all' || b.owners?.includes(me.id) || board?.threads.some((t) => t.bubble===b.id && t.assignees?.includes(me.id))).map((b) => ({id:b.id,name:b.name,project:board?.workspaces.find((w) => w.id===b.workspace)?.name ?? '',workspace:b.workspace,bubble:'',priority:b.priority,sequence:b.sequence ?? 0,rank:b.sequence_rank ?? 0,done:b.closed,due:b.due_date?.slice(0,10),assignees:persons(b.owners ?? [])})); }
  function open(row: SeqThread) {
    if (mode==='tasks') { const t=board?.threads.find((t) => t.id===row.id);const ws=board?.workspaces.find((w) => w.id===t?.workspace);if(t&&ws) onopen?.(ws.slug,t.seq); }
    else { const b=board?.bubbles.find((b) => b.id===row.id);const ws=board?.workspaces.find((w) => w.id===b?.workspace);if(b&&ws) {lastOpenBubble.set(b.id);onopenboard?.(ws.slug);} }
  }
</script>
{#snippet filters()}
  <!-- Beside the zoom: whose and what, in columns. The team is the column's;
       in "All teams" it is picked in the title. A non-lead only sees their own,
       and it says so. -->
  <PopButton label={t('Sequence filters')} active={mode === 'bubbles' || (isLead && scope === 'mine')}>
    {#snippet children()}
      <div class="seq-filters" role="dialog" aria-label={t('Sequence filters')}>
        <div class="cols">
          <section>
            <h5>{t('Whose')}</h5>
            {#if isLead}
              <div class="list" role="group" aria-label={t('scope')}>
                <button class:on={scope==='all'} aria-pressed={scope==='all'} onclick={() => scope='all'}><span class="box" aria-hidden="true"></span>{t('Team')}</button>
                <button class:on={scope==='mine'} aria-pressed={scope==='mine'} onclick={() => scope='mine'}><span class="box" aria-hidden="true"></span>{t('Mine')}</button>
              </div>
            {:else}
              <p class="only">{t('Mine')}</p>
            {/if}
          </section>
          <section>
            <h5>{t('What')}</h5>
            <div class="list" role="group" aria-label={t('Sequence content')}>
              <button class:on={mode==='tasks'} aria-pressed={mode==='tasks'} onclick={() => mode='tasks'}><span class="box" aria-hidden="true"></span>{t('Tasks')}</button>
              <button class:on={mode==='bubbles'} aria-pressed={mode==='bubbles'} onclick={() => mode='bubbles'}><span class="box" aria-hidden="true"></span>{t('Modules')}</button>
            </div>
          </section>
        </div>
        <!-- Read only here: to reorder it, enter the team. -->
        {#if shown}<button class="enter" onclick={() => teams.set(shown.id)}>{t('Enter {name}', { name: shown.name })}</button>{/if}
      </div>
    {/snippet}
  </PopButton>
{/snippet}
<div class="sequence-reader">
  {#if error}<span class="reader-error" role="alert">{error} <button onclick={load}>{t('Retry')}</button></span>{/if}
  {#if shown}
    <section class="panel" aria-label={t('Sequence of {name}', { name: shown.name })}>
      {#key `${mode}.${scope}.${shown.id}`}<SequenceCanvas readonly edgeToEdge loading={!board && !error} threads={shownRows} onopen={open} {filters}
        title={`🧭 ${shown.name}`}
        titleMenu={{ label: t('Team sequence'), value: shown.id, options: seqTeams.map((t) => ({ value: t.id, label: t.name })), onselect: pick }}
        what={mode==='tasks' ? 'hilos' : 'módulos'} />{/key}
    </section>
  {:else}
    <div class="panel">{#key `${mode}.${scope}.${teams.current}`}<SequenceCanvas readonly edgeToEdge loading={!board && !error} threads={rows} onopen={open} {filters} what={mode==='tasks' ? 'hilos' : 'módulos'} />{/key}</div>
  {/if}
</div>
<style>
 .sequence-reader {position:relative;height:100%;min-height:0;display:flex;flex-direction:column;}
 /* What failed, in view (not inside the closed popover): bottom centre. */
 .reader-error {position:absolute;z-index:5;left:50%;bottom:1rem;transform:translateX(-50%);font-size:0.8rem;color:var(--color-error-500);padding:0.5rem 0.7rem;background:var(--surface-solid);border:1px solid var(--line);border-radius:8px;max-width:calc(100% - 2rem);overflow-wrap:anywhere;}
 @media (max-width: 1320px) { .reader-error {bottom:4.75rem;} }
 /* The popover: two columns, like the board's filters. */
 .seq-filters {width:min(24rem,calc(100vw - 2rem));padding:0.9rem 1rem;border:1px solid var(--line);border-radius:14px;background:var(--surface-solid);box-shadow:0 12px 40px rgb(0 0 0 / 0.3);display:grid;gap:0.75rem;}
 .cols {display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:0.4rem 1rem;}
 .cols section {min-width:0;padding-left:0.75rem;border-left:1px solid var(--line);}
 .cols section:first-child {padding-left:0;border-left:0;}
 h5 {margin:0 0 0.4rem;font-size:0.68rem;font-weight:800;letter-spacing:0.1em;text-transform:uppercase;color:var(--muted);}
 .list {display:grid;gap:0.1rem;}
 .list button {display:flex;align-items:center;gap:0.5rem;width:100%;padding:0.28rem 0.45rem;border-radius:8px;font-size:0.82rem;text-align:left;color:var(--text);}
 .list button:hover {background:var(--hover);}
 .list button.on {background:color-mix(in oklab,var(--accent) 14%,transparent);font-weight:650;}
 .box {flex:none;width:0.85rem;height:0.85rem;border:1.5px solid var(--muted);border-radius:999px;}
 .on .box {border-color:var(--accent);background:var(--accent);box-shadow:inset 0 0 0 2px var(--surface-solid);}
 .only {margin:0;padding:0.28rem 0.45rem;font-size:0.82rem;font-weight:650;}
 .reader-error button {text-decoration:underline;}
 .panel {flex:1;min-height:0;}
 .enter {padding:0.3rem 0.8rem;border-radius:10px;border:1px solid var(--line);background:var(--surface-solid);font-size:0.85rem;font-weight:700;}
 .enter:hover {background:var(--hover);}
</style>
