<script lang="ts">
  // The team's moment in its cycle, around the whole screen: in its last days
  // (the team's "about to end", Settings → Teams) the edges darken and
  // breathe; in the cooldown a still, frosted one rests there. Nothing in
  // between. It never takes a click. When the cooldown begins, each person
  // sees the Super Cut scene once (SuperCutScene). Under `vite dev` the demo
  // bubble can force the phase and play the scene again (lib/cycleDev).
  import type { Team } from '../lib/api';
  import { cycleNow, cyclePhase, endedCycle } from '../lib/cycle';
  import { cycleDev } from '../lib/cycleDev.svelte';
  import SuperCutScene from './SuperCutScene.svelte';

  /** `inView`: the team is the one in view. In "All teams" it is not, and
   *  only what the demo bubble forces shows. */
  let { team, inView = true }: { team: Team; inView?: boolean } = $props();

  // Minutes are enough: phases move by days.
  let now = $state(new Date());
  $effect(() => {
    const tick = setInterval(() => (now = new Date()), 60_000);
    return () => clearInterval(tick);
  });

  const c = $derived(cycleNow(team.cycle_start, team.cycle_weeks, team.cooldown_weeks, now));
  const forced = $derived(import.meta.env.DEV ? cycleDev.phase : '');
  const phase = $derived(forced || (inView ? cyclePhase(c, team.ending_days ?? 3, now) : null));
  const ended = $derived(inView ? endedCycle(c) : null);
  // A replay shows the last cycle that ended (or 1, before any did).
  const lastEnded = $derived(Math.max(1, ended ?? (c ? c.number - 1 : 1)));
  const replaying = $derived(import.meta.env.DEV && cycleDev.play > 0);
</script>

{#if phase === 'ending' || phase === 'cooldown'}
  <div class="frame {phase}" aria-hidden="true"></div>
{/if}
{#if replaying}
  {#key cycleDev.play}
    <SuperCutScene {team} cycle={lastEnded} cooldownWeeks={team.cooldown_weeks ?? 2} replay={cycleDev.replay} />
  {/key}
{:else if ended && c}
  {#key `${team.id}:${ended}`}
    <SuperCutScene {team} cycle={ended} cooldownWeeks={c.weeks} />
  {/key}
{/if}

<style>
  .frame {
    position: fixed;
    inset: 0;
    z-index: calc(var(--z-drawer) + 1);
    pointer-events: none;
    border-radius: 0;
  }
  /* About to end: the edges darken, closing in, and breathe. */
  .frame.ending {
    background: radial-gradient(ellipse at center, transparent 58%, rgb(0 0 0 / 0.22) 80%, rgb(0 0 0 / 0.5) 100%);
    animation: ending 4.5s ease-in-out infinite;
  }
  @keyframes ending {
    0%, 100% { opacity: 0.6; }
    50% { opacity: 1; }
  }
  /* Cooldown: cool and still, frost at the edges. */
  .frame.cooldown {
    --edge: 125 211 252;
    box-shadow:
      inset 0 0 0 1.5px rgb(var(--edge) / 0.55),
      inset 0 0 36px 6px rgb(var(--edge) / 0.22),
      inset 0 0 140px 24px rgb(165 180 252 / 0.12);
  }
  @media (prefers-reduced-motion: reduce) {
    .frame.ending { animation: none; opacity: 0.75; }
  }
</style>
