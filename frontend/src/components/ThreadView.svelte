<script lang="ts">
  import Icon from './Icon.svelte';
  import FocusHeader from './FocusHeader.svelte';
  import PriorityBadge from './PriorityBadge.svelte';
  import { bandFace, bandName } from '../lib/bands';
  // A thread's interior — a faithful port of v0's ThreadView.
  //
  // The shape was right and is kept: a sticky top bar carrying the title and the
  // chips, a collapsible sidebar card that stays in view while the page scrolls,
  // and the document taking the rest. The window scrolls, not a pane, so the bar
  // reliably blurs what passes under it.
  //
  // Three things are gone, and only because the MODEL dropped them, not because
  // the design did:
  //   · the region tabs (document / logbook / DoD) — a thread has one document
  //     now, in whatever shape its author gave it;
  //   · the `kind` chip — there is no thread type;
  //   · the "from Plane" chip — there is no Plane.
  // Everything else is where v0 put it.
  import { Portal, Menu, Navigation, Tooltip } from '@skeletonlabs/skeleton-svelte';
  import PanelLeftIcon from '@lucide/svelte/icons/panel-left';
  import FileTextIcon from '@lucide/svelte/icons/file-text';
  import HistoryIcon from '@lucide/svelte/icons/history';
  import PlusIcon from '@lucide/svelte/icons/plus';
  import MoreHorizontalIcon from '@lucide/svelte/icons/more-horizontal';
  import CheckIcon from '@lucide/svelte/icons/check';
  import type { Lifecycle } from '../lib/api';
  import DocEditor from './DocEditor.svelte';
  import { rowSquare } from '../lib/rowSquare';
  import SideTree, { type TreeNode } from './SideTree.svelte';
  import TreePanel from './TreePanel.svelte';
  import ThreadToc from './ThreadToc.svelte';
  import ThemeToggle from './ThemeToggle.svelte';
  import HeaderMenu from './HeaderMenu.svelte';
  import FolderTreeIcon from '@lucide/svelte/icons/folder-tree';
  import { narrow } from '../lib/viewport.svelte';
  import type { Heading } from '../lib/prose';
  import DueDate from './DueDate.svelte';
  import PeoplePick from './PeoplePick.svelte';
  import { i18n, t } from '../lib/i18n';

  let {
    seq,
    title,
    context = [],
    oncontext,
    lifecycle,
    reason = '',
    priority = '',
    threadState = '',
    threadPriority = '',
    onpriority,
    due = '',
    ondue,
    assignees = [],
    people = [],
    onassignees,
    labels = [],
    markdown = '',
    html = '',
    revisions = [],
    scrollKey,
    ontodo,
    elsewhere = false,
    onback,
    onsave,
    onreload,
    onattach,
    ondiff,
    pages = [],
    mainChurn,
    openPage = '',
    onopenpage,
    onnewpage,
    ondeletepage,
    onrenamepage,
    onsearch,
    states = [],
    stateId = '',
    onstate,
    onmove,
    ondelete,
  }: {
    seq: number;
    title: string;
    context?: {name:string;href?:string}[];
    oncontext?: (href:string)=>void;
    lifecycle: Lifecycle;
    reason?: string;
    priority?: string;
    // NOT `state`: a prop by that name shadows the `$state` rune — Svelte reads
    // `$state(...)` as a store subscription on the prop and every piece of local
    // reactivity in the component silently stops working.
    threadState?: string;
    /** the thread's OWN priority, separate from its bubble's (`priority`) */
    threadPriority?: string;
    /** change it; only passed to the global lead */
    onpriority?: (priority: string) => void;
    /** when this thread is due, `2026-12-24`. Empty is no date. */
    due?: string;
    /** without this the date is read-only */
    ondue?: (day: string) => void;
    /** who has it, by id */
    assignees?: string[];
    /** the project's people, to say who and to pick from */
    people?: { id: string; name: string; avatar?: string }[];
    /** change who has it; without it the chip only says who */
    onassignees?: (ids: string[]) => void;
    labels?: string[];
    /** the markdown: the record, and what an edit quotes from */
    markdown?: string;
    /** the SERVER's render of that same markdown */
    html?: string;
    revisions?: { id: string; title: string }[];
    scrollKey?: string;
    ontodo?: (index: number, done: boolean) => void | Promise<void>;
    elsewhere?: boolean;
    onback?: () => void;
    /** hand the edited markdown back. The caller owns the write, the hash and
     *  what to do when somebody else got there first. */
    onsave?: (markdown: string, key: string) => void | boolean | Promise<void | boolean>;
    /** attach an image to the workspace, from the editor */
    onattach?: (file: File) => Promise<{ path: string } | null | void>;
    /** what changed in this document — computed by git, server-side */
    ondiff?: (since: string) => Promise<{ before: string; after: string; diff: string }>;
    /** what this thread wrote BESIDE its document, by path */
    pages?: { path: string; name: string; churn?: { added: number; removed: number } }[];
    /** how much was written in the thread's own document, this cycle */
    mainChurn?: { added: number; removed: number };
    /** which of them is open; `''` is the thread's own document */
    openPage?: string;
    onopenpage?: (path: string) => void;
    onnewpage?: (name: string) => void;
    ondeletepage?: (path: string) => void;
    onrenamepage?: (path: string) => void;
    /** re-read the document, discarding what is in the editor */
    onreload?: () => void;
    /** open the omnibar — the one field that finds a thread, a bubble or a page */
    onsearch?: () => void;
    /** the project's states, in their workflow order: the ⋯ menu offers them all */
    states?: { id: string; name: string; group: string }[];
    /** the thread's current state */
    stateId?: string;
    /** move it to a state */
    onstate?: (id: string) => void;
    onmove?: () => void;
    ondelete?: () => void;
  } = $props();


  let sideCollapsed = $state(false);
  // On a phone the tree is a drawer, opened from the bar; never the rail.
  let treeOpen = $state(false);
  const railed = $derived(sideCollapsed && !narrow.on);
  let addingPage = $state(false);
  let freshPage = $state('');
  let editing = $state(false);

  // The table of contents comes from the RENDERED document, not from parsing the
  // markdown a second time: the ids it links to are the ones goldmark produced,
  // and re-deriving them here is how a link ends up pointing at nothing.
  let headings = $state<Heading[]>([]);

  // The editor is built on demand and torn down when the mode changes, so
  // CodeMirror never exists while you are reading. `@attach` gives us the box
  // and the cleanup in one place.
  //
  // The caret position survives the round trip: switching to rendered and back
  // should not send you to the top of a long document.



  // The HUD's verbs, in reading order. Its state first, as one ⋯ menu with
  // every state of the project (moving work along is mostly automatic: agents
  // and the forge do it; this is for when a person must); deleting last and
  // tinted, because it cannot be taken back.
  const current = $derived(states.find((s) => s.id === stateId));
  const actions = $derived([
    { k: 'move', face: '↔', label: t('Move to another bubble'), go: onmove },
    { k: 'search', face: '🔍', label: t('Search · ⌘K'), go: onsearch },
    { k: 'delete', face: '🗑', label: t('Delete the thread'), tone: 'danger', go: ondelete },
    // A verb nobody gave a handler is not drawn. The alternative is a button
    // that swallows the click, which reads as broken rather than as absent —
    // and the real view wires these one at a time.
  ].filter((a) => a.go));


  const tree = $derived<TreeNode[]>([
    {
      id: 'work',
      name: t('Work'),
      count: 1 + pages.length,
      // The thread's DOCUMENTS, and nothing else. Headings lived here for a
      // while and were redundant: the right-hand rail is already the table of
      // contents — and it says where you are reading, which a tree does not —
      // so this repeated the same index with less information and took the
      // place of the one thing this column answers: what files this thread has.
      children: [
        { id: 'doc', name: title, icon: FileTextIcon, churn: mainChurn },
        ...pages.map((p) => ({
          id: `page:${p.path}`, name: p.name, icon: FileTextIcon, churn: p.churn,
        })),
      ],
    },
    ...(revisions.length
      ? [{
          id: 'revisions', name: t('Revisions'),
          children: revisions.map((r) => ({ id: `rev:${r.id}`, name: r.title, icon: HistoryIcon })),
        }]
      : []),
  ]);

  // The collapsed rail: the same counts, one icon each. Lucide rather than
  // emoji — an emoji is the LIFECYCLE's alphabet here, and reusing it for
  // furniture makes the one signal that matters harder to pick out.
  const rail = $derived([
    { icon: FileTextIcon, label: t('sections'), n: headings.length },
    { icon: HistoryIcon, label: t('revisions'), n: revisions.length },
  ]);
</script>

<div class="screen band-{lifecycle}" aria-label={t('thread')}>
  {#snippet chips()}
    <div class="chips">
      {#each labels as l (l)}<span class="chip">{l}</span>{/each}
      <!-- The thread's own buoyancy, which subsumes open/closed. -->
      <span class="chip lvl lvl-{lifecycle}" title={reason}>
        <Icon of={bandFace(lifecycle)} tint /> {bandName(lifecycle)}
      </span>
      {#if threadState && threadState.toLocaleLowerCase() !== bandName(lifecycle).toLocaleLowerCase()}
        <span class="chip who" title={t('state')}>{threadState}</span>
      {/if}
      <!-- Two priorities, and both are said: this thread's (its badge) and that
           of the bubble carrying it, which is another question. -->
      <PriorityBadge value={threadPriority} canEdit={!!onpriority} onchange={(p) => onpriority?.(p)} />
      {#if priority && priority !== threadPriority}<span class="chip" title={t('bubble priority')}>{t('bubble {priority}', { priority })}</span>{/if}
      <!-- When THIS piece is due, separate from its bubble's deadline: that one
           is the commitment, this is how it is split up. -->
      {#if ondue}
        <span class="due" class:set={!!due}>
          <DueDate value={due} placeholder={t('no due date')} onchange={(d) => ondue?.(d)} />
        </span>
      {:else if due}
        <span class="chip" title={t("this thread's due date")}><Icon of="calendar" /> {due}</span>
      {/if}
      <PeoplePick {people} value={assignees} onchange={onassignees} />
    </div>
  {/snippet}
  <FocusHeader backLabel={t('board')} backDescription={t('back to the board')} {onback}>
    <!-- The path sits in the same bar, before the name: project / module /
         #N name. Each level is a button (a link shaped as a button, so
         ⌘/Ctrl+click still opens another tab). A second bar repeated the
         title. -->
    {#if context.length}
      <nav class="crumbs" aria-label={t('Task location')}>
        {#each context as c (c.name)}{#if c.href}<a class="crumb" href={c.href} title={c.name} onclick={(e)=>{if(oncontext&&!e.metaKey&&!e.ctrlKey&&!e.shiftKey&&!e.altKey){e.preventDefault();oncontext(c.href!);}}}>{c.name}</a>{:else}<span class="crumb still" title={c.name}>{c.name}</span>{/if}<span class="sep" aria-hidden="true">/</span>{/each}
      </nav>
    {/if}
    <span class="seq">#{seq}</span>
    <!-- The title is the thread's NAME, a property of the record rather than
         content inside it, so it is renamed on its own path and never through
         the document. -->
    <!-- svelte-ignore a11y_no_noninteractive_element_to_interactive_role -->
    <h2
      class="ttl edit"
      contenteditable="plaintext-only"
      role="textbox"
      aria-label={t('rename')}
      tabindex="0"
      spellcheck="true" lang={i18n.lang}
      title={t('click to rename')}>{title}</h2>
    {#if openPage}<span class="crumbs page"><span class="sep" aria-hidden="true">/</span><span class="crumb still">{pages.find((p) => p.path === openPage)?.name ?? openPage}</span></span>{/if}

    {#if narrow.on}
      <button type="button" class="tree-btn" class:on={treeOpen} aria-label={t('Contents')} title={t('Contents')}
        aria-expanded={treeOpen} onclick={() => (treeOpen = !treeOpen)}><FolderTreeIcon class="size-5" /></button>
      <HeaderMenu label={t('Thread options')}>{#snippet children()}{@render chips()}{/snippet}</HeaderMenu>
    {:else}
      {@render chips()}
    {/if}
  </FocusHeader>

  <div class="body">
    <!-- Skeleton's Navigation, in the shape its own example uses: Header and
         Menu INSIDE Content, the toggle as a Trigger rather than a button of
         ours, and the two layouts it already has — `sidebar` and `rail`. The
         rail is not a narrower sidebar, it is its own layout: square icon
         triggers, no labels, and it animates its own width. -->
    <TreePanel name="thread" collapsed={railed} drawer={narrow.on && treeOpen} onclose={() => (treeOpen = false)}>
    <Navigation
      layout={railed ? 'rail' : 'sidebar'}
      class="side {railed ? '' : 'grid grid-rows-[auto_1fr] gap-2'}">
      <Navigation.Content>
        <Navigation.Header>
          <Navigation.Trigger
            onclick={() => (sideCollapsed = !sideCollapsed)}
            title={sideCollapsed ? t('expand') : t('collapse')}>
            <PanelLeftIcon class={sideCollapsed ? 'size-5' : 'size-4'} />
            {#if !sideCollapsed}<span class="side-title">{t('Contents')}</span>{/if}
          </Navigation.Trigger>
        </Navigation.Header>

        {#if railed}
          <!-- What is in the thread is exactly what you lose by closing the
               sidebar, so it is the one thing the rail keeps: an icon per kind
               of artifact, and how many. -->
          <Navigation.Menu class="thread-tree">
            {#each rail as r (r.label)}
              {@const Icon = r.icon}
              <Navigation.Trigger title="{r.n} {r.label}" onclick={() => (sideCollapsed = false)}>
                <Icon class="size-5" />
                <Navigation.TriggerText>{r.n}</Navigation.TriggerText>
              </Navigation.Trigger>
            {/each}
          </Navigation.Menu>
        {:else}
          <Navigation.Group class="thread-tree">
            <SideTree
              nodes={tree}
              selected={openPage ? `page:${openPage}` : 'doc'}
              onselect={(node) => {
                if (node.id === 'doc') onopenpage?.('');
                else if (node.id.startsWith('page:')) onopenpage?.(node.id.slice(5));
                treeOpen = false;
              }}>
              {#snippet itemActions(node)}
                {#if node.id.startsWith('page:') && onrenamepage}
                  <button
                    class="pin-x"
                    {@attach (el) => rowSquare(el, '.row')}
                    aria-label={t('rename {name}', { name: node.name })}
                    title={t('Rename')}
                    onclick={() => onrenamepage?.(node.id.slice(5))}>✏</button>
                {/if}
                {#if node.id.startsWith('page:') && ondeletepage}
                  <button
                    class="pin-x"
                    {@attach (el) => rowSquare(el, '.row')}
                    aria-label={t('delete {name}', { name: node.name })}
                    onclick={() => ondeletepage?.(node.id.slice(5))}>×</button>
                {/if}
              {/snippet}
            </SideTree>

          </Navigation.Group>
        {/if}
        <!-- Pinned to the bottom, like the wiki's: writing another document is
             not the tree's last item, it is the action the column always offers
             — so it lives where the column ends and does not drift down as
             pages are added. -->
        {#if onnewpage}
          <Navigation.Footer>
            {#if addingPage && !sideCollapsed}
              <!-- A thread has its document and, if the work asks for it,
                   others beside it: a research note, a design, a log that does
                   not fit on the main page. -->
              <input
                class="new-page"
                placeholder={t('What is it called?')}
                autocomplete="off" data-1p-ignore data-lpignore="true" data-bwignore data-form-type="other"
                {@attach (el: HTMLInputElement) => el.focus()}
                bind:value={freshPage}
                onblur={() => (addingPage = false)}
                onkeydown={(e) => {
                  if (e.key === 'Escape') addingPage = false;
                  if (e.key === 'Enter' && freshPage.trim()) {
                    onnewpage?.(freshPage.trim());
                    freshPage = '';
                    addingPage = false;
                  }
                }} />
            {:else}
              <Navigation.Menu>
                <Navigation.Trigger
                  onclick={() => { sideCollapsed = false; addingPage = true; }}
                  title={t('another document')}>
                  <PlusIcon class={sideCollapsed ? 'size-5' : 'size-4'} />
                  <Navigation.TriggerText>{t('New')}</Navigation.TriggerText>
                </Navigation.Trigger>
              </Navigation.Menu>
            {/if}
          </Navigation.Footer>
        {/if}
      </Navigation.Content>
    </Navigation>
    </TreePanel>

    <!-- The heading rail: where you are in the document, and what else is in
         it, without opening the sidebar. -->
    <ThreadToc {headings} />

    <!-- The thread's verbs, in the same place and the same shape as the board's:
         a thread covers the board and its HUD, so what you can do to it has to
         be reachable from the same corner. Finish leads — it is the act the
         whole thread exists to reach — and delete sits at the far end, away
         from it. -->
    <div class="hud hud-row">
      {#if onstate && states.length}
        <Menu positioning={{ placement: 'top-start' }} onSelect={(e: { value: string }) => { if (e.value !== stateId) onstate(e.value); }}>
          <Menu.Trigger>
            {#snippet element(attributes: Record<string, unknown>)}
              <button class="hud-btn state-btn" {...attributes} aria-label={t('State: {name} · change it', { name: current?.name ?? t('none') })}
                title={t('State: {name} · change it', { name: current?.name ?? t('none') })}>
                <MoreHorizontalIcon class="size-5" />
              </button>
            {/snippet}
          </Menu.Trigger>
          <Portal>
            <Menu.Positioner>
              <Menu.Content class="state-menu">
                <p class="state-head">{t('State')}</p>
                {#each states as st (st.id)}
                  <Menu.Item value={st.id}>
                    <span class="state-dot g-{st.group}" aria-hidden="true"></span>
                    <Menu.ItemText>{st.name}</Menu.ItemText>
                    {#if st.id === stateId}<CheckIcon class="size-4 state-check" aria-label={t('current')} />{/if}
                  </Menu.Item>
                {/each}
              </Menu.Content>
            </Menu.Positioner>
          </Portal>
        </Menu>
      {/if}
      {#each actions as a (a.k)}
        <Tooltip positioning={{ placement: 'top' }} openDelay={120} closeDelay={60}>
          <Tooltip.Trigger>
            {#snippet element(attributes: Record<string, unknown>)}
              <button class="hud-btn {a.tone ?? ''}" {...attributes} aria-label={a.label} onclick={a.go}>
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
      <!-- Last, and the same button the board uses: a control that changes place
           between screens is a control people stop looking for. -->
      <ThemeToggle floating={false} />
    </div>

    <main class="content">
      <DocEditor aiDock="hud" aiWhat={openPage ? "a page of a work thread" : "the document of a work thread: its plan, progress and evidence"}
    {onattach}
    {ondiff}
        {markdown}
        {html}
        {scrollKey}
        {ontodo}
        {elsewhere}
        bind:editing
        {onsave}
        {onreload}
        onheadings={(h) => (headings = h)} />
    </main>
  </div>
</div>

<style>
  .crumbs { display: flex; align-items: center; gap: 0.3rem; min-width: 0; color: var(--muted); font-size: 0.8rem; white-space: nowrap; }
  /* Each level a pill like «← board»; a long name is cut with «…» and stays
     whole in the title. */
  .crumb {
    flex: 0 1 auto; min-width: 2.5rem; max-width: 14rem;
    padding: 0.2rem 0.65rem; border-radius: 999px;
    border: 1px solid var(--line); background: var(--surface-solid); color: var(--text);
    font-weight: 600; text-decoration: none;
    overflow: hidden; text-overflow: ellipsis;
  }
  a.crumb:hover { background: var(--hover); }
  a.crumb:focus-visible { outline: 2px solid var(--accent); outline-offset: 2px; }
  .crumb.still { background: transparent; border-color: transparent; color: var(--muted); font-weight: 500; }
  .sep { flex: none; color: var(--faint); font-weight: 600; }
  /* The shell holds still and the DOCUMENT scrolls, the same way the board
     works: the tree and the top bar are not in the scrolling box, so they stay
     put because of where they are rather than because they are pinned on top of
     something moving. */
  .screen {
    display: flex;
    flex-direction: column;
    height: 100dvh;
    overflow: hidden;
    background: transparent;
  }
  .seq {
    flex: none;
    font-size: 0.82rem;
    font-weight: 700;
    color: var(--faint);
    font-variant-numeric: tabular-nums;
  }
  .ttl {
    flex: 0 1 auto;
    min-width: 0;
    margin: 0;
    font-size: 1rem;
    font-weight: 700;
    letter-spacing: -0.01em;
    color: var(--text);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  /* Invisible until you go near it, so the bar still reads as a heading rather
     than a form. */
  .ttl.edit { border-radius: 7px; padding: 0 0.3rem; margin-left: -0.3rem; outline: none; cursor: text; }
  .ttl.edit:hover { background: color-mix(in oklab, var(--text) 7%, transparent); }
  .ttl.edit:focus { background: color-mix(in oklab, var(--accent) 12%, transparent); box-shadow: inset 0 0 0 1px color-mix(in oklab, var(--accent) 50%, transparent); }

  .chips { display: flex; flex-wrap: nowrap; align-items: center; gap: 0.35rem; margin-left: auto; flex: none; }
  /* `flex: none`: the pill clips its content, so its automatic minimum width
     is 0 and the row would squeeze it to nothing. */
  .due { flex: none; display: inline-flex; align-items: center; }
  /* A tablet or a narrow window: the chips leave room for the path and the
     name. Who has it shows only faces (the names are in its title and its
     list), and a due date not yet set only the calendar. */
  @media (min-width: 721px) and (max-width: 68rem) {
    .chips :global(.people-pick .names) { display: none; }
    .chips :global(.people-pick) { padding-right: 0.3rem; }
    .chips :global(.people-pick.empty) { padding-inline: 0.45rem; }
    .due:not(.set) :global([data-scope='date-picker'][data-part='input']) { display: none; }
    .due:not(.set) :global([data-scope='date-picker'][data-part='control']) { gap: 0; padding-inline: 0.35rem; }
    /* Skeleton places the trigger absolutely over the input; with no input
       it has to give the pill its width. */
    .due:not(.set) :global([data-scope='date-picker'][data-part='trigger']) { position: static; font-size: 1rem; }
  }
  .chip {
    font-size: 0.72rem;
    padding: 0.1rem 0.5rem;
    border-radius: 999px;
    border: 1px solid var(--line);
    color: var(--muted);
    text-transform: lowercase;
    white-space: nowrap;
  }

  /* Skeleton's date picker, shaped like this row's chips. Skeleton draws it by
     `[data-part]`, so the style crosses the component boundary; scoped to
     `.due` so it touches no other. Dimmed while there is no date: without one
     it says nothing and has no reason to draw attention. */
  .due :global([data-scope='date-picker'][data-part='control']) {
    display: flex;
    align-items: center;
    gap: 0.3rem;
    /* The pill rules: nothing inside it may stick out of it. */
    overflow: hidden;
    line-height: 1.5;
    padding: 0.1rem 0.5rem;
    border: 1px solid var(--line);
    border-radius: 999px;
    background: transparent;
  }
  .due :global([data-scope='date-picker'][data-part='input']) {
    width: 6.5rem;
    padding: 0;
    border: none;
    background: transparent;
    box-shadow: none;
    color: var(--faint);
    font-size: 0.72rem;
    outline: none;
  }
  .due.set :global([data-scope='date-picker'][data-part='input']) { color: var(--muted); }
  .due.set :global([data-scope='date-picker'][data-part='control']) {
    border-color: color-mix(in oklab, var(--accent) 35%, var(--line));
  }
  /* The trigger brings its own height, padding and background from Skeleton,
     and inside a 0.72rem pill that overflows at the bottom. Here it is only
     the icon: no box and no height of its own. */
  .due :global([data-scope='date-picker'][data-part='trigger']) {
    flex: none;
    display: inline-flex;
    align-items: center;
    min-height: 0;
    height: auto;
    margin: 0;
    padding: 0;
    border: none;
    border-radius: 0;
    background: transparent;
    box-shadow: none;
    color: var(--faint);
    font-size: 0.7rem;
    line-height: 1;
  }
  .due :global([data-scope='date-picker'][data-part='trigger']:hover) { color: var(--accent); }
  .chip.lvl { text-transform: none; font-weight: 600; color: var(--accent); border-color: color-mix(in oklab, var(--accent) 45%, transparent); }
  .chip.who { text-transform: none; }


  /* `items-stretch`, as Skeleton's own example does it: Navigation asks for
     `height: 100%`, which means nothing unless the row lets it stretch. */
  .body { flex: 1; min-height: 0; display: flex; align-items: stretch; }

  /* The file tree lives in Skeleton's Navigation, which sets the width, the
     padding and the 200ms width transition per layout. Ours is the hairline
     that separates it from the document and the fact that it does not float:
     it is in the flow and scrolls with the page. */
  /* Skeleton aligns the navigation column to `start`, which makes every child
     as wide as its own text — so the tree had no width to be too long for and
     nothing ever ellipsised. Stretch it, and constrain the group. */
  /* Anchored on `.body`, not on `.side`: `class="side"` is a PROP handed to the
     Navigation component, so Svelte never stamps its scope hash on it and
     `.side :global(...)` matched nothing. `.body` is a real element here. */
  .body :global([data-part='content'][data-layout='sidebar']),
  .body :global([data-part='group']) {
    align-items: stretch;
    min-width: 0;
  }

  /* The column runs the full viewport. It was as tall as its own contents, so
     the hairline stopped where the tree stopped and the panel ended mid-page. */
  /* `:global`, and for the same reason as the rule above: `class="side"` is a
     prop handed to a component, so Svelte never stamps its scope hash on the
     element. `.side { … }` compiled to `.side.svelte-xxx` and matched nothing —
     which is why the column kept ending where its contents did. */
  /* The same flex chain as the wiki: the column is a column, the TREE is what
     scrolls, and the footer stays where the column ends. Without this the
     content grew and the button went with it. */
  .body :global(.side) { display: flex; flex-direction: column; overflow: hidden; }
  .body :global([data-part='content'][data-layout='sidebar']) {
    flex: 1 1 auto;
    min-height: 0;
    display: flex;
    flex-direction: column;
    align-items: stretch;
    gap: 0.5rem;
  }
  .body :global(.thread-tree) {
    flex: 1 1 auto;
    min-height: 0;
    overflow-y: auto;
    /* The scrollbar sits on the column's edge, not floating in the padding. */
    width: auto;
    margin-inline: -1rem;
    padding-inline: 1rem 1.5rem;
    scrollbar-width: thin;
    scrollbar-color: color-mix(in oklab, var(--muted) 35%, transparent) transparent;
  }
  /* Collapsed, the thumb is a second vertical line in a 100px column. */
  .body :global(.side[data-layout='rail'] .thread-tree) { scrollbar-width: none; }
  .body :global(.side[data-layout='rail'] .thread-tree::-webkit-scrollbar) { display: none; }
  /* The separator: the footer is the only thing that does not move, and the line says so. */
  .body :global([data-part='footer']) {
    margin-top: auto;
    align-self: stretch;
    width: 100%;
    padding-top: 0.4rem;
    border-top: 1px solid var(--line);
  }

  .body :global(.side) {
    flex: none;
    /* The row already gives it the full height; `100dvh` here would add the top
       bar's height on top of it and push the bottom off screen. */
    height: 100%;
    border-right: 1px solid var(--line);
    background: transparent;
  }
  .side-title {
    font-size: 0.7rem; font-weight: 800; letter-spacing: 0.09em;
    text-transform: uppercase; color: var(--faint);
  }

  .new-page {
    width: 100%;
    margin-top: 0.3rem;
    padding: 0.3rem 0.45rem;
    border: 1px solid var(--accent, var(--line));
    border-radius: 8px;
    background: var(--surface);
    color: var(--text);
    font-size: 0.82rem;
  }
  /* A row's own buttons: small square icon buttons, each with its own hover,
     inside the row's tile. */
  .pin-x {
    flex: none; display: grid; place-items: center; padding: 0; min-width: 1.6rem; min-height: 1.6rem;
    border: none; border-radius: 6px; background: none; color: var(--faint); cursor: pointer; font-size: 0.85rem;
    transition: background 0.12s ease, color 0.12s ease;
  }
  .pin-x:hover, .pin-x:focus-visible { color: var(--text); background: color-mix(in oklab, var(--text) 10%, transparent); outline: none; }

  .content { flex: 1; min-width: 0; overflow-y: auto; padding: 1rem 1.5rem 4rem; }
  /* Below 68rem the AI dock sits a row above the HUD, both over the text:
     room under the document so its last lines scroll clear of them. */
  @media (max-width: 68rem) { .content { padding-bottom: 9rem; } }
  @media (max-width: 720px) { .content { padding-bottom: 11rem; } }
  /* A phone: the bar in two rows (back, number and name; then the chips,
     scrolling sideways). The path goes: back already leads there. */
  @media (max-width: 720px) {
    .content { padding-inline: 1rem; }
    /* One row: back, #N and the name, then the tree and the options. No path:
       on a phone the title is the header. */
    .crumbs { display: none; }
    .ttl { flex: 1 1 auto; min-width: 0; }
    /* In the options panel the chips wrap. */
    .chips { flex-wrap: wrap; margin-left: 0; flex: 1 1 100%; min-width: 0; }
  }
  .tree-btn {
    flex: none;
    display: grid;
    place-items: center;
    width: 2.4rem;
    height: 2.4rem;
    margin-left: auto;
    border-radius: 999px;
    border: 1px solid var(--line);
    background: var(--surface);
    color: var(--muted);
  }
  .tree-btn.on { color: var(--text); background: var(--hover); }

  /* Same corner and same shape as the board's HUD: it is the same kind of
     control, and a verb that changes place between screens is a verb people
     stop looking for. */
  .hud {
    position: fixed;
    right: 1rem;
    bottom: calc(1rem + var(--safe-b));
    z-index: var(--z-chrome);
    display: flex;
    gap: 0.6rem;
  }
  /* The state menu: each state with its group's color, the current checked. */
  :global(.state-menu) { min-width: 13rem; }
  /* Like the team picker's: dot, name, and the check at the far end. */
  :global(.state-menu [data-part='item']) { display: flex; align-items: center; gap: 0.6rem; justify-content: flex-start; }
  :global(.state-menu [data-part='item-text']) { flex: 1; min-width: 0; text-align: left; }
  :global(.state-menu .state-head) { margin: 0; padding: 0.3rem 0.6rem 0.2rem; font-size: 0.66rem; font-weight: 800; letter-spacing: 0.1em; text-transform: uppercase; color: var(--muted); }
  :global(.state-menu .state-dot) { flex: none; width: 0.6rem; height: 0.6rem; border-radius: 999px; background: var(--muted); }
  :global(.state-menu .g-backlog) { background: color-mix(in oklab, var(--muted) 60%, transparent); }
  :global(.state-menu .g-unstarted) { background: #8b95a7; }
  :global(.state-menu .g-started) { background: #f5a524; }
  :global(.state-menu .g-review) { background: #7c5cff; }
  :global(.state-menu .g-completed) { background: #2fb67c; }
  :global(.state-menu .g-cancelled) { background: #c33; }
  :global(.state-menu .state-check) { flex: none; color: var(--accent); }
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
  .hud-btn:active { transform: translateY(0); }
  /* The only one that cannot be undone says so before it is pressed. */
  .hud-btn.danger:hover {
    background: color-mix(in oklab, var(--color-error-500) 16%, transparent);
    border-color: color-mix(in oklab, var(--color-error-500) 45%, transparent);
  }
  .edit-bar button {
    border: 1px solid var(--line); border-radius: 999px;
    background: var(--surface-solid); color: var(--muted);
    padding: 0.25rem 0.7rem; font-size: 0.78rem; cursor: pointer;
  }
  .edit-bar button:hover { color: var(--text); background: var(--hover); }
  .edit-bar .finish { color: var(--warm); border-color: color-mix(in oklab, var(--warm) 45%, transparent); }
  .edit-bar .danger:hover { color: var(--hot); border-color: color-mix(in oklab, var(--hot) 45%, transparent); }

  .elsewhere .link { border: none; background: none; color: inherit; text-decoration: underline; cursor: pointer; padding: 0; }

  .prose { max-width: 940px; margin-inline: auto; white-space: pre-wrap; line-height: 1.65; }
  /* The box CodeMirror mounts into. `overflow: hidden` so the rounded corners
     clip its scroller, and the height is fixed so the editor scrolls itself
     rather than growing the page under it. */
  /* The positioning box IS the editor's box.
     The caret's coordinates come back relative to CodeMirror's own element, so
     the box they are applied against has to be that same rectangle. Wrapping a
     full-width div around a centred editor put the menu one margin to the left
     — which is exactly where it appeared. So the centring lives on the wrapper
     and the editor fills it. */
  /* vim's own status line, themed to match the rest. */

</style>
