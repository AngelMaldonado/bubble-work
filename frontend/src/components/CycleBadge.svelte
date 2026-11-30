<script lang="ts">
  // The team's cycle, in the HUD: the week it is in, as a 3D number, inside a
  // ring that fills as the period goes. A cycle's numbers (1–8) are warm; a
  // cooldown's (1–2) are frosted. The tooltip says the rest; a click opens Flow
  // for whoever can see it. Computed here from the team's settings
  // (lib/cycle.ts), the same arithmetic as the server's.
  import { Portal, Tooltip } from '@skeletonlabs/skeleton-svelte';
  import Icon from './Icon.svelte';
  import type { IconName } from '../lib/icons';
  import { cycleNow } from '../lib/cycle';
  import type { Team } from '../lib/api';
  import { i18n, t } from '../lib/i18n';

  let { team, onopen }: { team: Team; onopen?: () => void } = $props();

  // Minutes are enough: the ring moves by days.
  let now = $state(new Date());
  $effect(() => {
    const tick = setInterval(() => (now = new Date()), 60_000);
    return () => clearInterval(tick);
  });

  const c = $derived(cycleNow(team.cycle_start, team.cycle_weeks, team.cooldown_weeks, now));
  const icon = $derived(c ? (`${c.kind}-${Math.min(c.kind === 'cycle' ? 8 : 2, c.week)}` as IconName) : null);

  const R = 22.5;
  const LEN = 2 * Math.PI * R;
  const day = (d: Date) => d.toLocaleDateString(i18n.lang, { day: 'numeric', month: 'short', timeZone: 'UTC' });
  const said = $derived(
    !c
      ? ''
      : (c.kind === 'cycle' ? t('{team} · cycle {n}', { team: team.name, n: c.number }) : t('{team} · cooldown after cycle {n}', { team: team.name, n: c.number })) +
        ' · ' + t('week {week} of {weeks}', { week: c.week, weeks: c.weeks }) +
        ' · ' + (c.daysLeft === 1 ? t('1 day left') : t('{n} days left', { n: c.daysLeft })) +
        ` (${t('ends {day}', { day: day(new Date(c.end.getTime() - 1)) })})`,
  );
</script>

{#if c && icon}
  <Tooltip positioning={{ placement: 'top' }} openDelay={120} closeDelay={60}>
    <Tooltip.Trigger>
      {#snippet element(attributes: Record<string, unknown>)}
        <button class="float-btn cycle-badge {c.kind}" {...attributes} aria-label={said} disabled={!onopen}
          onclick={() => onopen?.()}>
          <svg class="ring" viewBox="0 0 50 50" aria-hidden="true">
            <circle class="track" cx="25" cy="25" r={R} />
            <circle class="fill" cx="25" cy="25" r={R} stroke-dasharray={LEN} stroke-dashoffset={LEN * (1 - c.progress)} />
          </svg>
          <Icon of={icon} size="1.55rem" tint />
        </button>
      {/snippet}
    </Tooltip.Trigger>
    <Portal>
      <Tooltip.Positioner><Tooltip.Content>{said}</Tooltip.Content></Tooltip.Positioner>
    </Portal>
  </Tooltip>
{/if}

<style>
  /* Relative only to hold the ring; `bottom: auto` undoes the fixed buttons'
     offset, which a positioned button would otherwise take and sit 1rem
     higher than its row. */
  .cycle-badge { position: relative; bottom: auto; overflow: hidden; outline: none; }
  .cycle-badge:focus-visible { box-shadow: 0 0 0 2px var(--accent), 0 6px 20px rgb(0 0 0 / 0.18); }
  .cycle-badge:disabled { cursor: default; }
  .cycle-badge:disabled:hover { transform: none; }
  /* The ring runs inside the button's own edge: it starts at twelve o'clock
     and fills clockwise as the period goes. Nothing draws outside the circle. */
  .ring { position: absolute; inset: 0; width: 100%; height: 100%; transform: rotate(-90deg); pointer-events: none; border: 0; outline: none; }
  .ring circle { fill: none; stroke-width: 3; }
  .track { stroke: color-mix(in oklab, var(--line) 80%, transparent); }
  .fill { stroke-linecap: round; transition: stroke-dashoffset 0.6s ease; }
  .cycle .fill { stroke: #f2551f; }
  .cooldown .fill { stroke: #5aa9e6; }
  @media (prefers-reduced-motion: reduce) { .fill { transition: none; } }
</style>
