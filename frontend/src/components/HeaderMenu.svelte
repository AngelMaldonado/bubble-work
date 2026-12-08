<script lang="ts">
  // A top bar's options behind one button, for a phone: the chips, pickers and
  // verbs a desktop bar shows in a row. The panel is portalled to the body: a
  // bar with backdrop-filter is the containing block of anything fixed inside
  // it, so a panel left there would be clipped to the bar.
  import type { Snippet, Component } from 'svelte';
  import { Portal } from '@skeletonlabs/skeleton-svelte';
  import MenuIcon from '@lucide/svelte/icons/menu';

  let { label, icon = MenuIcon, children }: {
    label: string;
    icon?: Component<{ class?: string }>;
    children: Snippet<[() => void]>;
  } = $props();

  let open = $state(false);
  let button = $state<HTMLButtonElement>();
  let panel = $state<HTMLElement>();
  let top = $state(0);
  const close = () => (open = false);
  // A rotation or a resized window closes it; the keyboard coming up (only
  // the height changes) does not, or a field inside it could not be typed in.
  let width = typeof window === 'undefined' ? 0 : window.innerWidth;
  function resized() {
    if (window.innerWidth !== width) close();
    width = window.innerWidth;
  }

  function toggle() {
    // Below the whole bar, not just the button, with room to breathe.
    if (!open && button) top = (button.closest('.topbar, header') ?? button).getBoundingClientRect().bottom + 12;
    open = !open;
  }
  // Outside the button and the panel closes it, except a picker the panel
  // opened (portalled itself: a date picker, a select's list).
  function outside(e: PointerEvent) {
    if (!open) return;
    const el = e.target as Element;
    if (button?.contains(el) || panel?.contains(el)) return;
    if (el.closest?.('[data-part="positioner"], [data-part="content"]')) return;
    open = false;
  }
</script>

<svelte:window onpointerdown={outside} onkeydown={(e) => e.key === 'Escape' && close()} onresize={resized} />

<button bind:this={button} type="button" class="hm-btn" class:on={open} aria-label={label} title={label}
  aria-expanded={open} aria-haspopup="dialog" onclick={toggle}>
  {#if icon}{@const I = icon}<I class="size-5" />{/if}
</button>
{#if open}
  <Portal>
    <div bind:this={panel} class="hm-panel" role="dialog" aria-label={label} style:top="{top}px">
      {@render children(close)}
    </div>
  </Portal>
{/if}

<style>
  .hm-btn {
    flex: none;
    display: grid;
    place-items: center;
    width: 2.4rem;
    height: 2.4rem;
    border-radius: 999px;
    border: 1px solid var(--line);
    background: var(--surface);
    color: var(--muted);
    cursor: pointer;
  }
  .hm-btn:hover, .hm-btn.on { color: var(--text); background: var(--hover); }
  .hm-panel {
    position: fixed;
    left: 0.5rem;
    right: 0.5rem;
    z-index: var(--z-float);
    max-height: calc(100dvh - 8rem);
    overflow-y: auto;
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.5rem;
    padding: 0.8rem;
    border: 1px solid var(--line);
    border-radius: 16px;
    background: var(--surface-solid);
    box-shadow: 0 18px 48px rgb(0 0 0 / 0.35);
    font-size: 0.85rem;
    animation: hm-in 0.14s ease-out;
  }
  @keyframes hm-in { from { opacity: 0; transform: translateY(-6px); } }
  @media (prefers-reduced-motion: reduce) { .hm-panel { animation: none; } }
</style>
