<script lang="ts">
  // The Dumper (internal/dumper): an AI that labels what lands in each team's
  // Dump and groups it into themes, finding what keeps coming back. The global
  // lead sets when it tidies the themes and which models it uses; a team's
  // leads switch it on in Settings → Teams and can tidy their Dump by hand.
  import FilterPick from './FilterPick.svelte';
  import Loading from './Loading.svelte';
  import { api, type DumperConfig, type Features } from '../lib/api';
  import { teams } from '../lib/teams.svelte';
  import { teamFeatureOn } from '../lib/features';
  import { ago } from '../lib/when';
  import { t } from '../lib/i18n';

  let { features }: { features: Features } = $props();

  let cfg = $state<DumperConfig | null>(null);
  let saved = $state('');
  let aiReady = $state(false);
  let models = $state<string[]>([]);
  let baseModel = $state('');
  let error = $state('');
  let saving = $state(false);
  let status = $state<Record<string, { labeled: number; waiting: number; failed: number; last_tidy?: string }>>({});
  let msg = $state('');

  async function load() {
    try {
      const r = await api.dumperConfig();
      cfg = r.config;
      saved = JSON.stringify(r.config);
      aiReady = r.ai_ready;
      error = '';
    } catch (e) {
      error = (e as Error).message;
    }
  }
  async function loadModels() {
    try {
      const ai = await api.aiConfig();
      baseModel = ai.model ?? '';
      if (ai.configured) models = (await api.testAi()).models;
    } catch { /* a convenience */ }
  }
  const active = $derived(teams.list.filter((tm) => !tm.personal && teamFeatureOn(features, tm, 'dumper')));
  async function loadStatus() {
    const out: typeof status = {};
    for (const tm of active) {
      try { out[tm.id] = await api.dumperStatus(tm.id); } catch { /* not readable */ }
    }
    status = out;
  }
  load();
  loadModels();
  $effect(() => { void active.length; loadStatus(); });

  const dirty = $derived(!!cfg && JSON.stringify(cfg) !== saved);
  const modelItems = $derived([
    { value: '-', label: baseModel ? t('Same as Settings → AI ({model})', { model: baseModel }) : t('Same as Settings → AI') },
    ...models.map((m) => ({ value: m, label: m })),
  ]);

  async function save(reset = false) {
    if (!cfg) return;
    saving = true;
    try {
      const r = await api.saveDumperConfig(cfg, reset);
      cfg = r.config;
      saved = JSON.stringify(r.config);
      error = '';
    } catch (e) {
      error = (e as Error).message;
    } finally {
      saving = false;
    }
  }
  async function tidy(team: string) {
    msg = '';
    try {
      await api.dumperRun(team);
      msg = t('Tidying. The counts update as it goes.');
      for (const ms of [3000, 10000, 30000]) setTimeout(loadStatus, ms);
    } catch (e) {
      msg = (e as Error).message;
    }
  }
</script>

<section class="set-section">
  <p class="set-lead">
    {t('The Dumper reads what lands in a team\'s Dump and describes it: a title, a kind (bug, request, idea, question, chore), a summary and the team it seems to belong to. It notices when something is said again — one signal with its repeats — and groups the Dump into themes, which it tidies once a day. What it writes is a suggestion: a person who changes a kind or a theme, or renames or pins a theme, wins. It never touches heat, priority or anyone\'s Brain.')}
  </p>
  {#if error}<p class="set-err" role="alert">{error}</p>{/if}
  {#if !aiReady && cfg}<p class="set-note">{t('It needs the instance\'s AI: set the proxy in Settings → AI.')}</p>{/if}

  {#if !cfg}
    <Loading label={t('Reading the configuration')} />
  {:else}
    <div class="set-card grid-card">
      <h3 class="m-0">{t('How it works')}</h3>
      <div class="row">
        <span class="name">{t('Tidy the themes every day at')}</span>
        <input class="input time" type="time" bind:value={cfg.at} aria-label={t('Time of the tidying (UTC)')} />
        <span class="faint text-sm">UTC</span>
      </div>
      <div class="models">
        <span class="name">{t('Model')}</span>
        <FilterPick items={modelItems} value={cfg.model || '-'} allowEmpty={false} label={t('Model')}
          onchange={(v) => cfg && (cfg.model = v === '-' ? '' : v)} />
        <span class="name">{t('Embeddings')}</span>
        <input class="input" placeholder="text-embedding-3-small" bind:value={cfg.embed_model} list="dumper-models"
          autocomplete="off" data-1p-ignore data-lpignore="true" data-bwignore data-form-type="other" />
        <span class="name">{t('Vector length')}</span>
        <input class="input dims" type="number" min="0" max="4096" bind:value={cfg.embed_dims} aria-label={t('Vector length')} />
      </div>
      <datalist id="dumper-models">{#each models as m (m)}<option value={m}></option>{/each}</datalist>
      <p class="help">{t('With an embedding model (the proxy\'s /embeddings), repeats are found by meaning across the whole Dump; without one, among the latest items. Short vectors (256) are enough and keep it fast. Changing either makes the vectors again.')}</p>
      <div class="set-row actions">
        <button class="btn btn-sm preset-tonal-surface" disabled={saving} onclick={() => save(true)}>{t('Default settings')}</button>
        <button class="btn btn-sm preset-filled-primary-500 ml-auto" disabled={saving || !dirty} onclick={() => save()}>
          {#if saving}<Loading compact label={t('Saving')} />{:else}{dirty ? t('Save') : t('Saved')}{/if}
        </button>
      </div>
    </div>

    <div class="set-card grid-card">
      <h3 class="m-0">{t('Teams')}</h3>
      {#if active.length}
        <ul class="teams">
          {#each active as tm (tm.id)}
            {@const s = status[tm.id]}
            <li>
              <b>{tm.name}</b>
              {#if s}
                <span class="faint text-sm">{t('{n} labelled', { n: s.labeled })}{s.waiting ? ' · ' + t('{n} waiting', { n: s.waiting }) : ''}{s.failed ? ' · ' + t('{n} failed', { n: s.failed }) : ''}{s.last_tidy ? ' · ' + t('tidied {ago}', { ago: ago(s.last_tidy) }) : ''}</span>
              {/if}
              <button class="btn btn-sm preset-tonal-primary ml-auto" disabled={!aiReady} onclick={() => tidy(tm.id)}>{t('Tidy now')}</button>
            </li>
          {/each}
        </ul>
      {:else}
        <p class="help">{t('No team has it on yet: a team lead turns it on in Settings → Teams.')}</p>
      {/if}
      {#if msg}<p class="help" role="status">{msg}</p>{/if}
    </div>
  {/if}
</section>

<style>
  .grid-card { display: grid; gap: 0.7rem; }
  .row { display: flex; flex-wrap: wrap; align-items: center; gap: 0.5rem 0.7rem; }
  .name { font-weight: 600; font-size: 0.95rem; }
  .help { margin: 0; color: var(--faint); font-size: 0.88rem; line-height: 1.45; }
  .time { width: 7.5rem; }
  .dims { width: 7rem; }
  .models { display: grid; grid-template-columns: max-content minmax(0, 22rem); align-items: center; gap: 0.45rem 0.9rem; }
  .actions { margin-top: 0.4rem; padding-top: 1rem; border-top: 1px solid var(--line); }
  .teams { margin: 0; padding: 0; list-style: none; }
  .teams li { display: flex; flex-wrap: wrap; align-items: center; gap: 0.4rem 0.7rem; padding: 0.5rem 0; border-top: 1px solid var(--line); }
  .set-note { margin: 0; padding: 0.5rem 0.75rem; border-radius: 8px; background: var(--hover); font-size: 0.92rem; }
</style>
