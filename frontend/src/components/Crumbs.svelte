<script lang="ts">
  // Where you are, above a modal's title.
  //
  // Above and not IN the title because two of the sheets —the bubble's and the
  // note's— have a live-edited `<input>` as their title, and a breadcrumb is
  // not edited.
  //
  // Only the levels that exist: a bubble is `Project > Module`, a task
  // `Project > Module > Task`, and a department dialog has none and draws
  // nothing. A dash in the slot of a missing level is a position the eye learns
  // to look at to always find the same thing.
  //
  // It is text, not navigation: a breadcrumb that navigates from inside a modal
  // would have to decide whether it closes it, and that is another decision.
  import { t } from '../lib/i18n';
  let { parts = [] }: { parts?: (string | null | undefined)[] } = $props();

  const shown = $derived(parts.filter((p): p is string => !!p && !!p.trim()));
</script>

{#if shown.length}
  <p class="crumbs" aria-label={t('where you are')}>
    {#each shown as part, i}
      {#if i > 0}<span class="sep" aria-hidden="true">›</span>{/if}<span class="part">{part}</span>
    {/each}
  </p>
{/if}

<style>
  .crumbs {
    display: flex;
    align-items: baseline;
    gap: 0.3rem;
    min-width: 0;
    margin-bottom: 0.15rem;
    font-size: 0.72rem;
    line-height: 1.2;
    color: var(--faint);
  }

  /* The last level is the one that says where you are; the ones above are context. */
  .part {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .part:last-child {
    flex-shrink: 0;
    max-width: 60%;
    color: var(--muted);
  }

  .sep {
    flex-shrink: 0;
    opacity: 0.6;
  }
</style>
