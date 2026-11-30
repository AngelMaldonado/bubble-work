<script lang="ts">
  // A Markdown string, rendered by the server (the same renderer as every
  // document) and shown as prose. For text that is not a document: what the
  // Watcher wrote.
  import Prose from './Prose.svelte';
  import { api } from '../lib/api';

  let { markdown, compact = false }: { markdown: string; compact?: boolean } = $props();

  let html = $state('');
  $effect(() => {
    const md = markdown;
    let alive = true;
    api.renderMarkdown(md).then((h) => alive && (html = h)).catch(() => alive && (html = ''));
    return () => { alive = false; };
  });
</script>

{#if html}<Prose {compact} {html} />{:else}<p class="raw">{markdown}</p>{/if}

<style>
  .raw { margin: 0; white-space: pre-wrap; }
</style>
