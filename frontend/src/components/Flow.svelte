<script lang="ts">
  /**
   * A team's flow, by cycle: what was planned, what interrupted it, and the
   * six metrics; and each cooldown after its cycle. Everything comes from the
   * flow log on the server; nobody types a number. The current period is
   * measured up to now. Every team has a cycle, so there is always one.
   */
  import { api, type FlowPeriod, type FlowSummary, type LeadSummary, type TeamFlow } from '../lib/api';
  import MarkdownText from './MarkdownText.svelte';
  import { span, when } from '../lib/when';
  import { teams } from '../lib/teams.svelte';
  import { i18n, t } from '../lib/i18n';
  import BettingTable from './BettingTable.svelte';

  let { onopen, onopenbubble }: { onopen?: (slug: string, seq: number) => void; onopenbubble?: (bubble: string) => void } = $props();

  let data = $state<TeamFlow | null>(null);
  let error = $state('');
  let loading = $state(false);
  // The Watcher's wrap-ups of each stretch, for the team's leads.
  let wraps = $state<LeadSummary[]>([]);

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
    wraps = [];
    if (teams.leads(team)) {
      api.watcherLeads(team, 100).then((r) => teams.current === team && (wraps = r.summaries)).catch(() => {});
    }
  });

  /** The wrap-ups whose stretch began inside a period, oldest first. */
  const wrapsIn = (it: FlowPeriod) =>
    wraps.filter((w) => when(w.window_start) >= when(it.start) && when(w.window_start) < when(it.end)).reverse();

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

  function tiles(it: FlowPeriod) {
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
      // A cooldown has no plan, so nothing interrupts it.
      ...(it.kind === 'cycle'
        ? [{ k: 'interrupt', label: t('Interruptions'), value: String(it.interruptions.length), hint: t('out of a plan of {n}', { n: it.plan.length }) }]
        : []),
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
  {:else if data}
    <header>
      <h2>{t('Flow')}</h2>
      <span class="faint">
        {data.cycle_weeks === 1 ? t('1-week cycles') : t('{n}-week cycles', { n: data.cycle_weeks })} + {data.cooldown_weeks === 1 ? t('1 week of cooldown') : t('{n} weeks of cooldown', { n: data.cooldown_weeks })}
      </span>
    </header>
    {#if teams.team && teams.leads(teams.team.id)}
      <BettingTable team={teams.team} {onopenbubble} />
    {/if}
    {#if !data.periods.length}
      <p class="faint">{t('The first cycle has not started yet: it starts on {day}.', { day: data.cycle_start ?? '' })}</p>
    {/if}
    {#each data.periods as it, i (it.kind + it.start)}
      <section class="period" class:cooldown={it.kind === 'cooldown'}>
        <h3>
          {it.kind === 'cycle' ? t('Cycle {n}', { n: it.number }) : t('Cooldown after cycle {n}', { n: it.number })}
          <span class="dates">{day(it.start)} – {lastDay(it.end)}</span>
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
        {#if wrapsIn(it).length}
          <details class="wraps">
            <summary>{t('Watcher wrap-ups')} ({wrapsIn(it).length})</summary>
            {#each wrapsIn(it) as w (w.window_start)}
              <article class="wrap">
                <p class="wrap-when">{span(w.window_start, w.window_end, i18n.lang)}</p>
                <MarkdownText compact markdown={w.body} />
              </article>
            {/each}
          </details>
        {/if}
        {#each [...(it.kind === 'cycle' ? [{ k: 'plan', label: t('Plan'), ids: it.plan }, { k: 'interruptions', label: t('Interruptions'), ids: it.interruptions }] : []), { k: 'finished', label: t('Finished'), ids: it.completed }] as list (list.k)}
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
  .period {
    border: 1px solid var(--line);
    border-radius: 12px;
    background: var(--surface);
    padding: 0.9rem 1rem;
    margin-bottom: 1rem;
  }
  /* A cooldown is the gap between cycles: quieter, dashed. */
  .period.cooldown {
    border-style: dashed;
    background: color-mix(in oklab, var(--surface) 50%, transparent);
  }
  h3 {
    display: flex;
    align-items: baseline;
    flex-wrap: wrap;
    gap: 0.5rem;
    font-size: 1.05rem;
    font-weight: 700;
    margin-bottom: 0.7rem;
  }
  .dates {
    font-size: 0.85rem;
    font-weight: 500;
    color: var(--muted);
  }
  .now {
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
  .wraps .wrap { margin: 0.5rem 0 0.8rem; padding: 0.6rem 0.8rem; border-left: 3px solid var(--line); }
  .wrap-when { margin: 0 0 0.3rem; font-size: 0.78rem; color: var(--muted); }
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
