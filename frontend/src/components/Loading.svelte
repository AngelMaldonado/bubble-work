<script lang="ts">
  // Waiting, drawn as the product's bubble turning: bands drift across the
  // sphere under a light that stays put (so it reads as a ball rotating, not a
  // disc spinning), an iridescent film slides over it, and two small bubbles
  // orbit it in 3D, passing behind and in front. Compact (inline, ~18 px)
  // keeps the turning ball alone. CSS only; still with reduced motion.
  import { t } from '../lib/i18n';
  let { compact = false, viewport = false, size, label = t('Loading') }: { compact?: boolean; viewport?: boolean; size?: number; label?: string } = $props();
  const s = $derived(size ?? (compact ? 18 : 56));
  // The orbits need room around the ball; under ~32 px they would be specks.
  const orbits = $derived(s >= 32);
</script>

<span class="loading-logo" class:compact class:viewport role="status" aria-label={label} aria-busy="true">
  <span class="bub" class:orbits style="--s: {s}px" aria-hidden="true">
    {#if orbits}<span class="glow"></span>{/if}
    <span class="space">
      <span class="ball">
        <span class="bands"></span>
        <span class="film"></span>
        <span class="shade"></span>
        <span class="spec"></span>
      </span>
      {#if orbits}
        <span class="orbit o1"><span class="sat"></span></span>
        <span class="orbit o2"><span class="sat"></span></span>
      {/if}
    </span>
  </span>
  <span class="sr-only">{label}</span>
</span>

<style>
  .loading-logo { display: grid; place-items: center; width: 100%; height: 100%; min-height: 10rem; flex: 1; }
  .loading-logo.viewport { height: 100dvh; min-height: 100dvh; }
  .loading-logo.compact { display: inline-grid; width: auto; height: auto; min-height: 0; flex: none; vertical-align: middle; }

  .bub { position: relative; display: block; width: var(--s); height: var(--s); flex: none; }
  /* With orbits the box grows, so they are not clipped by a parent. */
  .bub.orbits { width: calc(var(--s) * 1.9); height: calc(var(--s) * 1.5); }
  .space {
    position: absolute; inset: 0; display: grid; place-items: center;
    transform-style: preserve-3d; perspective: calc(var(--s) * 6);
    animation: bub-bob 3.2s ease-in-out infinite;
  }

  .ball {
    position: relative; width: var(--s); height: var(--s); border-radius: 50%; overflow: hidden;
    background: var(--hot);
    box-shadow: inset 0 1px 2px oklch(1 0 0 / 0.45), 0 calc(var(--s) * 0.08) calc(var(--s) * 0.3) color-mix(in oklab, var(--hot) 35%, transparent);
    /* Squash and stretch, a breath out of phase with the bob. */
    animation: bub-breathe 3.2s ease-in-out infinite;
  }
  /* The turn: soft bands of the hot colour, a little tilted, drifting
     sideways; the shade on top bends them round. */
  .bands {
    position: absolute; inset: 0; border-radius: 50%;
    background:
      repeating-linear-gradient(100deg,
        color-mix(in oklab, var(--hot) 100%, white 0%) 0 18%,
        color-mix(in oklab, var(--hot) 70%, white) 26%,
        color-mix(in oklab, var(--hot) 88%, black) 36%,
        var(--hot) 50%);
    background-size: 200% 100%;
    animation: bub-turn 2.6s linear infinite;
  }
  /* The film: soap-bubble colours turning slowly over the surface. */
  .film {
    position: absolute; inset: -25%; border-radius: 50%;
    background: conic-gradient(from 0deg,
      transparent 0 12%,
      oklch(0.85 0.12 200 / 0.55) 20%,
      transparent 30% 45%,
      oklch(0.8 0.14 330 / 0.5) 55%,
      transparent 65% 78%,
      color-mix(in oklab, var(--accent) 60%, transparent) 88%,
      transparent 96%);
    mix-blend-mode: soft-light;
    animation: bub-spin 5.5s linear infinite;
  }
  /* Roundness: light from the top left, the far side darker. */
  .shade {
    position: absolute; inset: 0; border-radius: 50%;
    background: radial-gradient(circle at 36% 30%, transparent 30%, oklch(0 0 0 / 0.28) 100%);
  }
  /* The highlight stays where the light is: that is what makes it turn. */
  .spec {
    position: absolute; inset: 0; border-radius: 50%;
    background:
      radial-gradient(circle at 33% 28%, oklch(1 0 0 / 0.85), transparent 22%),
      radial-gradient(circle at 68% 78%, oklch(1 0 0 / 0.22), transparent 30%);
  }

  .glow {
    position: absolute; left: 50%; top: 50%; width: calc(var(--s) * 1.6); height: calc(var(--s) * 1.6);
    translate: -50% -50%; border-radius: 50%;
    background: radial-gradient(circle, color-mix(in oklab, var(--hot) 32%, transparent), transparent 65%);
    animation: bub-glow 3.2s ease-in-out infinite;
  }

  /* An orbit: a plane tipped toward the viewer, turning; its bubble turns the
     other way and tips back, so it stays a round bubble facing us while it
     passes behind the ball and in front of it. */
  .orbit {
    position: absolute; left: 50%; top: 50%; width: 0; height: 0;
    transform-style: preserve-3d;
  }
  .o1 { animation: bub-orbit-1 2.8s linear infinite; }
  .o2 { animation: bub-orbit-2 4.1s linear infinite; }
  .sat {
    position: absolute; left: 0; top: 0; border-radius: 50%;
    background:
      radial-gradient(circle at 34% 30%, oklch(1 0 0 / 0.9), transparent 45%),
      color-mix(in oklab, var(--accent) 70%, var(--hot));
    box-shadow: inset 0 0 0 1px oklch(1 0 0 / 0.25);
  }
  .o1 .sat {
    --r: calc(var(--s) * 0.82); width: calc(var(--s) * 0.2); height: calc(var(--s) * 0.2);
    margin: calc(var(--s) * -0.1);
    animation: bub-sat-1 2.8s linear infinite;
  }
  .o2 .sat {
    --r: calc(var(--s) * 0.68); width: calc(var(--s) * 0.13); height: calc(var(--s) * 0.13);
    margin: calc(var(--s) * -0.065);
    background:
      radial-gradient(circle at 34% 30%, oklch(1 0 0 / 0.9), transparent 45%),
      oklch(0.8 0.12 200);
    animation: bub-sat-2 4.1s linear infinite;
  }

  @keyframes bub-turn { to { background-position: -200% 0; } }
  @keyframes bub-spin { to { rotate: 360deg; } }
  @keyframes bub-bob {
    0%, 100% { translate: 0 0; }
    50% { translate: 0 calc(var(--s) * -0.06); }
  }
  @keyframes bub-breathe {
    0%, 100% { scale: 1 1; }
    25% { scale: 1.03 0.97; }
    75% { scale: 0.98 1.02; }
  }
  @keyframes bub-glow {
    0%, 100% { opacity: 0.55; scale: 0.92; }
    50% { opacity: 1; scale: 1.06; }
  }
  @keyframes bub-orbit-1 {
    from { transform: rotateX(74deg) rotateY(-12deg) rotateZ(0deg); }
    to { transform: rotateX(74deg) rotateY(-12deg) rotateZ(360deg); }
  }
  @keyframes bub-sat-1 {
    from { transform: translateX(var(--r)) rotateZ(0deg) rotateY(12deg) rotateX(-74deg); }
    to { transform: translateX(var(--r)) rotateZ(-360deg) rotateY(12deg) rotateX(-74deg); }
  }
  @keyframes bub-orbit-2 {
    from { transform: rotateX(68deg) rotateY(18deg) rotateZ(160deg); }
    to { transform: rotateX(68deg) rotateY(18deg) rotateZ(-200deg); }
  }
  @keyframes bub-sat-2 {
    from { transform: translateX(var(--r)) rotateZ(-160deg) rotateY(-18deg) rotateX(-68deg); }
    to { transform: translateX(var(--r)) rotateZ(200deg) rotateY(-18deg) rotateX(-68deg); }
  }

  @media (prefers-reduced-motion: reduce) {
    .space, .ball, .bands, .film, .glow, .orbit, .sat { animation: none; }
    .o1 { transform: rotateX(74deg) rotateY(-12deg) rotateZ(35deg); }
    .o1 .sat { transform: translateX(var(--r)) rotateZ(-35deg) rotateY(12deg) rotateX(-74deg); }
    .o2 { display: none; }
  }
</style>
