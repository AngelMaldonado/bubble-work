<script lang="ts">
  // A round button beside a canvas's zoom pill that opens a popover under it:
  // the board's filters (Blobs, 3D) and the sequence's. The popover is
  // portalled to the page and placed from the button: inside the pane (its own
  // stacking context) it went under the legends and the floating orbs. Click
  // outside or Escape closes it.
  import { Portal } from '@skeletonlabs/skeleton-svelte';
  import type { Snippet } from 'svelte';
  import SlidersIcon from '@lucide/svelte/icons/sliders-horizontal';
  import { narrow } from '../lib/viewport.svelte';

  let { label, active = false, badge = '', dot = false, open = $bindable(false), children }: {
    /** what the button does, for the tooltip and screen readers */
    label: string;
    /** something is set: the button takes the accent */
    active?: boolean;
    /** a number in the corner (how many pass a filter) */
    badge?: string | number;
    /** a dot in the corner when there is no badge */
    dot?: boolean;
    open?: boolean;
    /** the popover's content; it gets a way to close it */
    children: Snippet<[() => void]>;
  } = $props();

  let btn = $state<HTMLButtonElement>();
  let pop = $state<HTMLElement>();
  let at = $state({ top: 0, left: 0 });
  // On a phone the button stays in the view's header, and the popover is a
  // sheet under it, the screen's width with a margin.
  const sheet = $derived(narrow.on);
  /** Under the button, kept inside the window. */
  function place() {
    if (!btn) return;
    const r = btn.getBoundingClientRect();
    if (sheet) { at = { top: r.bottom + 8, left: 0 }; return; }
    const w = pop?.offsetWidth ?? 0;
    at = { top: r.bottom + 8, left: Math.max(8, Math.min(r.left, innerWidth - w - 8)) };
  }
  $effect(() => {
    if (!open) return;
    place();
    const f = requestAnimationFrame(place); // again once it has its width
    const esc = (e: KeyboardEvent) => { if (e.key === 'Escape') open = false; };
    addEventListener('resize', place);
    addEventListener('scroll', place, true);
    addEventListener('keydown', esc);
    return () => {
      cancelAnimationFrame(f);
      removeEventListener('resize', place);
      removeEventListener('scroll', place, true);
      removeEventListener('keydown', esc);
    };
  });
  function outside(node: HTMLElement) {
    const down = (e: PointerEvent) => {
      const t = e.target as Node;
      if (open && !node.contains(t) && !pop?.contains(t) && !btn?.contains(t)) open = false;
    };
    addEventListener('pointerdown', down, true);
    return () => removeEventListener('pointerdown', down, true);
  }
  const close = () => (open = false);
</script>

{#snippet trigger()}
  <button type="button" bind:this={btn} class="orb" class:on={open || active} aria-expanded={open} aria-haspopup="dialog"
    aria-label={label} title={label} onclick={() => (open = !open)}>
    <SlidersIcon size={18} />
    {#if badge !== '' && badge !== undefined}<span class="badge">{badge}</span>{:else if dot}<span class="dot" aria-hidden="true"></span>{/if}
  </button>
{/snippet}

<div class="pb" {@attach outside}>
  {@render trigger()}
  {#if open}
    <Portal>
      {#if sheet}
        <div class="pop-button-pop sheet" bind:this={pop} style:top="{at.top}px">{@render children(close)}</div>
      {:else}
        <div class="pop-button-pop" bind:this={pop} style="top: {at.top}px; left: {at.left}px">{@render children(close)}</div>
      {/if}
    </Portal>
  {/if}
</div>

<style>
  .pb { position: relative; }
  .orb {
    position: relative; display: grid; place-content: center; width: 42px; height: 42px; border-radius: 999px;
    border: 1px solid var(--line); background: var(--surface-solid); color: var(--muted); cursor: pointer;
    box-shadow: 0 4px 16px rgb(0 0 0 / 0.16); transition: color 0.12s ease, border-color 0.12s ease, transform 0.12s ease;
  }
  .orb:hover { color: var(--text); transform: translateY(-1px); }
  .orb.on { color: var(--accent); border-color: color-mix(in oklab, var(--accent) 55%, var(--line)); }
  .orb:focus-visible { outline: 2px solid var(--accent); outline-offset: 2px; }
  .badge {
    position: absolute; top: -0.3rem; right: -0.35rem; min-width: 1.15rem; height: 1.15rem; padding: 0 0.3rem;
    display: grid; place-content: center; border-radius: 999px; background: var(--accent);
    color: var(--color-primary-contrast-500, white); font-size: 0.66rem; font-weight: 800;
  }
  .dot { position: absolute; top: 0.15rem; right: 0.15rem; width: 0.5rem; height: 0.5rem; border-radius: 999px; background: var(--accent); }
  /* Global: it lives in the page, not in this component's markup. */
  :global(.pop-button-pop) { position: fixed; z-index: var(--z-float); }
  /* Under the header, the screen's width with a margin; what is inside keeps
     its own box and scrolls if taller than the room. */
  :global(.pop-button-pop.sheet) {
    left: 0.5rem; right: 0.5rem; display: flex; justify-content: center;
    max-height: calc(100dvh - 12rem); overflow-y: auto;
  }
  :global(.pop-button-pop.sheet > *) { width: 100%; max-width: 30rem; }
</style>
