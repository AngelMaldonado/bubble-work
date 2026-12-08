<script lang="ts">
  /**
   * A project's mascot, drawn by the instance's image model (Settings → AI).
   *
   * The selected iteration shows big, with its four band variants under it
   * (or the button that makes them); one line below asks for a change, which
   * is an edit of the selected iteration and becomes a new one. The
   * iterations, newest first, sit on the right. "Use this mascot" makes the
   * variants if they are missing, then chooses it. Every drawing takes 20–60 s.
   *
   * A drawing is a job the server keeps on the iteration and runs in the
   * background: the modal shows it from the stored job (its seconds, the
   * pending slots, its error) and reads the list every 2 s while one runs, so
   * closing and reopening it, or reloading the page, finds it still going.
   * The modal has a fixed size; the big mascot takes whatever room is left.
   *
   * Creating a project is a wizard here (`create`): its name first, then its
   * mascot, which can be skipped. From the project's menu it opens on the
   * mascot. Closing keeps every iteration: they are stored, and the next
   * opening shows them.
   */
  import ArrowUpIcon from '@lucide/svelte/icons/arrow-up';
  import LoaderIcon from '@lucide/svelte/icons/loader-circle';
  import SparklesIcon from '@lucide/svelte/icons/sparkles';
  import { untrack } from 'svelte';
  import { Dialog, Portal } from '@skeletonlabs/skeleton-svelte';
  import Icon from './Icon.svelte';
  import Loading from './Loading.svelte';
  import { api, type MascotList, type Workspace } from '../lib/api';
  import { bandFace, bandName } from '../lib/bands';
  import { t } from '../lib/i18n';
  import {
    BANDS, elapsedSeconds, initialPick, mascotFromIteration, missingBands, pendingJob, thumb, upsert,
    type MascotIteration, type MascotSet,
  } from '../lib/mascot';

  let { workspace, create, onclose, onchosen, onjob }: {
    /** the project; absent while creating one (`create`) */
    workspace?: Workspace;
    /** creating a project: step 1 names it and calls this, step 2 is its mascot */
    create?: (name: string) => Promise<Workspace | undefined>;
    onclose: () => void;
    /** the project's mascot changed (undefined: back to the band icons) */
    onchosen?: (set: MascotSet | undefined, workspace: string) => void;
    /** a drawing started: the sidebar's spinner reads the jobs again at once,
     *  not only when the realtime stream says so */
    onjob?: () => void;
  } = $props();

  // The project being drawn for: given, or made by step 1.
  // svelte-ignore state_referenced_locally
  let ws = $state<Workspace | undefined>(workspace);
  /** this is the wizard that creates the project (it says "Step n of 2") */
  const wizard = $derived(!!create);
  let name = $state('');
  let naming = $state(false);

  async function named(e: SubmitEvent) {
    e.preventDefault();
    const n = name.trim();
    if (!n || naming || !create) return;
    naming = true;
    error = '';
    try {
      const made = await create(n);
      if (made) {
        ws = made;
        load();
      }
    } catch (err) {
      error = (err as Error).message;
    } finally {
      naming = false;
    }
  }

  let list = $state<MascotList | null>(null);
  let selected = $state('');
  let error = $state('');
  let drawError = $state('');
  /** a request that starts a job or chooses is in flight (a moment) */
  let posting = $state(false);
  let choosing = $state(false);
  /** "Use this mascot" asked for the variants of this one: choose it once
   *  they are drawn */
  let chooseAfter = $state('');
  let now = $state(Date.now());
  let text = $state('');

  const iterations = $derived(list?.iterations ?? []);
  const current = $derived(iterations.find((it) => it.id === selected));
  const missing = $derived(missingBands(current));
  const canDraw = $derived(!!list?.can_edit && !!list?.images);
  /** the drawing under way in the project, as the server stored it */
  const pending = $derived(pendingJob(iterations));
  const drawingNow = $derived(!!list?.drawing || !!pending);
  const busy = $derived(drawingNow || posting || choosing);
  const seconds = $derived(pending ? elapsedSeconds(pending.job_started, now) : 0);
  /** why the selected one's last drawing failed, once it is not running */
  const jobError = $derived(current && !current.job ? (current.job_error ?? '') : '');
  const wsId = $derived(ws?.id ?? '');

  // The seconds of a drawing in progress tick, so a minute does not look stuck.
  $effect(() => {
    if (!drawingNow && !choosing) return;
    const id = setInterval(() => (now = Date.now()), 1000);
    return () => clearInterval(id);
  });

  // While a job runs (here or from an earlier visit), the list is read again
  // every 2 s; closing the modal stops it, the job goes on on the server.
  $effect(() => {
    if (!wsId || !drawingNow) return;
    const id = setInterval(refresh, 2000);
    return () => clearInterval(id);
  });

  // "Use this mascot" waited for the variants: choose it once they are in.
  $effect(() => {
    if (!chooseAfter) return;
    const it = iterations.find((x) => x.id === chooseAfter);
    if (!it || it.job) return;
    chooseAfter = '';
    if (!missingBands(it).length) untrack(() => choose(it));
  });

  async function load() {
    if (!ws) return;
    try {
      list = await api.avatars(ws.id);
      now = Date.now();
      // A drawing under way shows first; else the chosen one, else the newest.
      selected = pendingJob(list.iterations)?.id ?? initialPick(list.iterations, list.chosen);
      // Nothing is drawn until asked: opening it costs no drawing.
    } catch (e) {
      error = (e as Error).message;
    }
  }
  load();

  async function refresh() {
    if (!ws) return;
    try {
      const l = await api.avatars(ws.id);
      list = l;
      now = Date.now();
      if (!l.iterations.some((it) => it.id === selected)) selected = initialPick(l.iterations, l.chosen);
    } catch {
      // the next tick tries again
    }
  }

  /** A job was started (or one under way was answered): show it at once. */
  function startedJob(it: MascotIteration) {
    if (!list) return;
    list = { ...list, iterations: upsert(list.iterations, it), drawing: list.drawing || !!it.job };
    selected = it.id;
    now = Date.now();
    if (it.job) onjob?.();
  }

  /** A new iteration: from the project's name, or (`from`) a change to one. */
  async function draw(prompt: string, from = '') {
    if (busy || !ws) return;
    posting = true;
    drawError = '';
    try {
      startedJob(await api.avatarCreate(ws.id, from ? { prompt, from } : { prompt }));
      text = '';
    } catch (e) {
      drawError = (e as Error).message;
    } finally {
      posting = false;
    }
  }

  async function variants() {
    if (!current || busy) return;
    posting = true;
    drawError = '';
    try {
      startedJob(await api.avatarVariants(current.id));
    } catch (e) {
      drawError = (e as Error).message;
      chooseAfter = '';
    } finally {
      posting = false;
    }
  }

  async function use() {
    if (!current?.base || busy) return;
    if (missing.length) {
      chooseAfter = current.id;
      await variants();
      return;
    }
    await choose(current);
  }

  async function choose(it: MascotIteration) {
    if (!ws) return;
    choosing = true;
    drawError = '';
    try {
      list = await api.avatarChoose(ws.id, it.id);
      onchosen?.(mascotFromIteration(it), ws.id);
      onclose();
    } catch (e) {
      drawError = (e as Error).message;
    } finally {
      choosing = false;
    }
  }

  async function unchoose() {
    if (busy || !ws) return;
    choosing = true;
    drawError = '';
    try {
      list = await api.avatarChoose(ws.id, '');
      onchosen?.(undefined, ws.id);
    } catch (e) {
      drawError = (e as Error).message;
    } finally {
      choosing = false;
    }
  }

  function send(e: SubmitEvent) {
    e.preventDefault();
    const said = text.trim();
    // With a drawing, a change of it; with none yet, the first one, from
    // what was said.
    if (said && current?.base) draw(said, current.id);
    else if (said && !current) draw(said);
  }
</script>

<Dialog open onOpenChange={(e: { open: boolean }) => { if (!e.open) onclose(); }}>
  <Portal>
    <Dialog.Backdrop class="scrim" style="z-index: var(--z-drawer-scrim)" />
    <Dialog.Positioner class="fixed inset-0 flex items-center justify-center p-4" style="z-index: var(--z-drawer)">
      <Dialog.Content class="card bg-surface-100-900 mascot-dialog shadow-xl {ws ? '' : 'mascot-short'}">
        <header class="head">
          <div class="titles">
            {#if wizard}<span class="step">{ws ? t('Step 2 of 2') : t('Step 1 of 2')}</span>{/if}
            {#if ws}
              <Dialog.Title class="mascot-title">{t('A mascot for {name}', { name: ws.name })}</Dialog.Title>
              <Dialog.Description class="dialog-sub">{t('It stands for the project in the sidebar, in the mood of its band.')}</Dialog.Description>
            {:else}
              <Dialog.Title class="mascot-title">{t('A new project')}</Dialog.Title>
              <Dialog.Description class="dialog-sub">{t('Its name first; then a mascot for it, which you can skip.')}</Dialog.Description>
            {/if}
          </div>
          <button type="button" class="x" aria-label={t('Close')} onclick={onclose}>✕</button>
        </header>

        {#if !ws}
          <form class="naming" id="mascot-naming" onsubmit={named}>
            <label class="name">
              <span>{t('Name')}</span>
              <!-- svelte-ignore a11y_autofocus -->
              <input class="input" bind:value={name} maxlength="120" autofocus disabled={naming}
                placeholder={t('What is it called?')} autocomplete="off"
                data-1p-ignore data-lpignore="true" data-bwignore data-form-type="other" />
            </label>
            {#if error}<p class="err" role="alert">{error}</p>{/if}
          </form>
        {:else if !list}
          {#if error}<p class="err" role="alert">{error}</p>{:else}<Loading label={t('Loading the mascots')} />{/if}
        {:else if !list.images && !iterations.length}
          <div class="empty">
            <p>{t('This instance has no image model, so there is nothing to draw with.')}</p>
            <p class="faint">{t('A global lead sets one in Settings → AI (for example gpt-image-2 through CLIProxyAPI).')}</p>
          </div>
        {:else}
          <div class="body">
            <div class="main">
              <div class="stage" class:working={current?.job === 'draw'}>
                {#if current?.base}
                  <img src={current.base} alt={t('The selected mascot')} />
                {:else if current && !current.job}
                  <p class="err" role="alert">{current.job_error || t('This drawing did not finish.')}</p>
                {:else if !current && !posting}
                  <div class="start">
                    <p class="faint">{list.can_edit ? t('Nothing drawn yet.') : t('No mascot drawn yet.')}</p>
                    {#if canDraw}
                      <button type="button" class="btn preset-filled-primary-500" disabled={busy} onclick={() => draw('')}>
                        <SparklesIcon class="size-4" /> {t('Draw from the name')}
                      </button>
                      <span class="faint hint">{t('or describe it below')}</span>
                    {/if}
                  </div>
                {/if}
                {#if current?.job === 'draw' || (!current && posting)}
                  <div class="busy" role="status">
                    <LoaderIcon class="size-9 spin" aria-label={t('Drawing…')} />
                    <span>{current?.parent ? t('Drawing the change… {s} s', { s: seconds }) : t('Drawing from the name… {s} s', { s: seconds })}</span>
                    <span class="faint">{t('Each drawing takes 20 to 60 seconds.')}</span>
                  </div>
                {/if}
              </div>

              {#if current?.base}
                <div class="strip">
                  {#if missing.length === 4 && current.job !== 'variants'}
                    {#if canDraw}
                      <button type="button" class="btn btn-sm preset-tonal-surface" disabled={busy} onclick={variants}>
                        {t('Make the four variants')}
                      </button>
                    {/if}
                  {:else}
                    <ul class="variants" aria-label={t('Its variants, one per band')}>
                      {#each BANDS as b (b)}
                        <li class="variant" class:pending={!current.variants[b] && current.job === 'variants'}>
                          {#if current.variants[b]}
                            <img src={thumb(current.variants[b]!, '128x128')} alt={bandName(b)} />
                          {:else}
                            <span class="slot" aria-hidden="true"></span>
                          {/if}
                          <span class="band"><Icon of={bandFace(b)} size="1rem" tint /> {bandName(b)}</span>
                        </li>
                      {/each}
                    </ul>
                  {/if}
                </div>
                {#if current.job === 'variants'}
                  <p class="faint progress" role="status">{t('Drawing {n} variants at once… {s} s', { n: missing.length, s: seconds })}</p>
                {:else if missing.length && missing.length < 4 && canDraw}
                  <button type="button" class="btn btn-sm preset-tonal-surface make" disabled={busy} onclick={variants}>
                    {t('Make the missing variants')}
                  </button>
                {/if}
                {#if jobError}<p class="err" role="alert">{jobError}</p>{/if}
              {/if}

              {#if drawError}<p class="err" role="alert">{drawError}</p>{/if}

              {#if canDraw}
                <!-- The change is asked in the footer's bar. -->
              {:else if !list.can_edit}
                <p class="faint">{t('Only a lead of the project or of its team draws its mascot.')}</p>
              {:else}
                <p class="faint">{t('The image model was removed: a global lead sets one in Settings → AI.')}</p>
              {/if}
            </div>

            <aside class="side" aria-label={t('Iterations')}>
              <h3>{t('Iterations')}</h3>
              {#if canDraw && iterations.length}
                <button type="button" class="new" disabled={busy} onclick={() => draw('')}>{t('+ Draw again from the name')}</button>
              {/if}
              {#if list?.chosen && list.can_edit}
                <button type="button" class="link back" disabled={busy} onclick={unchoose}>{t('Back to the band icons')}</button>
              {/if}
              <ul>
                {#each iterations as it (it.id)}
                  <li>
                    <button type="button" class="iter" class:on={it.id === selected} aria-pressed={it.id === selected}
                      disabled={busy} onclick={() => (selected = it.id)}>
                      {#if it.base}<img src={thumb(it.base, '128x128')} alt="" />{:else}<span class="thumb-slot" class:pending={!!it.job} aria-hidden="true"></span>{/if}
                      <span class="said">{it.prompt || t('From the name')}</span>
                      {#if it.id === list.chosen}<span class="chosen">{t('In use')}</span>{/if}
                    </button>
                  </li>
                {/each}
              </ul>
            </aside>
          </div>
        {/if}

        <footer class="foot">
          {#if ws && list && canDraw}
            <!-- "Edit with AI" as the thread editor asks it (AiEditBar): one
                 line, Enter sends, a change of the selected mascot. -->
            <form class="ai-bar" class:working={busy} onsubmit={send}>
              <span class="face" aria-hidden="true">
                {#if busy}<LoaderIcon class="size-4 spin" />{:else}<SparklesIcon class="size-4" />{/if}
              </span>
              <input bind:value={text} maxlength="2000" disabled={busy || (!!current && !current.base)}
                placeholder={busy ? t('Drawing…') : current ? t('Change it: …') : t('Describe it: …')}
                aria-label={current ? t('What to change in the selected mascot') : t('What the mascot looks like')}
                autocomplete="off" data-1p-ignore data-lpignore="true" data-bwignore data-form-type="other" />
              {#if text.trim() && !busy}
                <button type="submit" class="act send" aria-label={t('Send')} disabled={!!current && !current.base}><ArrowUpIcon class="size-4" /></button>
              {/if}
            </form>
          {:else}
            <span class="grow"></span>
          {/if}
          {#if !ws}
            <button type="button" class="btn btn-sm preset-tonal-surface" onclick={onclose}>{t('Cancel')}</button>
            <button type="submit" form="mascot-naming" class="btn btn-sm preset-filled-primary-500" disabled={naming || !name.trim()}>
              {#if naming}<Loading compact label={t('Creating')} />{:else}{t('Next')}{/if}
            </button>
          {:else}
          <button type="button" class="btn btn-sm preset-tonal-surface" onclick={onclose}>{wizard ? t('Skip') : t('Close')}</button>
          {/if}
          {#if ws && canDraw && current?.base}
            <button type="button" class="btn btn-sm preset-filled-primary-500" disabled={busy} onclick={use}>
              {#if choosing || chooseAfter}<Loading compact label={t('Saving')} />{:else}{t('Use this mascot')}{/if}
            </button>
          {/if}
        </footer>
      </Dialog.Content>
    </Dialog.Positioner>
  </Portal>
</Dialog>

<style>
  /* A fixed size, whatever the pictures are: the big mascot takes the room
     that is left. Naming (step 1) is the small one. */
  :global(.mascot-dialog) {
    display: flex; flex-direction: column; gap: 0.9rem; padding: 1.1rem 1.25rem; overflow: hidden;
    width: min(58rem, calc(100vw - 2rem)); height: min(40rem, calc(100dvh - 2rem));
  }
  :global(.mascot-dialog.mascot-short) { width: min(30rem, calc(100vw - 2rem)); height: auto; }
  :global(.mascot-dialog > :is(header, footer)) { flex-shrink: 0; }
  .head { display: flex; align-items: flex-start; gap: 0.7rem; }
  .titles { flex: 1; display: grid; gap: 0.15rem; }
  .step { font-size: 0.75rem; font-weight: 700; letter-spacing: 0.04em; text-transform: uppercase; color: var(--faint); }
  :global(.mascot-title) { margin: 0; font-family: var(--font-display); font-size: 1.4rem; font-weight: 400; }
  :global(.mascot-dialog .dialog-sub) { margin: 0; font-size: 0.85rem; color: var(--muted); }
  .x { padding: 0.2rem 0.5rem; border: 0; border-radius: 8px; background: var(--hover); color: var(--text); }
  .faint { margin: 0; font-size: 0.85rem; color: var(--faint); }
  .err { margin: 0; font-size: 0.85rem; color: var(--color-error-500, #c33); overflow-wrap: anywhere; }
  .naming { display: grid; gap: 0.6rem; padding: 0.5rem 0 0.25rem; }
  .name { display: grid; gap: 0.3rem; font-size: 0.85rem; color: var(--muted); }
  .name .input { font-size: 1.05rem; }
  .empty { flex: 1 1 auto; display: grid; align-content: center; gap: 0.4rem; padding: 1.5rem 0.5rem; text-align: center; }
  .empty p { margin: 0; }

  .body {
    flex: 1 1 auto; min-height: 0; display: grid; grid-template-columns: minmax(0, 1fr) 14rem;
    grid-template-rows: minmax(0, 1fr); gap: 1rem;
  }
  /* The stage grows into the room left; the rest keeps its height. Only on a
     very small screen does the column scroll. */
  .main { display: flex; flex-direction: column; gap: 0.6rem; min-width: 0; min-height: 0; overflow: hidden; }
  .main > :not(.stage) { flex-shrink: 0; }

  /* Just the mascot, flat on the modal's surface. The picture never sizes the
     box: it fills it, contained. */
  .stage { position: relative; flex: 1 1 0; min-height: 0; display: grid; place-items: center; }
  .stage img { position: absolute; inset: 0; width: 100%; height: 100%; object-fit: contain; }
  .stage.working img { opacity: 0.35; filter: blur(2px); }
  .stage .err, .stage .faint { position: relative; max-width: 28rem; padding: 1rem; text-align: center; }
  .start { position: relative; display: grid; justify-items: center; gap: 0.6rem; text-align: center; }
  .start .faint { padding: 0; }
  .start .hint { font-size: 0.82rem; }
  .busy { position: absolute; inset: 0; display: grid; place-content: center; justify-items: center; gap: 0.35rem; text-align: center; padding: 1rem; }
  .busy span { font-size: 0.9rem; }

  /* Its one track is the strip's own size, or the row inside sizes to its
     pictures and spills out. */
  .strip { height: 6.75rem; display: grid; grid-template: minmax(0, 1fr) / minmax(0, 1fr); place-items: center; }
  .make { align-self: center; }
  .variants {
    width: 100%; height: 100%; display: grid; grid-template-columns: repeat(4, minmax(0, 1fr));
    /* One row exactly as tall as the strip, so a thumbnail's 100% is the
       room there is, not the picture's own 128 px. */
    grid-template-rows: minmax(0, 1fr); gap: 0.6rem;
    margin: 0; padding: 0; list-style: none;
  }
  .variant { height: 100%; min-height: 0; overflow: hidden; display: grid; grid-template-rows: minmax(0, 1fr) auto; justify-items: center; gap: 0.25rem; }
  .variant img, .slot { width: 100%; height: 100%; min-height: 0; object-fit: contain; }
  .slot { display: block; max-width: 5.5rem; border-radius: 14px; background: var(--hover); }
  .pending .slot, .thumb-slot.pending { animation: breathe 1.6s ease-in-out infinite; }
  @keyframes breathe { 0%, 100% { opacity: 0.45; } 50% { opacity: 1; } }
  .band { display: inline-flex; align-items: center; gap: 0.25rem; font-size: 0.75rem; color: var(--muted); }
  .progress { text-align: center; }

  /* The footer's bar, as AiEditBar's under a thread's document. */
  .ai-bar {
    flex: 1; min-width: 0; display: flex; align-items: center; gap: 0.5rem; padding: 0.35rem 0.4rem 0.35rem 0.55rem;
    border: 1px solid var(--line); border-radius: 14px; background: var(--surface-solid);
    box-shadow: 0 10px 28px -16px rgb(0 0 0 / 0.55);
  }
  .ai-bar:focus-within { border-color: color-mix(in oklab, var(--accent) 45%, var(--line)); }
  .ai-bar .face { display: grid; place-items: center; flex: none; width: 1.7rem; height: 1.7rem; border-radius: 999px; background: var(--hover); color: var(--accent); }
  .ai-bar.working .face { color: var(--muted); background: transparent; }
  .ai-bar input { flex: 1; min-width: 0; padding: 0.3rem 0; border: 0; background: transparent; color: var(--text); font-size: 0.92rem; outline: none; }
  .ai-bar input::placeholder { color: var(--muted); }
  .ai-bar input:disabled { cursor: progress; }
  .act { display: grid; place-items: center; flex: none; width: 1.8rem; height: 1.8rem; border: 0; border-radius: 999px; cursor: pointer; }
  .act.send { background: var(--accent); color: var(--color-primary-contrast-500, white); }
  .act:disabled { opacity: 0.4; cursor: default; }
  .back { align-self: flex-start; }
  .ai-bar :global(.spin), .busy :global(.spin) { animation: mascot-spin 0.9s linear infinite; }
  @keyframes mascot-spin { to { transform: rotate(360deg); } }
  @media (prefers-reduced-motion: reduce) { .ai-bar :global(.spin), .busy :global(.spin) { animation: none; } }

  .side { display: flex; flex-direction: column; gap: 0.5rem; min-height: 0; padding-left: 1rem; border-left: 1px solid var(--line); }
  .side h3 { margin: 0; font-size: 0.8rem; font-weight: 700; color: var(--muted); }
  .side ul { display: grid; align-content: start; gap: 0.4rem; min-height: 0; margin: 0; padding: 0; list-style: none; overflow-y: auto; }
  .new { padding: 0.35rem 0.5rem; border: 1px dashed var(--line); border-radius: 10px; background: none; color: var(--muted); font-size: 0.8rem; text-align: left; }
  .new:hover:not(:disabled) { background: var(--hover); }
  .iter {
    position: relative; display: grid; grid-template-columns: 3rem minmax(0, 1fr); gap: 0.5rem; align-items: center; width: 100%;
    padding: 0.35rem; border: 1px solid transparent; border-radius: 12px; background: none; color: var(--text); text-align: left;
  }
  .iter:hover:not(:disabled) { background: var(--hover); }
  .iter.on { border-color: var(--color-primary-500); background: var(--hover); }
  .iter img, .thumb-slot { width: 3rem; height: 3rem; object-fit: contain; }
  .thumb-slot { display: block; border-radius: 8px; background: var(--hover); }
  .said { font-size: 0.78rem; line-height: 1.3; display: -webkit-box; -webkit-line-clamp: 3; line-clamp: 3; -webkit-box-orient: vertical; overflow: hidden; overflow-wrap: anywhere; }
  .chosen { position: absolute; top: 0.2rem; right: 0.3rem; padding: 0 0.4rem; border-radius: 999px; background: var(--color-primary-500); color: white; font-size: 0.65rem; font-weight: 700; }

  .foot { display: flex; align-items: center; gap: 0.5rem; }
  /* Beside the AI bar, the buttons are as tall as it. */
  .foot:has(.ai-bar) { align-items: stretch; }
  .foot:has(.ai-bar) > .btn { height: auto; padding-inline: 1rem; border-radius: 12px; font-size: 0.92rem; }
  .grow { flex: 1; }
  .link { border: 0; background: none; padding: 0; color: var(--muted); font-size: 0.82rem; text-decoration: underline; }

  /* A phone: one column that scrolls, the stage a fixed height in it. */
  @media (max-width: 40rem) {
    .body { display: flex; flex-direction: column; overflow-x: hidden; overflow-y: auto; margin-inline: -1.25rem; padding-inline: 1.25rem; }
    .main, .side { flex: none; min-height: auto; }
    .main { overflow: visible; }
    .stage { flex: none; height: 15rem; }
    .side { padding-left: 0; border-left: 0; border-top: 1px solid var(--line); padding-top: 0.75rem; }
    /* The iterations: a strip the dialog's full width, a margin each side,
       fading at the edges where there are more to scroll to. */
    .side ul {
      grid-auto-flow: column; grid-auto-columns: 6.5rem; overflow-x: auto; overflow-y: hidden;
      margin-inline: -1.25rem; padding: 0.2rem 1.5rem; scrollbar-width: none; overscroll-behavior-x: contain;
      mask-image: linear-gradient(to right, transparent, #000 1.5rem, #000 calc(100% - 1.5rem), transparent);
    }
    .side ul::-webkit-scrollbar { display: none; }
    .iter { grid-template-columns: none; grid-template-rows: 4.5rem auto; justify-items: center; text-align: center; }
    .iter img, .thumb-slot { width: 4.5rem; height: 4.5rem; }
    .said { -webkit-line-clamp: 2; line-clamp: 2; }
    /* The change to ask on its own row, above Close / Use this mascot. */
    .foot:has(.ai-bar) { flex-wrap: wrap; }
    .foot .ai-bar { flex: 1 1 100%; }
    .foot:has(.ai-bar) > .btn { flex: 1 1 0; min-height: 2.6rem; }
  }
  @media (prefers-reduced-motion: reduce) {
    .pending .slot, .thumb-slot.pending { animation: none; }
  }
</style>
