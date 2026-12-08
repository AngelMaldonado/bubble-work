<script lang="ts">
  import { narrow } from '../lib/viewport.svelte';
  /**
   * The betting table, a tab of the planner for a team's leads (the global
   * lead among them) where the team works with it (the `betting` switch).
   * Drawn as a poker table:
   *
   * - the felt holds the board: the pitches at the table, face up;
   * - the pot: what was bet on the next cycle, a stack of chips per bet (a
   *   big batch is a taller stack), and a side pot with the cycle in play;
   * - the seats around it are the team, you at the bottom, the leads with
   *   the dealer button; each seat's chips are the bets they own now;
   * - your hand, below: the drafts being shaped, and a card to deal a new one;
   * - the action bar: pick a card on the felt, pick the owners by their
   *   seats, set the size (the appetite) and the cycle, then bet or pass
   *   (fold: back to your hand as a draft). Nothing waits in a queue.
   * - the hand log: the latest bets and passes.
   *
   * `pitchJump` opens a pitch on arrival (the Dump's "Shape a pitch" lands
   * here with its draft).
   */
  import { onDestroy, tick as nextTick, untrack } from 'svelte';
  import FileTextIcon from '@lucide/svelte/icons/file-text';
  import { crossfade, fly } from 'svelte/transition';
  import { cubicOut } from 'svelte/easing';
  import Icon from './Icon.svelte';
  import PitchDialog from './PitchDialog.svelte';
  import PotDialog from './PotDialog.svelte';
  import Chips from './Chips.svelte';
  import type { IconName } from '../lib/icons';
  import { cycleNow } from '../lib/cycle';
  import { api, type Appetite, type CyclePeriod, type Pitch, type Team, type Workspace } from '../lib/api';
  import { t } from '../lib/i18n';
  import { pitchJump } from '../lib/pitchJump.svelte';
  import { resource } from '../lib/resource.svelte';
  import { toast } from '../lib/tableToasts.svelte';
  import { rankOf, suitName, suitOf } from '../lib/suits';
  import { firstName, hueOf } from '../lib/people';
  import { chipStack, countdown, dealInto, handOverlap, keepSlots, ownerTeams, pitchChanges, seatOrder, seatPosition, tableOf, teamPicked, toggleTeam } from '../lib/betting';
  import { teams } from '../lib/teams.svelte';

  let { team, named = false, onopenbubble }: {
    team: Team;
    /** say which team this table is ("All teams" stacks one per team) */
    named?: boolean;
    onopenbubble?: (bubble: string) => void;
  } = $props();

  let open = $state<Pitch | null>(null);
  let error = $state('');
  let busy = $state(false);
  // The card picked on the felt, and the bet being put together for it.
  let pick = $state('');
  let stake = $state<{ appetite: Appetite; cycle: number; workspace: string; owners: string[] }>({ appetite: 'big', cycle: 0, workspace: '', owners: [] });
  let more = $state(false);
  // A pot, opened: the cycle in play or the next one.
  let potOpen = $state<'current' | 'next' | null>(null);
  let now = $state(Date.now());
  // The hand: what is held (video poker's HOLD), how many cards the deck
  // still has, and the cards flying out (thrown) and in (dealt) while crafting.
  const HAND = 10;
  let held = $state<string[]>([]);
  let crafting = $state(false);
  let tossing = $state<string[]>([]);
  let fresh = $state<string[]>([]);
  let quiet = false;

  // The table's workspaces are filtered when the answer lands, by the team
  // it was for.
  const table = resource(
    () => Promise.all([api.pitches(team.id), api.workspaces()])
      .then(([p, ws]) => ({ ...p, workspaces: ws.filter((w) => w.team === team.id) })),
    {
      key: () => team.id,
      keep: true,
      watch: ['pitches'],
      onload: (now, before) => {
        if (loadedFor === team.id) tell(before?.pitches ?? [], now.pitches);
        loadedFor = team.id;
        held = held.filter((id) => now.pitches.some((x) => x.id === id && x.status === 'draft'));
        if (pick && !now.pitches.some((x) => x.id === pick && x.status === 'ready')) pick = '';
        const want = pitchJump.id;
        if (want) {
          pitchJump.id = '';
          void api.pitch(want).catch(() => null).then((p) => (open = p));
        }
      },
    },
  );
  const pitches = $derived<Pitch[]>(table.data?.pitches ?? []);
  const cycles = $derived<{ current?: CyclePeriod; next: CyclePeriod } | undefined>(table.data?.cycles);
  const workspaces = $derived<Workspace[]>(table.data?.workspaces ?? []);
  const deck = $derived<number | undefined>(table.data?.deck);
  const load = () => table.reload();
  /** What changed between two loads, as notes: yours and other leads'. */
  let loadedFor = '';
  function tell(before: Pitch[], after: Pitch[]) {
    const where = named ? ` · ${team.name}` : '';
    for (const { pitch: p, change } of pitchChanges(before, after)) {
      if (change === 'bet') {
        toast({ sym: '♠', tone: 'bet', title: t('Bet: {title}', { title: p.title }),
          sub: t('cycle {n} · {owners}', { n: p.bet_cycle ?? '', owners: (p.owners ?? []).map((o) => first(o.name)).join(', ') }) + where });
      } else if (change === 'unbet') {
        toast({ sym: '↩', tone: 'pass', title: t('Bet taken back: {title}', { title: p.title }), sub: t('on the felt again') + where });
      } else if (change === 'passed') {
        toast({ sym: '✕', tone: 'pass', title: t('Passed: {title}', { title: p.title }), sub: t('back to the hand') + where });
      } else if (change === 'table') {
        toast({ sym: '↑', tone: 'table', title: t('At the table: {title}', { title: p.title }), sub: t('on the felt, to bet on or pass') + where });
      } else if (!quiet) {
        toast({ sym: '🂠', tone: 'deal', title: t('Dealt: {title}', { title: p.title }), sub: t('into the hand') + where });
      }
    }
  }

  $effect(() => {
    void team.id;
    pick = '';
  });
  const tick = setInterval(() => (now = Date.now()), 60_000);
  onDestroy(() => clearInterval(tick));

  // A card flies between the hand, the felt and the pot; the first time,
  // the cards are dealt one by one.
  const [send, receive] = crossfade({
    duration: 480,
    easing: cubicOut,
    // A card dealt by crafting comes in on its own (CSS): no second motion.
    fallback: (node, params) => fresh.includes(String((params as { key?: unknown }).key ?? '')) || tossing.includes(String((params as { key?: unknown }).key ?? ''))
      ? { duration: 0 }
      : fly(node, { y: -36, duration: 380, delay: Number((node as HTMLElement).dataset.i ?? 0) * 70 }),
  });

  const laid = $derived(tableOf(pitches, cycles));
  // While crafting, the hand is frozen as it was: the server creates and
  // deletes drafts before it answers, and a realtime reload would otherwise
  // drop the thrown cards mid-fall and bring the new ones in early. When the
  // answer lands, the thrown cards (already folded to nothing) leave, the
  // rest glide to their places and the new ones come in face down, marked as
  // dealt in that same moment.
  let frozen = $state<Pitch[] | null>(null);
  // Each card keeps its slot from one read to the next (the server's order
  // changes on every edit); a draw deals the new cards into the thrown slots.
  let slots = $state<string[]>([]);
  $effect(() => {
    const next = keepSlots(untrack(() => slots), laid.hand.map((p) => p.id));
    if (next.join() !== untrack(() => slots).join()) slots = next;
  });
  const ordered = $derived.by(() => {
    const by = new Map(laid.hand.map((p) => [p.id, p]));
    return keepSlots(slots, [...by.keys()]).map((id) => by.get(id)!);
  });
  const hand = $derived(frozen ?? ordered);
  const board = $derived(laid.board);
  const pot = $derived(laid.pot);
  const sidePot = $derived(laid.sidePot);
  const chosen = $derived(board.find((p) => p.id === pick));

  // The team around the table: you at the bottom, the rest clockwise.
  const MAX_SEATS = 10;
  const me = $derived(api.me?.id ?? '');
  const people = $derived(seatOrder(team.members ?? [], me));
  // Whole teams among the owners' options, after the people (lib/betting).
  const ownerGroups = $derived(ownerTeams(team, teams.list));
  const seated = $derived(people.slice(0, people.length > MAX_SEATS ? MAX_SEATS - 1 : MAX_SEATS));
  const standing = $derived(people.slice(seated.length));
  // Seats go round the felt but for a gap at the top, where the plaque is.
  // You sit at the bottom centre; the rest split between the two sides.
  function seatAt(i: number, n: number) {
    const { x, y } = seatPosition(i, n, people[0]?.user === me);
    return `--x: ${x}%; --y: ${y}%`;
  }
  /** what a person owns now: bets of the cycle in play and the next one */
  const holding = (user: string) => [...sidePot, ...pot].filter((p) => p.owners?.some((o) => o.id === user));

  // The bet's panel opens under the picked card. Placed from the card's own
  // position in the felt (offsets, which ignore the lift of a picked card),
  // kept inside the table, and placed again when the table changes size.
  let arenaEl = $state<HTMLElement | null>(null);
  let aim = $state<{ left: number; top: number; arrow: number } | null>(null);
  const PANEL_W = 352;
  function placePanel() {
    const card = arenaEl?.querySelector<HTMLElement>('.board .card.picked');
    const felt = card?.offsetParent as HTMLElement | null;
    if (!arenaEl || !card || !felt) return void (aim = null);
    const x = felt.offsetLeft + card.offsetLeft + card.offsetWidth / 2;
    const top = felt.offsetTop + card.offsetTop + card.offsetHeight + 12;
    const left = Math.max(8, Math.min(arenaEl.clientWidth - PANEL_W - 8, x - PANEL_W / 2));
    aim = { left, top, arrow: x - left };
  }
  $effect(() => {
    if (!pick) return void (aim = null);
    void board.length;
    nextTick().then(placePanel);
  });
  $effect(() => {
    if (!arenaEl) return;
    const ro = new ResizeObserver(() => pick && placePanel());
    ro.observe(arenaEl);
    return () => ro.disconnect();
  });
  function onKey(e: KeyboardEvent) {
    if (e.key !== 'Escape' || open || potOpen) return;
    if (ownersOpen) ownersOpen = false;
    else if (pick) pick = '';
  }
  // The owners' menu in the bet's panel: open until a click lands outside it.
  let ownersOpen = $state(false);
  $effect(() => {
    void pick;
    ownersOpen = false;
  });
  function closeOutside(node: HTMLElement) {
    const away = (e: PointerEvent) => {
      if (ownersOpen && !node.contains(e.target as Node)) ownersOpen = false;
    };
    document.addEventListener('pointerdown', away, true);
    return () => document.removeEventListener('pointerdown', away, true);
  }

  function choose(p: Pitch) {
    if (pick === p.id) return (pick = '');
    pick = p.id;
    stake = { appetite: p.appetite, cycle: cycles?.next.number ?? 0, workspace: workspaces[0]?.id ?? '', owners: [] };
  }
  function seat(user: string) {
    if (!chosen) return;
    stake.owners = stake.owners.includes(user) ? stake.owners.filter((x) => x !== user) : [...stake.owners, user];
  }

  async function act(go: () => Promise<unknown>) {
    busy = true;
    error = '';
    try {
      await go();
      pick = '';
      await load();
    } catch (e) {
      error = (e as Error).message;
    } finally {
      busy = false;
    }
  }
  const place = () => act(async () => {
    const p = chosen!;
    if (stake.appetite !== p.appetite) await api.savePitch(p.id, { appetite: stake.appetite });
    await api.bet(p.id, { workspace: stake.workspace, owners: stake.owners, cycle: stake.cycle });
  });
  const fold = () => act(() => api.pass(chosen!.id));
  async function view(p: Pitch) {
    open = await api.pitch(p.id).catch(() => p);
  }
  async function create() {
    busy = true;
    try {
      open = await api.createPitch({ team: team.id, title: t('New pitch') });
      await load();
    } catch (e) {
      error = (e as Error).message;
    } finally {
      busy = false;
    }
  }

  // Crafting: the crafted cards not held fly out, the deck riffles, the new
  // ones are dealt face down and flip, one by one.
  const tossable = $derived(hand.filter((p) => p.crafted && !held.includes(p.id)));
  const canCraft = $derived(tossable.length > 0 || (hand.length < HAND && (deck ?? 0) > 0));
  const hold = (id: string) => (held = held.includes(id) ? held.filter((x) => x !== id) : [...held, id]);
  const pause = (ms: number) => new Promise((r) => setTimeout(r, ms));
  async function craft() {
    crafting = true;
    error = '';
    const throwing = tossable.map((p) => p.id);
    frozen = ordered;
    tossing = throwing;
    const started = performance.now();
    try {
      const r = await api.craftHand(team.id, held);
      // Long enough for the last thrown card to fly off.
      await pause(Math.max(0, Math.max(700, 520 + 40 * throwing.length) - (performance.now() - started)));
      // The new cards take the thrown cards' slots, marked as dealt in the
      // same moment they are let in: nothing else in the hand moves.
      slots = dealInto(frozen.map((p) => p.id), throwing, r.dealt);
      fresh = r.dealt;
      frozen = null;
      quiet = true;
      await load();
      quiet = false;
      held = [];
      toast({
        sym: '🂠', tone: 'deal',
        title: !r.dealt.length ? t('Nothing new in the Dump to deal') : r.dealt.length === 1 ? t('Crafted: 1 new card from the Dump') : t('Crafted: {n} new cards from the Dump', { n: r.dealt.length }),
        sub: r.thrown.length ? (r.thrown.length === 1 ? t('1 thrown to the bottom of the deck') : t('{n} thrown to the bottom of the deck', { n: r.thrown.length })) : undefined,
      });
      setTimeout(() => (fresh = []), 900 + r.dealt.length * 110);
    } catch (e) {
      error = (e as Error).message;
    } finally {
      quiet = false;
      tossing = [];
      frozen = null;
      crafting = false;
    }
  }

  /** How long until the next cycle deals: a tournament's level clock. */
  const until = (iso: string) => countdown(iso, now) || t('now');
  // The HUD's cycle badge: the week it is in, as a 3D number (frosted in a cooldown).
  const inPlay = $derived(cycleNow(team.cycle_start, team.cycle_weeks, team.cooldown_weeks, new Date(now)));
  const inPlayIcon = $derived(inPlay ? (`${inPlay.kind}-${Math.min(inPlay.kind === 'cycle' ? 8 : 2, inPlay.week)}` as IconName) : null);

  /** The hand never scrolls: the cards overlap more as the room shrinks, so
   *  nothing is cut (not a lifted card, not a shadow). */
  let fanW = $state(0);
  let cardW = $state(112);
  function fit(node: HTMLElement) {
    const check = () => {
      fanW = node.clientWidth;
      cardW = (node.querySelector('.card') as HTMLElement | null)?.offsetWidth || cardW;
    };
    check();
    const ro = new ResizeObserver(check);
    ro.observe(node);
    return () => ro.disconnect();
  }
  const overlap = $derived(handOverlap(hand.length + 1, fanW, cardW));

  const hue = hueOf;
  const suit = suitOf;
  const first = firstName;
  const names = (ids: string[]) => ids.map((id) => first(people.find((m) => m.user === id)?.name ?? '?')).join(', ');
</script>

{#snippet face(p: Pitch)}
  <span class="corner tl" title={suitName(p)}><b>{rankOf(p)}</b><i>{suit(p)}</i></span>
  <span class="ttl">{p.title}</span>
  <span class="meta">
    {p.appetite === 'small' ? t('small batch') : t('big batch')}
    {#if p.ideas?.length} · {p.ideas.length === 1 ? t('from 1 idea') : t('from {n} ideas', { n: p.ideas.length })}{/if}
    {#if p.passed_at && p.status === 'draft'} · {t('passed once')}{/if}
  </span>
  <span class="corner br" aria-hidden="true"><b>{rankOf(p)}</b><i>{suit(p)}</i></span>
{/snippet}

{#snippet stack(p: Pitch)}
  <span class="pile" title={`${p.title} · ${(p.owners ?? []).map((o) => o.name).join(', ')}`}
    in:receive|global={{ key: p.id }} out:send={{ key: p.id }}>
    <Chips chips={chipStack(p.appetite)} />
  </span>
{/snippet}

<svelte:window onkeydown={onKey} />

<section class="table" aria-label={t('Betting table')}>
  <header class="hud">
    <span class="brand" class:named><Icon of="chips" tint size="1.5rem" /> <span class="b-long">{named ? team.name : t('Betting table')}</span><span class="b-short">{team.name}</span></span>
    {#if inPlay && inPlayIcon}
      <span class="level" class:cool={inPlay.kind === 'cooldown'}>
        <Icon of={inPlayIcon} tint size="1.5rem" />
        <span class="long">{inPlay.kind === 'cycle' ? t('Cycle {n}', { n: inPlay.number }) : t('Cooldown after cycle {n}', { n: inPlay.number })}
          <em>{t('week {week} of {weeks}', { week: inPlay.week, weeks: inPlay.weeks })}</em></span>
        <span class="short">{inPlay.kind === 'cycle' ? t('Cycle {n}', { n: inPlay.number }) : t('Cooldown')} <em>{inPlay.week}/{inPlay.weeks}</em></span>
      </span>
    {/if}
    {#if cycles}
      <span class="level next"><Icon of="cycles" tint size="1.5rem" />
        <span class="long">{t('Next hand: cycle {n}', { n: cycles.next.number })} <em>{t('deals in {time}', { time: until(cycles.next.start) })}</em></span>
        <span class="short">{t('Next')} <em>{until(cycles.next.start)}</em></span></span>
    {/if}
  </header>
  {#if error || table.error}<p class="err" role="alert">{error || table.error}</p>{/if}

  <div class="arena" bind:this={arenaEl}>
      <div class="felt">
        <span class="plaque">{t('Betting table')}</span>
        <div class="pots">
          {#if cycles?.current}
            <button type="button" class="pot side" onclick={() => (potOpen = 'current')}>
              <span class="pot-label">{t('In play · cycle {n}', { n: cycles.current.number })} <b>{sidePot.length}</b></span>
              <span class="piles">{#each sidePot as p (p.id)}{@render stack(p)}{:else}<span class="nil">—</span>{/each}</span>
            </button>
          {/if}
          {#if cycles}
            <button type="button" class="pot main" onclick={() => (potOpen = 'next')}>
              <span class="pot-label">{t('Pot · cycle {n}', { n: cycles.next.number })} <b>{pot.length}</b></span>
              <span class="piles">{#each pot as p (p.id)}{@render stack(p)}{:else}<span class="nil">{t('no bets yet')}</span>{/each}</span>
            </button>
          {/if}
        </div>
        <div class="board">
          {#each board as p, i (p.id)}
            <button type="button" class="card" class:picked={pick === p.id} data-suit={suit(p)} data-i={i}
              aria-pressed={pick === p.id} in:receive|global={{ key: p.id }} out:send={{ key: p.id }} onclick={() => choose(p)}>
              {@render face(p)}
            </button>
          {/each}
          {#each Array(Math.max(0, 5 - board.length)) as _, i (i)}<span class="slot" aria-hidden="true"></span>{/each}
        </div>
        {#if !board.length}<p class="felt-hint">{t('Nothing at the table. Shape a pitch in your hand and bring it here.')}</p>
        {:else}
          <!-- Hidden, not removed, while a card is picked: removing it shortened
               the felt and, centred as it is, moved everything on it. -->
          <p class="felt-hint" class:gone={!!chosen} aria-hidden={!!chosen}>{t('Pick a card on the felt: then its owners by their seats, and bet or pass.')}</p>
        {/if}
      </div>

      {#if chosen && aim}
        <!-- Under the card that was picked, pointing at it. -->
        <div class="act-pop" role="dialog" aria-label={chosen.title} style={narrow.on ? undefined : `left: ${aim.left}px; top: ${aim.top}px; --arrow: ${aim.arrow}px`}
          in:fly={{ y: -8, duration: 160 }}>
        <div class="act-head">
          <span class="act-title">{chosen.title}</span>
          <button type="button" class="read" onclick={() => view(chosen)}><FileTextIcon class="size-4" /> {t('Read')}</button>
          <button type="button" class="x" aria-label={t('Close')} onclick={() => (pick = '')}>✕</button>
        </div>
        <div class="act-row">
          <span>{t('Size')}</span>
          <div class="seg sizes">
            {#each [['small', t('small batch')], ['big', t('big batch')]] as [k, label] (k)}
              <button type="button" class="size" class:on={stake.appetite === k} aria-pressed={stake.appetite === k} onclick={() => (stake.appetite = k as Appetite)}>
                <Chips chips={chipStack(k as Appetite)} w="1.15rem" />
                {label}
              </button>
            {/each}
          </div>
        </div>
        {#if cycles}
          <div class="act-row">
            <span>{t('Cycle')}</span>
            <div class="seg">
              {#if cycles.current}<button type="button" class:on={stake.cycle === cycles.current.number} onclick={() => (stake.cycle = cycles!.current!.number)}>{cycles.current.number} · {t('in play')}</button>{/if}
              <button type="button" class:on={stake.cycle === cycles.next.number} onclick={() => (stake.cycle = cycles!.next.number)}>{cycles.next.number} · {t('next')}</button>
            </div>
          </div>
        {/if}
        <label class="act-row">
          <span>{t('Project')}</span>
          {#if workspaces.length > 1}
            <select bind:value={stake.workspace}>{#each workspaces as w (w.id)}<option value={w.id}>{w.name}</option>{/each}</select>
          {:else}
            <em>{workspaces[0]?.name ?? t('the team has no project')}</em>
          {/if}
        </label>
        <div class="act-row owners-row">
          <span>{t('Owners')}</span>
          <!-- Pick them here, or by their seats: both are the same list. -->
          <div class="owners-pick" {@attach closeOutside}>
            <button type="button" class="owners-btn" class:hint={!stake.owners.length} aria-haspopup="listbox" aria-expanded={ownersOpen}
              onclick={() => (ownersOpen = !ownersOpen)}>
              <span class="owners-names">{stake.owners.length ? names(stake.owners) : t('Pick the owners')}</span>
              <span class="caret" aria-hidden="true">▾</span>
            </button>
            {#if ownersOpen}
              <!-- People first, then whole teams: a team brings in (or takes
                   out) all of its people who may own this bet. -->
              <ul class="owners-menu" role="listbox" aria-multiselectable="true" aria-label={t('Owners')}>
                <li class="o-head" role="presentation">{t('People')}</li>
                {#each people as m (m.user)}
                  {@const on = stake.owners.includes(m.user)}
                  <li>
                    <button type="button" role="option" aria-selected={on} class:on onclick={() => seat(m.user)}>
                      <span class="o-av" style="--hue: {hue(m.user)}">{(m.name[0] ?? '?').toUpperCase()}</span>
                      <span class="o-name">{m.name}{m.user === me ? ` ${t('(you)')}` : ''}</span>
                      <span class="o-check" aria-hidden="true">{on ? '✓' : ''}</span>
                    </button>
                  </li>
                {/each}
                {#if ownerGroups.length}
                  <li class="o-head" role="presentation">{t('Teams')}</li>
                  {#each ownerGroups as g (g.id)}
                    {@const got = teamPicked(stake.owners, g.people)}
                    <li>
                      <button type="button" role="option" aria-selected={got === 'all'} class:on={got === 'all'} class:some={got === 'some'}
                        onclick={() => { if (chosen) stake.owners = toggleTeam(stake.owners, g.people); }}>
                        <span class="o-av team" aria-hidden="true">👥</span>
                        <span class="o-name">{g.name}
                          <em>{g.whole ? t('everyone · {n}', { n: g.people.length }) : t('{n} here', { n: g.people.length })}</em></span>
                        <span class="o-check" aria-hidden="true">{got === 'all' ? '✓' : got === 'some' ? '–' : ''}</span>
                      </button>
                    </li>
                  {/each}
                {/if}
              </ul>
            {/if}
          </div>
        </div>
        <div class="act-btns">
          <button type="button" class="bet-fold" disabled={busy} onclick={fold}>{t('Pass')}</button>
          <button type="button" class="bet-raise" disabled={busy || !stake.workspace || !stake.owners.length || !stake.cycle} onclick={place}>
            <Chips chips={chipStack(stake.appetite)} w="1.2rem" />
            {t('Bet')}
          </button>
        </div>
        </div>
      {/if}

      <div class="seats" class:choosing={!!chosen}>
        {#each seated as m, i (m.user)}
          {@const holds = holding(m.user)}
          <button type="button" class="seat" class:hero={m.user === me} class:in={stake.owners.includes(m.user) && !!chosen}
            style="{seatAt(i, seated.length + (standing.length ? 1 : 0))}; --hue: {hue(m.user)}" aria-disabled={!chosen}
            aria-pressed={!!chosen && stake.owners.includes(m.user)}
            title={holds.length ? `${m.name} · ${holds.map((p) => p.title).join(' · ')}` : m.name} onclick={() => seat(m.user)}>
            <span class="av">{(m.name[0] ?? '?').toUpperCase()}</span>
            <span class="plate"><b>{first(m.name)}{m.user === me ? ` ${t('(you)')}` : ''}</b><small>{holds.length ? (holds.length === 1 ? t('1 bet') : t('{n} bets', { n: holds.length })) : t('free')}</small></span>
            {#if m.role === 'lead'}<span class="dealer" title={t('lead')}>D</span>{/if}
            {#if holds.length}<span class="stack"><Chips chips={holds.slice(0, 4).map((p) => p.appetite)} w="1.1rem" /></span>{/if}
            {#if chosen && stake.owners.includes(m.user)}<span class="in-badge">{t('IN')}</span>{/if}
          </button>
        {/each}
        {#if standing.length}
          <div class="seat more" style={seatAt(seated.length, seated.length + 1)}>
            <button type="button" class="av" aria-expanded={more} onclick={() => (more = !more)}>+{standing.length}</button>
            {#if more}
              <div class="rail-list">
                {#each standing as m (m.user)}
                  <button type="button" class:on={!!chosen && stake.owners.includes(m.user)} disabled={!chosen} onclick={() => seat(m.user)}>{m.name}</button>
                {/each}
              </div>
            {/if}
          </div>
        {/if}
      </div>
    </div>


  <div class="bottom">
    <div class="hand" aria-label={t('Your hand: drafts')} style="--n: {hand.length + 1}">
      <div class="hand-head">
        <span class="hand-label">{t('Your hand')} <b>{hand.length}/{HAND}</b>{#if deck !== undefined}<small>· {deck === 1 ? t('1 card in the deck') : t('{n} cards in the deck', { n: deck })}</small>{/if}</span>
        <button type="button" class="craft" class:going={crafting} disabled={busy || crafting || !canCraft} onclick={craft}
          title={t('Throws the crafted cards you do not hold to the bottom of the deck and deals new ones from the Dump, the strongest signals first. Yours and the held ones stay.')}>
          <span class="minideck" aria-hidden="true"><i></i><i></i><i></i></span>
          <span>{crafting ? t('Crafting…') : t('Craft hand')}</span>
        </button>
      </div>
      <div class="fan" style="--ov: {overlap}px; --cw: {cardW}px" {@attach fit}>
        {#each hand as p, i (p.id)}
          <div class="held-slot" class:held={held.includes(p.id)} class:toss={tossing.includes(p.id)} class:flip={fresh.includes(p.id)}
            data-i={i} style="--i: {i}; --d: {Math.max(0, fresh.indexOf(p.id))}; --t: {Math.max(0, tossing.indexOf(p.id))}; --spin: {i % 2 ? 16 : -16}deg"
            in:receive|global={{ key: p.id }} out:send={{ key: p.id }}>
            <button type="button" class="card draft" data-suit={suit(p)} title={p.title} onclick={() => view(p)}>
              {@render face(p)}
            </button>
            {#if p.crafted}
              <button type="button" class="hold" aria-pressed={held.includes(p.id)} disabled={crafting} onclick={() => hold(p.id)}>
                {held.includes(p.id) ? t('HELD') : t('HOLD')}
              </button>
            {:else}
              <span class="own" title={t('Written or edited by a person: crafting keeps it')}>✎</span>
            {/if}
          </div>
        {/each}
        <div class="held-slot" style="--i: {hand.length}">
          <button type="button" class="card back" disabled={busy || hand.length >= HAND} onclick={create}
            title={hand.length >= HAND ? t('The hand is full: bring one to the table, pass or delete one first') : t('New pitch')}>
            {#if hand.length >= HAND}<span>{t('Hand full')}</span><small>{t('bring one to the table, or pass or delete one')}</small>
            {:else}<span class="plus">+</span><span>{t('New pitch')}</span>{/if}
          </button>
        </div>
      </div>
    </div>
  </div>
</section>

{#if potOpen && cycles && (potOpen === 'next' || cycles.current)}
  <PotDialog when={potOpen} cycle={potOpen === 'next' ? cycles.next : cycles.current!} bets={potOpen === 'next' ? pot : sidePot} {workspaces}
    {onopenbubble} onclose={() => (potOpen = null)} onread={(p) => { potOpen = null; view(p); }}
    onunbet={async (p) => { await api.unbet(p.id); await load(); }} />
{/if}

{#if open}
  <PitchDialog pitch={open} lead {team} {cycles} {workspaces}
    onclose={() => (open = null)} onchanged={() => load()} />
{/if}

<style>
  .table {
    --felt: #1f7a4f; --felt-deep: #0d3d27; --rail: #3b2416; --rail-deep: #1c0f08; --gold: #f2c14e; --fold: #d9485f;
    --chip-small: #2f7de1; --chip-big: #d9485f; --ink: #1d2a44;
    container-type: inline-size;
    /* minmax(0, …): a wide row inside (the seats in a row) scrolls instead of
       widening the table past the screen. */
    display: grid; grid-template-columns: minmax(0, 1fr); gap: 0.8rem;
  }
  .hud { display: flex; align-items: center; gap: 0.6rem; flex-wrap: wrap; }
  .brand { display: inline-flex; align-items: center; gap: 0.45rem; margin-right: auto; font-family: var(--font-display); font-size: 1.35rem; }
  .level { display: inline-flex; align-items: center; gap: 0.4rem; padding: 0.3rem 0.75rem; border: 1px solid var(--line); border-radius: 10px; background: var(--surface); font-weight: 700; font-size: 0.85rem; }
  .level em { font-style: normal; font-weight: 600; color: var(--muted); }
  .level.next { border-color: color-mix(in oklab, var(--gold) 55%, var(--line)); background: color-mix(in oklab, var(--gold) 12%, var(--surface)); }
  .level.cool { border-color: color-mix(in oklab, #8fb7ff 45%, var(--line)); }
  .level.next em { color: color-mix(in oklab, var(--gold) 55%, var(--text)); font-variant-numeric: tabular-nums; }
  .err { color: var(--color-error-500, #c33); margin: 0; }

  /* On a large screen the table keeps a table's shape: it grows up to a
     width and a height, centred, and no further. */
  .table { width: 100%; max-width: 84rem; margin-inline: auto; }
  /* Never narrower than its least height allows (27rem): on a short screen (a
     tablet lying down) 64dvh made the oval narrow and tall, and the felt's
     cards wrapped to a second row that pushed the pots out under the rail.
     `min-width: 0`: an older engine turned that least height into a least
     width through the aspect ratio, past the screen's edge. */
  .arena { position: relative; width: min(100%, calc(max(27rem, min(38rem, 64dvh)) * 2.35)); min-width: 0; aspect-ratio: 2.35 / 1; min-height: 27rem; margin-inline: auto; padding: 3.2rem 4.2rem; }

  /* The felt, in its padded rail. */
  .felt {
    position: relative; height: 100%; display: flex; flex-direction: column; align-items: center; justify-content: center; gap: 1rem;
    padding: 2.4rem 3.5rem; border-radius: 999px;
    background: radial-gradient(ellipse at 50% 40%, var(--felt) 0%, color-mix(in oklab, var(--felt) 60%, var(--felt-deep)) 55%, var(--felt-deep) 100%);
    border: 14px solid var(--rail);
    box-shadow: inset 0 0 0 2px rgb(255 255 255 / 0.08), inset 0 10px 40px rgb(0 0 0 / 0.45), 0 0 0 2px var(--rail-deep), 0 22px 50px -20px rgb(0 0 0 / 0.6);
    color: rgb(255 255 255 / 0.9);
  }
  .felt::before { content: ''; position: absolute; inset: 1.1rem; border-radius: 999px; border: 2px solid rgb(255 255 255 / 0.1); pointer-events: none; }
  /* A brass plaque screwed onto the rail, at the top where no seat sits. */
  .plaque {
    position: absolute; z-index: 1; left: 50%; top: -7px; transform: translate(-50%, -50%);
    padding: 0.28rem 1.1rem; border-radius: 6px; white-space: nowrap; pointer-events: none;
    font-family: var(--font-display); font-size: 0.82rem; letter-spacing: 0.24em; text-transform: uppercase; color: #3b2a0c;
    background: linear-gradient(180deg, #f6dc8a, #d6a93f 55%, #b8862a);
    box-shadow: inset 0 1px 0 rgb(255 255 255 / 0.55), inset 0 -1px 0 rgb(0 0 0 / 0.25), 0 2px 6px rgb(0 0 0 / 0.5);
  }
  .plaque::before, .plaque::after { content: ''; position: absolute; top: 50%; width: 0.3rem; height: 0.3rem; margin-top: -0.15rem; border-radius: 999px; background: #8a6420; box-shadow: inset 0 1px 0 rgb(255 255 255 / 0.4); }
  .plaque::before { left: 0.35rem; }
  .plaque::after { right: 0.35rem; }
  .felt-hint { margin: 0; font-size: 0.82rem; color: rgb(255 255 255 / 0.65); text-align: center; }
  .felt-hint.gone { visibility: hidden; }

  .pots { display: flex; gap: 0.8rem; flex-wrap: wrap; justify-content: center; }
  .pot { display: grid; justify-items: center; gap: 0.3rem; padding: 0.35rem 0.8rem 0.5rem; border: 0; border-radius: 14px; background: rgb(0 0 0 / 0.25); min-width: 9rem; color: inherit; cursor: pointer; transition: transform 0.15s ease, background 0.15s ease; }
  .pot:hover, .pot:focus-visible { transform: translateY(-2px); background: rgb(0 0 0 / 0.35); outline: none; }
  .pot.main { box-shadow: inset 0 0 0 1px color-mix(in oklab, var(--gold) 45%, transparent); }
  .pot-label { font-size: 0.7rem; font-weight: 800; letter-spacing: 0.08em; text-transform: uppercase; color: rgb(255 255 255 / 0.7); }
  .pot-label b { margin-left: 0.25rem; color: var(--gold); }
  .piles { display: flex; align-items: flex-end; gap: 0.35rem; min-height: 1.6rem; flex-wrap: wrap; justify-content: center; }
  .pile { display: flex; flex-direction: column-reverse; }
  .nil { font-size: 0.78rem; color: rgb(255 255 255 / 0.45); }


  /* Cards: the same paper as the Inbox's. */
  .board { display: flex; gap: 0.6rem; flex-wrap: wrap; justify-content: center; }
  .card, .slot { width: 7rem; aspect-ratio: 5 / 7; border-radius: 10px; }
  /* Wider than a phone, the five places are one row: a card shrinks before
     the row wraps (a second row overflowed the felt). */
  @media (min-width: 721px) {
    .board { flex-wrap: nowrap; width: 100%; }
    .board > :is(.card, .slot) { flex: 0 1 auto; min-width: 0; }
  }
  .slot { border: 2px dashed rgb(255 255 255 / 0.18); }
  .card {
    position: relative; display: flex; flex-direction: column; gap: 0.3rem; padding: 1.7rem 0.55rem 0.6rem; overflow: hidden;
    border: 1px solid rgb(29 42 68 / 0.2); background: linear-gradient(160deg, #fffdf7, #f3ecdc); color: var(--ink); text-align: left;
    box-shadow: 0 2px 4px rgb(0 0 0 / 0.25), 0 10px 20px -10px rgb(0 0 0 / 0.5);
    transition: transform 0.18s cubic-bezier(0.2, 0.8, 0.3, 1), box-shadow 0.18s ease;
  }
  .card[data-suit='♥'], .card[data-suit='♦'] { --suit: #d9485f; }
  .card[data-suit='♠'], .card[data-suit='♣'] { --suit: #1d2a44; }
  .card[data-suit='★'] { --suit: #b8862a; }
  .board .card:hover { transform: translateY(-5px); }
  .board .card.picked { transform: translateY(-12px) scale(1.06); box-shadow: 0 0 0 3px var(--gold), 0 0 26px color-mix(in oklab, var(--gold) 70%, transparent), 0 16px 26px -12px rgb(0 0 0 / 0.6); }
  .corner { position: absolute; display: grid; justify-items: center; line-height: 1; color: var(--suit); }
  .corner b { font-size: 0.66rem; font-weight: 800; }
  .corner i { font-style: normal; font-size: 0.9rem; }
  .tl { top: 0.4rem; left: 0.45rem; }
  .br { bottom: 0.4rem; right: 0.45rem; transform: rotate(180deg); opacity: 0.5; }
  .ttl { font-family: var(--font-display); font-size: 0.95rem; line-height: 1.12; overflow-wrap: anywhere; display: -webkit-box; -webkit-line-clamp: 5; line-clamp: 5; -webkit-box-orient: vertical; overflow: hidden; }
  .meta { margin-top: auto; padding-right: 0.8rem; font-size: 0.62rem; line-height: 1.3; color: rgb(29 42 68 / 0.65); }

  /* The seats, on an ellipse around the felt. */
  .seats { position: absolute; inset: 0; pointer-events: none; }
  .seat {
    position: absolute; left: var(--x); top: var(--y); transform: translate(-50%, -50%);
    display: flex; align-items: center; gap: 0.35rem; padding: 0.2rem 0.6rem 0.2rem 0.2rem; pointer-events: auto;
    border: 1px solid rgb(255 255 255 / 0.12); border-radius: 999px; background: rgb(18 22 30 / 0.88); color: white;
    box-shadow: 0 6px 16px -6px rgb(0 0 0 / 0.6); transition: transform 0.16s ease, box-shadow 0.16s ease, background 0.16s ease;
  }
  .seat[aria-disabled='true'] { cursor: default; }
  .choosing .seat:not(.more) { cursor: pointer; }
  .choosing .seat:not(.more):hover { transform: translate(-50%, -50%) scale(1.08); box-shadow: 0 0 0 2px color-mix(in oklab, var(--gold) 60%, transparent), 0 8px 18px -6px rgb(0 0 0 / 0.6); }
  .seat.in { background: color-mix(in oklab, var(--gold) 28%, rgb(18 22 30)); box-shadow: 0 0 0 2px var(--gold), 0 0 22px color-mix(in oklab, var(--gold) 55%, transparent); }
  .seat.hero { padding-right: 0.8rem; }
  .av { display: grid; place-items: center; width: 2.1rem; height: 2.1rem; border-radius: 999px; border: 2px solid rgb(255 255 255 / 0.85); background: oklch(0.72 0.13 var(--hue, 250)); color: oklch(0.22 0.05 var(--hue, 250)); font-weight: 800; font-size: 0.85rem; }
  .hero .av { width: 2.5rem; height: 2.5rem; border-color: var(--gold); }
  .plate { display: grid; line-height: 1.1; text-align: left; }
  .plate b { font-size: 0.78rem; white-space: nowrap; }
  .plate small { font-size: 0.66rem; color: rgb(255 255 255 / 0.6); white-space: nowrap; }
  .dealer { position: absolute; top: -0.35rem; left: 1.55rem; display: grid; place-items: center; width: 1.05rem; height: 1.05rem; border-radius: 999px; background: #fff; color: #111; font-size: 0.6rem; font-weight: 900; box-shadow: 0 1px 3px rgb(0 0 0 / 0.5); }
  .stack { position: absolute; right: -1rem; bottom: 0.1rem; display: flex; flex-direction: column-reverse; }
  .in-badge { position: absolute; top: -0.65rem; right: 0.2rem; padding: 0.05rem 0.4rem; border-radius: 999px; background: var(--gold); color: #1d1d1d; font-size: 0.6rem; font-weight: 900; letter-spacing: 0.05em; animation: pop 0.25s cubic-bezier(0.3, 1.6, 0.5, 1); }
  @keyframes pop { from { transform: scale(0.3); } }
  .seat.more { padding: 0.2rem; }
  .seat.more .av { cursor: pointer; background: rgb(255 255 255 / 0.15); color: white; }
  .rail-list { position: absolute; z-index: 5; top: calc(100% + 0.4rem); left: 50%; transform: translateX(-50%); display: grid; gap: 0.2rem; min-width: 10rem; padding: 0.4rem; border-radius: 12px; background: rgb(18 22 30 / 0.95); }
  .rail-list button { padding: 0.25rem 0.6rem; border: 0; border-radius: 8px; background: none; color: white; text-align: left; font-size: 0.8rem; }
  .rail-list button.on { background: var(--gold); color: #1d1d1d; }


  /* Your hand, fanned; the action bar to its right. */
  .bottom { display: grid; grid-template-columns: minmax(0, 1fr); gap: 1rem; align-items: end; }
  .hand { display: grid; gap: 0.3rem; min-width: 0; }
  .hand-head { display: flex; align-items: center; gap: 0.8rem; flex-wrap: wrap; }
  .hand-label small { margin-left: 0.35rem; font-size: 0.7rem; font-weight: 600; letter-spacing: 0; text-transform: none; }
  /* Craft hand: a gold button with a little deck that fans on hover and
     riffles while it works; a sheen runs over it now and then. */
  .craft {
    position: relative; overflow: hidden; display: inline-flex; align-items: center; gap: 0.55rem;
    padding: 0.42rem 1rem 0.42rem 0.7rem; border: 0; border-radius: 999px;
    background: linear-gradient(180deg, #f8d775, #e2b13f 60%, #c8952c); color: #2b1d05;
    font-weight: 900; font-size: 0.82rem; letter-spacing: 0.06em; text-transform: uppercase;
    box-shadow: inset 0 1px 0 rgb(255 255 255 / 0.6), inset 0 -3px 0 rgb(0 0 0 / 0.18), 0 6px 16px -6px rgb(200 149 44 / 0.8);
    transition: transform 0.15s ease, filter 0.15s ease;
  }
  .craft::after {
    content: ''; position: absolute; inset: 0; pointer-events: none;
    background: linear-gradient(105deg, transparent 35%, rgb(255 255 255 / 0.65) 50%, transparent 65%);
    transform: translateX(-120%); animation: sheen 3.6s ease-in-out infinite;
  }
  @keyframes sheen { 0%, 70% { transform: translateX(-120%); } 100% { transform: translateX(120%); } }
  .craft:hover:not(:disabled) { transform: translateY(-1px); filter: brightness(1.05); }
  .craft:disabled { filter: grayscale(0.7); opacity: 0.55; }
  .craft:disabled::after { animation: none; }
  .minideck { position: relative; width: 1.15rem; height: 1.3rem; }
  .minideck i {
    position: absolute; inset: 0; border-radius: 3px; border: 1.5px solid #fffdf7;
    background: repeating-linear-gradient(45deg, rgb(255 255 255 / 0.18) 0 2px, transparent 2px 4px), #23406e;
    transform-origin: 50% 110%; transition: transform 0.2s ease;
  }
  .craft:hover:not(:disabled) .minideck i:nth-child(1) { transform: rotate(-16deg); }
  .craft:hover:not(:disabled) .minideck i:nth-child(3) { transform: rotate(16deg); }
  .craft.going .minideck i:nth-child(1) { animation: riffle 0.42s ease-in-out infinite; }
  .craft.going .minideck i:nth-child(2) { animation: riffle 0.42s ease-in-out infinite 0.14s; }
  .craft.going .minideck i:nth-child(3) { animation: riffle 0.42s ease-in-out infinite 0.28s; }
  @keyframes riffle { 0%, 100% { transform: translateX(0) rotate(0); } 50% { transform: translateX(-0.45rem) rotate(-10deg) translateY(-0.15rem); } }
  .hand-label { font-size: 0.72rem; font-weight: 800; letter-spacing: 0.1em; text-transform: uppercase; color: var(--muted); }
  .hand-label b { color: var(--text); }
  /* Room above for a lifted card and around for the shadows: the fan never
     scrolls nor clips. It opens at most 28° whatever the number of cards. */
  .fan { display: flex; align-items: flex-end; justify-content: center; padding: 2.6rem 1.5rem 1.6rem; }
  .fan .held-slot {
    --step: min(4deg, calc(28deg / max(var(--n) - 1, 1)));
    position: relative; flex: none; display: grid; justify-items: center;
    margin-left: calc(-1 * var(--ov, 26px)); transform-origin: 50% 120%;
    transform: rotate(calc((var(--i) - (var(--n) - 1) / 2) * var(--step)));
    /* the fan re-lays out (fewer or more cards) by gliding, not jumping */
    transition: transform 0.28s cubic-bezier(0.2, 0.8, 0.3, 1), margin-left 0.28s cubic-bezier(0.2, 0.8, 0.3, 1);
  }
  .fan .held-slot:first-child { margin-left: 0; }
  .fan .held-slot:hover, .fan .held-slot:focus-within { z-index: 3; transform: translateY(-1.1rem) rotate(0deg) scale(1.04); }
  .fan .card:focus-visible { outline: none; }
  /* Held: raised a little, ringed in gold, like video poker's HOLD. */
  .fan .held-slot.held { transform: translateY(-0.7rem) rotate(calc((var(--i) - (var(--n) - 1) / 2) * var(--step))); }
  .held-slot.held .card { box-shadow: 0 0 0 3px var(--gold), 0 0 18px color-mix(in oklab, var(--gold) 55%, transparent), 0 10px 20px -10px rgb(0 0 0 / 0.5); }
  .hold {
    position: absolute; bottom: -0.75rem; z-index: 2; padding: 0.12rem 0.6rem; border: 0; border-radius: 999px;
    background: rgb(18 22 30 / 0.88); color: rgb(255 255 255 / 0.8); font-size: 0.62rem; font-weight: 900; letter-spacing: 0.12em;
    opacity: 0.6; transition: opacity 0.15s ease, background 0.15s ease;
  }
  .held-slot:hover .hold, .hold:focus-visible, .hold[aria-pressed='true'] { opacity: 1; }
  .hold[aria-pressed='true'] { background: var(--gold); color: #1d1d1d; }
  .own { position: absolute; bottom: -0.6rem; z-index: 2; display: grid; place-items: center; width: 1.3rem; height: 1.3rem; border-radius: 999px; background: rgb(18 22 30 / 0.8); color: white; font-size: 0.7rem; opacity: 0; transition: opacity 0.15s ease; }
  .held-slot:hover .own { opacity: 1; }
  /* Thrown: down and away, one after the other. */
  /* Thrown: it falls away and folds its place to nothing as it goes, so its
     neighbours close the gap smoothly and nothing jumps when it is removed. */
  /* Thrown: flung up off the hand, spinning a little, and gone. Its slot
     stays where it is: nothing else moves, and a new card is dealt into that
     same slot. (Down instead: a positive translateY.) */
  .fan .held-slot.toss { z-index: 5; animation: throw-away 0.48s cubic-bezier(0.4, 0, 0.9, 0.5) forwards; animation-delay: calc(var(--t, 0) * 40ms); }
  @keyframes throw-away {
    to { transform: translateY(-16rem) rotate(var(--spin, 16deg)) scale(0.85); opacity: 0; }
  }
  .held-slot.toss .hold, .held-slot.toss .own { display: none; }
  /* Dealt: it slides DOWN into its place face down, then turns over once,
     one card after the other. The back is drawn over the face until the card
     is edge-on, halfway through the turn. */
  .held-slot.flip .card {
    animation: deal-drop 0.34s cubic-bezier(0.2, 0.8, 0.3, 1) backwards, deal-turn 0.36s ease-in-out 0.34s backwards;
    animation-delay: calc(var(--d) * 120ms + 120ms), calc(var(--d) * 120ms + 460ms);
  }
  .held-slot.flip .card::after {
    content: ''; position: absolute; inset: 0; border-radius: inherit; pointer-events: none;
    background: repeating-linear-gradient(45deg, rgb(255 255 255 / 0.12) 0 6px, transparent 6px 12px), linear-gradient(160deg, #23406e, #142645);
    animation: back-off 0.36s linear forwards; animation-delay: calc(var(--d) * 120ms + 460ms);
  }
  @keyframes deal-drop {
    from { opacity: 0; transform: perspective(700px) translateY(-4rem) rotateY(180deg); }
    to { opacity: 1; transform: perspective(700px) rotateY(180deg); }
  }
  @keyframes deal-turn {
    from { transform: perspective(700px) rotateY(180deg); }
    to { transform: perspective(700px) rotateY(0deg); }
  }
  @keyframes back-off { 0%, 49% { opacity: 1; } 50%, 100% { opacity: 0; } }
  .card.back small { font-size: 0.6rem; font-weight: 600; line-height: 1.25; opacity: 0.8; }
  .card.back {
    align-items: center; justify-content: center; padding: 0.6rem; color: white; font-weight: 700; font-size: 0.8rem; text-align: center;
    background: repeating-linear-gradient(45deg, rgb(255 255 255 / 0.12) 0 6px, transparent 6px 12px), linear-gradient(160deg, #23406e, #142645);
    border: 3px solid #fffdf7;
  }
  .plus { font-size: 1.8rem; line-height: 1; }

  /* The bet's panel, under the picked card, with an arrow pointing at it. */
  .act-pop {
    position: absolute; z-index: 9; width: 22rem; max-width: calc(100% - 16px);
    display: grid; gap: 0.55rem; padding: 0.85rem 0.95rem; border-radius: 16px;
    background: rgb(18 22 30 / 0.96); color: white;
    box-shadow: 0 0 0 1px color-mix(in oklab, var(--gold) 50%, transparent), 0 22px 44px -14px rgb(0 0 0 / 0.7);
  }
  .act-pop::before {
    content: ''; position: absolute; top: -7px; left: calc(var(--arrow) - 7px); width: 14px; height: 14px;
    background: rgb(18 22 30 / 0.96); transform: rotate(45deg);
    box-shadow: -1px -1px 0 0 color-mix(in oklab, var(--gold) 50%, transparent);
  }
  .read {
    display: inline-flex; align-items: center; gap: 0.4rem; padding: 0.4rem 0.85rem; border: 1px solid rgb(255 255 255 / 0.25);
    border-radius: 10px; background: rgb(255 255 255 / 0.1); color: white; font-size: 0.85rem; font-weight: 700;
    transition: background 0.12s ease, transform 0.12s ease;
  }
  .read:hover { background: rgb(255 255 255 / 0.18); transform: translateY(-1px); }
  .x { padding: 0.2rem 0.45rem; border: 0; border-radius: 8px; background: none; color: rgb(255 255 255 / 0.6); }
  .x:hover { color: white; background: rgb(255 255 255 / 0.1); }
  /* Size: each option shows what it costs, in chips. */
  .seg.sizes { border-radius: 14px; }
  .seg button.size { display: inline-flex; align-items: center; gap: 0.45rem; padding: 0.3rem 0.75rem 0.3rem 0.5rem; border-radius: 12px; }
  .act-head { display: flex; align-items: center; gap: 0.5rem; }
  .act-title { flex: 1; min-width: 0; font-family: var(--font-display); font-size: 1.1rem; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .act-row { display: flex; align-items: center; gap: 0.5rem; font-size: 0.8rem; }
  .act-row > span { width: 4.2rem; flex: none; color: rgb(255 255 255 / 0.6); font-weight: 700; font-size: 0.7rem; text-transform: uppercase; letter-spacing: 0.06em; }
  .act-row em { font-style: normal; }
  /* The owners: a multi-select menu, the same list as the seats. */
  .owners-pick { position: relative; flex: 1; min-width: 0; }
  .owners-btn {
    display: flex; align-items: center; gap: 0.4rem; width: 100%; padding: 0.3rem 0.55rem;
    border: 1px solid rgb(255 255 255 / 0.2); border-radius: 8px; background: rgb(255 255 255 / 0.08); color: white; font-size: 0.8rem; text-align: left;
  }
  .owners-btn.hint { color: var(--gold); border-color: color-mix(in oklab, var(--gold) 45%, transparent); }
  .owners-names { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .caret { opacity: 0.7; }
  .owners-menu {
    position: absolute; z-index: 3; top: calc(100% + 0.3rem); left: 0; right: 0; max-height: 14rem; overflow-y: auto;
    margin: 0; padding: 0.3rem; list-style: none; border-radius: 10px; background: rgb(28 33 44 / 0.98);
    box-shadow: 0 0 0 1px rgb(255 255 255 / 0.12), 0 14px 30px -10px rgb(0 0 0 / 0.7);
  }
  .owners-menu button { display: flex; align-items: center; gap: 0.5rem; width: 100%; padding: 0.3rem 0.4rem; border: 0; border-radius: 7px; background: none; color: white; font-size: 0.82rem; text-align: left; }
  .owners-menu button:hover { background: rgb(255 255 255 / 0.08); }
  .owners-menu button.on { background: color-mix(in oklab, var(--gold) 18%, transparent); }
  .owners-menu button.some { background: color-mix(in oklab, var(--gold) 8%, transparent); }
  .o-head { padding: 0.45rem 0.4rem 0.15rem; font-size: 0.62rem; font-weight: 800; letter-spacing: 0.12em; text-transform: uppercase; color: rgb(255 255 255 / 0.5); }
  .o-head:not(:first-child) { margin-top: 0.25rem; border-top: 1px solid rgb(255 255 255 / 0.1); padding-top: 0.5rem; }
  .o-av.team { background: rgb(255 255 255 / 0.12); font-size: 0.7rem; }
  .o-name em { margin-left: 0.35rem; font-style: normal; font-size: 0.72rem; color: rgb(255 255 255 / 0.55); }
  .o-av { display: grid; place-items: center; flex: none; width: 1.4rem; height: 1.4rem; border-radius: 999px; background: oklch(0.72 0.13 var(--hue, 250)); color: oklch(0.22 0.05 var(--hue, 250)); font-size: 0.68rem; font-weight: 800; }
  .o-name { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .o-check { width: 1rem; color: var(--gold); font-weight: 900; text-align: center; }
  .act-row select { flex: 1; padding: 0.2rem 0.4rem; border: 1px solid rgb(255 255 255 / 0.2); border-radius: 8px; background: rgb(255 255 255 / 0.08); color: white; }
  .act-row select option { color: initial; }
  .seg { display: inline-flex; gap: 0.15rem; padding: 0.15rem; border-radius: 999px; background: rgb(255 255 255 / 0.08); }
  .seg button { padding: 0.15rem 0.6rem; border: 0; border-radius: 999px; background: none; color: rgb(255 255 255 / 0.7); font-size: 0.75rem; font-weight: 700; }
  .seg button.on { background: white; color: #1d1d1d; }
  .act-btns { display: grid; grid-template-columns: 1fr 1.6fr; gap: 0.5rem; margin-top: 0.2rem; }

  /* Narrow: the seats line up above the felt; the action bar goes under. */
  @container (max-width: 48rem) {
    .bottom { grid-template-columns: 1fr; }
    .arena { width: 100%; padding: 0; min-height: 0; aspect-ratio: auto; display: flex; flex-direction: column-reverse; gap: 0.7rem; }
    .seats { position: static; display: flex; gap: 0.4rem; overflow-x: auto; padding: 0.8rem 1rem 0.4rem 0.2rem; pointer-events: auto; }
    .seat { position: relative; left: auto; top: auto; transform: none; flex: none; }
    .choosing .seat:not(.more):hover { transform: scale(1.04); }
    .felt { border-radius: 36px; padding: 1.4rem 1rem 2.4rem; }
    .felt::before { border-radius: 28px; }
    .card, .slot { width: 6rem; }
  }
  /* A phone held upright, as poker apps draw it: the table an upright oval,
     the seats around its rail (you at the bottom), the pots and the cards in
     the middle, smaller, and the bet as a sheet at the bottom of the screen. */
  .level .short, .b-short { display: none; }
  /* A phone: the chips and the team on one row (the felt's plaque already
     says it is the betting table), the cycle's two short pills under it. */
  @media (max-width: 720px) {
    .brand { flex: 1 0 100%; justify-content: center; margin-right: 0; font-size: 1.2rem; }
    .b-long { display: none; }
    .b-short { display: inline; }
    .hud { flex-wrap: wrap; justify-content: center; gap: 0.4rem 0.5rem; }
    .level { padding: 0.25rem 0.6rem; font-size: 0.82rem; }
    .level .long { display: none; }
    .level .short { display: inline; }
    .arena { display: block; width: 100%; aspect-ratio: 0.64; min-height: 0; max-height: none; padding: 2.4rem 1.5rem; }
    .seats { position: absolute; inset: 0; display: block; overflow: visible; padding: 0; pointer-events: none; }
    /* The ring a little narrower than the rail, so the side seats stay on screen. */
    .seat { position: absolute; left: calc(50% + (var(--x) - 50%) * 0.86); top: var(--y); transform: translate(-50%, -50%); flex-direction: column; gap: 0.1rem; padding: 0.2rem; border-radius: 14px; }
    .choosing .seat:not(.more):hover { transform: translate(-50%, -50%) scale(1.06); }
    .seat.hero { padding-right: 0.2rem; }
    .av { width: 1.85rem; height: 1.85rem; font-size: 0.78rem; }
    .hero .av { width: 2.2rem; height: 2.2rem; }
    .plate { text-align: center; }
    .plate b { max-width: 4.4rem; overflow: hidden; text-overflow: ellipsis; font-size: 0.62rem; }
    .plate small { display: none; }
    .dealer { left: auto; right: -0.2rem; top: -0.2rem; }
    .stack { right: -0.7rem; bottom: 1rem; }
    .felt { border-radius: 999px; border-width: 10px; padding: 3.2rem 0.9rem; gap: 0.7rem; }
    .felt::before { border-radius: 999px; inset: 0.8rem; }
    .plaque { font-size: 0.66rem; padding: 0.22rem 0.8rem; }
    .pots { gap: 0.4rem; }
    .pot { min-width: 0; max-width: 7.4rem; padding: 0.3rem 0.5rem 0.4rem; }
    .pot-label { font-size: 0.58rem; text-align: center; }
    .board { gap: 0.4rem; }
    .card, .slot { width: 4.5rem; border-radius: 8px; }
    .board .card .ttl { font-size: 0.66rem; -webkit-line-clamp: 4; line-clamp: 4; }
    .board .card .meta { display: none; }
    .felt-hint { font-size: 0.7rem; max-width: 13rem; }
    .act-pop {
      position: fixed; z-index: var(--z-float); left: 0.5rem; right: 0.5rem; bottom: calc(0.5rem + var(--safe-b));
      width: auto; max-width: none; max-height: 72dvh; overflow-y: auto;
    }
    .act-pop::before { display: none; }
  }
  @media (prefers-reduced-motion: reduce) {
    .card, .seat, .pile, .held-slot { transition: none; }
    .fan .held-slot { transition: none; }
    .held-slot.toss, .held-slot.flip .card, .held-slot.flip .card::after, .craft::after, .craft.going .minideck i { animation: none; }
  }
</style>
