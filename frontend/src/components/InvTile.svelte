<script lang="ts">
  // An inventory piece: a group or a thing. The same tile for both, because
  // they are the same question at two heights — "what is in here?" — and two
  // different tiles for that would be two places to fix the same hover.
  //
  // Right-click uses Zag's `ContextTrigger` and not our own `oncontextmenu`:
  // it also opens on long press and with the keyboard's menu key, which a
  // mouse handler silently leaves out.
  import { Menu, Portal, Tooltip } from '@skeletonlabs/skeleton-svelte';
  import { guess, piece } from '../lib/art';

  export type TileAction = { value: string; label: string; tone?: 'danger' };

  let {
    title,
    sub = '',
    art = '',
    image = '',
    badge = '',
    urgent = false,
    hint = '',
    hex = '',
    actions = [],
    onopen,
    onaction,
  }: {
    title: string;
    sub?: string;
    /** the piece's slug; when empty, the word decides */
    art?: string;
    /** an uploaded image always wins: the drawing is a good default, not an
     *  opinion about what is inside */
    image?: string;
    /** what shows only when it matters: an overdue or nearby renewal */
    badge?: string;
    urgent?: boolean;
    /** the description, which lives in the tooltip: on the tile it stole a
     *  line to say something almost nobody is looking for */
    hint?: string;
    /** the brand's colour, when the piece is a brand */
    hex?: string;
    /** empty = no menu. A menu with nothing in it is worse than none. */
    actions?: TileAction[];
    onopen?: () => void;
    onaction?: (what: string) => void;
  } = $props();

  const slug = $derived(art || guess(title + ' ' + sub));
  const p = $derived(piece(slug, hex));

  /** Two sets of attributes on the SAME button: the context menu's and the
   *  tooltip's. Spreading one after the other overwrites the handlers that
   *  share a name —and the one lost is always the one needed— so functions are
   *  chained instead of replaced. */
  function merge(a: Record<string, unknown>, b: Record<string, unknown>) {
    const out: Record<string, unknown> = { ...a };
    for (const [k, v] of Object.entries(b)) {
      const prev = out[k];
      if (typeof prev === 'function' && typeof v === 'function') {
        out[k] = (...args: unknown[]) => {
          (prev as (...a: unknown[]) => void)(...args);
          (v as (...a: unknown[]) => void)(...args);
        };
      } else if (k === 'class' && prev) {
        out[k] = `${prev} ${v}`;
      } else {
        out[k] = v;
      }
    }
    return out;
  }

  // Controlled, and primed on mount. Same lesson as the board's orb: Zag
  // repositions a context menu from an observer on the anchor point, and that
  // observer cannot see the change that SETS the value it observes — so the
  // first right-click drew the menu in the top-left corner and the second one
  // worked. Giving it a value on mount turns every real right-click into a
  // change.
  let open = $state(false);
  let el = $state<HTMLElement | null>(null);
  let priming = false;
  $effect(() => {
    const node = el;
    if (!node || !actions.length) return;
    priming = true;
    // It must bubble: Svelte delegates `contextmenu` to the root, and an event
    // that does not bubble reaches no handler (see BubbleBoard).
    node.dispatchEvent(new MouseEvent('contextmenu', { bubbles: true, clientX: 0, clientY: 0 }));
    priming = false;
  });
</script>

{#snippet face(attributes: Record<string, unknown> = {})}
  <button class="tile" class:held={open} bind:this={el} {...attributes} onclick={onopen}>
    <span class="shot">
      {#if image}
        <img class="still" src={image} alt="" />
      {:else if p.kind === 'render'}
        <!-- Two layers set from the start: swapping `src` on hover flickers
             while the second loads, and a flicker per tile turns a gallery
             into a twitch. Here only the opacity changes. -->
        <img class="still" src={p.still} alt="" />
        <img class="lit" src={p.lit} alt="" aria-hidden="true" />
      {:else}
        <!-- A brand has no volume: it is a silhouette. The pedestal gives the
             volume and hover gives the colour — the SVG is used as a MASK so it
             can be painted; a normal image would have needed two files per
             logo. -->
        <span class="pedestal">
          <span class="brand" style="--mask: url({p.mask}); --brand: #{p.hex}"></span>
        </span>
      {/if}
    </span>
    <span class="label">
      <b>{title}</b>
      {#if sub}<span class="faint">{sub}</span>{/if}
    </span>
    <!-- The alarm stays in sight. The rest fits in the tooltip; an overdue
         date hidden behind a hover is not an alarm. -->
    {#if badge && urgent}<span class="alarm">{badge}</span>{/if}
  </button>
{/snippet}

{#snippet tipped(attributes: Record<string, unknown> = {})}
  {#if hint}
    <Tooltip positioning={{ placement: 'bottom' }} openDelay={220} closeDelay={60}>
      <Tooltip.Trigger>
        {#snippet element(tip: Record<string, unknown>)}
          {@render face(merge(attributes, tip))}
        {/snippet}
      </Tooltip.Trigger>
      <Portal>
        <Tooltip.Positioner>
          <Tooltip.Content>{hint}</Tooltip.Content>
        </Tooltip.Positioner>
      </Portal>
    </Tooltip>
  {:else}
    {@render face(attributes)}
  {/if}
{/snippet}

{#if actions.length}
  <Menu
    {open}
    onSelect={(e: { value: string }) => onaction?.(e.value)}
    onOpenChange={(e: { open: boolean }) => {
      if (priming) return;
      open = e.open;
    }}>
    <Menu.ContextTrigger>
      {#snippet element(attributes: Record<string, unknown>)}
        {@render tipped(attributes)}
      {/snippet}
    </Menu.ContextTrigger>
    <Portal>
      <Menu.Positioner>
        <Menu.Content>
          {#each actions as a (a.value)}
            <Menu.Item value={a.value}>
              <Menu.ItemText>
                <span class:danger={a.tone === 'danger'}>{a.label}</span>
              </Menu.ItemText>
            </Menu.Item>
          {/each}
        </Menu.Content>
      </Menu.Positioner>
    </Portal>
  </Menu>
{:else}
  {@render tipped()}
{/if}

<style>
  /* No card. The image is the piece, and a frame around each one turns a
     gallery of objects into a spreadsheet with photos: forty borders compete
     with the forty shapes being looked at. */
  .tile {
    width: 100%;
    display: grid;
    gap: 0.5rem;
    padding: 0.4rem 0.2rem 0.6rem;
    border: none;
    border-radius: 14px;
    background: transparent;
    text-align: center;
  }
  .tile:hover, .tile.held { background: transparent; }
  .tile:focus-visible { outline: 2px solid var(--accent); outline-offset: 4px; }

  .shot {
    display: grid;
    grid-template-areas: 'art';
    place-items: center;
    height: 104px;
  }
  .shot img {
    grid-area: art;
    max-height: 100px;
    max-width: 100px;
    object-fit: contain;
    /* The drawing has its own shadow; this one rests it on the page. */
    filter: drop-shadow(0 8px 12px rgb(11 18 32 / 0.2));
    transition: transform 0.18s cubic-bezier(0.2, 0.8, 0.3, 1), opacity 0.18s ease;
  }
  .lit { opacity: 0; }

  /* The pedestal: the volume the silhouette lacks. Same gradient, shine and
     shadow as the renders, so both kinds of piece look like one family in the
     same grid. */
  .pedestal {
    grid-area: art;
    width: 88px;
    height: 88px;
    display: grid;
    place-items: center;
    border-radius: 26px;
    background:
      radial-gradient(circle at 32% 24%, rgb(255 255 255 / 0.35), transparent 55%),
      linear-gradient(150deg, color-mix(in oklab, var(--text) 12%, var(--surface)), color-mix(in oklab, var(--text) 22%, var(--surface)));
    box-shadow:
      inset 0 1px 0 rgb(255 255 255 / 0.35),
      0 10px 16px rgb(11 18 32 / 0.22);
    transition: transform 0.18s cubic-bezier(0.2, 0.8, 0.3, 1), background 0.18s ease;
  }
  .brand {
    width: 46px;
    height: 46px;
    background: var(--muted);
    transition: background 0.18s ease;
    -webkit-mask: var(--mask) center / contain no-repeat;
    mask: var(--mask) center / contain no-repeat;
  }
  /* Grey at rest; its colour on hover. The same clay → colour step as the
     renders, said with a brand. */
  .tile:hover .brand,
  .tile:focus-visible .brand,
  .tile.held .brand { background: var(--brand); }
  .tile:hover .pedestal,
  .tile:focus-visible .pedestal,
  .tile.held .pedestal { transform: scale(1.08) translateY(-2px); }
  @media (prefers-reduced-motion: reduce) {
    .tile:hover .pedestal, .tile.held .pedestal { transform: none; }
  }
  /* It grows and takes colour: all the state a frameless piece needs. */
  .tile:hover .still,
  .tile:focus-visible .still,
  .tile.held .still { opacity: 0; transform: scale(1.14) translateY(-2px); }
  .tile:hover .lit,
  .tile:focus-visible .lit,
  .tile.held .lit { opacity: 1; transform: scale(1.14) translateY(-2px); }
  @media (prefers-reduced-motion: reduce) {
    .shot img { transition: opacity 0.18s ease; }
    .tile:hover .still, .tile:hover .lit,
    .tile.held .still, .tile.held .lit { transform: none; }
  }

  /* Centred under the piece. At the edges, the name and the count read as two
     table columns; centred they read as a photo caption, which is what they
     are. */
  .label {
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 0.1rem;
    padding: 0 0.2rem;
    text-align: center;
  }
  .label b { font-size: 0.9rem; }
  .label .faint { font-size: 0.76rem; }
  .alarm {
    padding: 0 0.2rem;
    color: var(--p1, tomato);
    font-size: 0.74rem;
    font-weight: 600;
    text-align: center;
  }
  .danger { color: var(--p1, tomato); }
</style>
