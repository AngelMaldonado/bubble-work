<script lang="ts">
  // The demo bubble: development only (main.ts mounts it under `vite dev`).
  // One floating control to see the app in different use cases: who is
  // looking, which features are on, the AI's moods and the Watcher, and the
  // edge states. Real where the dev server can make it so (internal/devdemo),
  // forced in the browser where it cannot (lib/demo.svelte.ts).
  import FilterPick from './FilterPick.svelte';
  import { api, type Soul } from '../lib/api';
  import { active, backHome, clearOverrides, demo, dev, lookAs, override } from '../lib/demo.svelte';
  import { TEAM_FEATURES } from '../lib/features';
  import { OPTIONAL } from '../lib/sidebar.svelte';
  import { teams, ALL_TEAMS } from '../lib/teams.svelte';
  import { theme, type Mode } from '../lib/theme.svelte';
  import { i18n, t } from '../lib/i18n';

  type Persona = { key: string; name: string; email: string; exists: boolean };

  let open = $state(false);
  let kit = $state<{ personas: Persona[]; ai: boolean; long: boolean } | null>(null);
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
  const team = $derived(teams.current && teams.current !== ALL_TEAMS ? teams.team : teams.list.find((tm) => !tm.personal));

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
  const FEATURE_VALUES = [{ v: '', label: t('inherit') }, { v: 'on', label: t('on') }, { v: 'off', label: t('off') }];

  const o = $derived(demo.o);
  const n = $derived(active());

  // ---- dragging: it moves out of the way of whatever is being shown ----
  // Where it sits, as distances from the right and bottom edges, remembered.
  const POS = 'bubble.demo.pos';
  const ORB = 52;
  const MARGIN = 8;
  let pos = $state((() => {
    try {
      const p = JSON.parse(localStorage.getItem(POS) ?? '');
      if (typeof p?.right === 'number' && typeof p?.bottom === 'number') return p as { right: number; bottom: number };
    } catch { /* first time */ }
    return { right: 16, bottom: 16 };
  })());
  let vw = $state(innerWidth);
  let vh = $state(innerHeight);
  const clamp = (v: number, max: number) => Math.min(Math.max(MARGIN, v), Math.max(MARGIN, max - ORB - MARGIN));
  const right = $derived(clamp(pos.right, vw));
  const bottom = $derived(clamp(pos.bottom, vh));
  // The panel opens toward the room: left of the bubble when it sits on the
  // right half, below it when it sits on the top half.
  const onLeft = $derived(right > vw / 2);
  const onTop = $derived(bottom > vh / 2);

  let drag: { id: number; x: number; y: number; right: number; bottom: number } | null = null;
  let moved = false;
  function down(e: PointerEvent) {
    if (e.button !== 0) return;
    drag = { id: e.pointerId, x: e.clientX, y: e.clientY, right, bottom };
    moved = false;
    (e.currentTarget as HTMLElement).setPointerCapture(e.pointerId);
  }
  function move(e: PointerEvent) {
    if (!drag || e.pointerId !== drag.id) return;
    const dx = e.clientX - drag.x;
    const dy = e.clientY - drag.y;
    if (!moved && Math.hypot(dx, dy) < 4) return;
    moved = true;
    pos = { right: clamp(drag.right - dx, vw), bottom: clamp(drag.bottom - dy, vh) };
  }
  function up(e: PointerEvent) {
    if (!drag || e.pointerId !== drag.id) return;
    drag = null;
    if (moved) {
      try { localStorage.setItem(POS, JSON.stringify(pos)); } catch { /* private mode */ }
    }
  }
  // A drag is not a click: letting go after moving does not open the panel.
  function toggle() {
    if (moved) { moved = false; return; }
    open = !open;
  }
</script>

<svelte:window onresize={() => { vw = innerWidth; vh = innerHeight; }} />

<div class="demo" class:open class:left={onLeft} class:top={onTop} style="right: {right}px; bottom: {bottom}px">
  {#if open}
    <div class="panel" role="dialog" aria-label={t('Demo')}>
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
        <div class="row">
          <span class="name">{t('Lead summaries')}</span>
          <span class="seg">
            <button class:sel={!o.leads} onclick={() => override({ leads: undefined })}>{t('real')}</button>
            <button class:sel={o.leads} onclick={() => override({ leads: true })}>{t('sample')}</button>
          </span>
        </div>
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

  <button class="orb" class:forced={n > 0 || !!demo.as} onclick={toggle} aria-expanded={open}
    onpointerdown={down} onpointermove={move} onpointerup={up} onpointercancel={up}
    aria-label={t('Demo')} title={t('Demo: drag it anywhere; click to open')}>
    <span aria-hidden="true">🫧</span>
    {#if n}<span class="badge">{n}</span>{/if}
  </button>
</div>

<style>
  .demo { position: fixed; z-index: 2147483000; display: flex; flex-direction: column; align-items: flex-end; gap: 0.6rem; font-size: 0.86rem; }
  /* On the left half the panel grows rightwards; on the top half, downwards. */
  .demo.left { align-items: flex-start; }
  .demo.top { flex-direction: column-reverse; }
  .orb {
    position: relative; width: 52px; height: 52px; border-radius: 999px; border: 1px solid var(--line);
    background: radial-gradient(circle at 30% 30%, rgb(255 255 255 / 0.9), color-mix(in oklab, var(--accent) 35%, var(--surface-solid)));
    box-shadow: 0 8px 24px rgb(0 0 0 / 0.22); font-size: 1.6rem; cursor: grab;
    touch-action: none; user-select: none;
    transition: transform 0.15s ease;
  }
  .orb:hover { transform: scale(1.06); }
  .orb:active { cursor: grabbing; }
  .orb.forced { outline: 3px solid #f59e0b; outline-offset: 2px; }
  .badge { position: absolute; top: -4px; right: -4px; min-width: 20px; height: 20px; padding: 0 4px; border-radius: 999px; background: #f59e0b; color: #000; font-size: 0.72rem; font-weight: 700; display: grid; place-items: center; }
  .panel {
    width: min(26rem, calc(100vw - 32px)); max-height: min(44rem, calc(100dvh - 100px)); overflow-y: auto;
    padding: 0.8rem 0.9rem; border: 1px solid var(--line); border-radius: 16px;
    background: var(--surface-solid); box-shadow: 0 18px 48px rgb(0 0 0 / 0.28); color: var(--text);
  }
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
