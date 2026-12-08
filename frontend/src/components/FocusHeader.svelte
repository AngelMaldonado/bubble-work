<script lang="ts">
  import ChevronLeftIcon from '@lucide/svelte/icons/chevron-left';
  import type { Snippet } from 'svelte';

  let { backLabel, backDescription, onback, title, children, actions }: {
    backLabel: string;
    backDescription: string;
    onback?: () => void;
    title?: string;
    children?: Snippet;
    actions?: Snippet;
  } = $props();
</script>

<header class="topbar page-top" class:wrap={!!actions}>
  <button type="button" class="back" onclick={onback} aria-label={backDescription}>
    <span class="back-text"><span aria-hidden="true">←</span> {backLabel}</span><ChevronLeftIcon class="back-chev" aria-hidden="true" />
  </button>
  {#if title}<h1 title={title}>{title}</h1>{/if}
  {@render children?.()}
  {#if actions}<div class="actions">{@render actions()}</div>{/if}
</header>

<style>
  .topbar {
    position: sticky;
    top: 0;
    z-index: 25;
    display: flex;
    align-items: center;
    gap: 0.7rem;
    padding: 0.55rem 1.25rem;
    font-size: 0.75rem;
    color: var(--faint);
    background: var(--header-bg);
    -webkit-backdrop-filter: var(--header-blur);
    backdrop-filter: var(--header-blur);
    border-bottom: 1px solid var(--line);
  }
  .back {
    flex: none;
    display: inline-flex;
    align-items: center;
    gap: 0.4rem;
    padding: 0.25rem 0.7rem;
    border-radius: 999px;
    border: 1px solid var(--line);
    background: var(--surface-solid);
    color: var(--muted);
    cursor: pointer;
    font-size: 0.75rem;
  }
  .back:hover { color: var(--text); background: var(--hover); }
  .back:focus-visible { outline: 2px solid var(--accent); outline-offset: 2px; }
  h1 {
    flex: 0 1 auto;
    min-width: 0;
    margin: 0;
    font-size: 1rem;
    font-weight: 700;
    letter-spacing: -0.01em;
    color: var(--text);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .wrap { flex-wrap: wrap; }
  .wrap h1 { flex: 1 1 9rem; }
  .actions { display: flex; align-items: center; flex-wrap: wrap; gap: 0.35rem; margin-left: auto; }
  @media (max-width: 720px) { .topbar { padding-inline: 0.75rem; gap: 0.5rem; } }
</style>
