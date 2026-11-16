<script lang="ts" module>
  export type BrainTab = 'dump' | 'grills' | 'notes';
</script>

<script lang="ts">
  /**
   * The Brain: each person's private scratchpad, apart from the team's work.
   *
   *   Dump    quick dumps (⌘K `/brain`, an agent's brain_capture, here)
   *   Grills  their artifacts (grills, ephemeral markdown) and Grill Me sessions
   *   Notes   their My space notes
   *
   * Nobody else sees any of it, no planning reads it, nothing here warms
   * anything. Something leaves only by its owner's hand: "Send to Dump" copies
   * it into a team's Dump (the Brain keeps its own), "Make it a note" puts a
   * quick dump on the My space canvas.
   */
  import { Dialog, Portal } from '@skeletonlabs/skeleton-svelte';
  import { onDestroy } from 'svelte';
  import Icon from './Icon.svelte';
  import { api, type Artifact, type GrillSession, type PersonalNote } from '../lib/api';
  import { t } from '../lib/i18n';
  import { live } from '../lib/live.svelte';
  import { teams } from '../lib/teams.svelte';
  import { ago } from '../lib/when';

  let {
    tab = $bindable<BrainTab>('dump'),
    onclose,
    onopenartifact,
    onopenspace,
    onopenplanner,
  }: {
    tab?: BrainTab;
    onclose: () => void;
    onopenartifact: (id: string) => void;
    onopenspace: () => void;
    onopenplanner: () => void;
  } = $props();

  let dumps = $state<PersonalNote[]>([]);
  let notes = $state<PersonalNote[]>([]);
  let artifacts = $state<Artifact[]>([]);
  let sessions = $state<GrillSession[]>([]);
  let draft = $state('');
  let busy = $state('');
  let error = $state('');
  let sent = $state<Record<string, string>>({});
  // Where "Send to Dump" sends: the team being worked in, or for the global
  // lead the global bucket.
  let target = $state(teams.global && teams.viewing ? 'global' : teams.current);

  async function load() {
    try {
      const [d, n, a, g] = await Promise.all([
        api.brainDumps(),
        api.personalNotes().then((o) => o.items),
        api.artifacts().then((o) => o.artifacts),
        api.grillSessions().then((o) => o.sessions).catch(() => [] as GrillSession[]),
      ]);
      dumps = d; notes = n; artifacts = a; sessions = g;
    } catch (e) {
      error = (e as Error).message;
    }
  }
  load();
  const offs = ['personal_notes', 'artifacts'].map((c) => live.watch(c, load));
  onDestroy(() => offs.forEach((off) => off()));

  async function keep() {
    const text = draft.trim();
    if (!text || busy) return;
    busy = 'keep'; error = '';
    try {
      await api.brainCapture(text);
      draft = '';
      await load();
    } catch (e) {
      error = (e as Error).message;
    } finally {
      busy = '';
    }
  }

  async function act(id: string, go: () => Promise<unknown>, done?: string) {
    busy = id; error = '';
    try {
      await go();
      if (done) sent = { ...sent, [id]: done };
      await load();
    } catch (e) {
      error = (e as Error).message;
    } finally {
      busy = '';
    }
  }

  const toDump = (n: PersonalNote) =>
    act(n.id, () => api.sendToDump(n.title, n.body ?? '', target), t('Sent to the Dump'));
  const toNote = (n: PersonalNote) => act(n.id, () => api.brainToNote(n.id));
  const drop = (n: PersonalNote) => act(n.id, () => api.remove('personal_notes', n.id));

  const tabs = $derived<{ k: BrainTab; label: string; n: number }[]>([
    { k: 'dump', label: t('Dump'), n: dumps.length },
    { k: 'grills', label: t('Grills'), n: artifacts.filter((a) => a.status === 'open').length + sessions.length },
    { k: 'notes', label: t('Notes'), n: notes.length },
  ]);
</script>

<Dialog open onOpenChange={(e: { open: boolean }) => { if (!e.open) onclose(); }}>
  <Portal>
    <Dialog.Backdrop class="scrim" style="z-index: var(--z-drawer-scrim)" />
    <Dialog.Positioner class="fixed inset-0 flex items-center justify-center p-4" style="z-index: var(--z-drawer)">
      <Dialog.Content class="card bg-surface-100-900 brain-dialog shadow-xl">
        <header class="head">
          <img class="art" src="/brain/tint.png" alt="" />
          <div class="titles">
            <Dialog.Title class="brain-title">{t('Your Brain')}</Dialog.Title>
            <p class="faint text-sm">{t('Private: nobody else sees it and no planning reads it.')}</p>
          </div>
        </header>
        <div class="tabs" role="tablist" aria-label={t('Brain')}>
          {#each tabs as it (it.k)}
            <button type="button" role="tab" aria-selected={tab === it.k} class:on={tab === it.k} onclick={() => (tab = it.k)}>
              {it.label}{#if it.n}<span class="n">{it.n}</span>{/if}
            </button>
          {/each}
        </div>

        <div class="body">
          {#if tab === 'dump'}
            <form class="keep" onsubmit={(e) => { e.preventDefault(); keep(); }}>
              <textarea bind:value={draft} rows="3" placeholder={t('Dump anything: a thought, a scratch, something to grill later…')}
                aria-label={t('Dump into your Brain')}
                onkeydown={(e) => { if (e.key === 'Enter' && (e.metaKey || e.ctrlKey)) { e.preventDefault(); keep(); } }}></textarea>
              <div class="keep-foot">
                <span class="faint text-sm">{t('⌘↵ keeps it · ⌘K /brain from anywhere')}</span>
                <button class="btn btn-sm preset-filled-primary-500" disabled={!draft.trim() || busy === 'keep'}>{t('Keep')}</button>
              </div>
            </form>
            {#if dumps.length}
              <div class="send-to">
                <label class="faint text-sm" for="brain-target">{t('Send to the Dump of')}</label>
                <select id="brain-target" bind:value={target}>
                  {#if teams.global}<option value="global">{t('the global bucket')}</option>{/if}
                  {#each teams.list as tm (tm.id)}<option value={tm.id}>{tm.name}</option>{/each}
                </select>
              </div>
            {/if}
            <ul class="list">
              {#each dumps as n (n.id)}
                <li class="item">
                  <div class="text">
                    <b>{n.title}</b>
                    {#if n.body && n.body !== n.title}<span class="faint">{n.body.slice(n.title.length).trim().slice(0, 240)}</span>{/if}
                    <span class="when">{ago(n.created ?? n.updated)}{#if sent[n.id]} · <span class="ok">{sent[n.id]}</span>{/if}</span>
                  </div>
                  <div class="acts">
                    <button type="button" class="btn btn-sm preset-tonal-primary" disabled={!!busy} onclick={() => toDump(n)} title={t('A copy goes to the team’s Dump; this one stays here')}>
                      <Icon of="dump" tint size="1.1rem" /> {t('Send to Dump')}
                    </button>
                    <button type="button" class="btn btn-sm preset-tonal-surface" disabled={!!busy} onclick={() => toNote(n)}>{t('Make it a note')}</button>
                    <button type="button" class="icon-btn" disabled={!!busy} onclick={() => drop(n)} aria-label={t('Delete “{title}”', { title: n.title })}><Icon of="trash" danger size="1rem" /></button>
                  </div>
                </li>
              {:else}
                <li class="empty faint">{t('Nothing dumped yet. What is only yours lands here, apart from the team’s work.')}</li>
              {/each}
            </ul>
          {:else if tab === 'grills'}
            <ul class="list">
              {#each artifacts as a (a.id)}
                <li class="item">
                  <button type="button" class="open" onclick={() => onopenartifact(a.id)}>
                    <Icon of={a.status === 'open' ? (a.waiting ? 'question' : 'fire') : 'check'} tint size="1.2rem" />
                    <span class="text"><b>{a.title}</b>
                      <span class="when">{a.kind === 'markdown' ? t('.md document') : `${a.answered}/${a.total}`} · {ago(a.touched_at)}</span></span>
                  </button>
                </li>
              {/each}
              {#each sessions as s (s.id)}
                <li class="item">
                  <button type="button" class="open" onclick={onopenplanner}>
                    <Icon of="chat" tint size="1.2rem" />
                    <span class="text"><b>{s.title || t('Grill Me session')}</b><span class="when">Grill Me · {ago(s.updated)}</span></span>
                  </button>
                </li>
              {/each}
              {#if !artifacts.length && !sessions.length}
                <li class="empty faint">{t('Nothing being thought through now. Ask your agent:')} <i>{t('“grill me on …”')}</i></li>
              {/if}
            </ul>
          {:else}
            <ul class="list">
              {#each notes as n (n.id)}
                <li class="item">
                  <button type="button" class="open" onclick={onopenspace}>
                    <span class="swatch" style:background={n.color || 'var(--surface)'}></span>
                    <span class="text"><b>{n.title}</b><span class="when">{ago(n.updated)}</span></span>
                  </button>
                </li>
              {:else}
                <li class="empty faint">{t('No notes on My space yet.')}</li>
              {/each}
            </ul>
            <button type="button" class="btn btn-sm preset-tonal-surface" onclick={onopenspace}>{t('Open My space')}</button>
          {/if}
          {#if error}<p class="err" role="alert">{error}</p>{/if}
        </div>

        <footer class="foot">
          <button type="button" class="btn btn-sm preset-tonal-surface" onclick={onclose}>{t('Close')}</button>
        </footer>
      </Dialog.Content>
    </Dialog.Positioner>
  </Portal>
</Dialog>

<style>
  :global(.brain-dialog) { display: flex; flex-direction: column; gap: 0.8rem; width: min(40rem, 100%); height: min(42rem, 90dvh); padding: 1.1rem 1.25rem; }
  .head { display: flex; align-items: center; gap: 0.8rem; }
  .art { width: 52px; height: 52px; object-fit: contain; filter: drop-shadow(0 6px 10px rgb(11 18 32 / 0.2)); }
  .titles p { margin: 0; }
  :global(.brain-title) { margin: 0; font-family: var(--font-display); font-size: 1.6rem; font-weight: 400; }
  .tabs { display: inline-flex; align-self: flex-start; padding: 0.2rem; gap: 0.2rem; border: 1px solid var(--line); border-radius: 999px; }
  .tabs button { display: inline-flex; align-items: center; gap: 0.35rem; padding: 0.25rem 0.85rem; border: 0; border-radius: 999px; background: transparent; color: var(--muted); font-size: 0.9rem; font-weight: 600; }
  .tabs button.on { background: var(--accent); color: var(--color-primary-contrast-500); }
  .n { min-width: 1.2rem; padding: 0 0.3rem; border-radius: 999px; background: color-mix(in oklab, currentColor 18%, transparent); font-size: 0.72rem; text-align: center; }
  .body { flex: 1; min-height: 0; overflow-y: auto; display: flex; flex-direction: column; gap: 0.7rem; }
  .keep { display: grid; gap: 0.4rem; }
  .keep textarea { width: 100%; resize: vertical; padding: 0.7rem 0.85rem; border: 1px solid var(--line); border-radius: 12px; background: var(--surface-solid); color: var(--text); font: inherit; }
  .keep textarea:focus { outline: none; border-color: color-mix(in oklab, var(--accent) 55%, var(--line)); }
  .keep-foot { display: flex; align-items: center; justify-content: space-between; gap: 0.6rem; }
  .send-to { display: flex; align-items: center; gap: 0.5rem; flex-wrap: wrap; }
  .send-to select { padding: 0.2rem 0.5rem; border: 1px solid var(--line); border-radius: 8px; background: var(--surface-solid); color: var(--text); font-size: 0.88rem; }
  .list { display: grid; gap: 0.45rem; margin: 0; padding: 0; list-style: none; }
  .item { display: flex; align-items: center; gap: 0.6rem; flex-wrap: wrap; padding: 0.55rem 0.7rem; border: 1px solid var(--line); border-radius: 12px; background: var(--surface-solid); }
  .text { display: grid; gap: 0.1rem; flex: 1; min-width: 12rem; }
  .text b { overflow-wrap: anywhere; }
  .text .faint { font-size: 0.85rem; white-space: pre-line; }
  .when { color: var(--muted); font-size: 0.75rem; }
  .ok { color: var(--accent); font-weight: 600; }
  .acts { display: flex; align-items: center; gap: 0.35rem; flex-wrap: wrap; }
  .open { display: flex; align-items: center; gap: 0.6rem; width: 100%; padding: 0; border: 0; background: none; color: inherit; text-align: left; }
  .item:has(.open:hover) { border-color: color-mix(in oklab, var(--accent) 45%, var(--line)); }
  .icon-btn { display: grid; place-items: center; width: 1.8rem; height: 1.8rem; padding: 0; border: 0; border-radius: 999px; background: transparent; }
  .icon-btn:hover { background: color-mix(in oklab, var(--color-error-500) 12%, transparent); }
  .swatch { width: 0.9rem; height: 0.9rem; flex: 0 0 auto; border: 1px solid var(--line); border-radius: 4px; }
  .empty { padding: 0.8rem 0.2rem; border: 0; background: none; }
  .faint { color: var(--muted); }
  .err { color: var(--color-error-500, #c33); font-size: 0.92rem; }
  .foot { display: flex; justify-content: flex-end; }
</style>
