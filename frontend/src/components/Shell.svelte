<script lang="ts">
  import Icon from './Icon.svelte';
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
  import CheckIcon from '@lucide/svelte/icons/check';
  import BrandOrb from './BrandOrb.svelte';
  import { rail } from '../lib/filters.svelte';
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
  };

  /** A team, for the picker and for "Move to…". */
  export type ShellTeam = { id: string; name: string; personal: boolean };

  /** Something in the column that is NOT a workspace: a screen the whole app
   *  has, reached the same way you reach a project. */
  export type ShellPin = {
    id: string;
    name: string;
    face: string;
    href?: string;
    /** above the list instead of at the foot. "All" is the WHOLE board and the
     *  projects below are its parts, so it reads as the first of them and not
     *  as a separate place. */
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
    onrename,
    ondelete,
    /** create one and say which it is, so it can be named straight away */
    oncreate,
    teamList = [],
    team = '',
    allTeams = false,
    viewingAll = false,
    createIn = [],
    onteam,
    onmove,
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
    onrename?: (id: string, name: string) => void;
    ondelete?: (id: string) => void;
    /** `team` arrives when chosen in "New project in…" (see `createIn`) */
    oncreate?: (team?: string) => Promise<string | void> | string | void;
    /** the viewer's teams; with more than one the picker appears */
    teamList?: ShellTeam[];
    /** the team being worked in */
    team?: string;
    /** offer "All teams" in the picker (global lead only) */
    allTeams?: boolean;
    /** "All teams" is being viewed */
    viewingAll?: boolean;
    /** with something here, creating asks for a team: "New project in …", one
     *  per team. It is for "All teams", which is a view and not a destination. */
    createIn?: ShellTeam[];
    /** a team's id, or `ALL_TEAMS` */
    onteam?: (id: string) => void;
    /** move a project to another team (offered only to a global lead) */
    onmove?: (id: string, team: string) => void;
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

  /** On a phone the wide column and the content do not fit together, so the
   *  column collapses by itself.
   *
   *  And it is NOT saved: the preference belongs to whoever set it, and
   *  overwriting it because somebody opened the app on a phone would leave
   *  their desktop collapsed tomorrow without asking. Back on a wide screen,
   *  what they chose comes back. */
  const shutByWidth = $derived(narrow.on || railed);
  let editing = $state<string | null>(null);
  let draft = $state('');

  // Both scrolling boxes fade at the edge that still has content behind it.
  const listFade = edgeFade();
  const paneFade = edgeFade();

  function startRename(id: string, name: string) {
    editing = id;
    draft = name;
  }
  function commitRename() {
    // An empty name is not a rename, it is a deletion nobody asked for.
    if (editing && draft.trim()) onrename?.(editing, draft.trim());
    editing = null;
  }
  async function create(team?: string) {
    const id = await oncreate?.(team);
    if (typeof id === 'string' && id) startRename(id, '');
  }
</script>

<!-- A pinned row: same height, same highlight and same anatomy as a project's,
     above the list or at the foot depending on what it answers. -->
{#snippet pinRow(p: ShellPin)}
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

<div class="shell">
  <!-- The workspaces live here. A workspace is the boundary for a body of work
       and the thing you switch between all day, so it gets the persistent
       column; the views get the floating buttons at the bottom right. -->
  <Navigation layout={shutByWidth ? 'rail' : 'sidebar'} class="shell-nav">
    <Navigation.Content>
      <Navigation.Header>
        <!-- The mark reads alone, which is exactly what the rail needs; the
             wordmark is what gets dropped when the column narrows, not the
             logo. -->
        <div class="brand" class:railed={shutByWidth}>
          <Navigation.Trigger onclick={toggleRail} title={shutByWidth ? t('expand') : t('collapse')}>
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

      <!-- The team is the CONTEXT: its projects, its planner, its inbox, its
           channel. With more than one it is chosen here, and the choice is
           also the default team of the server and of the AI. -->
      {#if teamList.length > 1}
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

      <!-- The label sits OUTSIDE the scrolling list: a heading that scrolls
           away is a heading that stops labelling anything. -->
      {#if !shutByWidth}<Navigation.Label>{label}</Navigation.Label>{/if}

      <Navigation.Group class="projects" style={listFade.style} {@attach listFade.attach}>
        <Navigation.Menu>
          <!-- The top ones, before any project. "All" is the whole board and
               what is below are its parts: reading it as the first of the list
               says that relation; at the foot it said it was something else. -->
          {#each head as p (p.id)}
            {@render pinRow(p)}
          {/each}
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
                        <span {...attributes} class="project-buoyancy" title=""><Icon of={bandFace(p.life ?? 'dormant')} size="26px" tint /></span>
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
                {#if !shutByWidth && (onrename || ondelete)}
                  <Menu onSelect={(e: { value: string }) => {
                    if (e.value === 'rename') startRename(p.id, p.name);
                    if (e.value === 'delete') ondelete?.(p.id);
                    if (e.value.startsWith('move:')) onmove?.(p.id, e.value.slice(5));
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
                          {#if onmove && !p.shared}
                            {#each teamList.filter((tm) => tm.id !== p.team) as tm (tm.id)}
                              <Menu.Item value={`move:${tm.id}`}><Menu.ItemText>{t('Move to {team}', { team: `${tm.personal ? '🔒 ' : ''}${tm.name}` })}</Menu.ItemText></Menu.Item>
                            {/each}
                          {/if}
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

      <!-- Pinned to the bottom in both layouts. Creating a project, the places
           that are not a project (planner, inventory) and signing out go
           together in ONE menu: four loose rows stole from the project list
           the height that is its own, and none of them is clicked every day. -->
      {#if oncreate || foot.length || onsignout}
        <Navigation.Footer class="new-foot">
          <Navigation.Menu>
            <Menu
              positioning={{ placement: shutByWidth ? 'right-end' : 'top-start' }}
              onSelect={(e: { value: string }) => {
                if (e.value === 'create') create();
                else if (e.value.startsWith('create:')) create(e.value.slice('create:'.length));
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
                    {#if oncreate && createIn.length}
                      <!-- With no team in view, creating asks for one: a
                           project is born in a team and not in "All". -->
                      {#each createIn as tm (tm.id)}
                        <Menu.Item value={`create:${tm.id}`}>
                          <PlusIcon class="size-4" />
                          <Menu.ItemText>{t('{label} in {team}', { label: newLabel, team: tm.name })}</Menu.ItemText>
                        </Menu.Item>
                      {/each}
                    {:else if oncreate}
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

  <div class="col">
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
  /* The LIST scrolls, not the column. With the overflow on the root, a long
     list pushed the footer past the bottom edge and the button went with it —
     the point of pinning it was that it never moves. */
  .shell :global(.shell-nav .projects) {
    flex: 1 1 auto;
    min-height: 0;
    overflow-y: auto;
    /* The scrolling box spans the whole column, so its bar rides the sidebar's
       own edge instead of floating in the middle of the padding. The padding
       comes back inside, which leaves the rows exactly where they were. */
    /* `width: auto` matters: Skeleton sets `width: 100%` on the group, and a
       fixed width plus negative margins SHIFTS the box instead of widening it —
       the bar ended up further from the edge, not nearer. */
    width: auto;
    margin-inline: -1rem;
    /* More on the right than the left: the scrollbar lives there. */
    padding-inline: 1rem 1.5rem;
    scrollbar-width: thin;
    scrollbar-color: color-mix(in oklab, var(--muted) 35%, transparent) transparent;
  }
  /* Collapsed, the thumb is a second vertical line in a column 100px wide, next
     to the one that already separates the rail from the board. It still
     scrolls; it just stops drawing. */
  .shell :global(.shell-nav[data-layout='rail'] .projects) { scrollbar-width: none; }
  .shell :global(.shell-nav[data-layout='rail'] .projects::-webkit-scrollbar) { display: none; }

  .project-buoyancy { display: inline-grid; place-items: center; flex: none; width: 28px; height: 28px; }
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
  :global(.team-menu .tag) { margin-left: auto; padding: 0 0.4rem; border-radius: 999px; background: var(--hover); color: var(--muted); font-size: 0.68rem; font-weight: 700; }
  :global(.team-menu .check) { margin-left: auto; color: var(--accent); }
  :global(.team-menu .tag + .check) { margin-left: 0.3rem; }
  .shared-label { margin: 0.6rem 0 0.1rem; padding-inline: 0.5rem; color: var(--muted); font-size: 0.72rem; font-weight: 700; text-transform: uppercase; letter-spacing: 0.04em; }
</style>
