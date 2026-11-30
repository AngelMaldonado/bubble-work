<script module lang="ts">
  import type { IconName } from '../lib/icons';
  /** One thing "Bubble it" is going to create (or write, or arrange). */
  export type BubbleItem = { id: string; icon: IconName; kind: string; name: string; note?: string };
  /** How it went, once created: the server says so in its report. */
  export type BubbleResult = { ok: boolean; url?: string; note?: string };
</script>

<script lang="ts">
  // "Bubble it", with ceremony: a modal that shows, with the house icons, what
  // is going to be created; on confirm, each thing spins and is marked done (or
  // says why not); at the end, go to what was created or close.
  //
  // The server creates everything in ONE request and answers with its report:
  // the rows spin while it runs and are ticked in order when it arrives, one
  // after another. It is not live progress per item —the server does not emit
  // that—; it is the real report, read row by row.
  import { untrack } from 'svelte';
  import { Dialog, Portal } from '@skeletonlabs/skeleton-svelte';
  import XIcon from '@lucide/svelte/icons/x';
  import Icon from './Icon.svelte';
  import Loading from './Loading.svelte';
  import { t } from '../lib/i18n';

  let {
    open = false,
    title = t('Shall we bubble it?'),
    items = [],
    run,
    onclose,
  }: {
    open?: boolean;
    title?: string;
    items?: BubbleItem[];
    /** Creates everything; returns how each thing went, by id (anything missing counts as done). */
    run: () => Promise<Record<string, BubbleResult>>;
    onclose: () => void;
  } = $props();

  type Phase = 'confirm' | 'working' | 'done';
  let phase = $state<Phase>('confirm');
  let results = $state<Record<string, BubbleResult>>({});
  let shown = $state(0); // how many rows have been ticked already
  let error = $state('');
  // The list freezes on open: what is confirmed is what was seen.
  let list = $state<BubbleItem[]>([]);
  let wasOpen = false;
  $effect(() => {
    // Only on OPEN: the panel refreshes while creating, and that resets nothing.
    if (open && !wasOpen) {
      list = untrack(() => items);
      phase = 'confirm';
      results = {};
      shown = 0;
      error = '';
    }
    wasOpen = open;
  });

  const still = typeof matchMedia === 'function' && matchMedia('(prefers-reduced-motion: reduce)').matches;
  const wait = (ms: number) => new Promise((r) => setTimeout(r, still ? 0 : ms));

  async function confirm() {
    phase = 'working';
    error = '';
    try {
      const got = await run();
      results = got;
      // One after another: the report, read row by row.
      for (let i = 0; i < list.length; i++) {
        shown = i + 1;
        await wait(list.length > 12 ? 70 : 160);
      }
    } catch (e) {
      error = (e as Error).message;
      results = Object.fromEntries(list.map((x) => [x.id, { ok: false, note: error }]));
      shown = list.length;
    }
    phase = 'done';
  }

  const status = (i: number, it: BubbleItem) =>
    phase === 'confirm' ? 'idle' : i >= shown ? 'busy' : (results[it.id]?.ok ?? true) ? 'ok' : 'fail';
  const failed = $derived(phase === 'done' ? list.filter((x) => results[x.id] && !results[x.id].ok).length : 0);
  const made = $derived(list.length - failed);

  // Where to go: the biggest thing created (the project, the page, the first thread).
  const go = $derived.by(() => {
    if (phase !== 'done') return null;
    for (const kind of ['project', 'doc', 'thread', 'spec']) {
      const it = list.find((x) => x.id.startsWith(kind + ':') && results[x.id]?.ok && results[x.id]?.url);
      if (it) {
        const label = kind === 'project' ? t('Go to the project "{name}"', { name: it.name }) : kind === 'doc' ? t('Open the page in the wiki')
          : kind === 'spec' ? t('Open the thread') : t('Go to the thread "{name}"', { name: it.name });
        return { url: results[it.id].url!, label };
      }
    }
    return null;
  });
  /** An address of this same app, as a route: the server gives them whole. */
  function nav(e: MouseEvent, url: string) {
    const u = new URL(url, location.href);
    if (e.metaKey || e.ctrlKey || e.button !== 0) return;
    if (u.origin !== location.origin) return; // another address: let the link open it
    e.preventDefault();
    history.pushState({}, '', u.pathname + u.search + u.hash);
    dispatchEvent(new PopStateEvent('popstate'));
    onclose();
  }
  const groups = $derived.by(() => {
    const out: { kind: string; rows: { it: BubbleItem; i: number }[] }[] = [];
    list.forEach((it, i) => {
      let g = out.find((x) => x.kind === it.kind);
      if (!g) out.push((g = { kind: it.kind, rows: [] }));
      g.rows.push({ it, i });
    });
    return out;
  });
</script>

<Dialog {open} closeOnInteractOutside={phase !== 'working'} closeOnEscape={phase !== 'working'}
  onOpenChange={(e: { open: boolean }) => { if (!e.open && phase !== 'working') onclose(); }}>
  <Portal>
    <Dialog.Backdrop class="scrim" style="z-index: 55" />
    <Dialog.Positioner class="fixed inset-0 flex items-center justify-center p-4" style="z-index: 56">
      <Dialog.Content class="card bg-surface-100-900 shadow-xl bubble-modal">
        {#if phase !== 'working'}
          <!-- The ✕, in the modal's corner: closing needs no other button. -->
          <Dialog.CloseTrigger class="bm-x" aria-label={t('Close')}><XIcon size={18} /></Dialog.CloseTrigger>
        {/if}
        <!-- The hero: the house bubble, with its little bubbles. -->
        <div class="hero" class:done={phase === 'done'} aria-hidden="true">
          <span class="b b1"></span><span class="b b2"></span><span class="b b3"></span><span class="b b4"></span>
          <span class="big">
            <Icon of={phase === 'done' ? (failed ? 'warning' : 'trophy') : 'bubble'} size="4.2rem" tint />
          </span>
        </div>
        <header class="bm-head">
          <Dialog.Title class="bm-title">
            {#if phase === 'confirm'}{title}
            {:else if phase === 'working'}{t('Bubbling…')}
            {:else if failed}{failed === 1 ? t('Done, with 1 pending') : t('Done, with {n} pending', { n: failed })}
            {:else}{t('Bubbled!')}{/if}
          </Dialog.Title>
          <p class="bm-sub">
            {#if phase === 'confirm'}{t('This is created in Bubble, under your name:')}
            {:else if phase === 'working'}{t('Creating each thing…')}
            {:else}{list.length === 1 ? t('{made} of 1 done.', { made }) : t('{made} of {n} done.', { made, n: list.length })}{failed ? ' ' + t('Whatever failed says why.') : ''}{/if}
          </p>
        </header>

        <div class="bm-list">
          {#each groups as g (g.kind)}
            <p class="bm-kind">{g.kind} · {g.rows.length}</p>
            <ul>
              {#each g.rows as { it, i } (it.id)}
                {@const st = status(i, it)}
                {@const r = results[it.id]}
                <li class="row {st}" style:--d="{Math.min(i, 14) * 35}ms">
                  <span class="ic"><Icon of={it.icon} size="1.7rem" tint /></span>
                  <span class="txt">
                    <span class="nm">{it.name}</span>
                    {#if st === 'fail' && r?.note}<span class="nt bad">{r.note}</span>
                    {:else if it.note}<span class="nt">{it.note}</span>{/if}
                  </span>
                  <span class="st">
                    {#if st === 'busy'}<Loading compact label={t('Creating')} />
                    {:else if st === 'ok'}
                      {#if r?.url}<a class="open" href={r.url} onclick={(e) => nav(e, r.url!)} title={t('Open')}>{t('open')} ↗</a>{/if}
                      <span class="tick" aria-label={t('done')}>✓</span>
                    {:else if st === 'fail'}<span class="warn" aria-label={t('could not be done')}>!</span>{/if}
                  </span>
                </li>
              {/each}
            </ul>
          {/each}
        </div>

        {#if error}<p class="bm-err" role="alert">{error}</p>{/if}

        <footer class="bm-foot">
          {#if phase === 'confirm'}
            <button class="btn preset-tonal-surface" onclick={onclose}>{t('Cancel')}</button>
            <button class="btn preset-filled-primary-500 ml-auto" disabled={!list.length} onclick={confirm}>🫧 {t('Bubble it')}</button>
          {:else if phase === 'working'}
            <span class="faint ml-auto">{t("Don't close this window…")}</span>
          {:else if go}
            <a class="btn preset-filled-primary-500 ml-auto" href={go.url} onclick={(e) => nav(e, go.url)}>{go.label} →</a>
          {/if}
        </footer>
      </Dialog.Content>
    </Dialog.Positioner>
  </Portal>
</Dialog>

<style>
  :global(.bubble-modal) {
    position: relative;
    width: min(32rem, 100%);
    max-height: min(88dvh, 46rem);
    display: flex;
    flex-direction: column;
    gap: 0.75rem;
    padding: 1.25rem 1.35rem 1.1rem;
    border-radius: 20px;
    overflow: hidden;
  }
  /* The hero: a big floating bubble, with small ones rising. */
  .hero { position: relative; height: 6.5rem; display: grid; place-items: center; margin: -0.25rem 0 -0.25rem; }
  .big { animation: bob 2.6s ease-in-out infinite; filter: drop-shadow(0 10px 18px rgb(0 0 0 / 0.18)); }
  .hero.done .big { animation: pop 0.5s cubic-bezier(0.34, 1.56, 0.4, 1) both; }
  .b {
    position: absolute; bottom: 0.4rem; border-radius: 50%;
    background: radial-gradient(circle at 32% 30%, oklch(1 0 0 / 0.9), color-mix(in oklab, var(--color-primary-400) 55%, transparent) 60%);
    opacity: 0; animation: rise 3.2s ease-in infinite;
  }
  .b1 { left: 30%; width: 0.7rem; height: 0.7rem; animation-delay: 0s; }
  .b2 { left: 62%; width: 1rem; height: 1rem; animation-delay: 0.8s; }
  .b3 { left: 40%; width: 0.5rem; height: 0.5rem; animation-delay: 1.6s; }
  .b4 { left: 70%; width: 0.6rem; height: 0.6rem; animation-delay: 2.3s; }
  @keyframes bob { 50% { transform: translateY(-6px) rotate(-3deg); } }
  @keyframes pop { from { transform: scale(0.4); } to { transform: scale(1); } }
  @keyframes rise {
    0% { transform: translateY(0) scale(0.6); opacity: 0; }
    20% { opacity: 0.9; }
    100% { transform: translateY(-5.5rem) scale(1.1); opacity: 0; }
  }

  .bm-head { position: relative; text-align: center; padding: 0 1.5rem; }
  :global(.bubble-modal .bm-title) { margin: 0; font-size: 1.35rem; font-weight: 800; }
  .bm-sub { margin: 0.2rem 0 0; color: var(--muted); font-size: 0.9rem; }
  :global(.bubble-modal .bm-x) { position: absolute; top: 0.85rem; right: 0.85rem; z-index: 2; display: grid; place-items: center; width: 2rem; height: 2rem; border-radius: 9px; color: var(--muted); }
  :global(.bubble-modal .bm-x:hover) { background: var(--hover); color: var(--text); }

  .bm-list { min-height: 0; overflow-y: auto; display: flex; flex-direction: column; gap: 0.35rem; padding: 0.1rem 0.15rem; }
  .bm-kind { margin: 0.35rem 0 0; font-size: 0.7rem; font-weight: 800; letter-spacing: 0.06em; text-transform: uppercase; color: var(--faint); }
  .bm-list ul { margin: 0; padding: 0; list-style: none; display: flex; flex-direction: column; gap: 0.3rem; }
  .row {
    display: flex; align-items: center; gap: 0.65rem;
    padding: 0.5rem 0.65rem; border-radius: 12px;
    border: 1px solid var(--line); background: var(--surface-solid);
    animation: rowin 0.32s ease both; animation-delay: var(--d);
    transition: background-color 0.25s, border-color 0.25s;
  }
  .row.ok { border-color: color-mix(in oklab, var(--color-success-500) 45%, var(--line)); background: color-mix(in oklab, var(--color-success-500) 8%, var(--surface-solid)); }
  .row.fail { border-color: color-mix(in oklab, var(--color-warning-500) 55%, var(--line)); background: color-mix(in oklab, var(--color-warning-500) 10%, var(--surface-solid)); }
  @keyframes rowin { from { opacity: 0; transform: translateY(6px); } to { opacity: 1; transform: none; } }
  .ic { flex: none; display: grid; place-items: center; }
  .row.ok .ic { animation: wiggle 0.4s ease; }
  @keyframes wiggle { 30% { transform: rotate(-8deg) scale(1.08); } 60% { transform: rotate(6deg); } }
  .txt { flex: 1; min-width: 0; display: flex; flex-direction: column; }
  .nm { font-size: 0.92rem; font-weight: 600; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .nt { font-size: 0.75rem; color: var(--muted); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .nt.bad { color: var(--color-warning-700); white-space: normal; }
  .st { flex: none; display: flex; align-items: center; gap: 0.45rem; min-width: 1.6rem; justify-content: flex-end; }
  .tick, .warn {
    display: grid; place-items: center; width: 1.45rem; height: 1.45rem; border-radius: 50%;
    color: white; font-size: 0.8rem; font-weight: 800; animation: pop 0.35s cubic-bezier(0.34, 1.56, 0.4, 1) both;
  }
  .tick { background: var(--color-success-500); }
  .warn { background: var(--color-warning-500); }
  .open { font-size: 0.75rem; font-weight: 600; color: var(--color-primary-600); }
  .bm-err { margin: 0; font-size: 0.85rem; color: var(--color-error-500); }
  .bm-foot:empty { display: none; }
  .bm-foot { display: flex; align-items: center; gap: 0.5rem; padding-top: 0.25rem; }
  @media (prefers-reduced-motion: reduce) {
    .big, .b, .row, .row.ok .ic, .tick, .warn, .hero.done .big { animation: none; }
    .b { display: none; }
  }
</style>
