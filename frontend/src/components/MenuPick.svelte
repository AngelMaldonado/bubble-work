<script lang="ts">
  // One choice out of a few, as TeamPick draws it: a pill that says the
  // current one and a themed menu that marks it. Not a native `<select>` (the
  // system draws its list, the theme does not reach it) and not a combobox (on
  // a phone, typing into it brings up the keyboard for a list of five).
  import { Menu, Portal } from '@skeletonlabs/skeleton-svelte';
  import ChevronsUpDownIcon from '@lucide/svelte/icons/chevrons-up-down';
  import CheckIcon from '@lucide/svelte/icons/check';
  import Icon from './Icon.svelte';

  type Item = { value: string; label: string; icon?: string };
  let {
    items,
    value,
    onchange,
    label,
    prefix = '',
    wide = false,
  }: {
    items: Item[];
    value: string;
    onchange: (value: string) => void;
    /** what the button says to a screen reader */
    label: string;
    /** a word before the current choice ("Sort: Cycle") */
    prefix?: string;
    /** the pill takes the row's width */
    wide?: boolean;
  } = $props();

  const now = $derived(items.find((i) => i.value === value) ?? items[0]);
</script>

<Menu positioning={{ placement: 'bottom-start', sameWidth: wide }} onSelect={(e: { value: string }) => onchange(e.value)}>
  <Menu.Trigger>
    {#snippet element(attributes: Record<string, unknown>)}
      <button {...attributes} type="button" class="menu-pick" class:wide aria-label={`${label}: ${now?.label ?? ''}`}>
        {#if now?.icon}<Icon of={now.icon} size="20px" tint />{/if}
        {#if prefix}<span class="prefix">{prefix}</span>{/if}
        <span class="name">{now?.label ?? ''}</span>
        <ChevronsUpDownIcon class="size-4 chev" />
      </button>
    {/snippet}
  </Menu.Trigger>
  <Portal>
    <Menu.Positioner>
      <Menu.Content class="team-pick-menu">
        {#each items as it (it.value)}
          <Menu.Item value={it.value}>
            {#if it.icon}<span class="face"><Icon of={it.icon} tint /></span>{/if}
            <Menu.ItemText>{it.label}</Menu.ItemText>
            {#if it.value === now?.value}<CheckIcon class="size-4 check" aria-label="✓" />{/if}
          </Menu.Item>
        {/each}
      </Menu.Content>
    </Menu.Positioner>
  </Portal>
</Menu>

<style>
  .menu-pick {
    display: inline-flex; align-items: center; gap: 0.45rem; max-width: 100%; min-height: 2.4rem;
    padding: 0.25rem 0.7rem; border-radius: 999px;
    border: 1px solid var(--line); background: var(--surface-solid); color: var(--text);
    font-size: 0.9rem; font-weight: 700;
  }
  .menu-pick.wide { display: flex; width: 100%; }
  .menu-pick:hover { background: var(--hover); }
  .menu-pick:focus-visible { outline: 2px solid var(--accent); outline-offset: 2px; }
  .prefix { color: var(--muted); font-weight: 500; }
  .name { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .menu-pick :global(.chev) { flex: none; margin-left: auto; color: var(--muted); }
</style>
