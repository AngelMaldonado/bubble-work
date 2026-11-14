<script lang="ts" module>
  /** Who has this, for the avatar row. */
  export type CardPerson = { id: string; name: string; avatar?: string };
</script>

<script lang="ts">
  // ONE card, for the kanban and for the sequence.
  //
  // It lived inside `Kanban.svelte` and the sequence drew its own, similar but
  // not equal: different type, different footer, the priority elsewhere. Two
  // cards for the same thing end up diverging, and the one left behind is the
  // one nobody looks at — so it is a component, and both screens ask for it.
  //
  // What changes between them is not the card: it is what data the row has
  // behind it. A module knows how many pieces it holds and a thread does not;
  // a thread knows who has it. Each field is drawn if present and silent if
  // not, which is what lets it be a single card.
  import SpoolIcon from '@lucide/svelte/icons/spool';
  import SproutIcon from '@lucide/svelte/icons/sprout';
  import type { Snippet } from 'svelte';
  import { ago, when } from '../lib/when';
  import type { Card } from '../lib/cards';
  import { i18n, t } from '../lib/i18n';

  let {
    card,
    people = [],
    lifting = false,
    onopen,
    ondelete,
    footer,
    attach,
  }: {
    card: Card;
    /** who has it. The kanban does not pass them; the sequence does — in a line
     *  of execution, "whose is this" is asked on every row. */
    people?: CardPerson[];
    /** being dragged: it dims in place while it travels */
    lifting?: boolean;
    onopen?: () => void;
    ondelete?: () => void;
    /** Verbs of whoever draws it —finish, mark reviewed—, INSIDE the card and
     *  under its content. Inside because they are its own: loose underneath
     *  they read as the list's. Outside the button that opens it, because a
     *  button cannot contain another. */
    footer?: Snippet;
    /** the drag hook, set by whoever knows where it can go */
    attach?: (el: HTMLElement) => void | (() => void);
  } = $props();

  /** The card says the date the way a person does; the value stays ISO. */
  const dayFmt = new Intl.DateTimeFormat(i18n.lang === 'es' ? 'es-MX' : 'en-US', { day: 'numeric', month: 'short' });
  function shortDate(iso: string): string {
    const d = new Date(iso + 'T00:00:00');
    return Number.isNaN(d.getTime()) ? iso : dayFmt.format(d);
  }

  /** The day it was born, for the tooltip — where "3 months ago" is not enough. */
  const bornFmt = new Intl.DateTimeFormat(i18n.lang === 'es' ? 'es-MX' : 'en-US', { day: 'numeric', month: 'short', year: 'numeric' });
  function bornOn(iso: string): string {
    const ms = when(iso);
    return Number.isNaN(ms) ? iso : bornFmt.format(new Date(ms));
  }
</script>

<article class="card" class:lifting {@attach (el) => attach?.(el)}>
  <button class="open" onclick={onopen}>
    <!-- Project and title on the SAME line, project first: on a board that
         crosses the department it is what places the card, and it is read
         before the name because that is the order it is used in. On its own
         line it ate a third of each card's height.
         The row leaves 24px free on the right: the × appears there, and without
         the gap it falls on the words. Reserved, not shifted on hover, so
         nothing moves under the pointer. -->
    <span class="head">
      {#if card.where}<span class="where">{card.where}</span>{/if}
      <!-- One line, full name in the tooltip: every card is the same height,
           and a list of cards of different heights can no longer be scanned at
           a glance. -->
      <span class="ttl" title={card.title}>{card.title}</span>
    </span>
    <span class="meta">
      {#if card.prio}<span class="prio-chip prio-{card.prio}">{card.prio}</span>{/if}
      {#if card.objName}
        <span class="obj" title={t('Objective: {name}', { name: card.objName })}>{card.objName}</span>
      {:else if card.obj}
        <span class="obj">O{card.obj}</span>
      {/if}
      {#if card.due}<span class="due">{shortDate(card.due)}</span>{/if}
    </span>

    {#if people.length}
      <span class="people">
        {#each people as p (p.id)}
          <span class="avatar" title={p.name}>
            {#if p.avatar}
              <img src={p.avatar} alt={p.name} />
            {:else}
              {(p.name || '?').slice(0, 1).toUpperCase()}
            {/if}
          </span>
        {/each}
      </span>
    {/if}

    <!-- The footer: the size of this — how much it spans and how long it has been around. -->
    {#if card.pieces || card.born}
      <span class="foot">
        {#if card.pieces}
          <span class="pieces" title={card.pieces === 1 ? t('1 thread inside') : t('{n} threads inside', { n: card.pieces })}>
            <SpoolIcon class="size-3" aria-hidden="true" />{card.pieces}
          </span>
        {/if}
        {#if card.born}
          <!-- Since it was born, not since the last evidence: that is the
               board's heat, and here the question is different — how long this
               has been in the plan. -->
          <span class="age" title={t('Created on {date}', { date: bornOn(card.born) })}>
            <SproutIcon class="size-3" aria-hidden="true" />{ago(card.born)}
          </span>
        {/if}
      </span>
    {/if}
  </button>

  {#if footer}
    <div class="actions">{@render footer()}</div>
  {/if}

  {#if ondelete}
    <!-- OUTSIDE the card's button: a delete you can hit while aiming to open
         something is a delete nobody trusts. -->
    <button
      class="x"
      aria-label={t('delete "{title}"', { title: card.title })}
      title={t('delete card')}
      onclick={(e) => {
        e.stopPropagation();
        ondelete();
      }}>×</button>
  {/if}
</article>

<style>
  .card {
    position: relative;
    border: 1px solid var(--line);
    border-radius: 10px;
    background: var(--surface-solid);
    box-shadow: 0 1px 2px var(--shadow);
  }
  /* Shown while the card is in use —hovered or focused within—. A × per card,
     always visible, is a column of invitations to throw work away. */
  .x {
    position: absolute;
    top: 0.25rem;
    right: 0.25rem;
    display: grid;
    place-content: center;
    width: 20px;
    height: 20px;
    border-radius: 6px;
    color: var(--faint);
    font-size: 0.95rem;
    line-height: 1;
    opacity: 0;
    transition: opacity 0.12s ease;
  }
  .card:hover .x,
  .card:focus-within .x { opacity: 1; }
  .x:hover { background: var(--hover); color: var(--color-error-500); }
  .card.lifting { opacity: 0.4; }
  .open {
    display: block;
    width: 100%;
    padding: 0.55rem 0.6rem;
    text-align: left;
    background: transparent;
  }
  .card:hover { border-color: color-mix(in oklab, var(--accent) 40%, transparent); }
  /* The card's verbs: right-aligned, under its content and with the same
     margin. */
  .actions {
    display: flex;
    justify-content: flex-end;
    gap: 0.3rem;
    padding: 0 0.6rem 0.5rem;
  }
  .head {
    display: flex;
    align-items: baseline;
    gap: 0.4rem;
    min-width: 0;
    /* The ×'s gap is reserved by the ROW, not the title: with the badge in
       front, either one can reach the right edge. */
    padding-right: 1.4rem;
  }
  .ttl {
    flex: 1 1 auto;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    font-size: 0.86rem;
    line-height: 1.3;
    color: var(--text);
  }
  .meta {
    display: flex;
    align-items: center;
    gap: 0.45rem;
    min-width: 0;
    margin-top: 0.35rem;
    font-size: 0.7rem;
  }
  .obj, .due { color: var(--faint); }
  .due { margin-left: auto; }
  /* The objective truncates rather than pushes: it is free text and real ones
     are sentences, so without `min-width: 0` in the flex it ate the row and
     pushed the priority out. Full text in the tooltip. */
  .obj {
    flex: 0 1 auto;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .pieces {
    flex: none;
    display: inline-flex;
    align-items: center;
    gap: 0.2rem;
    color: var(--faint);
  }

  .people { display: flex; margin-top: 0.4rem; }
  .avatar {
    display: grid;
    place-content: center;
    width: 20px;
    height: 20px;
    margin-left: -5px;
    border: 1px solid var(--surface-solid);
    border-radius: 999px;
    overflow: hidden;
    background: var(--hover);
    color: var(--muted);
    font-size: 0.6rem;
    font-weight: 700;
  }
  .avatar:first-child { margin-left: 0; }
  .avatar img { width: 100%; height: 100%; object-fit: cover; }

  /* The footer: age on the left, project on the right, on the same line. */
  .foot {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    margin-top: 0.4rem;
    font-size: 0.64rem;
  }
  .age {
    flex: none;
    display: inline-flex;
    align-items: center;
    gap: 0.2rem;
    color: var(--faint);
  }
  /* Which project it belongs to: a badge before the title, on its line. Never
     more than a third of the row — it places the card, it is not what the card
     says—, and a long project name truncates before pushing the name out. */
  .where {
    flex: 0 1 auto;
    min-width: 2.5rem;
    max-width: 33%;
    padding: 0.05rem 0.45rem;
    border-radius: 999px;
    background: var(--hover);
    color: var(--muted);
    font-size: 0.64rem;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
</style>
