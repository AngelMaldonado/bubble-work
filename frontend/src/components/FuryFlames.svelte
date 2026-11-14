<script lang="ts">
  // Animated flames in random places, for what is "Unleashed".
  //
  // They are the Lottie "Fire" (LottieFiles Mobile, Lottie Simple License) drawn
  // once into a 26-frame sprite (public/fx/), with no Lottie player: CSS
  // `steps(26)` at 24 fps. 3 or 4 flames, each at a random point of its segment
  // (they do not pile up), with their own size and offset; chosen once.
  //
  // The parent must be `position: relative`. `from`/`to` are the free
  // horizontal span, in %; `place` says where they spring from: `top` peek over
  // the edge, `inside` rise from below, `around` sprout on both sides of
  // something (the robot head), in front of and outside it, at random heights.
  let {
    from = 10,
    to = 90,
    place = 'top',
    size = 22,
    opacity = 1,
  }: { from?: number; to?: number; place?: 'top' | 'inside' | 'around'; size?: number; opacity?: number } = $props();

  type Flame = { x: number; y: number; d: number; k: number };
  // svelte-ignore state_referenced_locally
  const flames: Flame[] = (() => {
    const n = Math.random() < 0.5 ? 3 : 4;
    const w = (to - from) / n;
    return Array.from({ length: n }, (_, i) => ({
      // `around`: half on the left (−8…20 %) and half on the right (80…108 %).

      x: place === 'around'
        ? (i % 2 ? 80 : -8) + Math.random() * 28
        : from + w * i + w * (0.15 + Math.random() * 0.7),
      y: place === 'around' ? 5 + Math.random() * 55 : 0,
      d: -Math.random() * 1.083,
      k: 0.7 + Math.random() * 0.45,
    }));
  })();
  // svelte-ignore state_referenced_locally
  const h = Math.round(size * (94 / 64));
</script>

<span class="flames {place}" aria-hidden="true" style="--fw: {size}px; --fh: {h}px; --sheet: {size * 26}px; opacity: {opacity}">
  {#each flames as f, i (i)}
    <i style="left: {f.x.toFixed(1)}%; --y: {f.y.toFixed(0)}%; animation-delay: {f.d.toFixed(2)}s; --k: {f.k.toFixed(2)}"></i>
  {/each}
</span>

<style>
  .flames { position: absolute; inset: 0; z-index: 0; pointer-events: none; }
  i {
    position: absolute;
    width: var(--fw);
    height: var(--fh);
    transform: translateX(-50%) scale(var(--k, 1));
    transform-origin: 50% 100%;
    background: url('/fx/fire-sprite.webp') 0 0 / var(--sheet) var(--fh) no-repeat;
    animation: fury-flame-sprite 1.083s steps(26) infinite;
  }
  .top i { bottom: calc(100% - var(--fh) * 0.38); }
  .inside i { bottom: -6px; }
  .around { z-index: 2; }
  .around i { bottom: var(--y); }
  @keyframes fury-flame-sprite { to { background-position-x: calc(var(--sheet) * -1); } }
  @media (prefers-reduced-motion: reduce) { i { animation: none; } }
</style>
