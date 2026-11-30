<script lang="ts">
  /**
   * The Watcher, as a character: an owl that wraps up each stretch of work.
   * It reads while a run is under way, sleeps until the next wrap-up, and is
   * ruffled when its last run failed. Off for every team in view, it is not
   * drawn. A click says what it did last and when it runs next.
   */
  import { onDestroy } from 'svelte';
  import Mascot from './Mascot.svelte';
  import { api, type WatcherStatus } from '../lib/api';
  import { t } from '../lib/i18n';
  import { teams as teamStore } from '../lib/teams.svelte';
  import { ago } from '../lib/when';

  let { teams, size = 44 }: { teams: string[]; size?: number } = $props();

  let status = $state<Record<string, WatcherStatus>>({});
  let open = $state(false);
  let timer: ReturnType<typeof setTimeout> | undefined;
  let stopped = false;

  async function load() {
    clearTimeout(timer);
    if (stopped) return;
    const out: Record<string, WatcherStatus> = {};
    await Promise.all(teams.map(async (tm) => {
      try { out[tm] = await api.watcherStatus(tm); } catch { /* not readable: not drawn */ }
    }));
    if (stopped) return;
    status = out;
    timer = setTimeout(load, mood === 'working' ? 3000 : 30000);
  }
  $effect(() => { void teams.join(); load(); });
  onDestroy(() => { stopped = true; clearTimeout(timer); });

  const on = $derived(Object.values(status).filter((s) => s.on));
  const mood = $derived<'off' | 'working' | 'error' | 'asleep'>(
    !on.length ? 'off' : on.some((s) => s.working) ? 'working' : on.some((s) => s.failed) ? 'error' : 'asleep',
  );
  const failure = $derived(on.find((s) => s.failed));
  const every = (s: WatcherStatus) => (s.every_days === 1 ? t('every day') : s.every_days === 7 ? t('every week') : t('every {n} days', { n: s.every_days }));
  const label = $derived(
    mood === 'working' ? t('The Watcher is wrapping up the work')
    : mood === 'error' ? t('The Watcher\'s last wrap-up failed')
    : t('The Watcher is asleep until the next wrap-up'),
  );
</script>

{#if mood !== 'off'}
  <div class="watcher">
    <button type="button" class="avatar" style:--box="{size}px" aria-label={label} title={label} aria-expanded={open} onclick={() => (open = !open)}>
      <Mascot who="watcher" {mood} {size} />
    </button>
    {#if open}
      <div class="card" role="dialog" aria-label={t('The Watcher')}>
        <b>{mood === 'working' ? t('Wrapping up…') : mood === 'error' ? t('Ruffled') : t('Asleep')}</b>
        {#each teams.filter((tm) => status[tm]?.on) as tm (tm)}
          {@const s = status[tm]}
          <span class="faint">
            {teams.length > 1 ? `${teamStore.name(tm)} · ` : ''}{t('Wraps up {every} at {at} UTC', { every: every(s), at: s.at })}{s.last_at ? ` · ${t('last {ago}', { ago: ago(s.last_at) })}` : ''}
          </span>
        {/each}
        {#if failure}<p class="err">{failure.error || t('Its last run failed; a lead sees why in Settings → Watcher.')}</p>{/if}
      </div>
    {/if}
  </div>
{/if}

<style>
  .watcher { position: relative; display: inline-grid; place-items: center; }
  /* Its box keeps the resting height, so a row does not get taller when it
     grows: it grows sideways (pushing its neighbours) and into the space above
     and below. */
  .avatar { display: inline-flex; align-items: center; justify-content: center; height: var(--box); padding: 0; border: 0; background: none; cursor: pointer; overflow: visible; }
  .avatar:hover, .avatar:focus-visible, .avatar[aria-expanded='true'] { --grow: 1.5; z-index: 2; }
  .avatar:focus-visible { outline: none; }
  .card { position: absolute; z-index: 10; top: calc(100% + 8px); right: 0; width: 18rem; display: grid; gap: 0.4rem; padding: 0.75rem 0.85rem;
    border: 1px solid var(--line); border-radius: 14px; background: var(--surface-solid); box-shadow: 0 10px 30px rgb(0 0 0 / 0.2); font-size: 0.85rem; white-space: normal; text-align: left; }
  .faint { color: var(--muted); }
  .err { margin: 0; color: var(--color-error-500, #c33); }
</style>
