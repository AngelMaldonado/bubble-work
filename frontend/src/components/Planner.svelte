<script lang="ts">
  import Icon from './Icon.svelte';
  import { named } from '../lib/people';
  // The planner, against the real server.
  //
  // `PlannerView` draws; this owns the data and every write. The mapping is the
  // whole of it, and it is worth stating because the planner's vocabulary and
  // the model's are not the same words:
  //
  //     column  →  a `stage` the department's lead defined
  //     card    →  a BUBBLE, a body of work; its threads are how it is executed
  //     due     →  bubbles.due_date, which the calendar reads
  //     label   →  an objective, what the work is FOR
  //     inbox   →  dump_items, what is captured and not yet work
  //
  // All of it is the DEPARTMENT's: stages, objectives and inbox are the lead's,
  // and the cards come from every project the viewer can see.
  //
  // There is no card collection, and that is the point: a planner with cards of
  // its own is a second inventory of the work, and two lists of the same work
  // disagree by Thursday.
  import {
    api,
    type BubbleRecord,
    type DumpItem,
    type DumpLabels,
    type Objective as ObjectiveRecord,
    type ThreadRecord,
    type ThreadHeat,
    type BubbleHeat,
    type QueueCard,
    type CalendarEvent,
    type Tuning,
    type Artifact,
    avatarUrl,
  } from '../lib/api';
  import PlannerView, { type Objective } from './PlannerView.svelte';
  import Confirm, { type Doom } from './Confirm.svelte';
  import type { Card } from '../lib/cards';
  import type { CalEvent } from './PlannerCalendar.svelte';
  import type { Note } from './InboxSheet.svelte';
  import { priorityMap, priorityMeaning } from '../lib/priority';
  import { Dialog, Portal } from '@skeletonlabs/skeleton-svelte';
  import { limited, tooLong } from '../lib/limits.svelte';
  import type { SheetThread } from './CardSheet.svelte';
  import { type SeqThread } from './SequencePane.svelte';
  import SequenceCanvas, { type SeqEntry } from './SequenceCanvas.svelte';
  import { projectColors } from '../lib/projectColors.svelte';
  import { teams } from '../lib/teams.svelte';
  import { ago } from '../lib/when';
  import { untrack } from 'svelte';
  import { resource } from '../lib/resource.svelte';
  import DueDate from './DueDate.svelte';
  import FilterPick from './FilterPick.svelte';
  import { plannerFilters, NO_FILTERS, lastOpenBubble, type PlannerFilters } from '../lib/filters.svelte';
  import { bandFace, bandName } from '../lib/bands';
  import Crumbs from './Crumbs.svelte';
  import { occurrences, isoDay } from '../lib/repeat';
  import { t } from '../lib/i18n';
  import { filterBubbles, filterThreads, objectiveShare, piecesOf, sortBubbles as byBubblePriority, sortTasks } from '../lib/planner';

  let {
    onback,
    onsearch,
    onopenthread,
    onopenboard,
    inboxOnly = false,
    startView,
    onview,
    onopenartifact,
    onpitch,
    onpitchtheme,
    betting = false,
    onopenbubble,
  }: {
    onback?: () => void;
    onsearch?: () => void;
    /** open a thread full screen, by its project and its number */
    onopenthread?: (slug: string, seq: number) => void;
    /** go to a project's board; the bubble left open is the one
     *  `lastOpenBubble` says, as the agenda does */
    onopenboard?: (slug: string) => void;
    /** only the inbox, with triage: the /inbox page */
    inboxOnly?: boolean;
    startView?: 'inbox' | 'cal' | 'sequence' | 'betting';
    onview?: (v: 'inbox' | 'cal' | 'sequence' | 'betting') => void;
    /** open an ephemeral artifact linked from an idea */
    onopenartifact?: (id: string) => void;
    /** shape a pitch from a Dump note */
    onpitch?: (id: string) => void;
    /** shape a pitch from a whole theme of the Dump */
    onpitchtheme?: (theme: string) => void;
    /** the betting table's tab (a lead of a team that works with it) */
    betting?: boolean;
    onopenbubble?: (bubble: string) => void;
  } = $props();

  // The planner has NO workspace. Not a default one, not the one you came from:
  // this is the department's screen, and a hidden project underneath it is the
  // thing that made "which board am I actually editing" a question.
  //
  // What still needs one is BIRTH. A thread's document is a file in a
  // workspace's git repository, so something new has to be told where it lives —
  // and being asked once, out loud, is the honest version of a screen that used
  // to decide it for you.
  let born = $state<{ title: string; note?: Note } | null>(null);
  let bornIn = $state('');
  // No bubble is asked for here, and that is the difference between the two
  // screens rather than an oversight. The board is the OPERATIVE surface: work
  // on it lives in a bubble because the board draws bubbles. The planner is the
  // strategic one, where the sentence is "this is the work and it belongs to
  // this project" — which bubble carries it is a decision for the board, later,
  // by whoever runs it.

  // What this board organises are BUBBLES.
  //
  // A thread is execution: whoever operates writes it, and how it is organised
  // inside is theirs. A lead sets out short, medium and long term activities,
  // and that is a bubble — a body of work with an outcome. Threads are still
  // here for one thing only: their dates, which is what the calendar shows.
  // Dates belong to execution.
  let bubbles = $state<BubbleRecord[]>([]);
  let dates = $state<CalendarEvent[]>([]);
  // How long a cycle lasts NOW. The board says "silent for 2 cycles" and
  // without this nobody knows whether that is two days or two weeks:
  // `cycle_hours` is recalibrated from Settings and changes every verdict
  // without a migration.
  let tuning = $state<Tuning | null>(null);
  const cycleWords = $derived.by(() => {
    const h = tuning?.cycle_hours ?? 0;
    if (!h) return '';
    if (h < 48) return `${Math.round(h)} h`;
    const d = Math.round(h / 24);
    return d % 7 === 0 ? t('{n} wk', { n: d / 7 }) : `${d} d`;
  });

  /** The sequence orders modules or threads; it is chosen inside its toolbox.
   *  Per person and on the server (`prefs`): opening the laptop and finding it
   *  in the other mode is taking an already-taken decision again. */
  let mode = $state<'bubbles' | 'tasks'>('bubbles');
  const tasksMode = $derived(mode === 'tasks');
  function setMode(next: 'bubbles' | 'tasks') {
    if (next === mode) return;
    mode = next;
    api.setPrefs({ planner: mode }).catch(() => {});
  }
  api
    .prefs()
    .then((p) => {
      if (p.planner === 'tasks' || p.planner === 'bubbles') mode = p.planner;
    })
    .catch(() => {});


  let threads = $state<ThreadRecord[]>([]);
  let objectiveRows = $state<ObjectiveRecord[]>([]);
  let notes = $state<DumpItem[]>([]);
  // What the Dumper says of each note, and how faded it is (derived).
  // Read after the notes (`load`); a failure keeps them as they were: the notes still read.
  const labelsR = resource(
    () => api.dumpLabels().then((r) => Object.fromEntries(r.items.map((l) => [l.id, l])) as Record<string, DumpLabels>),
    { lazy: true, initial: {} as Record<string, DumpLabels> },
  );
  const labels = $derived(labelsR.data);
  const loadLabels = () => labelsR.reload();
  // What is finished or enters the line from elsewhere — an agent, another
  // tab, the thread open on the phone — is heard here. Only the heat: the
  // "unsequenced" box is filtered against it, and reloading the paged queue
  // would empty it for an instant on every event.
  //
  // Threads with their heat, priority and step in the sequence: those of
  // EVERYONE's board, which the server composes in a single instant. The
  // `threads` records carry no band, and a card's threads face and the
  // sequence need it. Read after the rows (`load`), whose projects it is
  // filtered by when it lands.
  const heat = resource(async () => {
    const [all, ps] = await Promise.all([api.allBoard(), api.people()]);
    const inT = (ws: string) => !teams.current || ws in places;
    all.threads = all.threads.filter((t) => inT(t.workspace));
    all.bubbles = all.bubbles.filter((b) => inT(b.workspace));
    return {
      threads: all.threads,
      bubbles: all.bubbles,
      // Each bubble's band, which already came in the same call and was thrown
      // away. It is all the band filter needs: `allBubbles()` brings the row,
      // not the heat, and heat is not stored — it is computed.
      bands: Object.fromEntries(all.bubbles.map((b) => [b.id, b.heat.lifecycle])) as Record<string, string>,
      people: Object.fromEntries(
        ps.map((p) => [p.id, { name: p.display_name || p.email, avatar: avatarUrl(p, '64x64') }]),
      ) as Record<string, { name: string; avatar: string }>,
    };
  }, {
    lazy: true,
    watch: ['threads', 'bubbles'],
    debounce: 400,
    onerror: (message) => (error = message),
  });
  const loadHeat = () => heat.reload();
  // Priority is DERIVED, so it is read like any other server answer rather than
  // recomputed here from the same square the server used.
  let prios = $state<Record<string, string>>({});
  // Workspace id → name, so a card can say which project it is from. On a board
  // that spans the department, two cards called "Facturación" are two different
  // pieces of work.
  let places = $state<Record<string, string>>({});
  let slugs = $state<Record<string, string>>({});
  const heated = $derived<ThreadHeat[]>(heat.data?.threads ?? []);
  const people = $derived<Record<string, { name: string; avatar: string }>>(heat.data?.people ?? {});
  const heatedBubbles = $derived<BubbleHeat[]>(heat.data?.bubbles ?? []);
  const bands = $derived<Record<string, string>>(heat.data?.bands ?? {});

  // No filter bar (it was removed): everything in view. Whatever somebody left
  // filtered before is forgotten, or it would hide things with no way to undo it.
  const filters: PlannerFilters = { ...NO_FILTERS };
  plannerFilters.set(filters);

  /** The bubbles that pass the filter. On the client, over what was already
   *  fetched: `allBubbles()` comes whole at once, and asking the server for the
   *  same again on every keystroke would be slower and no truer. */
  const shownBubbles = $derived(filterBubbles(bubbles, filters, bands));
  let error = $state('');
  // Nothing is destroyed without being asked first, and the question is asked
  // HERE — the writer knows the name of what is about to go and what goes with
  // it. See `Confirm.svelte`.
  let doom = $state<Doom>(null);

  // The planner shows the chosen team —its projects, objectives, calendar,
  // inbox and sequence— or, in "All teams", every shared team at once. What
  // is created here goes to the chosen team (in "All teams", the one picked as
  // "new items go to").
  // Only the newest read lands: switching team during a slow read must not
  // apply the previous team's rows.
  let loadTurn = 0;
  async function load() {
    const mine = ++loadTurn;
    try {
      const T = teams.current;
      const [bu0, ce0, th0, ob0, inb0, pr, ws0] = await Promise.all([
        api.allBubbles(),
        api.calendarEvents(),
        api.allThreads(),
        api.objectives(),
        api.dump(),
        api.allPriorities(),
        api.workspaces(),
      ]);
      if (mine !== loadTurn) return;
      // Without teams (an old database) everything is shown, as before.
      // `inScope` keeps out what was shared with you from another team: the
      // planner is the team's, not yours. In "All teams" it gathers the teams
      // this lead leads (all of them, for the global lead), not those they
      // are only a member of (`ledInView`).
      const ws = T ? ws0.filter((w) => !w.team || (teams.mine(w.team) && teams.inScope(w) && (!teams.viewing || teams.leads(w.team)))) : ws0;
      const inT = new Set(ws.map((w) => w.id));
      const bu = bu0.filter((b) => inT.has(b.workspace));
      const th = th0.filter((t) => inT.has(t.workspace));
      const ce = T ? ce0.filter((e) => !e.team || teams.ledInView(e.team)) : ce0;
      const ob = T ? ob0.filter((o) => !o.team || teams.ledInView(o.team)) : ob0;
      // An item with no team is in the global bucket: only the global lead
      // receives those.
      const inb = T ? inb0.filter((n) => !n.team || teams.ledInView(n.team)) : inb0;
      bubbles = bu;
      dates = ce;
      threads = th;
      places = Object.fromEntries(ws.map((w) => [w.id, w.name]));
      slugs = Object.fromEntries(ws.map((w) => [w.id, w.slug]));
      loadHeat();
      objectiveRows = ob;
      notes = inb;
      loadLabels();
      prios = Object.fromEntries(pr.map((x) => [x.id, x.priority]));
      error = '';
    } catch (e) {
      error = (e as Error).message;
    }
  }
  load();

  // The tuning, once. If it fails or there is none, the usual is shown.
  api
    .tuning()
    .then((t) => (tuning = t))
    .catch(() => {});

  const bubbleName = (id?: string) => (id ? (bubbles.find((b) => b.id === id)?.name ?? '') : '');

  /** A bubble's threads, for the other face of its card: as in its drawer on
   *  the board, most recent first. */
  function threadsOf(card: Card): SheetThread[] {
    return heated
      .filter((t) => t.bubble === card.id)
      .sort((a, b) => (b.at ?? '').localeCompare(a.at ?? ''))
      .map((t) => ({
        id: t.id,
        seq: t.seq,
        name: t.name,
        lifecycle: t.heat.lifecycle,
        priority: t.priority ?? '',
        owner: (t.assignees ?? []).map((id) => people[id]?.name).filter(Boolean).join(', '),
        age: ago(t.at ?? ''),
      }));
  }

  /** Every thread, for the sequence pane. */
  const sequenceThreads = $derived<SeqThread[]>(
    heated.map((t) => ({
      id: t.id,
      seq: t.seq,
      name: t.name,
      project: places[t.workspace] ?? '',
      workspace: t.workspace,
      bubble: bubbleName(t.bubble),
      priority: t.priority ?? '',
      sequence: t.sequence ?? 0,
      rank: t.sequence_rank ?? 0,
      done: t.heat.lifecycle === 'closed',
      review: t.state_group === 'review',
      assignees: (t.assignees ?? []).map((id) => ({
        id,
        name: people[id]?.name ?? '',
        avatar: people[id]?.avatar || undefined,
      })),
    })),
  );

  /** The modules, as rows of the line. Two independent lines: this one answers
   *  "which body of work do we tackle first?" and the threads one "which piece
   *  is done first?". A module at step 2 may have threads at step 5 of theirs,
   *  and that is fine.
   *
   *  Done means CLOSED: closing a bubble is already a decision with a date and
   *  a sentence. Deriving it from having no open threads left would count a
   *  freshly created module as done from birth. */
  const sequenceModules = $derived<SeqThread[]>(
    heatedBubbles.map((b) => ({
      id: b.id,
      name: b.name,
      project: places[b.workspace] ?? '',
      workspace: b.workspace,
      bubble: '',
      priority: b.priority ?? '',
      sequence: b.sequence ?? 0,
      rank: b.sequence_rank ?? 0,
      done: b.closed,
      assignees: (b.owners ?? []).map((id) => ({
        id,
        name: people[id]?.name ?? '',
        avatar: people[id]?.avatar || undefined,
      })),
    })),
  );

  /** Closing a module from the line. No sentence: the board asks for it, where
   *  there is room to write it, and forcing it here to advance the line would
   *  charge a toll for finishing something. */
  /** Opening a module from the line.
   *
   *  To its project's board with it open, as the agenda does: the bubble's
   *  sheet is drawn by `PlannerView`, and opening it from outside would force
   *  this component to reach into its internal state. The line says the ORDER;
   *  what that body of work IS is read where it always was. */
  function openModule(id: string) {
    const b = heatedBubbles.find((x) => x.id === id);
    const slug = b ? slugs[b.workspace] : '';
    if (!b || !slug) return;
    lastOpenBubble.set(b.id);
    onopenboard?.(slug);
  }

  /** Reopening something finished, because it came back to the line.
   *
   *  A module loses its closing date — and its sentence with it: the sentence
   *  said how it ended, and it did not end. A thread goes back to its project's
   *  default state, which is where it came from: no "previous state" is kept,
   *  and the default is the one that means "this is to be done". */
  const reopenModule = (id: string) =>
    heatWrite(() => api.update('bubbles', id, { closed_at: '', closure: '' }));

  async function reopenThread(id: string) {
    const th = heated.find((x) => x.id === id);
    if (!th) return;
    const states = await api.states(th.workspace);
    const back = states.find((x) => x.is_default) ?? states.find((x) => x.group !== 'completed');
    if (!back) {
      error = t('That project has no open state to go back to.');
      return;
    }
    await heatWrite(() => api.update('threads', id, { state: back.id }));
  }

  const closeModule = (id: string) =>
    heatWrite(() =>
      api.update('bubbles', id, { closed_at: new Date().toISOString().replace('T', ' ') }),
    );

  // ---- the line's two side columns ----
  //
  // Paged on the server: what is off the line and what is already finished
  // grow without a ceiling, and `/api/board` composes the whole department to
  // classify it by heat. That answer is right for a board read at a glance,
  // and wrong for a list one scrolls through.
  type Side = { items: QueueCard[]; page: number; more: boolean; loading: boolean };
  const emptySide = (): Side => ({ items: [], page: 0, more: true, loading: false });
  let queueOpen = $state<Side>(emptySide());
  let queueDone = $state<Side>(emptySide());

  async function pull(side: Side, state: 'open' | 'done') {
    if (side.loading || !side.more) return;
    side.loading = true;
    try {
      const out = await api.queue({
        kind: tasksMode ? 'threads' : 'bubbles',
        state,
        page: side.page + 1,
        // In "All teams", every line: the server gives what the person
        // reaches, and the planner keeps the projects in view.
        team: teams.viewing ? '' : teams.current,
      });
      side.items = [...side.items, ...out.items.filter((c) => c.workspace in places || !Object.keys(places).length)];
      side.page = out.page;
      side.more = out.more;
    } catch (e) {
      // No more pages to ask for: an error here must not leave the sentinel
      // asking for the same page forever.
      side.more = false;
      error = (e as Error).message;
    } finally {
      side.loading = false;
    }
  }

  /** Restart both columns. Changing mode makes them other lists — threads or
   *  modules — and a write may have moved something in or out of them, so they
   *  are reloaded instead of patched: guessing here which column a row falls
   *  in is reimplementing the server's filter. */
  function refillSides() {
    queueOpen = emptySide();
    queueDone = emptySide();
    pull(queueOpen, 'open');
    pull(queueDone, 'done');
  }
  // Another team, or "All teams", is another planner: everything is reloaded.
  // In "All teams", picking where new items go changes nothing on screen.
  const scopeKey = () => (teams.viewing ? '*all' : teams.current);
  let shownTeam = untrack(scopeKey);
  $effect(() => {
    const team = scopeKey();
    if (team === shownTeam) return;
    shownTeam = team;
    untrack(() => { load(); refillSides(); });
  });
  $effect(() => {
    // Depends on the mode; nothing else.
    void mode;
    // `untrack`, and not as a detail: `refillSides` writes `queueOpen` and
    // `queueDone`, and `pull` READS them to know whether it is already asking
    // and whether another page is left. Without it the effect depends on what
    // it writes itself and repeats forever — seen as `/api/queue` requested in
    // a loop until Svelte stops it with "too much depth".
    untrack(() => refillSides());
  });

  /** A column's row, as the line draws it. */
  const asSeq = (c: QueueCard, done: boolean): SeqThread => ({
    id: c.id,
    seq: c.seq,
    name: c.name,
    project: places[c.workspace] ?? '',
    workspace: c.workspace,
    bubble: c.bubble ? bubbleName(c.bubble) : '',
    priority: c.priority ?? '',
    sequence: 0,
    done,
    created: c.created,
    due: c.due_date,
    assignees: (c.people ?? []).map((id) => ({
      id,
      name: people[id]?.name ?? '',
      avatar: people[id]?.avatar || undefined,
    })),
  });

  async function heatWrite(run: () => Promise<unknown>) {
    try {
      await run();
    } catch (e) {
      error = (e as Error).message;
    }
    await loadHeat();
    refillSides();
  }

  /** A bubble dropped on the sequence column: its open threads not yet on the
   *  line go in at the end, one per step, in their order (#). */
  function dropBubble(cardId: string) {
    const name = bubbleName(cardId) || t('The bubble');
    const mine = heated.filter((t) => t.bubble === cardId);
    const last = Math.max(0, ...heated.map((t) => t.sequence ?? 0));
    const fresh = mine
      .filter((t) => t.heat.lifecycle !== 'closed' && !(t.sequence ?? 0))
      .sort((a, b) => a.seq - b.seq);
    // Dropping and nothing happening looks like a drop that missed. Say why.
    if (!fresh.length) {
      const open = mine.filter((th) => th.heat.lifecycle !== 'closed').length;
      error = !mine.length
        ? t('«{name}» has no threads: create them from its card (🧵 Threads) and drop it again.', { name })
        : open
          ? t('The open threads of «{name}» are all in the sequence already.', { name })
          : t('«{name}» has no open threads: they are all finished.', { name });
      return;
    }
    heatWrite(() =>
      Promise.all(fresh.map((t, i) => api.setSequence(t.id, last + (i + 1) * 10))),
    );
  }

  /** `seen`: what the caller already knows of it (the sequence's tray is paged
   *  apart, so its threads need not be among the loaded cards). */
  function openThreadById(id: string, seen?: { workspace?: string; seq?: number }) {
    const t = heated.find((x) => x.id === id);
    const ws = t?.workspace ?? seen?.workspace ?? '';
    const seq = t?.seq ?? seen?.seq;
    const slug = slugs[ws];
    if (slug && seq != null) onopenthread?.(slug, seq);
  }

  /** The objective's ROW id, from the number the view shows. The view numbers
   *  them 1..n because the number is the priority order; the server does not. */
  const objectiveAt = (n: number) => objectiveRows[n - 1];

  const objectives = $derived<Objective[]>(
    objectiveRows.map((o, i) => ({
      n: i + 1,
      name: o.name,
      why: o.outcome ?? '',
      // What share of the work hangs from it. Counted over BUBBLES, which is
      // what an objective groups — counting threads said "fourteen" where there
      // are three things under way. And counted, not stored: a number that
      // lives in two places is a number that drifts.
      share: objectiveShare(bubbles, o.id),
    })),
  );

  /** Bubbles in the order their priority derives, and by name on a tie. */
  const sortBubbles = (rows: BubbleRecord[]) => byBubblePriority(rows, prios);

  /** The threads that pass the filter, for the board in tasks mode.
   *
   *  The SAME filters as bubbles, read on a thread: its project is its own,
   *  its owner is whoever it is assigned to, and its objective is its
   *  bubble's — a thread has no objective of its own, on purpose. */
  const shownThreads = $derived(filterThreads(heated, bubbles, filters));

  /** How a TASKS column is ordered.
   *
   *  Derived, and without `rank`: first the priority the lead already gave,
   *  then the sequence step — the two things that exist precisely to say what
   *  goes first — and last the name (`sortTasks`, lib/planner). Adding a
   *  manual order here would be a third system saying the same thing. */

  /** How many threads each bubble has: what a card says without opening.
   *
   *  Not the detail — that lives in the threads and belongs to whoever
   *  operates — but its size: "this is eight pieces" and "this is one" are
   *  planned differently. */
  const pieces = $derived(piecesOf(threads));

  /** What the planner can open: the tasks, or the modules. There are no
   *  columns any more; this is what the calendar and the sequence open by id. */
  const taskCards = $derived<Card[]>(
    sortTasks(shownThreads).map((t) => ({
      id: t.id,
      title: t.name,
      prio: t.priority || undefined,
      where: places[t.workspace],
      ws: t.workspace,
      owners: t.assignees ?? [],
      due: t.due_date || undefined,
      pieces: 0,
      notes: '',
    })),
  );

  const bubbleCards = $derived<Card[]>(
    sortBubbles(shownBubbles).map((b) => ({
      id: b.id,
      title: b.name,
      obj: b.objective ? objectiveRows.findIndex((o) => o.id === b.objective) + 1 : undefined,
      objName: b.objective ? objectiveRows.find((o) => o.id === b.objective)?.name : undefined,
      impact: b.impact,
      urgency: b.urgency,
      prio: prios[b.id] || undefined,
      // The BRIEF: the plan's notebook, not the one-sentence outcome.
      notes: b.brief,
      pieces: pieces[b.id] ?? 0,
      where: places[b.workspace],
      ws: b.workspace,
      owners: b.owners ?? [],
      born: b.created,
      due: b.due_date?.slice(0, 10) || undefined,
    })),
  );

  const cards = $derived(tasksMode ? taskCards : bubbleCards);

  /** What came in through WhatsApp and is still undecided: the "WhatsApp" tab
   *  of the Sequence bar. They are the SAME inbox notes — who sees them is
   *  their rules' call: whoever turned the channel on and the global lead —
   *  not a copy. */
  const whatsapp = $derived<SeqEntry[]>(
    notes
      .filter((n) => n.source === 'whatsapp' && !n.thread && !n.bubble)
      .map((n) => ({ id: n.id, text: n.note, from: n.source_from || 'WhatsApp', when: new Date(n.created).toLocaleDateString() })),
  );
  /** What the Sequence bar shows: what is left to sequence, or what came in
   *  through WhatsApp. This screen's only. */
  let seqTray = $state<'queue' | 'whatsapp'>('queue');
  /** Open an inbox note from outside its view (the Sequence bar). */
  let peek = $state<{ note: Note; at: number } | null>(null);
  function openEntry(id: string) {
    const n = inbox.find((x) => x.id === id);
    if (n) peek = { note: n, at: Date.now() };
  }
  /** Dropping an entry on the canvas: the same "move to the board" dialog
   *  (project › module › name). Resolves with the created thread, so the
   *  canvas leaves it where it was dropped; with nothing if cancelled or
   *  stopped at the module. */
  let seqResolve: ((id: string | null) => void) | null = null;
  function entryToTask(id: string): Promise<string | null> {
    const n = inbox.find((x) => x.id === id);
    if (!n) return Promise.resolve(null);
    seqResolve?.(null);
    return new Promise((resolve) => {
      seqResolve = resolve;
      newTask = { note: n, title: n.text, onThread: false, ...blankWhere(), fresh: n.text };
    });
  }
  // Closing the dialog without creating also answers: the canvas is not left waiting.
  $effect(() => {
    if (!newTask && seqResolve) { const r = seqResolve; seqResolve = null; r(null); }
  });

  const inbox = $derived<Note[]>(
    notes
      // Out with the triaged ones, to a thread or to a bubble: they already
      // belong somewhere, and the inbox is what does not yet.
      .filter((n) => !n.thread && !n.bubble)
      .map((n) => {
        const who = n.expand?.captured_by;
        const mine = n.captured_by === api.me?.id;
        // Who sent it: the person it is signed by, unless it came from a
        // WhatsApp number nobody linked (then whoever linked the channel only
        // stands in for them, and a lead still reads the sender's name).
        const known = !n.sender_unknown;
        // Their name, else their email if they show it (lib/people), never an id.
        const whoName = who ? named({ display_name: who.name, email: who.email }, '') : '';
        return {
        id: n.id,
        text: n.note,
        body: n.body ?? '',
        from: known ? (mine ? t('you') : whoName || n.source_from || t('somebody')) : n.source_from || 'WhatsApp',
        by: known ? n.captured_by : undefined,
        byName: known ? (mine ? t('you') : whoName) : undefined,
        byAvatar: known && who?.avatar ? api.fileUrl('users', who.id, who.avatar) : undefined,
        unknown: !known,
        source: n.source ?? '',
        audio: n.audio ? api.fileUrl('dump_items', n.id, n.audio) : undefined, transcript: n.transcript_state,
        team: n.team ?? '', labels: labels[n.id],
        when: new Date(n.created).toLocaleDateString(),
        };
      }),
  );

  // The calendar shows what is PLANNED: each bubble with a date, the day it
  // has to be ready. It used to read the threads' dates, and showed loose
  // pieces instead of the bodies of work the kanban beside it organises.
  /** The calendar: modules with a deadline and tasks with a date, together.
   *
   *  Together and without a toggle: they are the same question — "what is
   *  due?" — and hiding half of it behind a switch one has to remember is how
   *  one arrives late to something that was written down. They are told apart
   *  by the prefix and the priority, and if the calendar fills up, the board's
   *  filters, which apply to both, are what narrow it.
   *
   *  A finished task does not appear: its date is history, not a deadline. */
  /** The window in which repetitions are expanded.
   *
   *  datesSet reports the visible range, also when jumping a year. The initial
   *  range is only a fallback while the calendar loads; it neither limits
   *  repetitions to fourteen months nor stores rows per occurrence. */
  let window = $state((() => {
    const now = new Date();
    return {
      from: isoDay(new Date(now.getFullYear(), now.getMonth() - 2, 1)),
      to: isoDay(new Date(now.getFullYear() + 1, now.getMonth() + 2, 0)),
    };
  })());

  const events = $derived<CalEvent[]>([
    // What happens on a date and is NOT work. First, because it is the frame:
    // a delivery on the day of the meeting reads differently.
    ...dates.flatMap((e) =>
      occurrences(e.start, e.repeat ?? '', window.from, window.to).map((day) => ({
        // One id per occurrence: the calendar needs two different days of the
        // same meeting to be two events, or it draws just one.
        id: `cal:${e.id}:${day}`,
        title: `📅 ${e.name}`,
        start: day,
        allDay: true,
      })),
    ),
    ...shownBubbles
      .filter((b) => b.due_date && !b.closed_at)
      .map((b) => ({
        id: b.id,
        title: b.name,
        start: b.due_date!.slice(0, 10),
        allDay: true,
        prio: prios[b.id] || undefined,
        color: projectColors.get(b.workspace) || undefined,
      })),
    ...shownThreads
      .filter((t) => t.due_date && t.heat.lifecycle !== 'closed')
      .map((t) => ({
        id: t.id,
        title: `🧵 ${t.name}`,
        start: t.due_date!.slice(0, 10),
        allDay: true,
        prio: t.priority || undefined,
        color: projectColors.get(t.workspace) || undefined,
      })),
  ]);

  // ---- the department's dates ----
  //
  // A meeting, a close, a visit: it happens on a date and is NOT work. It is
  // not completed, produces no evidence and warms nothing — which is why it is
  // a row of its own and not a thread with a date.
  // Dates and priorities are set by the leads of the team in view.
  const isLead = $derived(teams.leadsHere);
  let datesOpen = $state(false);
  let dateDraft = $state({ name: '', start: '', repeat: '' as '' | 'daily' | 'weekly' | 'biweekly' | 'monthly' });

  const repeatNames: Record<string, string> = {
    '': t('does not repeat'),
    daily: t('every day'),
    weekly: t('every week'),
    biweekly: t('every two weeks'),
    monthly: t('every month'),
  };

  function addDate() {
    const name = dateDraft.name.trim();
    if (!name || !dateDraft.start) return;
    const fields = {
      name,
      start: `${dateDraft.start} 00:00:00.000Z`,
      repeat: dateDraft.repeat,
    };
    dateDraft = { name: '', start: '', repeat: '' };
    write(() => api.create('calendar_events', { ...fields, team: teams.current }));
  }

  const patchDate = (id: string, fields: Record<string, unknown>) =>
    write(() => api.update('calendar_events', id, fields));

  function deleteDate(id: string) {
    const e = dates.find((x) => x.id === id);
    doom = {
      title: t('Delete «{name}»?', { name: e?.name ?? id }),
      body: e?.repeat
        ? t('The whole series goes, not a single day.')
        : t("It leaves the whole department's calendar."),
      go: () => write(() => api.remove('calendar_events', id)),
    };
  }

  /** Dragging an event to another day. The calendar carries modules and tasks,
   *  so what the id belongs to must be asked BEFORE writing: writing a task's
   *  date on a bubble's row would not fail with a clear error — it would save
   *  the wrong deadline in the wrong place. */
  function moveEvent(id: string, day: string) {
    // An occurrence of something that repeats is not moved by dragging it:
    // moving ONE meeting of the series is an exception, and exceptions are
    // exactly what was left out by choosing a closed menu over RRULE. The
    // whole series changes, or nothing does.
    if (id.startsWith('cal:')) {
      error = t('A repeating meeting is changed whole, not a single day.');
      return;
    }
    const stamp = day ? `${day} 00:00:00.000Z` : '';
    if (heated.some((t) => t.id === id)) {
      heatWrite(() => api.update('threads', id, { due_date: stamp }));
      return;
    }
    write(() => api.update('bubbles', id, { due_date: stamp }));
  }

  // Every write reloads rather than patching the local copy. The server decides
  // the seq, the default state and what a rule refuses; guessing all three in
  // the browser is how two views of the same board start disagreeing.
  async function write(run: () => Promise<unknown>) {
    try {
      await run();
      await load();
    } catch (e) {
      error = (e as Error).message;
    }
  }

  // Moving a card says what the work is FOR. Not what state it is in: that is
  // the operative board's answer, and it belongs to the workspace that owns it.
  /** Ask where it is born — unless there is only one place it could be. */
  function ask(title: string, note?: Note) {
    const only = Object.keys(places);
    bornIn = only.length === 1 ? only[0] : bornIn || only[0] || '';
    born = { title, note };
    // With a single project there is nothing to choose, so nothing is asked.
    if (only.length === 1) create();
  }

  async function create() {
    const b = born;
    if (!b || !bornIn) return;
    // The note's title becomes the bubble's NAME, which holds less than a
    // note. Said before trying, not with a refusal afterwards.
    const long = tooLong('bubbles.name', b.title);
    if (long) {
      born = null;
      error = t('Not created: the title becomes the name of the bubble. {why}', { why: long });
      return;
    }
    born = null;
    await write(async () => {
      // A BUBBLE is born: what is planned is a body of work. Its threads are
      // opened by whoever executes it, and that is where the detail is written.
      // What was understood from the note travels to the bubble as its brief —
      // with its images, which still cite the note by URL and still load
      // because the note is NOT deleted.
      const bub = await api.create<BubbleRecord>('bubbles', {
        workspace: bornIn,
        name: b.title,
        brief: b.note?.body ?? '',
      });
      // A triaged note keeps what it became, and leaves the inbox for that —
      // not because it is deleted. It used to be deleted, taking its body and
      // images with it: all that had been understood from the capture. Two
      // writes in this order: a note pointing at something never created is
      // worse than something nobody linked.
      if (b.note) await api.update('dump_items', b.note.id, { bubble: bub.id });
    });
  }

  /** `name`: from the sequence's tray, where the card is not in `heated`. */
  const deleteCard = (id: string, name?: string) => {
    if (tasksMode) {
      const th = heated.find((x) => x.id === id);
      doom = {
        title: t('Delete the task «{name}»?', { name: th?.name ?? name ?? id }),
        body: t("The task goes, and its document in the repository. What was written stays in git's history, which is where it is recovered from if needed."),
        crumbs: [places[th?.workspace ?? ''] ?? '', bubbleName(th?.bubble)],
        go: () => write(() => api.deleteThread(id)),
      };
      return;
    }
    const b = bubbles.find((x) => x.id === id);
    const mine = threads.filter((x) => x.bubble === id).map((x) => x.id);
    const n = pieces[id] ?? mine.length;
    doom = {
      title: t('Delete the bubble «{name}»?', { name: b?.name ?? name ?? id }),
      body: n
        ? t('Unless you tick below, its {n} threads are kept: they are left without a bubble on their project\'s board.', { n })
        : t("It leaves the plan and its project's board."),
      also: mine.length ? t('Also delete its {n} threads', { n: mine.length }) : undefined,
      // Its threads first: deleted after the bubble, they would flash as
      // loose ones in between.
      go: (also) => write(async () => {
        if (also) for (const th of mine) await api.deleteThread(th);
        await api.remove('bubbles', id);
      }),
    };
  };

  // In "All teams", the global lead's capture goes to the global bucket: an
  // idea that still has to find its team (the server reads an empty team so).
  const capture = (text: string) => write(() => api.create('dump_items', { note: text, team: teams.global && teams.viewing ? '' : teams.current }));

  /** Save what was written in a note.
   *
   *  It was missing entirely: the panel let you edit the title and the text,
   *  changed them in the list's object and nobody sent them to the server — so
   *  reloading erased them. One of the worst ways to lose something, because
   *  while the screen is open it looks saved. */
  function saveNote(id: string, patch: { text: string; body: string }) {
    const n = notes.find((x) => x.id === id);
    if (!n) return;
    const note = patch.text.trim();
    if (!note || (note === n.note && patch.body === (n.body ?? ''))) return;
    write(() => api.update('dump_items', id, { note, body: patch.body }));
  }

  const deleteNote = (id: string) => {
    const n = notes.find((x) => x.id === id);
    doom = {
      title: t('Delete this note?'),
      body: n?.note
        ? t('«{text}» ceases to exist: a note is not work and is kept nowhere else.', { text: n.note })
        : t('A note is not work and is kept nowhere else.'),
      go: () => write(() => api.remove('dump_items', id)),
    };
  };

  /** Triage: the note becomes a thread, and that is where its project is
   *  decided — which is the question an inbox exists to defer. */
  const promote = (note: Note) => {
    if (tasksMode) {
      newTask = {
        note,
        title: note.text,
        // What was captured serves as the name for both: whoever triages it
        // as a module does not have to write the same sentence again.
        onThread: false,
        ...blankWhere(),
        fresh: note.text,
      };
      return;
    }
    ask(note.text, note);
  };

  /** Where the choice starts. With a single project there is nothing to
   *  choose, so the first step is skipped — as the modules mode does. */
  const blankWhere = () => ({
    ws: Object.keys(places).length === 1 ? Object.keys(places)[0] : '',
    bubble: '',
    fresh: '',
  });

  /** Promoting a note to a TASK: project, then module.
   *
   *  Two steps and not two chained lists in one dialog: with many modules the
   *  second list is long, and having picked the wrong project would force
   *  redoing the whole choice inside the same screen.
   *
   *  A task is NOT born hanging from nothing: a thread without a bubble shows
   *  up in nobody's plan and is exactly the work that gets lost. */
  /** What is being created, and how far down it has gone.
   *
   *  ONE path, always the same: Project › Module › Thread. Where you stop
   *  decides what is born — whoever wants a module presses "Create" at the
   *  second step and never reaches the third. It used to be two flows with a
   *  `kind` decided before starting, which forced you to know what you wanted
   *  to create before seeing what there was. */
  let newTask = $state<{
    /** the note it comes from, if it comes from one */
    note?: Note;
    /** the THREAD's name, at the third step */
    title: string;
    ws: string;
    bubble: string;
    fresh: string;
    /** already went down to the third step */
    onThread: boolean;
  } | null>(null);

  /** Which step the dialog is at. Derived from what there is, not a counter: a
   *  number that has to be kept in step with three fields is a number that
   *  drifts. */
  const newStep = $derived<'project' | 'module' | 'thread'>(
    !newTask?.ws ? 'project' : newTask.onThread ? 'thread' : 'module',
  );

  const taskBubbles = $derived(
    newTask?.ws ? bubbles.filter((b) => b.workspace === newTask!.ws && !b.closed_at) : [],
  );

  /** Create where it stopped.
   *
   *  `stop: 'module'` creates only the module; `'thread'` creates the module if
   *  needed and the thread inside it. One function and not two because the
   *  module is born the same way in both cases, and two copies of "how a module
   *  is born" would end up being born differently. */
  async function createTask(stop: 'module' | 'thread') {
    // If the dialog came from dropping an entry on the sequence, it is answered
    // with the created thread. Taken before the dialog closes.
    const answer = seqResolve;
    seqResolve = null;
    let madeThread: string | null = null;
    try { await createTaskInner(stop, (id) => (madeThread = id)); }
    finally { answer?.(madeThread); }
  }
  async function createTaskInner(stop: 'module' | 'thread', made: (id: string) => void) {
    const p = newTask;
    if (!p || !p.ws) return;
    const name = (stop === 'module' ? p.fresh : p.title).trim();
    if (!name) return;
    const long = tooLong(stop === 'module' ? 'bubbles.name' : 'threads.name', name);
    if (long) {
      newTask = null;
      error = t('It did not move to the board: the title becomes the name. {why}', { why: long });
      return;
    }
    newTask = null;
    let created = false;
    await write(async () => {
      // The module, if it has to be created. No outcome: whoever orchestrates
      // sets the contract, and inventing one here would be writing it for them.
      let bubble = p.bubble;
      if (!bubble && p.fresh.trim()) {
        const made = await api.create<BubbleRecord>('bubbles', {
          workspace: p.ws,
          name: p.fresh.trim(),
        });
        bubble = made.id;
        if (stop === 'module') created = true;
      }
      if (stop === 'module' || !bubble) return;

      const th = await api.createThread({ workspace: p.ws, bubble, name });
      created = true;
      made(th.id);
      if (p.note) {
        // What was understood from the note travels to the task's document. The
        // note is NOT deleted: it keeps what it became, and leaves the inbox for that.
        const body = p.note.body?.trim();
        if (body) {
          const doc = await api.readThread(th.id);
          await api.patchThread(th.id, { base: doc.hash, content: `${body}\n` });
        }
        await api.update('dump_items', p.note.id, { thread: th.id });
      }
    });
    if (created) setMode(stop === 'thread' ? 'tasks' : 'bubbles');
    await loadHeat();
    // load() rereads the board, not the paged queue. Without this the new item
    // existed on the server but did not show in the box until the mode changed.
    refillSides();
  }


  /** Opening a card no longer fetches anything: a bubble's description is its
   *  outcome, and comes with the row. It used to fetch the thread's document —
   *  which is execution, and not what is planned. */
  function openCard(_card: Card) {}

  /** A field edited in the panel, said in the planner's words and translated
   *  into the bubble's.
   *
   *  `prio` is not here: it is DERIVED from impact × urgency on the server, and
   *  writing it here would be the one place in the product where the two
   *  contradict each other on purpose. */
  function patchCard(id: string, fields: Record<string, unknown>) {
    const out: Record<string, unknown> = {};
    if ('title' in fields) out.name = fields.title;
    // The bubble's brief: the plan's notebook. Not the outcome — that is one
    // sentence, the contract — nor a git document, which belong to threads and
    // are the execution.
    if ('notes' in fields) out.brief = String(fields.notes ?? '');
    if ('owners' in fields) out.owners = (fields.owners as string[] | undefined) ?? [];
    if ('impact' in fields) out.impact = fields.impact || '';
    if ('urgency' in fields) out.urgency = fields.urgency || '';
    // A day, or nothing: what the card and the calendar say is "by the 30th".
    if ('due' in fields) out.due_date = fields.due ? `${fields.due} 00:00:00.000Z` : '';
    if ('obj' in fields) {
      const n = fields.obj as number | undefined;
      out.objective = n ? (objectiveAt(n)?.id ?? '') : '';
    }
    // In tasks mode the bubble's sheet does not open — a card leads to its
    // thread — so this does not run. The guard is there in case somebody wires
    // another door: writing bubble fields with a thread's id would not fail
    // with a clear error, it would save to the wrong row.
    if (tasksMode) return;
    if (Object.keys(out).length) write(() => api.update('bubbles', id, out));
  }

  const deleteObjectiveById = (id: string) => {
    if (!id) return; // "Sin objetivo" is not a row and cannot be deleted
    const o = objectiveRows.find((x) => x.id === id);
    doom = {
      title: t('Delete the objective «{name}»?', { name: o?.name ?? id }),
      body: t('The bubbles that hung from it are not deleted: they are left without an objective, which is exactly what happened.'),
      go: () => write(() => api.remove('objectives', id)),
    };
  };

  const addObjective = (name: string) =>
    write(() =>
      api.create('objectives', {
        name: `${name} ${objectiveRows.length + 1}`,
        position: objectiveRows.length,
        team: teams.current,
      }),
    );

  // The 🎯 dialog numbers its objectives; the kanban knows their ids. Both end
  // in the same place, so both ask the same question.
  const deleteObjective = (n: number) => deleteObjectiveById(objectiveAt(n)?.id ?? '');
</script>

{#if error}
  <!-- Above the view, not behind it. The planner is a fixed full-screen layer,
       so a banner rendered before it was painted underneath — every refusal the
       server made was invisible, and a write that failed looked exactly like a
       write that did nothing. -->
  <p class="failed" role="alert">
    {error}
    <button onclick={() => (error = '')} aria-label={t('close')}>×</button>
  </p>
{/if}

{#if datesOpen}
  <Dialog open onOpenChange={() => (datesOpen = false)}>
    <Portal>
      <Dialog.Backdrop class="scrim" style="z-index: var(--z-drawer-scrim)" />
      <Dialog.Positioner
        class="fixed inset-0 flex items-center justify-center p-4"
        style="z-index: var(--z-drawer)">
        <Dialog.Content class="card bg-surface-100-900 w-full max-w-4xl space-y-4 p-6 shadow-xl">
          <Dialog.Title class="text-lg font-bold">{t('Department dates')}</Dialog.Title>
          <Dialog.Description class="muted text-sm">
            {t('What happens on a date and is not work: a meeting, a close, a visit. It is not completed and warms nothing — that is what threads are for.')}
          </Dialog.Description>

          <ul class="dates">
            {#each dates as e (e.id)}
              <li class="date">
                <input
                  class="input dname"
                  autocomplete="off" data-1p-ignore data-lpignore="true" data-bwignore data-form-type="other"
                  value={e.name}
                  onchange={(ev) => patchDate(e.id, { name: ev.currentTarget.value })}
                  {@attach limited('calendar_events.name')} />
                <div class="dwhen">
                  <DueDate value={e.start?.slice(0, 10) ?? ''}
                    onchange={(day) => patchDate(e.id, { start: day ? `${day} 00:00:00.000Z` : '' })} />
                </div>
                <div class="drep">
                  <FilterPick portal={false} any={repeatNames['']} label={t('Repetition')}
                    items={Object.entries(repeatNames).filter(([v]) => v).map(([value, label]) => ({ value, label }))}
                    value={e.repeat ?? ''} onchange={(repeat) => patchDate(e.id, { repeat })} />
                </div>
                <button class="x" title={t('delete')} onclick={() => deleteDate(e.id)}>×</button>
              </li>
            {/each}
            {#if !dates.length}
              <li><p class="muted text-sm">{t('There are none yet.')}</p></li>
            {/if}
          </ul>

          <form class="date" onsubmit={(e) => { e.preventDefault(); addDate(); }}>
            <input
              class="input dname"
              placeholder={t('Weekly meeting')}
              autocomplete="off" data-1p-ignore data-lpignore="true" data-bwignore data-form-type="other"
              bind:value={dateDraft.name}
              {@attach limited('calendar_events.name')} />
            <div class="dwhen">
              <DueDate value={dateDraft.start} placeholder={t('Pick a date')}
                onchange={(day) => (dateDraft.start = day)} />
            </div>
            <div class="drep">
              <FilterPick portal={false} any={repeatNames['']} label={t('Repetition')}
                items={Object.entries(repeatNames).filter(([v]) => v).map(([value, label]) => ({ value, label }))}
                bind:value={dateDraft.repeat} />
            </div>
            <button
              class="btn btn-sm preset-filled-primary-500"
              disabled={!dateDraft.name.trim() || !dateDraft.start}>{t('Add')}</button>
          </form>

          <div class="flex justify-end">
            <button class="btn btn-sm preset-tonal-surface" onclick={() => (datesOpen = false)}>
              {t('Done')}
            </button>
          </div>
        </Dialog.Content>
      </Dialog.Positioner>
    </Portal>
  </Dialog>
{/if}

{#if newTask}
  <!-- Steps: project, then module and name. With a way back, which is half the
       argument for having steps. The same screen serves the board's "+" and
       promoting a note: the only difference is whether the name arrives
       already written. -->
  <Dialog open onOpenChange={() => (newTask = null)}>
    <Portal>
      <Dialog.Backdrop class="scrim" style="z-index: var(--z-drawer-scrim)" />
      <Dialog.Positioner
        class="fixed inset-0 flex items-center justify-center p-4"
        style="z-index: var(--z-drawer)">
        <Dialog.Content class="card bg-surface-100-900 w-full max-w-sm space-y-4 p-5 shadow-xl">
          <div>
            <!-- The whole path, always visible: where you are and how much is
                 left. The level you are on stays unfilled until you choose it. -->
            <Crumbs
              parts={[
                places[newTask.ws] || t('Project'),
                newStep === 'project'
                  ? null
                  : bubbles.find((b) => b.id === newTask!.bubble)?.name ||
                    newTask.fresh ||
                    t('Module'),
                newStep === 'thread' ? newTask.title || t('Thread') : null,
              ]} />
            <Dialog.Title class="text-lg font-bold">
              {#if newStep === 'project'}{t('Which project is it born in?')}
              {:else if newStep === 'module'}{t('In which module?')}
              {:else}{t('What is the thread called?')}{/if}
            </Dialog.Title>
          </div>
          <Dialog.Description class="muted text-sm">
            {#if newStep === 'module'}
              {t('Pick one or write a new one. If the module was what you wanted, create it here and that is it: going down to the thread is only if needed.')}
            {:else if newStep === 'thread'}
              {t("A thread is an executable piece, and its document lives in its project's repository.")}
            {:else}
              {t('Everything hangs from a project: its repository is where it ends up written.')}
            {/if}
          </Dialog.Description>

          {#if newStep === 'project'}
            <ul class="places">
              {#each Object.entries(places) as [id, name] (id)}
                <li>
                  <button class="place" onclick={() => (newTask = { ...newTask!, ws: id })}>
                    {name}
                  </button>
                </li>
              {/each}
            </ul>
          {:else if newStep === 'module'}
            <ul class="places">
              {#each taskBubbles as b (b.id)}
                <li>
                  <button
                    class="place"
                    class:on={newTask.bubble === b.id}
                    onclick={() => (newTask = { ...newTask!, bubble: b.id, fresh: '' })}>
                    {b.name}
                  </button>
                </li>
              {/each}
              {#if !taskBubbles.length}
                <li><p class="muted text-sm">{t('This project has no module yet.')}</p></li>
              {/if}
            </ul>
            <input
              class="input"
              placeholder={t('…or write a new module')}
              autocomplete="off" data-1p-ignore data-lpignore="true" data-bwignore data-form-type="other"
              value={newTask.fresh}
              oninput={(e) => (newTask = { ...newTask!, fresh: e.currentTarget.value, bubble: '' })}
              {@attach limited('bubbles.name')} />
          {:else}
            <input
              class="input"
              placeholder={t('What is the thread called?')}
              autocomplete="off" data-1p-ignore data-lpignore="true" data-bwignore data-form-type="other"
              value={newTask.title}
              oninput={(e) => (newTask = { ...newTask!, title: e.currentTarget.value })}
              {@attach limited('threads.name')}
              {@attach (el: HTMLInputElement) => { el.focus(); el.select(); }} />
          {/if}

          <div class="flex flex-wrap justify-end gap-2">
            {#if newStep === 'module' && Object.keys(places).length > 1}
              <button
                class="btn btn-sm preset-tonal-surface mr-auto"
                onclick={() => (newTask = { ...newTask!, ws: '', bubble: '', fresh: '' })}>
                {t('← Project')}
              </button>
            {:else if newStep === 'thread'}
              <button
                class="btn btn-sm preset-tonal-surface mr-auto"
                onclick={() => (newTask = { ...newTask!, onThread: false })}>
                {t('← Module')}
              </button>
            {/if}
            <button class="btn btn-sm preset-tonal-surface" onclick={() => (newTask = null)}>
              {t('Cancel')}
            </button>

            {#if newStep === 'module'}
              <!-- Stopping here: what is born is the module. Only with a NEW one
                   written — "creating" one that exists creates nothing. -->
              <button
                class="btn btn-sm preset-tonal-primary"
                disabled={!newTask.fresh.trim()}
                onclick={() => createTask('module')}>{t('Create the module')}</button>
              <button
                class="btn btn-sm preset-filled-primary-500"
                disabled={!newTask.bubble && !newTask.fresh.trim()}
                onclick={() =>
                  (newTask = { ...newTask!, onThread: true, title: newTask!.title })}>
                {t('Thread →')}
              </button>
            {:else if newStep === 'thread'}
              <button
                class="btn btn-sm preset-filled-primary-500"
                disabled={!newTask.title.trim()}
                onclick={() => createTask('thread')}>{t('Create the thread')}</button>
            {/if}
          </div>
        </Dialog.Content>
      </Dialog.Positioner>
    </Portal>
  </Dialog>
{/if}

{#if born}
  <!-- The one question the department's screen cannot answer by itself. -->
  <Dialog open onOpenChange={() => (born = null)}>
    <Portal>
      <Dialog.Backdrop class="scrim" style="z-index: var(--z-drawer-scrim)" />
      <Dialog.Positioner
        class="fixed inset-0 flex items-center justify-center p-4"
        style="z-index: var(--z-drawer)">
        <Dialog.Content class="card bg-surface-100-900 w-full max-w-sm space-y-4 p-5 shadow-xl">
          <Dialog.Title class="text-lg font-bold">{t('Which project is it born in?')}</Dialog.Title>
          <Dialog.Description class="muted text-sm">
            {t("«{title}» — its document lives in that project's repository.", { title: born.title })}
          </Dialog.Description>
          <ul class="places">
            {#each Object.entries(places) as [id, name] (id)}
              <li>
                <button class="place" class:on={bornIn === id} onclick={() => (bornIn = id)}>
                  {name}
                </button>
              </li>
            {/each}
          </ul>

          <div class="flex justify-end gap-2">
            <button class="btn btn-sm preset-tonal-surface" onclick={() => (born = null)}>{t('Cancel')}</button>
            <button
              class="btn btn-sm preset-filled-primary-500"
              onclick={create}
              disabled={!bornIn}>{t('Create')}</button>
          </div>
        </Dialog.Content>
      </Dialog.Positioner>
    </Portal>
  </Dialog>
{/if}

<Confirm bind:ask={doom} />

{#snippet modeTabs()}
  <!-- What the toolbox holds: modules (bubbles) or threads. -->
  <div class="mode" role="radiogroup" aria-label={t('What is ordered')}>
    <button class="seg" class:on={!tasksMode && seqTray === 'queue'} role="radio" aria-checked={!tasksMode && seqTray === 'queue'}
      onclick={() => { seqTray = 'queue'; setMode('bubbles'); }}><Icon of="bubble" tint /> {t('Modules')}</button>
    <button class="seg" class:on={tasksMode && seqTray === 'queue'} role="radio" aria-checked={tasksMode && seqTray === 'queue'}
      onclick={() => { seqTray = 'queue'; setMode('tasks'); }}><Icon of="thread" tint /> {t('Threads')}</button>
    <!-- What arrives through WhatsApp becomes a TASK when dropped: the canvas
         switches to threads. -->
    <button class="seg" class:on={seqTray === 'whatsapp'} role="radio" aria-checked={seqTray === 'whatsapp'}
      title={t('Undecided WhatsApp entries')}
      onclick={() => { seqTray = 'whatsapp'; setMode('tasks'); }}><Icon of="chat" tint /> WhatsApp{#if whatsapp.length}<span class="seg-n">{whatsapp.length}</span>{/if}</button>
  </div>
{/snippet}

{#snippet seqPane()}
      <!-- The canvas keeps the server's same steps; only the positions and
           the view belong to this browser. -->
      <div class="seq-pane">
        {#key mode}
        <SequenceCanvas
          title={t('🧭 Sequence')}
          modes={modeTabs}
          what={tasksMode ? 'tareas' : 'módulos'}
          completeLabel={tasksMode ? t('✓ Finish') : t('🏆 Close')}
          threads={tasksMode ? sequenceThreads : sequenceModules}
          queue={queueOpen.items.map((c) => asSeq(c, false))}
          queueMore={queueOpen.more}
          onqueuemore={() => pull(queueOpen, 'open')}
          onreorder={(changes) =>
            heatWrite(() =>
              Promise.all(
                changes.map((c) =>
                  tasksMode
                    ? api.setSequence(c.id, c.sequence)
                    : api.update('bubbles', c.id, { sequence: c.sequence }),
                ),
              ),
            )}
          oncomplete={(id) => (tasksMode ? heatWrite(() => api.completeThread(id)) : closeModule(id))}
          onopen={(t) => (tasksMode ? openThreadById(t.id, t) : openModule(t.id))}
          ondelete={(t) => deleteCard(t.id, t.name)}
          onrank={(changes) =>
            heatWrite(() =>
              Promise.all(changes.map((c) => api.update(tasksMode ? 'threads' : 'bubbles', c.id, { sequence_rank: c.rank }))),
            )}
          onnew={() => (newTask = { title: '', onThread: false, ...blankWhere() })}
          entries={whatsapp}
          entriesOn={seqTray === 'whatsapp'}
          onentry={openEntry}
          onentrydrop={entryToTask} />
        {/key}
      </div>
{/snippet}

<PlannerView
  {inboxOnly}
  {startView}
  {onview}
  title={inboxOnly ? t('Dump') : t('Planner')}
  {onopenartifact}
  {cards}
  {inbox}
  {peek}
  {events}
  {objectives}
  priorities={priorityMeaning.map((p) => [...p] as [string, string, string, string])}
  {priorityMap}
  render={(md, card) => api.renderMarkdown(md, card?.ws ?? '')}
  onattachcard={(card, file) =>
    // To the bubble's workspace `assets/`, like a thread image: the bubble has
    // a workspace, so its image has somewhere to live and is cited by the
    // short path, the one that survives a move.
    card.ws ? api.uploadAsset(card.ws, file) : Promise.resolve(null)}
  onattachnote={(id, file) => api.attachToNote(id, file)}
  choosePriority={false}
  {onback}
  {onsearch}
  onopencard={openCard}
  onpatchcard={patchCard}
  loadPeople={(card) => (card.ws ? api.roster(card.ws) : Promise.resolve([]))}
  {threadsOf}
  canPrioritize={teams.leadsHere}
  onthreadpriority={(id, p) => heatWrite(() => api.setThreadPriority(id, p))}
  onnewthread={(card, name) =>
    card.ws
      ? heatWrite(() => api.createThread({ workspace: card.ws!, bubble: card.id, name }))
      : undefined}
  onopenthread={openThreadById}
  onmoveevent={moveEvent}
  oncalrange={(from, to) => { if (window.from !== from || window.to !== to) window = { from, to }; }}
  ondeletecard={deleteCard}
  oncapture={capture}
  onpromote={promote}
  onsavenote={saveNote}
  ondeletenote={deleteNote}
  onpitchnote={onpitch}
  onlabelsnote={loadLabels}
  {onpitchtheme}
  {betting}
  {onopenbubble}
  onpatchobjective={(n, fields) => {
    const row = objectiveAt(n);
    if (row) write(() => api.update('objectives', row.id, fields));
  }}
  onaddobjective={addObjective}
  ondeleteobjective={deleteObjective}
  cardsAreTasks={tasksMode}
  onopendates={isLead ? () => (datesOpen = true) : undefined}
  boardPane={seqPane}>
</PlannerView>

<style>
  .dates { display: flex; flex-direction: column; gap: 1rem; margin: 0; padding: 0; list-style: none; }
  .date { display: grid; grid-template-columns: minmax(12rem, 1fr) 12rem 13rem auto; align-items: center; gap: 0.8rem; }
  .date .dname, .date .dwhen, .date .drep { min-width: 0; }
  .date :global([data-scope='combobox'][data-part='root']) { width: 100%; }
  @media (max-width: 800px) {
    .date { grid-template-columns: minmax(0, 1fr) minmax(0, 1fr) auto; }
    .date .dname { grid-column: 1 / -1; }
  }
  .date .x {
    flex: none;
    padding: 0 0.4rem;
    border-radius: 7px;
    color: var(--faint);
  }
  .date .x:hover { background: var(--hover); color: var(--text); }

  /* Modules / Threads fits its buttons, not the toolbox's width. */
  .mode {
    display: inline-flex;
    width: max-content;
    max-width: 100%;
    gap: 2px;
    margin-left: 0;
    padding: 2px;
    border: 1px solid var(--line);
    border-radius: 999px;
    background: var(--surface-solid);
  }
  .seg {
    display: inline-flex;
    align-items: center;
    gap: 0.3rem;
    padding: 0.15rem 0.7rem;
    border-radius: 999px;
    color: var(--muted);
    font-size: 0.8rem;
    font-weight: 700;
  }
  .seg:hover { color: var(--text); }
  .seg.on { background: color-mix(in oklab, var(--accent) 22%, var(--surface-solid)); color: var(--text); }
  /* Inside the Sequence bar, the three tabs share the width. */
  :global(.seq-nav) .mode { display: flex; width: 100%; }
  :global(.seq-nav) .seg { flex: 1 1 auto; min-width: 0; justify-content: center; padding: 0.2rem 0.4rem; white-space: nowrap; }
  /* Three tabs with icons do not fit in the bar; the header already carries
     the icon of what is shown. */
  :global(.seq-nav) .seg > :global(:not(.seg-n)) { display: none; }
  .seg-n { margin-left: 0.25rem; padding: 0 0.4rem; border-radius: 999px; background: var(--accent); color: white; font-size: 0.68rem; font-weight: 800; }

  /* The line fills the whole pane, with its own scroll inside. */
  .seq-pane { flex: 1; min-height: 0; }

  .places {
    display: flex;
    flex-direction: column;
    gap: 0.25rem;
    /* Room before the verbs. The list ended where the buttons began, which put
       "Crear" a pixel under the last project — close enough to read as part of
       the list rather than as what happens to it. */
    margin: 0 0 0.75rem;
    padding: 0;
    list-style: none;
  }
  .place {
    width: 100%;
    padding: 0.45rem 0.6rem;
    border: 1px solid var(--line);
    border-radius: 9px;
    background: transparent;
    color: var(--muted);
    text-align: left;
    font-size: 0.9rem;
  }
  .place:hover { background: var(--hover); color: var(--text); }
  .place.on { border-color: var(--accent, var(--line)); color: var(--text); font-weight: 600; }

  .failed {
    position: fixed;
    top: 1rem;
    left: 50%;
    transform: translateX(-50%);
    z-index: var(--z-toast);
    display: flex;
    align-items: center;
    gap: 0.75rem;
    max-width: min(92vw, 560px);
    margin: 0;
    padding: 0.6rem 0.8rem;
    border: 1px solid var(--color-error-500);
    border-radius: 12px;
    background: var(--surface-solid);
    color: var(--text);
    font-size: 0.85rem;
    box-shadow: 0 8px 24px rgb(0 0 0 / 0.22);
  }
  .failed button { color: var(--faint); font-size: 1rem; line-height: 1; }
</style>
