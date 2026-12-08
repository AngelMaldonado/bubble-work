<script lang="ts">
  import Icon from './Icon.svelte';
  import AskerFace from './AskerFace.svelte';
  import type { BrainFeed, BrainTab } from '../lib/brain';
  import type { askersOf } from '../lib/forYou';
  import { t } from '../lib/i18n';

  let { counts, agentLive, waiting, calling = 0, askers = { shown: [], more: 0 }, onopen, onask }: {
    counts: BrainFeed['counts'];
    agentLive: boolean;
    waiting: boolean;
    /** how many grills and Grill Me rounds wait on my answers: the Brain glows */
    calling?: number;
    /** who addressed those grills to me: their faces float by the Brain */
    askers?: ReturnType<typeof askersOf>;
    onopen: (tab: BrainTab) => void;
    /** opens a grill someone addressed to me */
    onask?: (id: string) => void;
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

<div class="brain-dock">
<div class="brain-orb" class:open role="group" aria-label={t('Brain')}
  onmouseenter={() => (hovered = true)} onmouseleave={() => (hovered = false)}
  onfocusin={() => (focused = true)}
  onfocusout={(e) => { if (!e.currentTarget.contains(e.relatedTarget as Node)) focused = false; }}>
  <button type="button" class="box" class:has class:live={agentLive} aria-expanded={open}
    aria-controls={preview} onclick={() => show('recent')}
    class:calling={calling > 0}
    aria-label={t('Open your Brain') + (agentLive ? t(' · agent connected') : '') + (calling ? t(' · {n} waiting for your answers', { n: calling }) : '')}>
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
{#if askers.shown.length}
  <!-- Who is asking me: their faces rise out of the Brain, newest lowest. -->
  <div class="askers" role="group" aria-label={t('Grills addressed to you')}>
    {#each askers.shown as a, i (a.person.id)}
      <button type="button" class="asker" style="--i: {i}" onclick={() => onask?.(a.item.id)}
        title={t('{name} is asking you: {title}', { name: a.person.name || t('Someone'), title: a.item.title })}
        aria-label={t('{name} is asking you: {title}', { name: a.person.name || t('Someone'), title: a.item.title })}>
        <AskerFace person={a.person} size={26} />
      </button>
    {/each}
    {#if askers.more}
      <button type="button" class="asker more" style="--i: {askers.shown.length}" onclick={() => onopen('grills')}
        aria-label={t('{n} more people are asking you', { n: askers.more })}>+{askers.more}</button>
    {/if}
  </div>
{/if}
</div>

<style>
  .brain-dock { position: relative; }
  .brain-orb { position: relative; }
  /* Padding bridges the cursor's path from the Brain up to its counts. */
  .fan { position: absolute; z-index: 3; bottom: 100%; inset-inline-start: 0; padding-bottom: 0.5rem;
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
  /* Something waits on my answers: a soft halo in the accent breathes behind
     the Brain, and the lit art shows even when the Brain is otherwise empty. */
  .box.calling .still { opacity: 0; }
  .box.calling .lit { opacity: 1; }
  .box.calling::before { content: ''; position: absolute; z-index: 0; inset: -6px; border-radius: 999px; pointer-events: none;
    background: radial-gradient(closest-side, color-mix(in oklab, var(--accent) 55%, transparent), color-mix(in oklab, var(--accent) 22%, transparent) 60%, transparent);
    animation: brain-call 2.4s ease-in-out infinite alternate; }
  .box.calling img { filter: drop-shadow(0 0 10px color-mix(in oklab, var(--accent) 60%, transparent)) drop-shadow(0 8px 12px rgb(11 18 32 / 0.22)); }
  @keyframes brain-call { from { opacity: 0.55; transform: scale(0.92); } to { opacity: 1; transform: scale(1.06); } }

  /* The faces float up from the Brain's top corner; the counts, when open,
     cover them. */
  .askers { position: absolute; z-index: 1; bottom: calc(100% - 18px); inset-inline-end: -10px;
    display: flex; flex-direction: column-reverse; align-items: center; }
  .asker { display: grid; place-items: center; margin-block-end: -6px; padding: 0; border: 0; border-radius: 999px;
    background: none; cursor: pointer; box-shadow: 0 0 10px color-mix(in oklab, var(--accent) 45%, transparent);
    animation: asker-bob 3s ease-in-out infinite; animation-delay: calc(var(--i) * -0.7s); transition: transform 0.14s ease; }
  .asker:hover { transform: scale(1.18); animation-play-state: paused; }
  .asker:focus-visible { outline: 2px solid var(--accent); outline-offset: 2px; }
  .asker.more { width: 26px; height: 26px; border: 2px solid var(--surface-solid); background: var(--surface-solid);
    color: var(--muted); font-size: 0.68rem; font-weight: 700; }
  @keyframes asker-bob { 0%, 100% { translate: 0 0; } 50% { translate: 0 -3px; } }

  .waiting { position: absolute; z-index: 2; top: 4px; right: 4px; width: 10px; height: 10px;
    border-radius: 50%; background: var(--accent); border: 1px solid var(--surface-solid); }

  @media (prefers-reduced-motion: reduce) {
    .fan, .box img { transition: none; }
    .brain-orb.open .box img { transform: none; }
    .box.calling::before { animation: none; opacity: 0.85; }
    .asker { animation: none; transition: none; }
    .asker:hover { transform: none; }
  }
</style>
