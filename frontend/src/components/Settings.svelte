<script lang="ts">
  import ChevronLeftIcon from '@lucide/svelte/icons/chevron-left';
  // Settings: its own bar and its own way back, and a column with the
  // categories —Skeleton's `Navigation`, like the thread's or the sequence
  // toolbox's—, which shrinks to a rail just like the projects one.
  //
  // The category goes in the ADDRESS (`/ajustes/tokens`): "look at your tokens"
  // is sent as a link, and reloading does not take you back to the first one.
  // Available rows link to their addresses; upcoming ones only show a tooltip.
  import { Menu, Navigation, Portal, Tooltip } from '@skeletonlabs/skeleton-svelte';
  import InfoIcon from '@lucide/svelte/icons/info';
  import ChevronsUpDownIcon from '@lucide/svelte/icons/chevrons-up-down';
  import CheckIcon from '@lucide/svelte/icons/check';
  import PanelLeftIcon from '@lucide/svelte/icons/panel-left';
  import { avatarUrl, type Features, type Person } from '../lib/api';
  import { settingsUrl } from '../lib/routes';
  import { rail } from '../lib/filters.svelte';
  import { narrow } from '../lib/viewport.svelte';
  import Icon from './Icon.svelte';
  import { edgeFade } from '../lib/fade.svelte';
  import SettingsFeatures from './SettingsFeatures.svelte';
  import SettingsChannels from './SettingsChannels.svelte';
  import SettingsBuoyancy from './SettingsBuoyancy.svelte';
  import SettingsPeople from './SettingsPeople.svelte';
  import SettingsMe from './SettingsMe.svelte';
  import SettingsIntegrations from './SettingsIntegrations.svelte';
  import SettingsTokens from './SettingsTokens.svelte';
  import SettingsDevices from './SettingsDevices.svelte';
  import SettingsTeams from './SettingsTeams.svelte';
  import SettingsFury from './SettingsFury.svelte';
  import SettingsAI from './SettingsAI.svelte';
  import SettingsWatcher from './SettingsWatcher.svelte';
  import SettingsDumper from './SettingsDumper.svelte';
  import WatcherAvatar from './WatcherAvatar.svelte';
  import DumperAvatar from './DumperAvatar.svelte';
  import { teams } from '../lib/teams.svelte';
  import { t } from '../lib/i18n';

  let {
    me,
    tab = '',
    onback,
    ontab,
    onme,
    features,
    onfeatures,
  }: {
    me: Person;
    /** the one in the address; empty picks the first that applies */
    tab?: string;
    onback?: () => void;
    ontab?: (tab: string) => void;
    /** my own data changed: the rest of the app reads the person from above */
    onme?: (p: Person) => void;
    features: Features;
    onfeatures?: (f: Features) => void;
  } = $props();

  const isLead = $derived(me.role === 'lead');
  /** Whoever leads a team connects its channel, even without being a global lead. */
  const leadsATeam = $derived(teams.list.some((tm) => tm.role === 'lead'));

  // Grouped by what they are about: you, people, the instance and what it
  // connects to. Buoyancy, Users, Features, AI and Integrations only exist for
  // the global lead: they are its decisions, and a tab a member can only look
  // at without touching is noise on their screen. A group left empty is not
  // drawn.
  type Tab = { id: string; label: string; face: string; upcoming?: boolean };
  const groups = $derived(
    [
      {
        id: 'personal',
        label: t('Personal'),
        tabs: [
          { id: 'me', label: t('My user'), face: '' },
          // The address is still `tokens` (linked from "Connect your AI");
          // what reads is what it connects: your agent.
          { id: 'tokens', label: t('Agent'), face: '🤖' },
          { id: 'devices', label: t('Devices'), face: '📟', upcoming: true },
        ],
      },
      {
        id: 'people',
        label: t('People'),
        tabs: [
          { id: 'teams', label: t('Teams'), face: '👥' },
          ...(isLead ? [{ id: 'people', label: t('Users'), face: '🚪' }] : []),
        ],
      },
      {
        id: 'instance',
        label: t('Instance'),
        tabs: [
          ...(isLead
            ? [
                { id: 'buoyancy', label: t('Buoyancy'), face: '🫧' },
                { id: 'features', label: t('Features'), face: '🛠' },
              ]
            : []),
          // Everyone reads it: it is why something is furious. The global lead edits it.
          { id: 'fury', label: t('Fury'), face: '😡', upcoming: true },
          // The instance's AI, the one Grill Me uses: one key for everyone.
          ...(isLead ? [{ id: 'ai', label: t('AI'), face: '🧠' }] : []),
          // The AI that wraps up each stretch of work: the global lead's.
          ...(isLead ? [{ id: 'watcher', label: t('Watcher'), face: 'watcher-working', upcoming: true }] : []),
          ...(isLead ? [{ id: 'dumper', label: t('Dumper'), face: 'dumper-working', upcoming: true }] : []),
        ],
      },
      {
        id: 'connections',
        label: t('Connections'),
        tabs: [
          ...(isLead ? [{ id: 'integrations', label: t('Integrations'), face: '🔗' }] : []),
          // Whoever leads a team connects its channel.
          ...(isLead || leadsATeam ? [{ id: 'channels', label: t('Channels'), face: '💬' }] : []),
        ],
      },
    ].filter((g) => g.tabs.length) as { id: string; label: string; tabs: Tab[] }[],
  );
  const tabs = $derived(groups.flatMap((g) => g.tabs));

  // Shrunk or open, like the projects column (the same preference). On a
  // phone there is no column at all: a picker above the section instead.
  let railed = $state(rail.get());
  const shut = $derived(railed);
  const layout = $derived(shut ? 'rail' : 'sidebar');
  // The list fades at the edge that still has rows behind it, like the projects one.
  const listFade = edgeFade();

  // A tab that is not yours —a link to `/ajustes/flotabilidad` pasted to a
  // member— falls to the first one that is.
  const current = $derived(
    tabs.some((tb) => tb.id === tab) ? tab : 'me',
  );
</script>

{#snippet categoryLabel(tb: Tab)}
  {#if tb.face}
    <Icon of={tb.face} size="22px" tint />
  {:else}
    <span class="me" aria-hidden="true">
      {#if me.avatar}<img src={avatarUrl(me, '64x64')} alt="" />{:else}{(me.display_name || me.email || '?')[0].toUpperCase()}{/if}
    </span>
  {/if}
  <span data-scope="navigation" data-part="trigger-text" data-layout={layout}>{tb.label}</span>
{/snippet}

<div class="screen" aria-label={t('settings')}>
  <div class="topbar page-top">
    <button class="back" onclick={onback} aria-label={t('back to the board')}>
      <span class="back-text"><span aria-hidden="true">←</span> {t('board')}</span><ChevronLeftIcon class="back-chev" aria-hidden="true" />
    </button>
    <h2 class="ttl">{t('Settings')}</h2>
  </div>

  <div class="body">
    {#if !narrow.on}
    <Navigation {layout} class="set-nav">
      <Navigation.Content>
        <Navigation.Header>
          <Navigation.Trigger onclick={() => { railed = !railed; rail.set(railed); }} title={shut ? t('expand') : t('collapse')}>
            <PanelLeftIcon class={shut ? 'size-5' : 'size-4'} />
            {#if !shut}<span class="side-title">{t('Categories')}</span>{/if}
          </Navigation.Trigger>
        </Navigation.Header>
        <Navigation.Group class="cats" style={listFade.style} {@attach listFade.attach}>
          <Navigation.Menu>
            {#each groups as g, gi (g.id)}
              <!-- The group's name in the wide column; in the rail, a rule. -->
              {#if !shut}
                <p class="group-label">{g.label}</p>
              {:else if gi > 0}
                <hr class="group-rule" />
              {/if}
            {#each g.tabs as tb (tb.id)}
              <div class="row" class:on={current === tb.id}>
                {#if tb.upcoming}
                  <Tooltip positioning={{ placement: 'right' }}>
                    <Tooltip.Trigger>
                      {#snippet element(attributes: Record<string, unknown>)}
                        <!-- No action. Keep it focusable so keyboard users get the tooltip. -->
                        <button {...attributes} class="cat" type="button" aria-label={tb.label} aria-disabled="true"
                          data-scope="navigation" data-part="trigger" data-layout={layout}>
                          {@render categoryLabel(tb)}
                        </button>
                      {/snippet}
                    </Tooltip.Trigger>
                    <Portal>
                      <Tooltip.Positioner>
                        <Tooltip.Content>{t('Coming soon')}</Tooltip.Content>
                      </Tooltip.Positioner>
                    </Portal>
                  </Tooltip>
                {:else}
                  <a class="cat" data-scope="navigation" data-part="trigger" data-layout={layout}
                    href={settingsUrl(tb.id)} title={tb.label} aria-current={current === tb.id ? 'page' : undefined}
                    onclick={(e) => {
                      if (e.metaKey || e.ctrlKey || e.shiftKey || e.button !== 0 || !ontab) return;
                      e.preventDefault();
                      ontab(tb.id);
                    }}>
                    {@render categoryLabel(tb)}
                  </a>
                {/if}
              </div>
            {/each}
            {/each}
          </Navigation.Menu>
        </Navigation.Group>
      </Navigation.Content>
    </Navigation>
    {/if}

    <main class="pane">
      <div class="column">
        {#if narrow.on}
          {@const here = groups.flatMap((g) => g.tabs).find((tb) => tb.id === current)}
          <!-- The app's own menu, not a native <select>: the system draws that
               list and the theme does not reach it. Grouped as the column is. -->
          <Menu positioning={{ placement: 'bottom-start', sameWidth: true }}
            onSelect={(e: { value: string }) => { if (ontab) ontab(e.value); else location.assign(settingsUrl(e.value)); }}>
            <Menu.Trigger>
              {#snippet element(attributes: Record<string, unknown>)}
                <button {...attributes} type="button" class="cat-pick" aria-label={`${t('Categories')}: ${here?.label ?? ''}`}>
                  {#if here}{@render categoryLabel(here)}{/if}
                  <ChevronsUpDownIcon class="size-4 chev" />
                </button>
              {/snippet}
            </Menu.Trigger>
            <Portal>
              <Menu.Positioner>
                <Menu.Content class="team-pick-menu cat-menu">
                  {#each groups as g (g.id)}
                    <Menu.ItemGroup>
                      <Menu.ItemGroupLabel>{g.label}</Menu.ItemGroupLabel>
                      {#each g.tabs as tb (tb.id)}
                        <Menu.Item value={tb.id} disabled={tb.upcoming}>
                          {@render categoryLabel(tb)}
                          {#if tb.upcoming}<span class="tag">{t('Coming soon')}</span>{/if}
                          {#if tb.id === current}<CheckIcon class="size-4 check" aria-label={t('current')} />{/if}
                        </Menu.Item>
                      {/each}
                    </Menu.ItemGroup>
                  {/each}
                </Menu.Content>
              </Menu.Positioner>
            </Portal>
          </Menu>
        {/if}
        <!-- The section's title, like any screen's: in display. -->
        <header class="sec-head">
          <h1 class="display sec-title">{tabs.find((tb) => tb.id === current)?.label}</h1>
          <!-- The AI itself, as it is right now, next to its own page's name. -->
          {#if current === 'watcher'}<WatcherAvatar teams={teams.sharedTeams.map((tm) => tm.id)} size={44} />
          {:else if current === 'dumper'}<DumperAvatar teams={teams.sharedTeams.map((tm) => tm.id)} size={44} />{/if}
          {#if current === 'teams'}
            <!-- What a team is, one click away: whoever already read it does not
                 carry it above the list every time they come in. -->
            <Tooltip positioning={{ placement: 'bottom-start' }} openDelay={80} closeDelay={80} interactive>
              <Tooltip.Trigger class="info" aria-label={t('What a team is')}>
                <InfoIcon class="size-4" />
              </Tooltip.Trigger>
              <Portal>
                <Tooltip.Positioner>
                  <Tooltip.Content class="team-help">
                    <p>
                      {t('A team is a')} <b>{t('context')}</b>{t(': its projects, objectives, sequence, calendar, Dump and WhatsApp channel are its own and do not mix with another one\'s. The team you work in is picked at the top of the projects column, and it is also where what your AI creates without naming a team goes.')}
                    </p>
                    <p>{t('A global lead is lead of every team that is not personal.')}</p>
                    <p>
                      {t('A')} <b>{t('personal team')}</b> {t('is your private context: only you see it, not even another global lead. To work with someone there, invite them to a')} <b>{t('project')}</b> {t('of the team: they will see that project and nothing else.')}
                    </p>
                  </Tooltip.Content>
                </Tooltip.Positioner>
              </Portal>
            </Tooltip>
          {/if}
        </header>
        {#if current === 'buoyancy'}<SettingsBuoyancy canEdit />
        {:else if current === 'people'}<SettingsPeople {me} />
        {:else if current === 'features'}<SettingsFeatures {features} {onfeatures} />
        {:else if current === 'integrations'}<SettingsIntegrations />
        {:else if current === 'ai'}<SettingsAI />
        {:else if current === 'teams'}<SettingsTeams {me} {features} />
        {:else if current === 'fury'}<SettingsFury {me} />
        {:else if current === 'watcher'}<SettingsWatcher {features} />
        {:else if current === 'dumper'}<SettingsDumper {features} />
        {:else if current === 'channels'}<SettingsChannels />
        {:else if current === 'me'}<SettingsMe {me} {onme} />
        {:else if current === 'devices'}<SettingsDevices />
        {:else}<SettingsTokens {me} />{/if}
      </div>
    </main>
  </div>
</div>

<style>
  .screen {
    --topbar-h: calc(46px + var(--safe-t));
    position: relative;
    display: flex;
    flex-direction: column;
    height: 100dvh;
    overflow: hidden;
  }
  /* The bar floats over the content, which scrolls beneath it: that is what
     its blur is for. Both columns start below it (their `padding-top`). */
  .topbar {
    position: absolute;
    inset: 0 0 auto 0;
    z-index: 20;
    display: flex;
    align-items: center;
    gap: 0.75rem;
    height: var(--topbar-h);
    padding: 0 0.9rem;
    border-bottom: 1px solid var(--line);
    background: var(--header-bg);
    -webkit-backdrop-filter: var(--header-blur);
    backdrop-filter: var(--header-blur);
  }
  .back {
    display: flex;
    align-items: center;
    gap: 0.35rem;
    padding: 0.25rem 0.7rem;
    border: 1px solid var(--line);
    border-radius: 999px;
    background: var(--surface);
    color: var(--muted);
    font-size: 0.9rem;
  }
  .back:hover { color: var(--text); background: var(--hover); }
  .ttl { margin: 0; font-size: 1.05rem; font-weight: 700; }

  .body { flex: 1; min-height: 0; display: flex; align-items: stretch; }
  .body :global(.set-nav) { padding-top: calc(var(--topbar-h) + 1rem); }

  /* The column: no background, a line on the right, full height (the same
     rules as the thread's). `class="set-nav"` goes to a component, so it is
     anchored on `.body`, which is ours. */
  .body :global(.set-nav) { flex: none; height: 100%; display: flex; flex-direction: column; overflow: hidden; border-right: 1px solid var(--line); background: transparent; }
  .body :global(.set-nav [data-part='content'][data-layout='sidebar']) { flex: 1 1 auto; min-height: 0; display: flex; flex-direction: column; align-items: stretch; gap: 0.75rem; }
  .body :global(.set-nav [data-part='group']) { align-items: stretch; min-width: 0; }
  /* The LIST scrolls, not the column: the same rules as the projects one
     (Shell.svelte). In rail the group is `display: contents` and has no box to
     scroll, so it gets one. The scrollbar sits on the column's edge. */
  .body :global(.set-nav[data-layout='rail'] .cats) { display: flex; flex-direction: column; gap: 1rem; }
  .body :global(.set-nav .cats) {
    flex: 1 1 auto; min-height: 0; overflow-y: auto;
    width: auto; margin-inline: -1rem; padding-inline: 1rem 1.5rem;
    scrollbar-width: thin;
    scrollbar-color: color-mix(in oklab, var(--muted) 35%, transparent) transparent;
  }
  .body :global(.set-nav[data-layout='rail'] .cats) { scrollbar-width: none; }
  .body :global(.set-nav[data-layout='rail'] .cats::-webkit-scrollbar) { display: none; }
  .side-title { font-size: 0.76rem; font-weight: 800; letter-spacing: 0.09em; text-transform: uppercase; color: var(--faint); }
  .row { display: flex; width: 100%; }
  .group-label { margin: 0.9rem 0 0.2rem; padding-inline: 0.5rem; font-size: 0.8rem; font-weight: 800; letter-spacing: 0.08em; text-transform: uppercase; color: var(--faint); }
  .group-label:first-child { margin-top: 0.2rem; }
  .group-rule { width: 60%; margin: 0 auto; border: none; border-top: 1px solid var(--line); }
  .cat, .cat:visited { text-decoration: none; color: inherit; }
  /* The picked one gets background and border, like the picked project in the column. */
  .row.on .cat { background: var(--hover); box-shadow: inset 0 0 0 1px var(--line); font-weight: 600; }
  .cat[aria-disabled='true'] { opacity: 0.5; cursor: not-allowed; }
  .cat[aria-disabled='true']:hover { background: transparent; }
  .me { flex: none; display: grid; place-content: center; width: 22px; height: 22px; overflow: hidden; border-radius: 999px; background: var(--hover); color: var(--muted); font-size: 0.76rem; font-weight: 700; }
  .me img { width: 100%; height: 100%; object-fit: cover; }

  /* The content scrolls on its own, in a readable centred column: they are
     forms, and one across a monitor's full width reads side to side. */
  /* `position: relative`: the pane is the containing block of what it holds.
     Without it, a `position: absolute` child (each FilterPick's `label.sr-only`)
     was positioned against <body>, escaped the pane's clipping and lengthened
     the document: two scrollbars, the pane's and the page's, as soon as the
     Users list went past the fold. */
  .pane { position: relative; flex: 1; min-width: 0; overflow-y: auto; padding-top: var(--topbar-h); }
  /* Body text and everything smaller reads a step up in settings: they are
     forms with explanations, read closely. Titles keep their sizes. */
  .pane :global(.text-xs) { font-size: 0.8rem; }
  .pane :global(.text-sm) { font-size: 0.94rem; }
  .sec-head { display: flex; align-items: center; gap: 0.5rem; margin-bottom: 1rem; }
  .sec-title { margin: 0; font-size: 2.4rem; line-height: 1.1; }
  .sec-head :global(.info) { display: grid; place-content: center; width: 26px; height: 26px; border-radius: 999px; color: var(--muted); }
  .sec-head :global(.info:hover), .sec-head :global(.info[data-state='open']) { background: var(--hover); color: var(--text); }
  /* The theme tooltip is one line; this one is a paragraph. */
  :global([data-scope='tooltip'][data-part='content'].team-help) { display: grid; gap: 0.5rem; width: max-content; max-width: min(26rem, calc(100vw - 2rem)); white-space: normal; padding: 0.65rem 0.8rem; font-size: 0.88rem; font-weight: 500; line-height: 1.45; }
  :global(.team-help p) { margin: 0; }
  .column { width: 100%; max-width: 860px; margin: 0 auto; padding: 1.25rem 1rem 4rem; }
  /* A phone's categories: one picker at the top of the section, the app's
     menu (TeamPick's look) with the column's groups and faces. */
  .cat-pick {
    display: flex; align-items: center; gap: 0.6rem; width: 100%; min-height: 2.9rem; margin-bottom: 1rem; padding: 0.45rem 0.85rem;
    border: 1px solid var(--line); border-radius: 999px;
    background: var(--surface-solid); color: var(--text); font-size: 0.98rem; font-weight: 700; text-align: left;
  }
  .cat-pick :global(.chev) { flex: none; margin-left: auto; color: var(--muted); }
  .cat-pick :global([data-part='trigger-text']) { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  :global(.cat-menu) { max-height: min(28rem, calc(100dvh - 9rem)); overflow-y: auto; }
  :global(.cat-menu [data-part='item-group-label']) { padding: 0.5rem 0.6rem 0.2rem; color: var(--faint); font-size: 0.72rem; font-weight: 700; letter-spacing: 0.06em; text-transform: uppercase; }
  :global(.cat-menu [data-part='item'][data-disabled]) { opacity: 0.5; }

  /* What the four sections share, once here. */
  .body :global(.set-section) { display: flex; flex-direction: column; gap: 1.25rem; }
  .body :global(.set-lead) { margin: 0; color: var(--muted); font-size: 0.96rem; line-height: 1.5; }
  /* Sections sit FLAT on the background, without a box: a thin line separates
     them. A box per block was noise on a screen that only has blocks. */
  .body :global(.set-card) { padding: 0; border: 0; border-radius: 0; background: none; }
  .body :global(.set-card + .set-card),
  .body :global(.set-err + .set-card) { padding-top: 1.25rem; border-top: 1px solid var(--line); }
  .body :global(.set-card h3) { margin: 0 0 0.7rem; font-size: 1.2rem; font-weight: 700; }
  .body :global(.set-row) { display: flex; flex-wrap: wrap; align-items: center; gap: 0.6rem; }
  /* A title inside a row centres with what is beside it (the logo, a badge):
     without a section title's bottom margin. */
  .body :global(.set-row > h3) { margin: 0; line-height: 1.2; }
  .body :global(.set-err) {
    margin: 0;
    padding: 0.45rem 0.7rem;
    border-radius: 8px;
    background: color-mix(in oklab, var(--color-error-500) 12%, transparent);
    color: var(--text);
    font-size: 0.9rem;
  }
  .body :global(.set-ok) { color: var(--muted); font-size: 0.9rem; }
</style>
