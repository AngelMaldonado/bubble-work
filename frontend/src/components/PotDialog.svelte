<script lang="ts">
  /**
   * A pot of the betting table, opened: the bets placed on one cycle and how
   * each is going. For the cycle in play: each bet's heat (its bubble's band),
   * its threads by state, and the time it has used of its appetite (a small
   * batch has two weeks from the start; a big one, the cycle). For the next
   * cycle: the bets are placed but not dealt yet; time does not count, and
   * what shows is whether their owners have broken them down.
   *
   * Read from the project boards, the same answer the board draws: nothing
   * here is stored.
   */
  import { Dialog, Portal } from '@skeletonlabs/skeleton-svelte';
  import Icon from './Icon.svelte';
  import FileTextIcon from '@lucide/svelte/icons/file-text';
  import type { IconName } from '../lib/icons';
  import { api, type BubbleHeat, type CyclePeriod, type Pitch, type ThreadHeat, type Workspace } from '../lib/api';
  import { bandFace, bandName } from '../lib/bands';
  import { i18n, t } from '../lib/i18n';
  import { rankOf, suitName, suitOf } from '../lib/suits';
  import { appetiteUsed, workCount } from '../lib/betting';

  let { when, cycle, bets, workspaces, onclose, onread, onopenbubble, onunbet }: {
    /** the cycle in play, or the next one (not dealt yet) */
    when: 'current' | 'next';
    cycle: CyclePeriod;
    bets: Pitch[];
    /** the team's projects: where the bets' bubbles live */
    workspaces: Workspace[];
    onclose: () => void;
    onread: (p: Pitch) => void;
    onopenbubble?: (bubble: string) => void;
    /** take a bet back (while its bubble has no threads) */
    onunbet?: (p: Pitch) => Promise<void>;
  } = $props();

  // Taking a bet back asks twice: the first click arms it for a few seconds.
  let armed = $state('');
  let undoing = $state('');
  let undoError = $state('');
  let disarm: ReturnType<typeof setTimeout> | undefined;
  async function takeBack(p: Pitch) {
    if (!onunbet) return;
    if (armed !== p.id) {
      armed = p.id;
      clearTimeout(disarm);
      disarm = setTimeout(() => (armed = ''), 3500);
      return;
    }
    armed = '';
    undoing = p.id;
    undoError = '';
    try {
      await onunbet(p);
    } catch (e) {
      undoError = (e as Error).message;
    } finally {
      undoing = '';
    }
  }

  let bubbles = $state<Record<string, BubbleHeat>>({});
  let threads = $state<Record<string, ThreadHeat[]>>({});
  let loading = $state(true);

  // svelte-ignore state_referenced_locally
  Promise.all(workspaces.map((w) => api.board(w.id).catch(() => null))).then((boards) => {
    const bs: Record<string, BubbleHeat> = {};
    const ts: Record<string, ThreadHeat[]> = {};
    for (const b of boards) {
      if (!b) continue;
      for (const x of b.bubbles) bs[x.id] = x;
      for (const th of b.threads) if (th.bubble) (ts[th.bubble] ??= []).push(th);
    }
    bubbles = bs;
    threads = ts;
    loading = false;
  });

  const DAY = 86_400_000;
  const now = Date.now();
  const start = $derived(new Date(cycle.start).getTime());
  const end = $derived(new Date(cycle.end).getTime());
  const weeks = $derived(Math.max(1, Math.round((end - start) / (7 * DAY))));
  const week = $derived(Math.min(weeks, Math.max(1, Math.floor((now - start) / (7 * DAY)) + 1)));
  const icon = $derived((when === 'current' ? `cycle-${Math.min(8, week)}` : 'cycles') as IconName);
  const left = $derived(Math.max(0, Math.ceil((end - now) / DAY)));
  const startsIn = $derived(Math.max(0, Math.ceil((start - now) / DAY)));
  const clamp = (x: number) => Math.min(1, Math.max(0, x));
  const day = (ms: number) => new Date(ms).toLocaleDateString(i18n.lang, { day: 'numeric', month: 'short', timeZone: 'UTC' });

  /** Its threads by state group: done, in review, started, still to start. */
  const work = (p: Pitch) => workCount((p.bubble ? threads[p.bubble] : undefined) ?? []);
  /** The time used of its appetite: two weeks from the start, or the cycle. */
  const used = (p: Pitch) => appetiteUsed(p.appetite, start, end, now);
  const pct = (x: number) => `${Math.round(x * 100)}%`;
</script>

<Dialog open onOpenChange={(e: { open: boolean }) => { if (!e.open) onclose(); }}>
  <Portal>
    <Dialog.Backdrop class="scrim" style="z-index: var(--z-drawer-scrim)" />
    <Dialog.Positioner class="fixed inset-0 flex items-center justify-center p-4" style="z-index: var(--z-drawer)">
      <Dialog.Content class="pot-dialog {when}">
        <header class="head">
          <Icon of={icon} tint size="2.4rem" />
          <div class="titles">
            <Dialog.Title class="pot-title">{when === 'current' ? t('In play · cycle {n}', { n: cycle.number }) : t('Pot · cycle {n}', { n: cycle.number })}</Dialog.Title>
            <span class="dates">{day(start)} – {day(end - 1)}</span>
          </div>
          <button type="button" class="x" aria-label={t('Close')} onclick={onclose}>✕</button>
        </header>

        {#if when === 'current'}
          <div class="clock">
            <span>{t('week {week} of {weeks}', { week, weeks })} · {left === 1 ? t('1 day left') : t('{n} days left', { n: left })}</span>
            <span class="bar time"><i style="width: {pct(clamp((now - start) / (end - start)))}"></i></span>
          </div>
        {:else}
          <p class="callout">
            <Icon of="cycles" tint size="1.4rem" />
            <span>{t('Not dealt yet: cycle {n} starts on {day}, in {days} days. These bets are placed; their owners can break them down into threads now, and their time starts counting that day.', { n: cycle.number, day: day(start), days: startsIn })}</span>
          </p>
        {/if}

        <ul class="bets">
          {#each bets as p (p.id)}
            {@const w = work(p)}
            {@const b = p.bubble ? bubbles[p.bubble] : undefined}
            <li class="bet" class:over={b?.over_appetite}>
              <span class="mini" data-suit={suitOf(p)} title={suitName(p)}><b>{rankOf(p)}</b><i>{suitOf(p)}</i></span>
              <div class="main">
                <div class="top">
                  <b class="ttl">{p.title}</b>
                  {#if b?.over_appetite}<span class="tag warn">{t('over appetite')}</span>
                  {:else if when === 'current' && b}<span class="tag" title={bandName(b.heat.lifecycle)}>{bandFace(b.heat.lifecycle)} {bandName(b.heat.lifecycle)}</span>{/if}
                </div>
                <span class="who">{p.appetite === 'small' ? t('small batch') : t('big batch')} · {(p.owners ?? []).map((o) => o.name).join(', ')}</span>
                {#if loading}
                  <span class="faint">…</span>
                {:else if !w.total}
                  <span class="faint">{t('not broken down into threads yet')}</span>
                {:else if when === 'current'}
                  <div class="gauge">
                    <span>{t('Threads')}</span>
                    <span class="bar work">
                      <i class="done" style="width: {pct(w.done / w.total)}"></i><i class="review" style="width: {pct(w.review / w.total)}"></i><i class="started" style="width: {pct(w.started / w.total)}"></i>
                    </span>
                    <span class="num">{w.done}/{w.total}</span>
                  </div>
                  <div class="gauge">
                    <span>{t('Time')}</span>
                    <span class="bar time"><i style="width: {pct(used(p))}"></i></span>
                    <span class="num">{pct(used(p))}</span>
                  </div>
                {:else}
                  <span class="faint">{w.total === 1 ? t('1 thread planned') : t('{n} threads planned', { n: w.total })}</span>
                {/if}
              </div>
              <div class="acts">
                <button type="button" class="pbtn" onclick={() => onread(p)}><FileTextIcon class="size-4" /> {t('Read')}</button>
                {#if p.bubble && onopenbubble}<button type="button" class="pbtn gold" onclick={() => onopenbubble?.(p.bubble!)}>{t('Open bubble')}</button>{/if}
                {#if onunbet && !loading && !w.total}
                  <button type="button" class="pbtn undo" class:armed={armed === p.id} disabled={undoing === p.id} onclick={() => takeBack(p)}>
                    {armed === p.id ? t('Sure? Take it back') : t('Take the bet back')}
                  </button>
                {/if}
              </div>
            </li>
          {:else}
            <li class="faint empty">{t('No bets in this pot.')}</li>
          {/each}
        </ul>
        {#if undoError}<p class="undo-err" role="alert">{undoError}</p>{/if}
        {#if when === 'current' && !loading && bets.some((p) => work(p).total)}
          <p class="legend">
            <span><i class="done"></i>{t('done')}</span><span><i class="review"></i>{t('in review')}</span><span><i class="started"></i>{t('started')}</span><span><i></i>{t('to start')}</span>
          </p>
        {/if}
      </Dialog.Content>
    </Dialog.Positioner>
  </Portal>
</Dialog>

<style>
  :global(.pot-dialog) {
    --gold: #f2c14e; --frost: #8fb7ff;
    display: flex; flex-direction: column; gap: 0.8rem; width: min(44rem, 100%); max-height: 88dvh; padding: 1.1rem 1.25rem;
    border-radius: 20px; color: white; box-shadow: 0 30px 60px -20px rgb(0 0 0 / 0.7);
    /* The table's felt, with the app's grain, in its rail. */
    background: var(--noise), radial-gradient(ellipse at 50% 0%, #1f7a4f, color-mix(in oklab, #1f7a4f 60%, #0d3d27) 55%, #0d3d27 100%);
    background-size: 240px 240px, auto;
    background-blend-mode: soft-light, normal;
    border: 10px solid #3b2416;
  }
  /* The next cycle is placed, not dealt: the same felt, its bets dashed and
     its note frosted. */
  .head { display: flex; align-items: center; gap: 0.7rem; }
  .titles { flex: 1; display: grid; }
  :global(.pot-title) { margin: 0; font-family: var(--font-display); font-size: 1.5rem; font-weight: 400; }
  .dates { font-size: 0.8rem; color: rgb(255 255 255 / 0.65); }
  .x { padding: 0.2rem 0.5rem; border: 0; border-radius: 8px; background: rgb(255 255 255 / 0.1); color: white; }
  .clock { display: grid; gap: 0.3rem; font-size: 0.8rem; color: rgb(255 255 255 / 0.75); }
  .callout { display: flex; gap: 0.6rem; align-items: flex-start; margin: 0; padding: 0.7rem 0.8rem; border-radius: 12px; border: 1px solid rgb(255 255 255 / 0.18); background: rgb(0 0 0 / 0.22); font-size: 0.85rem; line-height: 1.45; }
  .bets { display: grid; gap: 0.5rem; margin: 0; padding: 0; list-style: none; overflow-y: auto; }
  .bet { display: grid; grid-template-columns: auto minmax(0, 1fr) auto; gap: 0.75rem; align-items: center; padding: 0.65rem 0.75rem; border-radius: 14px; background: rgb(0 0 0 / 0.25); }
  .bet.over { box-shadow: inset 0 0 0 1px #d9485f; }
  :global(.pot-dialog.next) .bet { background: rgb(0 0 0 / 0.16); border: 1px dashed rgb(255 255 255 / 0.3); }
  .mini { display: grid; justify-items: center; place-content: center; width: 2.6rem; aspect-ratio: 5 / 7; border-radius: 6px; background: linear-gradient(160deg, #fffdf7, #f3ecdc); color: var(--suit); line-height: 1; box-shadow: 0 2px 6px rgb(0 0 0 / 0.35); }
  .mini[data-suit='♥'], .mini[data-suit='♦'] { --suit: #d9485f; }
  .mini[data-suit='♠'], .mini[data-suit='♣'] { --suit: #1d2a44; }
  .mini[data-suit='★'] { --suit: #b8862a; }
  .mini b { font-size: 0.55rem; font-weight: 800; }
  .mini i { font-style: normal; font-size: 1rem; }
  :global(.pot-dialog.next) .mini { opacity: 0.75; }
  .main { display: grid; gap: 0.25rem; min-width: 0; }
  .top { display: flex; align-items: center; gap: 0.5rem; flex-wrap: wrap; }
  .ttl { font-size: 0.95rem; overflow-wrap: anywhere; }
  .tag { padding: 0.05rem 0.5rem; border-radius: 999px; background: rgb(255 255 255 / 0.12); font-size: 0.72rem; font-weight: 700; }
  .tag.warn { background: #d9485f; }
  .who { font-size: 0.75rem; color: rgb(255 255 255 / 0.65); }
  .faint { font-size: 0.78rem; color: rgb(255 255 255 / 0.55); }
  /* Not `.meter`: Skeleton has a global one (a progress bar 8 px tall). */
  .gauge { display: grid; grid-template-columns: 3.6rem minmax(0, 1fr) 2.6rem; gap: 0.5rem; align-items: center; font-size: 0.7rem; color: rgb(255 255 255 / 0.65); }
  .num { text-align: right; font-variant-numeric: tabular-nums; color: white; font-weight: 700; }
  .bar { display: flex; height: 0.45rem; overflow: hidden; border-radius: 999px; background: rgb(255 255 255 / 0.14); }
  .bar i { display: block; height: 100%; }
  .bar.time i { background: var(--gold); }
  .done { background: #3fb97b; }
  .review { background: #9b7cf5; }
  .started { background: #f5a524; }
  .acts { display: grid; gap: 0.3rem; }
  /* On the felt, the table's own buttons: translucent, and gold for the way in. */
  .pbtn {
    display: inline-flex; align-items: center; justify-content: center; gap: 0.4rem; padding: 0.4rem 0.85rem;
    border: 1px solid rgb(255 255 255 / 0.25); border-radius: 10px; background: rgb(0 0 0 / 0.25); color: white;
    font-size: 0.82rem; font-weight: 700; white-space: nowrap; transition: background 0.12s ease, transform 0.12s ease;
  }
  .pbtn:hover { background: rgb(255 255 255 / 0.14); transform: translateY(-1px); }
  .pbtn.gold { border-color: transparent; background: var(--gold); color: #1d1d1d; box-shadow: inset 0 -2px 0 rgb(0 0 0 / 0.2); }
  .pbtn.gold:hover { background: var(--gold); filter: brightness(1.06); }
  .pbtn.undo { background: none; border-color: rgb(255 255 255 / 0.18); color: rgb(255 255 255 / 0.75); font-weight: 600; }
  .pbtn.undo.armed { border-color: #d9485f; background: #d9485f; color: white; }
  .undo-err { margin: 0; font-size: 0.82rem; color: #ffb3bf; }
  .empty { padding: 1rem; text-align: center; }
  .legend { display: flex; gap: 0.9rem; flex-wrap: wrap; margin: 0; font-size: 0.72rem; color: rgb(255 255 255 / 0.65); }
  .legend span { display: inline-flex; align-items: center; gap: 0.3rem; }
  .legend i { width: 0.6rem; height: 0.6rem; border-radius: 3px; background: rgb(255 255 255 / 0.14); }
  /* Each key in its bar's colour: `.legend i` alone outranks `.done`. */
  .legend i.done { background: #3fb97b; }
  .legend i.review { background: #9b7cf5; }
  .legend i.started { background: #f5a524; }
  /* A phone: the card beside the title, on one row; who, the bars and the
     buttons under them, across the whole width. */
  @media (max-width: 34rem) {
    .bet { grid-template-columns: auto minmax(0, 1fr); gap: 0.4rem 0.65rem; }
    .main { display: contents; }
    .mini { grid-row: 1; width: 2.1rem; }
    .top { grid-row: 1; grid-column: 2; align-self: center; }
    .main > :not(.top) { grid-column: 1 / -1; }
    .acts { grid-column: 1 / -1; display: flex; flex-wrap: wrap; justify-content: flex-end; margin-top: 0.2rem; }
  }
</style>
