<script lang="ts">
  /**
   * The Dumper, as a character: a raccoon that sorts the Dump. It works while
   * labels or a tidying are under way, sleeps when there is nothing to do,
   * and is in a tangle when its last step failed (until one works again). Off
   * for every team in view, it is not drawn.
   *
   * One 3D pose per mood (`/i3d/dumper-<mood>-tint.png`) and the motion in
   * CSS: working bobs while notes fly off its pile, asleep breathes under
   * rising Z's, error shakes now and then under a pulsing "!". A click opens
   * a card with what it has done and, for a team's leads, "Tidy now".
   */
  import { onDestroy } from 'svelte';
  import Mascot from './Mascot.svelte';
  import { api, type DumperStatus } from '../lib/api';
  import { t } from '../lib/i18n';
  import { live } from '../lib/live.svelte';
  import { teams as teamStore } from '../lib/teams.svelte';
  import { ago } from '../lib/when';

  let { teams, size = 44 }: { teams: string[]; size?: number } = $props();

  let status = $state<Record<string, DumperStatus>>({});
  let open = $state(false);
  let msg = $state('');
  let timer: ReturnType<typeof setTimeout> | undefined;
  let stopped = false;

  async function load() {
    clearTimeout(timer);
    if (stopped) return;
    const out: Record<string, DumperStatus> = {};
    await Promise.all(teams.map(async (tm) => {
      try { out[tm] = await api.dumperStatus(tm); } catch { /* not readable: not drawn */ }
    }));
    if (stopped) return;
    status = out;
    // Faster while it works, so the pose follows it.
    timer = setTimeout(load, mood === 'working' ? 2500 : 15000);
  }
  $effect(() => { void teams.join(); load(); });
  const off = live.watch('dump_items', () => { clearTimeout(timer); timer = setTimeout(load, 600); });
  onDestroy(() => { stopped = true; clearTimeout(timer); off(); });

  const on = $derived(Object.values(status).filter((s) => s.on));
  const mood = $derived<'off' | 'working' | 'error' | 'asleep'>(
    !on.length ? 'off'
    : on.some((s) => (s.working ?? 0) > 0) ? 'working'
    : on.some((s) => s.error) ? 'error'
    : 'asleep',
  );
  const sum = (k: 'labeled' | 'waiting' | 'failed') => on.reduce((n, s) => n + (s[k] ?? 0), 0);
  const failure = $derived(on.find((s) => s.error));
  const label = $derived(
    mood === 'working' ? t('The Dumper is sorting the Dump ({n} waiting)', { n: sum('waiting') })
    : mood === 'error' ? t('The Dumper got stuck: {error}', { error: failure?.error ?? '' })
    : t('The Dumper is asleep: nothing to sort'),
  );


  async function tidy(team: string) {
    msg = '';
    try {
      await api.dumperRun(team);
      msg = t('Tidying. The counts update as it goes.');
      setTimeout(load, 1500);
    } catch (e) {
      msg = (e as Error).message;
    }
  }
</script>

{#if mood !== 'off'}
  <div class="dumper">
    <button type="button" class="avatar" style:--box="{size}px" aria-label={label} title={label} aria-expanded={open} onclick={() => (open = !open)}>
      <Mascot who="dumper" {mood} {size} />
    </button>
    {#if open}
      <div class="card" role="dialog" aria-label={t('The Dumper')}>
        <b>{mood === 'working' ? t('Sorting…') : mood === 'error' ? t('Stuck') : t('Asleep')}</b>
        <span class="faint">{t('{labeled} labelled · {waiting} waiting · {failed} failed', { labeled: sum('labeled'), waiting: sum('waiting'), failed: sum('failed') })}</span>
        {#if failure?.error}<p class="err">{failure.error}{failure.error_at ? ` · ${ago(failure.error_at)}` : ''}</p>{/if}
        {#each teams.filter((tm) => status[tm]?.on) as tm (tm)}
          <div class="row">
            <span>{teams.length > 1 ? teamStore.name(tm) : t('Tidies daily at {at} UTC', { at: status[tm].at ?? '06:00' })}{status[tm].last_tidy ? ` · ${t('tidied {ago}', { ago: ago(status[tm].last_tidy!) })}` : ''}</span>
            {#if teamStore.leads(tm)}<button type="button" class="btn btn-sm preset-tonal-primary" onclick={() => tidy(tm)}>{t('Tidy now')}</button>{/if}
          </div>
        {/each}
        {#if msg}<p class="faint">{msg}</p>{/if}
      </div>
    {/if}
  </div>
{/if}

<style>
  .dumper { position: relative; display: inline-grid; place-items: center; }
  /* Its box keeps the resting height, so a row does not get taller when it
     grows: it grows sideways (pushing its neighbours) and into the space above
     and below. */
  .avatar { display: inline-flex; align-items: center; justify-content: center; height: var(--box); padding: 0; border: 0; background: none; cursor: pointer; overflow: visible; }
  .avatar:hover, .avatar:focus-visible, .avatar[aria-expanded='true'] { --grow: 1.5; z-index: 2; }
  .avatar:focus-visible { outline: none; }
  .card { position: absolute; z-index: 10; top: calc(100% + 8px); right: 0; width: 18rem; display: grid; gap: 0.4rem; padding: 0.75rem 0.85rem;
    border: 1px solid var(--line); border-radius: 14px; background: var(--surface-solid); box-shadow: 0 10px 30px rgb(0 0 0 / 0.2); font-size: 0.85rem; white-space: normal; }
  .row { display: flex; align-items: center; justify-content: space-between; gap: 0.5rem; }
  .faint { color: var(--muted); margin: 0; }
  .err { margin: 0; color: var(--color-error-500, #c33); }
</style>
