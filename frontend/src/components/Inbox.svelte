<script lang="ts">
  /**
   * The Inbox, in a masonry. In a team with the betting table: the bets you
   * own, as playing cards (a lead also sees their team's). In a team without
   * it: the threads assigned to you that you have not opened yet; opening one
   * takes it out. In "All teams" a card says its team.
   * Each card is a bubble the betting table created from a pitch: the cycle
   * under way, the next one, and older ones still open (over their appetite).
   *
   * Clicking one reads the whole pitch; "Break it down" opens its bubble,
   * where its owners plan the threads. Nothing here is stored: it is a view.
   */
  import Icon from './Icon.svelte';
  import PitchDialog from './PitchDialog.svelte';
  import { api, type BetCard, type Pitch, type TaskCard } from '../lib/api';
  import { t } from '../lib/i18n';
  import { live } from '../lib/live.svelte';
  import { suitOf } from '../lib/suits';
  import { resource } from '../lib/resource.svelte';
  import { teams } from '../lib/teams.svelte';
  import { initials } from '../lib/people';
  import { pitchGist } from '../lib/betting';

  let { onopenbubble, onopenthread }: {
    onopenbubble: (slug: string, bubble: string) => void;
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
  const mine = $derived(shown.filter((b) => b.mine));
  const theirs = $derived(shown.filter((b) => !b.mine));
  const shownTasks = $derived(tasks.filter((x) => here(x.team)));
  const due = (d?: string) => (d ? new Date(d.slice(0, 10) + 'T12:00:00').toLocaleDateString(undefined, { day: 'numeric', month: 'short' }) : '');

  /** The pitch's problem, a few lines: what the card says at a glance. */
  const gist = (p: Pitch) => pitchGist(p.body);
  const weeks = (b: BetCard) => (b.pitch.appetite === 'small' ? '2w' : t('cycle'));
  const when = (b: BetCard) =>
    b.over_appetite ? t('over appetite') : b.when === 'current' ? t('cycle {n} · now', { n: b.cycle.number }) : b.when === 'next' ? t('cycle {n} · next', { n: b.cycle.number }) : t('cycle {n}', { n: b.cycle.number });
  // The suit is what its Dump notes mostly are (lib/suits).
  const suit = (b: BetCard) => suitOf(b.pitch);
</script>

<div class="inbox">
  <header>
    <Icon of="cards" tint size="2.2rem" />
    <div>
      <h2>{t('Inbox')}</h2>
      <p class="faint">{t('What is yours and new: the bets you own, and what was assigned to you that you have not opened yet.')}</p>
    </div>
  </header>

  {#if error}<p class="err" role="alert">{error}</p>{/if}

  {#snippet deck(list: BetCard[])}
    <div class="masonry">
      {#each list as b (b.bubble)}
        <button type="button" class="card" class:over={b.over_appetite} class:closed={b.closed} class:next={b.when === 'next'}
          data-suit={suit(b)} onclick={async () => (open = { ...b, pitch: await api.pitch(b.pitch.id).catch(() => b.pitch) })}>
          <span class="corner tl"><b>{weeks(b)}</b><i>{suit(b)}</i></span>
          <span class="corner br" aria-hidden="true"><b>{weeks(b)}</b><i>{suit(b)}</i></span>
          <span class="when" class:warn={b.over_appetite}>{when(b)}</span>
          <span class="name">{b.name}</span>
          {#if gist(b.pitch)}<span class="gist">{gist(b.pitch)}</span>{/if}
          <span class="foot">
            <span class="owners">
              {#each b.owners as o (o.id)}<span class="av" title={o.name}>{initials(o.name)}</span>{/each}
            </span>
            <span class="where">{b.workspace_name}{#if teams.viewing} · <b>{b.team_name}</b>{/if}</span>
          </span>
        </button>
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
  <PitchDialog pitch={open.pitch} onclose={() => (open = null)}
    onopenbubble={() => { const b = open!; open = null; onopenbubble(b.workspace, b.bubble); }} />
{/if}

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
  .card {
    --ink: #1d2a44;
    position: relative; display: grid; gap: 0.5rem; width: 100%; margin: 0 0 1.1rem; break-inside: avoid;
    padding: 2.4rem 1.2rem 1.1rem; border: 1px solid color-mix(in oklab, var(--ink) 18%, transparent); border-radius: 16px;
    background: linear-gradient(160deg, #fffdf7, #f6f1e4); color: var(--ink); text-align: left;
    box-shadow: 0 1px 2px rgb(0 0 0 / 0.08), 0 10px 24px -14px rgb(0 0 0 / 0.45);
    transform: rotate(var(--tilt, 0deg)); transition: transform 0.18s cubic-bezier(0.2, 0.8, 0.3, 1), box-shadow 0.18s ease;
  }
  .card:nth-child(3n + 1) { --tilt: -0.6deg; }
  .card:nth-child(3n + 2) { --tilt: 0.5deg; }
  .card:hover, .card:focus-visible { transform: translateY(-4px) rotate(0deg); box-shadow: 0 2px 4px rgb(0 0 0 / 0.08), 0 18px 36px -16px rgb(0 0 0 / 0.5); outline: none; }
  .card[data-suit='♥'], .card[data-suit='♦'] { --suit: #d9485f; }
  .card[data-suit='♠'], .card[data-suit='♣'] { --suit: #1d2a44; }
  .card[data-suit='★'] { --suit: #b8862a; }
  .corner { position: absolute; display: grid; justify-items: center; line-height: 1; color: var(--suit); }
  .corner b { font-size: 0.85rem; font-weight: 800; }
  .corner i { font-style: normal; font-size: 1.05rem; }
  .tl { top: 0.6rem; left: 0.7rem; }
  .br { bottom: 0.6rem; right: 0.7rem; transform: rotate(180deg); opacity: 0.55; }
  .when { justify-self: end; margin-top: -1.9rem; padding: 0.1rem 0.55rem; border-radius: 999px; background: rgb(29 42 68 / 0.07); font-size: 0.72rem; font-weight: 700; }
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
  @media (prefers-reduced-motion: reduce) { .card { transition: none; transform: none; } }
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
