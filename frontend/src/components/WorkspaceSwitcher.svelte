<script lang="ts">
  // Alt+Tab, for workspaces.
  //
  // Shift is the key you HOLD and Tab the one that advances, as Windows uses
  // Alt: Shift+Tab opens and takes a step, more Tabs keep advancing, releasing
  // Shift confirms. Arrows move without confirming, a letter jumps to the next
  // workspace starting with it, and Esc takes you back where you were.
  //
  // Shift+Tab is ALSO how a keyboard user walks focus backwards, and that is not
  // a shortcut worth breaking. So it is only taken when focus is on the board:
  // inside a field, an editor or a menu the browser keeps it.
  import { api } from '../lib/api';
  import { isEditable } from '../lib/keys';
  import { allUrl, boardUrl } from '../lib/routes';
  import { t } from '../lib/i18n';

  let {
    workspaces,
    current,
    enabled = true,
    onpick,
  }: {
    workspaces: { id: string; slug: string; name: string }[];
    /** the slug on screen, or "" when what is shown is All */
    current: string;
    /** the board suppresses it while a modal, the omnibar or a menu owns the
     *  keyboard: those have their own idea of what Tab and Escape mean */
    enabled?: boolean;
    onpick: (url: string) => void;
  } = $props();

  type Entry = { slug: string; name: string; count: number | null };

  const RECENT_CAP = 12;
  const KEY = 'bw.recent-workspaces';

  // The recency ring lives in the browser because it belongs to THIS browser:
  // which of your projects you were in a minute ago is not a team fact.
  let recent = $state<string[]>(read());
  function read(): string[] {
    try {
      const raw = JSON.parse(localStorage.getItem(KEY) ?? '[]');
      return Array.isArray(raw) ? raw.filter((x) => typeof x === 'string') : [];
    } catch {
      return [];
    }
  }
  /** Records the visit: moves the destination to the front of the ring.
   *
   *  Hung on `current` and not on this panel on purpose: workspaces change from
   *  the column, from ⌘K and from here, and a ring that only counts its own
   *  jumps silently drifts until it points where you no longer are. */
  function touch(slug: string): void {
    if (recent[0] === slug) return;
    recent = [slug, ...recent.filter((s) => s !== slug)].slice(0, RECENT_CAP);
    try {
      localStorage.setItem(KEY, JSON.stringify(recent));
    } catch {
      // A browser that cannot store keeps the ring in memory, which serves for
      // the session. No reason not to switch workspace.
    }
  }

  $effect(() => touch(current));

  // How many bubbles each one has. Asked when the panel OPENS, and once: inside
  // a workspace, the board on screen only knows about that one, and a figure
  // saying 0 for the others lies worse than a tile with no figure.
  let counts = $state<Record<string, number> | null>(null);
  let asked = false;
  async function countBubbles(): Promise<void> {
    if (asked) return;
    asked = true;
    try {
      const b = await api.allBoard();
      const n: Record<string, number> = {};
      for (const x of b.bubbles) n[x.workspace] = (n[x.workspace] ?? 0) + 1;
      counts = n;
    } catch {
      counts = null; // no figures, just tiles: the panel still works
    }
  }

  // "All" is IN the ring, not apart: it is a real destination, and without it
  // there is no way back to the whole board without the mouse.
  //
  // ORDERED BY RECENCY, current first — the property that makes this an Alt+Tab
  // and not a list. Alphabetically, the neighbour you never visit sits next to
  // the one you use all day, so a quick Shift+Tab landed anywhere and you had
  // to read the panel to get back. Now the second tile is always where you came
  // from: one tap to leave, one to return.
  //
  // What was never visited in this browser goes last, keeping its own order —
  // a stable place to look, instead of an arbitrary one.
  const entries = $derived.by<Entry[]>(() => {
    const c = counts;
    const all: Entry = {
      slug: '',
      name: t('All'),
      count: c ? Object.values(c).reduce((n, x) => n + x, 0) : null,
    };
    const live: Entry[] = [
      all,
      ...workspaces.map((w) => ({
        slug: w.slug,
        name: w.name,
        count: c ? (c[w.id] ?? 0) : null,
      })),
    ];
    const rank = new Map(recent.map((s, i) => [s, i]));
    const seen = rank.size;
    return live
      // Unvisited ones index at `seen + i`, past every visited rank, so they
      // fall behind keeping their order. Every key is distinct, so the order is
      // total and cannot reshuffle between renders.
      .map((e, i) => ({ e, key: rank.get(e.slug) ?? seen + i }))
      .sort((a, b) => a.key - b.key)
      .map((x) => x.e);
  });

  let open = $state(false);
  let idx = $state(0);
  /** what was shown when this opened — what Escape goes back to */
  let before = $state('');

  function show(): void {
    before = current;
    countBubbles();
    // The ring has the current one first, so this is 0 normally — but it is
    // derived rather than assumed, because a workspace deleted underfoot can
    // leave focus elsewhere, and stepping from the wrong tile sends you to a
    // project you were never in.
    idx = Math.max(
      0,
      entries.findIndex((e) => e.slug === current),
    );
    open = true;
  }

  function step(by: number): void {
    const n = entries.length;
    idx = (idx + by + n) % n;
  }

  const urlOf = (slug: string) => (slug ? boardUrl(slug) : allUrl);

  function commit(): void {
    open = false;
    const target = entries[idx];
    if (!target) return;
    touch(target.slug);
    if (target.slug !== current) onpick(urlOf(target.slug));
  }

  function cancel(): void {
    open = false;
    if (current !== before) onpick(urlOf(before));
  }

  // Jumps to the NEXT entry starting with that letter — "next" and not
  // "first", so repeating the key walks among those that share it.
  function jump(letter: string): void {
    const n = entries.length;
    for (let i = 1; i <= n; i++) {
      const cand = entries[(idx + i) % n];
      if (cand.name.toLowerCase().startsWith(letter)) {
        idx = (idx + i) % n;
        return;
      }
    }
  }

  // Two letters, always. A workspace name is free text and real ones can be
  // hostnames, which fit in no square tile — and a tile that resizes per
  // workspace stops reading as a grid. The initials are decoration that anchors
  // the eye; the name underneath is what identifies.
  const initials = (e: Entry) =>
    e.name
      .replace(/[^\p{L}\p{N}]/gu, '')
      .slice(0, 2)
      .toUpperCase();

  function onKeyDown(e: KeyboardEvent): void {
    if (!open) {
      if (!enabled || !e.shiftKey || e.key !== 'Tab') return;
      if (isEditable(e.target)) return; // tabbing backwards still belongs to the browser
      if (entries.length < 2) return; // nothing to switch between
      e.preventDefault();
      show();
      step(1);
      return;
    }

    switch (e.key) {
      // Shift is HELD the whole time, so Tab cannot also mean "backwards" as
      // Alt+Shift+Tab does on Windows. The arrows are the way back.
      case 'Tab':
      case 'ArrowRight':
      case 'ArrowDown':
        e.preventDefault();
        step(1);
        return;
      case 'ArrowLeft':
      case 'ArrowUp':
        e.preventDefault();
        step(-1);
        return;
      case 'Home':
        e.preventDefault();
        idx = 0;
        return;
      case 'End':
        e.preventDefault();
        idx = entries.length - 1;
        return;
      case 'Enter':
        e.preventDefault();
        commit();
        return;
      case 'Escape':
        e.preventDefault();
        cancel();
        return;
    }
    if (e.key?.length === 1 && !e.ctrlKey && !e.metaKey && !e.altKey) {
      e.preventDefault();
      jump(e.key.toLowerCase());
    }
  }

  // Releasing the held key confirms — the whole point of the metaphor.
  function onKeyUp(e: KeyboardEvent): void {
    if (open && e.key === 'Shift') commit();
  }

  // A window losing focus mid-switch cannot leave the panel stuck over the
  // board with no key to dismiss it.
  function onBlur(): void {
    if (open) cancel();
  }
</script>

<!-- In the CAPTURE phase.

     In the bubble phase, anyone in between calling `stopPropagation` —a Zag
     menu left listening, a dialog layer not unmounted— switches the shortcut
     off app-wide without a trace: it stops working and there is no error to
     look at. In capture it arrives before anyone, and whoever really owns the
     keyboard is already covered by `isEditable`. -->
<svelte:window onkeydowncapture={onKeyDown} onkeyup={onKeyUp} onblur={onBlur} />

{#if open}
  <!-- svelte-ignore a11y_click_events_have_key_events -->
  <!-- svelte-ignore a11y_no_static_element_interactions -->
  <div class="scrim" onclick={cancel}>
    <div
      class="panel"
      role="dialog"
      tabindex="-1"
      aria-modal="true"
      aria-label={t('Switch project')}
      onclick={(e) => e.stopPropagation()}>
      <div class="tiles">
        {#each entries as e, i (e.slug)}
          <button
            class="tile"
            class:on={i === idx}
            aria-current={i === idx}
            onmouseenter={() => (idx = i)}
            onclick={commit}>
            <span class="mark" class:allmark={e.slug === ''}>
              {e.slug === '' ? '∗' : initials(e)}
            </span>
            <span class="name">{e.name}</span>
            <span class="count">
              {#if e.count !== null}{e.count === 1 ? t('1 bubble') : t('{n} bubbles', { n: e.count })}{/if}
            </span>
          </button>
        {/each}
      </div>
      <p class="hint">{t('Tab advances · ← → move · release Shift to go · Esc cancels')}</p>
    </div>
  </div>
{/if}

<style>
  .scrim {
    position: fixed;
    inset: 0;
    z-index: 300;
    display: grid;
    place-items: center;
    padding: 1.5rem;
    background: oklch(0.12 0.02 265 / 0.5);
    backdrop-filter: blur(6px);
    -webkit-backdrop-filter: blur(6px);
  }
  .panel {
    max-width: min(92vw, 60rem);
    max-height: 80vh;
    overflow-y: auto;
    padding: 1.1rem 1.15rem 0.85rem;
    border-radius: 20px;
    background: var(--surface-solid);
    border: 1px solid var(--line);
    box-shadow: 0 30px 80px var(--shadow-strong);
    font-family: var(--sans);
  }
  .tiles {
    display: flex;
    flex-wrap: wrap;
    justify-content: center;
    gap: 0.5rem;
  }
  .tile {
    width: 9.5rem;
    display: grid;
    justify-items: center;
    gap: 0.3rem;
    padding: 0.85rem 0.5rem 0.7rem;
    border-radius: 14px;
    border: 1px solid transparent;
    background: transparent;
    color: var(--text);
    font-family: inherit;
    cursor: pointer;
  }
  /* The selection ring IS the whole interface: it must read at a glance, from
     the corner of the eye, while a key is held. With `--hot` because it is the
     liveliest accent in the system and the only one that already means "this is
     what is happening"; v0 used a `--wip` that does not exist here, and a
     color-mix over a missing variable is an invalid declaration: the chosen
     tile looked like the rest. */
  .tile.on {
    background: color-mix(in oklab, var(--hot) 14%, transparent);
    border-color: color-mix(in oklab, var(--hot) 55%, var(--line));
  }
  .mark {
    display: grid;
    place-items: center;
    width: 2.6rem;
    height: 2.6rem;
    border-radius: 12px;
    background: color-mix(in oklab, var(--text) 8%, transparent);
    border: 1px solid var(--line);
    font-size: 0.9rem;
    font-weight: 800;
    letter-spacing: 0.03em;
    color: var(--muted);
  }
  .tile.on .mark {
    background: var(--hot);
    border-color: transparent;
    color: oklch(0.99 0 0);
  }
  .allmark {
    font-size: 1.1rem;
  }
  /* Two lines, broken anywhere, with the height reserved anyway so the figures
     below sit on the same baseline. */
  .name {
    width: 100%;
    min-height: 2.5em;
    font-size: 0.78rem;
    font-weight: 700;
    line-height: 1.25;
    text-align: center;
    overflow-wrap: anywhere;
    display: -webkit-box;
    -webkit-line-clamp: 2;
    line-clamp: 2;
    -webkit-box-orient: vertical;
    overflow: hidden;
  }
  .count {
    font-size: 0.68rem;
    color: var(--faint);
  }
  .hint {
    margin: 0.75rem 0 0;
    text-align: center;
    font-size: 0.7rem;
    color: var(--faint);
  }
</style>
