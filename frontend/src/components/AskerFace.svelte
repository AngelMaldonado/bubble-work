<script lang="ts">
  // A person's face on a grill: who asked, or whom it was asked to. Their
  // picture, or their initial over their colour (as in Presence).
  import { avatarUrl, type ArtifactPerson } from '../lib/api';
  import { hueOf } from '../lib/people';

  let { person, size = 24 }: { person: ArtifactPerson; size?: number } = $props();

  const src = $derived(avatarUrl({ id: person.id, avatar: person.avatar }, '64x64') || person.avatar_url || '');
  const initial = $derived((person.name.trim()[0] ?? '?').toUpperCase());
</script>

<span class="face" style="--hue: {hueOf(person.id)}; --size: {size}px" aria-hidden="true">
  {#if src}<img {src} alt="" />{:else}{initial}{/if}
</span>

<style>
  .face { display: inline-grid; flex: none; place-content: center; overflow: hidden;
    width: var(--size); height: var(--size); border-radius: 999px; border: 2px solid var(--surface-solid);
    background: oklch(0.72 0.13 var(--hue)); color: oklch(0.22 0.05 var(--hue));
    font-size: calc(var(--size) * 0.42); font-weight: 700; line-height: 1; }
  .face img { width: 100%; height: 100%; object-fit: cover; }
</style>
