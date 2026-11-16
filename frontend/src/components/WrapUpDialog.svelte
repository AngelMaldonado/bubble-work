<script lang="ts" module>
  export type WrapUp = { key: string; title: string; when: string; body: string };
</script>

<script lang="ts">
  /**
   * What the Watcher wrote, in a focused dialog: one or several wrap-ups
   * (one per team), each with its stretch of time. Tabs when there are
   * several.
   */
  import { Dialog, Portal } from '@skeletonlabs/skeleton-svelte';
  import MarkdownText from './MarkdownText.svelte';
  import { t } from '../lib/i18n';

  let { items, at = 0, heading, onclose }: { items: WrapUp[]; at?: number; heading: string; onclose: () => void } = $props();

  let tab = $state(0);
  $effect(() => { tab = Math.min(at, Math.max(0, items.length - 1)); });
  const cur = $derived(items[tab]);
</script>

<Dialog open onOpenChange={(e: { open: boolean }) => { if (!e.open) onclose(); }}>
  <Portal>
    <Dialog.Backdrop class="scrim" style="z-index: var(--z-drawer-scrim)" />
    <Dialog.Positioner class="fixed inset-0 flex items-center justify-center p-4" style="z-index: var(--z-drawer)">
      <Dialog.Content class="card bg-surface-100-900 wrap-dialog shadow-xl">
        <header class="wrap-head">
          <Dialog.Title class="wrap-title">{heading}</Dialog.Title>
          {#if items.length > 1}
            <div class="tabs" role="tablist" aria-label={t('Teams')}>
              {#each items as it, i (it.key)}
                <button type="button" role="tab" aria-selected={tab === i} class:on={tab === i} onclick={() => (tab = i)}>{it.title}</button>
              {/each}
            </div>
          {/if}
        </header>
        {#if cur}
          <p class="faint text-sm when">{items.length > 1 ? cur.when : `${cur.title} · ${cur.when}`}</p>
          <div class="page"><MarkdownText markdown={cur.body} /></div>
        {/if}
        <footer class="wrap-foot">
          <span class="faint text-sm">{t('Written by the Watcher from what moved in Bubble. It may be wrong: the threads say what happened.')}</span>
          <button type="button" class="btn btn-sm preset-tonal-surface" onclick={onclose}>{t('Close')}</button>
        </footer>
      </Dialog.Content>
    </Dialog.Positioner>
  </Portal>
</Dialog>

<style>
  :global(.wrap-dialog) { display: flex; flex-direction: column; gap: 0.7rem; width: min(46rem, 100%); max-height: min(44rem, 90dvh); padding: 1.1rem 1.25rem; }
  .wrap-head { display: flex; align-items: center; flex-wrap: wrap; gap: 0.6rem 1rem; }
  :global(.wrap-title) { margin: 0; font-family: var(--font-display); font-size: 1.6rem; font-weight: 400; }
  .tabs { display: inline-flex; flex-wrap: wrap; padding: 0.2rem; gap: 0.2rem; border: 1px solid var(--line); border-radius: 999px; }
  .tabs button { padding: 0.25rem 0.85rem; border: 0; border-radius: 999px; background: transparent; color: var(--muted); font-size: 0.9rem; font-weight: 600; }
  .tabs button.on { background: var(--accent); color: var(--color-primary-contrast-500); }
  .when { margin: 0; }
  .page { flex: 1; min-height: 0; overflow-y: auto; padding: 1rem 1.25rem; border: 1px solid var(--line); border-radius: 12px; background: var(--surface-solid); }
  .wrap-foot { display: flex; align-items: center; gap: 0.8rem; }
  .wrap-foot .faint { flex: 1; }
  .faint { color: var(--muted); }
</style>
