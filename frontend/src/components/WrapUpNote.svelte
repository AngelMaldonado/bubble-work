<script lang="ts">
  /**
   * The Watcher's wrap-ups, as a sheet of paper at the foot of the sidebar,
   * just above its menu: yours, and for a lead the newest of each team they
   * lead. A new one shows as a tilted sheet with its first lines, half tucked
   * behind the menu's line; reading it (or putting it away) marks it read and
   * it goes, until a newer one comes. The paper changes every day
   * (lib/paper.ts); the same all day long.
   *
   * Read or not is this browser's memory (the newest one's end), not a row:
   * it is a habit of the screen, not a fact of the work.
   */
  import { api, type LeadSummary, type MemberWrapUp } from '../lib/api';
  import { resource } from '../lib/resource.svelte';
  import { teams } from '../lib/teams.svelte';
  import { t, i18n } from '../lib/i18n';
  import { ago, span } from '../lib/when';
  import { PAPERS, dayOf, gistOf, paperOf, type Paper } from '../lib/paper';
  import WrapUpDialog, { type WrapUp } from './WrapUpDialog.svelte';
  import XIcon from '@lucide/svelte/icons/x';
  import { paperDev } from '../lib/paperDev.svelte';

  let { rail = false }: { /** the sidebar is a rail: a small sheet only */ rail?: boolean } = $props();

  const leadsSomething = $derived(teams.list.some((tm) => tm.role === 'lead'));
  const wraps = resource(
    async () => {
      const mine = (await api.watcherMe().catch(() => ({ message: null as MemberWrapUp | null }))).message;
      const leads = leadsSomething ? (await api.watcherLeads().catch(() => ({ summaries: [] as LeadSummary[] }))).summaries : [];
      return { mine, leads };
    },
    { key: () => leadsSomething, every: 300_000, keep: true, initial: { mine: null, leads: [] } },
  );

  const items = $derived<(WrapUp & { end: string })[]>([
    ...(wraps.data.mine
      ? [{ key: 'me', title: t('For you'), when: span(wraps.data.mine.window_start, wraps.data.mine.window_end, i18n.lang), body: wraps.data.mine.body, end: wraps.data.mine.window_end }]
      : []),
    ...wraps.data.leads.map((s) => ({ key: s.team, title: s.team_name, when: span(s.window_start, s.window_end, i18n.lang), body: s.body, end: s.window_end })),
  ]);
  const newest = $derived(items.reduce<string>((a, x) => (x.end > a ? x.end : a), ''));
  const heading = $derived(wraps.data.mine ? t('Your wrap-up') : t('Team wrap-ups'));

  const READ = 'bw.wrapup.read';
  let readUpTo = $state((() => { try { return localStorage.getItem(READ) ?? ''; } catch { return ''; } })());
  const read = $derived(!!newest && readUpTo >= newest);
  function markRead() {
    readUpTo = newest;
    try { localStorage.setItem(READ, newest); } catch { /* this visit only */ }
  }

  // Today's paper; the salt keeps two people from always sharing one. In
  // development the demo panel may force one (lib/paperDev).
  const look = $derived.by(() => {
    const today = paperOf(dayOf(), api.me?.id ?? '');
    const forced = import.meta.env.DEV ? paperDev.paper : '';
    return forced && (PAPERS as readonly string[]).includes(forced) ? { ...today, paper: forced as Paper } : today;
  });
  // ...and show it again, read or not.
  let shownAt = paperDev.shown;
  $effect(() => {
    if (!import.meta.env.DEV || paperDev.shown === shownAt) return;
    shownAt = paperDev.shown;
    readUpTo = '';
    try { localStorage.removeItem(READ); } catch { /* this visit only */ }
  });
  let reading = $state(false);
  function open() {
    reading = true;
    markRead();
  }
</script>

{#if items.length && !read}
  {#if rail}
    <button type="button" class="paper paper-{look.paper} mini" style:--tilt="{look.tilt}deg"
      aria-label={heading} title={`${heading} · ${ago(newest)}`} onclick={open}>
      <span class="dot" aria-hidden="true"></span>
    </button>
  {:else}
    <!-- Tucked behind the menu's line: half the sheet shows; under the
         hand it slides up, over the column, and shows the rest. -->
    <div class="sheet-wrap" style:--tilt="{look.tilt}deg">
      <div class="slide">
        {#if items.length > 1}<span class="paper paper-{look.paper} under" aria-hidden="true"></span>{/if}
        <button type="button" class="paper paper-{look.paper} sheet" onclick={open}>
          <span class="kicker">{t('The Watcher')} · {ago(newest)}</span>
          <span class="title">{heading}</span>
          <span class="gist">{gistOf(items[0].body, 480)}</span>
          <span class="read">{t('Read')} →</span>
        </button>
        <button type="button" class="away" aria-label={t('Put it away')} title={t('Put it away')} onclick={markRead}><XIcon size={13} /></button>
      </div>
    </div>
  {/if}
{/if}

{#if reading}
  <!-- The same sheet, larger: a little less crooked, to read comfortably. -->
  <WrapUpDialog {heading} paper={look.paper} tilt={look.tilt / 2} {items} onclose={() => (reading = false)} />
{/if}

<style>
  /* The sheet has a fixed height (--h) and the wrap shows its top half:
     the rest is below the menu's line, clipped there (and only there: the
     sides and the top stay open, for the tilt, the shadow and the slide).
     Under the hand —or the keyboard— it slides up a half, over the column,
     a little straighter. A second sheet peeks out when there are several. */
  .sheet-wrap {
    --h: 13rem;
    position: relative; z-index: 2; height: calc(var(--h) / 2); margin: 0.9rem 0.15rem 0;
    clip-path: inset(calc(var(--h) * -1) -1.5rem 0 -1.5rem);
  }
  .slide {
    position: absolute; inset: 0 0 auto; height: var(--h);
    transform: rotate(var(--tilt)); transform-origin: 50% 100%;
    transition: transform 0.32s cubic-bezier(0.2, 0.8, 0.3, 1);
  }
  .sheet-wrap:hover .slide, .sheet-wrap:focus-within .slide {
    transform: translateY(calc(var(--h) / -2)) rotate(calc(var(--tilt) / 2));
  }
  .sheet {
    display: flex; flex-direction: column; gap: 0.3rem; width: 100%; height: 100%;
    padding: 0.8rem 0.9rem 0.7rem 1rem; border: 0; border-radius: 3px; text-align: left; cursor: pointer;
  }
  .paper-notebook.sheet { padding-left: 2rem; }
  .paper-postcard.sheet { padding-top: 1rem; }
  .under { position: absolute; inset: 0; height: 100%; border-radius: 3px; transform: rotate(calc(var(--tilt) * -1.6)) translate(3px, 3px); z-index: -1; }
  .kicker { font-size: 0.64rem; font-weight: 800; letter-spacing: 0.12em; text-transform: uppercase; color: var(--faint); }
  .title { font-family: var(--font-display); font-size: 1.15rem; line-height: 1.1; }
  .paper-newsprint .title { font-family: inherit; font-weight: 700; font-size: 1.2rem; border-bottom: 3px double var(--line); padding-bottom: 0.2rem; }
  /* Whole lines only, ending in an ellipsis: as many as the sheet holds
     under its title (the half that shows, then the rest). */
  .gist {
    flex: none; font-size: 0.78rem; line-height: 1.45; color: var(--muted);
    display: -webkit-box; -webkit-line-clamp: 6; line-clamp: 6; -webkit-box-orient: vertical; overflow: hidden;
  }
  .read { flex: none; margin-top: auto; align-self: flex-end; font-size: 0.74rem; font-weight: 800; color: var(--ink); }
  .away {
    position: absolute; top: 0.3rem; right: 0.3rem; display: grid; place-content: center; width: 1.4rem; height: 1.4rem;
    border: 0; border-radius: 999px; background: transparent; color: rgb(0 0 0 / 0.45); opacity: 0; cursor: pointer;
    transition: opacity 0.12s ease;
  }
  .sheet-wrap:hover .away, .sheet-wrap:focus-within .away { opacity: 1; }
  .away:hover { background: rgb(0 0 0 / 0.08); color: rgb(0 0 0 / 0.75); }

  /* In the rail: a small sheet, with a dot: something unread. */
  .mini {
    display: block; width: 2.1rem; height: 2.6rem; margin: 0.5rem auto; border: 0; border-radius: 2px; cursor: pointer;
    transform: rotate(var(--tilt)); transition: transform 0.2s ease;
  }
  .mini:hover { transform: rotate(0deg) scale(1.05); }
  .dot { position: absolute; top: -0.25rem; right: -0.25rem; width: 0.6rem; height: 0.6rem; border-radius: 999px; background: #e5484d; box-shadow: 0 0 0 2px rgb(0 0 0 / 0.25); }

  .sheet:focus-visible, .mini:focus-visible { outline: 2px solid var(--accent); outline-offset: 3px; }
  @media (prefers-reduced-motion: reduce) { .slide, .mini { transition: none; } }
</style>
