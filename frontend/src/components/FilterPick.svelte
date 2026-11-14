<script lang="ts">
  import Glyphs from './Glyphs.svelte';
  import { untrack } from 'svelte';
  // A board filter: Skeleton's Combobox, not a native `<select>`.
  //
  // A `<select>`'s menu is drawn by the OS, where no stylesheet reaches: on a
  // board in the dark theme a white system list appeared. And with twenty
  // projects or twenty people, typing to find one is exactly the gesture
  // needed, and a `<select>` does not have it.
  //
  // One component and not four copies: four filters with the same behaviour
  // written four times are four places to fix the same thing, and the one left
  // behind will be the one nobody looks at.
  import { Combobox, Portal, useListCollection } from '@skeletonlabs/skeleton-svelte';
  import { t } from '../lib/i18n';

  type Item = { label: string; value: string };

  let {
    items = [],
    value = $bindable(''),
    /** What reads when nothing is chosen. It is a real option —the first in
     *  the list— and not just grey text: removing the filter has to be as easy
     *  as setting it. */
    any = t('any'),
    label = '',
    portal = true,
    onchange,
    allowEmpty = true,
    menuMaxHeight = 'min(20rem, calc(100dvh - 6rem))',
  }: {
    items?: Item[];
    value?: string;
    any?: string;
    label?: string;
    /** Inside a modal, the menu belongs to its layer, not to the body. */
    portal?: boolean;
    onchange?: (value: string) => void;
    allowEmpty?: boolean;
    menuMaxHeight?: string;
  } = $props();

  const all = $derived<Item[]>(allowEmpty ? [{ label: any, value: '' }, ...items] : items);

  // What the list shows NOW: everything, or what matches what was typed.
  // The combobox resolves its initial label from the initial collection.
  // An empty first collection leaves a preselected value showing the placeholder.
  let shown = $state<Item[]>(untrack(() => all));
  $effect(() => {
    shown = all;
  });

  const collection = $derived(
    useListCollection({
      items: shown,
      itemToString: (i: Item) => i.label,
      itemToValue: (i: Item) => i.value,
    }),
  );
</script>

{#snippet menu()}
  <Combobox.Positioner>
    <Combobox.Content style={`max-height: ${menuMaxHeight}; overflow-y: auto;`}>
      {#each shown as item (item.value)}
        <Combobox.Item {item}>
          <Combobox.ItemText><Glyphs text={item.label} /></Combobox.ItemText>
          <Combobox.ItemIndicator />
        </Combobox.Item>
      {/each}
    </Combobox.Content>
  </Combobox.Positioner>
{/snippet}

<Combobox
  openOnClick
  positioning={{ sameWidth: false }}
  {collection}
  value={value ? [value] : ['']}
  onValueChange={(e: { value: string[] }) => {
    value = e.value[0] ?? '';
    onchange?.(value);
  }}
  onOpenChange={() => (shown = all)}
  onInputValueChange={(e: { inputValue: string }) => {
    const q = e.inputValue.toLowerCase();
    const hit = all.filter((i) => i.label.toLowerCase().includes(q));
    // No matches shows everything, not an empty list: a blank menu looks
    // broken, when what happens is that what was typed is not there.
    shown = hit.length ? hit : all;
  }}
  placeholder={any}>
  {#if label}<Combobox.Label class="sr-only">{label}</Combobox.Label>{/if}
  <Combobox.Control>
    <Combobox.Input
      aria-label={label}
      autocomplete="off" data-1p-ignore data-lpignore="true" data-bwignore data-form-type="other" />
    <Combobox.Trigger />
  </Combobox.Control>
  {#if portal}<Portal>{@render menu()}</Portal>{:else}{@render menu()}{/if}
</Combobox>
