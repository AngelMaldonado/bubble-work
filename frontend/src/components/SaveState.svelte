<script lang="ts">
  /** What an autosave is doing, in a few words: the same indicator a thread's
   *  document shows while it is written. */
  import type { SaveStatus } from '../lib/autosave.svelte';
  import { t } from '../lib/i18n';

  let { state }: { state: SaveStatus } = $props();
</script>

<span class="save-state" data-state={state} role="status">
  {#if state === 'dirty'}<span class="dot"></span>{t('Unsaved changes')}
  {:else if state === 'saving'}{t('Saving…')}
  {:else if state === 'failed'}{t('Not saved')}
  {:else}{t('Saved')}{/if}
</span>

<style>
  .save-state { display: inline-flex; align-items: center; gap: 0.35rem; font-size: 0.76rem; color: var(--muted); }
  .save-state[data-state='failed'] { color: var(--color-error-500, #c33); }
  .dot { width: 0.45rem; height: 0.45rem; border-radius: 999px; background: var(--warm, var(--accent)); }
</style>
