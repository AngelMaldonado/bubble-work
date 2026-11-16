<script lang="ts" module>
  import Icon from './Icon.svelte';
  export type Hit = {
    id: string;
    kind: string;
    icon: string;
    title: string;
    hint?: string;
    /** where this row goes in the list. Rows keep the caller's order inside it. */
    group?: string;
  };

  /** A verb typed rather than clicked. Reached with `/`. */
  export type Command = {
    id: string;
    icon: string;
    title: string;
    hint?: string;
    run: () => void;
  };
</script>

<script lang="ts">
  import Loading from './Loading.svelte';
  // One field that finds a thread, a bubble or a page — and, when something is
  // waiting on a pick, hands it back instead of navigating.
  //
  // It is the same field in both cases on purpose: "relate this thread to
  // another" and "take me to that thread" are the same act of finding, and
  // giving each its own control is how a picker ends up nailed to the bottom of
  // a sidebar answering the second half of the question first.
  //
  // Three things share it, in this order, because that is the order of how sure
  // the answer is:
  //   · what the browser already holds — threads and bubbles, matched fuzzily,
  //     with no round trip, so the list moves with the keys;
  //   · what only the server can answer — the text INSIDE the documents, asked
  //     for after a pause, because a request per keystroke is a request per
  //     keystroke;
  //   · commands, which are not found but named, and so live behind `/`.
  //
  // And it captures: whatever is typed can always go to the team's Dump (the
  // last row), and `/brain …` keeps it in one's private Brain instead.
  import { Dialog, Portal } from '@skeletonlabs/skeleton-svelte';
  import SearchIcon from '@lucide/svelte/icons/search';
  import { pieces, rank, type Range } from '../lib/fuzzy';
  import { tick } from 'svelte';
  import { t } from '../lib/i18n';

  let {
    open = $bindable(false),
    items = [],
    /** hits from the server's search over the document text */
    found = [],
    /** the verbs behind `/` */
    commands = [],
    /** the server is still answering the query being typed */
    searching = false,
    /** shown in place of the placeholder while something is waiting on a pick */
    prompt = '',
    /** ask the server. Called after a pause, never per keystroke. */
    onquery,
    onpick,
    oncapture,
  }: {
    open?: boolean;
    items?: Hit[];
    found?: Hit[];
    commands?: Command[];
    searching?: boolean;
    prompt?: string;
    onquery?: (q: string) => void;
    onpick?: (hit: Hit) => void;
    /** keep what was typed: in the team's Dump, or in one's Brain */
    oncapture?: (text: string, where: 'dump' | 'brain') => void;
  } = $props();

  let q = $state('');
  let cursor = $state(0);

  /** `/` at the start is the mode switch, and the rest is the command's name. */
  const slash = $derived(q.startsWith('/'));
  const term = $derived(slash ? q.slice(1) : q.trim());

  type Row =
    | { kind: 'head'; key: string; label: string }
    | { kind: 'hit'; key: string; hit: Hit; ranges: Range[] }
    | { kind: 'cmd'; key: string; cmd: Command; ranges: Range[] }
    | { kind: 'cap'; key: string; text: string; where: 'dump' | 'brain' };

  /** `/brain …`: what follows goes to the Brain. */
  const brainText = $derived(/^\/brain\b/i.test(q) ? q.replace(/^\/brain\b\s*/i, '').trim() : null);

  const rows = $derived.by((): Row[] => {
    const out: Row[] = [];
    if (slash) {
      if (oncapture && brainText !== null) {
        if (brainText) out.push({ kind: 'cap', key: 'cap:brain', text: brainText, where: 'brain' });
        return out;
      }
      for (const c of rank(term, commands, (c) => c.title)) {
        out.push({ kind: 'cmd', key: 'c:' + c.id, cmd: c, ranges: c.match.ranges });
      }
      return out;
    }

    // Grouped, with the caller's order preserved inside each group: threads
    // before bubbles is a real signal, and a sort that flattens it looks random.
    const ranked = term ? rank(term, items, (i) => i.title + ' ' + (i.hint ?? '')) : items.map((i) => ({ ...i, match: { score: 0, ranges: [] as Range[] } }));
    const groups = new Map<string, typeof ranked>();
    for (const r of ranked) {
      const g = r.group ?? '';
      let list = groups.get(g);
      if (!list) groups.set(g, (list = []));
      list.push(r);
    }
    for (const [label, list] of groups) {
      if (label) out.push({ kind: 'head', key: 'h:' + label, label });
      for (const r of list) out.push({ kind: 'hit', key: 'i:' + r.id, hit: r, ranges: r.match.ranges });
    }

    // The server's hits are already the answer to this exact query; ranking them
    // again against the same string only reorders somebody else's ordering.
    if (found.length) {
      out.push({ kind: 'head', key: 'h:texto', label: t('In the text') });
      for (const f of found) out.push({ kind: 'hit', key: 'f:' + f.id, hit: f, ranges: [] });
    }
    // Always last: what was typed, kept as it is.
    if (oncapture && term) {
      out.push({ kind: 'head', key: 'h:cap', label: t('Capture') });
      out.push({ kind: 'cap', key: 'cap:dump', text: term, where: 'dump' });
    }
    return out;
  });

  /** Only these can be picked; headings are furniture. */
  const pickable = $derived(rows.filter((r) => r.kind !== 'head'));

  // The cursor is an index into a list that changes as you type; clamping it
  // here is what stops Enter from picking whatever happens to be at position 7.
  $effect(() => {
    if (cursor > pickable.length - 1) cursor = Math.max(0, pickable.length - 1);
  });
  $effect(() => {
    if (open) {
      q = '';
      cursor = 0;
    }
  });

  // The pause before asking the server. Long enough that typing a word is one
  // request and not six; short enough that stopping to think shows the answer.
  let timer: ReturnType<typeof setTimeout> | undefined;
  $effect(() => {
    const ask = slash ? '' : term;
    clearTimeout(timer);
    if (!onquery) return;
    timer = setTimeout(() => onquery(ask), 180);
    return () => clearTimeout(timer);
  });

  // The list scrolls inside. Moving with the arrows without the list following
  // the cursor is choosing something unseen: the marked row is brought into
  // view —just enough, not centred—, and on the first one it scrolls all the
  // way up so its group's heading can be read.
  let list = $state<HTMLUListElement | null>(null);
  // While navigating by keyboard, a still mouse does not rule: as the list
  // scrolls, the row left under the pointer would get `mouseenter` and take the
  // cursor. Actually moving the mouse gives it back.
  let byKeys = false;
  const hover = (i: number) => {
    if (!byKeys) cursor = i;
  };
  async function reveal() {
    byKeys = true;
    await tick();
    if (!list) return;
    if (cursor === 0) {
      list.scrollTop = 0;
      return;
    }
    list.querySelector<HTMLElement>('.hit.on')?.scrollIntoView({ block: 'nearest' });
  }

  function keys(e: KeyboardEvent) {
    if (e.key === 'ArrowDown' || (e.key === 'n' && e.ctrlKey)) {
      e.preventDefault();
      cursor = Math.min(cursor + 1, pickable.length - 1);
      reveal();
    } else if (e.key === 'ArrowUp' || (e.key === 'p' && e.ctrlKey)) {
      e.preventDefault();
      cursor = Math.max(cursor - 1, 0);
      reveal();
    } else if (e.key === 'Enter') {
      e.preventDefault();
      run(pickable[cursor]);
    }
  }

  function run(row?: Row) {
    if (!row || row.kind === 'head') return;
    open = false;
    if (row.kind === 'cmd') row.cmd.run();
    else if (row.kind === 'cap') oncapture?.(row.text, row.where);
    else onpick?.(row.hit);
  }

  /** The index a row has among the pickable ones — headings do not take a turn. */
  function index(row: Row): number {
    return pickable.indexOf(row as (typeof pickable)[number]);
  }
</script>

<Dialog {open} onOpenChange={(e: { open: boolean }) => (open = e.open)}>
  <Portal>
    <Dialog.Backdrop
      class="scrim"
      style="z-index: var(--z-drawer-scrim)" />
    <!-- Near the top, not centred: the list grows downward, and a box that
         grows from the middle of the screen moves the field you are typing in. -->
    <Dialog.Positioner
      class="fixed inset-0 flex items-start justify-center p-4 pt-[12vh]"
      style="z-index: var(--z-drawer)">
      <Dialog.Content class="omni card bg-surface-100-900 w-full max-w-xl p-0 shadow-xl">
        <label class="field">
          <SearchIcon class="size-4 shrink-0" />
          <!-- svelte-ignore a11y_autofocus -->
          <input autocomplete="off" data-1p-ignore data-lpignore="true" data-bwignore data-form-type="other"
            bind:value={q}
            onkeydown={keys}
            placeholder={prompt || t('Search, or "/" for a command…')}
            {@attach (el: HTMLInputElement) => el.focus()} />
          {#if searching}<span class="wait"><Loading compact label={t('Searching')} /></span>{/if}
          <kbd>esc</kbd>
        </label>

        <ul class="hits" bind:this={list} onmousemove={() => (byKeys = false)}>
          {#each rows as r (r.key)}
            {#if r.kind === 'head'}
              <li class="head">{r.label}</li>
            {:else if r.kind === 'cap'}
              {@const i = index(r)}
              <li>
                <button class="hit" class:on={i === cursor} onmouseenter={() => hover(i)} onclick={() => run(r)}>
                  <span class="ico"><Icon of={r.where === 'brain' ? 'brain' : 'dump'} /></span>
                  <span class="t">{r.where === 'brain' ? t('Keep in your Brain:') : t('Dump:')} <b>{r.text}</b></span>
                  <span class="kind">{r.where === 'brain' ? t('private') : t('team')}</span>
                </button>
              </li>
            {:else if r.kind === 'cmd'}
              {@const i = index(r)}
              <li>
                <button class="hit" class:on={i === cursor} onmouseenter={() => hover(i)} onclick={() => run(r)}>
                  <span class="ico"><Icon of={r.cmd.icon} /></span>
                  <span class="t">
                    {#each pieces(r.cmd.title, r.ranges) as p}<span class:hi={p.on}>{p.text}</span>{/each}
                  </span>
                  {#if r.cmd.hint}<span class="hint">{r.cmd.hint}</span>{/if}
                  <span class="kind">{t('command')}</span>
                </button>
              </li>
            {:else}
              {@const i = index(r)}
              <li>
                <button class="hit" class:on={i === cursor} onmouseenter={() => hover(i)} onclick={() => run(r)}>
                  <span class="ico"><Icon of={r.hit.icon} /></span>
                  <span class="t">
                    {#each pieces(r.hit.title, r.ranges) as p}<span class:hi={p.on}>{p.text}</span>{/each}
                  </span>
                  {#if r.hit.hint}<span class="hint">{r.hit.hint}</span>{/if}
                  <span class="kind">{r.hit.kind}</span>
                </button>
              </li>
            {/if}
          {/each}
          {#if !pickable.length}
            <li class="none">
              {#if slash && brainText !== null}{t('Type what to keep after /brain')}
              {:else if slash}{t('No command with "{term}"', { term })}
              {:else if searching}{t('Searching "{term}"…', { term })}
              {:else}{t('Nothing with "{term}"', { term })}{/if}
            </li>
          {/if}
        </ul>
      </Dialog.Content>
    </Dialog.Positioner>
  </Portal>
</Dialog>

<style>
  /* Skeleton ships no CSS for Dialog; the surface comes from its own utilities
     (`card bg-surface-100-900 shadow-xl`) and only the two things it cannot
     know are ours: the list must be able to scroll inside the panel, and the
     panel must clip its own rounded corners. */
  :global(.omni) {
    display: flex;
    flex-direction: column;
    max-height: 70vh;
    overflow: hidden;
  }

  .field {
    display: flex;
    align-items: center;
    gap: 0.6rem;
    padding: 0.85rem 1rem;
    border-bottom: 1px solid var(--line);
    color: var(--faint);
  }
  .field input {
    flex: 1;
    min-width: 0;
    border: none;
    background: transparent;
    color: var(--text);
    font-size: 1rem;
    outline: none;
  }
  .wait { flex: none; font-size: 0.8rem; }
  kbd {
    flex: none;
    padding: 0 0.35rem;
    border: 1px solid var(--line);
    border-radius: 6px;
    font-size: 0.7rem;
  }

  .hits {
    flex: 1;
    min-height: 0;
    overflow-y: auto;
    margin: 0;
    padding: 0.35rem;
    list-style: none;
  }
  .head {
    padding: 0.55rem 0.6rem 0.25rem;
    color: var(--faint);
    font-size: 0.68rem;
    letter-spacing: 0.08em;
    text-transform: uppercase;
  }
  .hit {
    display: flex;
    align-items: center;
    gap: 0.6rem;
    width: 100%;
    padding: 0.5rem 0.6rem;
    border: none;
    border-radius: 9px;
    background: transparent;
    color: var(--muted);
    text-align: left;
  }
  /* One highlight, driven by the cursor — the pointer moves it rather than
     drawing a second one, so the keyboard and the mouse never disagree about
     what Enter will open. */
  .hit.on { background: var(--hover); color: var(--text); }
  .ico { flex: none; }
  .t { min-width: 0; flex: 1; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  /* The characters that earned the row its place. Weight and colour, never a
     background: a highlight that boxes every other letter is unreadable. */
  .hi { color: var(--text); font-weight: 650; }
  .hint, .kind { flex: none; font-size: 0.72rem; color: var(--faint); }
  .kind {
    padding: 0 0.4rem;
    border-radius: 999px;
    background: var(--hover);
  }
  .none { padding: 1rem; color: var(--faint); font-size: 0.85rem; }
</style>
