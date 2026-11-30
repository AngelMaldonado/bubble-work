<script lang="ts">
  /**
   * An AI's character, in one of its moods: the 3D pose of that mood
   * (`/i3d/<who>-<mood>-tint.png`) and its motion in CSS. Working moves (the
   * Dumper rummages with notes flying off its pile; the Watcher reads, a few
   * sparkles over it), asleep breathes under drifting Z's, error shakes now
   * and then under a pulsing "!". Until a mood's pose exists, the working one
   * stands in.
   */
  let { who, mood, size = 44 }: { who: 'dumper' | 'watcher'; mood: 'working' | 'asleep' | 'error'; size?: number } = $props();

  let pose = $state('');
  $effect(() => { pose = `/i3d/${who}-${mood}-tint.png`; });
</script>

<span class="mascot {who} {mood}" style:--s="{size}px" aria-hidden="true">
  <img src={pose} alt="" onerror={() => (pose = `/i3d/${who}-working-tint.png`)} />
  {#if mood === 'working' && who === 'dumper'}
    <span class="paper p1"></span><span class="paper p2"></span><span class="paper p3"></span>
  {:else if mood === 'working'}
    <span class="spark s1">✦</span><span class="spark s2">✦</span><span class="spark s3">✧</span>
  {:else if mood === 'asleep'}
    <span class="z z1">z</span><span class="z z2">z</span><span class="z z3">Z</span>
  {:else}
    <span class="bang">!</span>
  {/if}
</span>

<style>
  /* `--grow` (set by whoever holds it, on hover) scales its real width and
     height, so it pushes what is beside it instead of covering it. */
  .mascot { position: relative; display: inline-block; width: calc(var(--s) * var(--grow, 1)); height: calc(var(--s) * var(--grow, 1));
    transition: width 0.28s cubic-bezier(0.34, 1.56, 0.64, 1), height 0.28s cubic-bezier(0.34, 1.56, 0.64, 1); }
  @media (prefers-reduced-motion: reduce) { .mascot { transition: none; } }
  img { width: 100%; height: 100%; object-fit: contain; filter: drop-shadow(0 6px 10px rgb(11 18 32 / 0.25)); transform-origin: 50% 90%; }

  /* Working. The Dumper: a busy bob, notes flying off the pile. */
  .dumper.working img { animation: bob 0.7s ease-in-out infinite; }
  @keyframes bob { 0%, 100% { transform: translateY(0) rotate(-2deg); } 50% { transform: translateY(-3px) rotate(2deg); } }
  .paper { position: absolute; left: 30%; bottom: 35%; width: 8px; height: 6px; border-radius: 1px; background: #fffdf2; box-shadow: 0 1px 2px rgb(0 0 0 / 0.25); opacity: 0;
    animation: fly 1.5s ease-out infinite; }
  .p2 { background: #f9d65c; animation-delay: 0.5s; }
  .p3 { animation-delay: 1s; }
  @keyframes fly {
    0% { opacity: 0; transform: translate(0, 0) rotate(0); }
    15% { opacity: 1; }
    100% { opacity: 0; transform: translate(calc(var(--s) * -0.45), calc(var(--s) * -0.55)) rotate(-160deg); }
  }
  /* The Watcher: a slow, attentive tilt, as if reading; sparkles of insight. */
  .watcher.working img { animation: read 2.4s ease-in-out infinite; }
  @keyframes read { 0%, 100% { transform: rotate(-4deg); } 50% { transform: rotate(4deg) translateY(-1px); } }
  .spark { position: absolute; color: #f5c542; font-size: 0.7rem; opacity: 0; animation: twinkle 1.8s ease-in-out infinite; text-shadow: 0 0 6px rgb(245 197 66 / 0.6); }
  .s1 { top: 4%; right: 6%; }
  .s2 { top: 22%; left: 2%; animation-delay: 0.6s; font-size: 0.55rem; }
  .s3 { top: -4%; left: 40%; animation-delay: 1.2s; }
  @keyframes twinkle { 0%, 100% { opacity: 0; transform: scale(0.6); } 50% { opacity: 1; transform: scale(1.1); } }

  /* Asleep: slow breathing, Z's drifting up. */
  .asleep img { animation: breathe 3.2s ease-in-out infinite; filter: drop-shadow(0 6px 10px rgb(11 18 32 / 0.25)) saturate(0.85); }
  @keyframes breathe { 0%, 100% { transform: scale(1); } 50% { transform: scale(1.035, 1.02); } }
  .z { position: absolute; right: 8%; top: 10%; color: var(--muted); font-family: var(--font-display); font-weight: 700; opacity: 0; animation: drift 3s ease-in infinite; }
  .z1 { font-size: 0.6rem; }
  .z2 { font-size: 0.75rem; animation-delay: 1s; }
  .z3 { font-size: 0.95rem; animation-delay: 2s; }
  @keyframes drift { 0% { opacity: 0; transform: translate(0, 0); } 20% { opacity: 0.9; } 100% { opacity: 0; transform: translate(10px, -22px); } }

  /* Error: a shake now and then, a pulsing "!". */
  .error img { animation: shake 2.6s ease-in-out infinite; }
  @keyframes shake {
    0%, 82%, 100% { transform: translateX(0) rotate(0); }
    85% { transform: translateX(-3px) rotate(-5deg); } 88% { transform: translateX(3px) rotate(5deg); }
    91% { transform: translateX(-2px) rotate(-3deg); } 94% { transform: translateX(2px) rotate(3deg); }
  }
  .bang { position: absolute; top: -2px; right: -2px; display: grid; place-items: center; width: 18px; height: 18px; border-radius: 999px;
    background: var(--color-error-500, #e5484d); color: white; font-size: 0.75rem; font-weight: 900; animation: pulse 1.2s ease-in-out infinite; }
  @keyframes pulse { 0%, 100% { transform: scale(1); box-shadow: 0 0 0 0 rgb(229 72 77 / 0.5); } 50% { transform: scale(1.12); box-shadow: 0 0 0 6px rgb(229 72 77 / 0); } }

  @media (prefers-reduced-motion: reduce) {
    img, .paper, .spark, .z, .bang { animation: none; }
    .paper, .spark, .z { display: none; }
  }
</style>
