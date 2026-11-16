<script lang="ts">
  /**
   * The betting table, for a team's leads (the global lead among them):
   * pitches being shaped, those at the table, and those bet on. A ready pitch
   * is bet on for a cycle (a bubble with owners) or passed, back to draft:
   * nothing waits in a queue.
   *
   * `pitchJump` opens a pitch on arrival (the Dump's "Shape a pitch" lands
   * here with its draft).
   */
  import Icon from './Icon.svelte';
  import PitchDialog from './PitchDialog.svelte';
  import { api, type CyclePeriod, type Pitch, type Team, type Workspace } from '../lib/api';
  import { t } from '../lib/i18n';
  import { pitchJump } from '../lib/pitchJump.svelte';

  let { team, onopenbubble }: { team: Team; onopenbubble?: (bubble: string) => void } = $props();

  let pitches = $state<Pitch[]>([]);
  let cycles = $state<{ current?: CyclePeriod; next: CyclePeriod } | undefined>();
  let workspaces = $state<Workspace[]>([]);
  let open = $state<Pitch | null>(null);
  let error = $state('');
  let busy = $state(false);

  async function load() {
    try {
      const [p, ws] = await Promise.all([api.pitches(team.id), api.workspaces()]);
      pitches = p.pitches;
      cycles = p.cycles;
      workspaces = ws.filter((w) => w.team === team.id);
      const want = pitchJump.id;
      if (want) {
        pitchJump.id = '';
        open = await api.pitch(want).catch(() => null);
      }
    } catch (e) {
      error = (e as Error).message;
    }
  }
  $effect(() => {
    void team.id;
    load();
  });

  async function view(p: Pitch) {
    open = await api.pitch(p.id).catch(() => p);
  }
  async function create() {
    busy = true;
    try {
      open = await api.createPitch({ team: team.id, title: t('New pitch') });
      await load();
    } catch (e) {
      error = (e as Error).message;
    } finally {
      busy = false;
    }
  }

  const columns = $derived([
    { k: 'draft', label: t('Shaping'), hint: t('drafts, for the leads'), items: pitches.filter((p) => p.status === 'draft') },
    { k: 'ready', label: t('At the table'), hint: t('bet on a cycle, or pass'), items: pitches.filter((p) => p.status === 'ready') },
    { k: 'bet', label: t('Bet'), hint: t('in the owners’ Inbox'), items: pitches.filter((p) => p.status === 'bet').slice(0, 12) },
  ]);
</script>

<section class="table" aria-label={t('Betting table')}>
  <header>
    <h3><Icon of="chips" tint size="1.6rem" /> {t('Betting table')}</h3>
    {#if cycles}
      <span class="faint text-sm">
        {cycles.current ? t('cycle {n} under way', { n: cycles.current.number }) + ' · ' : ''}{t('next: cycle {n}', { n: cycles.next.number })}
      </span>
    {/if}
    <span class="grow"></span>
    <button type="button" class="btn btn-sm preset-tonal-primary" disabled={busy} onclick={create}>{t('+ New pitch')}</button>
  </header>
  {#if error}<p class="err" role="alert">{error}</p>{/if}
  <div class="cols">
    {#each columns as col (col.k)}
      <div class="col {col.k}">
        <h4>{col.label} <span class="n">{col.items.length}</span></h4>
        <p class="faint text-xs">{col.hint}</p>
        {#each col.items as p (p.id)}
          <button type="button" class="pitch" onclick={() => view(p)}>
            <span class="ttl">{p.title}</span>
            <span class="sub">
              <b class="app">{p.appetite === 'small' ? t('small batch') : t('big batch')}</b>
              {#if p.passed_at && p.status === 'draft'}<span>· {t('passed once')}</span>{/if}
              {#if p.ideas?.length}<span>· {p.ideas.length === 1 ? t('from 1 idea') : t('from {n} ideas', { n: p.ideas.length })}</span>{/if}
            </span>
          </button>
        {:else}
          <p class="empty faint text-sm">{col.k === 'ready' ? t('Nothing at the table.') : '—'}</p>
        {/each}
      </div>
    {/each}
  </div>
</section>

{#if open}
  <PitchDialog pitch={open} lead {team} {cycles} {workspaces} {onopenbubble}
    onclose={() => (open = null)} onchanged={() => load()} />
{/if}

<style>
  .table { display: grid; gap: 0.7rem; padding: 1rem 1.1rem; border: 1px solid var(--line); border-radius: 16px; background: var(--surface); }
  header { display: flex; align-items: center; gap: 0.7rem; flex-wrap: wrap; }
  h3 { display: flex; align-items: center; gap: 0.45rem; margin: 0; font-size: 1.15rem; }
  .grow { flex: 1; }
  .cols { display: grid; grid-template-columns: repeat(auto-fit, minmax(14rem, 1fr)); gap: 0.8rem; }
  .col { display: flex; flex-direction: column; gap: 0.4rem; min-width: 0; padding: 0.6rem; border-radius: 12px; background: color-mix(in oklab, var(--surface-solid) 70%, transparent); }
  .col.ready { background: color-mix(in oklab, var(--accent) 8%, var(--surface-solid)); }
  h4 { display: flex; align-items: center; gap: 0.4rem; margin: 0; font-size: 0.95rem; }
  .n { min-width: 1.3rem; padding: 0 0.35rem; border-radius: 999px; background: var(--surface); font-size: 0.75rem; text-align: center; }
  .text-xs { margin: 0 0 0.2rem; font-size: 0.75rem; }
  .pitch { display: grid; gap: 0.2rem; padding: 0.55rem 0.7rem; border: 1px solid var(--line); border-radius: 10px; background: var(--surface-solid); color: inherit; text-align: left; transition: transform 0.15s ease, border-color 0.15s ease; }
  .pitch:hover { transform: translateY(-1px); border-color: color-mix(in oklab, var(--accent) 45%, var(--line)); }
  .ttl { font-weight: 650; overflow-wrap: anywhere; }
  .sub { display: flex; flex-wrap: wrap; gap: 0.3rem; color: var(--muted); font-size: 0.78rem; }
  .app { color: var(--accent); font-weight: 650; }
  .empty { margin: 0.2rem 0; }
  .faint { color: var(--muted); }
  .err { color: var(--color-error-500, #c33); margin: 0; }
</style>
