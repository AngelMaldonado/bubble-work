<script lang="ts">
  import { onMount } from 'svelte';
  import { api, ApiError } from '../lib/api';
  import { bandFace, bandName } from '../lib/bands';
  import { t } from '../lib/i18n';
  import type { PublicBoardSnapshot } from '../lib/publicBoard';
  import { ago } from '../lib/when';
  import Loading from './Loading.svelte';

  let { token }: { token: string } = $props();

  const REFRESH_MS = 20_000;

  let snapshot = $state<PublicBoardSnapshot | null>(null);
  let loading = $state(true);
  let status = $state(0);
  let error = $state('');
  let now = $state(Date.now());

  async function refresh() {
    try {
      snapshot = await api.fetchPublicBoard(token, true);
      status = 200;
      error = '';
    } catch (e) {
      status = e instanceof ApiError ? e.status : 0;
      error = e instanceof Error ? e.message : t('Could not load the public board');
      if (status === 401 || status === 403) {
        snapshot = null;
      }
    } finally {
      loading = false;
      now = Date.now();
    }
  }

  onMount(() => {
    void refresh();
    const timer = setInterval(() => void refresh(), REFRESH_MS);
    const clock = setInterval(() => (now = Date.now()), 30_000);
    return () => {
      clearInterval(timer);
      clearInterval(clock);
    };
  });
</script>

<main class="pub-board">
  {#if loading && !snapshot}
    <Loading viewport />
  {:else if !snapshot}
    <section class="pub-empty card glass">
      <h1>{t('Public board')}</h1>
      {#if status === 403}
        <p class="faint">{t('The standalone public view is turned off for this team.')}</p>
      {:else if status === 401}
        <p class="faint">{t('This public board link is invalid or disabled.')}</p>
      {:else}
        <p class="faint">{error || t('Could not load the public board')}</p>
      {/if}
    </section>
  {:else}
    <header class="pub-head">
      <div class="pub-title">
        <span class="pub-kicker">{t('Public board')}</span>
        <h1>{snapshot.team.name}</h1>
      </div>
      <div class="pub-meta">
        {#if snapshot.cycle}
          <span class="pub-pill">
            {snapshot.cycle.kind === 'cooldown'
              ? t('Cooldown {n}', { n: snapshot.cycle.number })
              : t('Cycle {n}', { n: snapshot.cycle.number })}
          </span>
        {/if}
        <span class="pub-pill">
          {snapshot.projects.length === 1
            ? t('1 project')
            : t('{n} projects', { n: snapshot.projects.length })}
        </span>
        <span class="pub-live" title={snapshot.at}>
          <span class="dot" class:warn={!!error}></span>
          {error ? t('Reconnecting…') : ago(snapshot.at, now)}
        </span>
      </div>
    </header>

    {#if snapshot.projects.length === 0}
      <section class="pub-empty card glass">
        <p class="faint">{t('No projects match the current public board filters.')}</p>
      </section>
    {:else}
      <section class="pub-grid" aria-label={t('Active projects')}>
        {#each snapshot.projects as p (p.id)}
          <article class="pub-tile card glass band-{p.band}">
            <div class="tile-top">
              <div class="tile-face" aria-hidden="true">
                {#if p.mascot?.current}
                  <img src={p.mascot.current} alt="" loading="lazy" />
                {:else}
                  <span class="face-glyph">{bandFace(p.band)}</span>
                {/if}
              </div>
              <div class="tile-head">
                <h2>{p.name}</h2>
                <div class="tile-badges">
                  <span class="band-pill band-{p.band}">{bandFace(p.band)} {bandName(p.band)}</span>
                  {#if p.fury && p.fury.level > 0}
                    <span class="fury-pill fury-{p.fury.color}" class:blink={p.fury.blink}>{p.fury.mood}</span>
                  {/if}
                </div>
              </div>
            </div>

            <div class="tile-stats">
              <span>{t('{n} hot', { n: p.counts.hot_bubbles })}</span>
              <span>·</span>
              <span>{t('{n} open modules', { n: p.counts.open_bubbles })}</span>
              <span>·</span>
              <span>{t('{n} threads', { n: p.counts.open_threads })}</span>
            </div>

            <footer class="tile-foot">
              <div class="tile-owners">
                {#if p.owners?.length}
                  {#each p.owners.slice(0, 4) as o (o.id)}
                    <span class="owner-chip">{o.name}</span>
                  {/each}
                  {#if p.owners.length > 4}
                    <span class="owner-chip">+{p.owners.length - 4}</span>
                  {/if}
                {/if}
              </div>
              {#if p.warm_at}
                <span class="faint text-xs">{ago(p.warm_at, now)}</span>
              {/if}
            </footer>
          </article>
        {/each}
      </section>
    {/if}
  {/if}
</main>

<style>
  .pub-board {
    min-height: 100dvh;
    padding: clamp(1.25rem, 3vw, 2.75rem);
    display: flex;
    flex-direction: column;
    gap: 1.5rem;
    max-width: 110rem;
    margin: 0 auto;
  }
  .pub-head {
    display: flex;
    align-items: flex-end;
    justify-content: space-between;
    flex-wrap: wrap;
    gap: 1rem;
  }
  .pub-title {
    display: grid;
    gap: 0.2rem;
  }
  .pub-kicker {
    font-size: 0.82rem;
    font-weight: 700;
    letter-spacing: 0.08em;
    text-transform: uppercase;
    color: var(--muted);
  }
  .pub-title h1 {
    margin: 0;
    font-family: var(--font-display);
    font-size: clamp(1.85rem, 3.2vw, 2.8rem);
    line-height: 1.08;
  }
  .pub-meta {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 0.5rem;
  }
  .pub-pill, .pub-live {
    display: inline-flex;
    align-items: center;
    gap: 0.45rem;
    padding: 0.3rem 0.75rem;
    border-radius: 999px;
    background: var(--hover);
    border: 1px solid var(--line);
    font-size: 0.88rem;
    font-weight: 600;
  }
  .dot {
    width: 0.55rem;
    height: 0.55rem;
    border-radius: 999px;
    background: var(--color-success-500, #22c55e);
  }
  .dot.warn {
    background: var(--color-warning-500, #f59e0b);
  }
  .pub-grid {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(19rem, 1fr));
    gap: 1rem;
  }
  .pub-tile {
    display: flex;
    flex-direction: column;
    gap: 0.85rem;
    padding: 1.1rem;
    border-radius: 18px;
    border: 1px solid var(--line);
  }
  .pub-tile.band-hot {
    border-color: color-mix(in oklab, var(--accent) 45%, var(--line));
  }
  .tile-top {
    display: flex;
    align-items: center;
    gap: 0.9rem;
    min-width: 0;
  }
  .tile-face {
    width: 4.25rem;
    height: 4.25rem;
    flex: 0 0 auto;
    display: grid;
    place-items: center;
    border-radius: 14px;
    background: var(--hover);
    overflow: hidden;
  }
  .tile-face img {
    width: 100%;
    height: 100%;
    object-fit: contain;
  }
  .face-glyph {
    font-size: 2rem;
    line-height: 1;
  }
  .tile-head {
    display: grid;
    gap: 0.35rem;
    min-width: 0;
  }
  .tile-head h2 {
    margin: 0;
    font-size: 1.2rem;
    font-weight: 700;
    line-height: 1.2;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .tile-badges {
    display: flex;
    flex-wrap: wrap;
    gap: 0.35rem;
  }
  .band-pill, .fury-pill {
    padding: 0.12rem 0.55rem;
    border-radius: 999px;
    font-size: 0.78rem;
    font-weight: 700;
    background: var(--hover);
    color: var(--muted);
  }
  .band-pill.band-hot {
    background: color-mix(in oklab, #f97316 18%, transparent);
    color: var(--text);
  }
  .band-pill.band-closed {
    background: color-mix(in oklab, #22c55e 16%, transparent);
    color: var(--text);
  }
  .fury-pill.fury-yellow {
    background: color-mix(in oklab, #f59e0b 20%, transparent);
    color: var(--text);
  }
  .fury-pill.fury-red {
    background: color-mix(in oklab, #ef4444 22%, transparent);
    color: var(--text);
  }
  .tile-stats {
    display: flex;
    flex-wrap: wrap;
    gap: 0.4rem;
    font-size: 0.88rem;
    color: var(--muted);
    font-variant-numeric: tabular-nums;
  }
  .tile-foot {
    margin-top: auto;
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 0.5rem;
    padding-top: 0.5rem;
    border-top: 1px solid var(--line);
  }
  .tile-owners {
    display: flex;
    flex-wrap: wrap;
    gap: 0.3rem;
  }
  .owner-chip {
    padding: 0.1rem 0.5rem;
    border-radius: 999px;
    background: var(--hover);
    font-size: 0.76rem;
    font-weight: 600;
  }
  .pub-empty {
    margin: auto;
    max-width: 28rem;
    padding: 2rem;
    text-align: center;
    display: grid;
    gap: 0.6rem;
  }
  .pub-empty h1 {
    margin: 0;
    font-family: var(--font-display);
    font-size: 1.7rem;
  }
</style>
