<script lang="ts">
  // A Report: what the collector's AI drafted from a person's machine at their
  // checkout, the questions it asks, and what publishing will write. Its
  // person answers and publishes; a lead of their team reads it. Unanswered,
  // it publishes itself at its expiry with the recommendations, and says so.
  import { api, type Report } from '../lib/api';
  import { effectiveItems, minutesLeft } from '../lib/report';
  import { t } from '../lib/i18n';
  import Loading from './Loading.svelte';

  let { id = '', onback }: { id?: string; onback?: () => void } = $props();

  let report = $state<Report | null>(null);
  let error = $state('');
  let busy = $state(false);
  let now = $state(Date.now());

  $effect(() => {
    const want = id;
    report = null;
    error = '';
    api.report(want).then(
      (r) => { if (want === id) report = r; },
      (e) => { if (want === id) error = (e as Error).message; },
    );
  });
  $effect(() => {
    const tick = setInterval(() => (now = Date.now()), 30_000);
    return () => clearInterval(tick);
  });

  const items = $derived(report ? effectiveItems(report) : []);
  const left = $derived(report && report.status !== 'published' ? minutesLeft(report.expires_at, now) : null);
  const outcomes = $derived(new Map((report?.outcome ?? []).map((o) => [o.item, o])));
  const editable = $derived(!!report?.mine && report.status !== 'published');

  // A question answered in the person's own words: the box being written, per question.
  let writing = $state<Record<string, string | undefined>>({});

  async function answer(question: string, choice: string) {
    await send(question, { choice });
  }

  async function answerOwn(question: string) {
    const text = (writing[question] ?? '').trim();
    if (!text) return;
    await send(question, { text });
    writing[question] = undefined;
  }

  async function send(question: string, a: { choice: string } | { text: string }) {
    if (!report || !editable) return;
    busy = true;
    try {
      report = await api.reportAnswer(report.id, question, a);
    } catch (e) {
      error = (e as Error).message;
    } finally {
      busy = false;
    }
  }

  async function publish() {
    if (!report) return;
    busy = true;
    error = '';
    try {
      report = await api.reportPublish(report.id);
    } catch (e) {
      error = (e as Error).message;
    } finally {
      busy = false;
    }
  }

  const where = (it: (typeof items)[number]) =>
    it.destination === 'thread' ? t('to its thread')
    : it.destination === 'new-thread' ? t('a new thread: {name}', { name: it.new_thread_name || it.title })
    : t('to the Dump');
</script>

<main class="report-page">
  <header class="bar">
    <button class="btn btn-sm preset-tonal-surface" onclick={() => onback?.()}>← {t('Back')}</button>
    {#if report}
      <h1>{report.mine ? t('Your Report of {day}', { day: report.day }) : t('{name}’s Report of {day}', { name: report.person_name, day: report.day })}</h1>
      <span class="status {report.status}">
        {#if report.status === 'published'}{report.by_expiry ? t('published by expiry') : t('published')}
        {:else if report.status === 'waiting'}{t('waiting for answers')}{:else}{t('ready to publish')}{/if}
      </span>
    {/if}
  </header>

  {#if error}<p class="err" role="alert">{error}</p>{/if}
  {#if !report && !error}
    <Loading label={t('Reading the Report')} />
  {:else if report}
    <section class="card">
      <p class="summary">{report.summary}</p>
      <p class="meta">
        {#each report.parts as p, i (i)}{#if i}, {/if}{p.host}{p.drafted_by ? ` · ${p.drafted_by}` : ''}{/each}
        {#if left !== null}
          · {left > 0 ? t('publishes itself with the recommendations in {n} min', { n: left }) : t('publishing itself now')}
        {/if}
      </p>
      <p class="hint">{t('Drafted by an AI on the machine from git, the AI sessions and the shell; nothing is published until you do, or until it expires.')}</p>
    </section>

    {#if report.questions.length}
      <section class="card">
        <h2>{t('Questions')}</h2>
        {#each report.questions as q (q.id)}
          {@const own = report.own_answers?.[q.id]}
          {@const chosen = own ? '' : report.answers[q.id]}
          <fieldset class="q" disabled={!editable || busy}>
            <legend>
              {q.text}
              {#if q.required}<span class="req">{t('required')}</span>{:else}<span class="opt">{t('optional')}</span>{/if}
            </legend>
            {#if q.why}<p class="why">{q.why}</p>{/if}
            <div class="choices">
              {#each q.choices as c (c.id)}
                <button type="button" class="choice" class:on={chosen === c.id} class:rec={!chosen && !own && q.recommendation === c.id}
                  aria-pressed={chosen === c.id} onclick={() => answer(q.id, c.id)}>
                  <span class="label">{c.label}</span>
                  {#if q.recommendation === c.id}<span class="tag">{t('recommended')}</span>{/if}
                  {#if c.effect}<span class="effect">{c.effect}</span>{/if}
                </button>
              {/each}
              <!-- Or their own words: the question's items keep their draft,
                   with the words on their Logbook line. -->
              {#if writing[q.id] !== undefined}
                <div class="own-box">
                  <textarea class="input" rows="2" maxlength="500" placeholder={t('In your own words…')} bind:value={writing[q.id]}></textarea>
                  <div class="own-actions">
                    <button type="button" class="btn btn-sm preset-tonal-surface" onclick={() => (writing[q.id] = undefined)}>{t('Cancel')}</button>
                    <button type="button" class="btn btn-sm preset-filled-primary-500" disabled={!writing[q.id]?.trim()} onclick={() => answerOwn(q.id)}>{t('Save')}</button>
                  </div>
                </div>
              {:else}
                <button type="button" class="choice" class:on={!!own} onclick={() => (writing[q.id] = own ?? '')}>
                  <span class="label">{own ? t('Your words') : t('Other…')}</span>
                  <span class="effect">{own ? `“${own}”` : t('Answer in your own words: its items keep their draft, with your words on their Logbook line.')}</span>
                </button>
              {/if}
            </div>
          </fieldset>
        {/each}
      </section>
    {/if}

    <section class="card">
      <h2>{report.status === 'published' ? t('What was published') : t('What publishing writes')}</h2>
      <ul class="items">
        {#each items as it (it.id)}
          {@const o = outcomes.get(it.id)}
          <li class:out={it.excluded || o?.skipped} class:bad={!!it.problem || (o && !o.ok && !o.skipped)}>
            <div class="row">
              <span class="kind {it.kind}">{it.kind === 'work' ? t('work') : it.kind === 'decision' ? t('decision') : t('blocker')}</span>
              <strong>{it.title}</strong>
              <span class="dest">{where(it)}{o?.thread ? ` · ${o.thread}` : ''}</span>
              {#if it.confidence && it.confidence !== 'high'}<span class="conf">{it.confidence === 'low' ? t('low confidence') : t('medium confidence')}</span>{/if}
            </div>
            {#if it.excluded || o?.skipped}<p class="note">{t('Left out by an answer.')}</p>
            {:else}
              {#if it.proposed.logbook}<p class="line">{it.proposed.logbook}</p>{/if}
              {#if it.proposed.ticks?.length}<p class="ticks">☑ {it.proposed.ticks.join(' · ')}</p>{/if}
              {#if it.proposed.state}<p class="ticks">→ {it.proposed.state}</p>{/if}
              {#if it.byRecommendation && !o}<p class="note">{t('As the recommendation leaves it, unless you answer.')}</p>{/if}
            {/if}
            {#if it.problem}<p class="err">{it.problem}</p>{/if}
            {#if o?.error}<p class="err">{o.error}</p>{/if}
            {#if o?.missing?.length}<p class="note">{t('Not found open, so not ticked: {list}', { list: o.missing.join(' · ') })}</p>{/if}
          </li>
        {/each}
      </ul>
      {#if editable}
        <div class="foot">
          {#if report.missing_required.length}
            <span class="note">{t('Answer the required questions to publish it now.')}</span>
          {/if}
          <button class="btn preset-filled-primary-500" disabled={busy || report.missing_required.length > 0} onclick={publish}>{t('Publish')}</button>
        </div>
      {/if}
    </section>
  {/if}
</main>

<style>
  .report-page { min-height: 100dvh; background: var(--bg); color: var(--text); padding: 1rem; display: grid; gap: 0.9rem; align-content: start; max-width: 52rem; margin: 0 auto; }
  .bar { display: flex; align-items: center; gap: 0.75rem; flex-wrap: wrap; }
  h1 { margin: 0; font-family: var(--font-display); font-size: 1.25rem; flex: 1; min-width: 12rem; }
  h2 { margin: 0 0 0.6rem; font-size: 0.72rem; font-weight: 800; letter-spacing: 0.1em; text-transform: uppercase; color: var(--muted); }
  .status { padding: 0.15rem 0.6rem; border-radius: 999px; font-size: 0.75rem; font-weight: 700; border: 1px solid var(--line); }
  .status.waiting { background: color-mix(in oklab, var(--color-warning-500) 20%, transparent); }
  .status.ready { background: color-mix(in oklab, var(--accent) 16%, transparent); }
  .card { border: 1px solid var(--line); border-radius: 14px; background: var(--surface-solid); padding: 1rem 1.1rem; }
  .summary { margin: 0 0 0.4rem; line-height: 1.5; }
  .meta, .hint, .why, .note { margin: 0; font-size: 0.8rem; color: var(--muted); }
  .hint { margin-top: 0.3rem; }
  .q { border: 0; margin: 0 0 1rem; padding: 0; }
  .q:last-child { margin-bottom: 0; }
  legend { font-weight: 650; display: flex; gap: 0.5rem; align-items: baseline; flex-wrap: wrap; }
  .req, .opt, .tag, .conf { font-size: 0.66rem; font-weight: 800; letter-spacing: 0.06em; text-transform: uppercase; padding: 0.05rem 0.4rem; border-radius: 6px; }
  .req { background: color-mix(in oklab, var(--color-error-500) 18%, transparent); }
  .opt, .conf { background: var(--hover); color: var(--muted); }
  .tag { background: color-mix(in oklab, var(--accent) 18%, transparent); }
  .choices { display: grid; gap: 0.4rem; margin-top: 0.5rem; }
  .choice { display: grid; grid-template-columns: 1fr auto; gap: 0.15rem 0.5rem; text-align: left; padding: 0.55rem 0.7rem; border-radius: 10px; border: 1px solid var(--line); background: transparent; color: var(--text); cursor: pointer; }
  .choice:hover:not(:disabled) { background: var(--hover); }
  .choice.on { border-color: var(--accent); background: color-mix(in oklab, var(--accent) 12%, transparent); }
  .choice.rec { border-style: dashed; }
  .choice .effect { grid-column: 1 / -1; font-size: 0.78rem; color: var(--muted); }
  .own-box { display: grid; gap: 0.4rem; }
  .own-box textarea { width: 100%; resize: vertical; }
  .own-actions { display: flex; justify-content: flex-end; gap: 0.4rem; }
  .items { list-style: none; margin: 0; padding: 0; display: grid; gap: 0.6rem; }
  .items li { padding: 0.6rem 0.7rem; border-radius: 10px; border: 1px solid var(--line); }
  .items li.out { opacity: 0.55; }
  .items li.bad { border-color: color-mix(in oklab, var(--color-error-500) 50%, var(--line)); }
  .row { display: flex; gap: 0.5rem; align-items: baseline; flex-wrap: wrap; }
  .kind { font-size: 0.66rem; font-weight: 800; text-transform: uppercase; letter-spacing: 0.06em; color: var(--muted); }
  .dest { font-size: 0.78rem; color: var(--muted); }
  .line { margin: 0.3rem 0 0; font-size: 0.88rem; }
  .ticks { margin: 0.2rem 0 0; font-size: 0.8rem; color: var(--muted); }
  .err { margin: 0.3rem 0 0; font-size: 0.82rem; color: var(--color-error-500); }
  .foot { display: flex; justify-content: flex-end; align-items: center; gap: 0.75rem; margin-top: 0.9rem; flex-wrap: wrap; }
</style>
