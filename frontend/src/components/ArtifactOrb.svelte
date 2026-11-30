<script lang="ts">
  import Icon from './Icon.svelte';
  import type { BrainFeed, BrainTab } from '../lib/brain';
  import { t } from '../lib/i18n';

  let { counts, agentLive, waiting, onopen }: {
    counts: BrainFeed['counts'];
    agentLive: boolean;
    waiting: boolean;
    onopen: (tab: BrainTab) => void;
  } = $props();

  const preview = $props.id();
  let hovered = $state(false);
  let focused = $state(false);
  const open = $derived(hovered || focused);
  const total = $derived(counts.grills + counts.artifacts + counts.notes);
  const has = $derived(total + counts.thoughts + counts.reports > 0);
  const sections = $derived([
    { tab: 'grills' as const, label: t('Grills'), icon: 'question' },
    { tab: 'artifacts' as const, label: t('Temporary artifacts'), icon: 'document' },
    { tab: 'notes' as const, label: t('Notes'), icon: 'pin' },
  ]);

  function show(tab: BrainTab) {
    hovered = focused = false;
    onopen(tab);
  }
</script>

<div class="brain-orb" class:open role="group" aria-label={t('Brain')}
  onmouseenter={() => (hovered = true)} onmouseleave={() => (hovered = false)}
  onfocusin={() => (focused = true)}
  onfocusout={(e) => { if (!e.currentTarget.contains(e.relatedTarget as Node)) focused = false; }}>
  <button type="button" class="box" class:has class:live={agentLive} aria-expanded={open}
    aria-controls={preview} onclick={() => show('recent')}
    aria-label={t('Open your Brain') + (agentLive ? t(' · agent connected') : '')}>
    <img class="still" src="/brain/clay.png" alt="" />
    <img class="lit" src="/brain/tint.png" alt="" />
    {#if waiting}<span class="waiting" aria-hidden="true"></span>{/if}
  </button>
  <div class="fan" id={preview} inert={!open}>
    <div class="counts">
      {#each sections as section (section.tab)}
        <button type="button" class="row" onclick={() => show(section.tab)}>
          <Icon of={section.icon} tint />
          <span>{section.label}</span>
          <b>{counts[section.tab]}</b>
        </button>
      {/each}
    </div>
  </div>
</div>

<style>
  .brain-orb { position: relative; }
  /* Padding bridges the cursor's path from the Brain up to its counts. */
  .fan { position: absolute; bottom: 100%; inset-inline-start: 0; padding-bottom: 0.5rem;
    visibility: hidden; opacity: 0; transform: translateY(6px); pointer-events: none;
    transition: opacity 0.16s ease, transform 0.16s ease; }
  .brain-orb.open .fan { visibility: visible; opacity: 1; transform: none; pointer-events: auto; }
  .counts { display: grid; min-width: max-content; gap: 0.15rem; padding: 0.35rem;
    border: 1px solid var(--line); border-radius: 14px; background: var(--surface-solid);
    box-shadow: 0 6px 20px rgb(0 0 0 / 0.2); }
  .row { display: grid; align-items: center; grid-template-columns: auto 1fr auto; gap: 0.5rem;
    padding: 0.3rem 0.5rem; border: 0; border-radius: 8px; background: none;
    color: inherit; text-align: start; font-size: 0.85rem; white-space: nowrap; }
  .row:hover, .row:focus-visible { background: var(--hover); }
  .row b { min-width: 1.25rem; text-align: end; font-variant-numeric: tabular-nums; }

  .box { position: relative; display: grid; grid-template-areas: 'art'; isolation: isolate; place-items: center;
    width: 56px; height: 56px; border: 0; border-radius: 999px; background: transparent; cursor: pointer; }
  .box img { position: relative; z-index: 1; grid-area: art; width: 52px; height: 52px; object-fit: contain;
    filter: drop-shadow(0 8px 12px rgb(11 18 32 / 0.22)); transition: transform 0.18s ease, opacity 0.18s ease; }
  .lit, .box.has .still, .brain-orb.open .still { opacity: 0; }
  .box.has .lit, .brain-orb.open .lit { opacity: 1; }
  .brain-orb.open .box img { transform: scale(1.1) translateY(-2px); }
  .box.live::after { content: ''; position: absolute; z-index: 0; inset: 3px; border-radius: 999px;
    border: 2px solid #22c55e; box-shadow: 0 0 12px rgb(34 197 94 / 0.45); pointer-events: none; }
  .box:focus-visible { outline: 2px solid var(--accent); outline-offset: 2px; }
  .waiting { position: absolute; z-index: 2; top: 4px; right: 4px; width: 10px; height: 10px;
    border-radius: 50%; background: var(--accent); border: 1px solid var(--surface-solid); }

  @media (prefers-reduced-motion: reduce) {
    .fan, .box img { transition: none; }
    .brain-orb.open .box img { transform: none; }
  }
</style>
