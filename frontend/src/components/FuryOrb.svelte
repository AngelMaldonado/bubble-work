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
  import { Portal, Tooltip } from '@skeletonlabs/skeleton-svelte';
  import Icon from './Icon.svelte';
  import FuryFlames from './FuryFlames.svelte';
  import { api, type FuryLevel, type FuryPreview, type WatcherNote } from '../lib/api';
  import { TEAM_FEATURES } from '../lib/features';
  import { furyIcon } from '../lib/icons';
  import { resource } from '../lib/resource.svelte';
  import { t } from '../lib/i18n';
  import { hudRow } from '../lib/viewport.svelte';

  let { onopen }: { onopen: (it: { kind: string; id: string; workspace: string; seq?: number }) => void } = $props();

  let open = $state(false);
  // On a phone the orb sits in the HUD's row, which cuts whatever sticks out
  // of it: the list leaves for the body and opens as a sheet over the row.
  let fanEl = $state<HTMLElement | null>(null);

  // The placeholder follows the same rollout marker as Settings → Features.
  const upcoming = TEAM_FEATURES.find((f) => f.key === 'fury')?.upcoming;
  const fury = upcoming ? undefined : resource(() => api.myFury(), {
    watch: ['threads', 'bubbles', 'features', 'fury_rules'],
    debounce: 400,
    every: 60_000,
  });
  const on = $derived(fury?.data?.on ?? false);
  const level = $derived<FuryLevel | null>(fury?.data?.level ?? null);
  const items = $derived<FuryPreview['items']>(fury?.data?.items ?? []);
  // The Watcher's factor over the rules, and why (internal/watcher).
  const watcher = $derived<WatcherNote | null>(fury?.data?.watcher ?? null);

  const LIGHT = ['green light', 'yellow light', 'red light', 'flashing red light'];
  const lvl = $derived(level?.level ?? 0);
  const say = $derived(
    `${t('AI {name}', { name: level?.name ?? 'Zen' })} · ${t(LIGHT[lvl])}` + (items.length ? t(' · {n} in trouble', { n: items.length }) : t(' · nothing of yours in trouble')) +
      (watcher ? ` · ${t('the Watcher {factor}: {reason}', { factor: watcher.factor > 0 ? '+1' : '−1', reason: watcher.reason })}` : ''),
  );
  const firstCited = $derived(watcher?.threads[0]);
</script>

{#if upcoming}
  <Tooltip positioning={{ placement: 'top' }} openDelay={120} closeDelay={60}>
    <Tooltip.Trigger>
      {#snippet element(attributes: Record<string, unknown>)}
        <button {...attributes} type="button" class="box upcoming" aria-disabled="true" aria-label={t('AI Fury')}>
          <Icon of={furyIcon(2)} clay size="44px" />
        </button>
      {/snippet}
    </Tooltip.Trigger>
    <Portal>
      <Tooltip.Positioner><Tooltip.Content>{t('Coming soon')}</Tooltip.Content></Tooltip.Positioner>
    </Portal>
  </Tooltip>
{:else if on}
  <!-- svelte-ignore a11y_no_static_element_interactions -->
  <div class="orb" class:open onmouseenter={() => (open = true)} onmouseleave={() => (open = false)}
    onfocusin={() => (open = true)} onfocusout={(e) => { const to = e.relatedTarget as Node | null; if (!(e.currentTarget as HTMLElement).contains(to) && !fanEl?.contains(to)) open = false; }}>
    {#if hudRow.on}<Portal>{@render fan()}</Portal>{:else}{@render fan()}{/if}

    <button class="box lv{lvl}" aria-expanded={open} aria-label={say} title={say} onclick={() => (open = !open)}>
      {#if lvl === 3}<FuryFlames from={8} to={92} place="around" size={20} />{/if}
      <span class="head"><Icon of={furyIcon(lvl)} tint size="44px" /></span>
      {#if items.length}<span class="count lv{lvl}">{items.length}</span>{/if}
    </button>
  </div>
{/if}

{#snippet fan()}
    <div class="fan" class:shown={open} class:sheet={hudRow.on} bind:this={fanEl} aria-label={t('Your work with fury')}>
      <div class="head-row" class:fury-fire={lvl === 3}>
        {#if lvl === 3}<FuryFlames from={10} to={92} place="inside" size={26} opacity={0.5} />{/if}
        <b>{t('AI {name}', { name: level?.name ?? 'Zen' })}</b><span class="faint">· {t(LIGHT[lvl])}</span>
      </div>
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
{/snippet}

<style>
  .orb { position: relative; display: flex; flex-direction: column; align-items: flex-start; }
  .fan {
    position: absolute; left: 0; bottom: 100%;
    display: flex; flex-direction: column-reverse; align-items: flex-start; gap: 0.35rem;
    padding: 0.35rem 3rem 0.5rem 0;
    opacity: 0; pointer-events: none; transform: translateY(6px);
    transition: opacity 0.16s ease, transform 0.16s cubic-bezier(0.2, 0.8, 0.3, 1);
  }
  .fan.shown { opacity: 1; pointer-events: auto; transform: none; }
  /* A phone: a sheet over the HUD's row, across the screen. */
  .fan.sheet {
    position: fixed; left: 0.5rem; right: 0.5rem; z-index: var(--z-float);
    bottom: calc(0.75rem + var(--safe-b) + var(--hud-size) + 12px + 0.5rem);
    align-items: stretch; padding: 0;
  }
  .fan.sheet :is(.head-row, .row, .empty) { min-width: 0; max-width: none; }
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
  .box.upcoming { opacity: 0.65; cursor: not-allowed; }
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
