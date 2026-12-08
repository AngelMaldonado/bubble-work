<script lang="ts">
  // Connecting by hand: each harness's command (or config entry), with its copy
  // button. With a freshly generated token they are complete; without one, they
  // carry a gap that says what to paste.
  import { t } from '../lib/i18n';
  import { harnessCommands } from '../lib/connect';
  import { brandOf } from '../lib/agentClients';
  import ClientLogo from './ClientLogo.svelte';

  // `version`: the current section's; the X-Bubble-Connect header carries it.
  let { url, token, version = '' }: { url: string; token: string; version?: string } = $props();

  const items = $derived(harnessCommands(url, token, version));
  let copied = $state('');
  let error = $state('');

  async function copy(id: string, text: string) {
    try {
      await navigator.clipboard.writeText(text);
      copied = id;
      error = '';
      setTimeout(() => (copied = ''), 1800);
    } catch {
      error = t('The browser did not allow copying to the clipboard.');
    }
  }
</script>

<ul class="harness">
  {#each items as h (h.id)}
    <li>
      <div class="hhead">
        <ClientLogo brand={brandOf(h.name)} size={28} />
        <span class="hname">{h.name}</span>
        <button class="btn btn-sm preset-tonal-surface ml-auto" onclick={() => copy(h.id, h.code)} aria-label={t('Copy for {name}', { name: h.name })}>
          {copied === h.id ? t('✓ copied') : t('Copy')}
        </button>
      </div>
      <p class="how">{h.how}</p>
      <pre class="code"><code>{h.code}</code></pre>
    </li>
  {/each}
</ul>
{#if error}<p class="set-err" role="alert">{error}</p>{/if}

<style>
  /* One column no wider than the page: an implicit `auto` column takes the
     longest command's width and pushes the page sideways; the command scrolls
     in its own box instead. */
  .harness { display: grid; grid-template-columns: minmax(0, 1fr); gap: 1rem; margin: 0; padding: 0; list-style: none; }
  .hhead { display: flex; align-items: center; gap: 0.6rem; }
  .hname { font-size: 0.96rem; font-weight: 700; }
  .how { margin: 0.2rem 0 0.4rem; color: var(--faint); font-size: 0.84rem; line-height: 1.45; }
  .code { margin: 0; padding: 0.55rem 0.75rem; overflow-x: auto; border-radius: 8px; background: var(--hover); font-size: 0.82rem; line-height: 1.5; }
</style>
