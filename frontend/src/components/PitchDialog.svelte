<script lang="ts">
  /**
   * A pitch, in a focused dialog: the shaped idea a team's leads bet on.
   *
   * Leads write it (title, appetite, the document in Markdown with a rendered
   * tab), mark it ready for the betting table, and there bet on it — a project
   * of the team, one or more owners, the cycle — or pass, which sends it back
   * to draft. Everyone else reads it: from the Inbox, a bet opens here with a
   * way to its bubble, where its owners break it down into threads.
   */
  import { Dialog, Portal } from '@skeletonlabs/skeleton-svelte';
  import Icon from './Icon.svelte';
  import Prose from './Prose.svelte';
  import { api, type Appetite, type CyclePeriod, type Pitch, type Team, type Workspace } from '../lib/api';
  import { t } from '../lib/i18n';

  let {
    pitch,
    lead = false,
    team,
    cycles,
    workspaces = [],
    onclose,
    onchanged,
    onopenbubble,
  }: {
    pitch: Pitch;
    /** may shape and bet: a lead of its team */
    lead?: boolean;
    team?: Team;
    cycles?: { current?: CyclePeriod; next: CyclePeriod };
    /** the team's projects, where a bet's bubble can live */
    workspaces?: Workspace[];
    onclose: () => void;
    onchanged?: (p: Pitch | null) => void;
    /** open the bet's bubble (on its board) */
    onopenbubble?: (bubble: string) => void;
  } = $props();

  // svelte-ignore state_referenced_locally
  let draft = $state({ title: pitch.title, body: pitch.body ?? '', appetite: pitch.appetite as Appetite });
  const editable = $derived(lead && pitch.status !== 'bet');
  // svelte-ignore state_referenced_locally
  let tab = $state<'render' | 'markdown'>(lead && pitch.status === 'draft' && !(pitch.body ?? '').replace(/^#+ .*$/gm, '').trim() ? 'markdown' : 'render');
  let rendered = $state('');
  let busy = $state(false);
  let error = $state('');
  let betting = $state(false);
  let bet = $state<{ workspace: string; owners: string[]; cycle: number }>({ workspace: '', owners: [], cycle: 0 });

  // The rendered tab follows what is written, a moment after typing stops.
  let timer = 0;
  $effect(() => {
    const body = draft.body;
    if (tab !== 'render') return;
    clearTimeout(timer);
    timer = window.setTimeout(async () => {
      rendered = await api.renderMarkdown(body).catch(() => rendered);
    }, 150);
  });

  const dirty = $derived(draft.title !== pitch.title || draft.body !== (pitch.body ?? '') || draft.appetite !== pitch.appetite);
  const members = $derived(team?.members ?? []);

  async function run(go: () => Promise<Pitch | null>, close = false) {
    busy = true;
    error = '';
    try {
      const p = await go();
      onchanged?.(p);
      if (close) onclose();
    } catch (e) {
      error = (e as Error).message;
    } finally {
      busy = false;
    }
  }
  const save = (status?: 'draft' | 'ready') =>
    run(() => api.savePitch(pitch.id, { title: draft.title.trim(), body: draft.body, appetite: draft.appetite, ...(status ? { status } : {}) }), !!status);
  const remove = () => run(async () => { await api.deletePitch(pitch.id); return null; }, true);
  const pass = () => run(() => api.pass(pitch.id), true);

  function openBet() {
    betting = true;
    bet = {
      workspace: workspaces[0]?.id ?? '',
      owners: [],
      cycle: cycles?.next.number ?? 0,
    };
  }
  const place = () => run(() => api.bet(pitch.id, bet), true);
  const toggleOwner = (id: string) =>
    (bet.owners = bet.owners.includes(id) ? bet.owners.filter((x) => x !== id) : [...bet.owners, id]);

  const day = (iso: string, back = 0) =>
    new Date(new Date(iso).getTime() - back).toLocaleDateString(undefined, { day: 'numeric', month: 'short', timeZone: 'UTC' });
  const cycleLabel = (c: CyclePeriod) => t('Cycle {n} · {from} – {to}', { n: c.number, from: day(c.start), to: day(c.end, 1) });
  const statusLabel = $derived(
    pitch.status === 'bet' ? t('bet') : pitch.status === 'ready' ? t('at the betting table') : t('draft'),
  );
</script>

<Dialog open onOpenChange={(e: { open: boolean }) => { if (!e.open) onclose(); }}>
  <Portal>
    <Dialog.Backdrop class="scrim" style="z-index: var(--z-drawer-scrim)" />
    <Dialog.Positioner class="fixed inset-0 flex items-center justify-center p-4" style="z-index: var(--z-drawer)">
      <Dialog.Content class="card bg-surface-100-900 pitch-dialog shadow-xl">
        <header class="head">
          {#if editable}
            <input class="pitch-title" bind:value={draft.title} maxlength="200" aria-label={t('Pitch title')} placeholder={t('What is this pitch about?')} />
          {:else}
            <Dialog.Title class="pitch-title">{pitch.title}</Dialog.Title>
          {/if}
          <span class="status {pitch.status}">{statusLabel}</span>
        </header>
        <div class="meta">
          <div class="appetite" role="radiogroup" aria-label={t('Appetite')}>
            {#each [['small', t('Small batch · up to 2 weeks')], ['big', t('Big batch · the whole cycle')]] as [k, label] (k)}
              <button type="button" role="radio" aria-checked={draft.appetite === k} class:on={draft.appetite === k}
                disabled={!editable} onclick={() => (draft.appetite = k as Appetite)}>{label}</button>
            {/each}
          </div>
          {#if pitch.author_name}<span class="faint text-sm">{t('shaped by {name}', { name: pitch.author_name })}</span>{/if}
          {#if pitch.team_name}<span class="faint text-sm">· {pitch.team_name}</span>{/if}
          {#if editable}
            <div class="tabs" role="tablist" aria-label={t('View')}>
              <button type="button" role="tab" aria-selected={tab === 'render'} class:on={tab === 'render'} onclick={() => (tab = 'render')}>{t('Render')}</button>
              <button type="button" role="tab" aria-selected={tab === 'markdown'} class:on={tab === 'markdown'} onclick={() => (tab = 'markdown')}>Markdown</button>
            </div>
          {/if}
        </div>

        <div class="body">
          {#if editable && tab === 'markdown'}
            <textarea class="md" bind:value={draft.body} spellcheck="false" aria-label={t('The pitch')}></textarea>
          {:else}
            <div class="page"><Prose html={rendered} /></div>
          {/if}
        </div>

        {#if betting}
          <section class="bet" aria-label={t('Place the bet')}>
            <h3><Icon of="chips" tint size="1.3rem" /> {t('Place the bet')}</h3>
            <label>
              <span>{t('Project')}</span>
              <select bind:value={bet.workspace}>
                {#each workspaces as w (w.id)}<option value={w.id}>{w.name}</option>{/each}
              </select>
            </label>
            <div class="row">
              <span>{t('Cycle')}</span>
              {#if cycles?.current}
                <label class="pick"><input type="radio" bind:group={bet.cycle} value={cycles.current.number} /> {cycleLabel(cycles.current)} <em>{t('under way')}</em></label>
              {/if}
              {#if cycles}
                <label class="pick"><input type="radio" bind:group={bet.cycle} value={cycles.next.number} /> {cycleLabel(cycles.next)} <em>{t('next')}</em></label>
              {/if}
            </div>
            <div class="row">
              <span>{t('Owners')}</span>
              <div class="owners">
                {#each members as m (m.user)}
                  <button type="button" class="owner" class:on={bet.owners.includes(m.user)} aria-pressed={bet.owners.includes(m.user)} onclick={() => toggleOwner(m.user)}>{m.name}</button>
                {/each}
              </div>
            </div>
            <p class="faint text-sm">{t('A bubble is created in that project, due at the end of the cycle. Its owners break it down into threads.')}</p>
          </section>
        {/if}

        {#if error}<p class="err" role="alert">{error}</p>{/if}

        <footer class="foot">
          {#if lead && pitch.status === 'draft'}
            <button type="button" class="btn btn-sm preset-tonal-error" disabled={busy} onclick={remove}>{t('Delete')}</button>
          {/if}
          <span class="grow"></span>
          {#if pitch.status === 'bet' && pitch.bubble && onopenbubble}
            <button type="button" class="btn btn-sm preset-filled-primary-500" onclick={() => onopenbubble?.(pitch.bubble!)}>{t('Break it down')}</button>
          {/if}
          {#if editable}
            {#if betting}
              <button type="button" class="btn btn-sm preset-tonal-surface" disabled={busy} onclick={() => (betting = false)}>{t('Cancel')}</button>
              <button type="button" class="btn btn-sm preset-filled-primary-500" disabled={busy || !bet.workspace || !bet.owners.length || !bet.cycle} onclick={place}>{t('Bet')}</button>
            {:else if pitch.status === 'ready'}
              <button type="button" class="btn btn-sm preset-tonal-surface" disabled={busy} onclick={pass}>{t('Pass')}</button>
              <button type="button" class="btn btn-sm preset-tonal-surface" disabled={busy || !dirty} onclick={() => save()}>{t('Save')}</button>
              <button type="button" class="btn btn-sm preset-filled-primary-500" disabled={busy || !workspaces.length} onclick={openBet}>{t('Bet…')}</button>
            {:else}
              <button type="button" class="btn btn-sm preset-tonal-surface" disabled={busy || !dirty || !draft.title.trim()} onclick={() => save()}>{t('Save')}</button>
              <button type="button" class="btn btn-sm preset-filled-primary-500" disabled={busy || !draft.title.trim()} onclick={() => save('ready')}>{t('To the betting table')}</button>
            {/if}
          {:else}
            <button type="button" class="btn btn-sm preset-tonal-surface" onclick={onclose}>{t('Close')}</button>
          {/if}
        </footer>
      </Dialog.Content>
    </Dialog.Positioner>
  </Portal>
</Dialog>

<style>
  :global(.pitch-dialog) { display: flex; flex-direction: column; gap: 0.7rem; width: min(52rem, 100%); height: min(48rem, 92dvh); padding: 1.1rem 1.25rem; }
  .head { display: flex; align-items: center; gap: 0.8rem; flex-wrap: wrap; }
  :global(.pitch-title) {
    flex: 1; min-width: 12rem; margin: 0; padding: 0.15rem 0.4rem;
    border: 1px solid transparent; border-radius: 8px; background: transparent;
    font-family: var(--font-display); font-size: 1.6rem; font-weight: 400; color: var(--text);
  }
  input:global(.pitch-title):hover, input:global(.pitch-title):focus { border-color: var(--line); background: var(--surface); outline: none; }
  .status { padding: 0.15rem 0.6rem; border-radius: 999px; font-size: 0.78rem; font-weight: 700; background: var(--surface); border: 1px solid var(--line); color: var(--muted); }
  .status.ready { color: var(--accent); border-color: color-mix(in oklab, var(--accent) 50%, var(--line)); }
  .status.bet { background: var(--accent); border-color: var(--accent); color: var(--color-primary-contrast-500); }
  .meta { display: flex; align-items: center; gap: 0.6rem; flex-wrap: wrap; }
  .appetite, .tabs { display: inline-flex; padding: 0.2rem; gap: 0.2rem; border: 1px solid var(--line); border-radius: 999px; }
  .tabs { margin-left: auto; }
  .appetite button, .tabs button { padding: 0.2rem 0.75rem; border: 0; border-radius: 999px; background: transparent; color: var(--muted); font-size: 0.85rem; font-weight: 600; }
  .appetite button.on, .tabs button.on { background: var(--accent); color: var(--color-primary-contrast-500); }
  .appetite button:disabled:not(.on) { opacity: 0.55; }
  .body { flex: 1; min-height: 0; display: flex; }
  .page { flex: 1; overflow-y: auto; padding: 1.1rem 1.4rem; border: 1px solid var(--line); border-radius: 12px; background: var(--surface-solid); }
  .md { flex: 1; resize: none; padding: 1rem 1.1rem; border: 1px solid var(--line); border-radius: 12px; background: var(--surface-solid); color: var(--text); font-family: ui-monospace, SFMono-Regular, Menlo, monospace; font-size: 0.92rem; line-height: 1.6; }
  .md:focus { outline: none; border-color: color-mix(in oklab, var(--accent) 55%, var(--line)); }
  .bet { display: grid; gap: 0.55rem; padding: 0.8rem 0.9rem; border: 1px solid color-mix(in oklab, var(--accent) 40%, var(--line)); border-radius: 12px; background: color-mix(in oklab, var(--accent) 6%, var(--surface-solid)); }
  .bet h3 { display: flex; align-items: center; gap: 0.4rem; margin: 0; font-size: 1rem; }
  .bet label, .bet .row { display: flex; align-items: center; gap: 0.6rem; flex-wrap: wrap; font-size: 0.9rem; }
  .bet label > span, .bet .row > span { min-width: 5rem; color: var(--muted); font-weight: 600; }
  .bet select { padding: 0.2rem 0.5rem; border: 1px solid var(--line); border-radius: 8px; background: var(--surface-solid); color: var(--text); }
  .pick em { color: var(--muted); font-style: normal; font-size: 0.8rem; }
  .owners { display: flex; flex-wrap: wrap; gap: 0.3rem; }
  .owner { padding: 0.15rem 0.6rem; border: 1px solid var(--line); border-radius: 999px; background: var(--surface-solid); color: var(--text); font-size: 0.85rem; }
  .owner.on { background: var(--accent); border-color: var(--accent); color: var(--color-primary-contrast-500); }
  .foot { display: flex; align-items: center; gap: 0.5rem; flex-wrap: wrap; }
  .grow { flex: 1; }
  .faint { color: var(--muted); }
  .err { color: var(--color-error-500, #c33); font-size: 0.92rem; margin: 0; }
</style>
