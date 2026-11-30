<script lang="ts" module>
  import Glyphs from './Glyphs.svelte';
  import { t } from '../lib/i18n';
  export type SeqThread = {
    id: string;
    /** the thread's #N within its project. A MODULE has none: it is a row of the
     *  line just like a thread, but bubbles carry no number. */
    seq?: number;
    name: string;
    /** the project's NAME, for reading */
    project: string;
    /** project id: the personal colour is looked up by it */
    workspace?: string;
    /** the bubble's name; may be empty */
    bubble: string;
    /** 'P1'..'P4', or nothing */
    priority?: string;
    /** its step in the sequence. 0 = not in it. Two threads with the same
     *  value are ONE step and run in parallel. */
    sequence: number;
    /** its order inside a parallel step, 1 first; 0 or absent, unranked
     *  (after the ranked ones) */
    rank?: number;
    /** its place in the live line of the WHOLE department (1 = now), if known.
     *  A filtered view uses it so as not to renumber what it does not see. */
    step?: number;
    done: boolean;
    /** in review: done by its author, waiting for someone else (drawn apart) */
    review?: boolean;
    /** when it was born: the card shows it as an age, and the side columns are
     *  sorted by it */
    created?: string;
    /** when it is due, a day */
    due?: string;
    assignees: { id: string; name: string; avatar?: string }[];
  };
</script>

<script lang="ts">
  import Loading from './Loading.svelte';
  import type { Snippet } from 'svelte';
  import BoardCard from './BoardCard.svelte';
  // The department's execution sequence: ONE line, decided by whoever runs
  // everything. Each step is a value of `sequence`, and the threads sharing it
  // run at the same time.
  //
  // «Now» is stored nowhere: it is the first step that still has something
  // unfinished. Storing it would be a second datum somebody would have to
  // remember to move; derived, finishing threads advances the line by itself.
  //
  // Dragging uses the same engine as the Kanban (pragmatic-drag-and-drop), and
  // for the same reason it is loaded on demand: a sequence that is only read
  // has no reason to download a drag engine.
  let {
    threads = [],
    queue = [],
    queueMore = false,
    onqueuemore,
    done = [],
    doneMore = false,
    ondonemore,
    onreorder,
    oncomplete,
    onopen,
    onnew,
    onreopen,
    onreview,
    readonly = false,
    title = t('🧭 Sequence'),
    completeLabel = t('✓ Finish'),
    what = 'hilos',
    headless = false,
    modes,
  }: {
    /** a switch in the header, next to the title: what is being ordered */
    modes?: Snippet;
    threads?: SeqThread[];
    /** look only: no dragging, no «Finish» and no tray of what is unsequenced.
     *  It is the column's sequence, not the planner's. */
    readonly?: boolean;
    title?: string;
    /** What finishing a row is called. A thread is FINISHED; a module is
     *  CLOSED, which is a decision with a date and a sentence. */
    completeLabel?: string;
    /** What is ordered here, to say it where there is nothing to order. A key:
     *  'hilos', 'módulos', 'tareas' (or their English). */
    what?: string;
    /** no header of its own: the container puts its own (the kanban column,
     *  which is also the handle to move it) */
    headless?: boolean;
    /** What is not in the line yet, most recent first. Paged by the caller:
     *  this list grows without a ceiling and does not fit whole. */
    queue?: SeqThread[];
    queueMore?: boolean;
    onqueuemore?: () => void;
    /** What is already finished, also paged. */
    done?: SeqThread[];
    doneMore?: boolean;
    ondonemore?: () => void;
    /** only the threads whose `sequence` changed: the rest need not be touched */
    onreorder?: (changes: { id: string; sequence: number }[]) => void | Promise<void>;
    oncomplete?: (id: string) => void | Promise<void>;
    onopen?: (t: SeqThread) => void;
    /** create something new and put it in the line; not offered without this */
    onnew?: () => void;
    /** something finished goes back into the line: it has to be reopened */
    onreopen?: (id: string) => void;
    /** mark as reviewed and fully closed what was already done */
    onreview?: (id: string) => void;
  } = $props();

  // Local copy, so a drag shows at once and not when the server answers. It is
  // re-derived whenever new `threads` arrive: the truth is still the owner's,
  // this only anticipates what it will say.
  let local = $derived(threads.map((t) => ({ ...t })));

  type Step = { seq: number; threads: SeqThread[]; done: boolean };

  /** The steps of the line. ONLY live work: the finished lives in the right
   *  column, and having it here too was the same thing in two places — pushing
   *  «Now» out of view, which is the only thing this screen has to say. */
  const steps = $derived.by<Step[]>(() => {
    const by = new Map<number, SeqThread[]>();
    for (const t of local) {
      if (!t.sequence || t.done) continue;
      const list = by.get(t.sequence);
      if (list) list.push(t);
      else by.set(t.sequence, [t]);
    }
    return [...by.entries()]
      .sort((a, b) => a[0] - b[0])
      .map(([seq, ts]) => ({ seq, threads: ts, done: false }));
  });
  const liveSteps = $derived(steps);

  // `what` is a key ('hilos', 'módulos', 'tareas'); what a person reads is its translation.
  const WHAT: Record<string, string> = { 'módulos': 'modules', modules: 'modules', hilos: 'threads', threads: 'threads', tareas: 'tasks', tasks: 'tasks' };

  // The two side columns are no longer derived from `threads`: they come from
  // the server, in pages, sorted by creation date. Filtering them here would
  // filter one page and not the set — narrowing is the planner's filter bar's
  // job, which filters where the data is requested.
  let showTray = $state(true);
  let showDone = $state(true);

  /** The sentinel at the end of a column: when it comes into view, the next
   *  page is requested. An observer and not `scroll`: the browser already knows
   *  when something is visible, and listening to scroll asks it sixty times a
   *  second. */
  function sentinel(more: boolean, ask?: () => void) {
    return (el: HTMLElement) => {
      if (!more || !ask) return;
      const io = new IntersectionObserver(
        (entries) => entries.some((e) => e.isIntersecting) && ask(),
        // A little before arriving: the next page lands while there is still
        // something left to read.
        { root: el.closest('.side'), rootMargin: '240px' },
      );
      io.observe(el);
      return () => io.disconnect();
    };
  }

  /** A step's number: the whole line's if the thread carries it —a filtered
   *  view does not see every step, and renumbering what is visible would call
   *  something «now» that is not— or its position here. */
  function stepNumber(s: { threads: SeqThread[] }, i: number): number {
    return (readonly && s.threads.find((t) => t.step)?.step) || i + 1;
  }

  function stepLabel(i: number): string {
    if (i === 0) return t('Now');
    if (i === 1) return t('Next');
    // From the third on the rail number is enough: naming every step would
    // stop «Now» and «Next» from standing out.
    return '';
  }

  /** Where what is being dragged right now would land, as a target key. It is
   *  drawn, so the screen shows the result instead of asking you to imagine it. */
  let over = $state<string | null>(null);
  let dragging = $state<string | null>(null);

  type Target = { kind: 'step'; seq: number } | { kind: 'gap'; at: number } | { kind: 'tray' };

  function keyOf(tg: Target): string {
    if (tg.kind === 'step') return `step:${tg.seq}`;
    if (tg.kind === 'gap') return `gap:${tg.at}`;
    return 'tray';
  }

  /** Moves a thread and renumbers the WHOLE line in steps of 10. Renumbering it
   *  all, instead of finding a gap between two values, keeps the sequence
   *  readable: no 15, 17, 18 that end up with no room in between. The owner only
   *  receives what changed. */
  function drop(id: string, target: Target) {
    // What comes from a side column is not in the line yet, so it enters first.
    // If it came from the done column, it is REOPENED: «now» is the first step
    // with something open, and placing something finished in the line would
    // leave it looking stuck on work that is already done.
    if (!local.some((t) => t.id === id)) {
      const from = [...queue, ...done].find((t) => t.id === id);
      if (!from) return;
      if (from.done) onreopen?.(from.id);
      local = [...local, { ...from, sequence: 0, done: false }];
    }

    type Slot = { ids: string[] };
    const live: Slot[] = liveSteps.map((s) => ({ ids: s.threads.map((t) => t.id) }));

    // The target is placed BEFORE removing the thread from where it was: if its
    // source step empties and disappears, the gap indices would shift, and the
    // thread would land one step past where it was aimed.
    let dest: Slot | null = null;
    if (target.kind === 'step') {
      const i = liveSteps.findIndex((s) => s.seq === target.seq);
      if (i < 0) return;
      dest = live[i];
      if (dest.ids.includes(id)) return;
      dest.ids = [...dest.ids, id];
    } else if (target.kind === 'gap') {
      dest = { ids: [id] };
      live.splice(target.at, 0, dest);
    }
    for (const s of live) {
      if (s !== dest) s.ids = s.ids.filter((x) => x !== id);
    }

    const next = new Map<string, number>();
    live
      .filter((s) => s.ids.length)
      .forEach((s, i) => s.ids.forEach((x) => next.set(x, (i + 1) * 10)));

    const changes: { id: string; sequence: number }[] = [];
    local = local.map((t) => {
      const sequence = next.get(t.id) ?? 0;
      if (sequence === t.sequence) return t;
      changes.push({ id: t.id, sequence });
      return { ...t, sequence };
    });
    if (changes.length) onreorder?.(changes);
  }

  function dnd() {
    return Promise.all([
      import('@atlaskit/pragmatic-drag-and-drop/element/adapter'),
      import('@atlaskit/pragmatic-drag-and-drop/combine'),
    ]);
  }

  /** A card is only a source. The targets are the steps, the gaps and the
   *  tray; if cards were targets too, the target under the pointer would depend
   *  on which card it passes over, not on where you mean to drop. */
  function card(el: HTMLElement, t: SeqThread) {
    let stop: (() => void) | undefined;
    let live = true;
    dnd().then(([{ draggable }]) => {
      if (!live) return;
      stop = draggable({
        element: el,
        getInitialData: () => ({ seqThread: t.id }),
        onDragStart: () => (dragging = t.id),
        onDrop: () => {
          dragging = null;
          over = null;
        },
      });
    });
    return () => {
      live = false;
      stop?.();
    };
  }

  function target(el: HTMLElement, tg: Target) {
    let stop: (() => void) | undefined;
    let live = true;
    dnd().then(([{ dropTargetForElements }]) => {
      if (!live) return;
      stop = dropTargetForElements({
        element: el,
        // Only a thread of THIS sequence: the planner has other drags, and a
        // column dropped here means nothing.
        canDrop: ({ source }) => typeof source.data.seqThread === 'string',
        getData: () => ({ seqTarget: keyOf(tg) }),
        onDragEnter: () => (over = keyOf(tg)),
        onDragLeave: () => {
          if (over === keyOf(tg)) over = null;
        },
      });
    });
    return () => {
      live = false;
      stop?.();
    };
  }

  /** One monitor for the whole pane. The position comes from the target it was
   *  DROPPED on, not from the last `onDragEnter` seen: the pointer can leave a
   *  target on its way to releasing the button, and then the thread would land
   *  where a stale value pointed. */
  function monitor(_el: HTMLElement) {
    let stop: (() => void) | undefined;
    let live = true;
    dnd().then(([{ monitorForElements }]) => {
      if (!live) return;
      stop = monitorForElements({
        canMonitor: ({ source }) => typeof source.data.seqThread === 'string',
        onDrop: ({ source, location }) => {
          const key = location.current.dropTargets[0]?.data.seqTarget as string | undefined;
          over = null;
          dragging = null;
          if (!key) return;
          const id = source.data.seqThread as string;
          if (key === 'tray') drop(id, { kind: 'tray' });
          else if (key.startsWith('step:')) drop(id, { kind: 'step', seq: Number(key.slice(5)) });
          else if (key.startsWith('gap:')) drop(id, { kind: 'gap', at: Number(key.slice(4)) });
        },
      });
    });
    return () => {
      live = false;
      stop?.();
    };
  }
</script>

{#snippet threadCard(th: SeqThread, movable: boolean)}
  <!-- The SAME card as the kanban. The sequence drew its own, similar but not
       equal, and two cards for the same thing end up diverging. The only thing
       a row of the line adds is who has it. -->
  <BoardCard
    card={{
      id: th.id,
      title: th.name,
      prio: th.priority || undefined,
      where: th.project,
      born: th.created,
      due: th.due,
    }}
    people={th.assignees}
    lifting={dragging === th.id}
    attach={movable ? (el) => card(el, th) : undefined}
    onopen={() => onopen?.(th)}>
    <!-- Inside the card and outside the button that opens it: they are its
         verbs, but finishing something when you aimed to open it is a click
         nobody forgives. As a child snippet, so it sees this row's `th`. -->
    {#snippet footer()}
      {#if !th.done && oncomplete && !readonly}
        <button class="finish" onclick={() => oncomplete?.(th.id)}><Glyphs text={completeLabel} /></button>
      {/if}
      {#if th.done && onreview}
        <!-- Reviewing takes it out of the column for good: that is what makes it
             a queue that empties and not a history that only grows. Always
             visible, and with its name — a button that only appears on hover is
             a button half the people never discover. -->
        <button
          class="review"
          title={t('Mark as reviewed: it leaves this column')}
          onclick={() => onreview?.(th.id)}>{t('☑ Reviewed')}</button>
      {/if}
    {/snippet}
  </BoardCard>
{/snippet}

{#snippet gap(at: number)}
  <!-- A gap between steps: dropping here creates a NEW step at that position.
       It grows while dragging, because a three-pixel target cannot be hit. -->
  <div
    class="gap"
    class:armed={!!dragging}
    class:over={over === `gap:${at}`}
    aria-hidden="true"
    {@attach (el) => target(el, { kind: 'gap', at })}>
  </div>
{/snippet}

<div class="pane" {@attach monitor}>
  {#if !headless}
    <header class="head">
      <span class="pane-name"><Glyphs text={title} tint /></span>
      <span class="count" title={t('steps in the sequence')}>{steps.length}</span>
      {#if modes}{@render modes()}{/if}
      {#if onnew && !readonly}
        <button class="new" onclick={onnew} title={t('Create and put in the line')}>+</button>
      {/if}
    </header>
  {/if}

  <div class="split">
    <!-- The LEFT column: what is not in the line yet, most recent first.
         Dragging from here to the centre puts something in the line; from the
         centre here, takes it out. -->
    {#if !readonly}
      <section
        class="side left"
        class:shut={!showTray}
        class:over={over === 'tray'}
        {@attach (el) => target(el, { kind: 'tray' })}>
        <div class="side-head">
          <button
            class="toggle"
            aria-expanded={showTray}
            title={showTray ? t('Hide the tray') : t('Show the tray')}
            onclick={() => (showTray = !showTray)}>
            {showTray ? '◂' : '▸'} {showTray ? t('Unsequenced') : ''}
          </button>
        </div>
        {#if showTray}
          <div class="side-body">
            {#each queue as th (th.id)}{@render threadCard(th, true)}{/each}
            {#if !queue.length}
              <p class="hint">{t('Everything open is already in the line.')}</p>
            {/if}
            <div class="more" {@attach sentinel(queueMore, onqueuemore)}>
              {#if queueMore}<Loading compact label={t('Loading pending')} />{/if}
            </div>
          </div>
        {/if}
      </section>
    {/if}

    <div class="scroll">
    {#if liveSteps.length}
      <div class="line">
        {#if !readonly}{@render gap(0)}{/if}
        {#each liveSteps as s, i (s.seq)}
          <div
            class="step"
            class:now={stepNumber(s, i) === 1}
            class:over={over === `step:${s.seq}`}
            {@attach (el) => (readonly ? undefined : target(el, { kind: 'step', seq: s.seq }))}>
            <div class="rail"><span class="marker">{stepNumber(s, i)}</span></div>
            <div class="body">
              {#if stepLabel(stepNumber(s, i) - 1) || s.threads.length > 1}
                <div class="label">
                  {#if stepLabel(stepNumber(s, i) - 1)}<span>{stepLabel(stepNumber(s, i) - 1)}</span>{/if}
                  {#if s.threads.length > 1}<span class="parallel">{t('in parallel')}</span>{/if}
                </div>
              {/if}
              {#each s.threads as th (th.id)}{@render threadCard(th, !readonly)}{/each}
            </div>
          </div>
          {#if !readonly}{@render gap(i + 1)}{/if}
        {/each}
      </div>
    {:else}
      <div class="line">
        <!-- Empty, the whole line is the first step's gap: otherwise there would
             be nowhere to drop the first thread. -->
        <div
          class="empty"
          class:over={over === 'gap:0'}
          {@attach (el) => (readonly ? undefined : target(el, { kind: 'gap', at: 0 }))}>
          {readonly
            ? t('Nothing in the sequence yet.')
            : t('Drag {what} from «Unsequenced» to build the sequence.', { what: WHAT[what] ? t(WHAT[what]) : what })}
        </div>
      </div>
    {/if}

    </div>

    <!-- The RIGHT column: what is already finished, most recent first. Not a
         drop target — what is done has happened, and putting something there
         would rewrite the line's history. -->
    {#if done.length || doneMore}
      <section class="side right" class:shut={!showDone}>
        <div class="side-head">
          <button
            class="toggle"
            aria-expanded={showDone}
            title={showDone ? t('Hide what is done') : t('Show what is done')}
            onclick={() => (showDone = !showDone)}>
            {showDone ? '▸' : '◂'} {showDone ? t('✓ Done') : '✓'}
          </button>
        </div>
        {#if showDone}
          <div class="side-body">
            {#each done as th (th.id)}{@render threadCard(th, true)}{/each}
            {#if !done.length}<p class="hint">{t('Nothing finished yet.')}</p>{/if}
            <div class="more" {@attach sentinel(doneMore, ondonemore)}>
              {#if doneMore}<Loading compact label={t('Loading finished')} />{/if}
            </div>
          </div>
        {/if}
      </section>
    {/if}
  </div>
</div>

<style>
  .pane {
    display: flex;
    flex-direction: column;
    height: 100%;
    min-height: 0;
  }
  .head {
    display: flex;
    align-items: center;
    gap: 0.4rem;
    padding: 0.2rem 0.35rem 0.55rem;
  }
  .pane-name {
    font-size: 0.78rem;
    font-weight: 700;
    color: var(--muted);
  }
  .new {
    margin-left: auto;
    padding: 0 0.45rem;
    border-radius: 7px;
    color: var(--faint);
    font-size: 0.95rem;
    line-height: 1.4;
  }
  .new:hover { background: var(--hover); color: var(--text); }
  .count {
    padding: 0 0.4rem;
    border-radius: 999px;
    background: var(--hover);
    color: var(--faint);
    font-size: 0.68rem;
  }
  /* The line and the tray, side by side. The tray narrows first: the line is
     what is read, the tray is where things are taken from. */
  .split {
    flex: 1;
    min-height: 0;
    display: flex;
    gap: 0.4rem;
  }
  .scroll {
    flex: 1 1 0;
    min-width: 0;
    min-height: 0;
    overflow-y: auto;
    display: flex;
    flex-direction: column;
    gap: 0.6rem;
    padding: 0 0.2rem 0.6rem;
  }

  .toggle {
    padding: 0.25rem 0.45rem;
    border-radius: 7px;
    color: var(--faint);
    font-size: 0.74rem;
    text-align: left;
  }
  .toggle:hover { background: var(--hover); color: var(--text); }

  
  .line { display: flex; flex-direction: column; }

  .step {
    display: flex;
    gap: 0.55rem;
    padding: 0.45rem;
    border: 1px solid transparent;
    border-radius: 10px;
  }
  /* «Now» is the only thing this screen has to say at a glance. */
  .step.now {
    border-color: color-mix(in oklab, var(--accent) 45%, transparent);
    background: color-mix(in oklab, var(--accent) 12%, transparent);
  }
  .step.over {
    border-color: var(--accent);
    background: color-mix(in oklab, var(--accent) 18%, transparent);
  }

  .rail {
    flex: none;
    display: flex;
    flex-direction: column;
    align-items: center;
    width: 22px;
  }
  /* The rail continues below the number: a line, not a list of boxes. */
  .rail::after {
    content: '';
    flex: 1;
    width: 2px;
    margin-top: 0.25rem;
    border-radius: 999px;
    background: var(--line);
  }
  .marker {
    display: grid;
    place-content: center;
    width: 22px;
    height: 22px;
    border-radius: 999px;
    background: var(--hover);
    color: var(--muted);
    font-size: 0.72rem;
    font-weight: 700;
    font-variant-numeric: tabular-nums;
  }
  .now .marker { background: var(--accent); color: var(--surface-solid); }

  .body {
    flex: 1;
    min-width: 0;
    display: flex;
    flex-direction: column;
    gap: 0.35rem;
  }
  .label {
    display: flex;
    align-items: baseline;
    gap: 0.45rem;
    font-size: 0.74rem;
    font-weight: 700;
    color: var(--muted);
  }
  .now .label { color: var(--text); }
  .parallel { font-weight: 400; font-size: 0.68rem; color: var(--faint); }

  /* The gap: thin at rest so it does not split the line, generous while
     dragging, and an accent stripe when dropping there would create a step. */
  .gap {
    position: relative;
    height: 0.35rem;
    transition: height 0.12s ease;
  }
  .gap.armed { height: 1.1rem; }
  .gap.over::after {
    content: '';
    position: absolute;
    left: 0.3rem;
    right: 0.3rem;
    top: 50%;
    height: 3px;
    margin-top: -1.5px;
    border-radius: 999px;
    background: var(--accent);
  }

  .empty {
    padding: 1rem 0.8rem;
    border: 1px dashed var(--line);
    border-radius: 10px;
    color: var(--faint);
    font-size: 0.78rem;
    text-align: center;
  }
  .empty.over { border-color: var(--accent); color: var(--text); }

  .finish {
    flex: none;
    padding: 0.1rem 0.4rem;
    border-radius: 6px;
    color: var(--faint);
    font-size: 0.72rem;
  }
  .review {
    padding: 0.05rem 0.4rem;
    border-radius: 6px;
    color: var(--faint);
    font-size: 0.7rem;
    line-height: 1.4;
  }
  .review:hover { background: var(--hover); color: var(--accent); }
  .finish:hover { background: var(--hover); color: var(--text); }

  /* The three columns: what is missing, the line, and what is done. The sides
     are narrow and fixed; the centre takes what is left — it is what is read.
     If the pane narrows, they fold into a strip, like the kanban's done column. */
  .side {
    /* A third each, like the centre: the three columns are the same question
       at three moments —what is missing, what is being done, what is done— and
       none rules over the others. */
    flex: 1 1 0;
    min-width: 8rem;
    min-height: 0;
    display: flex;
    flex-direction: column;
    gap: 0.45rem;
    padding: 0.45rem;
    border: 1px dashed var(--line);
    border-radius: 10px;
    overflow-y: auto;
  }
  /* Folded it takes its button's size, not an empty column. */
  .side.shut { flex: 0 0 auto; min-width: 0; overflow: visible; }
  .side.over { border-color: var(--accent); background: color-mix(in oklab, var(--accent) 8%, transparent); }
  /* What is done has happened: it is read, it does not compete. */
  .side.right { border-style: solid; opacity: 0.75; }
  .side.right:hover { opacity: 1; }
  .side-head { display: flex; align-items: center; gap: 0.35rem; }
  .side-head .toggle { margin-right: auto; white-space: nowrap; }
  .side-body { display: flex; flex-direction: column; gap: 0.4rem; }
  /* The end sentinel: without a height of its own it never comes into view and
     the next page is never requested. */
  .more { min-height: 1px; padding: 0.2rem 0; text-align: center; }

  .hint { color: var(--faint); font-size: 0.74rem; padding: 0.2rem 0.3rem; }
</style>
