<script lang="ts">
  // Your Report waiting for answers, at the top of the Inbox: how many required
  // questions, and when it publishes itself with the recommendations. Read
  // every minute (Reports have no realtime: only their operations read them).
  import { api, type Report } from '../lib/api';
  import { resource } from '../lib/resource.svelte';
  import { minutesLeft } from '../lib/report';
  import { t } from '../lib/i18n';

  const mine = resource(() => api.report().catch(() => null as Report | null), { every: 60_000, keep: true, initial: null as Report | null });
  const r = $derived(mine.data && mine.data.status !== 'published' ? mine.data : null);
  const left = $derived(r ? minutesLeft(r.expires_at) : null);

  function open(e: MouseEvent) {
    if (!r || e.metaKey || e.ctrlKey) return;
    e.preventDefault();
    history.pushState({}, '', `/report/${r.id}`);
    dispatchEvent(new PopStateEvent('popstate'));
  }
</script>

{#if r}
  <a class="report-banner" href={`/report/${r.id}`} onclick={open}>
    <span class="dot" aria-hidden="true"></span>
    <span class="text">
      <strong>{t('Your Report of {day} is waiting', { day: r.day })}</strong>
      <span>
        {r.missing_required.length ? t('{n} required question(s)', { n: r.missing_required.length }) : t('ready to publish')}
        {#if left !== null}· {t('publishes itself in {n} min', { n: left })}{/if}
      </span>
    </span>
    <span class="go">{t('Answer')} →</span>
  </a>
{/if}

<style>
  .report-banner {
    display: flex; align-items: center; gap: 0.75rem; margin: 0 0 1rem; padding: 0.7rem 0.9rem; border-radius: 12px;
    border: 1px solid color-mix(in oklab, var(--accent) 45%, var(--line)); background: color-mix(in oklab, var(--accent) 10%, var(--surface-solid));
    color: var(--text); text-decoration: none;
  }
  .report-banner:hover { background: color-mix(in oklab, var(--accent) 16%, var(--surface-solid)); }
  .dot { flex: none; width: 0.6rem; height: 0.6rem; border-radius: 999px; background: var(--accent); }
  .text { display: grid; gap: 0.1rem; flex: 1; min-width: 0; font-size: 0.85rem; }
  .text span { color: var(--muted); }
  .go { font-weight: 750; font-size: 0.85rem; }
</style>
