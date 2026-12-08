<script lang="ts">
  // Frame shared by every file tree: the tree does not know how wide it is, and
  // the edge remembers the width per screen and per person.
  import type { Snippet } from 'svelte';
  import { api } from '../lib/api';
  import { t } from '../lib/i18n';
  // `drawer`: on a phone, where the column does not fit beside the page, it
  // opens over it from the left instead (the screen's bar has the button).
  let { name, initial = 320, collapsed = false, drawer = false, onclose, children }: {
    name: string; initial?: number; collapsed?: boolean; drawer?: boolean; onclose?: () => void; children: Snippet;
  } = $props();
  const min = 220;
  const storageKey = () => `bubble.tree.width.${api.me?.id ?? 'local'}.${name}`;
  function remembered() {
    try {
      const n = Number(localStorage.getItem(storageKey()));
      return Number.isFinite(n) && n >= min ? n : initial;
    } catch { return initial; }
  }
  let width = $state(remembered());
  let panel = $state<HTMLElement>();
  let dragging = $state(false);
  let startX = 0;
  let startWidth = 0;
  const max = () => Math.max(min, Math.min(720, innerWidth * 0.55));
  function update(n: number) { width = Math.round(Math.max(min, Math.min(max(), n))); }
  function save() {
    try { localStorage.setItem(storageKey(), String(width)); } catch { /* it is just not remembered */ }
  }
  function down(e: PointerEvent) {
    if (e.button !== 0) return;
    e.preventDefault();
    startX = e.clientX;
    startWidth = panel!.getBoundingClientRect().width;
    dragging = true;
    (e.currentTarget as HTMLElement).setPointerCapture(e.pointerId);
  }
  function finish() { dragging = false; save(); }

  // Where the column ends, for what floats over the page beside it (the HUD
  // row and the AI dock on a tablet: app.css, DocEditor). Published on the
  // screen holding the tree, so it reaches only that screen's floats; 0 while
  // the column is hidden or is a drawer over the page.
  $effect(() => {
    const el = panel, host = panel?.parentElement;
    if (!el || !host) return;
    const put = () => {
      const r = el.getBoundingClientRect();
      const beside = !drawer && r.width > 0;
      host.style.setProperty('--tree-edge', `${beside ? Math.round(r.right) : 0}px`);
    };
    put();
    const watch = new ResizeObserver(put);
    watch.observe(el);
    return () => { watch.disconnect(); host.style.removeProperty('--tree-edge'); };
  });
  function keys(e: KeyboardEvent) {
    if (e.key === 'ArrowLeft' || e.key === 'ArrowRight') {
      e.preventDefault(); update(width + (e.key === 'ArrowLeft' ? -20 : 20)); save();
    } else if (e.key === 'Home') { e.preventDefault(); update(initial); save(); }
  }
</script>

<svelte:window onkeydown={(e) => drawer && e.key === 'Escape' && onclose?.()} />
{#if drawer}<button type="button" class="tree-scrim" aria-label={t('Close')} onclick={() => onclose?.()}></button>{/if}
<div class="tree-panel" class:collapsed class:dragging class:drawer bind:this={panel}
  style:--tree-width="{width}px">
  {@render children()}
  {#if !collapsed}
    <!-- Keyboard-adjustable separator, per ARIA's Window Splitter pattern. -->
    <!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_noninteractive_element_interactions -->
    <div class="edge" data-cursor={dragging ? 'grabbing' : 'resize'} role="separator" tabindex="0" aria-label={t('Tree width')}
      aria-orientation="vertical" aria-valuemin={min} aria-valuemax={720} aria-valuenow={width}
      onpointerdown={down}
      onpointermove={(e) => dragging && update(startWidth + e.clientX - startX)}
      onpointerup={finish} onpointercancel={finish} onlostpointercapture={() => (dragging = false)}
      onkeydown={keys} ondblclick={() => { update(initial); save(); }}></div>
  {/if}
</div>

<style>
  .tree-panel { position: relative; flex: none; min-width: 0; width: min(var(--tree-width), 55vw); height: 100%; display: flex; }
  .tree-panel.collapsed { width: auto; }
  .tree-panel:not(.collapsed) :global([data-scope='navigation'][data-part='root']) { width: 100%; max-width: none; }
  .edge { position: absolute; top: 0; right: -4px; bottom: 0; width: 8px; z-index: 2; cursor: col-resize; touch-action: none; }
  .edge::after { content: ''; position: absolute; left: 3px; top: 0; bottom: 0; width: 2px; background: transparent; transition: background 0.15s; }
  .edge:hover::after, .edge:focus-visible::after, .dragging .edge::after { background: var(--accent); }
  .edge:focus-visible { outline: 1px solid var(--accent); }
  .dragging { user-select: none; }
  @media (max-width: 760px) {
    .tree-panel { display: none; }
    .tree-panel.drawer {
      display: flex;
      position: fixed;
      inset: 0 auto 0 0;
      /* Over the view, under any modal: a rename or a delete asked from it
         dims it with the rest. */
      z-index: calc(var(--z-view) + 2);
      width: min(85vw, 20rem);
      height: auto;
      padding: var(--safe-t) 0 var(--safe-b);
      background: var(--surface-solid);
      box-shadow: 0 0 40px rgb(0 0 0 / 0.35);
      animation: tree-in 0.18s ease-out;
    }
    .drawer .edge { display: none; }
    .tree-scrim { position: fixed; inset: 0; z-index: calc(var(--z-view) + 1); border: 0; background: rgb(0 0 0 / 0.45); }
  }
  @keyframes tree-in { from { transform: translateX(-100%); } }
  @media (prefers-reduced-motion: reduce) { .tree-panel.drawer { animation: none; } }
</style>
