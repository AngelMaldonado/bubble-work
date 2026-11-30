<script lang="ts">
  // A quote from a document, readable: with its line breaks, clipped to a few
  // lines and with "see all" when it is long. A quote is read to know WHAT the
  // comment is about; the comment is what matters.
  import { t } from '../lib/i18n';
  let { text = '', lines = 3, expandable = true }: { text?: string; lines?: number; /** without "see all" (inside a button) */ expandable?: boolean } = $props();
  let open = $state(false);
  // A quoted diagram arrives as its code block: say what it is, and the source
  // is only seen when opened.
  const diagram = $derived.by(() => {
    const m = /^```(mermaid|excalidraw)\n([\s\S]*?)\n?```$/.exec(text.trim());
    if (!m) return null;
    const first = m[2].trim().split('\n')[0]?.trim() ?? '';
    return { kind: m[1], type: m[1] === 'mermaid' ? first.split(/\s/)[0] : t('drawing'), source: m[2].trim() };
  });
  let box = $state<HTMLElement>();
  let long = $state(false);
  $effect(() => {
    void text;
    void lines;
    if (!box || open) return;
    long = box.scrollHeight > box.clientHeight + 1;
  });
</script>

<div class="quote">
  {#if diagram}
    <p class="dg"><span aria-hidden="true">◇</span> {t('Diagram · {type}', { type: diagram.type })}</p>
    {#if open}<pre class="src">{diagram.source}</pre>{/if}
    {#if expandable}
      <button type="button" class="more" onclick={(e) => { e.stopPropagation(); open = !open; }}>{open ? t('hide the source') : t('see the source')}</button>
    {/if}
  {:else}
    <p bind:this={box} class="qt" class:open style:--lines={lines}>{text}</p>
  {/if}
  {#if !diagram && expandable && (long || open)}
    <button type="button" class="more" onclick={(e) => { e.stopPropagation(); open = !open; }}>{open ? t('see less') : t('see all')}</button>
  {/if}
</div>

<style>
  .quote {
    border-left: 3px solid var(--color-warning-500);
    padding: 0.05rem 0 0.05rem 0.6rem;
    min-width: 0;
  }
  .qt {
    margin: 0;
    font-size: 0.82rem;
    line-height: 1.45;
    color: var(--muted);
    font-style: italic;
    white-space: pre-line;
    overflow-wrap: anywhere;
    display: -webkit-box;
    -webkit-line-clamp: var(--lines);
    line-clamp: var(--lines);
    -webkit-box-orient: vertical;
    overflow: hidden;
  }
  .qt.open { display: block; -webkit-line-clamp: unset; line-clamp: unset; overflow: visible; }
  .dg { margin: 0; font-size: 0.82rem; font-weight: 600; color: var(--muted); }
  .src {
    margin: 0.3rem 0 0;
    padding: 0.45rem 0.55rem;
    max-height: 14rem;
    overflow: auto;
    border-radius: 8px;
    background: var(--hover);
    font-size: 0.74rem;
    line-height: 1.4;
    white-space: pre;
  }
  .more {
    margin-top: 0.15rem;
    padding: 0;
    font-size: 0.72rem;
    font-weight: 600;
    color: var(--color-primary-500);
    background: none;
    border: 0;
    cursor: pointer;
  }
  .more:hover { text-decoration: underline; }
</style>
