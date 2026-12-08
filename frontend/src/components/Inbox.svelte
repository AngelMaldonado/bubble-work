<script lang="ts">
  /**
   * The Inbox, in a masonry. In a team with the betting table: the bets you
   * own, as playing cards (a lead also sees their team's). In a team without
   * it: the threads assigned to you that you have not opened yet; opening one
   * takes it out. In "All teams" a card says its team.
   * Each card is a bubble the betting table created from a pitch: the cycle
   * under way, the next one, and older ones still open (over their appetite).
   *
   * Each card shows what was bet, as chips. Clicking one reads the whole
   * pitch. The bets sort by cycle, newest, size, name or project (remembered
   * in this browser). Nothing here is stored: it is a view.
   */
  import Icon from './Icon.svelte';
  import PitchDialog from './PitchDialog.svelte';
  import ReportBanner from './ReportBanner.svelte';
  import { api, type BetCard, type Pitch, type TaskCard } from '../lib/api';
  import { t } from '../lib/i18n';
  import { live } from '../lib/live.svelte';
  import { suitOf } from '../lib/suits';
  import { resource } from '../lib/resource.svelte';
  import { teams } from '../lib/teams.svelte';
  import { initials } from '../lib/people';
  import { chipStack, pitchGist } from '../lib/betting';
  import Chips from './Chips.svelte';
  import Confirm, { type Doom } from './Confirm.svelte';
  import { Menu, Portal } from '@skeletonlabs/skeleton-svelte';
  import MoreHorizontalIcon from '@lucide/svelte/icons/more-horizontal';
  import { chatSeed, planPitch } from '../lib/chatSeed.svelte';
  import { BET_SORTS, isBetSort, sortBets, type BetSort } from '../lib/inbox';
  import InfoTip from './InfoTip.svelte';
  import MenuPick from './MenuPick.svelte';
  import { narrow } from '../lib/viewport.svelte';

  let { onopenthread }: {
    /** a task card: opening it is seeing it */
    onopenthread: (slug: string, seq: number) => void;
  } = $props();

  let open = $state<BetCard | null>(null);

  const inbox = resource(() => api.inbox(), { watch: ['bubbles', 'pitches', 'threads'] });
  const bets = $derived<BetCard[]>(inbox.data?.bets ?? []);
  const tasks = $derived<TaskCard[]>(inbox.data?.tasks ?? []);
  const loaded = $derived(inbox.loaded);
  const error = $derived(inbox.error);

  // One team at a time, unless "All teams" is being viewed.
  const here = (team: string) => (teams.viewing ? teams.inView(team) : !teams.current || team === teams.current);
  const shown = $derived(bets.filter((b) => here(b.team)));
  // The order is a habit of this browser, not a setting.
  const SORT = 'bubble.inbox.sort';
  let sort = $state<BetSort>((() => {
    try { const v = localStorage.getItem(SORT); return isBetSort(v) ? v : 'cycle'; } catch { return 'cycle'; }
  })());
  function sortBy(by: BetSort) {
    sort = by;
    try { localStorage.setItem(SORT, by); } catch { /* no storage: this visit only */ }
  }
  const sortLabel: Record<BetSort, string> = {
    cycle: t('Cycle'), newest: t('Newest'), size: t('Size'), name: t('Name'), project: t('Project'),
  };
  const sorted = $derived(sortBets(shown, sort));
  const mine = $derived(sorted.filter((b) => b.mine));
  const theirs = $derived(sorted.filter((b) => !b.mine));
  const shownTasks = $derived(tasks.filter((x) => here(x.team)));
  const due = (d?: string) => (d ? new Date(d.slice(0, 10) + 'T12:00:00').toLocaleDateString(undefined, { day: 'numeric', month: 'short' }) : '');

  // Reading a card opens its pitch; a lead of its team may also open it to edit.
  let editing = $state(false);
  // A handoff link opens the matching card, even when another team is selected.
  let openedLink = false;
  $effect(() => {
    if (openedLink || !loaded) return;
    openedLink = true;
    const id = new URLSearchParams(location.search).get('bet');
    const card = bets.find((b) => b.bubble === id);
    if (card) void read(card);
  });
  async function read(b: BetCard, edit = false) {
    const pitch = await api.pitch(b.pitch.id).catch(() => b.pitch);
    editing = edit;
    open = { ...b, pitch };
  }
  let ask = $state<Doom>(null);
  let failed = $state('');
  async function attempt(go: () => Promise<unknown>) {
    failed = '';
    try {
      await go();
      await inbox.reload();
    } catch (e) {
      failed = (e as Error).message;
    }
  }
  /** The card's menu. Removing takes the bet back (its pitch goes back to the
   *  table, its bubble goes); deleting does that and discards the pitch. Both
   *  only while its bubble has no threads: the server says so otherwise. */
  function act(b: BetCard, what: string) {
    if (what === 'plan') planPitch({ id: b.pitch.id, title: b.pitch.title || b.name });
    else if (what === 'edit') void read(b, true);
    else if (what === 'remove')
      ask = {
        title: t('Take back the bet on "{name}"?', { name: b.name }),
        body: t('Its pitch goes back to the betting table, ready, and the bubble the bet made goes, with the Dump notes it carried back in the Dump.'),
        verb: t('Take it back'),
        go: () => attempt(() => api.unbet(b.pitch.id)),
      };
    else if (what === 'delete')
      ask = {
        title: t('Delete the pitch "{name}"?', { name: b.name }),
        body: t('The bet is taken back (its bubble goes) and the pitch is deleted. Its Dump notes stay in the Dump.'),
        go: () => attempt(async () => {
          await api.unbet(b.pitch.id);
          await api.deletePitch(b.pitch.id);
        }),
      };
  }

  /** The pitch's problem, a few lines: what the card says at a glance. */
  const gist = (p: Pitch) => pitchGist(p.body);
  const weeks = (b: BetCard) => (b.pitch.appetite === 'small' ? '2w' : t('cycle'));
  const when = (b: BetCard) =>
    b.over_appetite ? t('over appetite') : b.when === 'current' ? t('cycle {n} · now', { n: b.cycle.number }) : b.when === 'next' ? t('cycle {n} · next', { n: b.cycle.number }) : t('cycle {n}', { n: b.cycle.number });
  // The suit is what its Dump notes mostly are (lib/suits).
  const suit = (b: BetCard) => suitOf(b.pitch);
</script>

<div class="inbox">
  <ReportBanner />
  {#snippet about()}{t('What is yours and new: the bets you own, and what was assigned to you that you have not opened yet.')}{/snippet}
  <header>
    <Icon of="cards" tint size="2.2rem" />
    {#if narrow.on}
      <!-- On a phone the title alone, its explanation behind the "i". -->
      <h2>{t('Inbox')}</h2>
      <InfoTip label={t('What the Inbox is')}><p>{@render about()}</p></InfoTip>
    {:else}
      <div>
        <h2>{t('Inbox')}</h2>
        <p class="faint">{@render about()}</p>
      </div>
    {/if}
  </header>

  {#if error}<p class="err" role="alert">{error}</p>{/if}
  {#if failed}<p class="err" role="alert">{failed}</p>{/if}

  {#snippet deck(list: BetCard[])}
    <div class="masonry">
      {#each list as b (b.bubble)}
        <div class="slot">
        <button type="button" class="card" class:over={b.over_appetite} class:closed={b.closed} class:next={b.when === 'next'}
          data-suit={suit(b)} onclick={() => read(b)}>
          <span class="corner tl"><b>{weeks(b)}</b><i>{suit(b)}</i></span>
          <span class="corner br" aria-hidden="true"><b>{weeks(b)}</b><i>{suit(b)}</i></span>
          <span class="top">
            <!-- What was bet: one blue chip for a small batch, a red stack for a cycle. -->
            <span class="stake" title={b.pitch.appetite === 'small' ? t('Small batch · up to 2 weeks') : t('Big batch · the whole cycle')}>
              <Chips chips={chipStack(b.pitch.appetite)} w="1.15rem" />
            </span>
            <span class="when" class:warn={b.over_appetite}>{when(b)}</span>
          </span>
          <span class="name">{b.name}</span>
          {#if gist(b.pitch)}<span class="gist">{gist(b.pitch)}</span>{/if}
          <span class="foot">
            <span class="owners">
              {#each b.owners as o (o.id)}<span class="av" title={o.name}>{initials(o.name)}</span>{/each}
            </span>
            <span class="where">{b.workspace_name}{#if teams.viewing} · <b>{b.team_name}</b>{/if}</span>
          </span>
        </button>
        <!-- A sibling of the card, not inside it: a button never holds another. -->
        {#if chatSeed.on || teams.leads(b.team)}
          <Menu onSelect={(e: { value: string }) => act(b, e.value)}>
            <Menu.Trigger>
              {#snippet element(attributes: Record<string, unknown>)}
                <button {...attributes} type="button" class="more" aria-label={t('Actions for {name}', { name: b.name })}><MoreHorizontalIcon size={18} /></button>
              {/snippet}
            </Menu.Trigger>
            <Portal>
              <Menu.Positioner>
                <Menu.Content>
                  {#if chatSeed.on}<Menu.Item value="plan"><Menu.ItemText>{t('Plan it in a chat')}</Menu.ItemText></Menu.Item>{/if}
                  {#if teams.leads(b.team)}
                    <Menu.Item value="edit"><Menu.ItemText>{t('Edit the pitch')}</Menu.ItemText></Menu.Item>
                    <Menu.Item value="remove"><Menu.ItemText>{t('Remove: back to the betting table')}</Menu.ItemText></Menu.Item>
                    <Menu.Item value="delete"><Menu.ItemText>{t('Delete the pitch')}</Menu.ItemText></Menu.Item>
                  {/if}
                </Menu.Content>
              </Menu.Positioner>
            </Portal>
          </Menu>
        {/if}
        </div>
      {/each}
    </div>
  {/snippet}

  {#if shownTasks.length}
    {#if shown.length}<h3>{t('Assigned to you, not opened yet')}</h3>{/if}
    <div class="masonry">
      {#each shownTasks as x (x.id)}
        <button type="button" class="task" onclick={() => onopenthread(x.workspace, x.seq)}>
          <span class="tmeta">
            {#if x.priority}<b class="prio p{x.priority.slice(1)}">{x.priority}</b>{/if}
            <span>#{x.seq}</span>
            {#if x.due}<span>· {t('due {day}', { day: due(x.due) })}</span>{/if}
          </span>
          <span class="tname">{x.name}</span>
          {#if x.bubble_name}<span class="tbub">{x.bubble_name}</span>{/if}
          <span class="where">{x.workspace_name}{#if teams.viewing} · <b>{x.team_name}</b>{/if}</span>
        </button>
      {/each}
    </div>
  {/if}

  {#if shown.length > 1 && narrow.on}
    <MenuPick items={BET_SORTS.map((k) => ({ value: k, label: sortLabel[k] }))} value={sort} prefix={t('Sort')}
      label={t('Sort bets')} onchange={(v) => isBetSort(v) && sortBy(v)} />
  {:else if shown.length > 1}
    <div class="sorts" role="radiogroup" aria-label={t('Sort bets')}>
      <span class="faint">{t('Sort')}</span>
      {#each BET_SORTS as k (k)}
        <button type="button" role="radio" aria-checked={sort === k} class:on={sort === k} onclick={() => sortBy(k)}>{sortLabel[k]}</button>
      {/each}
    </div>
  {/if}

  {#if loaded && !shown.length && !shownTasks.length}
    <div class="empty">
      <Icon of="chips" tint size="3rem" />
      <p>{t('Nothing new for you. Bets you own and threads assigned to you that you have not opened land here.')}</p>
    </div>
  {/if}
  {#if mine.length}
    {#if theirs.length}<h3>{t('Yours')}</h3>{/if}
    {@render deck(mine)}
  {/if}
  {#if theirs.length}
    <h3>{t('Your teams’ bets')}</h3>
    {@render deck(theirs)}
  {/if}
</div>

{#if open}
  <PitchDialog pitch={open.pitch} lead={editing} editBet={editing} onclose={() => (open = null)} />
{/if}

<Confirm bind:ask />

<style>
  .inbox { display: grid; gap: 1rem; padding: 1.25rem clamp(1rem, 3vw, 2rem) 3rem; max-width: 80rem; }
  header { display: flex; align-items: center; gap: 0.8rem; }
  h2 { margin: 0; font-family: var(--font-display); font-size: 1.9rem; font-weight: 400; }
  h3 { margin: 0.4rem 0 0; font-size: 1rem; color: var(--muted); }
  header p { margin: 0; }
  .faint { color: var(--muted); }
  .err { color: var(--color-error-500, #c33); }
  .empty { display: grid; justify-items: center; gap: 0.6rem; padding: 3rem 1rem; color: var(--muted); text-align: center; }
  .empty p { max-width: 28rem; margin: 0; }

  /* Masonry: columns of cards that keep their own height. */
  .masonry { columns: 15rem; column-gap: 1.1rem; }
  /* The slot holds the card and its menu: it carries the tilt and the lift,
     so both move together. */
  .slot {
    position: relative; margin: 0 0 1.1rem; break-inside: avoid;
    transform: rotate(var(--tilt, 0deg)); transition: transform 0.18s cubic-bezier(0.2, 0.8, 0.3, 1);
  }
  .slot:nth-child(3n + 1) { --tilt: -0.6deg; }
  .slot:nth-child(3n + 2) { --tilt: 0.5deg; }
  .slot:hover, .slot:focus-within { transform: translateY(-4px) rotate(0deg); }
  .more {
    position: absolute; top: 0.45rem; right: 0.45rem; display: grid; place-content: center; width: 1.8rem; height: 1.8rem;
    border: 0; border-radius: 999px; background: transparent; color: rgb(29 42 68 / 0.55); cursor: pointer;
  }
  .more:hover, .more[data-state='open'] { background: rgb(29 42 68 / 0.1); color: #1d2a44; }
  .more:focus-visible { outline: 2px solid var(--accent); outline-offset: 1px; }
  .card {
    --ink: #1d2a44;
    position: relative; display: grid; gap: 0.5rem; width: 100%; margin: 0;
    padding: 2.4rem 1.2rem 1.1rem; border: 1px solid color-mix(in oklab, var(--ink) 18%, transparent); border-radius: 16px;
    background: linear-gradient(160deg, #fffdf7, #f6f1e4); color: var(--ink); text-align: left;
    box-shadow: 0 1px 2px rgb(0 0 0 / 0.08), 0 10px 24px -14px rgb(0 0 0 / 0.45);
    transition: box-shadow 0.18s ease;
  }
  .slot:hover .card, .card:focus-visible { box-shadow: 0 2px 4px rgb(0 0 0 / 0.08), 0 18px 36px -16px rgb(0 0 0 / 0.5); outline: none; }
  .card[data-suit='♥'], .card[data-suit='♦'] { --suit: #d9485f; }
  .card[data-suit='♠'], .card[data-suit='♣'] { --suit: #1d2a44; }
  .card[data-suit='★'] { --suit: #b8862a; }
  .corner { position: absolute; display: grid; justify-items: center; line-height: 1; color: var(--suit); }
  .corner b { font-size: 0.85rem; font-weight: 800; }
  .corner i { font-style: normal; font-size: 1.05rem; }
  .tl { top: 0.6rem; left: 0.7rem; }
  .br { bottom: 0.6rem; right: 0.7rem; transform: rotate(180deg); opacity: 0.55; }
  .top { display: flex; align-items: flex-end; justify-content: flex-end; gap: 0.45rem; margin-top: -1.9rem; margin-right: 1.6rem; }
  .stake { display: inline-flex; }
  .sorts { display: flex; flex-wrap: wrap; align-items: center; gap: 0.3rem; }
  .sorts .faint { margin-right: 0.2rem; font-size: 0.82rem; font-weight: 600; }
  .sorts button { padding: 0.2rem 0.7rem; border: 1px solid var(--line); border-radius: 999px; background: var(--surface-solid); color: var(--muted); font-size: 0.8rem; font-weight: 600; }
  .sorts button:hover { color: var(--text); }
  .sorts button.on { background: var(--accent); border-color: var(--accent); color: var(--color-primary-contrast-500); }
  .when { padding: 0.1rem 0.55rem; border-radius: 999px; background: rgb(29 42 68 / 0.07); font-size: 0.72rem; font-weight: 700; }
  .when.warn { background: #d9485f; color: white; }
  .name { font-family: var(--font-display); font-size: 1.35rem; line-height: 1.15; overflow-wrap: anywhere; }
  .gist { font-size: 0.86rem; line-height: 1.45; color: rgb(29 42 68 / 0.75); }
  .foot { display: flex; align-items: center; justify-content: space-between; gap: 0.5rem; margin-top: 0.2rem; padding-right: 1.4rem; }
  .owners { display: flex; }
  .av { display: grid; place-items: center; width: 1.6rem; height: 1.6rem; margin-right: -0.35rem; border: 2px solid #fffdf7; border-radius: 999px; background: #1d2a44; color: white; font-size: 0.6rem; font-weight: 800; }
  .where { font-size: 0.74rem; color: rgb(29 42 68 / 0.65); text-align: right; }
  .card.next { background: linear-gradient(160deg, #f8fbff, #ecf2fb); }
  .card.over { border-color: #d9485f; }
  .card.closed { opacity: 0.6; }
  @media (prefers-reduced-motion: reduce) { .slot { transition: none; transform: none; } }
  /* A task: a plain card (no suit: it was assigned, not bet). Opening it is
     seeing it, and it leaves. */
  .task {
    display: grid; gap: 0.45rem; width: 100%; margin: 0 0 1.1rem; break-inside: avoid; padding: 0.9rem 1rem;
    border: 1px solid var(--line); border-left: 4px solid var(--accent); border-radius: 14px;
    background: var(--surface-solid); color: inherit; text-align: left; box-shadow: 0 8px 22px -14px rgb(0 0 0 / 0.5);
    transition: transform 0.18s cubic-bezier(0.2, 0.8, 0.3, 1);
  }
  .task:hover, .task:focus-visible { transform: translateY(-3px); outline: none; }
  .tmeta { display: flex; flex-wrap: wrap; gap: 0.35rem; align-items: center; color: var(--muted); font-size: 0.78rem; }
  .prio { padding: 0 0.4rem; border-radius: 999px; background: var(--hover); color: var(--text); font-size: 0.72rem; }
  .prio.p1 { background: #e5484d; color: white; }
  .prio.p2 { background: #f5a524; color: #1d1d1d; }
  .tname { font-weight: 650; font-size: 1.02rem; line-height: 1.3; overflow-wrap: anywhere; }
  .tbub { color: var(--muted); font-size: 0.82rem; }
</style>
