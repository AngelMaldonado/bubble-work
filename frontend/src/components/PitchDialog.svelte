<script lang="ts">
  /**
   * A pitch, in a focused dialog: the shaped idea a team's leads bet on.
   *
   * Leads write it (title, appetite, the document in Markdown with a rendered
   * tab), mark it ready for the betting table, and there bet on it — a project
   * of the team, one or more owners, the cycle — or pass, which sends it back
   * to draft. Everyone else reads it, from the Inbox. Its size shows as chips
   * in the corner: one blue for a small batch, a stack of red for a cycle.
   */
  import { Dialog, Portal } from '@skeletonlabs/skeleton-svelte';
  import Icon from './Icon.svelte';
  import Prose from './Prose.svelte';
  import { api, type Appetite, type CyclePeriod, type Pitch, type Team, type Workspace } from '../lib/api';
  import { t } from '../lib/i18n';
  import SaveState from './SaveState.svelte';
  import Chips from './Chips.svelte';
  import { chipStack, ownerTeams, teamPicked, toggleTeam } from '../lib/betting';
  import { teams } from '../lib/teams.svelte';
  import MarkdownField from './MarkdownField.svelte';
  import { Autosave } from '../lib/autosave.svelte';
  import { untrack } from 'svelte';
  import AiEditBar, { type AiProposal } from './AiEditBar.svelte';
  import InlineDiff from './InlineDiff.svelte';
  import { ai, checkAi } from '../lib/aiReady.svelte';
  import { chatSeed, planPitch } from '../lib/chatSeed.svelte';
  import MapIcon from '@lucide/svelte/icons/map';

  let {
    pitch,
    lead = false,
    team,
    cycles,
    workspaces = [],
    onclose,
    onchanged,
    editBet = false,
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
    /** a lead may also reshape it once bet (its title and document) */
    editBet?: boolean;
  } = $props();

  // svelte-ignore state_referenced_locally
  let draft = $state({ title: pitch.title, body: pitch.body ?? '', appetite: pitch.appetite as Appetite });
  const editable = $derived(lead && (pitch.status !== 'bet' || editBet));
  // svelte-ignore state_referenced_locally
  let tab = $state<'render' | 'markdown'>(lead && pitch.status === 'draft' && !(pitch.body ?? '').replace(/^#+ .*$/gm, '').trim() ? 'markdown' : 'render');
  let rendered = $state('');
  // The Markdown tab is the editor; finishing in it (Escape, ⌘S) goes back to
  // the rendered tab.
  let writingBody = $state(true);
  $effect(() => {
    if (tab === 'markdown') untrack(() => (writingBody = true));
  });
  $effect(() => {
    if (!writingBody) untrack(() => (tab = 'render'));
  });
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

  // Edit with AI, while the pitch can be shaped: the proposal shows in the
  // body's place; applying it puts it in the draft, which saves on its own.
  checkAi();
  let aiProposal = $state<AiProposal | null>(null);

  // It saves on its own a moment after typing stops (title, appetite and the
  // document), like a thread's document. Every step that changes the pitch's
  // place (to the table, pass, bet) and closing save what is pending first.
  // svelte-ignore state_referenced_locally
  let saved = $state({ title: pitch.title, body: pitch.body ?? '', appetite: pitch.appetite as Appetite });
  const dirty = $derived(draft.title !== saved.title || draft.body !== saved.body || draft.appetite !== saved.appetite);
  const auto = new Autosave(async () => {
    if (!draft.title.trim()) throw new Error(t('a pitch needs a title'));
    const sent = { title: draft.title.trim(), body: draft.body, appetite: draft.appetite };
    const p = await api.savePitch(pitch.id, sent);
    saved = sent;
    onchanged?.(p);
  });
  $effect(() => {
    void draft.title, draft.body, draft.appetite;
    if (untrack(() => editable && dirty)) auto.touch();
  });
  /** Closing saves what is pending first. */
  async function close() {
    if (editable) await auto.flush();
    onclose();
  }
  const members = $derived(team?.members ?? []);
  const ownerGroups = $derived(team ? ownerTeams(team, teams.list) : []);
  /** Saves what is pending, closes, and opens a new chat that cites it. */
  async function plan() {
    if (editable && !(await auto.flush())) return;
    onclose();
    planPitch({ id: pitch.id, title: draft.title.trim() || pitch.title });
  }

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
  const save = async (status?: 'draft' | 'ready') => {
    if (!(await auto.flush())) return;
    return run(() => api.savePitch(pitch.id, { title: draft.title.trim(), body: draft.body, appetite: draft.appetite, ...(status ? { status } : {}) }), !!status);
  };
  const remove = () => { auto.cancel(); return run(async () => { await api.deletePitch(pitch.id); return null; }, true); };
  const pass = async () => { if (await auto.flush()) return run(() => api.pass(pitch.id), true); };

  function openBet() {
    betting = true;
    bet = {
      workspace: workspaces[0]?.id ?? '',
      owners: [],
      cycle: cycles?.next.number ?? 0,
    };
  }
  // Taking the bet back (while its bubble has no threads) asks twice.
  let unbetArmed = $state(false);
  let unbetTimer: ReturnType<typeof setTimeout> | undefined;
  function unbet() {
    if (!unbetArmed) {
      unbetArmed = true;
      clearTimeout(unbetTimer);
      unbetTimer = setTimeout(() => (unbetArmed = false), 3500);
      return;
    }
    unbetArmed = false;
    return run(() => api.unbet(pitch.id), true);
  }
  const place = async () => { if (await auto.flush()) return run(() => api.bet(pitch.id, bet), true); };
  const toggleOwner = (id: string) =>
    (bet.owners = bet.owners.includes(id) ? bet.owners.filter((x) => x !== id) : [...bet.owners, id]);

  const day = (iso: string, back = 0) =>
    new Date(new Date(iso).getTime() - back).toLocaleDateString(undefined, { day: 'numeric', month: 'short', timeZone: 'UTC' });
  const cycleLabel = (c: CyclePeriod) => t('Cycle {n} · {from} – {to}', { n: c.number, from: day(c.start), to: day(c.end, 1) });
  const statusLabel = $derived(
    pitch.status === 'bet' ? t('bet') : pitch.status === 'ready' ? t('at the betting table') : t('draft'),
  );
</script>

<!-- Escape does not close it while the editor is open: in vim it leaves insert mode. -->
<Dialog open closeOnEscape={!(editable && tab === 'markdown')} onOpenChange={(e: { open: boolean }) => { if (!e.open) void close(); }}>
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
          {#if pitch.status !== 'bet'}<span class="status {pitch.status}">{statusLabel}</span>{/if}
          <!-- The size, as chips: what is (or would be) put on the table. -->
          <span class="size" title={draft.appetite === 'small' ? t('Small batch · up to 2 weeks') : t('Big batch · the whole cycle')}>
            <Chips chips={chipStack(draft.appetite)} w="1.5rem" />
            <b>{draft.appetite === 'small' ? '2w' : t('cycle')}</b>
          </span>
        </header>
        <div class="meta">
          <!-- The size (appetite) is chosen at the table, when betting. -->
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
          {#if aiProposal}
            <div class="page"><InlineDiff before={aiProposal.before} after={aiProposal.after} mode={tab === 'markdown' ? 'source' : 'rendered'} render={(md) => api.renderMarkdown(md)} /></div>
          {:else if editable && tab === 'markdown'}
            <!-- The app's Markdown editor: vim keys and the "/" menu, like a thread's. -->
            <div class="md"><MarkdownField bind:value={draft.body} bind:editing={writingBody} modes={false} ai={false} fill
              placeholder={t('The pitch')} render={(md) => api.renderMarkdown(md)} /></div>
          {:else}
            <div class="page"><Prose html={rendered} /></div>
          {/if}
        </div>

        {#if editable && ai.ready && !betting}
          <AiEditBar text={() => draft.body} what="a Shape Up pitch (problem, appetite, solution, rabbit holes, no-gos)"
            bind:proposal={aiProposal} onapply={(md) => { draft.body = md; }} />
        {/if}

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
              <!-- People first, then whole teams (all their people who may own it). -->
              <div class="owners">
                {#each members as m (m.user)}
                  <button type="button" class="owner" class:on={bet.owners.includes(m.user)} aria-pressed={bet.owners.includes(m.user)} onclick={() => toggleOwner(m.user)}>{m.name}</button>
                {/each}
              </div>
            </div>
            {#if team && ownerGroups.length}
            <div class="row">
              <span>{t('Teams')}</span>
              <div class="owners">
                {#each ownerGroups as g (g.id)}
                  {@const got = teamPicked(bet.owners, g.people)}
                  <button type="button" class="owner team" class:on={got === 'all'} class:some={got === 'some'} aria-pressed={got === 'all'}
                    onclick={() => (bet.owners = toggleTeam(bet.owners, g.people))}>👥 {g.name} · {g.people.length}</button>
                {/each}
              </div>
            </div>
            {/if}
            <p class="faint text-sm">{t('A bubble is created in that project, due at the end of the cycle. Its owners break it down into threads.')}</p>
          </section>
        {/if}

        {#if error}<p class="err" role="alert">{error}</p>{/if}

        <footer class="foot">
          {#if lead && pitch.status === 'draft'}
            <button type="button" class="btn btn-sm preset-tonal-error" disabled={busy} onclick={remove}>{t('Delete')}</button>
          {/if}
          <span class="grow"></span>
          {#if editable}<SaveState state={auto.state} />{/if}
          {#if lead && pitch.status === 'bet'}
            <button type="button" class="btn btn-sm {unbetArmed ? 'preset-filled-error-500' : 'preset-tonal-surface'}" disabled={busy} onclick={unbet}>
              {unbetArmed ? t('Sure? Take it back') : t('Take the bet back')}
            </button>
          {/if}
          {#if chatSeed.on}
            <!-- Plan it with the AI: a new chat that cites this pitch. -->
            <button type="button" class="btn btn-sm preset-tonal-primary plan" disabled={busy} onclick={plan}>
              <MapIcon size={15} /> {t('Plan')}
            </button>
          {/if}
          {#if editable && pitch.status === 'bet'}
            <button type="button" class="btn btn-sm preset-tonal-surface" onclick={close}>{t('Close')}</button>
          {:else if editable}
            {#if betting}
              <button type="button" class="btn btn-sm preset-tonal-surface" disabled={busy} onclick={() => (betting = false)}>{t('Cancel')}</button>
              <button type="button" class="bet-raise" disabled={busy || !bet.workspace || !bet.owners.length || !bet.cycle} onclick={place}>
                <Chips chips={chipStack(draft.appetite)} w="1.1rem" /> {t('Bet')}
              </button>
            {:else if pitch.status === 'ready'}
              <button type="button" class="bet-fold" disabled={busy} onclick={pass}>{t('Pass')}</button>
              <button type="button" class="bet-raise" disabled={busy || !workspaces.length} onclick={openBet}>
                <Chips chips={chipStack(draft.appetite)} w="1.1rem" /> {t('Bet…')}
              </button>
            {:else}
              <button type="button" class="btn btn-sm preset-filled-primary-500" disabled={busy || !draft.title.trim()} onclick={() => save('ready')}>{t('To the betting table')}</button>
            {/if}
          {:else}
            <button type="button" class="btn btn-sm preset-tonal-surface" onclick={close}>{t('Close')}</button>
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
  .size { display: inline-flex; align-items: flex-end; gap: 0.35rem; margin-left: auto; padding-bottom: 0.1rem; }
  .plan { font-weight: 800; letter-spacing: 0.06em; text-transform: uppercase; }
  .size b { font-size: 0.78rem; font-weight: 800; color: var(--muted); }
  .status { padding: 0.15rem 0.6rem; border-radius: 999px; font-size: 0.78rem; font-weight: 700; background: var(--surface); border: 1px solid var(--line); color: var(--muted); }
  .status.ready { color: var(--accent); border-color: color-mix(in oklab, var(--accent) 50%, var(--line)); }
  .status.bet { background: var(--accent); border-color: var(--accent); color: var(--color-primary-contrast-500); }
  .meta { display: flex; align-items: center; gap: 0.6rem; flex-wrap: wrap; }
  .tabs { display: inline-flex; padding: 0.2rem; gap: 0.2rem; border: 1px solid var(--line); border-radius: 999px; }
  .tabs { margin-left: auto; }
  .tabs button { padding: 0.2rem 0.75rem; border: 0; border-radius: 999px; background: transparent; color: var(--muted); font-size: 0.85rem; font-weight: 600; }
  .tabs button.on { background: var(--accent); color: var(--color-primary-contrast-500); }
  .body { flex: 1; min-height: 0; display: flex; }
  .page { flex: 1; overflow-y: auto; padding: 1.1rem 1.4rem; border: 1px solid var(--line); border-radius: 12px; background: var(--surface-solid); }
  .md { flex: 1; min-height: 0; display: flex; flex-direction: column; }
  .bet { display: grid; gap: 0.55rem; padding: 0.8rem 0.9rem; border: 1px solid color-mix(in oklab, var(--accent) 40%, var(--line)); border-radius: 12px; background: color-mix(in oklab, var(--accent) 6%, var(--surface-solid)); }
  .bet h3 { display: flex; align-items: center; gap: 0.4rem; margin: 0; font-size: 1rem; }
  .bet label, .bet .row { display: flex; align-items: center; gap: 0.6rem; flex-wrap: wrap; font-size: 0.9rem; }
  .bet label > span, .bet .row > span { min-width: 5rem; color: var(--muted); font-weight: 600; }
  .bet select { padding: 0.2rem 0.5rem; border: 1px solid var(--line); border-radius: 8px; background: var(--surface-solid); color: var(--text); }
  .pick em { color: var(--muted); font-style: normal; font-size: 0.8rem; }
  .owners { display: flex; flex-wrap: wrap; gap: 0.3rem; }
  .owner { padding: 0.15rem 0.6rem; border: 1px solid var(--line); border-radius: 999px; background: var(--surface-solid); color: var(--text); font-size: 0.85rem; }
  .owner.some { border-color: var(--accent); }
  .owner.on { background: var(--accent); border-color: var(--accent); color: var(--color-primary-contrast-500); }
  .foot { display: flex; align-items: center; gap: 0.5rem; flex-wrap: wrap; }
  .grow { flex: 1; }
  .faint { color: var(--muted); }
  .err { color: var(--color-error-500, #c33); font-size: 0.92rem; margin: 0; }
</style>
