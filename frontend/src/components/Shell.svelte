<script lang="ts">
  import Icon from './Icon.svelte';
  import LoaderIcon from '@lucide/svelte/icons/loader-circle';
  import { onDestroy } from 'svelte';
  import { bandFace } from '../lib/bands';
  import type { Lifecycle } from '../lib/api';
  import { ago } from '../lib/when';
  // The app's frame: the column of workspaces on the left, and one scrolling
  // pane on the right that every screen is drawn into.
  //
  // Extracted from the mock rather than rewritten for it. The mock was where
  // this shape was worked out — the rail, the pinned "New", the list that
  // scrolls while the column does not — and a second copy of that CSS is how
  // the real screen and the drawing of it start disagreeing.
  //
  // The shell does NOT scroll; the pane does. The sidebar and the floating
  // buttons stay put because they are outside the scrolling box, not because
  // they are pinned on top of one.
  import { Navigation, Portal, Menu, Tooltip } from '@skeletonlabs/skeleton-svelte';
  import PlusIcon from '@lucide/svelte/icons/plus';
  import MenuIcon from '@lucide/svelte/icons/menu';
  import MoreVerticalIcon from '@lucide/svelte/icons/more-vertical';
  import ChevronsUpDownIcon from '@lucide/svelte/icons/chevrons-up-down';
  import ChevronRightIcon from '@lucide/svelte/icons/chevron-right';
  import CheckIcon from '@lucide/svelte/icons/check';
  import SearchIcon from '@lucide/svelte/icons/search';
  import { Dialog } from '@skeletonlabs/skeleton-svelte';
  import BrandOrb from './BrandOrb.svelte';
  import { rail, projectsFolded, chatsFolded, sidebarWidth, SIDE_W } from '../lib/filters.svelte';
  import MessageCircleIcon from '@lucide/svelte/icons/message-circle';
  import FileTextIcon from '@lucide/svelte/icons/file-text';
  import MapIcon from '@lucide/svelte/icons/map';
  import PinIcon from '@lucide/svelte/icons/pin';
  import MoreHorizontalIcon from '@lucide/svelte/icons/more-horizontal';
  import { rowSquare } from '../lib/rowSquare';
  import { narrow } from '../lib/viewport.svelte';
  import { edgeFade } from '../lib/fade.svelte';
  import type { Snippet } from 'svelte';
  import { limited } from '../lib/limits.svelte';
  import { ALL_TEAMS } from '../lib/teams.svelte';
  import { t } from '../lib/i18n';

  export type ShellItem = {
    id: string;
    name: string;
    hint?: string;
    /** how many of its bubbles are producing. What makes a project float in
     *  this column, and the only thing that tints it. */
    hot?: number;
    life?: Lifecycle;
    warmAt?: string;
    /** its team */
    team?: string;
    /** from a team that is not yours: you were invited to THIS project */
    shared?: boolean;
    /** its mascot in the mood of its band (an image URL), when it has one:
     *  shown instead of the band's icon */
    mascot?: string;
    /** its mascot is being drawn: a spinner where its band or mascot goes */
    drawing?: boolean;
  };

  /** A chat with the AI, as the column lists it. */
  export type ShellChat = { id: string; title: string; mode: 'chat' | 'plan' | 'spec'; status: string; updated: string; pinned?: boolean };

  /** A team, for the picker. */
  export type ShellTeam = { id: string; name: string; personal: boolean };

  /** Something in the column that is NOT a workspace: a screen the whole app
   *  has, reached the same way you reach a project. */
  export type ShellPin = {
    id: string;
    name: string;
    face: string;
    href?: string;
    /** in the group above the projects instead of in the foot's menu: the
     *  places looked at every day (Everything, Inbox, Planner…). */
    top?: boolean;
    /** Not available here, and why (e.g. the planner from "All teams"): shown
     *  disabled, with the reason, instead of disappearing. */
    off?: string;
  };

  let {
    items = [],
    pins = [],
    pinned = '',
    current = '',
    label = t('Projects'),
    version = '',
    latest = '',
    updateNote = '',
    onversion,
    newLabel = t('New'),
    pane = $bindable<HTMLElement | null>(null),
    onselect,
    onpin,
    onsignout,
    focus = false,
    onfocus,
    onsearch,
    onrename,
    ondelete,
    onavatar,
    /** create one and say which it is, so it can be named straight away */
    oncreate,
    teamList = [],
    team = '',
    allTeams = false,
    viewingAll = false,
    createIn = [],
    onteam,
    chats,
    chat,
    chatHref = (id: string) => id,
    onchat,
    ondropchat,
    onpinchat,
    note,
    children,
    corner,
  }: {
    items?: ShellItem[];
    /** screens pinned above the list — the planner, and whatever joins it */
    pins?: ShellPin[];
    /** which pin is on screen, if any */
    pinned?: string;
    current?: string;
    label?: string;
    /** which version the server runs, or the environment when it is not one */
    version?: string;
    /** the newest version, when there is one newer than the running one */
    latest?: string;
    /** why clicking does not update, when it cannot */
    updateNote?: string;
    /** clicking the label. Only passed when there is something to do on click */
    onversion?: () => void;
    newLabel?: string;
    pane?: HTMLElement | null;
    onselect?: (id: string) => void;
    onpin?: (id: string) => void;
    /** sign out. A rare verb, at the foot and apart from the everyday ones —
     *  but VISIBLE: hidden in the omnibar, only those who already knew it was
     *  there found it. */
    onsignout?: () => void;
    /** focus view: Everything and the boards show only what I am doing now */
    focus?: boolean;
    /** switch the focus view; without it, there is no switch */
    onfocus?: () => void;
    /** open the omnibar (search and commands) */
    onsearch?: () => void;
    onrename?: (id: string, name: string) => void | Promise<void>;
    ondelete?: (id: string) => void;
    /** open the project's mascot ("Avatar…" in its menu) */
    onavatar?: (id: string) => void;
    /** `team` arrives when chosen in "New project in…" (see `createIn`) */
    oncreate?: (team?: string) => void;
    /** the viewer's teams; with more than one the picker appears */
    teamList?: ShellTeam[];
    /** the team being worked in */
    team?: string;
    /** offer "All teams" in the picker (anyone in two or more shared teams) */
    allTeams?: boolean;
    /** "All teams" is being viewed */
    viewingAll?: boolean;
    /** with something here, creating asks for a team: "New project in …", one
     *  per team. It is for "All teams", which is a view and not a destination. */
    createIn?: ShellTeam[];
    /** a team's id, or `ALL_TEAMS` */
    onteam?: (id: string) => void;
    /** the person's chats with the AI; without them, no Chats section */
    chats?: ShellChat[];
    /** the chat on screen ('' = a new one), if a chat is */
    chat?: string;
    /** a chat's address ('' = a new one) */
    chatHref?: (id: string) => string;
    /** open a chat ('' = start a new one) */
    onchat?: (id: string) => void;
    /** delete a chat (the caller asks first) */
    ondropchat?: (id: string) => void;
    /** pin a chat to the top of the list, or unpin it */
    onpinchat?: (id: string, pinned: boolean) => void;
    /** what sits at the foot of the column, just above its menu (the
     *  Watcher's wrap-ups); told whether the column is a rail */
    note?: Snippet<[boolean]>;
    children?: Snippet;
    /** what floats over the pane without going INSIDE it: the bottom-left
     *  corner. It lives here and not in the app because `position: fixed`
     *  measures against the window, and the window includes the project
     *  column — a fixed floater on the left draws over the sidebar. */
    corner?: Snippet;
  } = $props();

  let now = $state(Date.now());
  const clock = setInterval(() => (now = Date.now()), 60_000);
  onDestroy(() => clearInterval(clock));
  function production(at = '') { const relative = ago(at, now); return relative ? relative[0].toUpperCase() + relative.slice(1) : t('No production recorded'); }

  /** The pinned ones split: above the list or at the foot of the column. */
  const head = $derived(pins.filter((p) => p.top));
  const own = $derived(items.filter((p) => !p.shared));
  const shared = $derived(items.filter((p) => p.shared));
  const teamNow = $derived(teamList.find((tm) => tm.id === team));
  const foot = $derived(pins.filter((p) => !p.top));

  // Collapsed or not, as it was left last time. The preference is read on mount
  // instead of always starting wide: whoever works with the narrow column
  // should not have to collapse it again on every reload.
  let railed = $state(rail.get());
  function toggleRail() {
    railed = !railed;
    rail.set(railed);
  }

  /** Collapsed to the rail, as chosen. Never on a phone, where the column is
   *  a drawer (below); and the choice is not touched there, so back on a
   *  wide screen what they chose comes back. */
  const shutByWidth = $derived(!narrow.on && railed);

  /** On a phone there is no room for a column beside the content, not even
   *  the rail: the column is a drawer, opened from a bar at the top and shut
   *  again once a place is picked. */
  let drawer = $state(false);

  // Where the column ends, for what floats over the page beside it (the HUD
  // row on a tablet: app.css, --nav-edge). Followed as it is dragged or railed;
  // 0 on a phone, where the column is a drawer over the page.
  $effect(() => {
    const root = document.documentElement;
    if (narrow.on) { root.style.setProperty('--nav-edge', '0px'); return () => root.style.removeProperty('--nav-edge'); }
    const nav = document.querySelector<HTMLElement>('.shell-nav');
    if (!nav) return;
    const put = () => root.style.setProperty('--nav-edge', `${Math.round(nav.getBoundingClientRect().right)}px`);
    put();
    const watch = new ResizeObserver(put);
    watch.observe(nav);
    return () => { watch.disconnect(); root.style.removeProperty('--nav-edge'); };
  });
  $effect(() => {
    void current, pinned, team, narrow.on;
    drawer = false;
  });
  let editing = $state<string | null>(null);
  let draft = $state('');

  // Both scrolling boxes fade at the edge that still has content behind it.
  const listFade = edgeFade();

  // The projects list folds under its heading, as it was left last time. Only
  // in the wide column: the rail has no heading to fold it with, so there it
  // always shows.
  let folded = $state(projectsFolded.get());

  // The open column's width, dragged by its edge (or the arrow keys on the
  // grip), remembered in this browser. Double-click puts it back.
  let sideW = $state(sidebarWidth.get());
  const clampW = (px: number) => Math.min(SIDE_W.max, Math.max(SIDE_W.min, px));
  function resize(e: PointerEvent) {
    if (e.button !== 0) return;
    e.preventDefault();
    const grip = e.currentTarget as HTMLElement;
    grip.setPointerCapture(e.pointerId);
    const x0 = e.clientX;
    const w0 = sideW;
    document.body.classList.add('resizing-cols');
    const move = (m: PointerEvent) => (sideW = clampW(w0 + m.clientX - x0));
    const up = () => {
      grip.removeEventListener('pointermove', move);
      grip.removeEventListener('pointerup', up);
      grip.removeEventListener('pointercancel', up);
      document.body.classList.remove('resizing-cols');
      sidebarWidth.set(sideW);
    };
    grip.addEventListener('pointermove', move);
    grip.addEventListener('pointerup', up);
    grip.addEventListener('pointercancel', up);
  }
  function resizeKey(e: KeyboardEvent) {
    const step = e.shiftKey ? 40 : 12;
    if (e.key === 'ArrowLeft') sideW = clampW(sideW - step);
    else if (e.key === 'ArrowRight') sideW = clampW(sideW + step);
    else return;
    e.preventDefault();
    sidebarWidth.set(sideW);
  }
  function toggleFolded() {
    folded = !folded;
    projectsFolded.set(folded);
  }
  // The chats fold the same way, and show the newest few until asked for all:
  // they sit above the projects and must not push them away.
  let chatsShut = $state(chatsFolded.get());
  function toggleChats() {
    chatsShut = !chatsShut;
    chatsFolded.set(chatsShut);
  }
  const CHATS_SHOWN = 6;
  let allChats = $state(false);
  // Pinned ones always show (the server lists them first).
  const listedChats = $derived(
    (chats ?? []).filter((c, i) => allChats || c.pinned || i < CHATS_SHOWN || c.id === chat),
  );
  /** A click that the app routes; modified clicks stay the browser's. */
  function routeClick(e: MouseEvent, id: string) {
    if (e.metaKey || e.ctrlKey || e.shiftKey || e.button !== 0 || !onchat) return;
    e.preventDefault();
    onchat(id);
  }
  const paneFade = edgeFade();

  function startRename(id: string, name: string) {
    editing = id;
    draft = name;
  }
  function commitRename() {
    // An empty name is not a rename, it is a deletion nobody asked for.
    const id = editing;
    const named = !!id && !!draft.trim();
    editing = null;
    if (!id || !named) return;
    onrename?.(id, draft.trim());
  }
  // Asking which team a new project goes to ("All teams" is a view, not a
  // destination).
  let picking = $state(false);
  // The app opens its wizard (a name, then a mascot).
  // On a phone the drawer gives way to it.
  function create(team?: string) {
    drawer = false;
    oncreate?.(team);
  }
</script>

<!-- A pinned row: same height, same highlight and same anatomy as a project's,
     above the list or at the foot depending on what it answers. -->
{#snippet pinRow(p: ShellPin)}
  {#if p.off}
    <!-- Not available here: shown, dimmed, with the reason, instead of
         disappearing (a row that comes and goes is a row nobody trusts). -->
    <div class="proj off">
      <span class="pin-row" data-scope="navigation" data-part="trigger" data-layout={shutByWidth ? 'rail' : 'sidebar'}
        role="link" aria-disabled="true" title={`${p.name} · ${p.off}`}>
        <span class="pin"><Icon of={p.face} tint /></span>
        <span data-scope="navigation" data-part="trigger-text" data-layout={shutByWidth ? 'rail' : 'sidebar'}>{p.name}</span>
        {#if !shutByWidth}<span class="off-why">{p.off}</span>{/if}
      </span>
    </div>
  {:else}
  <div class="proj" class:on={pinned === p.id}>
    <!-- Our own anchor, not a `Navigation.Trigger`: it is a PLACE and has an
         address — it opens in another tab, it is copied, and if the app's
         handler did not run, the browser navigates anyway. It carries
         Skeleton's `data-part` by hand so the row looks exactly like a
         project's, which is the only thing borrowed from the component. -->
    <a
      class="pin-row"
      data-scope="navigation"
      data-part="trigger"
      data-layout={shutByWidth ? 'rail' : 'sidebar'}
      href={p.href ?? '#'}
      title={p.name}
      onclick={(e) => {
        if (e.metaKey || e.ctrlKey || e.shiftKey || e.button !== 0) return;
        // Without a handler it is not cancelled: killing the link and not
        // navigating instead is how you build a control that does nothing.
        if (!onpin) return;
        e.preventDefault();
        onpin(p.id);
      }}>
      <span class="pin"><Icon of={p.face} tint /></span>
      <!-- `data-layout` on the TEXT too, not only on the row: Skeleton sets the
           font size on `[data-part='trigger-text'][data-layout=…]`, and without
           the attribute the rule did not apply — a pinned row's text came out
           at the document's size and a project's at the component's, two sizes
           in the same column. -->
      <span data-scope="navigation" data-part="trigger-text" data-layout={shutByWidth ? 'rail' : 'sidebar'}>
        {p.name}
      </span>
    </a>
  </div>
  {/if}
{/snippet}

{#snippet versionBadge()}
  {#if latest}
    <Tooltip positioning={{ placement: shutByWidth ? 'right' : 'bottom' }} openDelay={120} closeDelay={60}>
      <!-- Clickable ONLY when this instance can install it. If not, the
           tooltip says why, and the click promises nothing. -->
      <Tooltip.Trigger class={onversion ? 'ver new live' : 'ver new'} onclick={onversion}>
        <span class="dot" aria-hidden="true"></span>{version}
      </Tooltip.Trigger>
      <Portal>
        <Tooltip.Positioner>
          <Tooltip.Content>
            {t('{latest} available — {what}', { latest, what: onversion ? t('click to update') : updateNote })}
          </Tooltip.Content>
        </Tooltip.Positioner>
      </Portal>
    </Tooltip>
  {:else}
    <span class="ver" title={version}>{version}</span>
  {/if}
{/snippet}

<svelte:window onkeydown={(e) => { if (drawer && e.key === 'Escape') drawer = false; }} />

<div class="shell" class:phone={narrow.on}>
  {#if narrow.on}
    <header class="phone-bar">
      <button type="button" class="phone-menu" onclick={() => (drawer = true)} aria-label={t('Open the menu')}
        aria-expanded={drawer}>
        <MenuIcon class="size-5" />
      </button>
      <BrandOrb size={20} />
      <span class="display text-base">bubble.work</span>
    </header>
    {#if drawer}
      <button type="button" class="phone-scrim" aria-label={t('Close the menu')} onclick={() => (drawer = false)}></button>
    {/if}
  {/if}
  <!-- The workspaces live here. A workspace is the boundary for a body of work
       and the thing you switch between all day, so it gets the persistent
       column; the views get the floating buttons at the bottom right. -->
  <Navigation layout={shutByWidth ? 'rail' : 'sidebar'} class={`shell-nav${drawer ? ' open' : ''}`} inert={narrow.on && !drawer} style={`--side-w: ${sideW}px`}>
    <Navigation.Content>
      <Navigation.Header>
        <!-- The mark reads alone, which is exactly what the rail needs; the
             wordmark is what gets dropped when the column narrows, not the
             logo. -->
        <div class="brand" class:railed={shutByWidth}>
          <Navigation.Trigger onclick={() => (narrow.on ? (drawer = false) : toggleRail())}
            title={narrow.on ? t('Close the menu') : shutByWidth ? t('expand') : t('collapse')}>
            <BrandOrb size={shutByWidth ? 26 : 22} />
            {#if !shutByWidth}<span class="display text-base">bubble.work</span>{/if}
          </Navigation.Trigger>
          <!-- Which version this is, next to the name: it says which product
               this is. Small and dim while there is nothing to say; coloured
               when there is a newer one, and the tooltip says which and what
               to do. Also in the rail, under the orb: `v1.4.3` fits that
               width, and whoever works with the narrow column is who spends
               the most time looking at it. -->
          {#if version}{@render versionBadge()}{/if}
        </div>
      </Navigation.Header>

      <!-- Search: looks like a field, opens the omnibar, where searching and
           every command live. In the rail, the magnifier alone. -->
      {#if onsearch}
        <button type="button" class="side-search" class:railed={shutByWidth} onclick={onsearch}
          aria-label={t('Search and commands')} title={t('Search and commands · ⌘K')}>
          <SearchIcon class="size-4 shrink-0" />
          {#if !shutByWidth}
            <span class="ph">{t('Search…')}</span>
            <kbd>⌘K</kbd>
          {/if}
        </button>
      {/if}

      <!-- Everything between the brand and the foot's menu scrolls as ONE box:
           the team, the places and the projects. The brand and the menu stay. -->
      <div class="side-scroll" style={listFade.style} {@attach listFade.attach}>
      <!-- The team is the CONTEXT: its projects, its planner, its inbox, its
           channel. With more than one it is chosen here, and the choice is
           also the default team of the server and of the AI. -->
      {#if teamList.length === 1 && !allTeams}
        <!-- One team and nothing to choose: the tile says where you are, without
             a menu that would offer only what is already chosen. -->
        <div class="proj team-row">
          <div class="pin-row team-trigger static" data-scope="navigation" data-part="trigger"
            data-layout={shutByWidth ? 'rail' : 'sidebar'} title={t('Team: {name}', { name: teamNow?.name ?? '' })}>
            <Icon of={teamNow?.personal ? 'key' : 'people'} size="26px" tint />
            <span class="team-text" data-scope="navigation" data-part="trigger-text" data-layout={shutByWidth ? 'rail' : 'sidebar'}>
              {#if !shutByWidth}<small>{t('Team')}</small>{/if}
              <b>{teamNow?.name ?? ''}</b>
            </span>
          </div>
        </div>
      {:else if teamList.length > 1}
        <!-- A themed menu, like the foot's, and not a native <select>: the row
             looks like the rest of the column, and the list marks the team
             you are in. In the rail, only the team's face. -->
        <Menu positioning={{ placement: shutByWidth ? 'right-start' : 'bottom-start' }}
          onSelect={(e: { value: string }) => onteam?.(e.value)}>
          <div class="proj team-row">
            <Menu.Trigger>
              {#snippet element(attributes: Record<string, unknown>)}
                <button {...attributes} class="pin-row team-trigger" data-scope="navigation" data-part="trigger"
                  data-layout={shutByWidth ? 'rail' : 'sidebar'}
                  aria-label={viewingAll ? t('View: All teams') : t('Team you work in: {name}', { name: teamNow?.name ?? '' })}
                  title={viewingAll ? t('All teams') : t('Team: {name}', { name: teamNow?.name ?? '' })}>
                  <Icon of={viewingAll ? 'board' : teamNow?.personal ? 'key' : 'people'} size="26px" tint />
                  <span class="team-text" data-scope="navigation" data-part="trigger-text" data-layout={shutByWidth ? 'rail' : 'sidebar'}>
                    {#if !shutByWidth}<small>{viewingAll ? t('View') : t('Team')}</small>{/if}
                    <b>{viewingAll ? t('All teams') : (teamNow?.name ?? '')}</b>
                  </span>
                  {#if !shutByWidth}<ChevronsUpDownIcon class="size-4 chev" />{/if}
                </button>
              {/snippet}
            </Menu.Trigger>
          </div>
          <Portal>
            <Menu.Positioner>
              <Menu.Content class="shell-menu team-menu">
                <!-- A view, not a team: on top and apart. It gathers the
                     shared ones; the personal one is left out. -->
                {#if allTeams}
                  <Menu.Item value={ALL_TEAMS}>
                    <span class="face"><Icon of="board" tint /></span>
                    <Menu.ItemText>{t('All teams')}</Menu.ItemText>
                    <span class="tag">{t('view')}</span>
                    {#if viewingAll}<CheckIcon class="size-4 check" aria-label={t('current')} />{/if}
                  </Menu.Item>
                  <Menu.Separator />
                {/if}
                {#each teamList as tm (tm.id)}
                  <Menu.Item value={tm.id}>
                    <span class="face"><Icon of={tm.personal ? 'key' : 'people'} tint /></span>
                    <Menu.ItemText>{tm.name}</Menu.ItemText>
                    {#if tm.personal}<span class="tag">{t('private')}</span>{/if}
                    {#if tm.id === team && !viewingAll}<CheckIcon class="size-4 check" aria-label={t('current')} />{/if}
                  </Menu.Item>
                {/each}
              </Menu.Content>
            </Menu.Positioner>
          </Portal>
        </Menu>
      {/if}

      <!-- The places that are not a project, above the projects and apart
           from them: they do not scroll away with a long list. -->
      {#if head.length || onfocus}
        <Navigation.Group class="views">
          <Navigation.Menu>
            {#each head as p (p.id)}
              {@render pinRow(p)}
            {/each}
            {#if onfocus}
              <!-- A switch, not a place: it narrows what the boards show to what
                   I am doing now, and stays as it was left. -->
              <div class="proj">
                <Tooltip positioning={{ placement: 'right' }} openDelay={250} closeDelay={60}>
                  <Tooltip.Trigger>
                    {#snippet element(attributes: Record<string, unknown>)}
                      <button {...attributes} type="button" class="pin-row focus-row" class:lit={focus} data-scope="navigation" data-part="trigger"
                        data-layout={shutByWidth ? 'rail' : 'sidebar'} aria-pressed={focus} aria-describedby="focus-help" onclick={onfocus}>
                        <span class="pin"><Icon of="🎯" tint /></span>
                        <span data-scope="navigation" data-part="trigger-text" data-layout={shutByWidth ? 'rail' : 'sidebar'}>{t('Focus view')}</span>
                        {#if !shutByWidth}<span class="switch" class:on={focus} aria-hidden="true"></span>{/if}
                      </button>
                    {/snippet}
                  </Tooltip.Trigger>
                  <Portal>
                    <Tooltip.Positioner>
                      <Tooltip.Content class="focus-tip">
                        <b>{focus ? t('Focus view is on') : t('Focus view')}</b>
                        <span>{t('Everything and the project boards show only what you are doing now: your threads that are committed, in progress or in review, the bubbles that hold them and the open bubbles you own.')}</span>
                        <span class="faint">{focus ? t('Click to see everything again.') : t('Click to turn it on; it stays as you leave it.')}</span>
                      </Tooltip.Content>
                    </Tooltip.Positioner>
                  </Portal>
                </Tooltip>
                <span id="focus-help" class="sr-only">{t('Shows only your committed, in progress and in review threads.')}</span>
              </div>
            {/if}
          </Navigation.Menu>
        </Navigation.Group>
      {/if}

      <!-- The person's chats with the AI: a section that folds, like the
           projects. As a rail, one row that opens them. -->
      {#if chats}
        {#if shutByWidth}
          <Navigation.Group class="views">
            <Navigation.Menu>
              <div class="proj" class:on={chat !== undefined}>
                <a class="pin-row" data-scope="navigation" data-part="trigger" data-layout="rail" href={chatHref('')}
                  title={t('Chats')} onclick={(e) => routeClick(e, chat ?? '')}>
                  <span class="pin"><MessageCircleIcon size={14} /></span>
                  <span data-scope="navigation" data-part="trigger-text" data-layout="rail">{t('Chats')}</span>
                </a>
              </div>
            </Navigation.Menu>
          </Navigation.Group>
        {:else}
          <button type="button" class="section-toggle" aria-expanded={!chatsShut} aria-controls="side-chats" onclick={toggleChats}>
            <span class="fold-box"><ChevronRightIcon class={`size-4 chev-fold${chatsShut ? '' : ' open'}`} /></span>
            <span>{t('Chats')}</span>
            <span class="section-count">{chats.length}</span>
          </button>
          {#if !chatsShut}
            <Navigation.Group class="views chats" id="side-chats">
              <Navigation.Menu>
                <div class="proj off">
                  <span class="pin-row" data-scope="navigation" data-part="trigger" data-layout="sidebar"
                    role="link" aria-disabled="true" title={t('Coming soon')}>
                    <span class="pin"><PlusIcon size={14} /></span>
                    <span data-scope="navigation" data-part="trigger-text" data-layout="sidebar">{t('New chat')}</span>
                    <span class="off-why">{t('Coming soon')}</span>
                  </span>
                </div>
                {#each listedChats as c (c.id)}
                  <div class="proj tile" class:on={chat === c.id}>
                    <a class="pin-row" data-scope="navigation" data-part="trigger" data-layout="sidebar" href={chatHref(c.id)}
                      title={`${c.title} · ${ago(c.updated, now)}`} aria-current={chat === c.id ? 'page' : undefined} onclick={(e) => routeClick(e, c.id)}>
                      <span class="pin" class:think={c.status === 'thinking'} class:bad={c.status === 'failed'}>
                        {#if c.mode === 'plan'}<MapIcon size={13} />{:else if c.mode === 'spec'}<FileTextIcon size={13} />{:else}<MessageCircleIcon size={13} />{/if}
                      </span>
                      <span data-scope="navigation" data-part="trigger-text" data-layout="sidebar">{c.title}</span>
                    </a>
                    {#if c.pinned}<span class="chat-pin" aria-label={t('Pinned')} title={t('Pinned')}><PinIcon size={12} /></span>{/if}
                    {#if ondropchat || onpinchat}
                      <Menu onSelect={(e: { value: string }) => {
                        if (e.value === 'pin') onpinchat?.(c.id, !c.pinned);
                        if (e.value === 'delete') ondropchat?.(c.id);
                      }}>
                        <Menu.Trigger>
                          {#snippet element(attributes: Record<string, unknown>)}
                            <button {...attributes} class="proj-more" aria-label={t('Actions for {name}', { name: c.title })}
                              {@attach (el) => rowSquare(el, '.proj')}><MoreHorizontalIcon class="size-4" /></button>
                          {/snippet}
                        </Menu.Trigger>
                        <Portal>
                          <Menu.Positioner>
                            <Menu.Content>
                              {#if onpinchat}
                                <Menu.Item value="pin"><Menu.ItemText>{c.pinned ? t('Unpin') : t('Pin to the top')}</Menu.ItemText></Menu.Item>
                              {/if}
                              {#if ondropchat}
                                <Menu.Item value="delete"><Menu.ItemText>{t('Delete chat')}</Menu.ItemText></Menu.Item>
                              {/if}
                            </Menu.Content>
                          </Menu.Positioner>
                        </Portal>
                      </Menu>
                    {/if}
                  </div>
                {/each}
                {#if chats.length > CHATS_SHOWN}
                  <button type="button" class="more-chats" onclick={() => (allChats = !allChats)}>
                    {allChats ? t('Show fewer') : t('Show all ({n})', { n: chats.length })}
                  </button>
                {/if}
              </Navigation.Menu>
            </Navigation.Group>
          {/if}
        {/if}
      {/if}

      <!-- The heading folds the list. It says how many there are, so a folded
           list still tells how much is inside it. -->
      {#if !shutByWidth}
        <button type="button" class="section-toggle" aria-expanded={!folded} aria-controls="side-projects" onclick={toggleFolded}>
          <span class="fold-box"><ChevronRightIcon class={`size-4 chev-fold${folded ? '' : ' open'}`} /></span>
          <span>{label}</span>
          <span class="section-count">{items.length}</span>
        </button>
      {/if}

      {#if shutByWidth || !folded}
      <Navigation.Group class="projects" id="side-projects">
        <Navigation.Menu>
          {#each [...own, ...shared] as p, i (p.id)}
            {#if p.shared && (i === 0 || !([...own, ...shared][i - 1].shared)) && !shutByWidth}
              <p class="shared-label">{t('Shared with you')}</p>
            {/if}
            {#if editing === p.id && !shutByWidth}
              <!-- Renaming happens IN PLACE. A dialog for one field is a dialog
                   asking you to confirm you meant to type.
                   Focused explicitly, not with `autofocus`: the attribute only
                   acts on a page's first parse, so an input that appears later
                   never gets it — the typing went to the page instead. -->
              <input autocomplete="off" data-1p-ignore data-lpignore="true" data-bwignore data-form-type="other"
                class="rename"
                {@attach (el: HTMLInputElement) => { el.focus(); el.select(); }}
                bind:value={draft} {@attach limited('workspaces.name')}
                onblur={commitRename}
                onkeydown={(e) => {
                  if (e.key === 'Enter') commitRename();
                  if (e.key === 'Escape') editing = null;
                }} />
            {:else}
              <div class="proj" class:tile={!shutByWidth && !!(onrename || ondelete)} class:on={current === p.id} class:burning={!!p.hot}>
                <Navigation.Trigger
                  onclick={() => onselect?.(p.id)}
                  ondblclick={() => startRename(p.id, p.name)}
                  aria-describedby={`project-production-${p.id}`}
                  title={p.hot
                    ? `${p.name} · ${p.hot === 1 ? t('1 bubble producing') : t('{n} bubbles producing', { n: p.hot })}`
                    : p.hint
                      ? `${p.name} · ${p.hint}`
                      : p.name}>
                  <Tooltip positioning={{ placement: 'right' }} openDelay={120} closeDelay={60}>
                    <Tooltip.Trigger>
                      {#snippet element(attributes: Record<string, unknown>)}
                        <span {...attributes} class="project-buoyancy" title="">
                          {#if p.drawing}<span class="project-drawing" role="status" aria-label={t('Drawing its mascot…')}><LoaderIcon class="size-5" /></span>{:else if p.mascot}<img class="project-mascot" src={p.mascot} alt="" />{:else}<Icon of={bandFace(p.life ?? 'dormant')} size="26px" tint />{/if}
                        </span>
                      {/snippet}
                    </Tooltip.Trigger>
                    <Portal>
                      <Tooltip.Positioner>
                        <Tooltip.Content>{production(p.warmAt)}</Tooltip.Content>
                      </Tooltip.Positioner>
                    </Portal>
                  </Tooltip>
                  <Navigation.TriggerText>{p.name}</Navigation.TriggerText>
                </Navigation.Trigger>
                <span id={`project-production-${p.id}`} class="sr-only">{t('Last production: {when}', { when: production(p.warmAt) })}</span>
                {#if !shutByWidth && (onrename || ondelete || onavatar)}
                  <Menu onSelect={(e: { value: string }) => {
                    if (e.value === 'rename') startRename(p.id, p.name);
                    if (e.value === 'avatar') { drawer = false; onavatar?.(p.id); }
                    if (e.value === 'delete') ondelete?.(p.id);
                  }}>
                    <Menu.Trigger>
                      {#snippet element(attributes: Record<string, unknown>)}
                        <button {...attributes} class="proj-more" aria-label={t('Actions for {name}', { name: p.name })}
                          {@attach (el) => rowSquare(el, '.proj')}><MoreVerticalIcon class="size-4" /></button>
                      {/snippet}
                    </Menu.Trigger>
                    <Portal>
                      <Menu.Positioner>
                        <Menu.Content>
                          {#if onrename}<Menu.Item value="rename"><Menu.ItemText>{t('Rename')}</Menu.ItemText></Menu.Item>{/if}
                          {#if onavatar}<Menu.Item value="avatar"><Menu.ItemText>{t('Avatar…')}</Menu.ItemText></Menu.Item>{/if}
                          {#if ondelete}<Menu.Item value="delete"><Menu.ItemText>{t('Delete project')}</Menu.ItemText></Menu.Item>{/if}
                        </Menu.Content>
                      </Menu.Positioner>
                    </Portal>
                  </Menu>
                {/if}
              </div>
            {/if}
          {/each}
        </Navigation.Menu>
      </Navigation.Group>
      {/if}
      </div>

      {#if note}<div class="side-note" class:on-line={!shutByWidth}>{@render note(shutByWidth)}</div>{/if}

      <!-- Pinned to the bottom in both layouts. Creating a project, the places
           not visited every day (inventory, prompts, settings) and signing out
           go together in ONE menu: loose rows would steal from the project list
           the height that is its own. -->
      {#if oncreate || foot.length || onsignout}
        <Navigation.Footer class="new-foot">
          <Navigation.Menu>
            <Menu
              positioning={{ placement: shutByWidth ? 'right-end' : 'top-start' }}
              onSelect={(e: { value: string }) => {
                if (e.value === 'create') {
                  if (createIn.length > 1) picking = true;
                  else create(createIn[0]?.id);
                }
                else if (e.value === 'signout') onsignout?.();
                else onpin?.(e.value);
              }}>
              <div class="proj" class:on={foot.some((p) => p.id === pinned)}>
              <Menu.Trigger>
                {#snippet element(attributes: Record<string, unknown>)}
                  <!-- The row looks like the rest of the column: it carries
                       Skeleton's `data-part` by hand, like the pinned ones.
                       Marked when what is on screen is one of its places, so
                       the column keeps saying where you are. -->
                  <button
                    {...attributes}
                    class="pin-row menu-row"
                    data-scope="navigation"
                    data-part="trigger"
                    data-layout={shutByWidth ? 'rail' : 'sidebar'}
                    title={t('Menu')}>
                    <MenuIcon class={shutByWidth ? 'size-5' : 'size-4'} />
                    <span data-scope="navigation" data-part="trigger-text" data-layout={shutByWidth ? 'rail' : 'sidebar'}>
                      {foot.find((p) => p.id === pinned)?.name ?? t('Menu')}
                    </span>
                  </button>
                {/snippet}
              </Menu.Trigger>
              </div>
              <Portal>
                <Menu.Positioner>
                  <Menu.Content class="shell-menu">
                    <!-- One entry always. With no team in view ("All teams"),
                         it asks which team: a project is born in a team. -->
                    {#if oncreate}
                      <Menu.Item value="create">
                        <PlusIcon class="size-4" />
                        <Menu.ItemText>{newLabel}</Menu.ItemText>
                      </Menu.Item>
                    {/if}
                    {#each foot as p (p.id)}
                      <Menu.Item value={p.id} disabled={!!p.off}>
                        <span class="face"><Icon of={p.face} tint /></span>
                        <Menu.ItemText>{p.name}</Menu.ItemText>
                        {#if p.off}<span class="off-why">{p.off}</span>{/if}
                      </Menu.Item>
                    {/each}
                    {#if onsignout}
                      <!-- Last and apart: it belongs to the SESSION, not a place. -->
                      <Menu.Separator />
                      <Menu.Item value="signout">
                        <span class="face"><Icon of="door" tint /></span>
                        <Menu.ItemText>{t('Sign out')}</Menu.ItemText>
                      </Menu.Item>
                    {/if}
                  </Menu.Content>
                </Menu.Positioner>
              </Portal>
            </Menu>
          </Navigation.Menu>
        </Navigation.Footer>
      {/if}
    </Navigation.Content>
  </Navigation>

  {#if picking}
    <Dialog open onOpenChange={(e: { open: boolean }) => { if (!e.open) picking = false; }}>
      <Portal>
        <Dialog.Backdrop class="scrim" style="z-index: var(--z-drawer-scrim)" />
        <Dialog.Positioner class="fixed inset-0 flex items-center justify-center p-4" style="z-index: var(--z-drawer)">
          <Dialog.Content class="card bg-surface-100-900 w-full max-w-sm space-y-4 p-5 shadow-xl">
            <div>
              <Dialog.Title class="text-lg font-bold">{newLabel}</Dialog.Title>
              <Dialog.Description class="muted text-sm">{t('Which team is it for? It is born there, with that team\'s people and features.')}</Dialog.Description>
            </div>
            <div class="team-choices">
              {#each createIn as tm, i (tm.id)}
                <button type="button" class="team-choice"
                  {@attach (el: HTMLButtonElement) => { if (i === 0) el.focus(); }}
                  onclick={() => { picking = false; create(tm.id); }}>
                  <Icon of={tm.personal ? 'key' : 'people'} size="26px" tint />
                  <span>{tm.name}</span>
                </button>
              {/each}
            </div>
            <div class="flex justify-end">
              <button class="btn btn-sm preset-tonal-surface" onclick={() => (picking = false)}>{t('Cancel')}</button>
            </div>
          </Dialog.Content>
        </Dialog.Positioner>
      </Portal>
    </Dialog>
  {/if}

  <div class="col">
    {#if !shutByWidth && !narrow.on}
      <!-- The column's edge: drag it to widen or narrow the sidebar. A
           focusable separator with a value is the ARIA window-splitter
           pattern, which the linter does not know. -->
      <!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_noninteractive_element_interactions -->
      <div class="side-grip" role="separator" aria-orientation="vertical" tabindex="0"
        aria-label={t('Resize the sidebar')} aria-valuenow={sideW} aria-valuemin={SIDE_W.min} aria-valuemax={SIDE_W.max}
        title={t('Drag to resize · double-click to reset')}
        onpointerdown={resize} onkeydown={resizeKey}
        ondblclick={() => { sideW = SIDE_W.start; sidebarWidth.set(sideW); }}></div>
    {/if}
    <main class="pane" bind:this={pane} style={paneFade.style} {@attach paneFade.attach}>
      {@render children?.()}
    </main>
    {@render corner?.()}
  </div>
</div>

<style>
  /* Nav column, then everything else. `align-items: stretch` is what lets
     Navigation's own `height: 100%` mean something. */
  .shell {
    /* `dvh` and not `vh`: on a phone the browser bar comes and goes, and
       `100vh` counts the screen as if it were never there — the app's footer
       ends up under it, out of reach. */
    height: 100dvh;
    overflow: hidden;
    display: grid;
    grid-template-columns: auto 1fr;
    align-items: stretch;
  }
  .shell :global(.shell-nav) {
    border-right: 1px solid var(--line);
    background: transparent;
  }
  /* A phone: a bar on top, the content under it, the column a drawer. */
  .shell.phone { grid-template-columns: minmax(0, 1fr); grid-template-rows: auto minmax(0, 1fr); }
  .phone-bar {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    box-sizing: content-box;
    height: 2.75rem;
    padding: var(--safe-t) 0.75rem 0 0.4rem;
    border-bottom: 1px solid var(--line);
    /* The same frosted glass as every screen's header. */
    position: relative;
    z-index: var(--z-chrome);
    background: var(--header-bg);
    -webkit-backdrop-filter: var(--header-blur);
    backdrop-filter: var(--header-blur);
  }
  .phone-menu {
    display: grid;
    place-items: center;
    width: 2.25rem;
    height: 2.25rem;
    border-radius: 0.6rem;
  }
  .phone-menu:hover { background: var(--hover); }
  .phone-scrim {
    position: fixed;
    inset: 0;
    z-index: var(--z-drawer-scrim);
    background: rgb(0 0 0 / 0.45);
  }
  .shell.phone :global(.shell-nav) {
    position: fixed;
    inset: 0 auto 0 0;
    z-index: var(--z-drawer);
    width: min(85vw, 20rem);
    padding-top: var(--safe-t);
    padding-bottom: var(--safe-b);
    background: var(--surface-solid);
    box-shadow: 0 0 40px rgb(0 0 0 / 0.35);
    transform: translateX(-105%);
    transition: transform 0.2s ease;
  }
  .shell.phone :global(.shell-nav.open) { transform: none; }
  @media (prefers-reduced-motion: reduce) { .shell.phone :global(.shell-nav) { transition: none; } }
  /* Skeleton fixes the open column at 17.5rem; ours is dragged (`--side-w`). */
  .shell :global(.shell-nav[data-layout='sidebar']) { width: var(--side-w, 17.5rem); }
  /* The grip straddles the column's border: wide enough to catch, invisible
     until hovered, then a line in the accent. */
  .side-grip {
    position: absolute;
    top: 0;
    bottom: 0;
    left: -4px;
    z-index: 5;
    width: 8px;
    touch-action: none;
  }
  .side-grip::after {
    content: '';
    position: absolute;
    top: 0;
    bottom: 0;
    left: 3px;
    width: 2px;
    background: var(--accent);
    opacity: 0;
    transition: opacity 0.15s ease;
  }
  .side-grip:hover::after, .side-grip:focus-visible::after, :global(body.resizing-cols) .side-grip::after { opacity: 0.7; }
  .side-grip:focus-visible { outline: none; }
  /* Header, projects and footer hang off `content`, not off the root, so the
     root's rows never reached them — the button pinned in the rail (a flex
     column) and floated mid-way in the sidebar. Make `content` the full-height
     column instead. Only in the sidebar layout: the rail's content is
     `display: contents`, and giving that a height would undo the rail. */
  /* A flex chain rather than a percentage: `height: 100%` resolves against the
     root's own height, which comes from `align-items: stretch` and is not
     definite, so the percentage falls back to auto and the column grows to its
     contents — taking the pinned footer past the bottom edge with it. */
  .shell :global(.shell-nav) { display: flex; flex-direction: column; overflow: hidden; }
  .shell :global(.shell-nav [data-part='content'][data-layout='sidebar']) {
    flex: 1 1 auto;
    min-height: 0;
    display: flex;
    flex-direction: column;
    /* Skeleton aligns this column to `start`, which makes every child as wide as
       its text. The rows need the column. */
    align-items: stretch;
    gap: 0.75rem;
  }
  /* The rail's group is `display: contents`, which has no box and therefore
     cannot scroll. It needs to be one. */
  .shell :global(.shell-nav[data-layout='rail'] .projects) {
    display: flex;
    flex-direction: column;
    gap: 1rem;
  }
  /* Same in the rail for the group above the projects, with a rule under it:
     the label that separates them in the sidebar does not fit the rail. */
  .shell :global(.shell-nav[data-layout='rail'] .views) {
    display: flex;
    flex-direction: column;
    gap: 1rem;
    padding-bottom: 1rem;
    border-bottom: 1px solid var(--line);
  }
  /* The middle of the column scrolls as one box —team, places, projects— and
     not the column: with the overflow on the root, a long list pushed the
     footer past the bottom edge and the menu went with it; the point of
     pinning it was that it never moves. */
  .side-note { flex: none; }
  /* Wide, the note sits ON the menu's line: the column's gap (0.75rem, above)
     is taken back, so the sheet is cut exactly where the line starts. */
  .side-note.on-line { margin-bottom: -0.75rem; }
  .side-scroll {
    flex: 1 1 auto;
    min-height: 0;
    overflow-y: auto;
    display: flex;
    flex-direction: column;
    align-items: stretch;
    gap: 0.75rem;
    /* The box spans the whole column, so the thumb (lib/scrollbars.ts) rides
       the sidebar's own edge instead of floating in the middle of the padding.
       The left padding comes back inside; on the right, just the thumb's strip
       (6px plus its 2px margin) and a breath, so the rows reach up to it
       without running under it. */
    margin-inline: -1rem;
    padding-inline: 1rem 0.75rem;
  }
  /* Collapsed, the thumb would be a second vertical line in a column 100px
     wide, next to the one that already separates the rail from the board, so
     the overlay draws none in a rail. It still scrolls, and the squares sit
     centred. */
  :global(.shell-nav[data-layout='rail']) .side-scroll { gap: 1rem; padding-inline: 1rem; }

  /* The projects heading, as a button that folds the list. A row the size of
     the tiles around it —same padding, the arrow in the icons' 22px column—
     so it reads as part of the column and is as easy to hit. */
  .section-toggle {
    display: flex;
    align-items: center;
    gap: 0.6rem;
    width: 100%;
    min-height: 2.5rem;
    padding: 0.35rem 0.5rem;
    border: none;
    border-radius: var(--radius-base, 8px);
    background: transparent;
    color: var(--muted);
    font-size: var(--text-sm);
    font-weight: 600;
    letter-spacing: 0.01em;
    text-align: left;
    cursor: pointer;
    transition: background 0.12s ease, color 0.12s ease;
  }
  .section-toggle:hover { color: var(--text); background: var(--hover); }
  .section-toggle:focus-visible { outline: 2px solid var(--accent); outline-offset: -2px; }
  .fold-box { flex: none; display: grid; place-content: center; width: 22px; height: 22px; }
  .section-toggle :global(.chev-fold) { transition: transform 0.15s ease; }
  .section-toggle :global(.chev-fold.open) { transform: rotate(90deg); }
  .section-count {
    margin-left: auto;
    min-width: 1.6rem;
    padding: 0.05rem 0.45rem;
    border-radius: 999px;
    background: var(--hover);
    font-size: 0.75rem;
    font-variant-numeric: tabular-nums;
    text-align: center;
  }

  .project-buoyancy { display: inline-grid; place-items: center; flex: none; width: 28px; height: 28px; }
  /* A project's own mascot, in its band's mood, where the band icon goes. */
  .project-mascot { width: 26px; height: 26px; object-fit: contain; border-radius: 8px; }
  /* Its mascot is being drawn: a spinner where its state shows. */
  .project-drawing { display: inline-grid; place-items: center; width: 26px; height: 26px; color: var(--muted); }
  .project-drawing :global(svg) { animation: project-spin 0.9s linear infinite; }
  @keyframes project-spin { to { transform: rotate(360deg); } }
  @media (prefers-reduced-motion: reduce) { .project-drawing :global(svg) { animation: none; } }
  .menu-row { border: none; background: transparent; text-align: left; cursor: pointer; }
  /* The menu is portalled to <body>: it is styled by its class. */
  :global(.shell-menu) { min-width: 13rem; }
  :global(.shell-menu [data-part='item']) { display: flex; align-items: center; gap: 0.55rem; justify-content: flex-start; }
  :global(.shell-menu .face) { width: 1rem; text-align: center; }
  :global(.shell-menu [data-part='item'][data-disabled]) { opacity: 0.45; cursor: not-allowed; }
  :global(.shell-menu .off-why) { margin-left: auto; padding-left: 0.8rem; color: var(--muted); font-size: 0.72rem; }

  /* `margin-top: auto` is what pins it in both layouts. */
  .shell :global(.shell-nav [data-part='footer']) {
    margin-top: auto;
    /* `align-items: start` on the column would leave the rule as wide as the
       word, and a divider that stops mid-column reads as a mistake. */
    align-self: stretch;
    width: 100%;
    padding-top: 0.4rem;
    border-top: 1px solid var(--line);
  }
  /* `position: relative` so the corner measures against the pane and not the
     window. The column does not scroll —`.pane` does— so what is anchored here
     stays put. */
  .col { position: relative; display: flex; flex-direction: column; min-width: 0; min-height: 0; }

  /* A row. Every selector here is scoped to `[data-scope='navigation']` on
     purpose: the ⋮ is a `Menu.Trigger`, which carries `data-part='trigger'`
     too, so an unscoped rule painted the menu button with the row's highlight
     and gave it a block of its own. Same part name, different component. */
  /* The pinned ones use the same row as a project — same height, same
     highlight — and are separated from the list by a line, not by space: they
     are another kind of thing, and space alone says "there is a gap". */

  .proj {
    position: relative;
    display: flex;
    align-items: center;
    gap: 0.15rem;
    width: 100%;
  }
  /* Skeleton's sidebar trigger is `width: 100%`, which in a flex row means the
     WHOLE row: the name ran under the ⋮ and the highlight spilled past both.
     `flex: 1` gives it everything that is actually left over, which is what the
     row is for — the name is the content, the ⋮ is furniture. */
  /* Only in the sidebar layout: the rail's trigger is a square with its own
     width, and taking that away collapses it. */
  :global(.shell-nav[data-layout='sidebar']) .proj :global([data-scope='navigation'][data-part='trigger']) {
    flex: 1 1 auto;
    width: auto;
    min-width: 0;
  }
  /* The name is one line that ends in an ellipsis, in BOTH layouts. In the rail
     it was running out of the square and across the divider — a name too long
     for the column is a fact to state, not a layout to break. */
  .proj :global([data-part='trigger-text']) {
    display: block;
    max-width: 100%;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  /* The chosen one gets a border. The background says "this one is different"
     and the border says where it STARTS and ends — which, in a column of rows
     with no separation, is the difference between a highlighted row and a
     smudge. It is inside (`inset`), so it moves nothing. */
  .proj.on:not(.tile) :global([data-scope='navigation'][data-part='trigger']) {
    background: var(--hover);
    box-shadow: inset 0 0 0 1px var(--line);
    font-weight: 600;
  }
  /* The anchor is the row: no underline and the column's colour, because the
     app's style wins over the browser's. */
  .pin-row,
  .pin-row:visited { text-decoration: none; color: inherit; }

  /* One full-width tile contains two sibling buttons: navigation and menu.
     Never nest a menu button inside the navigation button. */
  .proj.tile { gap: 0; border-radius: var(--radius-base, 8px); transition: background 0.12s ease; }
  .proj.tile:hover, .proj.tile:focus-within, .proj.tile.on { background: var(--hover); }
  .proj.tile.on { box-shadow: inset 0 0 0 1px var(--line); font-weight: 600; }
  .proj.tile :global([data-scope='navigation'][data-part='trigger']),
  .proj.tile :global([data-scope='navigation'][data-part='trigger']:hover) { background: transparent; box-shadow: none; }
  .proj.tile.burning { background: color-mix(in oklab, var(--hot) 12%, transparent); }
  .proj.tile.burning:hover, .proj.tile.burning:focus-within { background: color-mix(in oklab, var(--hot) 18%, transparent); }
  .proj.tile.burning.on { background: color-mix(in oklab, var(--hot) 26%, transparent); box-shadow: inset 0 0 0 1px color-mix(in oklab, var(--hot) 50%, transparent); }
  .proj.tile.burning.on:hover, .proj.tile.burning.on:focus-within { background: color-mix(in oklab, var(--hot) 32%, transparent); }

  .proj-more {
    position: relative;
    isolation: isolate;
    flex: none;
    display: grid;
    place-content: center;
    width: 24px;
    height: 24px;
    aspect-ratio: 1;
    padding: 0;
    border: none;
    background: transparent;
    border-radius: 7px;
    color: var(--faint);
    cursor: pointer;
    opacity: 0;
    transition: opacity 0.12s ease;
  }
  /* Shown when the row is being used — hovered, focused, or the current one.
     Three permanent ⋮ down the column is three invitations to a menu nobody
     opens; the affordance belongs to the row you are actually on. */
  .proj:hover .proj-more,
  .proj:focus-within .proj-more,
  .proj.on .proj-more,
  .proj-more[data-state='open'] {
    opacity: 1;
  }
  .proj-more::before { content: ''; position: absolute; inset: 3px; z-index: -1; border-radius: 5px; background: color-mix(in oklab, var(--text) 8%, transparent); opacity: 0; transition: opacity 0.12s ease; pointer-events: none; }
  .proj-more:hover, .proj-more[data-state='open'] { color: var(--text); }
  .proj-more:hover::before, .proj-more[data-state='open']::before { opacity: 1; }
  .proj-more:focus-visible { outline: 2px solid var(--accent); outline-offset: -4px; }
  .pin {
    flex: none; display: grid; place-content: center;
    width: 22px; height: 22px; border-radius: 7px;
    background: var(--hover); color: var(--muted);
    font-size: 0.72rem; font-weight: 700;
  }
  /* A chat: its mode in the square; thinking pulses, a failed turn is red. */
  .pin.think { box-shadow: 0 0 0 2px var(--accent); animation: chat-think 1.2s ease-in-out infinite; }
  .pin.bad { box-shadow: 0 0 0 2px var(--color-error-500, #c33); }
  @keyframes chat-think { 50% { opacity: 0.45; } }
  @media (prefers-reduced-motion: reduce) { .pin.think { animation: none; } }
  .chat-pin { flex: none; display: grid; place-content: center; width: 18px; color: var(--muted); }
  .proj:hover .chat-pin, .proj:focus-within .chat-pin { display: none; }
  .more-chats {
    align-self: flex-start; margin: 0.1rem 0 0.2rem 2.4rem; padding: 0.1rem 0.4rem;
    border: none; border-radius: 6px; background: transparent; color: var(--muted);
    font-size: 0.75rem; font-weight: 600; cursor: pointer;
  }
  .more-chats:hover { color: var(--text); background: var(--hover); }
  /* Dimmed and inert: here but not available, the reason beside it. */
  .proj.off { opacity: 0.5; cursor: not-allowed; }
  .off-why { margin-left: auto; padding-left: 0.5rem; color: var(--muted); font-size: 0.7rem; white-space: nowrap; }
  /* The switch row: a button that looks like the others, plus a pill that
     says on or off. In the rail there is no pill: the icon dims when off. */
  .focus-row { border: none; background: transparent; text-align: left; cursor: pointer; }
  :global(.shell-nav[data-layout='rail']) .focus-row:not(.lit) .pin { opacity: 0.45; }
  .switch {
    position: relative; flex: none; margin-left: auto;
    width: 26px; height: 15px; border-radius: 999px;
    background: color-mix(in oklab, var(--muted) 35%, transparent);
    transition: background 0.15s ease;
  }
  .switch::after {
    content: ''; position: absolute; top: 2px; left: 2px;
    width: 11px; height: 11px; border-radius: 50%; background: var(--surface, white);
    transition: transform 0.15s ease;
  }
  .switch.on { background: var(--accent); }
  .switch.on::after { transform: translateX(11px); }
  .rename {
    width: 100%; padding: 0.35rem 0.5rem;
    border: 1px solid var(--accent, var(--line)); border-radius: 8px;
    background: var(--surface); color: var(--text); font-size: 0.88rem;
  }

  .pane { min-width: 0; flex: 1; overflow-y: auto; }

  /* The name and the version, on the same row. The trigger does not stretch:
     if it took the whole row, the version would sit at the edge and not next
     to the name. */
  .brand { display: flex; align-items: center; gap: 0.4rem; min-width: 0; }
  .brand.railed { flex-direction: column; gap: 0.2rem; }
  .brand > :global(button:first-child) { flex: 0 1 auto; width: auto; min-width: 0; }

  .shell :global(.ver) {
    flex: none;
    max-width: 9rem;
    overflow: hidden;
    padding: 0.05rem 0.4rem;
    border: none;
    border-radius: 999px;
    background: var(--hover);
    color: var(--faint);
    font-size: 0.66rem;
    font-weight: 600;
    font-variant-numeric: tabular-nums;
    line-height: 1.5;
    text-overflow: ellipsis;
    white-space: nowrap;
    user-select: text;
  }

  /* With something new waiting: the same place, the same size, another colour.
     Not a banner — nobody needs to be interrupted to be told there is a new
     version; they need to be able to see it when they look. */
  .shell :global(.ver.new) {
    background: color-mix(in oklab, var(--accent, var(--text)) 18%, transparent);
    color: var(--accent, var(--text));
    cursor: default;
  }
  .shell :global(.ver.new.live) { cursor: pointer; }
  .shell :global(.ver.new.live:hover) {
    background: color-mix(in oklab, var(--accent, var(--text)) 30%, transparent);
  }
  .dot {
    display: inline-block;
    width: 6px;
    height: 6px;
    margin-right: 0.3rem;
    vertical-align: middle;
    border-radius: 999px;
    background: currentColor;
  }

  /* What burns, in the column.

     The SAME colour as the board's hot band —`--hot`— and not a new red:
     whoever already learned that this orange means "producing" does not have
     to learn it again here.

     TRANSLUCENT over the column, and that was the mistake that took three
     rounds. Mixing it against `--surface-solid` —almost white in light mode—
     turned the row into a WHITE CARD over the column's lilac gradient: it
     looked raised, not hot, and hover left it entirely white. A translucent
     wash lets the column show through, so what changes is the temperature and
     not the material.

     And selection is said with MORE of the same wash, not with the usual grey:
     two signals on the same channel spoil each other, and here the channel is
     the row's colour. A hot, chosen row is the most loaded of all.

     No number. The column answers "where is something happening?", and how
     many bubbles burn is a question for the board, one click away. */
  .proj.burning:not(.tile) :global([data-scope='navigation'][data-part='trigger']) {
    background: color-mix(in oklab, var(--hot) 12%, transparent);
  }
  /* Hover raises the same wash. Skeleton's, in light mode, is almost white,
     and erased the row right as it was pointed at. */
  .proj.burning:not(.tile) :global([data-scope='navigation'][data-part='trigger']:hover) {
    background: color-mix(in oklab, var(--hot) 18%, transparent);
  }
  .proj.burning.on:not(.tile) :global([data-scope='navigation'][data-part='trigger']) {
    background: color-mix(in oklab, var(--hot) 26%, transparent);
    /* The border, in the same orange: a grey over the warm wash reads as dirt
       and not as a border. */
    box-shadow: inset 0 0 0 1px color-mix(in oklab, var(--hot) 50%, transparent);
  }
  .proj.burning.on:not(.tile) :global([data-scope='navigation'][data-part='trigger']:hover) {
    background: color-mix(in oklab, var(--hot) 32%, transparent);
  }
  .proj.burning :global([data-scope='navigation'][data-part='trigger'] .pin) {
    color: var(--hot);
    background: color-mix(in oklab, var(--hot) 14%, transparent);
  }
  /* The team picker: a row like the list's, with its name on two lines (what
     it is and which) and the "pick one" chevron. */
  .team-row { margin-bottom: 0.1rem; }
  .team-trigger { width: 100%; }
  /* More specific than `.proj`'s one-line rule: here there are two lines,
     "Team" and which. */
  .proj.team-row .team-text { display: flex; flex-direction: column; align-items: flex-start; min-width: 0; flex: 1; line-height: 1.15; white-space: normal; }
  .team-text small { color: var(--muted); font-size: 0.7rem; font-weight: 600; text-transform: uppercase; letter-spacing: 0.04em; }
  .team-text b { max-width: 100%; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-weight: 700; }
  .shell :global(.shell-nav[data-layout='rail'] .proj.team-row .team-text) { align-items: center; }
  .team-trigger :global(.chev) { flex: none; color: var(--muted); }
  /* One team: the same tile, but a label, not a control. */
  .team-trigger.static { cursor: default; }
  .team-trigger.static:hover { background: transparent; filter: none; }

  /* The search field: a button dressed as an input, a quiet surface with the
     shortcut at its edge. */
  .side-search {
    display: flex;
    align-items: center;
    gap: 0.55rem;
    width: 100%;
    min-height: 2.3rem;
    padding: 0.4rem 0.6rem;
    border: 1px solid var(--line);
    border-radius: 10px;
    background: color-mix(in oklab, var(--text) 4%, transparent);
    color: var(--muted);
    font-size: 0.85rem;
    text-align: left;
    cursor: var(--cur-pointer, pointer);
    transition: background 0.12s ease, border-color 0.12s ease, color 0.12s ease, box-shadow 0.12s ease;
  }
  .side-search:hover { color: var(--text); border-color: color-mix(in oklab, var(--accent) 45%, var(--line)); background: color-mix(in oklab, var(--text) 7%, transparent); }
  .side-search:focus-visible { outline: none; box-shadow: 0 0 0 2px color-mix(in oklab, var(--accent) 55%, transparent); }
  .side-search .ph { flex: 1; min-width: 0; }
  .side-search kbd {
    flex: none;
    padding: 0.05rem 0.4rem;
    border: 1px solid var(--line);
    border-radius: 6px;
    background: var(--surface);
    font-family: inherit;
    font-size: 0.7rem;
    font-weight: 600;
    color: var(--faint);
  }
  .side-search.railed { justify-content: center; width: 2.6rem; height: 2.6rem; padding: 0; margin-inline: auto; }

  /* The focus view's explanation. Portalled: styled by its class. */
  :global([data-scope='tooltip'][data-part='content'].focus-tip) { display: grid; gap: 0.3rem; width: 17rem; max-width: 80vw; white-space: normal; line-height: 1.4; text-align: left; }
  :global(.focus-tip .faint) { color: var(--faint); font-size: 0.8em; }

  /* "New project" from "All teams": one row per team, the size of a tile. */
  .team-choices { display: grid; gap: 0.4rem; }
  .team-choice {
    display: flex;
    align-items: center;
    gap: 0.7rem;
    width: 100%;
    padding: 0.55rem 0.7rem;
    border: 1px solid var(--line);
    border-radius: 10px;
    background: transparent;
    font-weight: 600;
    text-align: left;
    cursor: var(--cur-pointer, pointer);
  }
  .team-choice:hover, .team-choice:focus-visible { background: var(--hover); border-color: color-mix(in oklab, var(--accent) 40%, var(--line)); outline: none; }
  :global(.team-menu .tag) { margin-left: auto; padding: 0 0.4rem; border-radius: 999px; background: var(--hover); color: var(--muted); font-size: 0.68rem; font-weight: 700; }
  :global(.team-menu .check) { margin-left: auto; color: var(--accent); }
  :global(.team-menu .tag + .check) { margin-left: 0.3rem; }
  .shared-label { margin: 0.6rem 0 0.1rem; padding-inline: 0.5rem; color: var(--muted); font-size: 0.72rem; font-weight: 700; text-transform: uppercase; letter-spacing: 0.04em; }
</style>
