<script lang="ts">
  // What was captured and not yet decided, as a pool of spheres.
  //
  // It takes the place of the kanban, which was removed: a note has no stage,
  // no column, no order — it sits there until somebody decides what it is.
  //
  // The spheres are of the SAME family as the board's (Orb.svelte): the same
  // three-stop gradient, the same inner shadow and the same sheen. What changes
  // is the hue, which comes from the note's id instead of the band: a note has
  // no heat yet, and painting it 🔥 or 😴 would say something false.
  // The size says how much was written; the position and the sway also come
  // from the id, so a note does not move on reload.
  import type { Note } from './InboxSheet.svelte';
  import Icon from './Icon.svelte';
  import { t } from '../lib/i18n';

  import { onDestroy } from 'svelte';
  let { notes = [], onopen, readonly = false }: { notes?: Note[]; onopen?: (n: Note) => void; readonly?: boolean } = $props();
  let now = $state(Date.now());
  const tick = setInterval(() => (now = Date.now()), 60_000);
  onDestroy(() => clearInterval(tick));
  function ttl(expires?: string) {
    if (!expires) return t('pinned');
    const ms = new Date(expires).getTime() - now;
    if (ms <= 0) return t('about to expire');
    if (ms >= 86_400_000) return `${Math.ceil(ms / 86_400_000)} d`;
    if (ms >= 3_600_000) return `${Math.ceil(ms / 3_600_000)} h`;
    return `${Math.ceil(ms / 60_000)} min`;
  }
  function expiry(n: Note) {
    return n.artifacts?.filter((a) => !a.pinned && a.expires_at)
      .sort((a, b) => a.expires_at!.localeCompare(b.expires_at!))[0]?.expires_at;
  }

  /** A stable number per note: 0..1, from the id. */
  function seed(id: string, salt = 0) {
    let h = 2166136261 ^ salt;
    for (const c of id) h = Math.imul(h ^ c.charCodeAt(0), 16777619);
    return ((h >>> 0) % 10000) / 10000;
  }

  // Hues from the orbs' palette (oklch): orange, violet, gold, and the ones
  // that complete it without falling into the tombstone's grey.
  const HUES = [40, 300, 85, 200, 150, 340, 260];

  const bubbles = $derived(
    notes.map((n) => {
      return {
        n,
        size: 84,
        dx: Math.round((seed(n.id, 2) - 0.5) * 26),
        dy: Math.round(10 + seed(n.id, 3) * 14),
        dur: (7 + seed(n.id, 4) * 6).toFixed(2),
        delay: (-seed(n.id, 5) * 8).toFixed(2),
        hue: HUES[Math.floor(seed(n.id, 6) * HUES.length)],
        lift: Math.round(seed(n.id, 7) * 40),
      };
    }),
  );

  // The hover card is ONE, fixed against the window and not inside the pool:
  // the pool scrolls, so anything sticking out of it is clipped — and a bubble
  // at the edge left half its card outside. It goes below the bubble and is
  // pushed inward if it does not fit.
  let hover = $state<{ n: Note; x: number; y: number; above: boolean } | null>(null);
  let cardW = $state(0);
  let cardH = $state(0);
  function show(n: Note, el: HTMLElement) {
    const r = el.getBoundingClientRect();
    const below = r.bottom + 12;
    hover = { n, x: r.left + r.width / 2, y: below, above: false };
    // If it does not fit below, above.
    requestAnimationFrame(() => {
      if (hover && hover.n.id === n.id && below + cardH > innerHeight - 8) {
        hover = { ...hover, y: r.top - 12 - cardH, above: true };
      }
    });
  }
  const cardLeft = $derived(
    hover ? Math.max(8, Math.min(hover.x - cardW / 2, innerWidth - cardW - 8)) : 0,
  );
</script>

<!-- The whole pool scrolls —title included—: the title is the spheres'
     header, not a fixed bar that takes their height. -->
<div class="pool" onscroll={() => (hover = null)}>
  <header class="pool-head">
    <p class="hint">{readonly ? t('What the team captured · click a sphere to read it') : t('captured and undecided · click a sphere to open and triage it')}</p>
  </header>

  {#if notes.length}
    <div class="water">
      {#each bubbles as b (b.n.id)}
        <button
          class="bub"
          class:faint={b.n.labels?.fade === 'faint'}
          class:archived={b.n.labels?.fade === 'archived'}
          style:--s="{b.size}px"
          style:--dx="{b.dx}px"
          style:--dy="{b.dy}px"
          style:--dur="{b.dur}s"
          style:--delay="{b.delay}s"
          style:--h={b.hue}
          style:--lift="{b.lift}px"
          onclick={() => onopen?.(b.n)}
          onmouseenter={(e) => show(b.n, e.currentTarget)}
          onfocus={(e) => show(b.n, e.currentTarget)}
          onmouseleave={() => (hover = null)}
          onblur={() => (hover = null)}
          aria-label={b.n.text}>
          <span class="sphere">
            <span class="sheen"></span>
          </span>
          <span class="label">{b.n.text}</span>
          <!-- Who sent it: theirs at a glance, before opening it. -->
          {#if b.n.unknown}
            <span class="by" title={b.n.from}><Icon of="chat" size="0.9rem" /> WhatsApp</span>
          {:else if b.n.byName}
            <span class="by">
              {#if b.n.byAvatar}<img src={b.n.byAvatar} alt="" />{:else}<span class="initial">{b.n.byName.slice(0, 1)}</span>{/if}
              {b.n.byName}
            </span>
          {/if}
          {#if b.n.labels?.repeats}<span class="again" title={t('said {n} more times', { n: b.n.labels.repeats })}>×{b.n.labels.repeats + 1}</span>{/if}
          {#if b.n.artifacts?.length}
            <span class="ttl" title={t('The artifact expires; the note stays')}>
              <Icon of="brain" size="1em" tint /> {expiry(b.n) ? ttl(expiry(b.n)) : t('pinned')}
            </span>
          {/if}
        </button>
      {/each}
    </div>
  {:else}
    <div class="empty">
      <Icon of="bubble" size="4rem" tint />
      <p>{t('Nothing captured. Whatever comes into the Dump floats here until somebody decides what it is.')}</p>
    </div>
  {/if}
</div>

{#if hover}
  <div class="card" role="tooltip" bind:clientWidth={cardW} bind:clientHeight={cardH}
    style:left="{cardLeft}px" style:top="{hover.y}px">
    <span class="card-head">
      <Icon of={hover.n.body ? 'document' : 'chat'} tint />
      <b>{hover.n.text}</b>
    </span>
    <span class="meta"><Icon of="people" size="1.05em" tint /> {hover.n.from} · <Icon of="calendar" size="1.05em" tint /> {hover.n.when}</span>
    {#each hover.n.artifacts ?? [] as a (a.id)}
      <span class="meta"><Icon of="brain" size="1.05em" tint /> {a.title} · {a.pinned ? t('pinned · never expires') : t('expires in {ttl}', { ttl: ttl(a.expires_at) })}</span>
    {/each}
    {#if hover.n.artifacts?.length}<span class="meta">{t('The note stays when its artifacts expire.')}</span>{/if}
  </div>
{/if}

<style>
  .pool { display: flex; flex-direction: column; height: 100%; min-height: 0; overflow-y: auto; }
  /* No title. The pool runs under the planner's blurred header and its
     floating toolbar: it starts below both, and scrolls beneath them. */
  .pool-head { text-align: center; padding: calc(var(--topbar-h, 0px) + 4rem) 1rem 0.2rem; }
  /* Under the planner's toolbar, which takes three rows on a phone. */
  @media (max-width: 720px) { .pool-head { padding-top: calc(var(--topbar-h, 0px) + 3.5rem); } }
  .hint { margin: 0.3rem 0 0; color: var(--faint); font-size: 0.8rem; }

  .water {
    flex: 1 0 auto;
    display: flex;
    flex-wrap: wrap;
    align-content: flex-start;
    justify-content: center;
    gap: 1.6rem 2.2rem;
    /* at the bottom, room for the button bar */
    padding: 2rem 1.5rem 6rem;
  }

  .bub {
    position: relative;
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 0.55rem;
    width: 108px;
    align-self: flex-start;
    margin-top: var(--lift);
    padding: 0;
    border: 0;
    background: none;
    cursor: pointer;
    animation: drift var(--dur) ease-in-out var(--delay) infinite alternate;
  }
  .bub:hover,
  .bub:focus-visible { z-index: 5; animation-play-state: paused; }
  .bub:focus-visible { outline: none; }

  /* The board's sphere (Orb.svelte), in the note's hue. */
  .sphere {
    --g1: oklch(0.82 0.14 var(--h));
    --g2: oklch(0.64 0.19 calc(var(--h) - 20));
    --g3: oklch(0.52 0.18 calc(var(--h) - 45));
    position: relative;
    display: grid;
    place-items: center;
    width: var(--s);
    height: var(--s);
    border-radius: 50%;
    background:
      radial-gradient(circle at 70% 78%, var(--g3), transparent 60%),
      linear-gradient(150deg, var(--g1) 8%, var(--g2) 52%, var(--g3) 96%);
    box-shadow:
      inset -6px -8px 16px color-mix(in oklab, var(--g3) 70%, black 10%),
      inset 4px 5px 10px color-mix(in oklab, var(--g1) 60%, white 30%);
    transition: transform 0.32s cubic-bezier(0.34, 1.56, 0.4, 1), filter 0.32s ease;
  }
  .bub:hover .sphere,
  .bub:focus-visible .sphere {
    transform: translateY(-8px) scale(1.14);
    filter: brightness(1.06) saturate(1.05);
  }
  .bub:focus-visible .sphere { outline: 2px solid var(--accent); outline-offset: 4px; }
  .sheen {
    position: absolute;
    top: 12%;
    left: 16%;
    width: 42%;
    height: 34%;
    border-radius: 50%;
    background: radial-gradient(ellipse at 38% 34%, oklch(1 0 0 / 0.9), transparent 70%);
    filter: blur(1px);
    pointer-events: none;
  }
  .by {
    position: relative;
    display: inline-flex;
    align-items: center;
    gap: 0.25rem;
    max-width: 112px;
    overflow: hidden;
    color: var(--muted);
    font-size: 0.72rem;
    font-weight: 600;
    white-space: nowrap;
    text-overflow: ellipsis;
  }
  .by img, .by .initial {
    flex: none;
    width: 1rem;
    height: 1rem;
    border-radius: 999px;
    object-fit: cover;
  }
  .by .initial { display: inline-grid; place-items: center; background: var(--hover); font-size: 0.6rem; color: var(--text); }
  .label {
    position: relative;
    width: 108px;
    display: -webkit-box;
    -webkit-line-clamp: 2;
    line-clamp: 2;
    -webkit-box-orient: vertical;
    overflow: hidden;
    color: var(--text);
    font-size: 0.84rem;
    font-weight: 600;
    line-height: 1.15;
    text-align: center;
    overflow-wrap: anywhere;
  }

  .ttl { display: inline-flex; align-items: center; gap: 0.25rem; color: var(--muted); font-size: 0.72rem; }

  .card {
    position: fixed;
    z-index: var(--z-float);
    width: max-content;
    max-width: 18rem;
    display: flex;
    flex-direction: column;
    gap: 0.35rem;
    padding: 0.6rem 0.8rem;
    border: 1px solid var(--line);
    border-radius: 12px;
    background: var(--surface-solid);
    box-shadow: 0 12px 30px rgb(0 0 0 / 0.35);
    pointer-events: none;
  }
  .card-head { display: flex; gap: 0.45rem; align-items: flex-start; font-size: 0.88rem; }
  .meta { display: inline-flex; align-items: center; gap: 0.3rem; color: var(--muted); font-size: 0.76rem; }

  .empty {
    flex: 1;
    display: grid;
    place-content: center;
    justify-items: center;
    gap: 0.8rem;
    color: var(--muted);
    text-align: center;
    max-width: 24rem;
    margin: 0 auto;
  }

  @keyframes drift {
    from { transform: translate(0, 0); }
    to { transform: translate(var(--dx), calc(var(--dy) * -1)); }
  }
  @media (prefers-reduced-motion: reduce) {
    .bub { animation: none; }
    .sphere { transition: none; }
  }
  /* What nobody repeats fades (the Dumper's fade, derived on the server). */
  .bub.faint { opacity: 0.55; }
  .bub.archived { opacity: 0.28; }
  .again { position: absolute; top: 0; right: 0; padding: 0 0.35rem; border-radius: 999px; background: var(--accent); color: var(--color-primary-contrast-500); font-size: 0.7rem; font-weight: 800; }
</style>
