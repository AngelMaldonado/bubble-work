<script lang="ts">
  // The owner's recent thinking and Reports. Listing a Report here never
  // changes who can read it.
  import { Dialog, Portal } from '@skeletonlabs/skeleton-svelte';
  import Icon from './Icon.svelte';
  import AskerFace from './AskerFace.svelte';
  import { api, type ForYouItem, type PersonalNote } from '../lib/api';
  import type { BrainEntry, BrainFeed, BrainTab } from '../lib/brain';
  import { activeEntries, askedBy, askedTo, entryKey } from '../lib/forYou';
  import { t } from '../lib/i18n';
  import { teams } from '../lib/teams.svelte';
  import { ago } from '../lib/when';

  let {
    tab = 'recent', feed, forYou = [], loading, readError,
    onclose, onopen, onopenspace, onnoteschange,
  }: {
    tab?: BrainTab;
    feed: BrainFeed;
    /** what waits on my answers: those entries glow */
    forYou?: ForYouItem[];
    loading: boolean;
    readError: string;
    onclose: () => void;
    onopen: (entry: BrainEntry, tab: BrainTab) => void;
    onopenspace: () => void;
    onnoteschange: () => Promise<void>;
  } = $props();

  let draft = $state('');
  let busy = $state('');
  let error = $state('');
  let sent = $state<Record<string, string>>({});
  let target = $state(teams.global && teams.viewing ? 'global' : teams.current);

  async function keep() {
    const text = draft.trim();
    if (!text || busy) return;
    await act('keep', async () => { await api.brainCapture(text); draft = ''; });
  }

  async function act(id: string, go: () => Promise<unknown>, done?: string) {
    busy = id; error = '';
    try {
      await go();
      if (done) sent = { ...sent, [id]: done };
      await onnoteschange();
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

  const tabs = $derived<{ k: BrainTab; label: string }[]>([
    { k: 'recent', label: t('Recent') },
    { k: 'thoughts', label: t('Thoughts') },
    { k: 'grills', label: t('Grills') },
    { k: 'artifacts', label: t('Temporary artifacts') },
    { k: 'notes', label: t('Notes') },
    { k: 'reports', label: t('Reports') },
  ]);
  const entries = $derived(tab === 'recent' ? feed.entries : feed.entries.filter((e) => e.section === tab));
  const capture = $derived(tab === 'recent' || tab === 'thoughts');
  const active = $derived(activeEntries(feed.entries, forYou));
  const me = $derived(api.me?.id);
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
            <p class="faint text-sm">{t('Your thoughts, grills and notes are private. Reports keep their existing sharing rules.')}</p>
          </div>
        </header>
        <div class="tabs" role="group" aria-label={t('Brain')}>
          {#each tabs as it (it.k)}
            <button type="button" aria-pressed={tab === it.k} class:on={tab === it.k} onclick={() => (tab = it.k)}>
              {it.label}{#if it.k !== 'recent'}<span class="n">{feed.counts[it.k]}</span>{/if}
              {#if it.k === 'grills' && active.size}<span class="n hot" title={t('{n} waiting for your answers', { n: active.size })}
                aria-label={t('{n} waiting for your answers', { n: active.size })}>{active.size}</span>{/if}
            </button>
          {/each}
        </div>

        <div class="body">
          {#if capture}
            <form class="keep" onsubmit={(e) => { e.preventDefault(); keep(); }}>
              <textarea bind:value={draft} rows="3" placeholder={t('Dump anything: a thought, a scratch, something to grill later…')}
                aria-label={t('Dump into your Brain')}
                onkeydown={(e) => { if (e.key === 'Enter' && (e.metaKey || e.ctrlKey)) { e.preventDefault(); keep(); } }}></textarea>
              <div class="keep-foot">
                <span class="faint text-sm">{t('⌘↵ keeps it · ⌘K /brain from anywhere')}</span>
                <button class="btn btn-sm preset-filled-primary-500" disabled={!draft.trim() || !!busy}>{t('Keep')}</button>
              </div>
            </form>
            {#if feed.counts.thoughts}
              <div class="send-to">
                <label class="faint text-sm" for="brain-target">{t('Send to the Dump of')}</label>
                <select id="brain-target" bind:value={target}>
                  {#if teams.global}<option value="global">{t('the global bucket')}</option>{/if}
                  {#each teams.list as tm (tm.id)}<option value={tm.id}>{tm.name}</option>{/each}
                </select>
              </div>
            {/if}
          {/if}

          <ul class="list" aria-busy={loading}>
            {#each entries as entry (`${entry.kind}:${entry.id}`)}
              {@const waits = active.get(entryKey(entry))}
              <li class="item" class:active={!!waits}>
                {#if entry.kind === 'thought'}
                  {@const n = entry.note}
                  <div class="text">
                    <b>{n.title}</b>
                    {#if n.body && n.body !== n.title}<span class="faint">{n.body.slice(n.title.length).trim().slice(0, 240)}</span>{/if}
                    <span class="when">{t('Thought')} · {ago(entry.at)}{#if sent[n.id]} · <span class="ok">{sent[n.id]}</span>{/if}</span>
                  </div>
                  <div class="acts">
                    <button type="button" class="btn btn-sm preset-tonal-primary" disabled={!!busy} onclick={() => toDump(n)} title={t('A copy goes to the team’s Dump; this one stays here')}>
                      <Icon of="dump" tint size="1.1rem" /> {t('Send to Dump')}
                    </button>
                    <button type="button" class="btn btn-sm preset-tonal-surface" disabled={!!busy} onclick={() => toNote(n)}>{t('Make it a note')}</button>
                    <button type="button" class="icon-btn" disabled={!!busy} onclick={() => drop(n)} aria-label={t('Delete “{title}”', { title: n.title })}><Icon of="trash" danger size="1rem" /></button>
                  </div>
                {:else}
                  <button type="button" class="open" onclick={() => onopen(entry, tab)}>
                    {#if entry.kind === 'artifact'}
                      {@const a = entry.artifact}
                      {@const asker = askedBy(a, me)}
                      {@const askee = askedTo(a, me)}
                      {#if asker}<AskerFace person={asker} size={28} />
                      {:else}<Icon of={entry.section === 'artifacts' ? 'document' : a.status === 'open' ? 'question' : 'check'} tint size="1.2rem" />{/if}
                      <span class="text"><b>{a.title}</b><span class="when">
                        {#if entry.section === 'artifacts'}{a.document?.filename || t('.md document')}
                        {:else}{t('Grill')}{#if asker} · {t('from {name}', { name: asker.name || t('Someone') })}{:else if askee} · {t('asked to {name}', { name: askee.name || t('Someone') })}{/if}
                          · {a.answered}/{a.total}{#if a.status === 'open' && a.waiting} · {t('{n} to answer', { n: a.waiting })}{/if}{/if}
                        · {ago(entry.at)}
                      </span></span>
                    {:else if entry.kind === 'session'}
                      <Icon of="chat" tint size="1.2rem" />
                      <span class="text"><b>{entry.session.title || t('Grill Me session')}</b>
                        <span class="when">Grill Me{#if waits?.unanswered} · {t('{n} to answer', { n: waits.unanswered })}{/if} · {ago(entry.at)}</span></span>
                    {:else if entry.kind === 'report'}
                      {@const r = entry.report}
                      <Icon of="document" tint size="1.2rem" />
                      <span class="text"><b>{t('Your Report of {day}', { day: r.day })}</b>
                        {#if r.summary}<span class="faint">{r.summary.slice(0, 240)}</span>{/if}
                        <span class="when">{r.status === 'published' ? t('published') : r.status === 'waiting' ? t('waiting for answers') : t('ready to publish')} · {ago(entry.at)}</span></span>
                    {:else}
                      <span class="swatch" style:background={entry.note.color || 'var(--surface)'}></span>
                      <span class="text"><b>{entry.note.title}</b>
                        {#if entry.note.body}<span class="faint">{entry.note.body.slice(0, 160)}</span>{/if}
                        <span class="when">{t('Note')} · {ago(entry.at)}</span></span>
                    {/if}
                  </button>
                {/if}
              </li>
            {:else}
              {#if loading}<li class="empty faint">{t('Loading your Brain…')}</li>
              {:else if !readError}<li class="empty faint">{t('Nothing here yet.')}</li>{/if}
            {/each}
          </ul>

          {#if tab === 'notes'}<button type="button" class="btn btn-sm preset-tonal-surface" onclick={onopenspace}>{t('Open My space')}</button>{/if}
          {#if error || readError}<p class="err" role="alert">{error || readError}</p>{/if}
        </div>

        <footer class="foot">
          <button type="button" class="btn btn-sm preset-tonal-surface" onclick={onclose}>{t('Close')}</button>
        </footer>
      </Dialog.Content>
    </Dialog.Positioner>
  </Portal>
</Dialog>

<style>
  :global(.brain-dialog) { display: flex; flex-direction: column; gap: 0.8rem; width: min(44rem, 100%); height: min(42rem, 90dvh); padding: 1.1rem 1.25rem; }
  .head { display: flex; align-items: center; gap: 0.8rem; }
  .art { width: 52px; height: 52px; object-fit: contain; filter: drop-shadow(0 6px 10px rgb(11 18 32 / 0.2)); }
  .titles p { margin: 0; }
  :global(.brain-title) { margin: 0; font-family: var(--font-display); font-size: 1.6rem; font-weight: 400; }
  .tabs { display: flex; flex-wrap: wrap; gap: 0.25rem; }
  .tabs button { display: inline-flex; align-items: center; gap: 0.35rem; padding: 0.25rem 0.65rem; border: 1px solid var(--line); border-radius: 999px; background: transparent; color: var(--muted); font-size: 0.85rem; font-weight: 600; }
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
  .text { display: grid; gap: 0.1rem; flex: 1; min-width: 0; overflow-wrap: anywhere; }
  .text .faint { font-size: 0.85rem; white-space: pre-line; }
  .when { color: var(--muted); font-size: 0.75rem; }
  .ok { color: var(--accent); font-weight: 600; }
  .acts { display: flex; align-items: center; gap: 0.35rem; flex-wrap: wrap; }
  .open { display: flex; align-items: center; gap: 0.6rem; width: 100%; padding: 0; border: 0; background: none; color: inherit; text-align: left; }
  .item:has(.open:hover) { border-color: color-mix(in oklab, var(--accent) 45%, var(--line)); }
  /* Waiting on my answers: the same accent halo as the Brain in the HUD. */
  .item.active { border-color: color-mix(in oklab, var(--accent) 60%, var(--line));
    box-shadow: 0 0 0 3px color-mix(in oklab, var(--accent) 16%, transparent), 0 0 18px color-mix(in oklab, var(--accent) 32%, transparent);
    animation: brain-item-call 2.4s ease-in-out infinite alternate; }
  @keyframes brain-item-call {
    from { box-shadow: 0 0 0 2px color-mix(in oklab, var(--accent) 10%, transparent), 0 0 8px color-mix(in oklab, var(--accent) 18%, transparent); }
    to { box-shadow: 0 0 0 3px color-mix(in oklab, var(--accent) 20%, transparent), 0 0 20px color-mix(in oklab, var(--accent) 38%, transparent); }
  }
  .n.hot { background: var(--accent); color: var(--color-primary-contrast-500);
    box-shadow: 0 0 8px color-mix(in oklab, var(--accent) 60%, transparent); }
  .tabs button.on .n.hot { background: var(--color-primary-contrast-500); color: var(--accent); }
  @media (prefers-reduced-motion: reduce) { .item.active { animation: none; } }
  .icon-btn { display: grid; place-items: center; width: 1.8rem; height: 1.8rem; padding: 0; border: 0; border-radius: 999px; background: transparent; }
  .icon-btn:hover { background: color-mix(in oklab, var(--color-error-500) 12%, transparent); }
  .swatch { width: 0.9rem; height: 0.9rem; flex: 0 0 auto; border: 1px solid var(--line); border-radius: 4px; }
  .empty { padding: 0.8rem 0.2rem; }
  .faint { color: var(--muted); }
  .err { color: var(--color-error-500, #c33); font-size: 0.92rem; }
  .foot { display: flex; justify-content: flex-end; }
</style>
