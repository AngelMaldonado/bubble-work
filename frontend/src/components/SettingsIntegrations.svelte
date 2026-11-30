<script lang="ts">
  // Integrations: which other systems Bubble notifies, and with what.
  //
  // cuby.work is the first. It leaves work here through /api/integrations with
  // the agent token of one of its accounts (Settings → Agent of that account),
  // and learns from a webhook when it finished. This is the second part: the
  // destinations, set by the global lead, like the traffic-light webhook.
  import Loading from './Loading.svelte';
  import { t } from '../lib/i18n';
  import { api, type Webhook } from '../lib/api';
  import { ago } from '../lib/when';

  let hooks = $state<Webhook[]>([]);
  let events = $state<string[]>([]);
  let loaded = $state(false);
  let msg = $state('');
  let busy = $state('');
  let secret = $state('');
  let secretFor = $state('');
  let copied = $state(false);

  let name = $state('');
  let url = $state('');
  let skip = $state('');

  async function load() {
    try {
      const r = await api.webhooks();
      hooks = r.webhooks;
      events = r.events;
    } catch (e) {
      msg = (e as Error).message;
    } finally {
      loaded = true;
    }
  }
  load();

  async function run(what: string, p: () => Promise<unknown>) {
    busy = what;
    msg = '';
    try {
      await p();
      await load();
    } catch (e) {
      msg = (e as Error).message;
    } finally {
      busy = '';
    }
  }

  function create(e: SubmitEvent) {
    e.preventDefault();
    run('create', async () => {
      const r = await api.createWebhook({ name: name.trim(), url: url.trim(), events, skip_actor: skip.trim() });
      secret = r.secret;
      secretFor = r.name;
      name = url = skip = '';
    });
  }

  function toggleEvent(h: Webhook, ev: string) {
    const next = h.events.includes(ev) ? h.events.filter((x) => x !== ev) : [...h.events, ev];
    run(`ev:${h.id}`, () => api.saveWebhook(h.id, { events: next }));
  }

  async function copySecret() {
    try {
      await navigator.clipboard.writeText(secret);
      copied = true;
      setTimeout(() => (copied = false), 1800);
    } catch {
      msg = t('The browser did not allow copying to the clipboard.');
    }
  }
</script>

<section class="set-section">
  <p class="set-lead">
    {t('Another system —cuby.work, the first— leaves work here with the agent token of one of its accounts and learns when it finished through a webhook. Each notice is signed')}
    (<code>X-Bubble-Signature</code>{t(', HMAC-SHA256 of the body) and retried until the receiver answers 2xx.')}
  </p>

  {#if !loaded}
    <Loading label={t('Loading integrations')} />
  {:else}
    {#if secret}
      <!-- The only time the secret leaves the server. -->
      <div class="set-card secret-box" role="status">
        <h3 class="m-0">«{secretFor}»</h3>
        <p class="help">{t('Secret to verify the signatures. Copy it now: it is not shown again.')}</p>
        <code class="secret">{secret}</code>
        <div class="set-row">
          <button class="btn btn-sm preset-filled-primary-500" onclick={copySecret}>{copied ? t('✓ copied') : t('Copy secret')}</button>
          <button class="btn btn-sm preset-tonal-surface ml-auto" onclick={() => (secret = '')}>{t('I saved it')}</button>
        </div>
      </div>
    {/if}

    {#each hooks as h (h.id)}
      <div class="set-card">
        <div class="set-row">
          <h3 class="m-0 grow">{h.name}</h3>
          <label class="toggle">
            <input type="checkbox" checked={h.active} disabled={!!busy}
              onchange={() => run(`active:${h.id}`, () => api.saveWebhook(h.id, { active: !h.active }))} />
            <span>{h.active ? t('Active') : t('Paused')}</span>
          </label>
        </div>
        <p class="help mono">{h.url}</p>
        <div class="set-row events">
          {#each events as ev (ev)}
            <label class="toggle">
              <input type="checkbox" checked={h.events.includes(ev)} disabled={!!busy} onchange={() => toggleEvent(h, ev)} />
              <code>{ev}</code>
            </label>
          {/each}
        </div>
        {#if h.skip_actor}
          <p class="help">{t('Not notified of what is done by')} <b>{h.skip_actor}</b>{t(': the integration account does not hear itself.')}</p>
        {/if}
        <div class="set-row">
          <button class="btn btn-sm preset-tonal-surface" disabled={!!busy} onclick={() => run(`test:${h.id}`, () => api.testWebhook(h.id))}>
            {#if busy === `test:${h.id}`}<Loading compact label={t('Sending')} />{:else}{t('Send ping')}{/if}
          </button>
          <button class="btn btn-sm preset-tonal-surface" disabled={!!busy}
            onclick={() => run(`rotate:${h.id}`, async () => { const r = await api.saveWebhook(h.id, { rotate: true }); if (r.secret) { secret = r.secret; secretFor = r.name; } })}>
            {t('Generate another secret')}
          </button>
          <button class="btn btn-sm preset-tonal-surface ml-auto" disabled={!!busy} onclick={() => run(`del:${h.id}`, () => api.deleteWebhook(h.id))}>
            {t('Delete')}
          </button>
        </div>
        <p class="help">
          {#if h.last_at}{t('Last sent {ago}: {status}.', { ago: ago(h.last_at), status: h.last_status })}{:else}{t('Has not sent anything yet.')}{/if}
          {#if h.pending}{h.pending === 1 ? t('1 pending retry.') : t('{n} pending retries.', { n: h.pending })}{/if}
          {#if h.dead}{t('{n} undelivered after every attempt.', { n: h.dead })}{/if}
        </p>
      </div>
    {/each}

    <form class="set-card" onsubmit={create}>
      <h3 class="m-0">{t('New webhook')}</h3>
      <div class="fields">
        <input class="input" placeholder={t('Name, e.g. cuby.work')} maxlength="80" bind:value={name}
          autocomplete="off" data-1p-ignore data-lpignore="true" data-bwignore data-form-type="other" />
        <input class="input" type="url" placeholder="https://cuby.work/api/integrations/bubble/webhook" bind:value={url}
          autocomplete="off" data-1p-ignore data-lpignore="true" data-bwignore data-form-type="other" />
        <input class="input" type="email" placeholder={t('Email of the integration account (optional)')} bind:value={skip}
          autocomplete="off" data-1p-ignore data-lpignore="true" data-bwignore data-form-type="other" />
        <p class="help">{t('Listens to every event there is ({events}); they can be removed later.', { events: events.join(', ') })}</p>
      </div>
      <div class="set-row">
        <button class="btn btn-sm preset-filled-primary-500" type="submit" disabled={!!busy || !name.trim() || !url.trim()}>
          {#if busy === 'create'}<Loading compact label={t('Creating')} />{:else}{t('Create')}{/if}
        </button>
      </div>
    </form>
  {/if}
  {#if msg}<p class="set-err" role="alert">{msg}</p>{/if}
</section>

<style>
  .help { margin: 0; color: var(--faint); font-size: 0.88rem; line-height: 1.45; }
  .mono { font-family: ui-monospace, monospace; word-break: break-all; }
  .grow { flex: 1; }
  .fields { display: flex; flex-direction: column; gap: 0.6rem; }
  .toggle { display: inline-flex; align-items: center; gap: 0.4rem; font-size: 0.92rem; color: var(--muted); }
  .events { flex-wrap: wrap; }
  .secret { display: block; padding: 0.5rem 0.7rem; border-radius: 8px; background: var(--hover); word-break: break-all; font-size: 0.88rem; }
</style>
