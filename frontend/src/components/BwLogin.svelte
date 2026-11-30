<script lang="ts">
  // Approving a `bw login`: the page the CLI prints. It says which machine
  // asks, and approving issues a token in your name for bw there (a full one:
  // bw writes threads for your agents). Only approve a code you just saw in
  // your own terminal.
  import { api, type BwLogin } from '../lib/api';
  import { t } from '../lib/i18n';
  import Loading from './Loading.svelte';

  let { code, onback }: { code: string; onback?: () => void } = $props();

  let login = $state<BwLogin | null>(null);
  let error = $state('');
  let done = $state<'' | 'approved' | 'denied'>('');
  let busy = $state(false);

  $effect(() => {
    const c = code;
    login = null;
    error = '';
    done = '';
    api.bwLogin(c).then(
      (l) => { if (c === code) login = l; },
      (e) => { if (c === code) error = (e as Error).message; },
    );
  });

  async function decide(approve: boolean) {
    busy = true;
    error = '';
    try {
      await api.bwDecide(code, approve);
      done = approve ? 'approved' : 'denied';
    } catch (e) {
      error = (e as Error).message;
    } finally {
      busy = false;
    }
  }
</script>

<main class="bw-login">
  <section class="card" aria-labelledby="bw-title">
    <h1 id="bw-title">{t('Log in bw')}</h1>
    <p class="code" aria-label={t('code')}>{code}</p>
    {#if done === 'approved'}
      <p class="ok" role="status">{t('Approved. Go back to your terminal: bw is logged in.')}</p>
      <button class="btn btn-sm preset-tonal-surface" onclick={() => onback?.()}>{t('Back to Bubble')}</button>
    {:else if done === 'denied'}
      <p role="status">{t('Denied. Nothing was given to that machine.')}</p>
      <button class="btn btn-sm preset-tonal-surface" onclick={() => onback?.()}>{t('Back to Bubble')}</button>
    {:else if error}
      <p class="err" role="alert">{error}</p>
      <button class="btn btn-sm preset-tonal-surface" onclick={() => onback?.()}>{t('Back to Bubble')}</button>
    {:else if !login}
      <Loading label={t('Reading the login')} />
    {:else}
      <p>{t('bw on {host} asks to act as you: read and write your threads, signed with your name.', { host: login.host })}</p>
      <p class="warn">{t('Only approve it if you just ran bw login and your terminal shows this same code.')}</p>
      <div class="row">
        <button class="btn btn-sm preset-filled-primary-500" disabled={busy} onclick={() => decide(true)}>{t('Approve')}</button>
        <button class="btn btn-sm preset-tonal-surface" disabled={busy} onclick={() => decide(false)}>{t('Deny')}</button>
      </div>
      <p class="faint">{t('It creates a token named «bw · {host}» that expires in 90 days; you can revoke it in Settings → Tokens.', { host: login.host })}</p>
    {/if}
  </section>
</main>

<style>
  .bw-login { min-height: 100dvh; display: grid; place-items: center; padding: 1rem; background: var(--bg); }
  .card {
    width: min(28rem, 100%); display: grid; gap: 0.75rem; padding: 1.4rem 1.5rem; border: 1px solid var(--line);
    border-radius: 16px; background: var(--surface-solid); box-shadow: 0 12px 40px rgb(0 0 0 / 0.18); color: var(--text);
  }
  h1 { margin: 0; font-family: var(--font-display); font-size: 1.3rem; }
  .code { margin: 0; font-family: ui-monospace, monospace; font-size: 1.6rem; font-weight: 800; letter-spacing: 0.12em; }
  p { margin: 0; font-size: 0.9rem; line-height: 1.45; }
  .warn { color: var(--muted); }
  .faint { color: var(--muted); font-size: 0.78rem; }
  .ok { color: var(--color-success-600, var(--text)); font-weight: 650; }
  .err { color: var(--color-error-500); }
  .row { display: flex; gap: 0.5rem; }
</style>
