<script lang="ts">
  // The bubble. The star of the interface, and the reason the model is called
  // what it is.
  //
  // A sphere rather than a card because the claim is PHYSICAL: attention behaves
  // like a fluid, hot rises, cold sinks. Cards in a grid say "list with colours";
  // orbs floating in a band say what the model actually means, before anybody
  // reads a word. The bob, the sheen and the hover lift are not decoration —
  // they are what makes it read as buoyant rather than as a coloured circle.
  //
  // The five palettes carry the same hues as the flat accents in app.css, so an
  // orb and a dot never disagree about what "dormant" looks like.
  import { Menu, Portal, Tooltip } from '@skeletonlabs/skeleton-svelte';
  import { priorityMeaning } from '../lib/priority';
  import type { Lifecycle } from '../lib/api';
  import { measureClip } from '../lib/clip';
  import { t } from '../lib/i18n';
  import { touch } from '../lib/viewport.svelte';

  let {
    name,
    lifecycle,
    burning = 0,
    priority = '',
    people = [],
    faces = {},
    owner = '',
    project = '',
    index = 0,
    onclick,
    onaction,
    canDelete = false,
  }: {
    name: string;
    lifecycle: Lifecycle;
    burning?: number;
    /** P1…P4, derived from impact × urgency; empty if not decided */
    priority?: string;
    people?: string[];
    /** name → avatar URL; whoever has none gets their initial */
    faces?: Record<string, string>;
    owner?: string;
    /** which workspace it belongs to, when the board spans more than one. Empty
     *  on a project's board: saying it on every orb there repeats the whole screen. */
    project?: string;
    index?: number;
    onclick?: () => void;
    onaction?: (what: string) => void;
    canDelete?: boolean;
  } = $props();

  // Staggered so a band of orbs breathes instead of pulsing in unison. Seven
  // steps: enough that a row never lines up, small enough to stay a rhythm.
  const delay = $derived(`${(index % 7) * 0.45}s`);

  const MAX = 3;
  // No empties and no repeats, and in this order: the owner first.
  //
  // This list is the KEY of the `{#each}` below, and a repeated key is not an
  // ugly drawing — Svelte throws `each_key_duplicate` and ABORTS the update,
  // leaving the previous screen in place with the state already changed. It
  // happened: two assignees whose names had not loaded yet arrived as two empty
  // strings, and the board never redrew again.
  const ordered = $derived(
    [...new Set([owner, ...people].filter(Boolean))],
  );
  const shown = $derived(ordered.slice(0, MAX));
  const extra = $derived(Math.max(0, ordered.length - shown.length));
  const initial = (s: string) => (s[0] ?? '?').toUpperCase();

  /** "P1 · Critical: operation stopped. Interrupts any work" — the same table
   *  as the planner's priority legend. */
  const priorityHint = (code: string) => {
    const row = priorityMeaning.find(([c]) => c === code);
    return row ? `${code} · ${row[1]}: ${row[2].toLowerCase()}. ${row[3]}` : t('Priority {code}', { code });
  };

  // The menu is CONTROLLED, and that is not a style choice — it is the only
  // right-click path that positions itself.
  //
  // Zag's uncontrolled `CONTEXT_MENU` transition opens with
  // `[setAnchorPoint, setTriggerValue, invokeOnOpen]` and NO `reposition`; it
  // leans on a watcher over the anchor point, which cannot see the first
  // null → point change because the tracker is primed in the same cycle. So the
  // first right-click left `--x`/`--y` unset, `transform: translate3d(var(--x),
  // var(--y), 0)` invalid, and the menu in the top-left corner; the second one
  // worked. Passing `open` takes the controlled branch, whose `CONTROLLED.OPEN`
  // carries `reposition` explicitly. Verified in a browser, not reasoned about:
  // Skeleton's own documented example fails the same way without it.
  //
  // It doubles as what v0 had: the orb HOLDS its hover while its menu is open.
  // Otherwise the pointer moves onto the menu, the orb drops back, and the menu
  // floats with nothing saying which bubble it belongs to.
  let menuOpen = $state(false);
  let orbEl = $state<HTMLButtonElement | null>(null);
  // True only while the priming event below is in flight, so the open it
  // provokes is swallowed instead of shown.
  let priming = false;

  // The menu and tooltips mount on first approach (hover or focus), not when
  // the bubble mounts: with 410 threads in Buoyancy, mounting them all (Zag
  // machines, portals and positioners) and priming every menu cost several
  // seconds of positioning (measured). A bubble nobody touches needs none of it.
  let primed = $state(false);
  const prime = () => { primed = true; };

  // Prime the anchor point once, on first approach (see `primed`).
  //
  // Zag repositions a context menu from a watcher over the anchor point, and a
  // watcher cannot see the change that establishes the value it is watching:
  // the tracker is primed in the same cycle that sets it. So the FIRST
  // right-click positioned nothing and the menu drew at the top-left corner;
  // the second one worked, because by then the point was changing from one
  // value to another. Giving it a value at mount makes every real right-click a
  // change. Verified in a browser both ways — Skeleton's own documented example
  // fails identically without this, and @zag-js/menu 1.43.3 does not fix it.
  $effect(() => {
    const el = orbEl;
    if (!el || !primed) return;
    // One frame later: the menu's positioner is already mounted.
    const raf = requestAnimationFrame(() => {
      priming = true;
      el.dispatchEvent(new MouseEvent('contextmenu', { bubbles: true, clientX: 0, clientY: 0 }));
      priming = false;
    });
    return () => cancelAnimationFrame(raf);
  });

  // Did the name fit?
  //
  // CSS cannot tell, and without knowing it the expanding copy would also
  // appear over short names: a panel with background and shadow to show exactly
  // what was already being read. The real clipping is measured (what the
  // browser had to hide) and measured again when the text changes, which is
  // what the attach argument is saying.
  let clipped = $state(false);
  // Batched (lib/clip): reading each bubble's clipping separately forced a
  // page reflow once per bubble.
  function measure(_key: string) {
    return (el: HTMLElement) => {
      measureClip(el, (c) => (clipped = c));
    };
  }
</script>

<!-- A sphere badge with its explanation. Skeleton's Tooltip and not `title`:
     the browser's takes a second, cannot be themed and on a floating sphere
     barely gets to show. The trigger is OUR `span` (snippet `element`), because
     Skeleton's is a <button> and we are already inside the sphere's button. -->
{#snippet tip(cls: string, text: string, hint: string)}
  {#if !primed}
    <span class={cls}>{text}</span>
  {:else}
  <Tooltip positioning={{ placement: 'top' }} openDelay={150} closeDelay={60}>
    <Tooltip.Trigger>
      {#snippet element(attributes: Record<string, unknown>)}
        <span class={cls} {...attributes}>{text}</span>
      {/snippet}
    </Tooltip.Trigger>
    <Portal>
      <Tooltip.Positioner>
        <Tooltip.Content>{hint}</Tooltip.Content>
      </Tooltip.Positioner>
    </Portal>
  </Tooltip>
  {/if}
{/snippet}

<!-- Right-click opens the actions. Zag's ContextTrigger, not a hand-rolled
     `oncontextmenu`: it also opens on a long press and on the keyboard's own
     context key, which a mouse-only handler silently drops.
     ContextTrigger renders a <button> of its own, so the orb is passed to it as
     the `element` snippet rather than nested inside it. A button inside a
     button is not markup the parser keeps: it closes the outer one and
     reparents, and Zag ends up measuring an element that no longer holds the
     orb — which is how the menu opened at the top-left corner. -->
<Menu
  open={menuOpen}
  onSelect={(e: { value: string }) => onaction?.(e.value)}
  onOpenChange={(e: { open: boolean }) => {
    if (priming) return;
    menuOpen = e.open;
  }}>
<!-- No role: it is not a control, it only signals the approach (see `primed`). -->
<!-- svelte-ignore a11y_no_static_element_interactions -->
<div class="wrap lvl-{lifecycle}" class:held={menuOpen} style="--d: {delay}" onpointerenter={prime} onfocusin={prime}>
  <Menu.ContextTrigger>
  {#snippet element(attributes: Record<string, unknown>)}
  <!-- Zag's own handler runs, and then the event stops here.
       The board behind this orb has a context menu of its own — "new bubble"
       on the empty space — and a right-click on an orb was reaching both: the
       orb's menu is on the orb, the board's is on an ancestor, and an event
       that nobody stops visits every element on the way up. Composed rather
       than replaced: spreading `attributes` after our own handler would drop
       Zag's, and the orb's menu would be the one that never opened. -->
  <button
    class="orb"
    bind:this={orbEl}
    {...(touch.on ? {} : attributes)}
    oncontextmenu={(e: MouseEvent) => {
      // On touch a press is a tap, never the menu: a long press while
      // scrolling opened it. The bubble's drawer has the same actions.
      if (touch.on) return;
      (attributes.oncontextmenu as ((e: MouseEvent) => void) | undefined)?.(e);
      e.stopPropagation();
    }}
    {onclick}
    aria-label={name}>
    <span class="sheen"></span>
    <!-- Counts what is BURNING, not the inventory. A bubble carrying twelve
         finished threads is not a "12": that number reads as workload and
         competes with the band the orb already sits in. -->
    {#if burning > 0}
      {@render tip(
        'badge',
        String(burning),
        burning === 1 ? t('1 thread in progress: produced evidence in this heat window') : t('{n} threads in progress: produced evidence in this heat window', { n: burning }),
      )}
    {/if}
    <!-- The priority, in the corner opposite to what burns: the band says
         whether it moves, this says how much it matters that it moves, and
         those are two questions. Same colour as the priority chip everywhere. -->
    {#if priority}
      {@render tip(
        `prio prio-${priority}`,
        priority,
        priorityHint(priority),
      )}
    {/if}
    {#if ordered.length}
      <span class="people">
        <!-- The position is part of the key: if two people share a visible
             name, two avatars are drawn and the app does not crash. -->
        {#each shown as p, i (p + ':' + i)}
          <span class="person" class:owner={p === owner} style="--i: {i}" title={p}>{#if faces[p]}<img src={faces[p]} alt="" />{:else}{initial(p)}{/if}</span>
        {/each}
        {#if extra}
          <span class="person more" style="--i: {shown.length}" title={ordered.slice(MAX).join(', ')}>+{extra}</span>
        {/if}
      </span>
    {/if}
  </button>
  {/snippet}
  </Menu.ContextTrigger>
  <!-- The name, twice.
       The first is in the flow and decides how much room this bubble takes; the
       second floats on top and is the one that expands on hover. Two nodes with
       the same text and not one that grows, because `.orbs` is a wrapping flex:
       if the lower one grew, the whole row would get taller and the rows below
       would jump — moving the board to read a name is worse than not reading it. -->
  <span class="cap-slot">
    <span class="caption" {@attach measure(name + project)}>
      <!-- The project ABOVE the name and small: on the everyone board you must
           be able to sweep the column and know where each bubble is from
           without reading, and a project name as large as the bubble's competes
           with what is actually being read. -->
      {#if project}<span class="project">{project}</span>{/if}
      {name}
    </span>
    {#if clipped}
    <span class="caption full" aria-hidden="true">
      {#if project}<span class="project">{project}</span>{/if}
      {name}
    </span>
    {/if}
  </span>
</div>
  {#if primed}
  <Portal>
    <Menu.Positioner>
    <Menu.Content>
      <Menu.Item value="open"><Menu.ItemText>{t('Open')}</Menu.ItemText></Menu.Item>
      <Menu.Item value="thread"><Menu.ItemText>{t('+ thread')}</Menu.ItemText></Menu.Item>
      <Menu.Separator />
      <Menu.Item value="rename"><Menu.ItemText>{t('Rename')}</Menu.ItemText></Menu.Item>
      <Menu.Separator />
      <Menu.Item value="close"><Menu.ItemText>{t('Close the bubble')}</Menu.ItemText></Menu.Item>
      {#if canDelete}<Menu.Separator /><Menu.Item value="delete"><Menu.ItemText>{t('Delete bubble')}</Menu.ItemText></Menu.Item>{/if}
    </Menu.Content>
    </Menu.Positioner>
  </Portal>
  {/if}
</Menu>

<style>
  /* Vivid, opaque spheres — real contrast, not a tint of the page. */
  .lvl-hot {
    --g1: oklch(0.82 0.16 40); --g2: oklch(0.64 0.21 15);
    --g3: oklch(0.55 0.2 350); --glow: oklch(0.65 0.2 20);
  }
  .lvl-dormant {
    --g1: oklch(0.8 0.11 295); --g2: oklch(0.62 0.17 300);
    --g3: oklch(0.54 0.18 268); --glow: oklch(0.6 0.16 285);
  }
  /* Grey, and the only band that is: a grave should not be a colour. */
  .lvl-rip {
    --g1: oklch(0.74 0.02 265); --g2: oklch(0.56 0.02 265);
    --g3: oklch(0.44 0.02 265); --glow: oklch(0.5 0.02 265);
  }
  /* Gold, v0's `done`. Finishing is the point. */
  .lvl-closed {
    --g1: oklch(0.92 0.12 98); --g2: oklch(0.81 0.16 85);
    --g3: oklch(0.68 0.15 68); --glow: oklch(0.8 0.16 88);
  }

  .wrap {
    position: relative;
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 0.55rem;
    width: 108px;
    padding-top: 0.4rem;
    /* The bob lives on the WRAP so it never fights the orb's hover scale. */
    animation: bob 6.5s ease-in-out infinite;
    animation-delay: var(--d);
  }
  .wrap:hover,
  .wrap.held {
    z-index: 6;
    animation-play-state: paused;
  }

  .orb {
    position: relative;
    width: 84px;
    height: 84px;
    border-radius: 50%;
    border: none;
    padding: 0;
    cursor: pointer;
    background:
      radial-gradient(circle at 70% 78%, var(--g3), transparent 60%),
      linear-gradient(150deg, var(--g1) 8%, var(--g2) 52%, var(--g3) 96%);
    box-shadow:
      inset -6px -8px 16px color-mix(in oklab, var(--g3) 70%, black 10%),
      inset 4px 5px 10px color-mix(in oklab, var(--g1) 60%, white 30%);
    transition:
      transform 0.32s cubic-bezier(0.34, 1.56, 0.4, 1),
      filter 0.32s ease;
  }
  .wrap:hover .orb,
  .wrap.held .orb {
    transform: translateY(-8px) scale(1.2);
    filter: brightness(1.06) saturate(1.05);
  }
  .orb:focus-visible {
    outline: var(--default-outline-width) solid color-mix(in oklab, var(--glow) 70%, transparent);
    outline-offset: 3px;
  }

  /* The glossy catch-light: what makes it a sphere and not a disc. */
  .sheen {
    position: absolute;
    top: 12%;
    left: 16%;
    width: 42%;
    height: 34%;
    border-radius: 50%;
    background: radial-gradient(ellipse at 38% 34%, oklch(1 0 0 / 0.95), transparent 70%);
    filter: blur(1px);
    pointer-events: none;
  }

  .prio {
    position: absolute;
    top: -3px;
    left: -3px;
    min-width: 22px;
    height: 20px;
    padding: 0 5px;
    border-radius: 6px;
    display: grid;
    place-content: center;
    font-size: 0.62rem;
    font-weight: 800;
    letter-spacing: 0.02em;
    color: var(--on-p);
    border: 1.5px solid var(--surface-solid);
    box-shadow: 0 2px 6px color-mix(in oklab, black 25%, transparent);
  }
  .badge {
    position: absolute;
    top: -3px;
    right: -3px;
    min-width: 20px;
    height: 20px;
    padding: 0 5px;
    border-radius: 999px;
    display: grid;
    place-content: center;
    font-size: 0.66rem;
    font-weight: 800;
    color: oklch(0.98 0 0);
    background: color-mix(in oklab, var(--g2) 80%, black 12%);
    box-shadow: 0 2px 6px color-mix(in oklab, var(--glow) 50%, transparent);
    border: 1.5px solid var(--surface-solid);
  }

  .people {
    position: absolute;
    bottom: -2px;
    left: -2px;
    display: flex;
  }
  .person {
    width: 22px;
    height: 22px;
    border-radius: 999px;
    display: grid;
    place-content: center;
    font-size: 0.6rem;
    font-weight: 800;
    border: 1.5px solid var(--surface-solid);
    margin-left: -8px;
    /* The owner sits on top, everyone else behind, in order. */
    z-index: calc(20 - var(--i));
    color: var(--color-surface-900);
    background: color-mix(in oklab, var(--color-surface-100) 82%, var(--surface-solid));
  }
  .person:first-child { margin-left: 0; }
  .person { overflow: hidden; }
  .person img { width: 100%; height: 100%; object-fit: cover; }
  .person.owner {
    color: var(--color-surface-950);
    background: var(--color-surface-100);
  }
  .person.more {
    background: color-mix(in oklab, var(--text) 12%, var(--surface-solid));
    font-size: 0.58rem;
  }

  /* The room the name takes, set by the copy in the flow. */
  .cap-slot {
    position: relative;
    width: 108px;
  }

  .caption {
    /* NOT the display face. A bubble's name is DATA — often a hostname, a
       ticket number, somebody's shorthand — and a display face turns data into
       decoration. Boogaloo names the sections; the bubbles name themselves. */
    font-size: 0.84rem;
    font-weight: 600;
    line-height: 1.15;
    text-align: center;
    color: var(--text);
    display: -webkit-box;
    -webkit-line-clamp: 2;
    line-clamp: 2;
    -webkit-box-orient: vertical;
    overflow: hidden;
    /* A hostname has no break opportunity, so without this it filled one line
       and clipped — wasting half the space it had already reserved. */
    overflow-wrap: anywhere;
  }
  /* The expanding copy. It fits EXACTLY over the other one (the negative
     offset compensates for its own padding) so the first two lines do not move
     a pixel when it appears: what you see is that they continue further down,
     not that the text jumped elsewhere.

     Still clipped, only at six lines. A name can be a two-hundred-character
     string without spaces, and with no cap it would cover half a column. */

  .full {
    position: absolute;
    top: -0.3rem;
    left: -0.4rem;
    right: -0.4rem;
    padding: 0.3rem 0.4rem 0.35rem;
    border-radius: 9px;
    background: var(--surface-solid);
    box-shadow: 0 8px 22px rgb(0 0 0 / 0.16);
    -webkit-line-clamp: 6;
    line-clamp: 6;
    opacity: 0;
    pointer-events: none;
    transition: opacity 0.14s ease;
  }
  .wrap:hover .full,
  .wrap.held .full { opacity: 1; }

  .project {
    display: block;
    font-size: 0.62rem;
    font-weight: 700;
    letter-spacing: 0.04em;
    text-transform: uppercase;
    color: var(--faint);
  }

  /* A phone fits two bubbles a row: they take that room instead of leaving
     it empty around them, and their names read a size up. */
  @media (max-width: 720px) {
    .wrap, .cap-slot { width: 9.25rem; }
    .orb { width: 7.25rem; height: 7.25rem; }
    .caption { font-size: 0.95rem; }
    .wrap:hover .orb, .wrap.held .orb { transform: translateY(-6px) scale(1.08); }
  }

  /* Somebody who asked not to be moved should not be. */
  @media (prefers-reduced-motion: reduce) {
    .wrap { animation: none; }
    .full { transition: none; }
    .orb { transition: none; }
    .wrap:hover .orb,
  .wrap.held .orb { transform: none; }
  }

  @keyframes bob {
    0%, 100% { transform: translateY(0); }
    50% { transform: translateY(-6px); }
  }
</style>
