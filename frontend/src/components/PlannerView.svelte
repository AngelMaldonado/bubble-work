<script lang="ts">
  import { narrow, hudSlot } from '../lib/viewport.svelte';
  import ChevronLeftIcon from '@lucide/svelte/icons/chevron-left';
  import TeamPick from './TeamPick.svelte';
  import { teams } from '../lib/teams.svelte';
  import Icon from './Icon.svelte';
  import { t } from '../lib/i18n';
  // The planner — the strategic layer, in one screen.
  //
  // One view at a time: inbox, calendar or sequence canvas, picked from the
  // HUD. Objectives and priorities are modals: they are agreed and looked up,
  // they do not compete for the space of the work view.
  //
  // Focused, like a thread or the wiki: no project column, its own way back.
  import { Dialog, Portal, Tooltip } from '@skeletonlabs/skeleton-svelte';
  import PlusIcon from '@lucide/svelte/icons/plus';
  import XIcon from '@lucide/svelte/icons/x';
  import type { Card } from '../lib/cards';
  import InboxPool from './InboxPool.svelte';
  import type { SheetThread } from './CardSheet.svelte';
  import { plannerReturn } from '../lib/filters.svelte';
  import CardSheet from './CardSheet.svelte';
  import DumpMap from './DumpMap.svelte';
  import BettingTable from './BettingTable.svelte';
  import TableToasts from './TableToasts.svelte';
  import { searchDump, shown } from '../lib/dumpMap';
  import { APP_SOURCE, authorsOf, byAuthor, bySource, sourcesOf, UNKNOWN_SENDER } from '../lib/dumpAuthors';
  import PopButton from './PopButton.svelte';
  import FilterPick from './FilterPick.svelte';
  import { api } from '../lib/api';
  import { dropNumbered } from '../lib/planner';
  import InboxSheet, { type Note } from './InboxSheet.svelte';
  import type { Snippet } from 'svelte';
  import PlannerCalendar, { type CalEvent } from './PlannerCalendar.svelte';
  import ThemeToggle from './ThemeToggle.svelte';
  import { limited } from '../lib/limits.svelte';

  // Skeleton ships no CSS for Dialog; its parts are styled with utilities, and
  // this is the shape its own documentation uses.
  const anim =
    'transition transition-discrete opacity-0 translate-y-[100px] ' +
    'starting:data-[state=open]:opacity-0 starting:data-[state=open]:translate-y-[100px] ' +
    'data-[state=open]:opacity-100 data-[state=open]:translate-y-0';

  export type Objective = { n: number; name: string; why: string; share: number };
  export type Priority = [string, string, string, string];

  let {
    workspace = '',
    cards = $bindable([]),
    inbox = $bindable([]),
    peek = null,
    events = [],
    objectives = $bindable([]),
    priorities = $bindable([]),
    priorityMap,
    render,
    onattachcard,
    onattachnote,
    onback,
    onsearch,
    onopencard,
    onmoveevent,
    oncalrange,
    ondeletecard,
    oncapture,
    onpromote,
    onsavenote,
    ondeletenote,
    onpitchnote,
    onlabelsnote,
    onpitchtheme,
    betting = false,
    onopenbubble,
    onaddobjective,
    ondeleteobjective,
    onpatchobjective,
    onpatchcard,
    loadPeople,
    threadsOf,
    canPrioritize = false,
    onthreadpriority,
    onnewthread,
    onopenthread,
    choosePriority = true,
    readonly = false,
    inboxOnly = false,
    startView,
    onview,
    onopenartifact,
    title = t('Planner'),
    onpickevent,
    filterBar,
    cardsAreTasks = false,
    onopendates,
    boardPane,
  }: {
    /** What goes in the board pane. With the sequence feature on, the
     *  execution LINE; without it —or with the inbox picked— this slot stays
     *  empty and the pool of captured notes is drawn. A snippet and not a flag
     *  because whoever holds the data builds what goes inside. */
    boardPane?: Snippet;
    /** Open the department's date editor (meetings, closings). Whoever holds
     *  the data draws it; this screen only puts the button. */
    onopendates?: () => void;
    /** The board's cards are TASKS, not modules. It changes one thing here:
     *  opening a card goes to its thread instead of opening the bubble's sheet,
     *  which belongs to another row and would edit the wrong fields. */
    cardsAreTasks?: boolean;
    /** The filter bar, above the board. Whoever holds the data —projects,
     *  people, objectives— draws it, instead of passing four lists to this
     *  screen to draw. Without it there is no bar: the agenda only looks. */
    filterBar?: Snippet;
    /** Whose plan this is, shown top right. Empty in the real planner: the plan
     *  is the department's, and a project's name up there says it is that
     *  project's — which is exactly what it is not. */
    workspace?: string;
    /** what can be opened: modules or tasks (calendar and sequence) */
    cards?: Card[];
    inbox?: Note[];
    /** Open this note in its sheet, asked from outside the Inbox view. */
    peek?: { note: Note; at: number } | null;
    events?: CalEvent[];
    objectives?: Objective[];
    priorities?: Priority[];
    priorityMap?: { cols: string[]; rows: string[][] };
    /** markdown → html; the server in the real app */
    /** markdown → html. With the card, when there is one: its images live in
     *  the bubble's workspace and only resolve there. */
    render?: (md: string, card?: Card | null) => string | Promise<string>;
    /** save an image pasted into a card — to its workspace's `assets/` */
    onattachcard?: (card: Card, file: File) => Promise<{ path: string } | null | void>;
    /** save an image pasted into a note — in the note itself, which has no
     *  workspace */
    onattachnote?: (noteId: string, file: File) => Promise<{ path: string } | null | void>;
    onback?: () => void;
    onsearch?: () => void;
    onopencard?: (card: Card) => void;
    /** an event dragged to another day — the thread's due date */
    onmoveevent?: (id: string, day: string) => void;
    oncalrange?: (from: string, to: string) => void;
    ondeletecard?: (cardId: string) => void;
    oncapture?: (text: string) => void;
    onpromote?: (note: Note) => void;
    /** save what was written in an inbox note. Without this, the panel edits
     *  the list's object and nobody sends it to the server. */
    onsavenote?: (id: string, patch: { text: string; body: string }) => void;
    ondeletenote?: (id: string) => void;
    /** shape a pitch from a Dump note (leads) */
    onpitchnote?: (id: string) => void;
    /** a person changed the Dumper's labels of a note */
    onlabelsnote?: () => void;
    /** shape a pitch from a whole theme of the Dump (leads) */
    onpitchtheme?: (theme: string) => void;
    /** the betting table's tab: a lead of a team that works with it */
    betting?: boolean;
    /** open a bet's bubble, from the betting table */
    onopenbubble?: (bubble: string) => void;
    onaddobjective?: (name: string) => void;
    ondeleteobjective?: (n: number) => void;
    /** an objective edited in place — its name, or the outcome it claims */
    onpatchobjective?: (n: number, fields: { name?: string; outcome?: string }) => void;
    onpatchcard?: (id: string, fields: Record<string, unknown>) => void;
    /** the roster of a card's project, to give it owners */
    loadPeople?: (card: Card) => Promise<{ id: string; name: string; avatar?: string }[]>;
    /** a bubble's threads, for the other face of its card */
    threadsOf?: (card: Card) => SheetThread[];
    canPrioritize?: boolean;
    onthreadpriority?: (threadId: string, priority: string) => void;
    onnewthread?: (card: Card, name: string) => void | Promise<void>;
    /** open a thread full screen. First, this screen notes where to come
     *  back to: the card, on its threads face, and the list's scroll. */
    onopenthread?: (threadId: string) => void;
    /** passed through to the card sheet — see there */
    choosePriority?: boolean;
    /** The same screen for somebody who does not run the plan: only the
     *  calendar, nothing draggable, and no verbs that write. The objectives,
     *  the inbox and the kanban of the whole department are the lead's; the
     *  DATES are somebody's week, and the person whose week it is should be
     *  able to look at it in the same place. */
    readonly?: boolean;
    inboxOnly?: boolean;
    /** the tab it opens on (the Dump tile opens the Dump), over the remembered one */
    startView?: 'inbox' | 'cal' | 'sequence' | 'betting';
    /** the tab changed: the address follows (/dump for the Dump, /planner else) */
    onview?: (v: 'inbox' | 'cal' | 'sequence' | 'betting') => void;
    onopenartifact?: (id: string) => void;
    title?: string;
    /** where a click on an event goes when nothing here may be edited */
    onpickevent?: (id: string) => void;
  } = $props();

  // ONE view at a time, picked bottom right: the inbox (what was captured,
  // floating), the calendar or the sequence. They used to be panes switched on
  // together that shared the width; with the kanban gone, each wants the whole
  // screen, and keeping them together split little space among three things
  // nobody looks at at once.
  //
  // Remembered per browser: it is a work habit, not a setting.
  type View = 'inbox' | 'cal' | 'sequence' | 'betting';
  const VIEW = 'bubble.planner.view';
  // svelte-ignore state_referenced_locally
  let view = $state<View>(
    startView ?? (readonly
      ? 'inbox'
      : (() => {
          try {
            const v = localStorage.getItem(VIEW);
            return v === 'cal' || v === 'sequence' || v === 'betting' ? v : 'inbox';
          } catch {
            return 'inbox';
          }
        })()),
  );
  // Arriving through the Dump tile opens the Dump, whatever tab was last.
  $effect(() => {
    if (startView) view = startView;
  });
  // The sequence shows only where the caller gives its pane.
  const shownView = $derived<View>(
    inboxOnly || (view === 'sequence' && !boardPane) || (view === 'betting' && !betting) ? 'inbox' : view,
  );
  $effect(() => {
    if (readonly) return;
    try {
      localStorage.setItem(VIEW, view);
    } catch {
      // not being able to remember it does not block the change
    }
  });

  // The card being read. It is the SAME object the board holds, not a copy, so
  // editing the sheet moves the board underneath it — which is the point.
  let open = $state<Card | null>(null);
  let cardOpen = $state(false);
  let cardFace = $state<'plan' | 'hilos'>('plan');
  let backScroll = $state(0);

  // Opening a thread from the card goes to another screen; coming back has to
  // bring back the same card, on its threads face and with the list where it
  // was. It is noted before leaving and consumed on return.
  function openThread(card: Card, t: SheetThread, scroll: number) {
    plannerReturn.set({ card: card.id, face: 'hilos', scroll });
    onopenthread?.(t.id);
  }
  $effect(() => {
    const back = plannerReturn.peek();
    if (!back || !cards.some((x) => x.id === back.card)) return;
    plannerReturn.clear();
    openById(back.card, back.face, back.scroll);
  });

  // Keep the open card in step with the server.
  //
  // Every edit here goes out and comes back: the write lands, the board is
  // asked again, and `columns` is rebuilt from the answer. The sheet is holding
  // the OLD object, so without this a priority you just set showed up on the
  // board behind and not in the card in front of you.
  //
  // What is not refreshed is text being typed. Replacing the whole card mid-word
  // put the server's title back into the field and the rename that followed
  // saved the old name — measured, and the reason this is a merge rather than an
  // assignment. `writing` is the sheet saying so.
  let writing = $state(false);
  $effect(() => {
    if (!open) return;
    const fresh = cards.find((c) => c.id === open!.id);
    if (!fresh) return;
    for (const k of ['obj', 'prio', 'due', 'impact', 'urgency'] as const) {
      if (open[k] !== fresh[k]) (open as Card)[k] = fresh[k] as never;
    }
    if (writing) return;
    if (open.title !== fresh.title) open.title = fresh.title;
    if (fresh.notes !== undefined && open.notes !== fresh.notes) open.notes = fresh.notes;
  });

  /** Open a card by id — what a click on a calendar event means.
   *
   *  The sheet is opened HERE because this is where it lives: the owner of the
   *  data can fetch a document but it cannot open a dialog that belongs to this
   *  component, which is why the click did nothing at all. */
  function openById(id: string, face: 'plan' | 'hilos' = 'plan', scroll = 0) {
    const card = cards.find((c) => c.id === id);
    if (!card) return;
    cardFace = face;
    backScroll = scroll;
    open = card;
    cardOpen = true;
    onopencard?.(card);
  }

  function dropCard(id: string) {
    if (ondeletecard) return ondeletecard(id);
    cards = cards.filter((c) => c.id !== id);
  }

  // The note being read. Same object the list holds, so editing moves the list.
  let note = $state<Note | null>(null);
  let noteOpen = $state(false);
  // A note asked for from outside (the Sequence bar): the same sheet.
  $effect(() => {
    if (peek) { note = peek.note; noteOpen = true; }
  });

  function promote(n: Note) {
    if (onpromote) {
      noteOpen = false;
      return onpromote(n);
    }
    // No server (the mock): the note becomes a card, with what was written.
    const c: Card = { id: 'k' + Date.now(), title: n.text, notes: n.body };
    cards = [c, ...cards];
    inbox = inbox.filter((x) => x.id !== n.id);
    open = c;
    cardOpen = true;
  }

  let objOpen = $state(false);
  let prioOpen = $state(false);


  function capture(raw: string) {
    const text = raw.trim();
    if (!text) return;
    if (oncapture) return oncapture(text);
    // Straight to the top: what you just typed is what you are still thinking
    // about, and burying it under a week of older notes is how an inbox stops
    // being used.
    inbox = [{ id: 'i' + Date.now(), text, from: t('you'), when: t('now') }, ...inbox];
  }

  // The Dump's toolbar, shared by the map and the pool: search, and "Include
  // faded" (remembered in this browser).
  let dumpQ = $state('');
  let dumpFaded = $state(false);
  try { dumpFaded = localStorage.getItem('bubble.dump.faded') === '1'; } catch { /* private window */ }
  $effect(() => { try { localStorage.setItem('bubble.dump.faded', dumpFaded ? '1' : '0'); } catch { /* ignore */ } });
  const dumpShown = $derived(shown(inbox, dumpFaded));
  // Whose (everyone's, mine, one person's or a sender nobody linked) and by
  // what source (lib/dumpAuthors). For both views, the map and the pool.
  let dumpWho = $state('');
  let dumpSource = $state('');
  const me = $derived(api.me?.id ?? '');
  const dumpPeople = $derived(authorsOf(inbox, me));
  const dumpSources = $derived(sourcesOf(inbox));
  const narrowed = <N extends { by?: string; unknown?: boolean; source?: string }>(list: N[]) =>
    bySource(byAuthor(list, dumpWho, me), dumpSource);
  const inboxWho = $derived(narrowed(inbox));
  const poolNotes = $derived(searchDump(narrowed(dumpShown.visible), dumpQ));
  const whoItems = $derived([
    { value: 'mine', label: t('Mine') },
    ...dumpPeople.map((p) => ({
      value: p.id,
      label: `${p.id === UNKNOWN_SENDER ? t('WhatsApp, number not linked') : p.name || t('somebody')} (${p.n})`,
    })),
  ]);
  const sourceName = (id: string) =>
    id === APP_SOURCE ? t('In the app') : id === 'whatsapp' ? 'WhatsApp' : id.charAt(0).toUpperCase() + id.slice(1);
  const sourceItems = $derived(dumpSources.map((s) => ({ value: s.id, label: `${sourceName(s.id)} (${s.n})` })));

  // The Dump as a map of themes, or as the floating pool: remembered here.
  let dumpView = $state<'map' | 'pool'>('map');
  try { if (localStorage.getItem('bubble.dump.view') === 'pool') dumpView = 'pool'; } catch { /* private window */ }
  function setDumpView(v: 'map' | 'pool') {
    dumpView = v;
    try { localStorage.setItem('bubble.dump.view', v); } catch { /* ignore */ }
  }

  const views = $derived(
    inboxOnly
      ? []
      : [
          { k: 'inbox' as const, face: '🗃', label: 'Dump' },
          { k: 'cal' as const, face: '🗓', label: t('Calendar') },
          // Shape Up's table, where the team works with it: pitches, bets, passes.
          ...(betting ? [{ k: 'betting' as const, face: 'chips', label: t('Betting table') }] : []),
          ...(boardPane ? [{ k: 'sequence' as const, face: '🧭', label: t('Sequence') }] : []),
        ],
  );
  const opens = $derived(
    readonly
      ? [{ k: 'search', face: '🔍', label: t('Search · ⌘K'), go: onsearch }]
      : [
          { k: 'obj', face: '🎯', label: t('Objectives'), go: () => (objOpen = true) },
          { k: 'prio', face: '🔢', label: t('Priorities'), go: () => (prioOpen = true) },
          // What happens on a date and is not work. Only if whoever holds this
          // screen can write it: the agenda looks and does not write.
          ...(onopendates ? [{ k: 'dates', face: '📅', label: t('Dates'), go: onopendates }] : []),
          { k: 'search', face: '🔍', label: t('Search · ⌘K'), go: onsearch },
        ],
  );

  function addObjective() {
    if (onaddobjective) return onaddobjective(t('New objective'));
    objectives = [
      ...objectives,
      { n: objectives.length + 1, name: t('New objective'), why: '', share: 0 },
    ];
  }
  function dropObjective(n: number) {
    if (ondeleteobjective) return ondeleteobjective(n);
    // Renumbered on removal: the number IS the priority order, so a gap in it
    // would be a claim nobody made.
    objectives = dropNumbered(objectives, n);
  }
  function addPriority() {
    priorities = [...priorities, ['P' + (priorities.length + 1), '', '', '']];
  }
</script>

<!-- The Dump's search and "Include faded": in its toolbar on a desktop, in the
     filters' sheet on a phone. -->
{#snippet dumpSearch()}
  <span class="pill search"><Icon of="search" size="1rem" /><input bind:value={dumpQ} placeholder={t('Search the Dump…')} aria-label={t('Search the Dump')} /></span>
{/snippet}
{#snippet dumpFadedToggle()}
  <label class="pill toggle"><input type="checkbox" bind:checked={dumpFaded} /> {t('Include faded')}{#if !dumpFaded && dumpShown.hidden} <span class="faint">({dumpShown.hidden})</span>{/if}</label>
{/snippet}

<div class="screen" class:full-canvas={shownView === 'sequence'} class:under-header={shownView === 'inbox'} aria-label={t('planner')}>
  <div class="topbar page-top">
    <!-- A real link, intercepted: a plain click is handled by the app,
         ⌘/ctrl/middle is left to the browser, and if the handler did not run,
         the `href` navigates anyway. -->
    <button class="back" onclick={onback} aria-label={t('back to the board')}>
      <span class="back-text"><span aria-hidden="true">←</span> board</span><ChevronLeftIcon class="back-chev" aria-hidden="true" />
    </button>
    <h2 class="ttl">{title}</h2>

    {#if workspace}<span class="ws">{workspace}</span>{/if}
    <!-- There is no sidebar here, so the team is shown —and changed— in the
         top bar. In "All teams" the planner shows every shared team, and the
         pick says where what is created here goes. -->
    {#if teams.viewing}
      <span class="team all-teams">
        <b>{t('All teams')}</b>
        {#if !readonly}
          <span class="muted">{t('new items go to')}</span>
          <TeamPick teams={teams.sharedTeams} value={teams.current} label={t('Team for new items')} onchange={(id) => teams.pick(id)} />
        {/if}
      </span>
    {:else if teams.list.length > 1}
      <span class="team"><TeamPick teams={teams.list} value={teams.current} label={t('Planner team')} onchange={(id) => teams.set(id)} /></span>
    {/if}
  </div>

  <div class="panes">
    {#if shownView === 'inbox'}
      <section class="pane board inbox" class:map={dumpView === 'map'}>
        <!-- One toolbar for both views, centred in the same place: switching
             between Map and Pool moves nothing. -->
        <div class="dump-tools">
          <div class="dump-switch pill" role="radiogroup" aria-label={t('How the Dump is drawn')}>
            {#each [['map', t('Map')], ['pool', t('Pool')]] as [k, label] (k)}
              <button type="button" role="radio" aria-checked={dumpView === k} class:on={dumpView === k} onclick={() => setDumpView(k as 'map' | 'pool')}>{label}</button>
            {/each}
          </div>
          {#if !narrow.on}{@render dumpSearch()}{/if}
          <!-- The board's filter button: whose and where from, with the app's dropdowns. -->
          <PopButton label={t('Dump filters')} active={!!dumpWho || !!dumpSource}
            badge={dumpWho || dumpSource ? poolNotes.length : ''}>
            {#snippet children()}
              <div class="dump-filters" role="dialog" aria-label={t('Dump filters')}>
                {#if narrow.on}{@render dumpSearch()}{@render dumpFadedToggle()}{/if}
                <span class="df-field">
                  <span class="df-name">{t('Whose')}</span>
                  <FilterPick items={whoItems} bind:value={dumpWho} any={t('Everyone')} label={t('Whose')} portal={false} />
                </span>
                <span class="df-field">
                  <span class="df-name">{t('Source')}</span>
                  <FilterPick items={sourceItems} bind:value={dumpSource} any={t('Any source')} label={t('Source')} portal={false} />
                </span>
                {#if dumpWho || dumpSource}
                  <button class="df-clear" onclick={() => { dumpWho = ''; dumpSource = ''; }}>{t('Clear filters')}</button>
                {/if}
              </div>
            {/snippet}
          </PopButton>
          {#if !narrow.on}{@render dumpFadedToggle()}{/if}
        </div>
        {#if dumpView === 'map'}
          <!-- The whole screen: the map runs under the blurred header. -->
          <DumpMap notes={inboxWho} global={teams.global} q={dumpQ} faded={dumpFaded}
            teams={readonly ? (teams.viewing ? teams.sharedTeams.map((tm) => tm.id) : [teams.current]) : teams.ledTeams}
            lead={!readonly && teams.leadsHere}
            onopen={(n) => { note = n; noteOpen = true; }}
            onchanged={onlabelsnote} onpitch={onpitchtheme} />
        {:else}
          <div class="board-wrap">
            <InboxPool notes={poolNotes} {readonly} onopen={(n) => { note = n; noteOpen = true; }} />
          </div>
        {/if}
      </section>
    {:else if shownView === 'cal'}
      <section class="pane cal">
        <PlannerCalendar
          {events}
          onrange={oncalrange}
          {readonly}
          onmove={readonly ? undefined : onmoveevent}
          onpick={readonly ? onpickevent : openById} />
      </section>
    {:else if shownView === 'betting'}
      <!-- One table per team this lead leads in view (in "All teams", each). -->
      <section class="pane betting">
        {#each teams.ledTeams.map((id) => teams.list.find((tm) => tm.id === id)).filter((tm) => !!tm) as tm (tm!.id)}
          <BettingTable team={tm!} named={teams.ledTeams.length > 1} {onopenbubble} />
        {/each}
        <TableToasts />
      </section>
    {:else if boardPane}
      <section class="pane board">{@render boardPane()}</section>
    {/if}
  </div>
</div>

<!-- The HUD: the panes first, then what opens over them, then the theme. -->
<div class="hud hud-row">
  {#if views.length}
    <!-- SINGLE selection: one view at a time. -->
    <div class="views" role="radiogroup" aria-label={t('What to look at')}>
      {#each views as t (t.k)}
        <Tooltip positioning={{ placement: 'top' }} openDelay={120} closeDelay={60}>
          <Tooltip.Trigger>
            {#snippet element(attributes: Record<string, unknown>)}
              <button class="hud-btn" class:on={shownView === t.k} role="radio"
                aria-checked={shownView === t.k} aria-label={t.label} {...attributes} onclick={() => { view = t.k; onview?.(t.k); }}>
                <Icon of={t.face} size="1.35rem" tint />
              </button>
            {/snippet}
          </Tooltip.Trigger>
          <Portal>
            <Tooltip.Positioner>
              <Tooltip.Content>{t.label}</Tooltip.Content>
            </Tooltip.Positioner>
          </Portal>
        </Tooltip>
      {/each}
    </div>
    <span class="sep" aria-hidden="true"></span>
  {/if}
  <!-- What a view puts in the HUD on a phone: the Sequence's tray. -->
  <span class="hud-slot" {@attach hudSlot.attach}></span>

  {#each opens as a (a.k)}
    <Tooltip positioning={{ placement: 'top' }} openDelay={120} closeDelay={60}>
      <Tooltip.Trigger>
        {#snippet element(attributes: Record<string, unknown>)}
          <button class="hud-btn" {...attributes} aria-label={a.label} onclick={a.go}>
            <Icon of={a.face} size="1.35rem" tint />
          </button>
        {/snippet}
      </Tooltip.Trigger>
      <Portal>
        <Tooltip.Positioner>
          <Tooltip.Content>{a.label}</Tooltip.Content>
        </Tooltip.Positioner>
      </Portal>
    </Tooltip>
  {/each}

  <ThemeToggle floating={false} />
</div>

<!-- Mounted only when used, as in the rest of the app. Permanent, they were
     four live Zag machines on a screen that almost always uses none, and four
     simultaneous unmounts on leaving it. -->
{#if cardOpen && open}
<CardSheet
  bind:open={cardOpen}
  bind:card={open}
  objectives={objectives}
  {priorityMap}
  {render}
  onattach={onattachcard}
  ondelete={dropCard}
  onpatch={onpatchcard}
  {loadPeople}
  {threadsOf}
  {canPrioritize}
  {onthreadpriority}
  {onnewthread}
  onopenthread={openThread}
  bind:face={cardFace}
  {backScroll}
  bind:writing
  {choosePriority} />
{/if}

{#if noteOpen && note}
<InboxSheet
  bind:open={noteOpen}
  bind:note
  {readonly}
  {onopenartifact}
  render={render ? (md) => render(md) : undefined}
  onattach={onattachnote}
  onpromote={promote}
  onpitch={onpitchnote ? (n) => onpitchnote(n.id) : undefined}
  onlabels={onlabelsnote}
  onsave={(patch) => note && onsavenote?.(note.id, patch)}
  ondelete={ondeletenote ?? (readonly ? undefined : (id) => (inbox = inbox.filter((x) => x.id !== id)))} />
{/if}

<!-- ── objectives ──────────────────────────────────────────────────────── -->
{#if objOpen}
<Dialog open={objOpen} onOpenChange={(e: { open: boolean }) => (objOpen = e.open)}>
  <Portal>
    <Dialog.Backdrop
      class="scrim"
      style="z-index: var(--z-drawer-scrim)" />
    <Dialog.Positioner
      class="fixed inset-0 flex items-start justify-center overflow-y-auto p-4 pt-[8vh]"
      style="z-index: var(--z-drawer)">
      <Dialog.Content
        class="card bg-surface-100-900 w-full max-w-2xl space-y-4 p-4 shadow-xl {anim}">
        <header class="flex items-center justify-between gap-3">
          <Dialog.Title class="text-lg font-bold">{t('Objectives')}</Dialog.Title>
          <Dialog.CloseTrigger class="btn-icon hover:preset-tonal">
            <XIcon class="size-4" />
          </Dialog.CloseTrigger>
        </header>
        <p class="lead">
          {t('The order is the priority. Every module points at one of these, and one that points at none is work nobody asked for.')}
        </p>
        <ul class="rows">
          {#each objectives as o (o.n)}
            <li>
              <span class="n">{o.n}</span>
              <!-- Edited in place, and saved when the field is left rather than
                   on every keystroke: an objective is a sentence somebody
                   composes, and a write per character is a write per character.
                   `onchange` is the browser saying "they moved on". -->
              <span class="fields">
                <input
                  autocomplete="off" data-1p-ignore data-lpignore="true" data-bwignore data-form-type="other"
                  bind:value={o.name} {@attach limited('objectives.name')}
                  onchange={() => onpatchobjective?.(o.n, { name: o.name })}
                  placeholder={t('name')} />
                <input
                  autocomplete="off" data-1p-ignore data-lpignore="true" data-bwignore data-form-type="other"
                  class="why"
                  bind:value={o.why} {@attach limited('objectives.outcome')}
                  onchange={() => onpatchobjective?.(o.n, { outcome: o.why })}
                  placeholder={t('what is true when it is achieved')} />
              </span>
              <button class="x" onclick={() => dropObjective(o.n)} aria-label={t('remove')}>×</button>
            </li>
          {/each}
        </ul>
        <button class="addrow" onclick={addObjective}><PlusIcon class="size-4" /> {t('objective')}</button>
      </Dialog.Content>
    </Dialog.Positioner>
  </Portal>
</Dialog>
{/if}

<!-- ── priorities ──────────────────────────────────────────────────────── -->
{#if prioOpen}
<Dialog open={prioOpen} onOpenChange={(e: { open: boolean }) => (prioOpen = e.open)}>
  <Portal>
    <Dialog.Backdrop
      class="scrim"
      style="z-index: var(--z-drawer-scrim)" />
    <Dialog.Positioner
      class="fixed inset-0 flex items-start justify-center overflow-y-auto p-4 pt-[8vh]"
      style="z-index: var(--z-drawer)">
      <Dialog.Content
        class="card bg-surface-100-900 w-full max-w-2xl space-y-4 p-4 shadow-xl {anim}">
        <header class="flex items-center justify-between gap-3">
          <Dialog.Title class="text-lg font-bold">{t('Priorities')}</Dialog.Title>
          <Dialog.CloseTrigger class="btn-icon hover:preset-tonal">
            <XIcon class="size-4" />
          </Dialog.CloseTrigger>
        </header>
        <p class="lead">
          {t("What each one means and what happens when it arrives. A thread's priority is not typed: it comes from the map below.")}
        </p>
        <ul class="rows">
          {#each priorities as p, i (p[0])}
            <li>
              <span class="prio-chip prio-{p[0]}">{p[0]}</span>
              <span class="fields">
                <input autocomplete="off" data-1p-ignore data-lpignore="true" data-bwignore data-form-type="other" bind:value={priorities[i][1]} placeholder={t('name')} />
                <input autocomplete="off" data-1p-ignore data-lpignore="true" data-bwignore data-form-type="other" class="why" bind:value={priorities[i][2]} placeholder={t('what it means')} />
                <input autocomplete="off" data-1p-ignore data-lpignore="true" data-bwignore data-form-type="other" class="why" bind:value={priorities[i][3]} placeholder={t('what happens')} />
              </span>
              <button
                class="x"
                onclick={() => (priorities = priorities.filter((_, j) => j !== i))}
                aria-label={t('remove')}>×</button>
            </li>
          {/each}
        </ul>
        <button class="addrow" onclick={addPriority}><PlusIcon class="size-4" /> {t('priority')}</button>

        {#if priorityMap}
          <h3>{t('The map')}</h3>
          <p class="lead">
            {t('Impact against urgency. "I need it urgently" is answered with "does anything happen if it is not done today?".')}
          </p>
          <table>
            <thead>
              <tr><th></th>{#each priorityMap.cols as c (c)}<th>{c}</th>{/each}</tr>
            </thead>
            <tbody>
              {#each priorityMap.rows as row (row[0])}
                <tr>
                  <th>{row[0]}</th>
                  {#each row.slice(1) as cell, i (i)}<td><span class="prio-chip prio-{cell}">{cell}</span></td>{/each}
                </tr>
              {/each}
            </tbody>
          </table>
        {/if}
      </Dialog.Content>
    </Dialog.Positioner>
  </Portal>
</Dialog>
{/if}

<style>
  .screen {
    --topbar-h: calc(46px + var(--safe-t));
    display: flex;
    flex-direction: column;
    height: 100dvh;
    overflow: hidden;
  }
  .topbar {
    display: flex;
    align-items: center;
    gap: 0.6rem;
    /* What does not fit shrinks; what cannot shrink is clipped. Without this
       the last control overflows on the right and cannot be reached. */
    overflow: hidden;
    height: var(--topbar-h);
    padding: 0 0.9rem;
    border-bottom: 1px solid var(--line);
    background: var(--header-bg);
    -webkit-backdrop-filter: var(--header-blur);
    backdrop-filter: var(--header-blur);
  }
  /* The main header stays. Only the body is the canvas: the controls overlay
     inside it and take no extra strip. */
  .topbar { flex: none; }
  .full-canvas .pane.board { padding-bottom: 0; }
  .back {
    display: flex;
    align-items: center;
    gap: 0.35rem;
    padding: 0.25rem 0.7rem;
    border: 1px solid var(--line);
    border-radius: 999px;
    background: var(--surface);
    color: var(--muted);
    font-size: 0.82rem;
  }
  .back:hover { color: var(--text); background: var(--hover); }
  .ttl { flex: none; margin: 0; font-size: 0.95rem; font-weight: 700; }
  .back { flex: none; }
  .ws { margin-left: auto; color: var(--faint); font-size: 0.82rem; }

  /* No cards. Three panes of one screen are regions of a whole, and wrapping
     each in its own bordered box says they are three things sitting next to
     each other. A hairline between them says the same thing with one pixel and
     gives the calendar back the width the borders and gaps were taking. */
  .panes { flex: 1; min-height: 0; display: flex; }
  .pane {
    display: flex;
    flex-direction: column;
    min-width: 0;
    min-height: 0;
    overflow: hidden;
    border-right: 1px solid var(--line);
  }
  .pane:last-child { border-right: none; }

  /* The edge between two panes, grabbable. It sits ON TOP of the one-pixel
     line that already separates them —negative margins— so it steals width from
     nobody; on hover or drag the line lights up and says it can move. */
  .resizer {
    position: relative;
    z-index: 2;
    flex: none;
    width: 9px;
    margin: 0 -5px 0 -4px;
    cursor: col-resize;
    touch-action: none;
  }
  .resizer::after {
    content: '';
    position: absolute;
    top: 0;
    bottom: 0;
    left: 3px;
    width: 3px;
    border-radius: 3px;
    background: transparent;
    transition: background 0.12s ease;
  }
  .resizer:hover::after,
  .resizer:focus-visible::after,
  :global(body.resizing-cols) .resizer::after { background: var(--accent, var(--line)); }
  .resizer:focus-visible { outline: none; }
  /* While dragging, no text gets selected and the cursor does not flicker
     when passing over something else. */
  :global(body.resizing-cols) { cursor: col-resize; user-select: none; }

  /* The inbox is a column you scan; the other two are surfaces you work on, and
     the calendar takes whatever the kanban does not need. */
  .cal, .board { flex: 1 1 0; }
  /* The button bar floats bottom right: the calendar and the sequence leave
     its height free, or the last row ends up under the buttons. */
  .pane.board { padding-bottom: 72px; }
  /* The inbox scrolls to the bottom of the window, under the HUD: the pool
     itself adds the room for the last row. */
  .pane.board.inbox { padding-bottom: 0; }
  .pane.cal { overflow-y: auto; padding-bottom: 0; }
  .board-wrap { flex: 1; min-height: 0; }
  /* The Dump: its Map | Pool switch, then the view filling the rest. */
  .pane.board.inbox .board-wrap { display: flex; flex-direction: column; }
  .empty { margin: auto; color: var(--faint); font-size: 0.85rem; }

  .hud {
    position: fixed;
    right: 1rem;
    bottom: calc(1rem + var(--safe-b));
    z-index: var(--z-chrome);
    display: flex;
    align-items: center;
    gap: 0.6rem;
  }
  .hud .sep { width: 1px; height: 26px; background: var(--line); }
  .hud-btn {
    width: var(--hud-size);
    height: var(--hud-size);
    display: grid;
    place-content: center;
    font-size: 1.15rem;
    line-height: 1;
    border: 1px solid var(--line);
    border-radius: 999px;
    background: var(--surface-solid);
    box-shadow: 0 6px 20px rgb(0 0 0 / 0.18);
    transition: transform 0.15s ease, background 0.15s ease;
  }
  .hud-btn:hover,
  .hud :global(.theme-toggle:hover) { background: var(--hover); transform: translateY(-1px); }
  /* A pane that is ON says so on its own button, which is the only place the
     answer is useful. */
  .hud-btn.on {
    border-color: color-mix(in oklab, var(--accent) 55%, transparent);
    box-shadow: 0 6px 20px rgb(0 0 0 / 0.18), inset 0 0 0 2px color-mix(in oklab, var(--accent) 35%, transparent);
  }

  /* The view picker: a pill with three buttons, one on. It should read as ONE
     choice, not three loose switches. */
  .views {
    display: flex;
    gap: 0.2rem;
    padding: 0.22rem;
    border: 1px solid var(--line);
    border-radius: 999px;
    background: var(--surface-solid);
    box-shadow: 0 6px 20px rgb(0 0 0 / 0.18);
  }
  .views .hud-btn {
    width: 38px;
    height: 38px;
    border-color: transparent;
    background: transparent;
    box-shadow: none;
  }
  .views .hud-btn.on {
    border-color: color-mix(in oklab, var(--accent) 60%, transparent);
    background: color-mix(in oklab, var(--accent) 20%, var(--surface-solid));
    box-shadow: none;
  }

  .lead { margin: 0; color: var(--faint); font-size: 0.82rem; line-height: 1.45; }
  .rows { margin: 0; padding: 0; list-style: none; display: flex; flex-direction: column; gap: 1rem; }
  .rows li { display: flex; align-items: center; gap: 0.6rem; }
  .n { flex: none; color: var(--faint); font-size: 0.8rem; font-weight: 700; }
  .fields { flex: 1; min-width: 0; display: flex; gap: 0.65rem; }
  @media (max-width: 640px) {
    .fields { flex-direction: column; }
    .rows li { align-items: flex-start; }
  }
  .fields input {
    flex: 1;
    min-width: 0;
    padding: 0.55rem 0.7rem;
    border: 1px solid var(--line);
    border-radius: 8px;
    background: var(--surface);
    color: var(--text);
    font-size: 0.85rem;
  }
  .fields .why { flex: 2; }
  .x { flex: none; padding: 0 0.4rem; color: var(--faint); font-size: 1rem; }
  .x:hover { color: var(--text); }
  .addrow {
    display: flex;
    align-items: center;
    gap: 0.35rem;
    margin-top: 0.6rem;
    padding: 0.4rem 0.5rem;
    border-radius: 8px;
    color: var(--faint);
    font-size: 0.82rem;
  }
  .addrow:hover { background: var(--hover); color: var(--text); }

  h3 { margin: 1.4rem 0 0.3rem; font-size: 0.9rem; }
  table { width: 100%; border-collapse: collapse; text-align: center; font-size: 0.82rem; }
  th { color: var(--faint); font-weight: 400; padding: 0.3rem; }
  tbody th { text-align: right; }
  td { padding: 0.25rem; }
  .team { margin-left: auto; flex: none; }
  .all-teams { display: flex; align-items: center; gap: 0.5rem; font-size: 0.85rem; }
  .all-teams .muted { color: var(--muted); }
  /* A phone: the header says "Planner" and nothing else; the team picker
     keeps only its icon (the name is in its label and in the menu). */
  @media (max-width: 720px) {
    .ws, .all-teams > b, .all-teams .muted { display: none; }
    .team :global(.team-pick .name) { display: none; }
    .team :global(.team-pick) { gap: 0.25rem; padding: 0.3rem 0.45rem; }
  }
  /* The Dump's toolbar: one row, centred, floating 0.75 rem below the header
     (both views run under it). Every pill 36 px tall, like the map's zoom pill
     on the left. */
  .pane.board.inbox { position: relative; }
  .dump-tools {
    position: absolute; z-index: 5; top: calc(var(--topbar-h, 46px) + 0.75rem); left: 50%; transform: translateX(-50%);
    display: flex; align-items: center; gap: 0.6rem; flex-wrap: nowrap; white-space: nowrap; pointer-events: none;
  }
  /* :global, so a child component's root (the filter button) takes clicks too. */
  .dump-tools > :global(*) { pointer-events: auto; }
  /* The Dump's filters, in the popover of the round button (as the sequence's). */
  .dump-filters {
    display: grid;
    gap: 0.75rem;
    width: min(20rem, calc(100vw - 2rem));
    padding: 0.9rem 1rem;
    border: 1px solid var(--line);
    border-radius: 14px;
    background: var(--surface-solid);
    box-shadow: 0 12px 40px rgb(0 0 0 / 0.3);
  }
  .df-field { display: grid; gap: 0.3rem; }
  .df-name { font-size: 0.68rem; font-weight: 800; letter-spacing: 0.1em; text-transform: uppercase; color: var(--muted); }
  .df-clear { justify-self: start; font-size: 0.82rem; color: var(--muted); text-decoration: underline; }
  .df-clear:hover { color: var(--text); }
  .pill {
    box-sizing: border-box; height: 36px; display: inline-flex; align-items: center; gap: 0.35rem;
    border: 1px solid var(--line); border-radius: 999px; background: var(--surface-solid); box-shadow: 0 4px 16px rgb(0 0 0 / 0.16);
  }
  .dump-switch { padding: 0.2rem; gap: 0.2rem; }
  .pill.search { padding: 0 0.75rem; }
  .pill.search input { width: 14rem; max-width: 30vw; border: 0; background: transparent; color: var(--text); outline: none; font-size: 0.9rem; }
  .pill.toggle { padding: 0 0.8rem; font-size: 0.88rem; }
  .dump-tools .faint { color: var(--muted); }
  /* A phone: only Map / Pool stay on top; the search, the filters and
     "Include faded" are in the HUD's filter sheet. */
  @media (max-width: 720px) {
    .dump-filters { width: 100%; box-sizing: border-box; }
    .dump-filters .pill { box-shadow: none; }
    .pill.search input { width: 100%; max-width: none; }
    .pill.toggle { justify-self: start; }
  }
  /* The Dump takes the whole screen, map or pool: the header floats over it,
     and its blur shows what moves beneath. */
  .screen.under-header { position: relative; }
  .screen.under-header .topbar { position: absolute; top: 0; left: 0; right: 0; z-index: 4; }
  /* A phone: every view runs under the header, as the Dump does, so its blur
     has something to blur. Each view keeps its own start clear of it: the
     table and the calendar with padding inside their scroll, the sequence
     through --under-top (SequenceCanvas). */
  @media (max-width: 720px) {
    .screen { position: relative; --under-top: var(--topbar-h); }
    .screen .topbar { position: absolute; top: 0; left: 0; right: 0; z-index: 4; }
    .screen .pane.betting { padding-top: calc(var(--topbar-h) + 1rem); }
    .screen .pane.cal { padding-top: var(--topbar-h); }
  }
  .pane.board.inbox { flex: 1; padding: 0; border: 0; }
  .dump-switch button { height: 100%; padding: 0 0.8rem; border: 0; border-radius: 999px; background: transparent; color: var(--muted); font-size: 0.85rem; font-weight: 600; }
  .dump-switch button.on { background: var(--accent); color: var(--color-primary-contrast-500); }
  /* The betting table: its own scroll, its tables stacked, clear of the header. */
  .pane.betting { flex: 1; overflow-y: auto; padding: 1rem clamp(1rem, 3vw, 2rem) 6rem; display: grid; align-content: start; gap: 1.2rem; }
</style>
