<script lang="ts">
  // The Watcher (internal/watcher): an AI that wraps up each stretch of a
  // team's work on a schedule. The global lead sets when it runs, how strict
  // it is, whether leads get a summary and which model each step uses; and
  // can wrap up a team by hand and read what each run wrote.
  import { Slider, Switch } from '@skeletonlabs/skeleton-svelte';
  import FilterPick from './FilterPick.svelte';
  import Loading from './Loading.svelte';
  import { api, type Features, type WatchRun, type WatcherConfig } from '../lib/api';
  import { teams } from '../lib/teams.svelte';
  import { teamFeatureOn } from '../lib/features';
  import { ago } from '../lib/when';
  import { t } from '../lib/i18n';

  let { features }: { features: Features } = $props();

  let cfg = $state<WatcherConfig | null>(null);
  let saved = $state('');
  let aiReady = $state(false);
  let models = $state<string[]>([]);
  let baseModel = $state('');
  let error = $state('');
  let saving = $state(false);
  let runs = $state<WatchRun[]>([]);
  let runTeam = $state('');
  let runMsg = $state('');
  let starting = $state(false);

  async function load() {
    try {
      const r = await api.watcherConfig();
      cfg = r.config;
      saved = JSON.stringify(r.config);
      aiReady = r.ai_ready;
      error = '';
    } catch (e) {
      error = (e as Error).message;
    }
  }
  async function loadRuns() {
    try { runs = (await api.watcherRuns()).runs; } catch (e) { runMsg = (e as Error).message; }
  }
  async function loadModels() {
    try {
      const ai = await api.aiConfig();
      baseModel = ai.model ?? '';
      if (ai.configured) models = (await api.testAi()).models;
    } catch { /* the model list is a convenience */ }
  }
  load();
  loadRuns();
  loadModels();

  const dirty = $derived(!!cfg && JSON.stringify(cfg) !== saved);
  const EVERY: { v: 1 | 2 | 7; label: string }[] = [
    { v: 1, label: t('every day') }, { v: 2, label: t('every 2 days') }, { v: 7, label: t('every week') },
  ];
  const STRICT = [t('lenient'), t('relaxed'), t('balanced'), t('demanding'), t('strict')];
  const modelItems = $derived([
    { value: '-', label: baseModel ? t('Same as Settings → AI ({model})', { model: baseModel }) : t('Same as Settings → AI') },
    ...models.map((m) => ({ value: m, label: m })),
  ]);
  // The teams it can work for: AI fury and the Watcher on.
  const active = $derived(teams.list.filter((tm) => teamFeatureOn(features, tm, 'watcher') && teamFeatureOn(features, tm, 'fury')));
  $effect(() => {
    if (!runTeam && active.length) runTeam = active[0].id;
  });

  async function save(reset = false) {
    if (!cfg) return;
    saving = true;
    try {
      const r = await api.saveWatcherConfig(cfg, reset);
      cfg = r.config;
      saved = JSON.stringify(r.config);
      error = '';
    } catch (e) {
      error = (e as Error).message;
    } finally {
      saving = false;
    }
  }

  // A wrap-up by hand runs in the background: the list is read again a few
  // times while it works.
  async function wrapNow() {
    if (!runTeam) return;
    starting = true;
    runMsg = '';
    try {
      await api.watcherRun(runTeam);
      runMsg = t('Wrapping up. The run shows below when it finishes.');
      for (const ms of [2000, 5000, 10000, 20000, 40000]) setTimeout(loadRuns, ms);
    } catch (e) {
      runMsg = (e as Error).message;
    } finally {
      starting = false;
    }
  }

  const when = (iso: string) =>
    iso ? new Date(iso.replace(' ', 'T')).toLocaleString(undefined, { month: 'short', day: 'numeric', hour: '2-digit', minute: '2-digit', timeZone: 'UTC' }) : '';
  const STATUS: Record<WatchRun['status'], string> = {
    running: t('running'), done: t('done'), skipped: t('nothing moved'), failed: t('failed'),
  };
</script>

<section class="set-section">
  <p class="set-lead">
    {t('The Watcher wakes on a schedule and wraps up what each team did in that stretch: first a summary per team, then a factor for each person\'s fury, a summary for leads if you want one, and a message for each member. It only reads; it never changes heat, priority or a thread. It works for the teams that switch it on, with AI fury on.')}
  </p>
  {#if error}<p class="set-err" role="alert">{error}</p>{/if}
  {#if !aiReady && cfg}
    <p class="set-note">{t('It needs the instance\'s AI: set the proxy in Settings → AI.')}</p>
  {/if}

  {#if !cfg}
    <Loading label={t('Reading the configuration')} />
  {:else}
    <div class="set-card grid-card">
      <h3 class="m-0">{t('When it runs')}</h3>
      <div class="row">
        <span class="name">{t('Wrap up')}</span>
        <span class="seg" role="radiogroup" aria-label={t('How often it wraps up')}>
          {#each EVERY as e (e.v)}
            <button type="button" role="radio" aria-checked={cfg.every_days === e.v} class:sel={cfg.every_days === e.v}
              onclick={() => cfg && (cfg.every_days = e.v)}>{e.label}</button>
          {/each}
        </span>
        <span class="name">{t('at')}</span>
        <input class="input time" type="time" bind:value={cfg.at} aria-label={t('Time of the wrap-up (UTC)')} />
        <span class="faint text-sm">UTC</span>
      </div>
      <p class="help">{t('Each stretch is counted from the start of the team\'s cycle and never crosses into its cooldown: the last one of a cycle is cut where the cycle ends. If the server was down, the next run catches up.')}</p>

      <Slider value={[cfg.strictness]} min={1} max={5} step={1}
        onValueChange={(e: { value: number[] }) => cfg && (cfg.strictness = e.value[0])}>
        <div class="slider-head">
          <Slider.Label class="name">{t('Strictness')}</Slider.Label>
          <span class="said">{STRICT[cfg.strictness - 1]}</span>
        </div>
        <Slider.Control>
          <Slider.Track><Slider.Range /></Slider.Track>
          <Slider.Thumb index={0} aria-label={t('Strictness')}><Slider.HiddenInput /></Slider.Thumb>
        </Slider.Control>
        <Slider.MarkerGroup>
          {#each [1, 2, 3, 4, 5] as m (m)}<Slider.Marker value={m}>{m}</Slider.Marker>{/each}
        </Slider.MarkerGroup>
      </Slider>
      <p class="help">{t('How far from the plan it tolerates before it raises someone\'s fury. A person\'s SOUL.md changes how it talks to them, never this.')}</p>

      <Switch checked={cfg.lead_summary} onCheckedChange={(e: { checked: boolean }) => cfg && (cfg.lead_summary = e.checked)}>
        <Switch.Control><Switch.Thumb /></Switch.Control>
        <Switch.Label><b>{t('Summary for leads')}</b></Switch.Label>
        <Switch.HiddenInput />
      </Switch>
      <p class="help">{t('An overview of each team\'s stretch for its leads and the global leads, the same for all of them. Off, it costs no call.')}</p>

      <h3 class="m-0 models-title">{t('Models')}</h3>
      <div class="models">
        {#each [{ k: 'model_wrap', label: t('Wrap-up') }, { k: 'model_assess', label: t('Assessment') }, { k: 'model_member', label: t('Member messages') }] as step (step.k)}
          {@const key = step.k as 'model_wrap' | 'model_assess' | 'model_member'}
          <span class="name">{step.label}</span>
          <FilterPick items={modelItems} value={cfg[key] || '-'} allowEmpty={false} label={t('Model for {step}', { step: step.label })}
            onchange={(v) => cfg && (cfg[key] = v === '-' ? '' : v)} />
        {/each}
      </div>

      <div class="set-row actions">
        <button class="btn btn-sm preset-tonal-surface" disabled={saving} onclick={() => save(true)}>{t('Default settings')}</button>
        <button class="btn btn-sm preset-filled-primary-500 ml-auto" disabled={saving || !dirty} onclick={() => save()}>
          {#if saving}<Loading compact label={t('Saving')} />{:else}{dirty ? t('Save') : t('Saved')}{/if}
        </button>
      </div>
    </div>

    <div class="set-card grid-card">
      <h3 class="m-0">{t('Runs')}</h3>
      {#if active.length}
        <div class="set-row">
          <FilterPick items={active.map((tm) => ({ value: tm.id, label: tm.name }))} value={runTeam} allowEmpty={false}
            label={t('Team to wrap up')} onchange={(v) => (runTeam = v)} />
          <button class="btn btn-sm preset-filled-primary-500" disabled={starting || !aiReady} onclick={wrapNow}>
            {#if starting}<Loading compact label={t('Starting')} />{:else}{t('Wrap up now')}{/if}
          </button>
          <button class="btn btn-sm preset-tonal-surface ml-auto" onclick={loadRuns}>{t('Refresh')}</button>
        </div>
      {:else}
        <p class="help">{t('No team has it on yet: a team lead turns it on in Settings → Teams, with AI fury.')}</p>
      {/if}
      {#if runMsg}<p class="help" role="status">{runMsg}</p>{/if}
      <ul class="runs">
        {#each runs as r (r.id)}
          <li>
            <div class="run-head">
              <b>{r.team_name}</b>
              <span class="faint">{r.period_kind === 'cycle' ? t('cycle {n}', { n: r.period_number }) : t('cooldown after cycle {n}', { n: r.period_number })}
                · {when(r.window_start)} – {when(r.window_end)} UTC</span>
              <span class="status {r.status}">{STATUS[r.status]}</span>
              {#if r.manual}<span class="faint text-sm">{t('by hand')}</span>{/if}
              {#if r.finished_at}<span class="faint text-sm ml-auto">{ago(r.finished_at)}</span>{/if}
            </div>
            {#if r.error}<p class="help err">{r.error}{r.attempts > 1 ? ` · ${t('attempt {n} of 3', { n: r.attempts })}` : ''}</p>{/if}
            {#if r.summary}
              <details>
                <summary>{t('What it wrote')}</summary>
                <p class="summary">{r.summary}</p>
              </details>
            {/if}
          </li>
        {:else}
          <li class="faint">{t('No runs yet.')}</li>
        {/each}
      </ul>
    </div>
  {/if}
</section>

<style>
  .grid-card { display: grid; gap: 0.7rem; }
  .row { display: flex; flex-wrap: wrap; align-items: center; gap: 0.5rem 0.7rem; }
  .name { font-weight: 600; font-size: 0.95rem; }
  .help { margin: 0; color: var(--faint); font-size: 0.88rem; line-height: 1.45; }
  .time { width: 7.5rem; }
  .seg { display: inline-flex; padding: 2px; border-radius: 999px; background: var(--line); }
  .seg button { padding: 0.15rem 0.7rem; border-radius: 999px; color: var(--muted); font-size: 0.84rem; }
  .seg button.sel { background: var(--surface, #fff); color: var(--text); font-weight: 700; box-shadow: 0 1px 2px rgb(0 0 0 / 0.12); }
  .seg button:not(.sel):hover { color: var(--text); }
  .slider-head { display: flex; align-items: baseline; gap: 0.6rem; margin-bottom: 0.35rem; }
  .said { color: var(--muted); font-size: 0.9rem; }
  .models-title { margin-top: 0.4rem; }
  .models { display: grid; grid-template-columns: max-content minmax(0, 22rem); align-items: center; gap: 0.45rem 0.9rem; }
  .actions { margin-top: 0.4rem; padding-top: 1rem; border-top: 1px solid var(--line); }
  .runs { margin: 0; padding: 0; list-style: none; }
  .runs li { display: grid; gap: 0.3rem; padding: 0.55rem 0; border-top: 1px solid var(--line); font-size: 0.92rem; }
  .run-head { display: flex; flex-wrap: wrap; align-items: baseline; gap: 0.3rem 0.6rem; }
  .status { font-size: 0.8rem; padding: 0.05rem 0.5rem; border-radius: 999px; border: 1px solid var(--line); color: var(--muted); }
  .status.done { color: var(--text); }
  .status.failed { color: var(--color-error-600, #c33); border-color: currentColor; }
  .err { color: var(--color-error-600, #c33); }
  .summary { margin: 0.3rem 0 0; white-space: pre-wrap; color: var(--muted); }
  summary { cursor: pointer; color: var(--muted); font-size: 0.88rem; }
  .set-note { margin: 0; padding: 0.5rem 0.75rem; border-radius: 8px; background: var(--hover); font-size: 0.92rem; }
  .grow { flex: 1; }
</style>
