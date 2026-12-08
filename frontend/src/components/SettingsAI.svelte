<script lang="ts">
  import FilterPick from './FilterPick.svelte';
  // Settings → AI: the OpenAI-compatible proxy Grill Me uses (CLI Proxy API,
  // the first). One per instance, set by the global lead.
  //
  // The key goes in and never comes back out: the server only shows its last
  // four characters. So the field is always empty, and saving without typing
  // anything keeps the one there was.
  import Loading from './Loading.svelte';
  import { api, type AiConfig } from '../lib/api';
  import { ago } from '../lib/when';
  import { t } from '../lib/i18n';

  let cfg = $state<AiConfig | null>(null);
  let baseUrl = $state('');
  let key = $state('');
  let model = $state('');
  let transcribe = $state('');
  let imageModel = $state('');
  // "Check" on the image model: drawing one small image takes a while.
  let imageCheck = $state<{ ok: boolean; text: string } | null>(null);
  let models = $state<string[]>([]);
  let tested = $state('');
  let msg = $state('');
  let busy = $state('');
  let saved = $state(false);

  async function load() {
    try {
      cfg = await api.aiConfig();
      baseUrl = cfg.base_url ?? '';
      model = cfg.model ?? '';
      transcribe = cfg.transcribe_model ?? '';
      imageModel = cfg.image_model ?? '';
    } catch (e) {
      msg = (e as Error).message;
    }
  }
  load();

  // The proxy gives them mixed (OpenAI, Anthropic, Google… in one list): they
  // are grouped by maker, OpenAI first, by the id's prefix.
  const makers: [string, RegExp][] = [
    ['OpenAI', /^(gpt|o\d|chatgpt|codex|text-|davinci|openai)/i],
    ['Anthropic', /^claude/i],
    ['Google', /^(gemini|gemma)/i],
    ['xAI', /^grok/i],
    ['Moonshot', /^kimi/i],
    ['Meta', /^(llama|muse)/i],
    ['Qwen', /^qwen/i],
    ['DeepSeek', /^deepseek/i],
  ];
  // The image models the proxy offers (gpt-image-2, gpt-image-2.5…), and the
  // saved one even when it no longer lists it.
  const imageModels = $derived.by(() => {
    const ids = models.filter((m) => /image/i.test(m));
    return imageModel && !ids.includes(imageModel) ? [imageModel, ...ids] : ids;
  });
  const groups = $derived.by(() => {
    const all = model && !models.includes(model) ? [model, ...models] : models;
    const out = new Map<string, string[]>();
    const others = t('Others');
    for (const m of all) {
      const who = makers.find(([, re]) => re.test(m.replace(/^.*\//, '')))?.[0] ?? others;
      out.set(who, [...(out.get(who) ?? []), m]);
    }
    return [...makers.map(([n]) => n), others].filter((n) => out.has(n)).map((n) => [n, out.get(n)!] as const);
  });

  // The model list arrives by itself: once there is a URL and a key (typed
  // or saved), a moment after typing stops. Picking never waits for "Test
  // connection". Only the newest answer counts.
  let listing = $state(false);
  let listError = $state('');
  let fixedUrl = $state('');
  let seq = 0;
  let timer = 0;
  $effect(() => {
    const u = baseUrl.trim();
    const k = key.trim();
    if (!cfg || !/^https?:\/\/[^/\s]+/.test(u) || (!k && !cfg.key_hint)) return;
    clearTimeout(timer);
    timer = window.setTimeout(() => test(true), 600);
    return () => clearTimeout(timer);
  });

  async function test(quiet = false) {
    const mine = ++seq;
    if (quiet) listing = true;
    else {
      busy = 'test';
      msg = '';
    }
    tested = listError = '';
    try {
      const r = await api.testAi({ base_url: baseUrl.trim(), api_key: key.trim() });
      if (mine !== seq) return;
      models = r.models;
      // The proxy answered under /v1: the field takes the URL that works.
      if (r.base_url && r.base_url !== baseUrl.trim()) {
        fixedUrl = r.base_url;
        baseUrl = r.base_url;
      }
      tested = r.models.length === 1 ? t('✓ 1 model, {ms} ms', { ms: r.ms }) : t('✓ {n} models, {ms} ms', { n: r.models.length, ms: r.ms });
      if (!model && r.models.length) model = r.models[0];
    } catch (e) {
      if (mine !== seq) return;
      models = [];
      if (quiet) listError = (e as Error).message;
      else msg = (e as Error).message;
    } finally {
      if (mine === seq) {
        listing = false;
        if (busy === 'test') busy = '';
      }
    }
  }

  async function save(e: SubmitEvent) {
    e.preventDefault();
    busy = 'save';
    msg = '';
    try {
      cfg = await api.saveAiConfig({ base_url: baseUrl.trim(), api_key: key.trim(), model: model.trim(), transcribe_model: transcribe.trim(), image_model: imageModel.trim() });
      key = '';
      saved = true;
      setTimeout(() => (saved = false), 1800);
    } catch (e) {
      msg = (e as Error).message;
    } finally {
      busy = '';
    }
  }

  // Draws one small, low-quality image with the SAVED proxy and the typed model.
  async function checkImage() {
    busy = 'image';
    imageCheck = null;
    try {
      const r = await api.testImage(imageModel.trim());
      imageCheck = { ok: true, text: t('✓ {model} drew an image, {ms} ms', { model: r.model, ms: r.ms }) };
    } catch (e) {
      imageCheck = { ok: false, text: (e as Error).message };
    } finally {
      busy = '';
    }
  }

  async function clear() {
    busy = 'clear';
    msg = '';
    try {
      cfg = await api.saveAiConfig({ clear: true });
      baseUrl = model = key = tested = transcribe = imageModel = '';
      imageCheck = null;
      models = [];
    } catch (e) {
      msg = (e as Error).message;
    } finally {
      busy = '';
    }
  }
</script>

<section class="set-section">
  <p class="set-lead">
    {t('The AI that runs')} <b>{t('inside')}</b> {t('Bubble: it is used by')} <b>Grill Me</b>{t(', in the planner, to plan with anyone on the team. It talks to an OpenAI-compatible proxy')}
    (<a href="https://github.com/router-for-me/CLIProxyAPI" target="_blank" rel="noreferrer">CLI Proxy API</a>,
    OpenRouter, LiteLLM…). {t('The key stays on the server; the browser never sees it.')}
  </p>

  {#if !cfg}
    {#if !msg}<Loading label={t('Loading the AI')} />{/if}
  {:else}
    <form class="set-card ai-form" onsubmit={save}>
      <div class="set-row">
        <h3 class="m-0 grow">Proxy</h3>
        <span class="state" class:on={cfg.configured}>{cfg.configured ? t('Ready') : t('Not configured')}</span>
      </div>
      <label class="field">
        <span>{t('Base URL')}</span>
        <input class="input" type="url" placeholder="http://cliproxy:8317/v1" bind:value={baseUrl}
          autocomplete="off" data-1p-ignore data-lpignore="true" data-bwignore data-form-type="other" />
        <small class="help">{t('Up to')} <code>/v1</code>{t(': Bubble appends')} <code>/chat/completions</code> {t('and')} <code>/models</code>.</small>
        {#if fixedUrl && fixedUrl === baseUrl.trim()}<small class="help ok">{t('The proxy answers under /v1: the URL was completed. Save to keep it.')}</small>{/if}
      </label>
      <label class="field">
        <span>API key</span>
        <input class="input" type="password" bind:value={key}
          placeholder={cfg.key_hint ? t('Saved ({hint}) — type another one to replace it', { hint: cfg.key_hint }) : t("The proxy's client key")}
          autocomplete="new-password" data-1p-ignore data-lpignore="true" data-bwignore data-form-type="other" />
      </label>
      <label class="field">
        <span>{t('Model')}</span>
        {#if groups.length}
          <!-- Searchable: a proxy can offer dozens of models. -->
          <FilterPick items={groups.flatMap(([who, ids]) => ids.map((m) => ({ value: m, label: `${m} · ${who}` })))}
            value={model} label={t('Model')} any={t('Pick a model')} allowEmpty={!model}
            onchange={(v) => (model = v)} />
        {:else}
          <input class="input" placeholder={t('Test the connection to see which there are')} bind:value={model}
            autocomplete="off" data-1p-ignore data-lpignore="true" data-bwignore data-form-type="other" />
        {/if}
        <small class="help">{t('One that can call tools (function calling).')}</small>
        {#if listing}<small class="help">{t('Listing the proxy’s models…')}</small>
        {:else if listError}<small class="help err">{t('Could not list the models: {error}', { error: listError })}</small>
        {:else if models.length && model && !models.includes(model)}<small class="help err">{t('This proxy does not offer {model}: pick one of its models.', { model })}</small>{/if}
      </label>
      <label class="field">
        <span>{t('Voice notes')}</span>
        <input class="input" placeholder="whisper-1" bind:value={transcribe} list="ai-models"
          autocomplete="off" data-1p-ignore data-lpignore="true" data-bwignore data-form-type="other" />
        <datalist id="ai-models">{#each models as m (m)}<option value={m}></option>{/each}</datalist>
        <small class="help">{t('The model that turns WhatsApp voice notes into text, through')} <code>/audio/transcriptions</code>. {t('Empty: voice notes are kept untranscribed.')}</small>
      </label>
      <div class="field">
        <label for="ai-image-model">{t('Image model')}</label>
        <div class="set-row">
          {#if imageModels.length}
            <div class="grow">
              <FilterPick items={imageModels.map((m) => ({ value: m, label: m }))} value={imageModel}
                label={t('Image model')} any={t('No image model')} onchange={(v) => (imageModel = v)} />
            </div>
          {:else}
            <input id="ai-image-model" class="input grow" placeholder="gpt-image-2" bind:value={imageModel}
              autocomplete="off" data-1p-ignore data-lpignore="true" data-bwignore data-form-type="other" />
          {/if}
          <button type="button" class="btn btn-sm preset-tonal-surface" disabled={!!busy || !imageModel.trim() || !cfg.base_url || !cfg.key_hint}
            title={t('Draws one small image with the saved proxy')} onclick={checkImage}>
            {#if busy === 'image'}<Loading compact label={t('Drawing…')} />{:else}{t('Check')}{/if}
          </button>
        </div>
        <small class="help">{t('For project mascots. gpt-image-2 through CLIProxyAPI.')} {t('Empty: projects keep their band icons.')}</small>
        {#if imageCheck}<small class="help" class:ok={imageCheck.ok} class:err={!imageCheck.ok} role="status">{imageCheck.text}</small>{/if}
      </div>
      <div class="set-row">
        <button type="button" class="btn btn-sm preset-tonal-surface" disabled={!!busy || !baseUrl.trim() || (!key.trim() && !cfg.key_hint)} onclick={() => test()}>
          {#if busy === 'test'}<Loading compact label={t('Testing')} />{:else}{t('Test connection')}{/if}
        </button>
        {#if tested}<span class="ok">{tested}</span>{/if}
        <button type="submit" class="btn btn-sm preset-filled-primary-500 ml-auto" disabled={!!busy || !baseUrl.trim() || !model.trim()}>
          {#if busy === 'save'}<Loading compact label={t('Saving')} />{:else if saved}✓ {t('Saved')}{:else}{t('Save')}{/if}
        </button>
      </div>
      {#if cfg.updated}<p class="help">{t('Changed {ago}.', { ago: ago(cfg.updated) })}</p>{/if}
    </form>

    {#if cfg.configured}
      <div class="set-card">
        <div class="set-row">
          <p class="help grow">{t('Removing it turns Grill Me off for everyone. Saved sessions stay.')}</p>
          <button class="btn btn-sm preset-tonal-surface" disabled={!!busy} onclick={clear}>
            {#if busy === 'clear'}<Loading compact label={t('Removing')} />{:else}{t('Remove the AI')}{/if}
          </button>
        </div>
      </div>
    {/if}
  {/if}
  {#if msg}<p class="set-err" role="alert">{msg}</p>{/if}
</section>

<style>
  /* Room between the fields: each is a label, its control and its help. */
  .ai-form { display: flex; flex-direction: column; gap: 1.1rem; }
  .ai-form :global(h3) { margin-bottom: 0; }
  .help { margin: 0; color: var(--faint); font-size: 0.88rem; line-height: 1.45; }
  .grow { flex: 1; }
  .field { display: flex; flex-direction: column; gap: 0.3rem; font-size: 0.92rem; color: var(--muted); }
  .state { font-size: 0.84rem; padding: 0.15rem 0.55rem; border-radius: 999px; background: var(--hover); color: var(--faint); }
  .state.on { color: var(--color-success-500); }
  .ok { font-size: 0.88rem; color: var(--color-success-500); }
  .help.err { color: var(--color-error-500, #c33); }
  .help.ok { color: var(--color-success-500); }
</style>
