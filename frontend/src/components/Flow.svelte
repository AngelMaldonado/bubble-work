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
  import Icon from './Icon.svelte';
  import type { IconName } from '../lib/icons';

  let { onopen }: { onopen?: (slug: string, seq: number) => void } = $props();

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
      <h2>{t('Cycles')}</h2>
      <span class="faint">
        {data.cycle_weeks === 1 ? t('1-week cycles') : t('{n}-week cycles', { n: data.cycle_weeks })} + {data.cooldown_weeks === 1 ? t('1 week of cooldown') : t('{n} weeks of cooldown', { n: data.cooldown_weeks })}
      </span>
    </header>
    {#if !data.periods.length}
      <p class="faint">{t('The first cycle has not started yet: it starts on {day}.', { day: data.cycle_start ?? '' })}</p>
    {/if}
    {#each data.periods as it, i (it.kind + it.start)}
      <section class="period" class:cycle={it.kind === 'cycle'} class:cooldown={it.kind === 'cooldown'} class:live={i === 0}>
        <h3>
          {#if it.kind === 'cycle'}
            <Icon of={(it.number <= 8 ? `cycle-${it.number}` : 'cycles') as IconName} size="1.45rem" tint />
          {:else}
            <span class="flake" aria-hidden="true">❄</span>
          {/if}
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
    margin-inline: auto;
  }
  header {
    display: flex;
    flex-wrap: wrap;
    align-items: baseline;
    gap: 0.2rem 0.7rem;
    margin-bottom: 1rem;
    /* Clear of Presence, which holds the top-right corner (on a phone it is
       in the bar above). */
    padding-right: 9rem;
  }
  @media (max-width: 720px) { header { padding-right: 0; } .flow { padding-inline: 1rem; } }
  h2 {
    font-size: 1.2rem;
    font-weight: 600;
  }
  .period {
    border: 1px solid var(--line);
    border-radius: 12px;
    background: var(--surface);
    padding: 1.1rem 1.15rem;
    margin-bottom: 1.75rem;
  }
  /* Each period wears its season, on a layer of its own inside the box (so
     the live border can paint the box itself): the content sits above it. */
  .period { position: relative; --tone: var(--accent); }
  .period::before { content: ''; position: absolute; inset: 0; border-radius: inherit; pointer-events: none; }
  .period > :global(*) { position: relative; }
  /* A cycle is building time: warm, a low sun from the corner. */
  .period.cycle { --tone: #f5a524; border-color: color-mix(in oklab, #f5a524 28%, var(--line)); }
  .period.cycle::before {
    background:
      radial-gradient(130% 90% at 0% 0%, color-mix(in oklab, #f5a524 16%, transparent), transparent 60%),
      radial-gradient(60% 50% at 100% 100%, color-mix(in oklab, #ff7a45 7%, transparent), transparent 70%);
  }
  .period.cycle .tiles li { border-color: color-mix(in oklab, #f5a524 18%, var(--line)); }
  /* A cooldown is the gap between cycles: winter. Frost, and snow falling
     slowly (still with reduced motion). */
  .period.cooldown { --tone: #8fb7ff; border-style: dashed; border-color: color-mix(in oklab, #8fb7ff 45%, var(--line)); }
  .period.cooldown::before {
    background:
      radial-gradient(circle, rgb(255 255 255 / 0.55) 0 1px, transparent 1.6px) 0 0 / 38px 38px,
      radial-gradient(circle, rgb(255 255 255 / 0.35) 0 1.2px, transparent 1.8px) 19px 23px / 57px 57px,
      radial-gradient(circle, rgb(220 235 255 / 0.4) 0 0.8px, transparent 1.3px) 9px 31px / 29px 29px,
      linear-gradient(165deg, color-mix(in oklab, #8fb7ff 18%, transparent), color-mix(in oklab, #8fb7ff 4%, transparent));
    animation: snow 28s linear infinite;
  }
  @keyframes snow {
    to { background-position: 0 380px, 19px 593px, 9px 321px, 0 0; }
  }
  .period.cooldown .tiles li {
    border-color: color-mix(in oklab, #8fb7ff 28%, var(--line));
    background: color-mix(in oklab, var(--bg) 88%, #8fb7ff);
  }
  .flake {
    display: inline-grid; place-items: center; width: 1.45rem; height: 1.45rem; border-radius: 999px;
    background: color-mix(in oklab, #8fb7ff 22%, transparent); color: #cfe2ff; font-size: 0.9rem;
    box-shadow: inset 0 0 0 1px color-mix(in oklab, #8fb7ff 45%, transparent);
  }
  /* The period under way: a light running round its edge, on the border
     only. The light IS the border: a turning conic gradient painted on the
     border box under the solid background of the padding box, so it follows
     the box's own shape, corners included. The angle turns through
     @property; still with reduced motion. (Not `.now`: that is the "current"
     pill's class, and its rules would shape this box too.) */
  @property --spin { syntax: '<angle>'; initial-value: 0deg; inherits: false; }
  .period.live {
    border: 1.5px solid transparent;
    background:
      linear-gradient(var(--surface-solid), var(--surface-solid)) padding-box,
      conic-gradient(from var(--spin), var(--line) 0deg 200deg, color-mix(in oklab, var(--tone) 55%, var(--line)) 255deg, var(--tone) 300deg, white 318deg, var(--tone) 334deg, var(--line) 360deg) border-box;
    animation: period-spin 4.5s linear infinite;
  }
  @keyframes period-spin { to { --spin: 360deg; } }
  @media (prefers-reduced-motion: reduce) {
    .period.live, .period.cooldown::before { animation: none; }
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
