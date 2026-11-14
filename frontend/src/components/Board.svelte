<script lang="ts">
  import Loading from './Loading.svelte';
  // The board, against the real server: the same component the mock draws, fed
  // by `/board` instead of by fixtures.
  //
  // Buoyancy is spatial. Bubbles float in the band their hottest thread put
  // them in, and clicking one opens the drawer rather than a page: the whole
  // point of the board is comparison, and a navigation costs you the thing you
  // were comparing against.
  import { api, avatarUrl, type Board, type BubbleHeat, type ThreadHeat, type Workspace } from '../lib/api';
  import { Dialog, Portal } from '@skeletonlabs/skeleton-svelte';
  import BlobGraph from './BlobGraph.svelte';
  import Graph3D from './Graph3D.svelte';
  import EncodingPanel from './EncodingPanel.svelte';
  import EncodingLegend from './EncodingLegend.svelte';
  import { encode, readEncoding, COLOR_LABELS, DEFAULT_ENCODING, type Encoding } from '../lib/encoding';
  import { boardGraph, visibleNodes } from '../lib/boardGraph';
  import { groupsFor, projectLinks, type GraphNode, type MapKind } from '../lib/graph';
  import { live } from '../lib/live.svelte';
  import BubbleBoard, { type BoardBubble } from './BubbleBoard.svelte';
  import BubbleDrawer from './BubbleDrawer.svelte';
  import Confirm, { type Doom } from './Confirm.svelte';
  import Minimap, { type MapItem } from './Minimap.svelte';
  import Crumbs from './Crumbs.svelte';
  import { ago, cycleLeft } from '../lib/when';
  import { lastOpenBubble } from '../lib/filters.svelte';
  import { named } from '../lib/people';
  import { teams } from '../lib/teams.svelte';
  import { limited } from '../lib/limits.svelte';
  import { t } from '../lib/i18n';

  let {
    workspace,
    board,
    onOpen,
    onreload,
    onnew,
    scroller = null,
  }: {
    /** The workspace on screen, or `null` when the board is ALL.
     *
     *  Null and not an invented workspace: this screen's verbs —create a
     *  bubble, a thread, rename, close— need to know WHERE they land, and a
     *  view of several projects cannot say which. So in All you look and open,
     *  and writing happens from the item's own project. */
    workspace: Workspace | null;
    /** The board, fetched by whoever owns the screen.
     *
     *  Not fetched here any more: a link straight to a thread has to resolve
     *  `#14` before this component is on the page at all, so the one copy of
     *  the board lives above and everybody reads THAT one. Two fetches of the
     *  same board are two answers that can disagree. */
    board: Board | null;
    onOpen: (t: ThreadHeat) => void;
    /** ask for it again — writing here changes what the server would say */
    onreload?: () => void;
    /** right-click on the empty board: make a bubble, or a thread */
    onnew?: (what: 'bubble' | 'thread') => void;
    /** the box that actually scrolls, for the minimap's spy */
    scroller?: HTMLElement | null;
  } = $props();

  let error = $state('');
  const load = () => onreload?.();

  /** All: more than one project on the same screen. It decides whether this is
   *  a board you work on or a lookout where you compare. */
  const all = $derived(!workspace);
  // In "All teams" two teams can each have a "Support": the project is named
  // with its team in front.
  const projectOf = (id: string) => {
    const w = (board?.workspaces ?? []).find((x) => x.id === id);
    if (!w) return '';
    return teams.viewing && w.team_name ? `${w.team_name} · ${w.name}` : w.name;
  };

  const threadsOf = (bubble: string) => (board?.threads ?? []).filter((t) => t.bubble === bubble);
  const boardTitle = $derived(workspace?.name ?? (teams.viewing ? t('All teams') : t('All projects')));

  // ---- level and layout ------------------------------------------------------
  //
  // Two independent axes (§10 of the design): WHAT each point is —Bubbles or
  // Threads— and HOW it is arranged —Buoyancy, by evidence, or Blobs, by the
  // tags of their documents—, in the bar at the bottom. Remembered per person
  // in this browser. Buoyancy is the usual one and the default.
  type Layout = 'flotation' | 'blobs' | '3d';
  const viewKey = () => `bubble.board.view.${api.me?.id ?? 'local'}`;
  function readView(): { level: MapKind; layout: Layout; closed: boolean } {
    try {
      const v = JSON.parse(localStorage.getItem(viewKey()) ?? '{}');
      // "contexts" was the old name of the same layout.
      return { level: v.level === 'threads' ? 'threads' : 'bubbles',
        layout: v.layout === 'blobs' || v.layout === 'contexts' ? 'blobs' : v.layout === '3d' ? '3d' : 'flotation', closed: v.closed === true };
    } catch {
      return { level: 'bubbles', layout: 'flotation', closed: false };
    }
  }
  const savedView = readView();
  let level = $state<MapKind>(savedView.level);
  let layout = $state<Layout>(savedView.layout);
  /** closed ones only when asked for: they do not dominate the start */
  let showClosed = $state(savedView.closed);
  $effect(() => {
    const v = JSON.stringify({ level, layout, closed: showClosed });
    try { localStorage.setItem(viewKey(), v); } catch { /* no storage: lasts for the tab */ }
  });

  // Blobs come from the tags the board carries: nothing else to read.
  const graph = $derived(board ? boardGraph(board, projectOf, { me: api.me?.id ?? '', teamName: (t) => teams.name(t) }) : null);
  // The layout is computed over the WHOLE level, closed included: showing or
  // hiding closed ones moves nobody from their place.
  const universe = $derived(graph ? visibleNodes(graph, level, true) : []);
  const levelNodes = $derived(graph ? visibleNodes(graph, level, showClosed) : []);

  // What size and color say, and what is highlighted (lib/encoding). Per
  // person, in this browser, and the same in Blobs and in 3D.
  const encKey = () => `bubble.board.encoding.${api.me?.id ?? 'local'}`;
  let encoding = $state<Encoding>((() => { try { return readEncoding(JSON.parse(localStorage.getItem(encKey()) ?? 'null')); } catch { return { ...DEFAULT_ENCODING }; } })());
  $effect(() => { const v = JSON.stringify(encoding); try { localStorage.setItem(encKey(), v); } catch { /* lasts for the tab */ } });
  let encOpen = $state(false);
  const levelLinks = $derived(graph ? projectLinks(level, levelNodes, graph.threads, graph.relations) : []);
  const encoded = $derived(encode(levelNodes, levelLinks, encoding));
  const filtering = $derived(encoding.presets.length > 0 || encoding.text.trim() !== '');
  // "Hide" removes from the drawing what does not pass; the layout is still
  // computed over the whole universe, so nothing rearranges.
  const shownNodes = $derived(encoding.mode === 'hide' && filtering ? levelNodes.filter((n) => encoded.looks.get(n.id)?.match) : levelNodes);
  const links = $derived(graph ? projectLinks(level, shownNodes, graph.threads, graph.relations) : []);
  const graphGroups = $derived(graph ? groupsFor(universe, graph.groups) : []);

  function changeLevel(next: string) {
    if (next !== 'bubbles' && next !== 'threads') return;
    if (next === level) return;
    level = next;
    // A point of another level is another entity: it does not drag an open drawer along.
    drawer = false;
    open = null;
  }

  function openNode(n: GraphNode) {
    if (n.kind === 'bubbles') {
      open = board?.bubbles.find((b) => b.id === n.id) ?? null;
      naming = false;
      drawer = true;
      return;
    }
    const t = board?.threads.find((x) => x.id === n.id);
    if (t) onOpen(t);
  }

  // Who works here. Read once per workspace, for the one field on this screen
  // that needs a person: who is accountable for a bubble.
  //
  // In All the orb carries the project, but its drawer needs names.
  // One read of the authorized directory avoids N roster requests.
  let roster = $state<{ id: string; name: string; avatar?: string }[]>([]);
  $effect(() => {
    const id = workspace?.id;
    roster = [];
    let active = true;
    const reading = id
      ? api.roster(id)
      : api.people().then((ps) => ps.map((p) => ({
          id: p.id,
          name: named(p),
          avatar: avatarUrl(p, '64x64'),
        })));
    reading.then((r) => { if (active) roster=r; }).catch(() => { if (active) error=t('Could not load the names of the owners.'); });
    return () => { active=false; };
  });
  const nameOf = (id: string) => roster.find((p) => p.id === id)?.name ?? '';

  // No filter by project. There was one —chips over the bands to narrow to a
  // few— and it went: in All, what is asked for is to see EVERYTHING together,
  // and narrowing it is looking at one project again, which the left column
  // does in one click without hiding anything.
  const orbs = $derived<BoardBubble[]>(
    (board?.bubbles ?? []).map((b) => ({
      id: b.id,
      name: b.name,
      life: b.heat.lifecycle,
      // The orb carries the initials of whoever is accountable. A band tells
      // you a bubble went quiet; the initials tell you who to ask, which is the
      // other half of what 😴 means.
      // Only those already named: the roster arrives on its own, and an avatar
      // without a name says nothing worth drawing.
      owner: all ? '' : nameOf((b.owners ?? [])[0] ?? ''),
      people: all ? [] : (b.owners ?? []).map(nameOf).filter(Boolean),
      faces: all
        ? {}
        : Object.fromEntries(
            roster.filter((p) => p.avatar && (b.owners ?? []).includes(p.id)).map((p) => [p.name, p.avatar!]),
          ),
      project: all ? projectOf(b.workspace) : '',
      // The flame counts what is PRODUCING inside it, which is the one number
      // an orb can carry without becoming a card.
      burning: threadsOf(b.id).filter((t) => t.heat.lifecycle === 'hot').length,
      priority: b.priority ?? '',
      canDelete: mayDelete(b.workspace),
    })),
  );

  // Buoyancy at the Threads level: the same board of orbs, one per thread, with
  // its bubble said underneath. Loose threads do go here: it is the level that
  // asks for them, and their origin says "no bubble".
  const threadOrbs = $derived<BoardBubble[]>(
    (board?.threads ?? []).map((th) => ({
      id: th.id,
      name: th.name,
      life: th.heat.lifecycle,
      priority: th.priority ?? '',
      owner: all ? '' : nameOf((th.assignees ?? [])[0] ?? ''),
      people: all ? [] : (th.assignees ?? []).map(nameOf).filter(Boolean),
      project: [all ? projectOf(th.workspace) : '', th.bubble ? (board?.bubbles.find((b) => b.id === th.bubble)?.name ?? '') : t('no bubble')]
        .filter(Boolean).join(' · '),
    })),
  );

  const visibleOrbs = $derived((level === 'bubbles' ? orbs : threadOrbs).filter((n) => showClosed || n.life !== 'closed'));
  // The minimap reads what Buoyancy draws. In Blobs you navigate with the camera.
  const mapItems = $derived<MapItem[]>(visibleOrbs.map((b) => ({ id: b.id, name: b.name, life: b.life })));

  let open = $state<BubbleHeat | null>(null);

  // Coming back from a thread brings the drawer back where it was.
  //
  // A thread is opened FROM a bubble, so coming back to the board and finding
  // it closed forces you to look for the bubble you just left. Saved on leaving
  // and consumed on return — once, not on every render, or closing the drawer
  // by hand would reopen it on the next board change.
  let restored = $state(false);
  $effect(() => {
    if (restored || !board) return;
    restored = true;
    const id = lastOpenBubble.get();
    const b = id ? (board.bubbles.find((x) => x.id === id) ?? null) : null;
    if (!b) return;
    open = b;
    drawer = true;
    // And show where it is: the drawer covers half the screen, and opening it
    // over a bubble left out of view tells half the story.
    requestAnimationFrame(() =>
      document.getElementById('bw-' + b.id)?.scrollIntoView({ block: 'center' }),
    );
  });

  // From then on, what is saved IS the drawer's state: open is remembered,
  // closed is forgotten. One rule in one place, instead of noting it at every
  // exit — and there are four: the thread, the ×, Escape and the click outside.
  $effect(() => {
    if (!restored) return;
    lastOpenBubble.set(drawer && open ? open.id : '');
  });
  // The drawer reads the bubble from the BOARD, not from the copy taken when it
  // was opened: renaming, handing it over or closing it reloads the board, and
  // a panel showing the snapshot would keep displaying what you just changed.
  const shown = $derived(board?.bubbles.find((b) => b.id === open?.id) ?? open);
  let drawer = $state(false);
  // The HUD bar mounts in the pane's column (see the markup).
  let hudAnchor = $state<HTMLElement>();
  const hudTarget = $derived((hudAnchor?.closest('.pane')?.parentElement as HTMLElement | null | undefined) ?? undefined);
  let deleteRoles = $state<Record<string, boolean>>({});
  const mayDelete = (ws: string) => api.me?.role === 'lead' || !!deleteRoles[ws];
  $effect(() => {
    const ids=board?.workspaces.map((w) => w.id) ?? [];
    deleteRoles={};
    let active=true;
    if (api.me?.role !== 'lead') Promise.all(ids.map(async (id) => [id,await api.myRole(id)==='lead'] as const))
      .then((roles) => {if(active) deleteRoles=Object.fromEntries(roles);});
    return () => {active=false;};
  });
  const canDelete = $derived(!!shown && mayDelete(shown.workspace));
  function removeBubble(b: BubbleHeat | null) {
    if (!b || !mayDelete(b.workspace)) return;
    doom={title:t('Delete the bubble "{name}"?', { name: b.name }),body:t('The bubble is deleted, not its threads or its documents. Its threads are left loose and can be assigned to another bubble.'),crumbs:[projectOf(b.workspace)],go:async () => {
      try { await api.deleteBubble(b.id); if(open?.id===b.id) {drawer=false;open=null;lastOpenBubble.set('');} await load(); }
      catch(e) {error=String(e);}
    }};
  }
  // How much of the cycle this bubble has left since it last produced. The
  // window is the workspace's calibration, so the bar means the same thing the
  // bands do — recalibrating moves both, and neither is stored.
  const cycle = $derived(
    shown && !shown.closed
      ? cycleLeft(shown.warm_at ?? '', Number(board?.tuning?.cycle_hours ?? 0))
      : null,
  );
  // Opens the drawer with its "+ thread" field already asking, so the orb's
  // menu item lands where the drawer's button would have taken you rather than
  // opening a second way to name a thread.
  let naming = $state(false);
  let renaming = $state<BubbleHeat | null>(null);
  let fresh = $state('');
  let doom = $state<Doom>(null);
  // Closing asks for one line — how it ended, in the words of whoever closed
  // it. It is optional and it is the reason this is not a plain confirmation:
  // a bubble that dies without saying why teaches nobody anything.
  let closing = $state<BubbleHeat | null>(null);
  let closure = $state('');

  async function newThread(name: string) {
    if (!open || !workspace) return;
    try {
      await api.createThread({ workspace: workspace.id, bubble: open.id, name });
      // Creating a thread IS evidence, so the band this bubble sits in can have
      // changed by the time the drawer closes. Ask the server rather than
      // guessing: it is the one that classifies.
      await load();
    } catch (e) {
      error = (e as Error).message;
    }
  }

  /** Every write here reloads: the server classifies, and a board patched in
   *  the browser is a second opinion about which band something is in. */
  async function write(run: () => Promise<unknown>) {
    try {
      await run();
      await load();
    } catch (e) {
      error = (e as Error).message;
    }
  }

  function removeThread(seq: number) {
    const th = threadsOf(open?.id ?? '').find((x) => x.seq === seq);
    if (!th) return;
    doom = {
      title: t('Delete the thread "{name}"?', { name: th.name }),
      body: t('Thread #{seq} leaves the bubble and the planner. Its document stays in the git history, which is where it is recovered from if needed.', { seq: th.seq }),
      crumbs: [projectOf(open?.workspace ?? '') || workspace?.name || '', open?.name],
      go: () => write(() => api.deleteThread(th.id)),
    };
  }

  /** The orb's right-click. The same four things the drawer does, reached from
   *  where the eye already is — the bubble itself — instead of after opening
   *  it. Nothing new happens here: this is the drawer's verbs, wired. */
  function act(what: string, b: BoardBubble) {
    const bubble = board?.bubbles.find((x) => x.id === b.id) ?? null;
    if (!bubble) return;
    if (what === 'delete') { removeBubble(bubble); return; }
    // In All the orb's menu opens, nothing more. Renaming or closing a bubble
    // from a screen that is not its project's is writing blind: what changes is
    // not in front of you.
    if (all && what !== 'open') return;
    if (what === 'open' || what === 'thread') {
      open = bubble;
      naming = what === 'thread';
      drawer = true;
      return;
    }
    if (what === 'rename') {
      renaming = bubble;
      fresh = bubble.name;
      return;
    }
    if (what === 'close') {
      closing = bubble;
      closure = bubble.closure ?? '';
    }
  }

  function closeBubble() {
    const b = closing;
    closing = null;
    if (!b) return;
    write(() =>
      api.update('bubbles', b.id, {
        closed_at: new Date().toISOString().replace('T', ' '),
        closure: closure.trim(),
      }),
    );
  }

  /** Reopening clears both: `closed_at` because it is not closed any more, and
   *  the closure because it described an ending that no longer holds. */
  const reopen = (b: BubbleHeat) =>
    write(() => api.update('bubbles', b.id, { closed_at: '', closure: '' }));

  function rename() {
    const b = renaming;
    const name = fresh.trim();
    renaming = null;
    if (!b || !name || name === b.name) return;
    write(() => api.update('bubbles', b.id, { name }));
  }
</script>


{#if layout === 'flotation'}<Minimap items={mapItems} {scroller} />{/if}

{#if error}
  <p class="card glass m-6 p-4 text-sm text-error-500">{error}</p>
{/if}

{#if !board}
  <Loading />
{:else}
  <div class="model-board" class:canvas-mode={layout !== 'flotation'}>
    {#key level}
      {#if layout === 'flotation'}
        <BubbleBoard title={boardTitle} bubbles={visibleOrbs}
          onnew={all ? undefined : onnew}
          onaction={level === 'bubbles' ? act : undefined}
          onopen={(b) => {
            const node = universe.find((n) => n.id === b.id);
            if (node) openNode(node);
          }} />
      {:else if layout === '3d'}
        <div class="blob-board">
          <Graph3D nodes={shownNodes} {universe} groups={graphGroups} {links} kind={level} title={boardTitle}
            looks={encoded.looks}
            empty={level === 'bubbles' ? t('No bubbles in this scope.') : t('No threads in this scope.')}
            resetKey={`${level}/${workspace?.id ?? 'all'}/${teams.current}/${teams.viewing}`}
            onopen={openNode} />
          <EncodingLegend legend={encoded.legend} colorLabel={COLOR_LABELS[encoding.color]} {filtering} />
        </div>
      {:else}
        <!-- A canvas that fills the pane, like the sequence: the title floats on top. -->
        <div class="blob-board">
          <BlobGraph nodes={shownNodes} {universe} groups={graphGroups} {links}
            kind={level} fury={false} canvas title={boardTitle} looks={encoded.looks}
            empty={level === 'bubbles' ? t('No bubbles in this scope.') : t('No threads in this scope.')}
            resetKey={`${level}/${workspace?.id ?? 'all'}/${teams.current}/${teams.viewing}`}
            onopen={openNode} />
          <EncodingLegend legend={encoded.legend} colorLabel={COLOR_LABELS[encoding.color]} {filtering} />
        </div>
      {/if}
    {/key}
  </div>

  <!-- The board's controls, bottom centre and shaped like the sequence's: what
       is shown, how it is arranged and whether closed ones come in. They sit in
       the HUD strip, level with the corners: mounted in the pane's column (like
       the brain), not inside it, so they neither scroll nor fade under the
       pane's edge mask. -->
  <span class="hud-anchor" aria-hidden="true" bind:this={hudAnchor}></span>
  {#snippet hud()}
  <div class="board-hud">
    <div class="seg" role="group" aria-label={t('What to show on the board')}>
      <button class:on={level === 'bubbles'} aria-pressed={level === 'bubbles'} onclick={() => changeLevel('bubbles')}>{t('Bubbles')}</button>
      <button class:on={level === 'threads'} aria-pressed={level === 'threads'} onclick={() => changeLevel('threads')}>{t('Threads')}</button>
    </div>
    <div class="seg" role="group" aria-label={t('Board layout')}>
      <button class:on={layout === 'blobs'} aria-pressed={layout === 'blobs'} onclick={() => (layout = 'blobs')}>Blobs</button>
      <button class:on={layout === '3d'} aria-pressed={layout === '3d'} onclick={() => (layout = '3d')}>3D</button>
      <button class:on={layout === 'flotation'} aria-pressed={layout === 'flotation'} onclick={() => (layout = 'flotation')}>{t('Buoyancy')}</button>
    </div>
    <div class="seg">
      <button class:on={showClosed} aria-pressed={showClosed} onclick={() => (showClosed = !showClosed)}>{t('Include closed')}</button>
    </div>
    {#if layout !== 'flotation'}
      <div class="seg">
        <button class:on={encOpen || filtering || !encoding.size.includes('uniform') || encoding.color !== 'state'} aria-expanded={encOpen}
          onclick={() => (encOpen = !encOpen)}>{t('Size and color')}{filtering ? ` · ${encoded.legend.filtered}` : ''}</button>
      </div>
    {/if}
    {#if encOpen && layout !== 'flotation'}
      <div class="enc-pop"><EncodingPanel bind:value={encoding} {level} onclose={() => (encOpen = false)} /></div>
    {/if}
  </div>
  {/snippet}
  {#if hudTarget}<Portal target={hudTarget}>{@render hud()}</Portal>{:else}{@render hud()}{/if}

  <BubbleDrawer
    bind:open={drawer}
    name={shown?.name ?? ''}
    project={projectOf(shown?.workspace ?? '') || workspace?.name || ''}
    lifecycle={shown?.heat.lifecycle ?? 'hot'}
    reason={shown?.heat.reason ?? ''}
    owners={shown?.owners ?? []}
    closed={shown?.closed ?? false}
    closure={shown?.closure ?? ''}
    people={roster}
    ondelete={canDelete ? () => removeBubble(shown) : undefined}
    threads={threadsOf(shown?.id ?? '').map((t) => ({
      seq: t.seq,
      title: t.name,
      lifecycle: t.heat.lifecycle,
      // The second line of the row, which is what the mock drew and the real
      // drawer had nothing to fill: who has it, and how long since anything
      // happened to it.
      owner: (t.assignees ?? []).map(nameOf).filter(Boolean).join(', '),
      age: ago(t.at ?? ''),
      priority: t.priority ?? '',
      step: t.step ?? 0,
    }))}
    cyclePct={cycle?.pct ?? null}
    cycleLeft={cycle?.words ?? ''}
    onopenthread={(seq) => {
      const t = threadsOf(open?.id ?? '').find((x) => x.seq === seq);
      // The drawer does NOT close on leaving: this whole screen goes, and
      // leaving it open is what keeps "where I was" true on the way back.
      if (t) onOpen(t);
    }}
    onnewthread={all ? undefined : newThread}
    ondeletethread={all ? undefined : removeThread}
    onpriority={api.me?.role === 'lead'
      ? (seq, p) => {
          const t = threadsOf(shown?.id ?? '').find((x) => x.seq === seq);
          if (t) write(() => api.setThreadPriority(t.id, p));
        }
      : undefined}
    onowners={all
      ? undefined
      : (ids: string[]) => shown && write(() => api.update('bubbles', shown.id, { owners: ids }))}
    onclose={all
      ? undefined
      : () => shown && act('close', { id: shown.id, name: shown.name, life: shown.heat.lifecycle })}
    onreopen={all ? undefined : () => shown && reopen(shown)}
    bubble={shown?.id ?? ''}
    loadBrief={(id) => api.bubbleBrief(id)}
    // With its workspace, so images under `assets/` resolve.
    renderBrief={(md) => api.renderMarkdown(md, shown?.workspace ?? '')}
    // Editing the plan belongs to the global lead: they shape that layer, and
    // the planner already reserves it for them.
    saveBrief={api.me?.role === 'lead'
      ? async (id, md) => {
          await api.update('bubbles', id, { brief: md });
        }
      : undefined}
    attachBrief={shown?.workspace
      ? (file) => api.uploadAsset(shown!.workspace, file)
      : undefined}
    bind:naming />
{/if}

<Confirm bind:ask={doom} />

{#if closing}
  <!-- Closing does not delete: it drops to the closed band with everything in
       it, and reopening is a write. What is asked for is the sentence. -->
  <Dialog open onOpenChange={() => (closing = null)}>
    <Portal>
      <Dialog.Backdrop class="scrim" style="z-index: var(--z-drawer-scrim)" />
      <Dialog.Positioner
        class="fixed inset-0 flex items-center justify-center p-4"
        style="z-index: var(--z-drawer)">
        <Dialog.Content class="card bg-surface-100-900 w-full max-w-md space-y-4 p-5 shadow-xl">
          <div>
            <Crumbs parts={[projectOf(closing.workspace) || workspace?.name || '']} />
            <Dialog.Title class="text-lg font-bold">{t('Close the bubble "{name}"?', { name: closing.name })}</Dialog.Title>
          </div>
          <Dialog.Description class="muted text-sm">
            {t('It drops to the closed band with its threads. Nothing is deleted, and it can be reopened from the same drawer.')}
          </Dialog.Description>
          <form onsubmit={(e) => { e.preventDefault(); closeBubble(); }}>
            <input
              class="input"
              placeholder={t('How did it end? (optional)')}
              autocomplete="off" data-1p-ignore data-lpignore="true" data-bwignore data-form-type="other"
              bind:value={closure} {@attach limited('bubbles.closure')}
              {@attach (el: HTMLInputElement) => el.focus()} />
            <div class="mt-4 flex justify-end gap-2">
              <button type="button" class="btn btn-sm preset-tonal-surface" onclick={() => (closing = null)}>
                {t('Cancel')}
              </button>
              <button class="btn btn-sm preset-filled-error-500">{t('Close')}</button>
            </div>
          </form>
        </Dialog.Content>
      </Dialog.Positioner>
    </Portal>
  </Dialog>
{/if}

{#if renaming}
  <!-- A bubble is renamed in place: its outcome, its threads and its band are
       the same work under a better name. -->
  <Dialog open onOpenChange={() => (renaming = null)}>
    <Portal>
      <Dialog.Backdrop class="scrim" style="z-index: var(--z-drawer-scrim)" />
      <Dialog.Positioner
        class="fixed inset-0 flex items-center justify-center p-4"
        style="z-index: var(--z-drawer)">
        <Dialog.Content class="card bg-surface-100-900 w-full max-w-sm space-y-4 p-5 shadow-xl">
          <div>
            <Crumbs parts={[projectOf(renaming.workspace) || workspace?.name || '', renaming.name]} />
            <Dialog.Title class="text-lg font-bold">{t('Rename the bubble')}</Dialog.Title>
          </div>
          <form onsubmit={(e) => { e.preventDefault(); rename(); }}>
            <input
              class="input"
              autocomplete="off" data-1p-ignore data-lpignore="true" data-bwignore data-form-type="other"
              bind:value={fresh} {@attach limited('bubbles.name')}
              {@attach (el: HTMLInputElement) => el.select()} />
            <div class="mt-4 flex justify-end gap-2">
              <button type="button" class="btn btn-sm preset-tonal-surface" onclick={() => (renaming = null)}>
                {t('Cancel')}
              </button>
              <button class="btn btn-sm preset-filled-primary-500" disabled={!fresh.trim()}>{t('Rename')}</button>
            </div>
          </form>
        </Dialog.Content>
      </Dialog.Positioner>
    </Portal>
  </Dialog>
{/if}

<style>
  .model-board { padding-bottom: 4.5rem; }
  /* In Blobs there is no page to scroll: the canvas is the whole pane. */
  .model-board.canvas-mode { height: 100%; padding-bottom: 0; }
  .blob-board { position: relative; height: 100%; }
  .enc-pop { position: absolute; bottom: calc(100% + 0.6rem); left: 50%; transform: translateX(-50%); }
  .hud-anchor { display: none; }
  /* The corners' row: `bottom: 1rem` and 42 px tall, like .float-btn and
     .corner-dock; the groups are centred in it. */
  .board-hud { position: absolute; left: 50%; bottom: 1rem; transform: translateX(-50%); min-height: 42px; display: flex; flex-wrap: wrap; justify-content: center; align-items: center; gap: 0.5rem; width: max-content; max-width: calc(100% - 2rem); z-index: var(--z-chrome); }
  /* No room in the centre between the corners: it rises above them (like the sequence). 1320 px: with the brain, the fury head and the pin, the corners leave no room at 1280. */
  @media (max-width: 1320px) { .board-hud { bottom: 4.75rem; } }
  .seg { display: flex; flex-wrap: wrap; max-width: 100%; padding: 3px; border: 1px solid var(--line); border-radius: 10px; background: var(--surface-solid); }
  .seg button { padding: 0.3rem 0.7rem; border-radius: 7px; font-size: 0.85rem; }
  .seg button.on { background: var(--hover); font-weight: 700; }
  .seg button:focus-visible { outline: 2px solid var(--accent); outline-offset: 2px; }
</style>
