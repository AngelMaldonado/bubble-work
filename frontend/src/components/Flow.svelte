<script lang="ts">
  /**
   * A team's flow, by iteration: what was planned, what interrupted it, and the
   * six metrics. Everything comes from the flow log on the server; nobody types
   * a number. The current iteration is measured up to now.
   */
  import { api, type FlowIteration, type FlowSummary, type TeamFlow } from '../lib/api';
  import { teams } from '../lib/teams.svelte';
  import { i18n, t } from '../lib/i18n';

  let { onopen }: { onopen?: (slug: string, seq: number) => void } = $props();

  let data = $state<TeamFlow | null>(null);
  let error = $state('');
  let loading = $state(false);

  $effect(() => {
    const team = teams.current;
    if (teams.viewing || !team) {
      data = null;
      return;
    }
    loading = true;
    error = '';
    api
      .teamFlow(team, 6)
      .then((d) => (data = d))
      .catch((e) => (error = (e as Error).message))
      .finally(() => (loading = false));
  });

  const day = (iso: string) =>
    new Date(iso).toLocaleDateString(i18n.lang, { day: 'numeric', month: 'short', timeZone: 'UTC' });
  // The last day of the window, not the instant it ends.
  const lastDay = (iso: string) => day(new Date(new Date(iso).getTime() - 1).toISOString());

  function dur(h: number) {
    if (h < 1) return `${Math.round(h * 60)} min`;
    if (h < 48) return `${Math.round(h)} h`;
    return `${(h / 24).toFixed(1)} d`;
  }
  const med = (s: FlowSummary) => (s.n ? dur(s.median_hours) : '—');

  function tiles(it: FlowIteration) {
    return [
      {
        k: 'cycle', label: t('Cycle time'), value: med(it.cycle_time),
        hint: it.cycle_time.n ? t('median of {n} · p85 {p85}', { n: it.cycle_time.n, p85: dur(it.cycle_time.p85_hours) }) : t('nothing finished with a known start'),
      },
      {
        k: 'age', label: t('Age of active work'), value: med(it.active_age),
        hint: it.active_age.n ? t('median of {n} · the oldest {max}', { n: it.active_age.n, max: dur(it.active_age.max_hours) }) : t('nothing in progress'),
      },
      {
        k: 'review', label: t('Review wait'), value: med(it.review_wait),
        hint: it.review_wait.n ? t('median of {n} reviews', { n: it.review_wait.n }) : t('nobody asked for review'),
      },
      { k: 'rework', label: t('Rework'), value: String(it.rework), hint: t('times a review asked for changes') },
      {
        k: 'escaped', label: t('Escapes and failed deployments'), value: String(it.reopened + it.failed_deployments),
        hint: t('{reopened} reopened · {failed} failed deployments', { reopened: it.reopened, failed: it.failed_deployments }),
      },
      {
        k: 'interrupt', label: t('Interruptions'), value: String(it.interruptions.length),
        hint: t('out of a plan of {n}', { n: it.plan.length }),
      },
    ];
  }

  function open(id: string) {
    const th = data?.threads[id];
    if (th) onopen?.(th.workspace, th.seq);
  }
</script>

<div class="flow" aria-label={t('flow')}>
  {#if teams.viewing}
    <p class="faint">{t('Enter a team to see its flow.')}</p>
  {:else if error}
    <p class="failed" role="alert">{error}</p>
  {:else if loading && !data}
    <p class="faint">{t('Measuring…')}</p>
  {:else if data && !data.iteration_weeks}
    <p class="faint">
      {t('This team has no iterations. A lead of the team sets their length and the day the first one started in Settings → Teams; with that, the plan, the interruptions and the metrics come out of the history on their own.')}
    </p>
  {:else if data}
    <header>
      <h2>{t('Flow')}</h2>
      <span class="faint">{data.iteration_weeks === 1 ? t('iterations of {n} week', { n: data.iteration_weeks }) : t('iterations of {n} weeks', { n: data.iteration_weeks })}</span>
    </header>
    {#each data.iterations as it, i (it.start)}
      <section class="iteration">
        <h3>
          {day(it.start)} – {lastDay(it.end)}
          {#if i === 0}<span class="now">{t('current')}</span>{/if}
        </h3>
        <ul class="tiles">
          {#each tiles(it) as tile (tile.k)}
            <li>
              <span class="label">{tile.label}</span>
              <strong>{tile.value}</strong>
              <span class="hint">{tile.hint}</span>
            </li>
          {/each}
        </ul>
        {#each [{ k: 'Plan', label: t('Plan'), ids: it.plan }, { k: 'Interrupciones', label: t('Interruptions'), ids: it.interruptions }, { k: 'Terminados', label: t('Finished'), ids: it.completed }] as list (list.k)}
          {#if list.ids.length}
            <details>
              <summary>{list.label} ({list.ids.length})</summary>
              <ul class="threads">
                {#each list.ids as id (id)}
                  {@const th = data.threads[id]}
                  {#if th}
                    <li><button onclick={() => open(id)}><span class="faint">{th.workspace} #{th.seq}</span> {th.name}</button></li>
                  {/if}
                {/each}
              </ul>
            </details>
          {/if}
        {/each}
      </section>
    {/each}
  {/if}
</div>

<style>
  .flow {
    padding: 1.2rem 1.4rem 3rem;
    max-width: 64rem;
  }
  header {
    display: flex;
    align-items: baseline;
    gap: 0.7rem;
    margin-bottom: 1rem;
  }
  h2 {
    font-size: 1.2rem;
    font-weight: 600;
  }
  .iteration {
    border: 1px solid var(--line);
    border-radius: 12px;
    background: var(--surface);
    padding: 0.9rem 1rem;
    margin-bottom: 1rem;
  }
  h3 {
    font-size: 0.95rem;
    font-weight: 600;
    margin-bottom: 0.7rem;
  }
  .now {
    margin-left: 0.5rem;
    font-size: 0.72rem;
    padding: 0.1rem 0.5rem;
    border-radius: 999px;
    border: 1px solid var(--line);
    color: var(--muted);
  }
  .tiles {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(11rem, 1fr));
    gap: 0.6rem;
    margin-bottom: 0.6rem;
  }
  .tiles li {
    display: flex;
    flex-direction: column;
    gap: 0.15rem;
    padding: 0.6rem 0.7rem;
    border: 1px solid var(--line);
    border-radius: 10px;
    background: var(--bg);
  }
  .label,
  .hint {
    font-size: 0.75rem;
    color: var(--muted);
  }
  strong {
    font-size: 1.3rem;
    font-variant-numeric: tabular-nums;
  }
  details {
    margin-top: 0.3rem;
    font-size: 0.85rem;
  }
  summary {
    cursor: pointer;
    color: var(--muted);
  }
  .threads li button {
    text-align: left;
    padding: 0.2rem 0;
  }
  .faint {
    color: var(--muted);
  }
  .failed {
    color: var(--danger, #c33);
  }
</style>
