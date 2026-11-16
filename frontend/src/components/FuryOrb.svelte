<script lang="ts">
  // The AI's mood about YOUR work, next to the brain: the robot head at the
  // most serious level of what is yours (threads assigned to you and bubbles
  // you answer for). It is the same the traffic light on your desk will show.
  //
  // On hover it opens upwards, like the brain: what of yours is in trouble,
  // with its reasons; a click opens the thread or the board. With fury turned
  // off in the department it is not drawn.
  //
  // It is recomputed when a thread or a bubble changes (the PocketBase stream)
  // and every minute, because fury also changes on its own with time: overdue.
  import { onDestroy } from 'svelte';
  import Icon from './Icon.svelte';
  import FuryFlames from './FuryFlames.svelte';
  import { api, type FuryLevel, type FuryPreview, type LeadSummary, type MemberWrapUp, type WatcherNote } from '../lib/api';
  import WrapUpDialog from './WrapUpDialog.svelte';
  import { teams } from '../lib/teams.svelte';
  import { ago, span } from '../lib/when';
  import { i18n } from '../lib/i18n';
  import { furyIcon } from '../lib/icons';
  import { live } from '../lib/live.svelte';
  import { t } from '../lib/i18n';

  let { onopen }: { onopen: (it: { kind: string; id: string; workspace: string; seq?: number }) => void } = $props();

  let on = $state(false);
  let level = $state<FuryLevel | null>(null);
  let items = $state<FuryPreview['items']>([]);
  let open = $state(false);
  // The Watcher's factor over the rules, and why (internal/watcher).
  let watcher = $state<WatcherNote | null>(null);
  // For leads: the newest wrap-up of each team they lead.
  let leads = $state<LeadSummary[]>([]);
  let reading = $state(false);
  // My own wrap-up: what a click on the head opens, when there is one.
  let mine = $state<MemberWrapUp | null>(null);
  let readingMine = $state(false);
  const leadsSomething = $derived(teams.list.some((tm) => tm.role === 'lead'));
  let stopped = false;
  let gen = 0;

  async function load() {
    if (stopped) return;
    const turn = ++gen;
    try {
      const r = await api.myFury();
      if (stopped || turn !== gen) return;
      on = r.on;
      level = r.level;
      items = r.items;
      watcher = r.watcher ?? null;
      mine = (await api.watcherMe().catch(() => ({ message: null }))).message;
      if (leadsSomething) leads = (await api.watcherLeads().catch(() => ({ summaries: [] as LeadSummary[] }))).summaries;
    } catch {
      // No network: it stays as it was.
    }
  }
  load();
  let timer: ReturnType<typeof setTimeout> | undefined;
  const soon = () => { clearTimeout(timer); timer = setTimeout(load, 400); };
  const offs = ['threads', 'bubbles', 'features', 'fury_rules'].map((c) => live.watch(c, soon));
  const tick = setInterval(load, 60_000);
  onDestroy(() => { stopped = true; clearTimeout(timer); clearInterval(tick); offs.forEach((off) => off()); });

  const LIGHT = ['green light', 'yellow light', 'red light', 'flashing red light'];
  const lvl = $derived(level?.level ?? 0);
  const say = $derived(
    `${t('AI {name}', { name: level?.name ?? 'Zen' })} · ${t(LIGHT[lvl])}` + (items.length ? t(' · {n} in trouble', { n: items.length }) : t(' · nothing of yours in trouble')) +
      (watcher ? ` · ${t('the Watcher {factor}: {reason}', { factor: watcher.factor > 0 ? '+1' : '−1', reason: watcher.reason })}` : ''),
  );
  const firstCited = $derived(watcher?.threads[0]);
</script>

{#if readingMine && mine}
  <WrapUpDialog heading={t('Your wrap-up')} onclose={() => (readingMine = false)}
    items={[{ key: 'me', title: mine.teams.join(', '), when: span(mine.window_start, mine.window_end, i18n.lang), body: mine.body }]} />
{/if}

{#if reading}
  <WrapUpDialog heading={t('Team wrap-ups')} onclose={() => (reading = false)}
    items={leads.map((s) => ({ key: s.team, title: s.team_name, when: span(s.window_start, s.window_end, i18n.lang), body: s.body }))} />
{/if}

{#if on}
  <!-- svelte-ignore a11y_no_static_element_interactions -->
  <div class="orb" class:open onmouseenter={() => (open = true)} onmouseleave={() => (open = false)}
    onfocusin={() => (open = true)} onfocusout={(e) => { if (!(e.currentTarget as HTMLElement).contains(e.relatedTarget as Node)) open = false; }}>
    <div class="fan" aria-label={t('Your work with fury')}>
      <div class="head-row" class:fury-fire={lvl === 3}>
        {#if lvl === 3}<FuryFlames from={10} to={92} place="inside" size={26} opacity={0.5} />{/if}
        <b>{t('AI {name}', { name: level?.name ?? 'Zen' })}</b><span class="faint">· {t(LIGHT[lvl])}</span>
      </div>
      {#if mine}
        <button class="row watch" onclick={() => { open = false; readingMine = true; }}>
          <Icon of="eyes" tint size="1.6rem" />
          <span class="what">
            <span class="title">{t('Your wrap-up')}</span>
            <span class="why">{mine.teams.join(', ')} · {ago(mine.window_end)}</span>
          </span>
        </button>
      {/if}
      {#if leads.length}
        <button class="row watch" onclick={() => { open = false; reading = true; }}>
          <Icon of="book" tint size="1.6rem" />
          <span class="what">
            <span class="title">{t('Team wrap-ups')}</span>
            <span class="why">{leads.map((s) => s.team_name).join(', ')} · {ago(leads[0].window_end)}</span>
          </span>
        </button>
      {/if}
      {#if watcher}
        <!-- Why the Watcher moved the light: said to the person, with what it
             read. A click opens the first thread it cited. -->
        <button class="row watch" disabled={!firstCited} title={watcher.reason}
          onclick={() => { if (!firstCited) return; open = false; onopen({ kind: 'thread', id: '', workspace: firstCited.workspace, seq: firstCited.seq }); }}>
          <Icon of="eyes" tint size="1.6rem" />
          <span class="what">
            <span class="title">{watcher.factor > 0 ? t('The Watcher raised it one level') : t('The Watcher lowered it one level')}</span>
            <span class="why">{watcher.reason}{#if watcher.threads.length} · {watcher.threads.map((x) => `#${x.seq} ${x.name}`).join(', ')}{/if}</span>
          </span>
        </button>
      {/if}
      {#each items.slice(0, 8) as it (it.kind + it.id)}
        <button class="row" class:fury-fire={it.fury.level === 3} onclick={() => { open = false; onopen(it); }} title={it.name}>
          {#if it.fury.level === 3}<FuryFlames from={20} to={94} place="inside" size={26} opacity={0.5} />{/if}
          <Icon of={furyIcon(it.fury.level)} tint size="1.6rem" />
          <span class="what">
            <span class="title">{it.name}</span>
            <span class="why">{it.kind === 'bubble' ? t('bubble') : `#${it.seq}`} · {it.fury.reasons[0]?.text ?? ''}</span>
          </span>
        </button>
      {:else}
        <p class="empty">{t('Nothing of yours in trouble. The AI is calm.')}</p>
      {/each}
      {#if items.length > 8}<p class="empty">{t('and {n} more', { n: items.length - 8 })}</p>{/if}
    </div>

    <button class="box lv{lvl}" aria-expanded={open} aria-label={say} title={say} onclick={() => { if (mine) { open = false; readingMine = true; } else open = !open; }}>
      {#if lvl === 3}<FuryFlames from={8} to={92} place="around" size={20} />{/if}
      <span class="head"><Icon of={furyIcon(lvl)} tint size="44px" /></span>
      {#if items.length}<span class="count lv{lvl}">{items.length}</span>{/if}
    </button>
  </div>
{/if}

<style>
  .orb { position: relative; display: flex; flex-direction: column; align-items: flex-start; }
  .fan {
    position: absolute; left: 0; bottom: 100%;
    display: flex; flex-direction: column-reverse; align-items: flex-start; gap: 0.35rem;
    padding: 0.35rem 3rem 0.5rem 0;
    opacity: 0; pointer-events: none; transform: translateY(6px);
    transition: opacity 0.16s ease, transform 0.16s cubic-bezier(0.2, 0.8, 0.3, 1);
  }
  .orb.open .fan { opacity: 1; pointer-events: auto; transform: none; }
  .head-row, .row, .empty {
    display: flex; align-items: center; gap: 0.5rem;
    /* Wide enough that a thread's name and its reason read without being cut
       at once; narrower only when the screen is. */
    min-width: min(20rem, calc(100dvw - 8rem));
    max-width: min(28rem, calc(100dvw - 8rem));
    box-sizing: border-box;
    padding: 0.35rem 0.75rem; border: 1px solid var(--line); border-radius: 999px;
    background: var(--surface-solid); box-shadow: 0 6px 20px rgb(0 0 0 / 0.18);
    color: inherit; font-size: 0.8rem; white-space: nowrap;
  }
  .empty { white-space: normal; border-radius: 14px; color: var(--muted); margin: 0; }
  .row, .head-row { position: relative; overflow: hidden; }
  .row:global(.fury-fire) .why, .head-row:global(.fury-fire) .faint { color: rgb(255 255 255 / 0.85); }
  .row { padding: 0.25rem 0.85rem 0.25rem 0.4rem; text-align: left; cursor: pointer; transition: transform 0.15s ease, background 0.15s ease; }
  .row:hover { background: color-mix(in oklab, var(--accent) 12%, var(--surface-solid)); transform: translateX(2px); }
  .what { display: grid; min-width: 0; line-height: 1.2; }
  .title { overflow: hidden; text-overflow: ellipsis; font-weight: 600; }
  .why { overflow: hidden; text-overflow: ellipsis; color: var(--muted); font-size: 0.74rem; }
  /* The Watcher's reason is a sentence: it wraps instead of being cut. */
  .row.watch { white-space: normal; border-radius: 14px; }
  .row.watch .why { white-space: normal; }
  .row.watch:disabled { cursor: default; transform: none; }

  .box {
    position: relative; display: grid; place-items: center;
    width: 56px; height: 56px; border: none; border-radius: 999px;
    background: transparent; cursor: pointer;
  }
  .head { display: inline-grid; filter: drop-shadow(0 8px 12px rgb(11 18 32 / 0.22)); transition: transform 0.18s cubic-bezier(0.2, 0.8, 0.3, 1); }
  .orb.open .head { transform: scale(1.1) translateY(-2px); }
  /* Unleashed: flames (FuryFlames) around the head, without moving it. */

  .head { position: relative; z-index: 1; }
  .box:focus-visible { outline: 2px solid var(--accent); outline-offset: 2px; }
  .count {
    position: absolute; z-index: 2; top: 0; right: 0;
    min-width: 18px; height: 18px; padding: 0 3px; box-sizing: border-box;
    display: grid; place-content: center; border-radius: 9999px;
    color: #fff; font-size: 0.66rem; font-weight: 700; line-height: 1;
  }
  .count.lv1 { background: #d97706; }
  .count.lv2, .count.lv3 { background: #dc2626; }
  @media (prefers-reduced-motion: reduce) {
    .fan, .head, .row { transition: opacity 0.16s ease; }
    .orb.open .head { transform: none; }
  }
</style>
