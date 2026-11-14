<script lang="ts">
  // The logo of an agent's client (Claude Code, Codex, Cursor…), or its
  // initial if the brand has no logo in simple-icons. It is the CLIENT, not the
  // model: MCP does not say which model is behind it. The same in Users, in
  // Agent and in the per-harness commands, so a brand looks the same in all.
  //
  // `tip` is what the tooltip says; without it, the brand's name.
  import { Portal, Tooltip } from '@skeletonlabs/skeleton-svelte';
  import type { ClientBrand } from '../lib/agentClients';

  let { brand, tip = '', size = 26 }: { brand: ClientBrand; tip?: string; size?: number } = $props();
  const say = $derived(tip || brand.name);
</script>

<Tooltip openDelay={120} closeDelay={60} positioning={{ placement: 'top' }}>
  <Tooltip.Trigger>
    {#snippet element(attributes: Record<string, unknown>)}
      <span class="client" style="--s: {size}px" role="img" aria-label={say} {...attributes}>
        {#if brand.slug}
          <!-- A mask, like Inventory: black marks take the text colour and
               show in the dark theme. -->
          <span class="logo" style="--mask: url(/logos/{brand.slug}.svg); --brand: {brand.hex ? '#' + brand.hex : 'var(--text)'}"></span>
        {:else}
          <span class="mono">{brand.mono}</span>
        {/if}
      </span>
    {/snippet}
  </Tooltip.Trigger>
  <Portal>
    <Tooltip.Positioner>
      <Tooltip.Content>{say}</Tooltip.Content>
    </Tooltip.Positioner>
  </Portal>
</Tooltip>

<style>
  .client {
    display: inline-grid; flex: none; place-content: center;
    width: var(--s); height: var(--s); border-radius: calc(var(--s) * 0.27);
    background: var(--hover);
  }
  .logo {
    width: calc(var(--s) * 0.62); height: calc(var(--s) * 0.62);
    background: var(--brand);
    -webkit-mask: var(--mask) center / contain no-repeat;
    mask: var(--mask) center / contain no-repeat;
  }
  .mono { color: var(--muted); font-size: calc(var(--s) * 0.27); font-weight: 800; letter-spacing: -0.02em; }
</style>
