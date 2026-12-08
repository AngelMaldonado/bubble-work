<script lang="ts" module>
  export type WrapUp = { key: string; title: string; when: string; body: string };
</script>

<script lang="ts">
  /**
   * What the Watcher wrote, in a focused dialog: one or several wrap-ups
   * (one per team), each with its stretch of time. Tabs when there are
   * several, a team picker in the corner (the planner's) when there are
   * several. Given a paper (lib/paper.ts), the whole dialog is that sheet and
   * the text is printed on it, flat.
   */
  import { Dialog, Portal } from '@skeletonlabs/skeleton-svelte';
  import MarkdownText from './MarkdownText.svelte';
  import { t } from '../lib/i18n';
  import type { Paper } from '../lib/paper';
  import TeamPick from './TeamPick.svelte';
  import InfoTip from './InfoTip.svelte';
  import Mascot from './Mascot.svelte';
  import { narrow } from '../lib/viewport.svelte';

  let { items, at = 0, heading, paper, tilt = 0, onclose }: {
    items: WrapUp[]; at?: number; heading: string;
    /** the paper it is printed on; without it, the app's surface */
    paper?: Paper;
    /** how crooked the sheet lies, in degrees (only on paper) */
    tilt?: number;
    onclose: () => void;
  } = $props();

  let tab = $state(0);
  $effect(() => { tab = Math.min(at, Math.max(0, items.length - 1)); });
  const cur = $derived(items[tab]);
</script>

<Dialog open onOpenChange={(e: { open: boolean }) => { if (!e.open) onclose(); }}>
  <Portal>
    <Dialog.Backdrop class="scrim" style="z-index: var(--z-drawer-scrim)" />
    <Dialog.Positioner class="fixed inset-0 flex items-center justify-center p-4" style="z-index: var(--z-drawer)">
      <!-- `rotate`, not `transform`: it adds to the dialog's own opening motion. -->
      <Dialog.Content class="wrap-dialog {paper ? `paper paper-${paper} on-paper` : 'card bg-surface-100-900 shadow-xl'}"
        style={paper && tilt ? `rotate: ${tilt}deg` : undefined}>
        <header class="wrap-head">
          <Dialog.Title class="wrap-title">{heading}</Dialog.Title>
          {#if items.length > 1}
            <!-- Whose: yours (only you read it) or one of your teams'. -->
            <span class="pick">
              <TeamPick teams={items.map((it) => ({ id: it.key, name: it.title, personal: it.key === 'me' }))}
                value={cur?.key ?? ''} label={t('Teams')} onchange={(k) => (tab = Math.max(0, items.findIndex((it) => it.key === k)))} />
            </span>
          {/if}
        </header>
        {#if cur}
          <p class="faint text-sm when">{items.length > 1 ? cur.when : `${cur.title} · ${cur.when}`}</p>
          <div class="page" class:flat={!!paper}><MarkdownText markdown={cur.body} /></div>
        {/if}
        <footer class="wrap-foot">
          {#snippet note()}{t('Written by the Watcher from what moved in Bubble. It may be wrong: the threads say what happened.')}{/snippet}
          {#if narrow.on}
            <!-- On a phone, who wrote it; pressing it says how far to trust it. -->
            <InfoTip label={t('Who wrote this')} placement="top-start" portal={false}>
              {#snippet face()}<Mascot who="watcher" mood="asleep" size={40} />{/snippet}
              <p>{@render note()}</p>
            </InfoTip>
          {:else}
            <span class="faint text-sm">{@render note()}</span>
          {/if}
          <button type="button" class="btn btn-sm {paper ? 'ink-btn' : 'preset-tonal-surface'}" onclick={onclose}>{t('Close')}</button>
        </footer>
      </Dialog.Content>
    </Dialog.Positioner>
  </Portal>
</Dialog>

<style>
  :global(.wrap-dialog) { display: flex; flex-direction: column; gap: 0.7rem; width: min(46rem, 100%); max-height: min(44rem, 90dvh); padding: 1.1rem 1.25rem; }
  .wrap-head { display: flex; align-items: center; flex-wrap: wrap; gap: 0.6rem 1rem; }
  :global(.wrap-title) { margin: 0; font-family: var(--font-display); font-size: 1.6rem; font-weight: 400; }
  .pick { margin-left: auto; }
  .when { margin: 0; }
  .page { flex: 1; min-height: 0; overflow-y: auto; padding: 1rem 1.25rem; border: 1px solid var(--line); border-radius: 12px; background: var(--surface-solid); }
  /* On paper the dialog IS the sheet: its edge, more room, and the text
     printed on it with no box of its own (the notebook leaves its margin, the
     postcard its stripes). */
  :global(.wrap-dialog.on-paper) { border-radius: 5px; padding: 1.5rem 1.75rem 1.2rem; gap: 0.8rem; }
  :global(.wrap-dialog.on-paper.paper-notebook) { padding-left: 2.6rem; }
  :global(.wrap-dialog.on-paper.paper-postcard) { padding-top: 1.9rem; }
  :global(.wrap-dialog.on-paper.paper-newsprint) .wrap-head { border-bottom: 3px double var(--line); padding-bottom: 0.5rem; }
  .page.flat { padding: 0 0.15rem 0 0; border: 0; border-radius: 0; background: transparent; }
  .ink-btn { border: 1px solid var(--line); background: transparent; color: var(--ink); }
  .ink-btn:hover { background: var(--hover); }
  .wrap-foot { display: flex; align-items: center; gap: 0.8rem; }
  .wrap-foot .faint { flex: 1; }
  .wrap-foot > .btn:last-child { margin-left: auto; }
  .faint { color: var(--muted); }
</style>
