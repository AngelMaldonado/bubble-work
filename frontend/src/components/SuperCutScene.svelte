<script lang="ts">
  // Super Cut: the cycle has ended and the cooldown is in. Seen once by each
  // person (per browser), the first time they open the app in that cooldown.
  //
  // The cycle's name is sliced by a line of light and falls apart; how the
  // cycle ended comes in, a card each (bets, with the ones Super Cut closed
  // at the end as "cut": internal/bubble/supercut.go; bubbles; threads; your
  // grills); then frost rises from the bottom and says the cooldown is in. A
  // click, the button or Escape closes it. With reduced motion it only fades.
  //
  // `replay` (the demo bubble, development only) plays it again whether seen
  // or not, without remembering it: with sample numbers, as a clean cut, or
  // with the real ones.
  import { api, type CycleCut, type Team } from '../lib/api';
  import type { SuperCutReplay } from '../lib/cycleDev.svelte';
  import { tallyCards, type TallyCard } from '../lib/cycle';
  import Icon from './Icon.svelte';
  import SnowflakeIcon from '@lucide/svelte/icons/snowflake';
  import { t } from '../lib/i18n';

  let { team, cycle, cooldownWeeks, replay }: { team: Team; cycle: number; cooldownWeeks: number; replay?: SuperCutReplay } = $props();

  const key = $derived(`bw:supercut:${team.id}:${cycle}`);
  function seen(): boolean {
    try { return localStorage.getItem(key) === '1'; } catch { return false; }
  }
  function remember() {
    if (replay) return;
    try { localStorage.setItem(key, '1'); } catch { /* private window: it may show again */ }
  }

  let open = $state(false);
  let cut = $state<CycleCut | null>(null);
  $effect(() => {
    if (replay === 'sample' || replay === 'clean') {
      const stats = replay === 'sample'
        ? { bets: { done: 4, open: 5 }, bubbles: { done: 7, open: 6 }, threads: { done: 23, open: 8 }, grills: { done: 5, open: 2 } }
        : { bets: { done: 6, open: 0 }, bubbles: { done: 9, open: 2 }, threads: { done: 31, open: 0 }, grills: { done: 3, open: 0 } };
      cut = { team: team.id, cycle, bubbles: [], stats };
      open = true;
      return;
    }
    if (!replay && seen()) return;
    let live = true;
    // Shown even when the list cannot be read: the moment is the point.
    api.cycleCut(team.id, cycle).then((c) => { if (live) cut = c; }).catch(() => {}).finally(() => { if (live) open = true; });
    return () => { live = false; };
  });

  function close() { remember(); open = false; }

  const label = $derived(t('Cycle {n}', { n: cycle }));

  // How the cycle ended, a card each, with its 3D object: the betting
  // table's casino chips for bets.
  const cards = $derived(tallyCards(cut?.stats));
  const ICON: Record<TallyCard['key'], string> = { bets: 'chips', bubbles: 'bubble', threads: 'thread', grills: 'question' };
  const said = (c: TallyCard) => ({
    bets: { name: t('Bets'), done: t('{n} finished', { n: c.done }), open: t('{n} cut', { n: c.open }) },
    bubbles: { name: t('Bubbles'), done: t('{n} closed', { n: c.done }), open: t('{n} open', { n: c.open }) },
    threads: { name: t('Threads'), done: t('{n} completed', { n: c.done }), open: t('{n} open', { n: c.open }) },
    grills: { name: t('Your grills'), done: t('{n} answered', { n: c.done }), open: t('{n} open', { n: c.open }) },
  })[c.key];
</script>

<svelte:window onkeydown={(e) => { if (open && e.key === 'Escape') close(); }} />

{#if open}
  <!-- svelte-ignore a11y_click_events_have_key_events -->
  <div class="scene" role="dialog" aria-modal="true" aria-label={t('Cycle {n} has ended', { n: cycle })} tabindex="-1" onclick={close}>
    <div class="cut-title" aria-hidden="true">
      <span class="half top">{label}</span>
      <span class="half bottom">{label}</span>
      <span class="slash"></span>
    </div>

    <div class="what">
      <p class="eyebrow">{t('Super Cut')}</p>
      <h2>{t('Cycle {n} has ended', { n: cycle })}</h2>
      {#if cards.length}
        <ul class="stats">
          {#each cards as c, i (c.key)}
            {@const s = said(c)}
            <li class="stat {c.key}" style="--i: {i}; --share: {c.share}" aria-label="{s.name}: {s.done}, {s.open}">
              <span class="art"><Icon of={ICON[c.key]} tint size="2.6rem" /></span>
              <span class="num"><b>{c.done}</b><small>/ {c.total}</small></span>
              <span class="label">{s.name}</span>
              <span class="bar" aria-hidden="true"><span class="fill"></span></span>
              <span class="legend"><span class="done">{s.done}</span><span class="open">{s.open}</span></span>
            </li>
          {/each}
        </ul>
      {/if}
    </div>

    <div class="cool">
      <Icon of="cooldown-1" tint size="3rem" />
      <div class="cool-text">
        <p class="cool-title">{t('Cooldown is in')}</p>
        <p class="faint">{cooldownWeeks === 1 ? t('1 week to fix, explore and shape what comes next.') : t('{n} weeks to fix, explore and shape what comes next.', { n: cooldownWeeks })}</p>
      </div>
      <button type="button" class="chill" onclick={(e) => { e.stopPropagation(); close(); }}>
        <SnowflakeIcon size={18} strokeWidth={2.25} aria-hidden="true" />{t('Into the cooldown')}
      </button>
    </div>
  </div>
{/if}

<style>
  .scene {
    position: fixed;
    inset: 0;
    z-index: calc(var(--z-toast) - 1); /* over the HUD and its theme button; toasts still on top */
    display: grid;
    place-items: center;
    align-content: safe center;
    gap: 1.2rem;
    padding: 1.5rem 1rem;
    overflow: hidden auto;
    background: rgb(6 10 20 / 0.78);
    backdrop-filter: blur(10px);
    color: #f8fafc;
    text-align: center;
    animation: fade-in 0.4s ease-out both;
  }
  .scene :global(.faint) { color: rgb(226 232 240 / 0.72); }

  /* The cycle's name, cut: two copies, each clipped to one side of the slash,
     that drift apart once the light has passed. */
  .cut-title { position: relative; display: grid; font-family: var(--font-display); font-size: clamp(2.6rem, 9vw, 5.5rem); line-height: 1; }
  .half { grid-area: 1 / 1; white-space: nowrap; animation-duration: 1.4s; animation-delay: 0.95s; animation-fill-mode: both; animation-timing-function: cubic-bezier(0.2, 0.8, 0.3, 1); }
  .half.top { clip-path: polygon(0 0, 100% 0, 100% 38%, 0 62%); animation-name: drift-up; }
  .half.bottom { clip-path: polygon(0 62%, 100% 38%, 100% 100%, 0 100%); animation-name: drift-down; }
  .slash {
    position: absolute; left: -30%; right: -30%; top: 50%; height: 3px;
    background: linear-gradient(90deg, transparent, #fff 20%, #fdba74 60%, transparent);
    box-shadow: 0 0 18px 4px rgb(251 146 60 / 0.7);
    transform: rotate(-12deg) scaleX(0); transform-origin: left center;
    animation: slash 0.9s cubic-bezier(0.7, 0, 0.3, 1) 0.45s both;
  }
  @keyframes slash {
    0% { transform: rotate(-12deg) scaleX(0); opacity: 1; }
    55% { transform: rotate(-12deg) scaleX(1); opacity: 1; }
    100% { transform: rotate(-12deg) scaleX(1); opacity: 0; }
  }
  @keyframes drift-up { to { transform: translate(-0.12em, -0.14em) rotate(-2.5deg); opacity: 0.28; } }
  @keyframes drift-down { to { transform: translate(0.12em, 0.14em) rotate(2.5deg); opacity: 0.28; } }

  .what { display: grid; gap: 0.5rem; justify-items: center; max-width: 40rem; animation: rise 0.6s ease-out 1.5s both; }
  .eyebrow { margin: 0; font-size: 0.78rem; font-weight: 800; letter-spacing: 0.18em; text-transform: uppercase; color: #fdba74; }
  h2 { margin: 0; font-family: var(--font-display); font-size: clamp(1.6rem, 4vw, 2.3rem); font-weight: 400; }
  .what p { margin: 0; }

  /* How it ended: four cards, each its 3D object, done of total, and a bar
     of done against open that fills after the cut. */
  .stats { display: grid; grid-template-columns: repeat(4, minmax(0, 11.5rem)); justify-content: center; gap: 0.6rem; margin: 0.6rem 0 0.2rem; padding: 0; list-style: none; }
  .stat {
    --tone: 251 191 36;
    display: grid; grid-template-columns: minmax(0, 1fr); grid-template-rows: auto auto 1fr auto auto;
    justify-items: center; gap: 0.2rem; min-width: 0; padding: 0.7rem 0.7rem 0.65rem;
    border: 1px solid rgb(var(--tone) / 0.28); border-radius: 18px;
    background: radial-gradient(120% 90% at 50% 0%, rgb(var(--tone) / 0.16), rgb(255 255 255 / 0.03) 70%);
    animation: drop 0.55s cubic-bezier(0.2, 0.8, 0.3, 1.2) both; animation-delay: calc(1.75s + var(--i) * 110ms);
  }
  .stat.bubbles { --tone: 251 146 60; }
  .stat.threads { --tone: 244 114 182; }
  .stat.grills { --tone: 167 139 250; }
  .art { filter: drop-shadow(0 8px 12px rgb(0 0 0 / 0.35)); animation: pop 0.6s cubic-bezier(0.2, 0.8, 0.3, 1.5) both; animation-delay: calc(1.85s + var(--i) * 110ms); }
  .num { display: inline-flex; align-items: baseline; gap: 0.2rem; font-variant-numeric: tabular-nums; }
  .num b { font-family: var(--font-display); font-size: 1.75rem; font-weight: 400; line-height: 1; color: rgb(var(--tone)); }
  .num small { font-size: 0.8rem; opacity: 0.6; }
  .label { max-width: 100%; font-size: 0.68rem; font-weight: 800; letter-spacing: 0.08em; line-height: 1.25; text-transform: uppercase; opacity: 0.8; text-wrap: balance; }
  .bar { width: 100%; height: 6px; border-radius: 999px; background: rgb(255 255 255 / 0.1); overflow: hidden; margin-top: 0.2rem; }
  .fill { display: block; height: 100%; width: calc(var(--share) * 100%); border-radius: inherit;
    background: linear-gradient(90deg, rgb(var(--tone) / 0.7), rgb(var(--tone)));
    box-shadow: 0 0 10px rgb(var(--tone) / 0.6);
    transform-origin: left; animation: fill 0.9s cubic-bezier(0.2, 0.8, 0.3, 1) both; animation-delay: calc(2.05s + var(--i) * 110ms); }
  .legend { display: grid; justify-items: center; max-width: 100%; font-size: 0.7rem; line-height: 1.35; white-space: nowrap; }
  .legend .done { color: rgb(var(--tone)); font-weight: 700; }
  .legend .open { opacity: 0.6; }
  @keyframes pop { from { opacity: 0; transform: scale(0.4) rotate(-12deg); } }
  @keyframes fill { from { transform: scaleX(0); } }
  @media (max-width: 40rem) { .stats { grid-template-columns: repeat(2, minmax(0, 11.5rem)); } }

  .cool {
    position: relative; display: flex; align-items: center; gap: 1rem; text-align: left; max-width: 40rem; padding: 0.9rem 1.2rem;
    border-radius: 22px; background: linear-gradient(180deg, rgb(125 211 252 / 0.16), rgb(165 180 252 / 0.08));
    border: 1px solid rgb(125 211 252 / 0.3);
    box-shadow: 0 0 60px rgb(125 211 252 / 0.18);
    animation: rise 0.8s ease-out 3s both;
  }
  .cool p { margin: 0; }
  .cool-text { display: grid; gap: 0.15rem; }
  .cool-title { font-family: var(--font-display); font-size: 1.45rem; color: #e0f2fe; }
  /* The way out, in the cooldown's own material: ice, a snowflake, frost. */
  .chill {
    flex: none; display: inline-flex; align-items: center; gap: 0.5rem; padding: 0.6rem 1.15rem;
    border: 1px solid rgb(224 242 254 / 0.7); border-radius: 999px;
    background: linear-gradient(180deg, #e0f2fe 0%, #7dd3fc 55%, #38bdf8 100%);
    color: #0c4a6e; font-weight: 700; font-size: 0.95rem;
    box-shadow: inset 0 1px 0 rgb(255 255 255 / 0.85), inset 0 -2px 6px rgb(14 116 144 / 0.25), 0 0 22px rgb(125 211 252 / 0.45);
    transition: transform 0.15s ease, box-shadow 0.15s ease;
  }
  .chill:hover { transform: translateY(-1px); box-shadow: inset 0 1px 0 rgb(255 255 255 / 0.9), inset 0 -2px 6px rgb(14 116 144 / 0.25), 0 0 32px rgb(125 211 252 / 0.7); }
  .chill:hover :global(svg) { transform: rotate(60deg); }
  .chill :global(svg) { transition: transform 0.4s cubic-bezier(0.2, 0.8, 0.3, 1); }
  .chill:focus-visible { outline: 2px solid #e0f2fe; outline-offset: 3px; }
  @media (prefers-reduced-motion: reduce) { .chill, .chill :global(svg) { transition: none; } .chill:hover :global(svg) { transform: none; } }
  @media (max-width: 40rem) { .cool { flex-direction: column; text-align: center; } }
  /* Frost rising from the bottom of the screen as the cooldown comes in. */
  .scene::after {
    content: ''; position: absolute; inset: auto 0 0 0; height: 45%; pointer-events: none;
    background: linear-gradient(0deg, rgb(125 211 252 / 0.22), transparent);
    transform-origin: bottom; animation: frost 1.2s ease-out 2.8s both;
  }

  @keyframes fade-in { from { opacity: 0; } }
  @keyframes rise { from { opacity: 0; transform: translateY(14px); } }
  @keyframes drop { from { opacity: 0; transform: translateY(-10px) scale(0.92); } }
  @keyframes frost { from { transform: scaleY(0); opacity: 0; } }

  @media (prefers-reduced-motion: reduce) {
    .slash { display: none; }
    .half { animation: none; }
    .half.top, .half.bottom { opacity: 0.4; }
    .what, .cool, .stat, .art, .scene::after { animation: fade-in 0.4s ease-out both; }
    .fill { animation: none; }
  }
</style>
