<script lang="ts">
  // Text with emojis inside —«🧭 Sequence», «🔥 Hot»— drawn with the 3D icons
  // where there is one for that emoji, and as text where not. For labels that
  // arrive assembled as a string and would be worse to split by hand.
  import { iconFor } from '../lib/icons';
  import Icon from './Icon.svelte';

  let { text = '', size = '1.25em', tint = false }: { text?: string; size?: string; tint?: boolean } = $props();

  const parts = $derived(
    text.split(/(\p{Extended_Pictographic}\uFE0F?)/u).filter((p) => p !== ''),
  );
</script>

{#each parts as p, i (i)}{#if iconFor(p)}<Icon of={p} {size} {tint} />{:else}{p}{/if}{/each}
