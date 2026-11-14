<script lang="ts">
  // Ajustes → IA: el proxy compatible con OpenAI que usa Grill Me (CLI Proxy
  // API, el primero). Uno por instancia, lo pone el lead global.
  //
  // La clave entra y no vuelve a salir: el servidor sólo enseña sus últimos
  // cuatro caracteres. Por eso el campo está siempre vacío y guardar sin
  // escribir nada conserva la que había.
  import Loading from './Loading.svelte';
  import { api, type AiConfig } from '../lib/api';
  import { ago } from '../lib/when';

  let cfg = $state<AiConfig | null>(null);
  let baseUrl = $state('');
  let key = $state('');
  let model = $state('');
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
      // Con un proxy guardado, la lista de modelos llega sola: elegir no
      // debería pedir antes «Probar conexión».
      if (cfg.base_url && cfg.key_hint) test(true);
    } catch (e) {
      msg = (e as Error).message;
    }
  }
  load();

  // El proxy los da revueltos (OpenAI, Anthropic, Google… en una lista): se
  // agrupan por quién los hace, con OpenAI primero, por el prefijo del id.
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
  const groups = $derived.by(() => {
    const all = model && !models.includes(model) ? [model, ...models] : models;
    const out = new Map<string, string[]>();
    for (const m of all) {
      const who = makers.find(([, re]) => re.test(m.replace(/^.*\//, '')))?.[0] ?? 'Otros';
      out.set(who, [...(out.get(who) ?? []), m]);
    }
    return [...makers.map(([n]) => n), 'Otros'].filter((n) => out.has(n)).map((n) => [n, out.get(n)!] as const);
  });

  async function test(quiet = false) {
    busy = quiet ? '' : 'test';
    if (!quiet) msg = tested = '';
    try {
      const r = await api.testAi({ base_url: baseUrl.trim(), api_key: key.trim() });
      models = r.models;
      tested = `✓ ${r.models.length} modelo${r.models.length === 1 ? '' : 's'}, ${r.ms} ms`;
      if (!model && r.models.length) model = r.models[0];
    } catch (e) {
      if (!quiet) msg = (e as Error).message;
    } finally {
      busy = '';
    }
  }

  async function save(e: SubmitEvent) {
    e.preventDefault();
    busy = 'save';
    msg = '';
    try {
      cfg = await api.saveAiConfig({ base_url: baseUrl.trim(), api_key: key.trim(), model: model.trim() });
      key = '';
      saved = true;
      setTimeout(() => (saved = false), 1800);
    } catch (e) {
      msg = (e as Error).message;
    } finally {
      busy = '';
    }
  }

  async function clear() {
    busy = 'clear';
    msg = '';
    try {
      cfg = await api.saveAiConfig({ clear: true });
      baseUrl = model = key = tested = '';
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
    La IA que corre <b>dentro</b> de Bubble: la usa <b>Grill Me</b>, en el planeador, para planear con
    cualquier persona del equipo. Habla con un proxy compatible con OpenAI
    (<a href="https://github.com/router-for-me/CLIProxyAPI" target="_blank" rel="noreferrer">CLI Proxy API</a>,
    OpenRouter, LiteLLM…). La clave se queda en el servidor; el navegador nunca la ve.
  </p>

  {#if !cfg}
    {#if !msg}<Loading label="Cargando la IA" />{/if}
  {:else}
    <form class="set-card" onsubmit={save}>
      <div class="set-row">
        <h3 class="m-0 grow">Proxy</h3>
        <span class="state" class:on={cfg.configured}>{cfg.configured ? 'Lista' : 'Sin configurar'}</span>
      </div>
      <label class="field">
        <span>URL base</span>
        <input class="input" type="url" placeholder="http://cliproxy:8317/v1" bind:value={baseUrl}
          autocomplete="off" data-1p-ignore data-lpignore="true" data-bwignore data-form-type="other" />
        <small class="help">Hasta <code>/v1</code>: Bubble agrega <code>/chat/completions</code> y <code>/models</code>.</small>
      </label>
      <label class="field">
        <span>API key</span>
        <input class="input" type="password" bind:value={key}
          placeholder={cfg.key_hint ? `Guardada (${cfg.key_hint}) — escribe otra para reemplazarla` : 'La clave de cliente del proxy'}
          autocomplete="new-password" data-1p-ignore data-lpignore="true" data-bwignore data-form-type="other" />
      </label>
      <label class="field">
        <span>Modelo</span>
        {#if groups.length}
          <select class="select" bind:value={model}>
            {#if !model}<option value="" disabled>Elige un modelo</option>{/if}
            {#each groups as [who, ids] (who)}
              <optgroup label={who}>
                {#each ids as m (m)}<option value={m}>{m}</option>{/each}
              </optgroup>
            {/each}
          </select>
        {:else}
          <input class="input" placeholder="Prueba la conexión para ver los que hay" bind:value={model}
            autocomplete="off" data-1p-ignore data-lpignore="true" data-bwignore data-form-type="other" />
        {/if}
        <small class="help">Uno que sepa llamar tools (function calling).</small>
      </label>
      <div class="set-row">
        <button type="button" class="btn btn-sm preset-tonal-surface" disabled={!!busy || !baseUrl.trim() || (!key.trim() && !cfg.key_hint)} onclick={() => test()}>
          {#if busy === 'test'}<Loading compact label="Probando" />{:else}Probar conexión{/if}
        </button>
        {#if tested}<span class="ok">{tested}</span>{/if}
        <button type="submit" class="btn btn-sm preset-filled-primary-500 ml-auto" disabled={!!busy || !baseUrl.trim() || !model.trim()}>
          {#if busy === 'save'}<Loading compact label="Guardando" />{:else if saved}✓ Guardado{:else}Guardar{/if}
        </button>
      </div>
      {#if cfg.updated}<p class="help">Cambiado {ago(cfg.updated)}.</p>{/if}
    </form>

    {#if cfg.configured}
      <div class="set-card">
        <div class="set-row">
          <p class="help grow">Quitarla apaga Grill Me para todos. Las sesiones guardadas se quedan.</p>
          <button class="btn btn-sm preset-tonal-surface" disabled={!!busy} onclick={clear}>
            {#if busy === 'clear'}<Loading compact label="Quitando" />{:else}Quitar la IA{/if}
          </button>
        </div>
      </div>
    {/if}
  {/if}
  {#if msg}<p class="set-err" role="alert">{msg}</p>{/if}
</section>

<style>
  .help { margin: 0; color: var(--faint); font-size: 0.8rem; line-height: 1.45; }
  .grow { flex: 1; }
  .field { display: flex; flex-direction: column; gap: 0.3rem; font-size: 0.85rem; color: var(--muted); }
  .state { font-size: 0.78rem; padding: 0.15rem 0.55rem; border-radius: 999px; background: var(--hover); color: var(--faint); }
  .state.on { color: var(--color-success-500); }
  .ok { font-size: 0.8rem; color: var(--color-success-500); }
</style>
