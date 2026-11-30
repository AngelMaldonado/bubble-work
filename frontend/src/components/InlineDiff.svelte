<script lang="ts">
  /**
   * A text and its proposed edit, in place, the way the view around it
   * shows text:
   *
   * - `rendered`: the proposal rendered whole, with its formatting, and the
   *   removed words struck through and the added ones marked inside it
   *   (lib/textDiff markedMarkdown → render → markedHtml);
   * - `source`: the Markdown itself, as the editor shows it, with the same
   *   marks on the raw text.
   */
  import Prose from './Prose.svelte';
  import { diffBlocks, markedHtml, markedMarkdown } from '../lib/textDiff';

  let { before, after, mode = 'rendered', render }: {
    before: string;
    after: string;
    mode?: 'rendered' | 'source';
    /** markdown → html; without it the rendered view falls back to source */
    render?: (md: string) => string | Promise<string>;
  } = $props();

  const blocks = $derived(diffBlocks(before, after));

  // The rendered proposal, once per proposal; until it arrives, the source.
  let html = $state('');
  let renderedFor = '';
  $effect(() => {
    if (mode !== 'rendered' || !render) return;
    const md = markedMarkdown(before, after);
    if (md === renderedFor) return;
    renderedFor = md;
    html = '';
    Promise.resolve(render(md))
      .then((out) => { if (renderedFor === md) html = markedHtml(out); })
      .catch(() => {});
  });
  const showRendered = $derived(mode === 'rendered' && !!render && !!html);
</script>

{#if showRendered}
  <div class="inline-diff rendered"><Prose {html} /></div>
{:else}
  <pre class="inline-diff source">{#each blocks as b, i (i)}{#if b.kind === 'same'}{b.text}{:else}{#each b.pieces as p, k (k)}<span class="piece-{p.kind}">{p.text}</span>{/each}{/if}{/each}</pre>
{/if}

<style>
  .source {
    margin: 0; padding: 0.2rem 0; white-space: pre-wrap; overflow-wrap: anywhere;
    font-family: ui-monospace, SFMono-Regular, Menlo, monospace; font-size: 0.9rem; line-height: 1.6; color: var(--text);
  }
  /* `piece-…`, not `del`/`ins`: Skeleton has utilities by those names (a red
     or green block with a sign before it), which a bare class switches on. */
  .source .piece-del { color: var(--muted); text-decoration: line-through; }
  .source .piece-ins { color: var(--accent); background: color-mix(in oklab, var(--accent) 14%, transparent); border-radius: 3px; }
  .rendered :global(del.ai-del) { color: var(--muted); text-decoration: line-through; text-decoration-color: color-mix(in oklab, var(--muted) 70%, transparent); }
  /* A code block or table that changed, whole: the old one dimmed with a grey
     rule, the new one with the accent's. */
  .rendered :global(.ai-block) { margin: 0.8rem 0; padding: 0.1rem 0 0.1rem 0.9rem; border-left: 3px solid; border-radius: 4px; }
  .rendered :global(.ai-block-del) { border-color: var(--muted); opacity: 0.5; }
  .rendered :global(.ai-block-ins) { border-color: var(--accent); background: color-mix(in oklab, var(--accent) 7%, transparent); }
  .rendered :global(ins.ai-ins) { color: var(--accent); text-decoration: none; background: color-mix(in oklab, var(--accent) 14%, transparent); border-radius: 3px; }
</style>
