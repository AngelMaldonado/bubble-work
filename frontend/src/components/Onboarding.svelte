<script lang="ts">
  // The welcome: what somebody new has to understand before their first board,
  // in two-line screens. A screen of its own and not a modal over the board: it
  // is a moment apart, with the mood of the door (SignIn).
  // It explains and does not block: it is skipped with one click and demands
  // founding nothing — belonging to nothing yet is a normal state (see App's
  // empty state), and the last step offers the same two exits as that state.
  //
  // The order is the model's: where work is seen (teams) and who decides what
  // in it, then project → bubble → thread, how a bubble deflates, and what all
  // that is for — finishing what matters: priority and fury. Then, where ideas
  // are dropped; for a lead, what they decide.
  //
  // Each icon enters in clay and lights up to its colour when its step
  // arrives: the same gesture `Icon` makes under the cursor, here without one.
  import { Dialog, Portal } from '@skeletonlabs/skeleton-svelte';
  import { t } from '../lib/i18n';
  import { fly } from 'svelte/transition';
  import { iconSrc, type IconName } from '../lib/icons';
  import { onboarding } from '../lib/onboarding.svelte';
  import { api } from '../lib/api';
  import { setupPrompt } from '../lib/connect';
  import Loading from './Loading.svelte';
  import BrandOrb from './BrandOrb.svelte';
  import RisingBubbles from './RisingBubbles.svelte';

  let {
    lead = false,
    role = 'member',
    fury = false,
    onconnect,
  }: {
    /** global lead or lead of some team: gets the planning steps */
    lead?: boolean;
    /** their highest role, to mark it «you» in the org chart */
    role?: 'global' | 'team' | 'member';
    /** AI fury is on */
    fury?: boolean;
    /** go connect their AI (Settings → Tokens) */
    onconnect: () => void;
  } = $props();

  type Scene = 'teams' | 'roles' | 'project' | 'bubble' | 'thread' | 'deflate' | 'finish' | 'fury' | 'ideas' | 'plan' | 'triage' | 'connect';
  type Step = { scene: Scene; title: string; body: string; lead?: boolean };

  const steps = $derived(
    ([
      {
        scene: 'teams',
        title: t('You work in teams'),
        body: t('Each team has its projects, its goals and its ideas, and one team\'s things do not mix with another\'s. A personal team is yours alone: nobody else sees it.'),
      },
      {
        scene: 'roles',
        title: t('Who sees and who decides'),
        body: t('The global lead sees every team. A team lead decides what goes first and invites others. A member does their part. A guest sees only their project.'),
      },
      {
        scene: 'project',
        title: t('A project gathers one body of work'),
        body: t('A project gathers everything of one body of work: its bubbles, its threads and its documents. You see the projects you were invited to.'),
      },
      {
        scene: 'bubble',
        title: t('A bubble groups tasks with one purpose'),
        body: t('It says what is true when it is done, who answers for it and by when. When it is met, it is closed.'),
      },
      {
        scene: 'thread',
        title: t('A thread is one concrete task'),
        body: t('Something done in hours or a few days. It has its own page with the plan, the steps to tick and the proof of what was done.'),
      },
      {
        scene: 'deflate',
        title: t('A bubble without progress deflates'),
        body: t('Moving a thread forward, ticking a step or adding proof inflates it. If nobody moves it, it cools down: hot, dormant, tombstone. Commenting does not count as progress.'),
      },
      {
        scene: 'finish',
        title: t('The goal is to finish what matters'),
        body: t('It is not about being busy, but about closing. Each bubble has a priority and a date, and the board puts on top what has to be finished first.'),
      },
      ...(fury
        ? [{
            scene: 'fury' as const,
            title: t('Fury points at what matters and is breaking'),
            body: t('A bubble that grows without finishing, goes overdue, is forgotten or is left without an owner gets angry. It calms down by finishing it or giving it an owner, not by moving the date.'),
          }]
        : []),
      {
        scene: 'ideas',
        title: t('And ideas, drop them here'),
        body: t('In My space, in the team\'s idea inbox or over WhatsApp. An idea is not a to-do: nobody owes it until it is decided to do it.'),
      },
      {
        scene: 'plan',
        lead: true,
        title: t('You set the priority and the order'),
        body: t('Each bubble serves a team goal. You decide how important and urgent it is, by when, and in what order it is done.'),
      },
      {
        scene: 'triage',
        lead: true,
        title: t('The team\'s ideas reach you'),
        body: t('In the Planner you see the idea inbox and decide which become work and which are discarded.'),
      },
      {
        scene: 'connect',
        title: t('Set up your AI'),
        body: t('Copy the prompt and paste it into your AI chat (Claude, Codex or Antigravity): it sets itself up and works here with you. What it does is done in your name.'),
      },
    ] satisfies Step[]).filter((s) => !('lead' in s) || lead),
  );

  let at = $state(0);
  let dir = $state(1);
  const step = $derived(steps[Math.min(at, steps.length - 1)]);
  const last = $derived(at >= steps.length - 1);

  // Reduced motion: the steps just appear. The CSS turns its own off separately.
  const still = typeof matchMedia === 'function' && matchMedia('(prefers-reduced-motion: reduce)').matches;

  function go(to: number) {
    if (to < 0 || to >= steps.length || to === at) return;
    dir = to > at ? 1 : -1;
    at = to;
  }
  // The first time, the app opens when the prompt is copied: setting up the AI
  // is the door. Skip and Esc lead to that step instead of closing. Seen again
  // from Settings, nothing is blocked.
  function skip() {
    if (gated) go(steps.length - 1);
    else onboarding.done();
  }
  function keys(e: KeyboardEvent) {
    if (!onboarding.open) return;
    if (e.key === 'ArrowRight') go(at + 1);
    else if (e.key === 'ArrowLeft') go(at - 1);
    else if (e.key === 'Escape' && gated) skip();
  }
  function settings() {
    onboarding.done();
    onconnect();
  }

  // Setting up the AI without leaving: the same as Settings → Agent (a token
  // and the prompt that configures it), without the word «token». The first
  // time the token is created on reaching the step; seen again, only when
  // asked, so as not to leave a new token every time somebody reviews it.
  // Copying is a separate click because the clipboard can only be written
  // inside the click.
  //
  // `failed`: no token or no clipboard. It opens anyway — locking somebody out
  // over our own failure is worse than entering without AI.
  let link = $state<'idle' | 'busy' | 'ready' | 'copied' | 'failed'>('idle');
  let linkErr = $state('');
  let prompt = $state('');
  const gated = $derived(!onboarding.replaying && link !== 'copied' && link !== 'failed');
  async function makeLink() {
    link = 'busy';
    try {
      const tok = await api.createToken(t('My assistant'), 90);
      prompt = await setupPrompt(`${location.origin}/mcp`, tok.token ?? '');
      link = 'ready';
    } catch (e) {
      linkErr = t('Your prompt could not be prepared ({error}). You can set it up later in Settings → Agent.', { error: (e as Error).message });
      link = 'failed';
    }
  }
  $effect(() => {
    if (step.scene === 'connect' && link === 'idle' && !onboarding.replaying) makeLink();
  });
  async function copyLink() {
    try {
      await navigator.clipboard.writeText(prompt);
      link = 'copied';
    } catch {
      linkErr = t('The browser did not allow copying. Select the prompt below, copy it by hand and paste it into your AI chat.');
      link = 'failed';
    }
  }

  // Sample teams, not the viewer's: a new person is usually in just one, and
  // with one you cannot see they are separate contexts.
  const sampleTeams = [t('IT'), t('Design'), t('HR')];
  // The org chart of ROLES, not of who reports to whom: a team is where work
  // is seen (README → Team).
  const chart: { key: 'global' | 'team' | 'member' | 'guest'; icon: IconName; name: string; n: number }[] = [
    { key: 'global', icon: 'key', name: t('Global lead'), n: 1 },
    { key: 'team', icon: 'compass', name: t('Team lead'), n: 2 },
    { key: 'member', icon: 'people', name: t('Member'), n: 3 },
    { key: 'guest', icon: 'door', name: t('Guest on a project'), n: 1 },
  ];
  const sources: IconName[] = ['pin', 'chat', 'robot'];
  // The same bubble, smaller and more sunken each time.
  const deflate: { band: string; icon: IconName; name: string; s: number; y: number }[] = [
    { band: 'hot', icon: 'fire', name: t('Hot'), s: 92, y: -18 },
    { band: 'dormant', icon: 'dormant', name: t('Dormant'), s: 64, y: 4 },
    { band: 'rip', icon: 'tombstone', name: t('Tombstone'), s: 40, y: 26 },
  ];
  const moods: { icon: IconName; name: string; s: number }[] = [
    { icon: 'zen', name: t('Calm'), s: 48 },
    { icon: 'irritated', name: t('Irritated'), s: 56 },
    { icon: 'furious', name: t('Furious'), s: 66 },
    { icon: 'unleashed', name: t('Unleashed'), s: 78 },
  ];
</script>

<svelte:window onkeydown={keys} />

{#snippet art(name: IconName, size: number, delay = 0, cls = '')}
  <span class="art {cls}" style="--s: {size}px; --d: {delay}ms">
    <img class="clay" src={iconSrc(name, 'clay')} alt="" />
    <img class="lit" src={iconSrc(name, 'tint')} alt="" />
  </span>
{/snippet}

<Dialog
  open={onboarding.open}
  onOpenChange={(e) => { if (!e.open) onboarding.done(); }}
  closeOnEscape={!gated}
  closeOnInteractOutside={false}>
  <Portal>
    <Dialog.Positioner class="fixed inset-0" style="z-index: var(--z-drawer)">
      <Dialog.Content class="welcome-screen">
        <RisingBubbles />
        <div class="top">
          <div class="brand"><BrandOrb size={26} /><span class="display">bubble.work</span></div>
          <div class="dots" role="tablist" aria-label={t('Steps')}>
            {#each steps as s, i (s.scene)}
              <button
                class="step-dot"
                class:on={i === at}
                class:past={i < at}
                role="tab"
                aria-selected={i === at}
                aria-label={t('Step {n} of {total}', { n: i + 1, total: steps.length })}
                onclick={() => go(i)}></button>
            {/each}
          </div>
          <span class="skip-slot">
            {#if !last}
              <button class="skip" onclick={skip}>{t('Skip')}</button>
            {/if}
          </span>
        </div>

        <div class="frame">
          {#key at}
            <div class="slide" in:fly={{ x: still ? 0 : dir * 48, duration: still ? 0 : 320 }}>
              <div class="scene" aria-hidden="true">
                {#if step.scene === 'teams'}
                  <div class="teams">
                    {#each sampleTeams as name, i (name)}
                      <div class="team-card" style="--d: {150 + i * 220}ms">
                        {@render art('people', 44, 300 + i * 220)}
                        <span class="team-name">{name}</span>
                        <span class="team-stuff">
                          {@render art('board', 22, 500 + i * 220)}
                          {@render art('target', 22, 600 + i * 220)}
                          {@render art('inbox', 22, 700 + i * 220)}
                        </span>
                      </div>
                    {/each}
                  </div>
                {:else if step.scene === 'roles'}
                  <div class="chart">
                    {#each chart as c, i (c.key)}
                      <div class="tier" class:guest={c.key === 'guest'} style="--d: {150 + i * 280}ms">
                        {#each Array(c.n) as _, j (j)}
                          <div class="node" class:me={c.key === role && j === 0}>
                            {@render art(c.icon, c.key === 'global' ? 40 : 30, 200 + i * 280)}
                            {#if c.key === role && j === 0}<span class="you">{t('you')}</span>{/if}
                          </div>
                        {/each}
                        <span class="tier-name">{c.name}</span>
                      </div>
                    {/each}
                  </div>
                {:else if step.scene === 'project'}
                  <div class="trio">
                    <div class="tag">{@render art('bubble', 56, 450)}<span>{t('bubbles')}</span></div>
                    <div class="tag">{@render art('board', 104, 150, 'bob')}<span>{t('project')}</span></div>
                    <div class="tag">{@render art('book', 56, 750)}<span>{t('documents')}</span></div>
                  </div>
                {:else if step.scene === 'bubble'}
                  <div class="trio">
                    <div class="tag">{@render art('target', 56, 600)}<span>{t('outcome')}</span></div>
                    <div class="tag">{@render art('bubble', 112, 150, 'bob')}<span>{t('bubble')}</span></div>
                    <div class="tag">{@render art('people', 56, 900)}<span>{t('owner')}</span></div>
                  </div>
                {:else if step.scene === 'thread'}
                  <div class="flow">
                    {@render art('bubble', 64, 100)}
                    {@render art('arrow', 40, 300, 'nudge')}
                    <div class="doc">
                      <span class="doc-icon">{@render art('thread', 44, 500, 'bob')}</span>
                      <span class="line w70"></span>
                      {#each [0, 1, 2] as i (i)}
                        <span class="todo">
                          <span class="box" style="--d: {900 + i * 650}ms"></span>
                          <span class="line" style="width: {[64, 48, 56][i]}%"></span>
                        </span>
                      {/each}
                    </div>
                  </div>
                {:else if step.scene === 'deflate'}
                  <div class="bands">
                    {#each deflate as b, i (b.band)}
                      <div class="band" style="--y: {b.y}px; --d: {200 + i * 450}ms">
                        <span class="orb band-{b.band}" style="--s: {b.s}px">
                          {@render art(b.icon, Math.round(b.s * 0.45), 200 + i * 450)}
                        </span>
                        <span class="band-name">{b.name}</span>
                      </div>
                    {/each}
                  </div>
                {:else if step.scene === 'finish'}
                  <div class="trio">
                    <div class="tag">{@render art('numbers', 56, 450)}<span>{t('priority')}</span></div>
                    <div class="tag">{@render art('trophy', 108, 150, 'bob')}<span>{t('finished')}</span></div>
                    <div class="tag">{@render art('calendar', 56, 750)}<span>{t('date')}</span></div>
                  </div>
                {:else if step.scene === 'fury'}
                  <div class="bands moods">
                    {#each moods as m, i (m.icon)}
                      <div class="band">
                        {@render art(m.icon, m.s, 150 + i * 380, i === 3 ? 'shake' : '')}
                        <span class="band-name">{m.name}</span>
                      </div>
                    {/each}
                  </div>
                {:else if step.scene === 'ideas'}
                  <div class="ideas">
                    <div class="sources">
                      {#each sources as n, i (n)}
                        <div class="source">
                          {@render art(n, 52, 120 + i * 140, 'bob')}
                          <span class="drop band-hot" style="--d: {i * 600}ms"></span>
                        </div>
                      {/each}
                    </div>
                    {@render art('inbox', 104, 600)}
                  </div>
                {:else if step.scene === 'plan'}
                  <div class="trio">
                    <div class="tag">{@render art('numbers', 56, 450)}<span>{t('importance')}</span></div>
                    <div class="tag">{@render art('target', 96, 150, 'bob')}<span>{t('objective')}</span></div>
                    <div class="tag">{@render art('compass', 56, 750)}<span>{t('order')}</span></div>
                  </div>
                {:else if step.scene === 'triage'}
                  <div class="flow">
                    {@render art('inbox', 84, 100)}
                    {@render art('arrow', 40, 300, 'nudge')}
                    <div class="fork">
                      {@render art('check', 56, 550, 'bob')}
                      {@render art('trash', 44, 800)}
                    </div>
                  </div>
                {:else}
                  <div class="flow">
                    {@render art('robot', 104, 150, 'bob')}
                    {@render art('arrow', 40, 400, 'nudge')}
                    {@render art('bubble', 76, 650)}
                  </div>
                {/if}
              </div>
              <Dialog.Title class="display title">{step.title}</Dialog.Title>
              <Dialog.Description class="body">{step.body}</Dialog.Description>
              {#if step.scene === 'connect' && (link === 'copied' || link === 'failed')}
                <p class="link-note" class:bad={link === 'failed'} role="status">
                  {#if link === 'copied'}
                    {t('✓ Copied. Paste it into your AI chat and follow what it says. You can see or remove this connection in Settings → Agent.')}
                  {:else}
                    {linkErr}
                  {/if}
                </p>
                {#if link === 'failed' && prompt}
                  <textarea class="prompt-box" readonly rows="4" onfocus={(e) => e.currentTarget.select()}>{prompt}</textarea>
                {/if}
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
            {#if link === 'copied'}
              <button class="btn preset-tonal-surface" onclick={copyLink}>{t('Copy again')}</button>
              <button class="go" {@attach (el: HTMLButtonElement) => el.focus()} onclick={() => onboarding.done()}>{t('Enter Bubble Work')}</button>
            {:else if link === 'failed'}
              <button class="btn preset-tonal-surface" onclick={settings}>{t('Go to Settings')}</button>
              <button class="go" onclick={() => onboarding.done()}>{t('Enter Bubble Work')}</button>
            {:else if link === 'idle'}
              <!-- Seen again: the token only when asked. -->
              <button class="btn preset-tonal-surface" onclick={() => onboarding.done()}>{t('Close')}</button>
              <button class="go" onclick={makeLink}>{t('Create my prompt')}</button>
            {:else}
              {#if onboarding.replaying}
                <button class="btn preset-tonal-surface" onclick={() => onboarding.done()}>{t('Close')}</button>
              {/if}
              <button class="go" {@attach (el: HTMLButtonElement) => el.focus()} disabled={link === 'busy'} onclick={copyLink}>
                {#if link === 'busy'}<Loading compact label={t('Preparing your prompt')} />{:else}{t('Copy prompt')}{/if}
              </button>
            {/if}
          {:else}
            {#key at}
              <button class="go" {@attach (el: HTMLButtonElement) => el.focus()} onclick={() => go(at + 1)}>{t('Next')}</button>
            {/key}
          {/if}
        </div>
      </Dialog.Content>
    </Dialog.Positioner>
  </Portal>
</Dialog>

<style>
  /* The whole screen, with the page's background: over the board, which is not
     seen behind it. Three rows: the brand and the steps, the stage, the buttons. */
  :global(.welcome-screen) {
    position: fixed;
    inset: 0;
    display: grid;
    grid-template-rows: auto 1fr auto;
    overflow: hidden;
    background: var(--bg);
  }

  .top {
    position: relative;
    display: grid;
    grid-template-columns: 1fr auto 1fr;
    align-items: center;
    padding: 1.25rem 1.75rem;
  }
  .brand { display: flex; align-items: center; gap: 0.55rem; font-size: 1.15rem; }
  .skip-slot { justify-self: end; }
  .dots { display: flex; gap: 0.5rem; }
  .step-dot {
    width: 0.6rem;
    height: 0.6rem;
    border-radius: 999px;
    background: var(--line);
    transition: width 0.25s ease, background 0.25s ease;
  }
  .step-dot.past { background: color-mix(in oklab, var(--hot) 45%, var(--line)); }
  .step-dot.on { width: 1.9rem; background: var(--hot); }
  .skip { color: var(--muted); font-size: 0.9rem; }
  .skip:hover { color: var(--text); text-decoration: underline; }

  .frame { position: relative; display: grid; place-items: center; overflow: hidden; padding: 0 1.5rem; }
  .slide { width: 100%; max-width: 44rem; text-align: center; }
  /* The stage, enlarged whole: each scene is drawn at card size, and `zoom`
     enlarges it with its distances and not just its icons. */
  .scene {
    display: grid;
    place-items: center;
    height: 13rem;
    margin-bottom: 1.25rem;
    zoom: 1.6;
  }
  .slide :global(.title) { font-size: 2.5rem; line-height: 1.1; margin-bottom: 0.75rem; }
  .slide :global(.body) {
    max-width: 34rem;
    /* Always three lines: with two, the text jumped in height between steps. */
    min-height: 4.5em;
    margin: 0 auto;
    color: var(--muted);
    font-size: 1.08rem;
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
  /* The app's accent, like the door's button (SignIn). */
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
  .go:hover:not(:disabled) { filter: brightness(1.06); }
  .go:disabled { opacity: 0.7; }
  .link-note {
    max-width: 34rem;
    margin: 0.75rem auto 0;
    padding: 0.6rem 0.9rem;
    border-radius: 10px;
    background: color-mix(in oklab, var(--hot) 12%, transparent);
    font-size: 0.92rem;
    line-height: 1.45;
  }
  .prompt-box {
    display: block;
    width: 100%;
    max-width: 34rem;
    margin: 0.6rem auto 0;
    padding: 0.5rem 0.7rem;
    border: 1px solid var(--line);
    border-radius: 8px;
    background: var(--hover);
    font-size: 0.75rem;
    resize: none;
  }
  .link-note.bad { background: color-mix(in oklab, var(--color-error-500) 14%, transparent); }
  .go:active { transform: translateY(1px); }

  @media (max-width: 640px), (max-height: 680px) {
    .scene { zoom: 1.1; margin-bottom: 0.5rem; }
    .slide :global(.title) { font-size: 1.8rem; }
    .slide :global(.body) { font-size: 0.95rem; }
    .brand span { display: none; }
    .go { padding: 0.55rem 1.1rem; }
    .actions { gap: 0.4rem; padding-inline: 1rem; }
  }

  /* ---- the icon: enters in clay and lights up ---------------------------- */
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
  @keyframes light { to { opacity: 1; } }

  .bob { animation: pop 0.45s cubic-bezier(0.34, 1.56, 0.64, 1) both, bob 3.6s ease-in-out 0.5s infinite alternate; }
  @keyframes bob { from { translate: 0 0; } to { translate: 0 -8px; } }
  .sink { animation: pop 0.45s ease both, sink 2.4s ease-in-out 0.8s forwards; }
  @keyframes sink { to { translate: 0 6px; filter: saturate(0.4); } }
  .nudge { animation: pop 0.45s ease both, nudge 1.4s ease-in-out 0.6s infinite; }
  @keyframes nudge { 50% { translate: 5px 0; } }
  .shake { animation: pop 0.45s ease both, shake 0.5s ease-in-out 1.6s 3; }
  @keyframes shake { 25% { rotate: -8deg; } 75% { rotate: 8deg; } }

  /* ---- teams: each its own card ----------------------------------------- */
  .teams { display: flex; gap: 1rem; }
  .team-card {
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 0.2rem;
    width: 7.5rem;
    padding: 0.75rem 0.5rem 0.6rem;
    border: 1px solid var(--line);
    border-radius: 14px;
    background: var(--hover);
    animation: pop 0.45s cubic-bezier(0.34, 1.56, 0.64, 1) var(--d) both;
  }
  .team-name { max-width: 100%; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-size: 0.8rem; font-weight: 700; }
  .team-stuff { display: flex; gap: 0.3rem; margin-top: 0.35rem; }

  /* ---- org chart of roles ----------------------------------------------- */
  .chart { display: flex; flex-direction: column; align-items: center; gap: 0.45rem; }
  .tier {
    position: relative;
    display: flex;
    align-items: center;
    gap: 0.6rem;
    animation: pop 0.45s ease var(--d) both;
  }
  /* The tier's name on the right, off-centre: the nodes stay aligned like a
     tree. */
  .tier-name {
    position: absolute;
    left: calc(100% + 0.7rem);
    color: var(--muted);
    font-size: 0.68rem;
    font-weight: 600;
    white-space: nowrap;
  }
  .tier + .tier::before {
    content: '';
    position: absolute;
    top: -0.45rem;
    left: 50%;
    height: 0.45rem;
    border-left: 1.5px solid var(--line);
  }
  .tier.guest::before { border-left-style: dashed; }
  .tier.guest .node { border-style: dashed; }
  .node {
    position: relative;
    display: grid;
    place-items: center;
    padding: 0.2rem;
    border: 1.5px solid var(--line);
    border-radius: 999px;
    background: var(--hover);
  }
  .node.me { border-color: var(--hot); border-width: 2px; }
  .you {
    position: absolute;
    top: -0.55rem;
    right: -0.7rem;
    padding: 0 0.3rem;
    border-radius: 999px;
    background: var(--hot);
    color: white;
    font-size: 0.58rem;
    font-weight: 700;
  }

  /* ---- deflating: the bubble shrinks and sinks -------------------------- */
  .orb {
    display: grid;
    place-items: center;
    width: var(--s);
    height: var(--s);
    border-radius: 999px;
    /* The same gradients as the bubbles on the board and at the door. */
    background:
      radial-gradient(circle at 34% 30%, oklch(1 0 0 / 0.65), transparent 45%),
      radial-gradient(circle at 65% 80%, color-mix(in oklab, var(--accent) 60%, transparent), transparent 70%),
      color-mix(in oklab, var(--accent) 38%, transparent);
    animation: inflate 0.6s cubic-bezier(0.34, 1.56, 0.64, 1) both;
    animation-delay: var(--d);
  }
  @keyframes inflate {
    from { transform: scale(0.3); opacity: 0; }
    to { transform: scale(1); opacity: 1; }
  }
  /* The hot one breathes: it is still alive. */
  .orb.band-hot { animation: inflate 0.6s cubic-bezier(0.34, 1.56, 0.64, 1) var(--d) both, breathe 2.8s ease-in-out 1s infinite alternate; }
  @keyframes breathe { to { transform: scale(1.06); } }
  .moods { align-items: flex-end; }

  /* ---- ideas: they fall into the inbox ---------------------------------- */
  .ideas { display: flex; flex-direction: column; align-items: center; gap: 1.6rem; }
  .sources { display: flex; gap: 2.5rem; }
  .source { position: relative; display: grid; place-items: center; }
  .drop {
    position: absolute;
    top: 100%;
    width: 10px;
    height: 10px;
    border-radius: 999px;
    background: var(--accent);
    opacity: 0;
    animation: fall 1.8s ease-in var(--d) infinite;
  }
  @keyframes fall {
    0% { transform: translateY(0); opacity: 0; }
    20% { opacity: 1; }
    100% { transform: translateY(3.2rem); opacity: 0; }
  }

  /* ---- work: the document gets ticked ----------------------------------- */
  .flow { display: flex; align-items: center; justify-content: center; gap: 0.9rem; }
  .doc {
    position: relative;
    display: flex;
    flex-direction: column;
    gap: 0.55rem;
    width: 11rem;
    padding: 1rem 0.9rem 0.9rem;
    border: 1px solid var(--line);
    border-radius: 12px;
    background: var(--hover);
    text-align: left;
    animation: pop 0.45s ease both 0.25s;
  }
  .doc-icon { position: absolute; top: -1.3rem; right: -1.1rem; }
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

  /* ---- heat: each band floats at its height ----------------------------- */
  .bands { display: flex; align-items: center; gap: 1.4rem; }
  .band { display: flex; flex-direction: column; align-items: center; gap: 0.35rem; translate: 0 var(--y); }
  .band-name, .tag span { color: var(--muted); font-size: 0.72rem; font-weight: 600; }

  .trio { display: flex; align-items: center; justify-content: center; gap: 1.6rem; }
  .tag { display: flex; flex-direction: column; align-items: center; gap: 0.35rem; }
  .fork { display: flex; flex-direction: column; align-items: center; gap: 0.5rem; }

  @media (prefers-reduced-motion: reduce) {
    .art, .art .lit, .bob, .sink, .nudge, .shake, .doc, .box, .box::after, .orb, .team-card, .tier { animation: none; opacity: 1; }
    .art .lit { opacity: 1; }
    .box { background: var(--hot); border-color: var(--hot); }
    .drop { display: none; }
  }
</style>
