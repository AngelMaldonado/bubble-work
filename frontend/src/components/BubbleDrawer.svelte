<script lang="ts">
  import Loading from './Loading.svelte';
  import Icon from './Icon.svelte';
  import { bandFace, bandName } from '../lib/bands';
  // The bubble's interior, as a drawer from the right.
  //
  // A drawer rather than a page because opening a bubble should not lose the
  // board: the whole point of the board is comparison, and a full-page
  // navigation costs you the thing you were comparing against. v0 learned this
  // and used the same shape.
  //
  // Skeleton's Dialog underneath, so the focus trap, the escape key and the aria
  // wiring are somebody else's problem — the part that is easy to do almost
  // right and hard to do correctly.
  import { untrack } from 'svelte';
  import { Combobox, Dialog, Portal, Progress, useListCollection } from '@skeletonlabs/skeleton-svelte';
  import { ago } from '../lib/when';
  import { edgeFade } from '../lib/fade.svelte';
  import type { Lifecycle } from '../lib/api';
  import { matchingPeople, named } from '../lib/people';
  import { limited } from '../lib/limits.svelte';
  import Prose from './Prose.svelte';
  import PriorityBadge from './PriorityBadge.svelte';
  import MarkdownField from './MarkdownField.svelte';
  import Crumbs from './Crumbs.svelte';
  import { t } from '../lib/i18n';
  import SaveState from './SaveState.svelte';
  import { Autosave } from '../lib/autosave.svelte';

  let {
    open = $bindable(false),
    // Bindable, because "+ thread" is reachable from OUTSIDE the drawer — the
    // orb's right-click opens the panel already asking for the name. One field,
    // two ways in, rather than a second place to name a thread.
    naming = $bindable(false),
    name,
    project = '',
    bubble = '',
    lifecycle,
    reason = '',
    owners = [],
    cycleLeft = '',
    cyclePct = null,
    threads = [],
    closed = false,
    closure = '',
    bet = null,
    people = [],
    onopenthread,
    onnewthread,
    ondeletethread,
    onpriority,
    onowners,
    onclose,
    onreopen,
    ondelete,
    loadBrief,
    renderBrief,
    saveBrief,
    attachBrief,
  }: {
    open?: boolean;
    naming?: boolean;
    name: string;
    /** the project it belongs to, to say where you are above the title */
    project?: string;
    /** its id: which bubble what is read and saved here belongs to */
    bubble?: string;
    lifecycle: Lifecycle;
    reason?: string;
    /** who is accountable, by id. Plural because the work is. */
    owners?: string[];
    /** what is left of the cycle, in words */
    cycleLeft?: string;
    /** and the same thing as 0..100, for the bar. `null` draws no bar: a bar
     *  filled with a number nobody computed is worse than no bar. */
    cyclePct?: number | null;
    /** a bet: the cycle it was bet for, its appetite, and whether that cycle
     *  ended with it open (derived on the server) */
    bet?: { cycle: number; appetite: string; over: boolean } | null;
    /** whether it has already been closed. The band says so too, but the panel
     *  offers a different verb depending on the answer. */
    closed?: boolean;
    /** how it ended, if it did — the sentence of whoever closed it */
    closure?: string;
    /** who could be accountable for this: the workspace's roster */
    people?: { id: string; name: string; avatar?: string }[];
    onopenthread?: (seq: number) => void;
    /** create one with the name typed here */
    onnewthread?: (name: string) => void;
    ondeletethread?: (seq: number) => void;
    /** change a thread's OWN priority. Only passed to the global lead. */
    onpriority?: (seq: number, priority: string) => void;
    /** An empty list hands it back to nobody, which is a real answer and has a
     *  cost: a quiet bubble with nobody accountable is 🪦, not 😴. */
    onowners?: (ids: string[]) => void;
    onclose?: () => void;
    onreopen?: () => void;
    ondelete?: () => void;
    /** The brief the planner wrote, in markdown; empty if none. Fetched when
     *  opened and not before: it is long and rarely read. */
    loadBrief?: (bubble: string) => Promise<string>;
    /** markdown → html, with the bubble's workspace for its images */
    renderBrief?: (md: string) => Promise<string>;
    /** save it. Only passed to whoever can edit the plan: the global lead */
    saveBrief?: (bubble: string, md: string) => Promise<void>;
    /** upload an image pasted while editing */
    attachBrief?: (file: File) => Promise<{ path: string }>;
    threads?: {
      seq: number;
      title: string;
      lifecycle: Lifecycle;
      priority?: string;
      state?: string;
      owner?: string;
      age?: string;
      /** its place in the department's live line: 1 = now; 0, out */
      step?: number;
      /** in review: done by its author, waiting for someone else (drawn apart) */
      review?: boolean;
    }[];
  } = $props();

  // Two orders for the same list. "Recent" answers what moved; "Sequence",
  // what is due in this bubble and at which step of the WHOLE department's line
  // each piece is. What is not in the sequence goes last, in its usual order.
  let order = $state<'recent' | 'sequence'>('recent');
  const inLine = $derived(threads.some((t) => (t.step ?? 0) > 0));
  const shownThreads = $derived(
    order === 'recent'
      ? threads
      : [
          ...threads.filter((t) => (t.step ?? 0) > 0).sort((a, b) => (a.step ?? 0) - (b.step ?? 0)),
          ...threads.filter((t) => !(t.step ?? 0)),
        ],
  );
  const stepText = (n: number) => (n === 1 ? t('now') : n === 2 ? t('next') : t('step {n}', { n }));

  // The thread list fades at whichever edge still has list behind it, the same
  // as the project column and the board.
  const fade = edgeFade();

  let fresh = $state('');
  const nameOf = (id: string) => {
    const person = people.find((p) => p.id === id);
    return person ? named({ display_name: person.name }) : t('Person not available');
  };

  // Skeleton's Combobox, multiple. Not a native `<select multiple>`, which on a
  // Mac is a scrolling box you ⌘-click into and on every platform is a control
  // nobody recognises as "add a person". The collection is Zag's, filtered as
  // you type; who is already on it is drawn as chips underneath, because the
  // input shows what you are SEARCHING and the chips show what is true.
  let hunting = $state('');
  const shortlist = $derived(matchingPeople(people, hunting));
  // "What is it about?": the planner's brief, read right here.
  //
  // The brief is what the planner writes —why, what it includes, what is
  // known— and until now it was only visible from the planner, so whoever
  // executes did not read what was planned. It replaces the outcome that sat
  // under the name. It takes the place of the thread list instead of opening
  // another screen, and you go back with ←.
  let reading = $state(false);
  /** the brief as stored; `null` until it has been read */
  let md = $state<string | null>(null);
  let html = $state('');
  let failed = $state('');

  // Editing the plan: only the global lead, who shapes that layer. It ends by
  // saving on any exit —"Done", "← threads" or closing the drawer—; only
  // "Cancel" discards. Same rule as the planner's card: what was written is not
  // lost because of how you left.
  let editingPlan = $state(false);
  // WHOSE text is being written, fixed when it starts. Switching bubbles saves
  // what is pending, and saving it into the bubble just opened would write one
  // bubble's plan into another.
  let editingOf = '';
  let draft = $state('');
  let writing = $state(false);
  let saving = $state(false);

  async function fetchBrief() {
    if (!loadBrief) return;
    failed = '';
    md = null;
    const of = bubble;
    try {
      const got = await loadBrief(of);
      const out = got.trim() && renderBrief ? await renderBrief(got) : '';
      // Arrived late, for a bubble that is no longer open.
      if (of !== bubble) return;
      html = out;
      md = got;
    } catch (e) {
      failed = (e as Error).message;
    }
  }

  async function readBrief() {
    reading = true;
    editingPlan = false;
    await fetchBrief();
  }

  async function editBrief() {
    reading = true;
    if (md === null) await fetchBrief();
    if (md === null) return;
    draft = md;
    editingOf = bubble;
    writing = true;
    editingPlan = true;
  }

  /** Saves the description if it changed, and renders it again. */
  async function persist(): Promise<boolean> {
    if (md === null || draft === md || !saveBrief) return true;
    const text = draft, of = editingOf;
    try {
      await saveBrief(of, text);
      if (editingOf === of) {
        md = text;
        html = text.trim() && renderBrief ? await renderBrief(text) : '';
      }
      failed = '';
      return true;
    } catch (e) {
      failed = t('Not saved: {error}', { error: (e as Error).message });
      return false;
    }
  }
  // It saves on its own a moment after typing stops, like a thread's document.
  const auto = new Autosave(persist);
  $effect(() => {
    void draft;
    if (editingPlan && md !== null && untrack(() => draft !== md)) auto.touch();
  });

  /** Saves what is pending and stops editing. `false` if it could not be saved. */
  async function finishEdit(): Promise<boolean> {
    if (!editingPlan) return true;
    saving = true;
    const ok = await auto.flush();
    saving = false;
    if (!ok) return false;
    editingPlan = false;
    return true;
  }

  async function backToThreads() {
    if (await finishEdit()) reading = false;
  }

  // Another bubble, or the drawer closed: back to the list, saving first
  // whatever was being written. Opening a bubble and finding yourself reading
  // the previous one's plan would be reading the wrong thing.
  $effect(() => {
    void bubble;
    void open;
    return () => {
      untrack(() => void finishEdit());
      reading = false;
      md = null;
    };
  });

  const roster = $derived(
    useListCollection({
      items: shortlist,
      itemToString: (p: { id: string; name: string }) => p.name,
      itemToValue: (p: { id: string; name: string }) => p.id,
    }),
  );

</script>

<Dialog {open} onOpenChange={(e: { open: boolean }) => (open = e.open)}>
  <Portal>
    <!-- INSIDE the portal, like the panel it dims.
         Left outside, the backdrop renders where the drawer was declared —
         inside the scrolling pane — and that pane carries a `mask-image` for
         its edge fade. A mask establishes a containing block for fixed
         positioning, so `position: fixed; inset: 0` stopped meaning "the
         viewport" and started meaning "the pane": the board went dim and the
         sidebar beside it stayed lit, above a scrim that could not reach it. -->
    <Dialog.Backdrop class="scrim" />
    <Dialog.Positioner class="drawer-pos">
    <Dialog.Content class="drawer band-{lifecycle}">
      <header class="flex items-start gap-3">
        <!-- The band, first: it is the thing you came to find out, and it reads
             before the name does. -->
        <span class="mt-0.5 text-xl" title={reason}><Icon of={bandFace(lifecycle)} size="1.6rem" tint /></span>
        <div class="min-w-0 flex-1">
          <Crumbs parts={[project]} />
          <Dialog.Title class="truncate text-lg font-bold">{name}</Dialog.Title>
        </div>
        <Dialog.CloseTrigger class="btn btn-sm preset-tonal-surface">✕</Dialog.CloseTrigger>
      </header>

      {#if closed && closure}
        <p class="closed-note mt-2"><Icon of="trophy" /> {closure}</p>
      {/if}
      {#if bet}
        <p class="bet-note mt-2" class:over={bet.over}>
          <Icon of="chips" tint />
          {bet.appetite === 'small' ? t('Bet for cycle {n} · small batch', { n: bet.cycle }) : t('Bet for cycle {n} · big batch', { n: bet.cycle })}
          {#if bet.over && !closed}· <b>{t('over appetite: the cycle ended. Continuing it is a new bet.')}</b>{/if}
        </p>
      {/if}

      {#if reading}
        <div class="mt-3 flex items-center gap-2">
          <button class="back" onclick={backToThreads} disabled={saving}>← {t('threads')}</button>
          <span class="flex-1"></span>
          {#if editingPlan}
            <SaveState state={auto.state} />
            <button class="btn btn-sm preset-filled-primary-500" onclick={finishEdit} disabled={saving}>
              {#if saving}<Loading compact label={t('Saving bubble')} />{:else}{t('Done')}{/if}
            </button>
          {:else if saveBrief && md !== null}
            <button class="back" onclick={editBrief}>{t('edit plan')}</button>
          {/if}
        </div>
        {#if failed}<p class="failed mt-2" role="alert">{failed}</p>{/if}
        <div class="brief mt-2" class:editing={editingPlan}>
          {#if editingPlan}
            <MarkdownField aiWhat="the description of a module of work"
              bind:value={draft}
              bind:editing={writing}
              limit="bubbles.brief"
              render={renderBrief}
              onattach={attachBrief}
              fill
              placeholder={t('the plan for this: why, what it includes, what is known — paste images or type /mermaid')} />
          {:else if md === null && !failed}
            <Loading label={t('Reading bubble')} />
          {:else if html}
            <Prose compact {html} />
          {:else if md !== null}
            <p class="faint text-sm">
              {saveBrief
                ? t('No plan written yet. "edit plan" starts one right here.')
                : t('The planner has not written what this is about yet. It is written on this bubble\'s card, under "Description".')}
            </p>
          {/if}
        </div>
      {:else}

      {#if loadBrief}
        <!-- Together, no gap between: the question and its answers read as one
             sentence. -->
        <div class="about mt-2">
          <span class="faint">{t('what is it about?')}</span>
          <button class="about-go" onclick={readBrief}>{t('read the plan →')}</button>
          {#if saveBrief}
            <span class="faint" aria-hidden="true">·</span>
            <button class="about-go" onclick={editBrief}>{t('edit plan')}</button>
          {/if}
        </div>
      {/if}

      {#if onowners}
        <!-- Who is in charge is not decoration: with nobody, a bubble that cools
             falls to <Icon of="tombstone" /> instead of <Icon of="dormant" />, because there is nobody to ask.
             That is why the cost of leaving it empty is said here. -->
        <div class="owners mt-2">
          <span class="faint shrink-0">{t('in charge')}</span>
          <Combobox
            openOnClick
            class="min-w-0 flex-1"
            multiple
            placeholder={owners.length ? t('add someone…') : t('nobody')}
            collection={roster}
            value={owners}
            inputValue={hunting}
            onInputValueChange={(e: { inputValue: string }) => (hunting = e.inputValue)}
            onOpenChange={() => (hunting = '')}
            onValueChange={(e: { value: string[] }) => onowners?.(e.value)}>
            <Combobox.Control>
              <Combobox.Input autocomplete="off" data-1p-ignore data-lpignore="true" data-bwignore data-form-type="other" />
              <Combobox.Trigger />
            </Combobox.Control>
            <Portal>
              <Combobox.Positioner>
                <Combobox.Content class="who-list">
                  {#each shortlist as p (p.id)}
                    <Combobox.Item item={p}>
                      <Combobox.ItemText>{p.name}</Combobox.ItemText>
                      <Combobox.ItemIndicator />
                    </Combobox.Item>
                  {:else}
                    <p class="faint px-2 py-1 text-xs">{t('nobody else in this project')}</p>
                  {/each}
                </Combobox.Content>
              </Combobox.Positioner>
            </Portal>
          </Combobox>
        </div>
        {#if owners.length}
          <!-- The chips say what IS; the field above says what you are
               searching. Removing someone happens here, on the chip. -->
          <ul class="chips">
            {#each owners as id (id)}
              <li class="chip">
                {#if people.find((p) => p.id === id)?.avatar}
                  <img class="chip-face" src={people.find((p) => p.id === id)?.avatar} alt="" />
                {/if}
                {nameOf(id)}
                <button
                  aria-label={t('remove {name}', { name: nameOf(id) })}
                  onclick={() => onowners?.(owners.filter((x) => x !== id))}>×</button>
              </li>
            {/each}
          </ul>
        {:else}
          <p class="faint mt-1 text-xs">{t('nobody in charge · if it cools, it falls to')} <Icon of="tombstone" /></p>
        {/if}
      {:else if owners.length}
        <p class="faint mt-2 text-sm">{t('in charge: {names}', { names: owners.map(nameOf).join(', ') })}</p>
      {/if}

      <!-- The cycle, as a bar. It used to be a sentence about the last thing
           that happened, which answers "what" when the question a bubble raises
           is "how much of the window is left". -->
      <!-- The number sits BESIDE the bar, not over it: on its own line it cost
           a whole row of height to say what the bar is already showing, and it
           pushed the bar away from the subtitle it belongs to. "ciclo · quedan
           6 d" and the owner are gone for the same reason. -->
      {#if cyclePct !== null}
        <div class="mt-3 flex items-center gap-3" title={cycleLeft}>
          <Progress value={cyclePct} class="flex-1">
            <Progress.Track><Progress.Range /></Progress.Track>
          </Progress>
          <span class="faint shrink-0 text-xs tabular-nums">{cyclePct}%</span>
        </div>
      {/if}

      <div class="listhead mt-4">
        <p class="faint text-xs">
          {t('{n} threads', { n: threads.length })} · {order === 'recent' ? t('most recent first') : t('in sequence order')}
        </p>
        {#if inLine || order === 'sequence'}
          <div class="seg" role="group" aria-label={t('order')}>
            <button class:on={order === 'recent'} aria-pressed={order === 'recent'} onclick={() => (order = 'recent')}>{t('Recent')}</button>
            <button class:on={order === 'sequence'} aria-pressed={order === 'sequence'} onclick={() => (order = 'sequence')}><Icon of="compass" tint /> {t('Sequence')}</button>
          </div>
        {/if}
      </div>
      <ul class="threads mt-1 space-y-0.5" style={fade.style} {@attach fade.attach}>
        {#each shownThreads as th (th.seq)}
          <!-- Two lines, because one was hiding the half that answers "should I
               open this?": its own band and why, who has it, and how old it is.
               The title alone only answers "what is it called". -->
          <li class="tile band-{th.lifecycle}" class:sunk={th.lifecycle === 'dormant'} class:review={!!th.review}>
            <button
              class="tile-open rounded-lg px-2 py-2 text-left"
              onclick={() => onopenthread?.(th.seq)}>
              <!-- The first line keeps 28px clear on the right: that is where
                   the ✕ appears, and without the gap it landed on top of the
                   priority. Reserved rather than shifted on hover, so nothing
                   moves under the pointer. -->
              <span class="flex items-center gap-2 pr-7">
                <span class="faint shrink-0 tabular-nums">#{th.seq}</span>
                <span class="min-w-0 flex-1 truncate text-sm">{th.title}</span>
                {#if th.review}<span class="in-review" title={t('Waiting for a review')}>👀 {t('In review')}</span>{/if}
                {#if th.step}
                  <span class="step" class:now={th.step === 1} title={t("its place in the department's sequence")}><Icon of="compass" /> {stepText(th.step)}</span>
                {/if}
                <PriorityBadge
                  size="xs"
                  value={th.priority ?? ''}
                  canEdit={!!onpriority}
                  onchange={(p) => onpriority?.(th.seq, p)} />
              </span>
              <!-- The band, who has it, and how long since. The column's own
                   state — Backlog, En curso — is not on here: it is a place a
                   card sits in some other tool, and the band already answers
                   whether this is moving. -->
              <span class="faint mt-0.5 block truncate text-xs">
                <Icon of={bandFace(th.lifecycle)} tint /> {bandName(th.lifecycle)}{th.owner
                  ? ` · ${th.owner}`
                  : ''}{th.age ? ` · ${th.age}` : ''}
              </span>
            </button>
            <!-- Outside the tile's own button, so removing a thread is never a
                 mis-aimed attempt to open it. And only if there is someone to
                 ask: without a handler this × was a button that did nothing. -->
            {#if ondeletethread}
              <button
                class="tile-x"
                aria-label={t('delete thread #{seq}', { seq: th.seq })}
                onclick={() => ondeletethread?.(th.seq)}>×</button>
            {/if}

          </li>
        {/each}
      </ul>

      <!-- Pinned, like the sidebar's: creating a thread is the one action the
           panel always offers, so it sits where the panel ends rather than
           drifting down as threads are added. -->
      <div class="new-thread">
        <!-- A thread needs a NAME, and it is the only thing it needs. Asking
             for it here — rather than creating "Thread nuevo" and hoping
             somebody renames it — is the difference between a list of work and
             a list of placeholders. -->
        {#if !onnewthread}
          <!-- Nothing: on the ALL board there is no project to send a new
               thread to, and a field that cannot answer "where" fails on
               submit. It is created from its workspace's board. -->
        {:else if naming}
          <input autocomplete="off" data-1p-ignore data-lpignore="true" data-bwignore data-form-type="other"
            class="new-name"
            placeholder={t('What is it called?')}
            {@attach (el: HTMLInputElement) => el.focus()}
            bind:value={fresh} {@attach limited('threads.name')}
            onblur={() => (naming = false)}
            onkeydown={(e) => {
              if (e.key === 'Enter' && fresh.trim()) {
                onnewthread?.(fresh.trim());
                fresh = '';
                naming = false;
              }
              if (e.key === 'Escape') naming = false;
            }} />
        {:else}
          <button class="btn btn-sm w-full preset-tonal-surface" onclick={() => (naming = true)}>
            {t('+ thread')}
          </button>
        {/if}
        <!-- Under "+ thread": creating is the everyday thing and goes first;
             closing or reopening the bubble is an occasional decision. -->
        {#if closed && onreopen}
          <!-- A closed bubble can be reopened: closing it was a decision, not a
               deletion, and the model says it can be redefined. -->
          <button class="verb mt-2" onclick={() => onreopen?.()}>{t('Reopen the bubble')}</button>
        {:else if onclose}
          <button class="verb mt-2" onclick={() => onclose?.()}>{t('Close the bubble')}</button>
        {/if}
      </div>
      {/if}
      {#if ondelete}<button class="delete-bubble" onclick={ondelete}><Icon of="trash" danger /> {t('Delete bubble')}</button>{/if}
    </Dialog.Content>
    </Dialog.Positioner>
  </Portal>
</Dialog>

<style>
  .delete-bubble { display: flex; align-items: center; justify-content: center; width: 100%; gap: 0.35rem; margin-top: 0.5rem; font-size: 0.8rem; color: var(--color-error-500); border: 1px solid var(--border); padding: 0.5rem; border-radius: 8px; }
  .delete-bubble:hover { background: color-mix(in oklab, var(--color-error-500) 10%, transparent); }

  .closed-note {
    margin: 0;
    padding: 0.35rem 0.55rem;
    border-radius: 9px;
    background: var(--hover);
    color: var(--muted);
    font-size: 0.82rem;
  }

  .owners { display: flex; align-items: center; gap: 0.5rem; font-size: 0.82rem; }
  /* The same density as the planner's fields: one kind of box across the
     product, so a combobox here does not look like another app's. The input
     brings Skeleton's field style — its own radius and padding — which inside
     the control reads as a box drawn inside another. */
  .owners :global([data-scope='combobox'][data-part='root']) { min-width: 0; width: 100%; }
  .owners :global([data-scope='combobox'][data-part='control']) {
    display: flex;
    align-items: center;
    gap: 0.35rem;
    width: 100%;
    min-height: 2rem;
    padding: 0.1rem 0.4rem;
    border: 1px solid var(--line);
    border-radius: 8px;
    background: var(--surface);
  }
  .owners :global([data-scope='combobox'][data-part='control']:focus-within) {
    border-color: color-mix(in oklab, var(--accent) 60%, transparent);
  }
  .owners :global(input) {
    min-width: 0;
    padding: 0.15rem 0.25rem;
    border: none;
    border-radius: 0;
    background: transparent;
    box-shadow: none;
    color: var(--text);
    font-size: 0.82rem;
    outline: none;
  }
  .owners :global([data-scope='combobox'][data-part='trigger']) {
    flex: none;
    color: var(--faint);
    font-size: 0.8rem;
  }
  /* The list is portalled to <body>, out of reach of an ancestor selector:
     it is styled by its class, the only thing that travels with it. */
  :global(.who-list) { min-width: max(var(--reference-width, 0px), 13rem); }
  :global(.who-list [data-part='item']) {
    display: flex;
    align-items: center;
    gap: 0.45rem;
    padding: 0.3rem 0.6rem;
    border-radius: 7px;
    font-size: 0.84rem;
  }

  /* The margin lives HERE, not in a utility: `.chips { margin: 0 }` with
     Svelte's scope attribute beats `mt-2.5` in specificity, so the Tailwind
     class applied and moved nothing. */
  .chips {
    display: flex;
    flex-wrap: wrap;
    gap: 0.35rem;
    margin: 0.7rem 0 0;
    padding: 0;
    list-style: none;
  }
  .chip {
    display: inline-flex;
    align-items: center;
    gap: 0.3rem;
    padding: 0.1rem 0.35rem 0.1rem 0.5rem;
    border: 1px solid var(--line);
    border-radius: 999px;
    background: var(--surface);
    color: var(--muted);
    font-size: 0.76rem;
  }
  .chip-face { width: 16px; height: 16px; margin-left: -0.3rem; border-radius: 999px; object-fit: cover; }
  .chip button { color: var(--faint); font-size: 0.9rem; line-height: 1; }
  .chip button:hover { color: var(--text); }

  /* The panel's destructive verb, low-key: always in view and must not
     compete with "+ thread", which is what gets pressed every day. */
  .verb {
    width: 100%;
    padding: 0.35rem 0.6rem;
    border: 1px solid var(--line);
    border-radius: 9px;
    background: transparent;
    color: var(--muted);
    font-size: 0.82rem;
  }
  .verb:hover { background: var(--hover); color: var(--text); }

  .new-name {
    width: 100%;
    padding: 0.4rem 0.6rem;
    border: 1px solid var(--accent, var(--line));
    border-radius: 9px;
    background: var(--surface);
    color: var(--text);
    font-size: 0.9rem;
  }

  /* The panel is a column: header and the new-thread button hold still, the
     list is the only part that moves. */
  :global(.drawer) {
    display: flex;
    flex-direction: column;
  }
  /* A row like "in charge": faint label on the left, what can be done on the
     right. */
  /* A row like "in charge": the question, and right beside it what can be done
     with it. */
  .listhead { display: flex; flex: none; align-items: center; justify-content: space-between; gap: 0.5rem; }
  .listhead p { margin: 0; }
  .seg { display: inline-flex; padding: 2px; border: 1px solid var(--line); border-radius: 8px; background: var(--surface); }
  .seg button { padding: 0.05rem 0.45rem; border-radius: 6px; color: var(--faint); font-size: 0.7rem; }
  .seg button.on { background: var(--hover); color: var(--text); font-weight: 600; }
  .step {
    flex: none;
    padding: 0 0.4rem;
    border-radius: 999px;
    background: var(--hover);
    color: var(--muted);
    font-size: 0.66rem;
    white-space: nowrap;
  }
  .step.now { background: color-mix(in oklab, var(--accent) 22%, transparent); color: var(--text); font-weight: 600; }
  .about {
    display: flex;
    align-items: center;
    gap: 0.45rem;
    width: 100%;
    padding: 0.3rem 0;
    font-size: 0.85rem;
  }
  .about-go { color: var(--muted); }
  .about-go:hover { color: var(--text); text-decoration: underline; }
  .failed {
    margin: 0;
    padding: 0.4rem 0.6rem;
    border-radius: 8px;
    background: color-mix(in oklab, var(--color-error-500) 12%, transparent);
    color: var(--text);
    font-size: 0.8rem;
  }
  .back {
    align-self: flex-start;
    padding: 0.2rem 0.5rem;
    border-radius: 8px;
    color: var(--muted);
    font-size: 0.82rem;
  }
  .back:hover { background: var(--hover); color: var(--text); }
  /* While editing, the field stretches to the bottom and scrolls inside: the
     container does not scroll, it only gives it the height. */
  .brief.editing {
    display: flex;
    flex-direction: column;
    overflow: hidden;
    padding-bottom: 0.25rem;
  }
  /* The brief takes the list's place, and scrolls the same way. */
  .brief {
    flex: 1 1 auto;
    min-height: 0;
    overflow-y: auto;
    margin-inline: -1.25rem;
    padding-inline: 1.25rem;
    scrollbar-width: thin;
  }

  .threads {
    flex: 1 1 auto;
    min-height: 0;
    overflow-y: auto;
    /* The bar rides the panel's own edge rather than floating inside the
       padding, as it does in the sidebar. */
    margin-inline: -1.25rem;
    padding-inline: 1.25rem;
    scrollbar-width: thin;
    scrollbar-color: color-mix(in oklab, var(--muted) 35%, transparent) transparent;
  }
  /* The ✕ is positioned ON the tile rather than beside it: taking a column of
     its own narrowed every title by 26px to serve an action used once. */
  .tile { position: relative; }
  .tile-open { display: block; width: 100%; }
  /* Driven from the TILE, not from the button. With the hover on the button
     itself, moving onto the ✕ — which is a sibling, not a child — dropped the
     highlight, so the row you were about to act on stopped looking like the row
     you were about to act on. */
  .tile:hover .tile-open,
  .tile:focus-within .tile-open { background: var(--hover); }
  .tile-x {
    position: absolute;
    top: 4px;
    right: 4px;
    width: 24px;
    height: 24px;
    display: grid;
    place-content: center;
    border-radius: 7px;
    background: var(--surface-solid);
    color: var(--faint);
    font-size: 1rem;
    line-height: 1;
    opacity: 0;
    transition: opacity 0.12s ease;
  }
  /* Only on the tile being pointed at. A column of permanent ✕ is a column of
     invitations to delete something. Focus counts as pointing: otherwise the
     button exists for a mouse and for nobody else. */
  .tile:hover .tile-x,
  .tile:focus-within .tile-x { opacity: 1; }
  .tile-x:hover { background: var(--hover); color: var(--text); }

  .new-thread {
    flex: none;
    margin-top: auto;
    padding-top: 0.6rem;
    border-top: 1px solid var(--line);
  }
  .new-thread button { transition: background 0.14s ease, color 0.14s ease; }
  .new-thread button:hover {
    background: var(--hover);
    color: var(--text);
  }

  /* The bar takes the BAND's accent: the drawer already says which band it is,
     and a black bar in a hot bubble is a second colour saying nothing. */
  :global(.drawer [data-scope='progress'][data-part='range']) {
    background: var(--accent);
  }

  /* Skeleton positions a dialog centred. A drawer is the same component pinned
     to one edge, which is a placement decision rather than a different widget. */
  /* `.scrim` itself lives in app.css now — one dimming for every modal. What is
     left here is only where this one sits in the stack. */
  :global(.scrim) { z-index: var(--z-drawer-scrim); }
  :global(.drawer-pos) {
    position: fixed;
    inset: 0;
    z-index: var(--z-drawer);
    display: flex;
    justify-content: flex-end;
    pointer-events: none;
  }
  :global(.drawer) {
    pointer-events: auto;
    height: 100vh;
    /* Wide enough for two lines of thread without either wrapping. */
    width: min(560px, 96vw);
    overflow: hidden;
    /* Bottom equal to the sides. It was 1.5rem against 1.25rem, which reads as
       the button sitting slightly low rather than as deliberate breathing
       room. */
    padding: 1.15rem 1.25rem 1.25rem;
    background: var(--surface-solid);
    border-left: 1px solid var(--line);
    box-shadow: -24px 0 60px var(--shadow-strong);
    animation: slide 0.22s cubic-bezier(0.2, 0.8, 0.3, 1);
  }
  @keyframes slide {
    from {
      transform: translateX(24px);
      opacity: 0.4;
    }
  }
  @media (prefers-reduced-motion: reduce) {
    :global(.drawer) { animation: none; }
  }
  .bet-note { display: flex; align-items: center; gap: 0.4rem; flex-wrap: wrap; padding: 0.4rem 0.6rem; border-radius: 10px; background: color-mix(in oklab, var(--accent) 8%, transparent); font-size: 0.85rem; }
  .bet-note.over { background: color-mix(in oklab, var(--color-error-500) 12%, transparent); }
  .bet-note.over b { color: var(--color-error-500); }
  /* In review: a violet edge and tint, and its pill: it waits on someone else. */
  .tile.review { box-shadow: inset 3px 0 0 #7c5cff; background: color-mix(in oklab, #7c5cff 9%, transparent); border-radius: 0.5rem; }
  .in-review {
    flex: none; padding: 0.05rem 0.45rem; border-radius: 999px; background: #7c5cff; color: white;
    font-size: 0.66rem; font-weight: 800; white-space: nowrap;
  }
</style>
