<script lang="ts">
  // An explanation one press away: an "i" (or a face of the caller's) that
  // opens a small card. A popover and not a tooltip: a tooltip never opens
  // under a finger, and this has to read on a phone too.
  import type { Snippet } from 'svelte';
  import { Popover, Portal } from '@skeletonlabs/skeleton-svelte';
  import InfoIcon from '@lucide/svelte/icons/info';

  let {
    label,
    children,
    face,
    placement = 'bottom-start',
    portal = true,
  }: {
    /** what the button says to a screen reader */
    label: string;
    children: Snippet;
    /** what to press, instead of the "i" */
    face?: Snippet;
    placement?: 'bottom-start' | 'bottom' | 'bottom-end' | 'top-start' | 'top' | 'top-end';
    /** inside a modal the card belongs to its layer, not to the body: a press
     *  on it would be a press outside the modal, and close it */
    portal?: boolean;
  } = $props();
</script>

{#snippet card()}
  <Popover.Positioner>
    <Popover.Content class="info-tip-card">{@render children()}</Popover.Content>
  </Popover.Positioner>
{/snippet}

<Popover positioning={{ placement }}>
  <Popover.Trigger>
    {#snippet element(attributes: Record<string, unknown>)}
      <button {...attributes} type="button" class="info-tip" class:bare={!!face} aria-label={label} title={label}>
        {#if face}{@render face()}{:else}<InfoIcon class="size-4" />{/if}
      </button>
    {/snippet}
  </Popover.Trigger>
  {#if portal}<Portal>{@render card()}</Portal>{:else}{@render card()}{/if}
</Popover>

<style>
  .info-tip {
    flex: none; display: inline-grid; place-items: center; width: 1.7rem; height: 1.7rem;
    border: 1px solid var(--line); border-radius: 999px; background: var(--surface); color: var(--muted); cursor: pointer;
  }
  .info-tip:hover, .info-tip[aria-expanded='true'] { color: var(--text); background: var(--hover); }
  .info-tip.bare { width: auto; height: auto; border: 0; background: none; padding: 0; }
  :global(.info-tip-card) {
    z-index: var(--z-float); max-width: min(22rem, calc(100vw - 2rem)); padding: 0.7rem 0.85rem;
    border: 1px solid var(--line); border-radius: 12px; background: var(--surface-solid); color: var(--text);
    box-shadow: 0 12px 32px rgb(0 0 0 / 0.3); font-size: 0.85rem; line-height: 1.45;
  }
  :global(.info-tip-card p) { margin: 0; }
  :global(.info-tip-card p + p) { margin-top: 0.45rem; }
</style>
