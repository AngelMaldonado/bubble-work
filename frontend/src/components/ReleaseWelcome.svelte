<script lang="ts">
  // The 2.0 welcome, for people who already know Bubble Work. Two parts.
  //
  // The reveal: a bubble (the mark, BrandOrb) draws a big "2" like a pen. At
  // the end of the stroke it pops, and the bubbles of what is new are thrown
  // up from there and float around the "2" (outlined: what is coming). They
  // drift, make way for the pointer and spring back; each one is a button
  // that opens its step of the tour. It holds until the person acts.
  //
  // The tour: what shipped, with icons that light up from clay as in the
  // first-run welcome (Onboarding), then what is still coming, whose
  // characters are still asleep.
  //
  // Skip and Esc work from the first frame and leave the person where they
  // were: it opens over the route and never moves it. Reduced motion shows the
  // drawn "2" with its bubbles at rest, the same text and the same buttons.
  import { Dialog, Portal } from '@skeletonlabs/skeleton-svelte';
  import { fly } from 'svelte/transition';
  import { cubicInOut, cubicOut } from 'svelte/easing';
  import { t } from '../lib/i18n';
  import type { Features } from '../lib/api';
  import { iconSrc, type IconName } from '../lib/icons';
  import { TEAM_FEATURES } from '../lib/features';
  import { PALETTE } from '../lib/palette';
  import { skillInstallCommand } from '../lib/connect';
  import { orbitHomes, pointAt, releaseSteps, separate, stepBody, TWO_H, TWO_W, twoPathD, type Body, type StepKey, type Vec } from '../lib/release';
  import { releaseWelcome } from '../lib/releaseWelcome.svelte';
  import BrandOrb from './BrandOrb.svelte';
  import RisingBubbles from './RisingBubbles.svelte';

  let { features }: { features: Features } = $props();

  const NOTES = 'https://github.com/AngelMaldonado/bubble-work/releases';
  // BubbleBar's own icons (desktop/macos/Assets), downsized into public/release.
  const BUBBLEBAR_ICON = '/release/bubblebar.png';
  const BUBBLEBAR_MENU = '/release/bubblebar-menu.png';
  // Who had the idea of BubbleBar and wrote its first version.
  // The avatar is a copy (public/release), not GitHub's: a self-hosted
  // instance may not reach github.com, and viewers' browsers need not either.
  const BUBBLEBAR_CREDIT = { name: '@Mags10', url: 'https://github.com/Mags10', avatar: '/release/mags10.png' };
  const still = typeof matchMedia === 'function' && matchMedia('(prefers-reduced-motion: reduce)').matches;

  // ---- the reveal ----------------------------------------------------------
  const D = twoPathD();
  // The timeline, in ms from opening: the pen draws the "2", pops at its end,
  // and the bubbles are thrown from there, one after another.
  const DRAW_AT = 350;
  const DRAW_MS = 1700;
  const THROW_AT = DRAW_AT + DRAW_MS + 120;
  const THROW_EVERY = 110;
  const easeInOut = (k: number) => (k < 0.5 ? 4 * k * k * k : 1 - (-2 * k + 2) ** 3 / 2);

  /** How much of the "2" is drawn, 0 to 1; the pen rides its end. */
  let drawn = $state(still ? 1 : 0);
  const tip = $derived(pointAt(drawn));
  // Where light from the top left catches the inflated balloon: up and left
  // of the stroke's middle, on the bowl, the neck and the base.
  const glints = [
    { f: 0.06, r: 2.6 },
    { f: 0.2, r: 1.5 },
    { f: 0.4, r: 2.1 },
    { f: 0.86, r: 1.8 },
  ].map(({ f, r }) => {
    const p = pointAt(f);
    return { x: p.x - 4.2, y: p.y - 5, r };
  });

  // ---- the tour ------------------------------------------------------------
  // Devices is locked as "Coming soon" in Settings (Settings.svelte), outside
  // the team features.
  const isUpcoming = (k: string) => !!TEAM_FEATURES.find((f) => f.key === k)?.upcoming;
  const steps = releaseSteps({ fury: isUpcoming('fury'), watcher: isUpcoming('watcher'), dumper: isUpcoming('dumper'), devices: true });

  let phase = $state<'reveal' | 'tour'>('reveal');
  let at = $state(0);
  let dir = $state(1);
  const step = $derived(steps[at]);
  const last = $derived(at === steps.length - 1);

  function go(to: number) {
    if (to < 0 || to >= steps.length || to === at) return;
    dir = to > at ? 1 : -1;
    at = to;
  }
  function close() {
    void releaseWelcome.done();
  }
  /** A bubble's step, straight from the reveal. */
  function open(key: StepKey) {
    at = Math.max(0, steps.findIndex((s) => s.key === key));
    dir = 1;
    phase = 'tour';
  }

  // ---- the bubbles around the "2" ------------------------------------------
  // `k` is each one's size against the base: the big stories big, the rest
  // smaller, so the ring has a foreground and a background.
  // `src` is for a picture that is not one of the app's icons (BubbleBar's own).
  type Floater = { icon: IconName; label: string; step: StepKey; k: number; coming?: boolean; src?: string };
  const has = (k: StepKey) => steps.some((s) => s.key === k);
  const floaters = $derived<Floater[]>([
    { icon: 'theme', label: t('Appearance'), step: 'teams', k: 1.2 },
    { icon: 'brain', label: t('Brain'), step: 'brain', k: 1.3 },
    { icon: 'cycles', label: t('Cycles'), step: 'cycles', k: 1.1 },
    ...(features.betting ? [{ icon: 'chips', label: t('Betting table'), step: 'cycles', k: 0.8 } as Floater] : []),
    ...(has('watch') ? [{ icon: 'watcher-asleep', label: t('Watcher'), step: 'watch', k: 0.9, coming: true } as Floater] : []),
    { icon: 'document', label: t('Report'), step: 'reports', k: 1.35 },
    { icon: 'robot', label: 'bw', step: 'agents', k: 1 },
    { icon: 'bubble', label: 'BubbleBar', step: 'bubblebar', k: 1.05, src: BUBBLEBAR_ICON },
    { icon: 'prompt', label: t('Skills'), step: 'skills', k: 0.95 },
    ...(has('dumper') ? [{ icon: 'dumper-asleep', label: t('Dumper'), step: 'dumper', k: 0.85, coming: true } as Floater] : []),
  ]);

  // The field the "2" stands in, and the "2"'s own width, measured: the ring
  // is as wide as there is room for, and no wider than it needs.
  let field = $state<HTMLElement>();
  let fw = $state(0);
  let fh = $state(0);
  let sw = $state(0);
  const size = $derived(fw && fw < 640 ? 48 : 70);
  // Wide and flat: the bubbles flank the "2" rather than sit on top of it.
  const homes = $derived(
    orbitHomes(
      floaters.length,
      Math.max(0, Math.min(fw / 2 - size * 0.75, sw * 0.5 + size * 3)),
      Math.max(0, Math.min(fh / 2 - size * 0.6, sw * 0.6 + size)),
    ),
  );

  let pos = $state<Vec[]>([]);
  let thrown = $state(0);
  // Read every frame, never drawn: plain, not state.
  let pointer: Vec | null = null;
  function point(e: PointerEvent) {
    if (!field) return;
    const r = field.getBoundingClientRect();
    pointer = { x: e.clientX - r.left - r.width / 2, y: e.clientY - r.top - r.height / 2 };
  }

  // One frame loop while the reveal shows: the pen, the throw, the floating.
  // Only `phase` is tracked; everything the frames read is read in them.
  $effect(() => {
    if (phase !== 'reveal' || still) return;
    let bodies: Body[] = [];
    const t0 = performance.now();
    let last = t0;
    let raf = requestAnimationFrame(function frame(now) {
      const t = now - t0;
      const dt = Math.min(1 / 30, (now - last) / 1000);
      last = now;
      drawn = easeInOut(Math.max(0, Math.min(1, (t - DRAW_AT) / DRAW_MS)));

      const h = homes;
      const fl = floaters;
      const radius = (i: number) => (size * (fl[i]?.k ?? 1)) / 2;
      const due = Math.max(0, Math.min(h.length, Math.floor((t - THROW_AT) / THROW_EVERY) + 1));
      bodies = bodies.slice(0, h.length);
      // Thrown from where the pen stopped, the end of the base: out towards
      // its place and up, so it arcs, overshoots and settles.
      const end = pointAt(1);
      const ox = (end.x / TWO_W - 0.5) * sw;
      const oy = (end.y / TWO_H - 0.5) * sw * (TWO_H / TWO_W);
      while (bodies.length < due) {
        const i = bodies.length;
        const dx = h[i].x - ox;
        const dy = h[i].y - oy;
        const d = Math.hypot(dx, dy) || 1;
        bodies.push({ x: ox, y: oy, vx: (dx / d) * 560, vy: (dy / d) * 560 - 380, r: radius(i) });
      }
      thrown = bodies.length;
      bodies = separate(
        bodies.map((b, i) => {
          // Home drifts a little, each at its own pace: floating, not parked.
          const drift = { x: h[i].x + Math.sin(t / 1600 + i * 1.7) * 6, y: h[i].y + Math.cos(t / 1900 + i * 2.3) * 8 };
          return stepBody({ ...b, r: radius(i) }, drift, pointer, dt);
        }),
      );
      pos = bodies.map((b) => ({ x: b.x, y: b.y }));
      raf = requestAnimationFrame(frame);
    });
    return () => cancelAnimationFrame(raf);
  });
  function keys(e: KeyboardEvent) {
    if (phase !== 'tour') return;
    if (e.key === 'ArrowRight') go(at + 1);
    else if (e.key === 'ArrowLeft') go(at - 1);
  }


  // One or two short sentences each: the scene shows, the words name it.
  const copy = $derived<Record<StepKey, { title: string; body: string }>>({
    teams: {
      title: t('Give each team its own look'),
      body: t('Pick a colour and grain for each team in Settings → My user → Appearance. Only you see it.'),
    },
    brain: {
      title: t('Your Brain, a place to think'),
      body: t('Click the brain in the corner. Your agent can leave temporary artifacts there while you plan; pin the ones worth keeping.'),
    },
    cycles: {
      title: t('Work in cycles'),
      body: features.betting
        ? t('Teams build in cycles with a cooldown between them, and bet on pitches at the betting table.')
        : t('Teams build in cycles with a cooldown between them; the badge in the corner shows the week.'),
    },
    reports: {
      title: t('Two ways to check out'),
      body: t("Let bw draft the day's Report at your checkout, or have your agent publish its session with /collect."),
    },
    agents: {
      title: t('Your agents work through bw'),
      body: t('Your agents open, check out and push threads with bw, alongside a leaner MCP server.'),
    },
    bubblebar: {
      title: t('BubbleBar, on your Mac'),
      body: t('A native menu-bar app: your bubbles and threads at a glance, an icon that follows the heat, and your Report answered without a browser.'),
    },
    skills: {
      title: t('New skills for your agents'),
      body: t('Type / in Claude Code, or $ in Codex, to call them. One command installs them all.'),
    },
    watch: {
      title: t('AI Fury and the Watcher'),
      body: t("AI Fury will flag what matters and is breaking; the Watcher, an owl, will write each person a note about the team's work."),
    },
    dumper: {
      title: t('The Dumper'),
      body: t('A raccoon that will label the Dump and group it into themes. It only suggests.'),
    },
    collector: {
      title: t('A collector on your desk'),
      body: t('A small device that will beep when your Report is waiting.'),
    },
  });

  const weeks: IconName[] = ['cycle-1', 'cycle-2', 'cycle-3', 'cycle-4', 'cycle-5', 'cycle-6', 'cooldown-1', 'cooldown-2'];
  // Sample teams, each in its own colour from the real palette.
  const looks = [
    { name: t('IT'), color: PALETTE[1] },
    { name: t('Design'), color: PALETTE[8] },
    { name: t('HR'), color: PALETTE[3] },
  ];
  // The skills as the installer names them (internal/skilldist), which is
  // what a person types after the "/".
  const skills: { icon: IconName; cmd: string; what: string }[] = [
    { icon: 'tools', cmd: 'bubble-work', what: t('deliver your assigned work') },
    { icon: 'compass', cmd: 'bubble-work-lead', what: t('shape pitches for the betting table') },
    { icon: 'search', cmd: 'bubble-work-grill', what: t('stress-test a decision') },
    { icon: 'document', cmd: 'collect', what: t("publish your session's work") },
  ];

  // The installer, copied from here as from Settings → Tokens.
  const installCommand = skillInstallCommand(location.origin);
  let copied = $state<'' | 'yes' | 'no'>('');
  async function copyInstall() {
    try {
      await navigator.clipboard.writeText(installCommand);
      copied = 'yes';
      setTimeout(() => (copied = ''), 1800);
    } catch {
      copied = 'no';
    }
  }

  /** The reveal leaves the way a bubble does: up, and gone. Slowly and not
   *  far: it drifts up and thins out while the tour rises in beneath it, in
   *  the same place (both share one grid cell), so nothing around it moves.
   *  It takes no clicks while it goes. */
  function surface(_: Element) {
    return {
      duration: still ? 0 : 700,
      easing: cubicInOut,
      css: (k: number) =>
        `transform: translateY(${(1 - k) * -7}vh) scale(${0.97 + 0.03 * k}); opacity: ${k}; pointer-events: none`,
    };
  }
</script>

<svelte:window onkeydown={keys} />

{#snippet art(name: IconName, size: number, delay = 0, cls = '', lit = true)}
  <span class="art {cls}" style="--s: {size}px; --d: {delay}ms">
    <img class="clay" src={iconSrc(name, 'clay')} alt="" />
    {#if lit}<img class="lit" src={iconSrc(name, 'tint')} alt="" />{/if}
  </span>
{/snippet}

<Dialog open={releaseWelcome.open} onOpenChange={(e) => { if (!e.open) close(); }} closeOnInteractOutside={false}>
  <Portal>
    <Dialog.Positioner class="fixed inset-0" style="z-index: var(--z-drawer)">
      <Dialog.Content class="release-screen" aria-label={t('Bubble Work 2.0 welcome')}>
        <RisingBubbles />
        <div class="top">
          <div class="brand"><BrandOrb size={26} /><span class="display">bubble.work</span></div>
          {#if phase === 'tour'}
            <div class="dots" role="tablist" aria-label={t('Steps')}>
              {#each steps as s, i (s.key)}
                {#if i > 0 && s.chapter !== steps[i - 1].chapter}<span class="chapter-gap"></span>{/if}
                <button
                  class="dot {s.chapter}"
                  class:on={i === at}
                  class:past={i < at}
                  role="tab"
                  aria-selected={i === at}
                  aria-label={t('Step {n} of {total}', { n: i + 1, total: steps.length })}
                  onclick={() => go(i)}></button>
              {/each}
            </div>
          {:else}
            <span></span>
          {/if}
          <span class="skip-slot">
            {#if !(phase === 'tour' && last)}
              <button class="skip" onclick={close}>{t('Skip')}</button>
            {/if}
          </span>
        </div>

        {#if phase === 'reveal'}
          <div class="reveal" out:surface>
            <div
              class="field"
              role="presentation"
              bind:this={field}
              bind:clientWidth={fw}
              bind:clientHeight={fh}
              onpointermove={point}
              onpointerleave={() => (pointer = null)}>
              <div class="stage" bind:clientWidth={sw}>
                <svg class="two" class:inflated={drawn >= 1} viewBox="0 0 100 120" aria-hidden="true">
                  <defs>
                    <linearGradient id="rw-ink" gradientUnits="userSpaceOnUse" x1="15" y1="0" x2="80" y2="115">
                      <stop offset="0" class="ink-top" />
                      <stop offset="0.45" class="ink-mid" />
                      <stop offset="1" class="ink-low" />
                    </linearGradient>
                    <!-- A soap film's colours, for the thin edge around the balloon. -->
                    <linearGradient id="rw-film" gradientUnits="userSpaceOnUse" x1="0" y1="0" x2="100" y2="120">
                      <stop offset="0" class="film-a" />
                      <stop offset="0.5" class="film-b" />
                      <stop offset="1" class="film-c" />
                    </linearGradient>
                  </defs>
                  <!-- Every layer is drawn by the same dash, so the pen leaves a
                       balloon behind it, not a line that is painted later. -->
                  <g style="opacity: {drawn > 0 ? 1 : 0}; --off: {1 - drawn}">
                    <path d={D} pathLength="1" class="L film" stroke="url(#rw-film)" />
                    <path d={D} pathLength="1" class="L rim" />
                    <path d={D} pathLength="1" class="L ink" stroke="url(#rw-ink)" />
                    <path d={D} pathLength="1" class="L bounce" />
                    <path d={D} pathLength="1" class="L sheen" />
                  </g>
                  {#each glints as g, i (i)}
                    <ellipse class="glint" cx={g.x} cy={g.y} rx={g.r} ry={g.r * 0.7} style="--d: {i * 120}ms" />
                  {/each}
                </svg>
                {#if !still}
                  <span class="pen" class:done={drawn >= 1} style="left: {tip.x}cqw; top: {tip.y}cqw; --in: {DRAW_AT - 250}ms" aria-hidden="true"></span>
                {/if}
              </div>

              {#each floaters as f, i (f.icon)}
                {@const p = still ? homes[i] : pos[i]}
                <button
                  class="floater"
                  class:coming={f.coming}
                  class:shown={still || i < thrown}
                  style="--s: {Math.round(size * f.k)}px; transform: translate({p?.x ?? 0}px, {p?.y ?? 0}px)"
                  aria-label="{f.label}: {f.coming ? t('Coming soon') : t('New in 2.0')}"
                  onclick={() => open(f.step)}>
                  <span class="orb">
                    {#if f.src}
                      <img class="own" src={f.src} alt="" />
                    {:else}
                      <img class="clay" src={iconSrc(f.icon, 'clay')} alt="" />
                      {#if !f.coming}<img class="lit" src={iconSrc(f.icon, 'tint')} alt="" />{/if}
                    {/if}
                  </span>
                  <span class="label" aria-hidden="true">{f.label}</span>
                </button>
              {/each}
            </div>

            <div class="words" style="--d: {THROW_AT}ms">
              <h1 class="display title">Bubble Work 2.0</h1>
              <button class="go" {@attach (el: HTMLButtonElement) => el.focus()} onclick={() => (phase = 'tour')}>{t("See what's new")}</button>
            </div>
          </div>
        {:else}
          <div class="tour" in:fly={{ y: still ? 0 : 24, duration: still ? 0 : 520, delay: still ? 0 : 320, easing: cubicOut }}>
            <div class="frame">
              {#key at}
                <div class="slide" in:fly={{ x: still ? 0 : dir * 48, duration: still ? 0 : 320 }}>
                  <div class="scene" class:coming={step.chapter === 'coming'} aria-hidden="true">
                    {#if step.key === 'teams'}
                      <div class="looks">
                        <span class="looks-icon">{@render art('theme', 54, 150, 'bob')}</span>
                        {#each looks as l, i (l.name)}
                          <div class="look" class:mid={i === 1} style="--c: {l.color}; --d: {250 + i * 220}ms">
                            <span class="look-side"></span>
                            <span class="look-main">
                              <b>{l.name}</b>
                              <span class="line"></span>
                              <span class="line short"></span>
                            </span>
                          </div>
                        {/each}
                      </div>
                    {:else if step.key === 'brain'}
                      <div class="flow">
                        {@render art('brain', 76, 100, 'bob')}
                        {@render art('arrow', 32, 350, 'nudge')}
                        <div class="brainbox">
                          <span class="bb-head">{@render art('brain', 20, 0)}<b>{t('Your Brain')}</b></span>
                          <span class="bb-tabs"><i>{t('Grills')}</i><i class="on">{t('Temporary artifacts')}</i></span>
                          {#each [0, 1, 2] as i (i)}
                            <span class="bb-row" style="--d: {700 + i * 380}ms">
                              {@render art(i === 1 ? 'search' : 'document', 18, 0)}
                              <span class="line" style="width: {[70, 52, 60][i]}%"></span>
                              {#if i === 0}<span class="bb-pin">{@render art('pin', 16, 0)}</span>{/if}
                            </span>
                          {/each}
                        </div>
                      </div>
                    {:else if step.key === 'cycles'}
                      <div class="weeks">
                        {#each weeks as w, i (w)}
                          <span class="week" class:cool={w.startsWith('cooldown')} class:now={i === 2}>
                            {@render art(w, 40, 150 + i * 160)}
                          </span>
                        {/each}
                      </div>
                      <div class="week-names">
                        <span class="span-6">{t('cycle')}</span>
                        <span class="span-2">{t('Cooldown')}</span>
                      </div>
                    {:else if step.key === 'reports'}
                      <div class="flow">
                        <div class="ways">
                          <div class="way" style="--d: 150ms">
                            <code class="way-cmd"><b>$</b> bw collect</code>
                            <span>{t('the binary')}</span>
                          </div>
                          <span class="or">{t('or')}</span>
                          <div class="way" style="--d: 450ms">
                            <code class="way-cmd skill">{@render art('robot', 18, 0)}/collect</code>
                            <span>{t('the skill')}</span>
                          </div>
                        </div>
                        {@render art('arrow', 34, 700, 'nudge')}
                        <div class="paper">
                          <span class="line w70"></span>
                          {#each [0, 1, 2] as i (i)}
                            <span class="todo">
                              <span class="box" style="--d: {800 + i * 550}ms"></span>
                              <span class="line" style="width: {[66, 50, 58][i]}%"></span>
                            </span>
                          {/each}
                          <span class="stamp" style="--d: 2600ms">{t('Report')}</span>
                        </div>
                      </div>
                    {:else if step.key === 'agents'}
                      <div class="flow">
                        <div class="term">
                          <span class="term-bar"><i></i><i></i><i></i></span>
                          <code style="--d: 200ms"><b>$</b> bw open web#14</code>
                          <code style="--d: 900ms"><b>$</b> bw checkout web#14</code>
                          <code style="--d: 1600ms"><b>$</b> bw push</code>
                          <code class="ok" style="--d: 2100ms">✓ pushed</code>
                          <span class="term-bot">{@render art('robot', 46, 300, 'bob')}</span>
                        </div>
                        <span class="plus">+</span>
                        <div class="mcp" style="--d: 2500ms">
                          {@render art('link', 34, 2500)}
                          <b>MCP</b>
                          <span>{t('leaner')}</span>
                        </div>
                      </div>
                    {:else if step.key === 'bubblebar'}
                      <div class="flow">
                        <img class="app-icon" src={BUBBLEBAR_ICON} alt="" />
                        <div class="mac">
                          <div class="menubar">
                            <span class="mb-faint"></span><span class="mb-faint short"></span>
                            <span class="grow"></span>
                            <img class="mb-icon" src={BUBBLEBAR_MENU} alt="" />
                            <span class="mb-time">9:41</span>
                          </div>
                          <div class="dropdown">
                            <b class="dd-head">Bubble Work</b>
                            {#each ['hot', 'dormant', 'hot'] as band, i (i)}
                              <span class="dd-row" style="--d: {500 + i * 220}ms">
                                <i class="heat band-{band}"></i>
                                <span class="line" style="width: {[62, 48, 56][i]}%"></span>
                              </span>
                            {/each}
                            <span class="dd-sep"></span>
                            <span class="dd-row waiting" style="--d: 1300ms">
                              {@render art('document', 16, 0)}
                              <span>{t('Report waiting')}</span>
                            </span>
                          </div>
                        </div>
                      </div>
                    {:else if step.key === 'skills'}
                      <!-- The agent's prompt: a "/" is typed, the menu opens, and
                           the selection walks down the skills. -->
                      <div class="composer">
                        <div class="prompt-line">
                          <span class="chev">›</span>
                          <code class="typed">/</code><i class="caret"></i>
                        </div>
                        <div class="slash-menu">
                          {#each skills as k, i (k.cmd)}
                            <span class="slash-row" style="--d: {650 + i * 140}ms; --sel: {1500 + i * 1100}ms">
                              {@render art(k.icon, 22, 0)}
                              <code>/{k.cmd}</code>
                              <span class="slash-what">{k.what}</span>
                            </span>
                          {/each}
                        </div>
                      </div>
                    {:else if step.key === 'watch'}
                      <div class="trio asleep">
                        <div class="tag">{@render art('furious', 56, 0, '', false)}<span>{t('AI Fury')}</span></div>
                        <div class="tag zz">{@render art('watcher-asleep', 112, 150, 'doze')}<span>{t('Watcher')}</span></div>
                      </div>
                    {:else if step.key === 'dumper'}
                      <div class="trio asleep">
                        <div class="tag zz">{@render art('dumper-asleep', 112, 150, 'doze')}<span>{t('Dumper')}</span></div>
                        <div class="tag">{@render art('dump', 56, 0, '', false)}<span>{t('Dump')}</span></div>
                      </div>
                    {:else}
                      <div class="device">
                        <span class="screen"><span class="pixel">{t('Report waiting')}</span><i class="blink"></i></span>
                        <span class="knob"></span>
                        <span class="beep" style="--d: 0ms"></span>
                        <span class="beep" style="--d: 900ms"></span>
                      </div>
                    {/if}
                  </div>
                  <span class="chapter {step.chapter}">{step.chapter === 'new' ? t('New in 2.0') : t('Coming soon')}</span>
                  <h2 class="display title">{copy[step.key].title}</h2>
                  <p class="body">{copy[step.key].body}</p>
                  {#if step.key === 'bubblebar'}
                    <p class="credit">
                      {t('Idea and first version by')}
                      <a href={BUBBLEBAR_CREDIT.url} target="_blank" rel="noopener noreferrer">
                        <img class="avatar" src={BUBBLEBAR_CREDIT.avatar} alt="" />{BUBBLEBAR_CREDIT.name}
                      </a>
                    </p>
                  {/if}
                  {#if step.key === 'skills'}
                    <div class="install">
                      <code class="select-all">{installCommand}</code>
                      <button class="btn btn-sm preset-tonal-surface" onclick={copyInstall}>{copied === 'yes' ? t('Copied') : t('Copy')}</button>
                    </div>
                    {#if copied === 'no'}<p class="install-note" role="status">{t('The browser did not allow copying to the clipboard.')}</p>{/if}
                  {/if}
                </div>
              {/key}
            </div>

            <div class="actions">
              {#if at > 0}
                <button class="btn preset-tonal-surface" onclick={() => go(at - 1)}>{t('Back')}</button>
              {/if}
              <span class="grow"></span>
              {#if last}
                <a class="btn preset-tonal-surface" href={NOTES} target="_blank" rel="noopener noreferrer">{t('Release notes')}</a>
                <button class="go" {@attach (el: HTMLButtonElement) => el.focus()} onclick={close}>{t('Back to work')}</button>
              {:else}
                {#key at}
                  <button class="go" {@attach (el: HTMLButtonElement) => el.focus()} onclick={() => go(at + 1)}>{t('Next')}</button>
                {/key}
              {/if}
            </div>
          </div>
        {/if}
      </Dialog.Content>
    </Dialog.Positioner>
  </Portal>
</Dialog>

<style>
  :global(.release-screen) {
    position: fixed;
    inset: 0;
    display: grid;
    grid-template-rows: auto 1fr;
    overflow: hidden;
    background: var(--bg);
  }

  .top {
    position: relative;
    z-index: 1;
    display: grid;
    grid-template-columns: 1fr auto 1fr;
    align-items: center;
    padding: 1.25rem 1.75rem;
  }
  .brand { display: flex; align-items: center; gap: 0.55rem; font-size: 1.15rem; }
  .skip-slot { justify-self: end; }
  .skip { color: var(--muted); font-size: 0.9rem; }
  .skip:hover { color: var(--text); text-decoration: underline; }

  /* The step dots are bubbles: what shipped is solid, what is coming is still
     only an outline. */
  .dots { display: flex; align-items: center; gap: 0.5rem; }
  .chapter-gap { width: 0.6rem; }
  .dot {
    width: 0.7rem;
    height: 0.7rem;
    border-radius: 999px;
    transition: transform 0.25s ease, background 0.25s ease, box-shadow 0.25s ease;
  }
  .dot.new {
    background:
      radial-gradient(circle at 34% 30%, oklch(1 0 0 / 0.6), transparent 50%),
      color-mix(in oklab, var(--hot) 45%, var(--line));
  }
  .dot.coming { border: 1.5px dashed var(--muted); background: transparent; }
  .dot.new.past { background: radial-gradient(circle at 34% 30%, oklch(1 0 0 / 0.6), transparent 50%), color-mix(in oklab, var(--hot) 70%, var(--line)); }
  .dot.on { transform: scale(1.55); }
  .dot.new.on { background: radial-gradient(circle at 34% 30%, oklch(1 0 0 / 0.7), transparent 50%), var(--hot); box-shadow: 0 0 0 4px color-mix(in oklab, var(--hot) 18%, transparent); }
  .dot.coming.on { border-style: solid; border-color: var(--text); }

  /* ---- the reveal --------------------------------------------------------- */
  /* The reveal and the tour share the stage's one cell: while one leaves and
     the other arrives, both are there, and neither pushes the other. */
  .reveal,
  .tour { grid-area: 2 / 1; }
  .reveal {
    position: relative;
    display: grid;
    grid-template-rows: 1fr auto;
    min-height: 0;
    padding: 0 1rem 2.25rem;
  }
  /* Where the "2" stands and the bubbles float: the pointer is read here, and
     a bubble may wander to its edges but not past the screen's. */
  .field {
    position: relative;
    display: grid;
    place-items: center;
    min-height: 0;
    touch-action: pan-y;
  }
  /* The drawing box is a container, so the pen's place along the "2" is in the
     "2"'s own units (1cqw = 1/100 of its width) and scales with it. */
  .stage {
    position: relative;
    width: min(56vh, 48vw, 460px);
    aspect-ratio: 100 / 120;
    container-type: inline-size;
  }
  .two {
    position: absolute;
    inset: 0;
    width: 100%;
    height: 100%;
    overflow: visible;
    filter: drop-shadow(0 4cqw 5cqw color-mix(in oklab, var(--hot) 30%, transparent));
    transform-origin: 50% 70%;
  }
  /* Inflated, it breathes and bobs like a balloon on a still day. */
  .two.inflated { animation: breathe 3.8s ease-in-out 0.9s infinite alternate; }
  @keyframes breathe {
    to { scale: 1.018 1.012; translate: 0 -1.4cqw; }
  }

  /* The balloon, in layers along one path, each drawn by the same dash
     (`--off`). While the pen draws it is a thick marker; when the pen pops it
     inflates: every layer springs to its full width at once. */
  .L {
    fill: none;
    stroke-linecap: round;
    stroke-linejoin: round;
    stroke-dasharray: 1 1;
    stroke-dashoffset: var(--off);
    transition:
      stroke-width 0.8s cubic-bezier(0.34, 1.7, 0.64, 1),
      translate 0.8s cubic-bezier(0.34, 1.7, 0.64, 1),
      opacity 0.5s ease;
  }
  /* A soap film's colours, just outside the rim. */
  .film { stroke-width: 15; opacity: 0; }
  .inflated .film { stroke-width: 26.5; opacity: 0.55; }
  .rim { stroke: color-mix(in oklab, var(--hot) 55%, black); stroke-width: 15; opacity: 0.45; }
  .inflated .rim { stroke-width: 24; }
  .ink { stroke-width: 13.5; }
  .inflated .ink { stroke-width: 22.5; }
  /* Light bounced back from below, inside the lower edge. */
  .bounce { stroke: color-mix(in oklab, var(--hot) 35%, white); stroke-width: 3.5; opacity: 0.4; translate: 1px 1.6px; }
  .inflated .bounce { stroke-width: 6; translate: 2.2px 3.6px; }
  /* The highlight along the top: what makes a stroke read as round. */
  .sheen { stroke: white; stroke-width: 2.4; opacity: 0.7; translate: -1.6px -2px; }
  .inflated .sheen { stroke-width: 4.2; opacity: 0.8; translate: -3.6px -4.6px; }
  .glint { fill: white; opacity: 0; scale: 0.2; transform-box: fill-box; transform-origin: center; }
  .inflated .glint { animation: glint 0.5s cubic-bezier(0.34, 1.56, 0.64, 1) calc(0.35s + var(--d)) forwards; }
  @keyframes glint {
    to { opacity: 0.95; scale: 1; }
  }
  .ink-top { stop-color: color-mix(in oklab, var(--hot) 55%, white); }
  .ink-mid { stop-color: var(--hot); }
  .ink-low { stop-color: color-mix(in oklab, var(--hot) 78%, black); }
  .film-a { stop-color: oklch(0.86 0.13 330); }
  .film-b { stop-color: oklch(0.88 0.11 210); }
  .film-c { stop-color: oklch(0.9 0.13 110); }

  /* The pen is the mark itself: a bubble with BrandOrb's gradients riding the
     end of the ink. When the "2" is done it swells and pops. */
  .pen {
    position: absolute;
    width: 19cqw;
    height: 19cqw;
    translate: -50% -50%;
    border-radius: 999px;
    background:
      radial-gradient(circle at 34% 30%, oklch(1 0 0 / 0.8), transparent 42%),
      radial-gradient(circle at 65% 80%, color-mix(in oklab, var(--hot) 60%, transparent), transparent 70%),
      var(--hot);
    box-shadow: inset 0 0.5cqw 1cqw oklch(1 0 0 / 0.45), 0 2cqw 4cqw color-mix(in oklab, var(--hot) 35%, transparent);
    pointer-events: none;
    animation: pen-in 0.35s cubic-bezier(0.34, 1.56, 0.64, 1) var(--in) both;
  }
  .pen.done { animation: pen-pop 0.42s ease-out forwards; }
  @keyframes pen-in {
    from { scale: 0; }
    to { scale: 1; }
  }
  @keyframes pen-pop {
    0% { scale: 1; opacity: 1; }
    45% { scale: 1.45; opacity: 0.9; }
    100% { scale: 1.9; opacity: 0; }
  }

  /* A bubble of what is new. Its place comes from the frame loop as a
     translate from the field's centre; the hover is on the orb inside, so the
     two never fight over one transform. */
  .floater {
    position: absolute;
    left: 50%;
    top: 50%;
    width: var(--s);
    height: var(--s);
    margin: calc(var(--s) / -2) 0 0 calc(var(--s) / -2);
    padding: 0;
    border-radius: 999px;
    visibility: hidden;
    will-change: transform;
  }
  .floater.shown { visibility: visible; }
  .orb {
    position: absolute;
    inset: 0;
    border-radius: 999px;
    background:
      radial-gradient(circle at 34% 28%, oklch(1 0 0 / 0.85), transparent 46%),
      radial-gradient(circle at 65% 80%, color-mix(in oklab, var(--hot) 22%, transparent), transparent 70%),
      color-mix(in oklab, var(--bg) 80%, var(--hot));
    box-shadow:
      inset 0 -3px 8px color-mix(in oklab, var(--hot) 22%, transparent),
      0 6px 16px color-mix(in oklab, black 16%, transparent);
    transition: scale 0.2s cubic-bezier(0.34, 1.56, 0.64, 1), box-shadow 0.2s ease;
  }
  .floater.shown .orb { animation: blow 0.4s cubic-bezier(0.34, 1.56, 0.64, 1) both; }
  @keyframes blow {
    from { scale: 0.3; }
    to { scale: 1; }
  }
  .floater:hover .orb,
  .floater:focus-visible .orb {
    scale: 1.14;
    box-shadow:
      inset 0 -3px 8px color-mix(in oklab, var(--hot) 30%, transparent),
      0 0 0 3px color-mix(in oklab, var(--hot) 45%, transparent),
      0 10px 22px color-mix(in oklab, black 18%, transparent);
  }
  .floater:focus-visible { outline: none; }
  .orb img { position: absolute; inset: 16%; width: 68%; height: 68%; object-fit: contain; }
  .orb .own { inset: 4%; width: 92%; height: 92%; }
  .floater.shown .lit { opacity: 0; animation: light 0.6s ease 0.45s forwards; }
  /* What is coming: an outline, frosted, its character still clay. */
  .floater.coming .orb {
    background: color-mix(in oklab, var(--bg) 70%, transparent);
    backdrop-filter: blur(6px);
    border: 2px dashed color-mix(in oklab, var(--muted) 70%, transparent);
    box-shadow: none;
  }
  .label {
    position: absolute;
    top: calc(100% + 0.4rem);
    left: 50%;
    translate: -50% -4px;
    padding: 0.15rem 0.55rem;
    border-radius: 999px;
    background: var(--text);
    color: var(--bg);
    font-size: 0.75rem;
    font-weight: 700;
    white-space: nowrap;
    opacity: 0;
    pointer-events: none;
    transition: opacity 0.15s ease, translate 0.15s ease;
  }
  .floater:hover .label,
  .floater:focus-visible .label { opacity: 1; translate: -50% 0; }
  @keyframes light { to { opacity: 1; } }

  .words {
    position: relative;
    justify-self: center;
    display: grid;
    justify-items: center;
    gap: 0.6rem;
    max-width: 36rem;
    text-align: center;
    animation: words 0.6s ease var(--d) both;
  }
  @keyframes words {
    from { opacity: 0; transform: translateY(10px); }
    to { opacity: 1; transform: none; }
  }
  .words .title { font-size: 2.4rem; line-height: 1.1; margin: 0 0 0.4rem; }

  .go {
    padding: 0.6rem 1.6rem;
    border-radius: 12px;
    border: 1px solid color-mix(in oklab, var(--hot) 70%, black);
    background: var(--hot);
    color: oklch(0.99 0 0);
    font-weight: 650;
    font-size: 1rem;
    white-space: nowrap;
    transition: filter 0.15s ease, transform 0.1s ease;
  }
  .go:hover { filter: brightness(1.06); }
  .go:active { transform: translateY(1px); }

  /* ---- the tour ------------------------------------------------------------ */
  .tour { position: relative; display: grid; grid-template-rows: 1fr auto; min-height: 0; }
  .frame { position: relative; display: grid; place-items: center; overflow: hidden; padding: 0 1.5rem; }
  .slide { width: 100%; max-width: 44rem; text-align: center; }
  .scene {
    display: grid;
    place-items: center;
    align-content: center;
    gap: 0.4rem;
    height: 13rem;
    margin-bottom: 1.1rem;
    zoom: 1.5;
  }
  .chapter {
    display: inline-block;
    margin-bottom: 0.6rem;
    padding: 0.15rem 0.7rem;
    border-radius: 999px;
    font-size: 0.78rem;
    font-weight: 700;
    letter-spacing: 0.02em;
  }
  .chapter.new { background: color-mix(in oklab, var(--hot) 16%, transparent); color: color-mix(in oklab, var(--hot) 70%, var(--text)); }
  .chapter.coming { border: 1px dashed var(--muted); color: var(--muted); }
  .slide .title { font-size: 2.3rem; line-height: 1.1; margin: 0 0 0.75rem; }
  .slide .body {
    max-width: 35rem;
    min-height: 3.1em;
    margin: 0 auto;
    color: var(--muted);
    font-size: 1.05rem;
    line-height: 1.55;
  }

  .actions {
    position: relative;
    display: flex;
    align-items: center;
    gap: 0.6rem;
    width: 100%;
    max-width: 44rem;
    margin: 0 auto;
    padding: 1.25rem 1.5rem 2rem;
  }
  .grow { flex: 1; }

  /* ---- the icons: clay, lighting up (Onboarding's gesture) ---------------- */
  .art {
    position: relative;
    display: inline-block;
    width: var(--s);
    height: var(--s);
    flex: none;
    animation: pop 0.45s cubic-bezier(0.34, 1.56, 0.64, 1) both;
    animation-delay: calc(var(--d) * 0.4);
  }
  .art img { position: absolute; inset: 0; width: 100%; height: 100%; object-fit: contain; }
  .art .lit { opacity: 0; animation: light 0.6s ease forwards; animation-delay: var(--d); }
  @keyframes pop {
    from { transform: scale(0.6); opacity: 0; }
    to { transform: scale(1); opacity: 1; }
  }
  .bob { animation: pop 0.45s cubic-bezier(0.34, 1.56, 0.64, 1) both, bob 3.6s ease-in-out 0.5s infinite alternate; }
  @keyframes bob { from { translate: 0 0; } to { translate: 0 -8px; } }
  .nudge { animation: pop 0.45s ease both, nudge 1.4s ease-in-out 0.6s infinite; }
  .nudge.back { scale: -1 1; }
  @keyframes nudge { 50% { translate: 5px 0; } }
  /* Asleep: breathing slowly, lit (the character is there) but not awake. */
  .doze { animation: pop 0.45s ease both, doze 4.2s ease-in-out 0.5s infinite; }
  @keyframes doze { 50% { scale: 1.035 0.97; translate: 0 2px; } }

  .trio { display: flex; align-items: center; justify-content: center; gap: 1.5rem; }
  .tag { position: relative; display: flex; flex-direction: column; align-items: center; gap: 0.35rem; }
  .tag > span:last-child { color: var(--muted); font-size: 0.72rem; font-weight: 600; }

  /* team looks: the same little app in three teams' colours, with grain.
     Mixed into the page's background as the real backdrop is, so it reads
     right in both modes. */
  .looks { position: relative; display: flex; align-items: flex-end; gap: 0.7rem; padding-top: 1.6rem; }
  .looks-icon { position: absolute; top: -0.9rem; left: 50%; translate: -50% 0; z-index: 1; }
  .look {
    position: relative;
    display: flex;
    width: 7rem;
    height: 5rem;
    overflow: hidden;
    border: 1px solid color-mix(in oklab, var(--c) 35%, var(--line));
    border-radius: 10px;
    background: color-mix(in oklab, var(--bg) 70%, var(--c));
    box-shadow: 0 6px 14px color-mix(in oklab, black 12%, transparent);
    animation: pop 0.45s cubic-bezier(0.34, 1.56, 0.64, 1) var(--d) both;
  }
  .look.mid { height: 5.8rem; }
  .look::after {
    content: '';
    position: absolute;
    inset: 0;
    opacity: 0.35;
    mix-blend-mode: soft-light;
    background-image: url("data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' width='120' height='120'%3E%3Cfilter id='n'%3E%3CfeTurbulence type='fractalNoise' baseFrequency='0.9' numOctaves='2' stitchTiles='stitch'/%3E%3C/filter%3E%3Crect width='120' height='120' filter='url(%23n)'/%3E%3C/svg%3E");
  }
  .look-side { width: 22%; background: color-mix(in oklab, var(--c) 22%, transparent); }
  .look-main { display: flex; flex-direction: column; gap: 0.3rem; padding: 0.45rem 0.5rem; text-align: left; flex: 1; min-width: 0; }
  .look-main b { font-size: 0.66rem; color: color-mix(in oklab, var(--c) 55%, var(--text)); }
  .look-main .line { height: 0.32rem; background: color-mix(in oklab, var(--c) 30%, var(--line)); }
  .look-main .line.short { width: 60%; }

  /* the Brain: a click, and the private panel with its temporary artifacts */
  .brainbox {
    display: flex;
    flex-direction: column;
    gap: 0.4rem;
    width: 15rem;
    padding: 0.6rem 0.7rem 0.7rem;
    border: 1px solid var(--line);
    border-radius: 14px;
    background: var(--bg);
    box-shadow: 0 10px 24px color-mix(in oklab, black 16%, transparent);
    text-align: left;
    animation: pop 0.45s cubic-bezier(0.34, 1.56, 0.64, 1) 0.4s both;
  }
  .bb-head { display: flex; align-items: center; gap: 0.35rem; font-size: 0.72rem; }
  .bb-tabs { display: flex; gap: 0.25rem; }
  .bb-tabs i { white-space: nowrap; padding: 0.05rem 0.4rem; border-radius: 999px; font-style: normal; font-size: 0.58rem; font-weight: 600; color: var(--muted); border: 1px solid var(--line); }
  .bb-tabs i.on { color: var(--text); border-color: transparent; background: color-mix(in oklab, var(--hot) 18%, transparent); }
  .bb-row {
    display: flex;
    align-items: center;
    gap: 0.4rem;
    padding: 0.3rem 0.4rem;
    border-radius: 8px;
    background: var(--hover);
    animation: pop 0.4s ease var(--d) both;
  }
  .bb-row .line { height: 0.38rem; }
  .bb-pin { margin-left: auto; }

  /* check out: the binary or the skill, both ending on the paper */
  .ways { display: flex; flex-direction: column; align-items: stretch; gap: 0.3rem; }
  .way { display: flex; flex-direction: column; align-items: center; gap: 0.2rem; animation: pop 0.45s ease var(--d) both; }
  .way > span { color: var(--muted); font-size: 0.66rem; font-weight: 600; white-space: nowrap; }
  .way-cmd {
    display: flex;
    align-items: center;
    gap: 0.3rem;
    padding: 0.35rem 0.6rem;
    border-radius: 8px;
    background: oklch(0.2 0.01 270);
    color: oklch(0.92 0 0);
    font-size: 0.72rem;
    white-space: nowrap;
  }
  .way-cmd b { color: var(--hot); }
  .way-cmd.skill { background: var(--hover); color: var(--text); border: 1px solid var(--line); border-radius: 12px 12px 12px 4px; }
  .or { color: var(--muted); font-size: 0.62rem; text-align: center; text-transform: uppercase; letter-spacing: 0.08em; }

  /* bw beside the MCP server */
  .plus { color: var(--muted); font-size: 1.4rem; font-weight: 300; }
  .mcp {
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 0.15rem;
    padding: 0.6rem 0.8rem;
    border: 1px solid var(--line);
    border-radius: 14px;
    background: var(--hover);
    animation: pop 0.45s cubic-bezier(0.34, 1.56, 0.64, 1) var(--d) both;
  }
  .mcp b { font-size: 0.85rem; }
  .mcp span { color: var(--muted); font-size: 0.62rem; font-weight: 600; white-space: nowrap; }

  /* the skills, and the one command that installs them */
  /* An agent's prompt with its slash menu, always dark like a terminal. */
  .composer {
    width: 25rem;
    overflow: hidden;
    border-radius: 12px;
    background: oklch(0.2 0.01 270);
    color: oklch(0.92 0 0);
    text-align: left;
    box-shadow: 0 10px 24px color-mix(in oklab, black 22%, transparent);
    animation: pop 0.45s ease both;
  }
  .prompt-line {
    display: flex;
    align-items: center;
    gap: 0.35rem;
    padding: 0.55rem 0.75rem;
    border-bottom: 1px solid oklch(0.32 0.01 270);
  }
  .chev { color: var(--hot); font-weight: 700; }
  .typed { font-size: 0.85rem; opacity: 0; animation: light 0.1s ease 0.35s forwards; }
  .caret { width: 2px; height: 0.95rem; background: oklch(0.92 0 0); animation: blink 1s steps(2) infinite; }
  .slash-menu { display: flex; flex-direction: column; padding: 0.3rem; }
  .slash-row {
    display: flex;
    align-items: center;
    gap: 0.45rem;
    padding: 0.3rem 0.45rem;
    border-radius: 7px;
    opacity: 0;
    animation:
      light 0.25s ease var(--d) forwards,
      sel 4.4s linear var(--sel) infinite;
  }
  /* Each row is selected for a quarter of the loop, one after another. */
  @keyframes sel {
    0%, 24.9% { background: color-mix(in oklab, var(--hot) 26%, transparent); }
    25%, 100% { background: transparent; }
  }
  .slash-row code { font-size: 0.74rem; color: oklch(0.95 0 0); white-space: nowrap; }
  .slash-what { margin-left: auto; padding-left: 0.6rem; color: oklch(0.7 0 0); font-size: 0.62rem; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .install {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    max-width: 35rem;
    margin: 0.9rem auto 0;
    padding: 0.4rem 0.4rem 0.4rem 0.8rem;
    border: 1px solid var(--line);
    border-radius: 10px;
    background: var(--hover);
    text-align: left;
  }
  .install code { flex: 1; min-width: 0; overflow-x: auto; white-space: nowrap; font-size: 0.8rem; }
  .install-note { margin: 0.4rem auto 0; color: var(--muted); font-size: 0.85rem; }

  /* the weeks of a cycle, then the cooldown's, lit one after another */
  .weeks { display: flex; align-items: center; gap: 0.2rem; }
  .week { display: grid; place-items: center; border-radius: 999px; padding: 0.1rem; }
  .week.cool { margin-left: 0.15rem; }
  .week.now { box-shadow: 0 0 0 2px var(--hot); }
  .week-names { display: grid; grid-template-columns: 6fr 2fr; width: 100%; max-width: 23rem; }
  .week-names span { color: var(--muted); font-size: 0.68rem; font-weight: 600; border-top: 1.5px solid var(--line); padding-top: 0.2rem; margin: 0 0.3rem; }

  /* a Report on paper, ticked, then stamped */
  .flow { display: flex; align-items: center; justify-content: center; gap: 0.9rem; }
  .paper {
    position: relative;
    display: flex;
    flex-direction: column;
    gap: 0.55rem;
    width: 11rem;
    padding: 1rem 0.9rem 0.9rem;
    border: 1px solid var(--line);
    border-radius: 4px 14px 4px 4px;
    background: color-mix(in oklab, var(--bg) 88%, oklch(0.93 0.05 85));
    box-shadow: 0 6px 14px color-mix(in oklab, black 10%, transparent);
    rotate: -2deg;
    text-align: left;
    animation: pop 0.45s ease both 0.25s;
  }
  .line { display: block; height: 0.45rem; border-radius: 999px; background: var(--line); }
  .w70 { width: 70%; height: 0.6rem; margin-bottom: 0.2rem; }
  .todo { display: flex; align-items: center; gap: 0.45rem; }
  .box {
    position: relative;
    flex: none;
    width: 0.9rem;
    height: 0.9rem;
    border: 1.5px solid var(--muted);
    border-radius: 4px;
    animation: tick 0.3s ease var(--d) forwards;
  }
  .box::after {
    content: '';
    position: absolute;
    left: 0.22rem;
    top: 0.05rem;
    width: 0.3rem;
    height: 0.55rem;
    border: solid white;
    border-width: 0 2px 2px 0;
    rotate: 45deg;
    opacity: 0;
    animation: light 0.2s ease var(--d) forwards;
  }
  @keyframes tick { to { background: var(--hot); border-color: var(--hot); } }
  .stamp {
    position: absolute;
    right: -0.6rem;
    bottom: -0.7rem;
    padding: 0.1rem 0.5rem;
    border: 2px solid var(--hot);
    border-radius: 6px;
    color: var(--hot);
    font-size: 0.7rem;
    font-weight: 800;
    text-transform: uppercase;
    rotate: -10deg;
    opacity: 0;
    animation: stamp 0.35s cubic-bezier(0.34, 1.56, 0.64, 1) var(--d) forwards;
  }
  @keyframes stamp {
    from { opacity: 0; scale: 1.6; }
    to { opacity: 1; scale: 1; }
  }

  /* bw at work: a terminal, always dark, whatever the theme */
  .term {
    position: relative;
    display: grid;
    gap: 0.3rem;
    width: 15rem;
    padding: 0.5rem 0.8rem 0.8rem;
    border-radius: 10px;
    background: oklch(0.2 0.01 270);
    color: oklch(0.92 0 0);
    text-align: left;
    box-shadow: 0 8px 18px color-mix(in oklab, black 22%, transparent);
    animation: pop 0.45s ease both;
  }
  .term-bar { display: flex; gap: 0.3rem; margin-bottom: 0.2rem; }
  .term-bar i { width: 0.45rem; height: 0.45rem; border-radius: 999px; background: oklch(0.45 0 0); }
  .term code { font-size: 0.72rem; white-space: nowrap; opacity: 0; animation: light 0.25s ease var(--d) forwards; }
  .term code b { color: var(--hot); }
  .term code.ok { color: oklch(0.8 0.15 150); }
  .term-bot { position: absolute; top: -1.6rem; right: -1.4rem; }

  /* BubbleBar: its icon, and the Mac menu bar it lives in, opened */
  .app-icon {
    width: 104px;
    height: 104px;
    filter: drop-shadow(0 10px 18px color-mix(in oklab, black 25%, transparent));
    animation: pop 0.5s cubic-bezier(0.34, 1.56, 0.64, 1) 0.1s both, bob 3.6s ease-in-out 0.6s infinite alternate;
  }
  .mac { width: 15rem; text-align: left; animation: pop 0.45s ease 0.3s both; }
  .menubar {
    display: flex;
    align-items: center;
    gap: 0.4rem;
    height: 1.5rem;
    padding: 0 0.6rem;
    border-radius: 8px 8px 0 0;
    background: color-mix(in oklab, var(--hover) 70%, var(--line));
    backdrop-filter: blur(8px);
  }
  .mb-faint { width: 1.6rem; height: 0.3rem; border-radius: 999px; background: var(--line); }
  .mb-faint.short { width: 1rem; }
  .mb-icon { width: 1rem; height: 1rem; border-radius: 999px; box-shadow: 0 0 0 3px color-mix(in oklab, var(--hot) 30%, transparent); animation: breathe-icon 2.4s ease-in-out infinite alternate; }
  @keyframes breathe-icon { to { box-shadow: 0 0 0 5px color-mix(in oklab, var(--hot) 12%, transparent); } }
  .mb-time { font-size: 0.62rem; font-weight: 600; color: var(--muted); }
  .dropdown {
    display: flex;
    flex-direction: column;
    gap: 0.25rem;
    margin: 0.2rem 0 0 auto;
    width: 12rem;
    padding: 0.45rem;
    border: 1px solid var(--line);
    border-radius: 10px;
    background: var(--bg);
    box-shadow: 0 10px 24px color-mix(in oklab, black 18%, transparent);
  }
  .dd-head { font-size: 0.66rem; color: var(--muted); padding: 0 0.3rem; }
  .dd-row {
    display: flex;
    align-items: center;
    gap: 0.4rem;
    padding: 0.25rem 0.35rem;
    border-radius: 6px;
    opacity: 0;
    animation: light 0.3s ease var(--d) forwards;
  }
  .dd-row .line { height: 0.34rem; }
  .heat { flex: none; width: 0.55rem; height: 0.55rem; border-radius: 999px; background: var(--accent); }
  .dd-sep { height: 1px; margin: 0.1rem 0.3rem; background: var(--line); }
  .dd-row.waiting { background: color-mix(in oklab, var(--hot) 18%, transparent); font-size: 0.66rem; font-weight: 700; white-space: nowrap; }
  .credit { display: flex; align-items: center; justify-content: center; gap: 0.45rem; margin: 0.7rem auto 0; color: var(--muted); font-size: 0.88rem; }
  .credit a {
    display: inline-flex;
    align-items: center;
    gap: 0.4rem;
    padding: 0.2rem 0.65rem 0.2rem 0.2rem;
    border: 1px solid var(--line);
    border-radius: 999px;
    background: var(--hover);
    color: var(--text);
    font-weight: 700;
    text-decoration: none;
    transition: border-color 0.15s ease;
  }
  .credit a:hover { border-color: var(--hot); }
  .avatar { width: 1.75rem; height: 1.75rem; border-radius: 999px; object-fit: cover; box-shadow: 0 0 0 2px color-mix(in oklab, var(--hot) 45%, transparent); }

  /* coming: asleep, with its z's */
  .zz::after {
    content: 'z z';
    position: absolute;
    top: -0.4rem;
    right: -0.6rem;
    color: var(--muted);
    font-weight: 800;
    font-size: 0.85rem;
    letter-spacing: 0.15em;
    animation: zz 2.6s ease-in-out infinite;
  }
  @keyframes zz {
    0% { opacity: 0; translate: 0 6px; }
    40% { opacity: 1; }
    100% { opacity: 0; translate: 6px -10px; }
  }

  /* the collector: a small device with a screen and a buzzer */
  .device {
    position: relative;
    display: flex;
    align-items: center;
    gap: 0.7rem;
    padding: 0.8rem;
    border-radius: 16px;
    background: linear-gradient(160deg, color-mix(in oklab, var(--hover) 70%, white), var(--hover));
    border: 1px solid var(--line);
    box-shadow: 0 8px 18px color-mix(in oklab, black 12%, transparent);
    animation: pop 0.45s ease both;
  }
  .screen {
    display: flex;
    align-items: center;
    gap: 0.4rem;
    width: 9rem;
    height: 3.2rem;
    padding: 0 0.6rem;
    border-radius: 6px;
    background: oklch(0.16 0.01 250);
  }
  .pixel { color: oklch(0.85 0.12 220); font-family: ui-monospace, monospace; font-size: 0.68rem; line-height: 1.2; text-align: left; }
  .blink { width: 0.45rem; height: 0.45rem; flex: none; border-radius: 999px; background: var(--hot); animation: blink 1.2s steps(2) infinite; }
  @keyframes blink { 50% { opacity: 0; } }
  .knob { width: 1.3rem; height: 1.3rem; border-radius: 999px; background: var(--line); box-shadow: inset 0 -2px 3px color-mix(in oklab, black 18%, transparent); }
  .beep {
    position: absolute;
    right: 0.75rem;
    top: 50%;
    width: 1.8rem;
    height: 1.8rem;
    margin-top: -0.9rem;
    border: 2px solid color-mix(in oklab, var(--hot) 60%, transparent);
    border-radius: 999px;
    opacity: 0;
    animation: beep 1.8s ease-out var(--d) infinite;
  }
  @keyframes beep {
    from { opacity: 0.8; scale: 0.6; }
    to { opacity: 0; scale: 2.4; }
  }

  @media (max-width: 640px), (max-height: 680px) {
    .top { padding: 1rem; }
    .brand span { display: none; }
    /* Narrower 2, so the ring of bubbles still fits beside it. */
    .stage { width: min(36vh, 50vw, 340px); }
    .words .title, .slide .title { font-size: 1.75rem; }
    .slide .body { font-size: 0.95rem; }
    .scene { zoom: 1; height: 11rem; margin-bottom: 0.5rem; }
    .actions { gap: 0.4rem; padding: 1rem 1rem 1.5rem; }
    .go { padding: 0.55rem 1.1rem; }
    .dots { gap: 0.35rem; }
    /* Recomposed, not shrunk: the wide mock-ups fit the phone's width. */
    .composer { width: calc(100vw - 2rem); max-width: 25rem; }
    .app-icon { width: 64px; height: 64px; }
    .brainbox { width: min(15rem, calc(100vw - 8rem)); }
  }

  /* Reduced motion: the drawn "2", its bubbles at rest and lit, the words in
     place. The frame loop does not run (`still`). */
  @media (prefers-reduced-motion: reduce) {
    .two.inflated, .inflated .glint,
    .words, .floater.shown .orb, .floater.shown .lit, .art, .art .lit, .bob, .nudge, .doze,
    .look, .brainbox, .bb-row, .way, .mcp, .composer, .typed, .caret, .slash-row,
    .app-icon, .mac, .mb-icon, .dd-row,
    .paper, .box, .box::after, .stamp, .term, .term code, .zz::after, .device, .blink, .beep {
      animation: none;
    }
    .words, .floater.shown .lit, .art .lit, .term code, .stamp, .box::after, .typed, .slash-row, .dd-row { opacity: 1; }
    .inflated .glint { opacity: 0.95; scale: 1; }
    .orb, .L { transition: none; }
    .box { background: var(--hot); border-color: var(--hot); }
    .beep { display: none; }
  }
</style>
