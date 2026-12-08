<script lang="ts">
  // The demo bubble: development only (main.ts mounts it under `vite dev`).
  // One floating control to see the app in different use cases: who is
  // looking, which features are on, the AI's moods and the Watcher, and the
  // edge states. Real where the dev server can make it so (internal/devdemo),
  // forced in the browser where it cannot (lib/demo.svelte.ts).
  import FilterPick from './FilterPick.svelte';
  import { PAPERS } from '../lib/paper';
  import { forcePaper, paperDev, showWrapUpAgain } from '../lib/paperDev.svelte';
  import { api, type Soul } from '../lib/api';
  import { active, backHome, clearOverrides, demo, dev, lookAs, override } from '../lib/demo.svelte';
  import { TEAM_FEATURES } from '../lib/features';
  import { OPTIONAL } from '../lib/sidebar.svelte';
  import { teams, ALL_TEAMS } from '../lib/teams.svelte';
  import { theme, type Mode } from '../lib/theme.svelte';
  import { i18n, t } from '../lib/i18n';
  import { releaseWelcome } from '../lib/releaseWelcome.svelte';
  import { cycleDev, forcePhase, playSuperCut } from '../lib/cycleDev.svelte';

  /** Forgets that the Super Cut scene was seen in the team in view: the next
   *  load in a cooldown shows it as it will to everyone. */
  function forgetSuperCut() {
    try {
      for (const k of Object.keys(localStorage)) if (k.startsWith(`bw:supercut:${team?.id}:`)) localStorage.removeItem(k);
    } catch { /* private mode */ }
    location.reload();
  }

  type Persona = { key: string; name: string; email: string; exists: boolean };

  let open = $state(false);
  let kit = $state<{ personas: Persona[]; ai: boolean; long: boolean; dump: number } | null>(null);
  let souls = $state<Soul[]>([]);
  let busy = $state('');
  let msg = $state('');

  async function load() {
    try {
      kit = await dev('/api/dev/demo');
      msg = '';
    } catch (e) {
      msg = (e as Error).message;
    }
    // The catalogue for the wrap-up styles; it may fail while failures are forced.
    if (!souls.length) souls = await api.watcherSouls().then((r) => r.souls).catch(() => []);
  }
  $effect(() => { if (open && !kit) load(); });

  // The team the demo works on: the one in view (not "All teams").
  // The same one CycleFrame draws on in "All teams" (App.svelte).
  const team = $derived(teams.current && teams.current !== ALL_TEAMS ? teams.team : teams.sharedTeams[0]);

  async function act(label: string, run: () => Promise<unknown>, reload = true) {
    busy = label;
    msg = '';
    try {
      await run();
      if (reload) location.reload();
    } catch (e) {
      msg = (e as Error).message;
    } finally {
      busy = '';
    }
  }

  const PEOPLE: { key: string; label: string; hint: string }[] = [
    { key: 'lead', label: t('Team lead'), hint: t('leads the team in view, not every team') },
    { key: 'member', label: t('Member'), hint: t('in the team in view, with two threads of their own') },
    { key: 'multi', label: t('Two teams'), hint: t('a member of the team in view and of another: All teams') },
    { key: 'newcomer', label: t('Newcomer'), hint: t('just joined, never onboarded: what someone new sees') },
  ];
  // The Dump's use cases (internal/devdemo/dump.go).
  const DUMP = [
    { k: 'busy', label: t('busy'), hint: t('labelled as the Dumper leaves it: themes, repeats, every kind, fresh, faint and archived, a pinned theme, unread items, the global bucket') },
    { k: 'raw', label: t('raw'), hint: t('the same captures with the Dumper off: all unsorted') },
    { k: 'ai', label: t('real Dumper'), hint: t('the same captures labelled live by the demo AI, embeddings included') },
    { k: 'work', label: t('watch it sort'), hint: t('raw captures, then the Dumper labels one every 1.5 s: its avatar works and the map fills dot by dot') },
    { k: 'fail', label: t('make it fail'), hint: t('one label against a wrong key: the avatar shows the error') },
    { k: 'clear', label: t('clear'), hint: t('takes the demo captures away') },
  ];
  // The betting table's use case (internal/devdemo/betting.go).
  const BETTING = [
    { k: 'seed', label: t('seed a real Dump'), hint: t('resets the game and fills the Dump with a company’s real-looking brain dump, labelled: strong signals, dreams, projects, old ideas, voice notes. Then craft your hand from it') },
    { k: 'deal', label: t('deal a game'), hint: t('switches the betting table on: drafts in your hand (one passed), pitches on the felt, bets in the pot and in the cycle in play') },
    { k: 'reset', label: t('reset'), hint: t('takes every demo pitch, crafted card, bet and demo capture away, and forgets what was thrown to the bottom of the deck. Never yours') },
  ];
  const FEATURE_VALUES = [{ v: '', label: t('inherit') }, { v: 'on', label: t('on') }, { v: 'off', label: t('off') }];

  const o = $derived(demo.o);
  const n = $derived(active());

  // ---- dragging: it moves out of the way, and snaps to a side ----
  // Where it rests: a side of the screen and a distance from the bottom,
  // remembered. While dragged it follows the pointer; let go, it springs to
  // the nearer side.
  const POS = 'bubble.demo.pos';
  const ORB = 52;
  const MARGIN = 8;
  const GAP = 10;
  let vw = $state(innerWidth);
  let vh = $state(innerHeight);
  let rest = $state((() => {
    try {
      const p = JSON.parse(localStorage.getItem(POS) ?? '');
      if ((p?.side === 'left' || p?.side === 'right') && typeof p?.bottom === 'number') return p as { side: 'left' | 'right'; bottom: number };
      // What it remembered before snapping: a distance from the right edge.
      if (typeof p?.right === 'number' && typeof p?.bottom === 'number') {
        return { side: (p.right > innerWidth / 2 ? 'left' : 'right') as 'left' | 'right', bottom: p.bottom as number };
      }
    } catch { /* first time */ }
    return { side: 'right' as 'left' | 'right', bottom: 16 };
  })());
  const clampY = (v: number) => Math.min(Math.max(MARGIN, v), Math.max(MARGIN, vh - ORB - MARGIN));
  const clampX = (v: number) => Math.min(Math.max(MARGIN, v), Math.max(MARGIN, vw - ORB - MARGIN));
  // While dragging: where the pointer has it (left, bottom).
  let dragAt = $state<{ left: number; bottom: number } | null>(null);
  const left = $derived(dragAt ? dragAt.left : rest.side === 'left' ? MARGIN : vw - ORB - MARGIN);
  const bottom = $derived(clampY(dragAt ? dragAt.bottom : rest.bottom));
  const onLeft = $derived(dragAt ? left + ORB / 2 < vw / 2 : rest.side === 'left');
  // The panel opens where there is more room, above or below, and is never
  // taller than that room: nothing of it is cut off by the screen.
  const orbTop = $derived(vh - bottom - ORB);
  const roomAbove = $derived(orbTop - GAP - MARGIN);
  const roomBelow = $derived(vh - (orbTop + ORB) - GAP - MARGIN);
  const below = $derived(roomBelow > roomAbove);
  const panelStyle = $derived(
    `${onLeft ? `left: ${MARGIN}px` : `right: ${MARGIN}px`}; ` +
    (below ? `top: ${orbTop + ORB + GAP}px; ` : `bottom: ${vh - orbTop + GAP}px; `) +
    `max-height: ${Math.max(160, Math.min(704, below ? roomBelow : roomAbove))}px`,
  );

  let drag: { id: number; x: number; y: number; left: number; bottom: number } | null = null;
  let moved = false;
  let landing = $state(false);
  function down(e: PointerEvent) {
    if (e.button !== 0) return;
    drag = { id: e.pointerId, x: e.clientX, y: e.clientY, left, bottom };
    moved = false;
    (e.currentTarget as HTMLElement).setPointerCapture(e.pointerId);
  }
  function move(e: PointerEvent) {
    if (!drag || e.pointerId !== drag.id) return;
    const dx = e.clientX - drag.x;
    const dy = e.clientY - drag.y;
    if (!moved && Math.hypot(dx, dy) < 4) return;
    moved = true;
    dragAt = { left: clampX(drag.left + dx), bottom: clampY(drag.bottom - dy) };
  }
  function up(e: PointerEvent) {
    if (!drag || e.pointerId !== drag.id) return;
    drag = null;
    if (!moved || !dragAt) return;
    rest = { side: dragAt.left + ORB / 2 < vw / 2 ? 'left' : 'right', bottom: dragAt.bottom };
    dragAt = null;
    // The spring to the side, then a little squash where it lands.
    landing = false;
    requestAnimationFrame(() => (landing = true));
    setTimeout(() => (landing = false), 700);
    try { localStorage.setItem(POS, JSON.stringify(rest)); } catch { /* private mode */ }
  }
  // A drag is not a click: letting go after moving does not open the panel.
  function toggle() {
    if (moved) { moved = false; return; }
    open = !open;
  }
</script>

<svelte:window onresize={() => { vw = innerWidth; vh = innerHeight; }} />

<div class="demo" class:open>
  {#if open}
    <div class="panel" class:below class:on-left={onLeft} role="dialog" aria-label={t('Demo')} style={panelStyle}>
      <header>
        <b>{t('Demo')}</b>
        <span class="faint">{t('development only')}</span>
        <button class="x" onclick={() => (open = false)} aria-label={t('Close')}>✕</button>
      </header>

      {#if demo.as}
        <div class="as">
          <span>{t('Looking as {name}', { name: demo.as })}</span>
          <button class="btn btn-sm preset-filled-primary-500" onclick={backHome}>{t('Back to me')}</button>
        </div>
      {/if}

      <section>
        <h4>{t('Who is looking')}</h4>
        <div class="chips">
          <button class:sel={!demo.as} disabled={!demo.as} onclick={backHome} title={t('the person in .env, a global lead')}>{t('Me (global lead)')}</button>
          {#each PEOPLE as p (p.key)}
            <button class:sel={demo.as === kit?.personas.find((x) => x.key === p.key)?.name} disabled={!!busy} title={p.hint}
              onclick={() => act(p.key, () => lookAs(p.key, team?.id ?? ''), false)}>{p.label}</button>
          {/each}
        </div>
        <p class="hint">{t('Made on first use, in {team}. Their data is real: what you see is what they would.', { team: team?.name ?? '—' })}</p>
      </section>

      <section>
        <h4>{t('Features in {team}', { team: team?.name ?? '—' })}</h4>
        {#each TEAM_FEATURES as f (f.key)}
          <div class="row">
            <span class="name">{f.label}</span>
            <span class="seg">
              {#each FEATURE_VALUES as v (v.v)}
                <button class:sel={(team?.features?.[f.key] ?? '') === v.v} disabled={!!busy || !team}
                  onclick={() => team && act(f.key, () => dev('/api/dev/demo/feature', { team: team.id, key: f.key, value: v.v }))}>{v.label}</button>
              {/each}
            </span>
          </div>
        {/each}
        <div class="row">
          <span class="name">{t('Sidebar views')}</span>
          <span class="seg">
            <button disabled={!!busy} onclick={() => act('views', () => api.setPrefs({ sidebar: [...OPTIONAL] }))}>{t('all')}</button>
            <button disabled={!!busy} onclick={() => act('views', () => api.setPrefs({ sidebar: [] }))}>{t('none')}</button>
          </span>
        </div>
        <div class="row">
          <span class="name">{t('Theme')}</span>
          <span class="seg">
            {#each [['light', t('light')], ['dark', t('dark')], ['system', t('system')]] as [m, label] (m)}
              <button class:sel={theme.mode === m} onclick={() => theme.set(m as Mode)}>{label}</button>
            {/each}
          </span>
        </div>
        <div class="row">
          <span class="name">{t('Language')}</span>
          <span class="seg">
            {#each ['en', 'es'] as l (l)}
              <button class:sel={i18n.lang === l} disabled={!!busy}
                onclick={() => act('lang', async () => { await api.setPrefs({ language: l as 'en' | 'es' }); i18n.set(undefined, l); }, false)}>{l}</button>
            {/each}
          </span>
        </div>
      </section>

      <section>
        <h4>{t('Fury and the Watcher')}</h4>
        <div class="row">
          <span class="name">{t('Demo AI')}</span>
          <span class="seg">
            <button class:sel={kit?.ai} disabled={!!busy} onclick={() => act('ai', () => dev('/api/dev/demo/ai', { on: true }), false).then(load)}>{t('on')}</button>
            <button class:sel={kit && !kit.ai} disabled={!!busy} onclick={() => act('ai', () => dev('/api/dev/demo/ai', { on: false }), false).then(load)}>{t('off')}</button>
          </span>
        </div>
        <p class="hint">{t('An AI inside the dev server: no proxy, no key. Grill Me talks to it too while it is on.')}</p>
        <button class="btn btn-sm preset-filled-primary-500 wide" disabled={!!busy || !team}
          onclick={() => team && act('wrap', async () => {
            const r = await dev<{ status?: string; calls?: number; error?: string }>('/api/dev/demo/wrap', { team: team.id, days: 14 });
            if (r.status !== 'done') throw new Error(t('The run ended {status}: {error}', { status: r.status ?? '?', error: r.error || t('nothing moved in 14 days') }));
          })}>
          {busy === 'wrap' ? t('Wrapping up…') : t('Wrap up the last 14 days of {team}', { team: team?.name ?? '—' })}
        </button>
        <p class="hint">{t('A real run: turns on the demo AI, AI fury, the Watcher and its lead summary, and writes the wrap-up, the adjustments, the lead summary and each member\'s message.')}</p>

        <div class="row">
          <span class="name">{t('AI head')}</span>
          <span class="seg">
            <button class:sel={o.fury === undefined} onclick={() => override({ fury: undefined })}>{t('real')}</button>
            {#each [0, 1, 2, 3] as l (l)}
              <button class:sel={o.fury === l} onclick={() => override({ fury: l as 0 | 1 | 2 | 3 })}>{l}</button>
            {/each}
          </span>
        </div>
        <div class="row">
          <span class="name">{t('Watcher')}</span>
          <span class="seg">
            <button class:sel={o.watcher === undefined} onclick={() => override({ watcher: undefined })}>{t('real')}</button>
            <button class:sel={o.watcher === 'none'} onclick={() => override({ watcher: 'none' })}>{t('none')}</button>
            <button class:sel={o.watcher === 1} onclick={() => override({ watcher: 1 })}>+1</button>
            <button class:sel={o.watcher === -1} onclick={() => override({ watcher: -1 })}>−1</button>
          </span>
        </div>
        <div class="row">
          <span class="name">{t('My wrap-up')}</span>
          <span class="pick">
            <FilterPick items={[{ value: '-', label: t('real') }, ...souls.map((s) => ({ value: s.key, label: `${s.emoji} ${s.name}` }))]}
              value={o.style ?? '-'} allowEmpty={false} label={t('My wrap-up')} onchange={(v) => override({ style: v === '-' ? undefined : v })} />
          </span>
        </div>
        <!-- The sheet at the foot of the sidebar: today's paper or any, and
             shown again after reading it. Live, no reload. -->
        <div class="row">
          <span class="name">{t('Wrap-up paper')}</span>
          <span class="seg">
            <button class:sel={!paperDev.paper} onclick={() => forcePaper('')}>{t('today')}</button>
            {#each PAPERS as p (p)}
              <button class:sel={paperDev.paper === p} onclick={() => { forcePaper(p); showWrapUpAgain(); }}>{p}</button>
            {/each}
          </span>
        </div>
        <div class="row">
          <span class="name"></span>
          <span class="seg"><button onclick={showWrapUpAgain}>{t('Show it again')}</button></span>
        </div>
        <p class="hint">{t('With no wrap-up written yet, pick a style in My wrap-up or turn on sample Lead summaries.')}</p>
        <div class="row">
          <span class="name">{t('Lead summaries')}</span>
          <span class="seg">
            <button class:sel={!o.leads} onclick={() => override({ leads: undefined })}>{t('real')}</button>
            <button class:sel={o.leads} onclick={() => override({ leads: true })}>{t('sample')}</button>
          </span>
        </div>
      </section>

      <section>
        <h4>{t('The Dump')}</h4>
        <div class="row">
          <span class="name">{t('Use case')}</span>
          <span class="seg">
            {#each DUMP as d (d.k)}
              <button disabled={!!busy || !team} title={d.hint}
                onclick={() => team && act('dump', async () => {
                  await dev('/api/dev/demo/dump', { team: team.id, scenario: d.k });
                  if (d.k !== 'clear') location.assign('/dump');
                  else location.reload();
                }, false)}>{busy === 'dump' ? '…' : d.label}</button>
            {/each}
          </span>
        </div>
        <div class="row">
          <span class="name">{t('Betting table')}</span>
          <span class="seg">
            {#each BETTING as d (d.k)}
              <button disabled={!!busy || !team} title={d.hint}
                onclick={() => team && act('betting', async () => {
                  await dev('/api/dev/demo/betting', { team: team.id, scenario: d.k });
                  try { localStorage.setItem('bubble.planner.view', 'betting'); } catch { /* private window */ }
                  if (d.k !== 'reset') location.assign('/planner');
                  else location.reload();
                }, false)}>{busy === 'betting' ? '…' : d.label}</button>
            {/each}
          </span>
        </div>
        <div class="row">
          <span class="name">{t('Watcher avatar')}</span>
          <span class="seg">
            <button class:sel={!o.watcherMood} onclick={() => override({ watcherMood: undefined })}>{t('real')}</button>
            <button class:sel={o.watcherMood === 'working'} onclick={() => override({ watcherMood: 'working' })}>{t('working')}</button>
            <button class:sel={o.watcherMood === 'asleep'} onclick={() => override({ watcherMood: 'asleep' })}>{t('asleep')}</button>
            <button class:sel={o.watcherMood === 'error'} onclick={() => override({ watcherMood: 'error' })}>{t('error')}</button>
          </span>
        </div>
        <div class="row">
          <span class="name">{t('Dumper avatar')}</span>
          <span class="seg">
            <button class:sel={!o.dumper} onclick={() => override({ dumper: undefined })}>{t('real')}</button>
            <button class:sel={o.dumper === 'working'} onclick={() => override({ dumper: 'working' })}>{t('working')}</button>
            <button class:sel={o.dumper === 'asleep'} onclick={() => override({ dumper: 'asleep' })}>{t('asleep')}</button>
            <button class:sel={o.dumper === 'error'} onclick={() => override({ dumper: 'error' })}>{t('error')}</button>
          </span>
        </div>
        <p class="hint">{kit?.dump ? t('{n} demo captures in the Dump now.', { n: kit.dump }) : t('Seeds the Dump of {team} and opens it; another use case replaces the demo captures, never yours.', { team: team?.name ?? '—' })}</p>
      </section>

      <section>
        <h4>{t('Cycle in {team}', { team: team?.name ?? '—' })}</h4>
        <div class="row">
          <span class="name">{t('Frame')}</span>
          <span class="seg">
            <button class:sel={!cycleDev.phase} onclick={() => forcePhase('')}>{t('real')}</button>
            <button class:sel={cycleDev.phase === 'building'} onclick={() => forcePhase('building')}>{t('building')}</button>
            <button class:sel={cycleDev.phase === 'ending'} onclick={() => forcePhase('ending')}>{t('about to end')}</button>
            <button class:sel={cycleDev.phase === 'cooldown'} onclick={() => forcePhase('cooldown')}>{t('cooldown')}</button>
          </span>
        </div>
        <button class="btn btn-sm preset-filled-primary-500 wide" disabled={!team} onclick={() => { open = false; playSuperCut('sample'); }}>{t('Play Super Cut')}</button>
        <div class="row">
          <span class="name"></span>
          <span class="seg">
            <button disabled={!team} title={t('nothing was left open')} onclick={() => { open = false; playSuperCut('clean'); }}>{t('clean cut')}</button>
            <button disabled={!team} title={t('what Super Cut really closed in the last cycle that ended')} onclick={() => { open = false; playSuperCut('real'); }}>{t('real cut')}</button>
            <button disabled={!team} title={t('the next load in a cooldown shows it as to everyone')} onclick={forgetSuperCut}>{t('Forget I saw it')}</button>
          </span>
        </div>
        <p class="hint">{t('The frame follows the team in view. Playing the scene marks nothing as seen; Play uses sample bets.')}</p>
      </section>

      <section>
        <h4>{t('Release welcome')}</h4>
        <button class="btn btn-sm preset-filled-primary-500 wide" onclick={() => { open = false; releaseWelcome.replay(); }}>{t('Play the 2.0 welcome')}</button>
        <div class="row">
          <span class="name"></span>
          <span class="seg">
            <button disabled={!!busy} title={t('the next load shows it as to someone returning')}
              onclick={() => act('release', () => api.setPrefs({ seen_release: '' }))}>{t('Forget I saw it')}</button>
          </span>
        </div>
        <p class="hint">{t('Playing it marks nothing as seen. Forgetting it reloads, and it opens by itself as it will for people who were already here.')}</p>
      </section>

      <section>
        <h4>{t('Edge states')}</h4>
        <div class="row">
          <span class="name">{t('Slow server')}</span>
          <span class="seg">
            <button class:sel={!o.slow} onclick={() => override({ slow: undefined })}>{t('off')}</button>
            <button class:sel={o.slow === 2} onclick={() => override({ slow: 2 })}>2 s</button>
            <button class:sel={o.slow === 5} onclick={() => override({ slow: 5 })}>5 s</button>
            <button class:sel={o.slow === -1} onclick={() => override({ slow: -1 })}>{t('never')}</button>
          </span>
        </div>
        <div class="row">
          <span class="name">{t('Failures')}</span>
          <span class="seg">
            <button class:sel={!o.fail} onclick={() => override({ fail: undefined })}>{t('off')}</button>
            <button class:sel={o.fail === 'errors'} onclick={() => override({ fail: 'errors' })}>{t('server errors')}</button>
            <button class:sel={o.fail === 'offline'} onclick={() => override({ fail: 'offline' })}>{t('offline')}</button>
          </span>
        </div>
        <div class="row">
          <span class="name">{t('Empty app')}</span>
          <button class="btn btn-sm preset-tonal-surface" disabled={!!busy} onclick={() => act('newcomer', () => lookAs('newcomer'), false)}>{t('Look as the newcomer')}</button>
        </div>
        <div class="row">
          <span class="name">{t('Long names')}</span>
          <button class="btn btn-sm preset-tonal-surface" disabled={!!busy || kit?.long}
            onclick={() => act('long', () => dev('/api/dev/demo/long', {}))}>{kit?.long ? t('made') : t('Make the long-names team')}</button>
        </div>
        <p class="hint">{t('Lots of data: `just dev seed docs` adds ~450 documents in 3 teams.')}</p>
      </section>

      {#if msg}<p class="err" role="alert">{msg}</p>{/if}
      <footer>
        <button class="btn btn-sm preset-tonal-surface" disabled={!n} onclick={clearOverrides}>{t('Clear forced states ({n})', { n })}</button>
      </footer>
    </div>
  {/if}

  <button class="orb" class:forced={n > 0 || !!demo.as} class:dragging={!!dragAt} class:landing onclick={toggle} aria-expanded={open}
    style="left: {left}px; bottom: {bottom}px"
    onpointerdown={down} onpointermove={move} onpointerup={up} onpointercancel={up}
    aria-label={t('Demo')} title={t('Demo: drag it anywhere; click to open')}>
    <span aria-hidden="true">🫧</span>
    {#if n}<span class="badge">{n}</span>{/if}
  </button>
</div>

<style>
  .demo { font-size: 0.86rem; }
  .orb {
    position: fixed; z-index: 2147483001; width: 52px; height: 52px; border-radius: 999px; border: 1px solid var(--line);
    background: radial-gradient(circle at 30% 30%, rgb(255 255 255 / 0.9), color-mix(in oklab, var(--accent) 35%, var(--surface-solid)));
    box-shadow: 0 8px 24px rgb(0 0 0 / 0.22); font-size: 1.6rem; cursor: grab;
    touch-action: none; user-select: none;
    /* Let go: it springs to its side, overshooting a little. */
    transition: left 0.45s cubic-bezier(0.34, 1.56, 0.64, 1), bottom 0.3s ease, transform 0.15s ease;
  }
  .orb.dragging { transition: transform 0.15s ease; transform: scale(1.08); cursor: grabbing; box-shadow: 0 14px 32px rgb(0 0 0 / 0.3); }
  /* Where it lands: a little squash and settle. */
  .orb.landing { animation: land 0.6s 0.28s cubic-bezier(0.34, 1.56, 0.64, 1) both; }
  @keyframes land {
    0% { transform: scale(1); }
    30% { transform: scale(1.12, 0.88); }
    60% { transform: scale(0.95, 1.05); }
    100% { transform: scale(1); }
  }
  @media (prefers-reduced-motion: reduce) { .orb, .orb.dragging { transition: none; } .orb.landing { animation: none; } }
  .orb:hover { transform: scale(1.06); }
  .orb:active { cursor: grabbing; }
  .orb.forced { outline: 3px solid #f59e0b; outline-offset: 2px; }
  .badge { position: absolute; top: -4px; right: -4px; min-width: 20px; height: 20px; padding: 0 4px; border-radius: 999px; background: #f59e0b; color: #000; font-size: 0.72rem; font-weight: 700; display: grid; place-items: center; }
  /* Placed by script (panelStyle): on the bubble's side, above or below it,
     as tall as the room there allows; what does not fit scrolls inside. */
  .panel {
    position: fixed; z-index: 2147483000;
    width: min(26rem, calc(100vw - 16px)); overflow-y: auto; overscroll-behavior: contain;
    animation: pop 0.18s ease-out both; transform-origin: bottom right;
    padding: 0.8rem 0.9rem; border: 1px solid var(--line); border-radius: 16px;
    background: var(--surface-solid); box-shadow: 0 18px 48px rgb(0 0 0 / 0.28); color: var(--text);
  }
  .panel.on-left { transform-origin: bottom left; }
  .panel.below { transform-origin: top right; }
  .panel.below.on-left { transform-origin: top left; }
  @keyframes pop { from { opacity: 0; transform: scale(0.96); } to { opacity: 1; transform: none; } }
  header { display: flex; align-items: baseline; gap: 0.5rem; margin-bottom: 0.4rem; }
  header b { font-family: var(--font-display); font-size: 1.3rem; font-weight: 400; }
  .x { margin-left: auto; border: 0; background: none; color: var(--muted); cursor: pointer; }
  .as { display: flex; align-items: center; justify-content: space-between; gap: 0.5rem; padding: 0.45rem 0.6rem; margin-bottom: 0.4rem; border-radius: 10px; background: color-mix(in oklab, #f59e0b 22%, transparent); }
  section { padding: 0.55rem 0; border-top: 1px solid var(--line); display: grid; gap: 0.4rem; }
  h4 { margin: 0; font-size: 0.82rem; text-transform: uppercase; letter-spacing: 0.04em; color: var(--muted); }
  .chips { display: flex; flex-wrap: wrap; gap: 0.3rem; }
  .chips button, .seg button { padding: 0.18rem 0.6rem; border-radius: 999px; border: 1px solid var(--line); background: transparent; color: var(--muted); cursor: pointer; font-size: 0.8rem; }
  .chips button.sel, .seg button.sel { background: var(--accent); color: var(--color-primary-contrast-500); border-color: transparent; font-weight: 700; }
  .chips button:disabled:not(.sel), .seg button:disabled:not(.sel) { opacity: 0.5; cursor: default; }
  .row { display: flex; align-items: center; justify-content: space-between; gap: 0.6rem; }
  .name { font-weight: 600; }
  .seg { display: inline-flex; flex-wrap: wrap; gap: 0.2rem; justify-content: flex-end; }
  .pick { min-width: 12rem; }
  .hint { margin: 0; color: var(--muted); font-size: 0.76rem; line-height: 1.35; }
  .wide { width: 100%; justify-content: center; }
  .faint { color: var(--muted); font-size: 0.78rem; }
  .err { margin: 0.4rem 0 0; color: var(--color-error-600, #c33); }
  footer { padding-top: 0.55rem; border-top: 1px solid var(--line); display: flex; justify-content: flex-end; }
</style>
