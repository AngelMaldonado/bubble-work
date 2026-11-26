<script lang="ts">
  /**
   * A team's thread templates: named starting documents. A lead writes them and
   * may mark one as the default; a new thread starts from it unless whoever
   * creates it picks another or a blank one. Nothing is enforced afterwards.
   *
   * They show as a row of little documents with a preview of their first lines;
   * one opens in a focused dialog, rendered or as Markdown to edit. Adding one
   * opens the same dialog.
   */
  import { Dialog, Portal } from '@skeletonlabs/skeleton-svelte';
  import PlusIcon from '@lucide/svelte/icons/plus';
  import { api, type ThreadTemplate } from '../lib/api';
  import { t } from '../lib/i18n';
  import Prose from './Prose.svelte';
  import MarkdownField from './MarkdownField.svelte';
  import SaveState from './SaveState.svelte';
  import { Autosave } from '../lib/autosave.svelte';
  import { untrack } from 'svelte';

  let { team, lead }: { team: string; lead: boolean } = $props();

  type Draft = { id: string; name: string; body: string; is_default: boolean };

  let templates = $state<ThreadTemplate[]>([]);
  /** Each template's rendered body, for its card's preview. */
  let previews = $state<Record<string, string>>({});
  let editing = $state<Draft | null>(null);
  let tab = $state<'render' | 'markdown'>('render');
  let rendered = $state('');
  let error = $state('');
  let busy = $state(false);
  // Where focus lands when the dialog opens: an existing template is read
  // first (its Render tab), a new one is named first (its name field).
  let firstTab = $state<HTMLButtonElement | null>(null);
  let nameField = $state<HTMLInputElement | null>(null);

  async function load() {
    try {
      templates = await api.teamTemplates(team);
      const pairs = await Promise.all(
        templates.map(async (tp) => [tp.id, await api.renderMarkdown(tp.body).catch(() => '')] as const),
      );
      previews = Object.fromEntries(pairs);
    } catch (e) {
      error = (e as Error).message;
    }
  }
  $effect(() => {
    void team;
    load();
  });

  // A template saves on its own a moment after typing stops, like a thread's
  // document: an existing one in place, a new one once it has a name (the
  // first save creates it). «Done» and closing save what is pending.
  let baseline = '';
  const shape = (d: Draft) => JSON.stringify({ name: d.name.trim(), body: d.body, is_default: d.is_default });
  const auto = new Autosave(async () => {
    const d = editing;
    if (!d || !d.name.trim()) return false;
    const sent = shape(d);
    const saved = await api.saveTemplate(team, d.id, { name: d.name.trim(), body: d.body, is_default: d.is_default });
    if (editing === d && !d.id) d.id = saved.id;
    baseline = sent;
  });
  $effect(() => {
    const d = editing;
    if (!d || !lead) return;
    void d.name, d.body, d.is_default;
    if (untrack(() => shape(d) !== baseline)) auto.touch();
  });
  /** Saves what is pending, closes and reads the list again. */
  async function done() {
    if (editing && editing.name.trim()) await auto.flush();
    else auto.cancel();
    editing = null;
    await load();
  }
  // The body is the app's Markdown editor (vim keys, the "/" menu); finishing
  // in it goes back to the rendered tab.
  let writingBody = $state(true);
  $effect(() => {
    if (tab === 'markdown') untrack(() => (writingBody = true));
  });
  $effect(() => {
    if (!writingBody) untrack(() => (tab = 'render'));
  });

  function open(tp?: ThreadTemplate) {
    error = '';
    editing = tp
      ? { id: tp.id, name: tp.name, body: tp.body, is_default: tp.is_default }
      : { id: '', name: '', body: '# {{name}}\n\n', is_default: !templates.length };
    baseline = tp ? shape(editing) : '';
    auto.cancel();
    // A new one is written; an existing one is first read.
    tab = tp && previews[tp.id] ? 'render' : 'markdown';
    rendered = tp ? (previews[tp.id] ?? '') : '';
  }

  // The rendered tab follows what is written, a moment after typing stops.
  let renderTimer = 0;
  $effect(() => {
    const body = editing?.body;
    if (tab !== 'render' || body === undefined) return;
    clearTimeout(renderTimer);
    renderTimer = window.setTimeout(async () => {
      rendered = await api.renderMarkdown(body).catch(() => rendered);
    }, 200);
  });

  async function remove(id: string) {
    busy = true;
    try {
      await api.deleteTemplate(id);
      editing = null;
      await load();
    } catch (e) {
      error = (e as Error).message;
    } finally {
      busy = false;
    }
  }
</script>

<div class="tpl">
  <h4 class="block-title">{t('Thread templates')}</h4>
  {#if !templates.length && !lead}
    <span class="faint text-sm">{t('none: threads start blank')}</span>
  {/if}
  <div class="docs">
    {#each templates as tp (tp.id)}
      <button type="button" class="doc" onclick={() => open(tp)} title={tp.name}>
        <span class="paper" aria-hidden="true">
          <span class="mini">{#if previews[tp.id]}<Prose compact html={previews[tp.id]} />{/if}</span>
        </span>
        <span class="doc-name">{tp.name}</span>
        {#if tp.is_default}<span class="badge">{t('default')}</span>{/if}
      </button>
    {/each}
    {#if lead}
      <button type="button" class="doc add" onclick={() => open()}>
        <span class="paper blank" aria-hidden="true"><PlusIcon class="size-6" /></span>
        <span class="doc-name">{t('+ New template')}</span>
      </button>
    {/if}
  </div>
  {#if error && !editing}<p class="err" role="alert">{error}</p>{/if}
</div>

{#if editing}
  <Dialog open closeOnEscape={!(lead && tab === 'markdown')} onOpenChange={(e: { open: boolean }) => { if (!e.open) void done(); }}
    initialFocusEl={() => (editing?.id ? firstTab : (nameField ?? firstTab))}>
    <Portal>
      <Dialog.Backdrop class="scrim" style="z-index: var(--z-drawer-scrim)" />
      <Dialog.Positioner class="fixed inset-0 flex items-center justify-center p-4" style="z-index: var(--z-drawer)">
        <Dialog.Content class="card bg-surface-100-900 tpl-dialog shadow-xl">
          <form class="tpl-form" onsubmit={(e) => { e.preventDefault(); void done(); }}>
            <header class="tpl-head">
              {#if lead}
                <input class="tpl-name" placeholder={t('Name (Spike, Bug, Feature…)')} bind:value={editing.name} maxlength="80"
                  aria-label={t('Template name')} bind:this={nameField} />
              {:else}
                <Dialog.Title class="tpl-name">{editing.name}</Dialog.Title>
              {/if}
              <div class="tabs" role="tablist" aria-label={t('View')}>
                <button type="button" role="tab" aria-selected={tab === 'render'} class:on={tab === 'render'} bind:this={firstTab} onclick={() => (tab = 'render')}>{t('Render')}</button>
                {#if lead}
                  <button type="button" role="tab" aria-selected={tab === 'markdown'} class:on={tab === 'markdown'} onclick={() => (tab = 'markdown')}>Markdown</button>
                {/if}
              </div>
            </header>

            <div class="tpl-body">
              {#if tab === 'render' || !lead}
                <div class="page"><Prose html={rendered} /></div>
              {:else}
                <div class="md"><MarkdownField bind:value={editing.body} bind:editing={writingBody} modes={false} fill
                  aiWhat="a template a new work thread's document starts from"
                  placeholder={t('The document a thread starts with')} render={(md) => api.renderMarkdown(md)} /></div>
              {/if}
            </div>

            <p class="faint text-sm"><code>{'{{name}}'}</code> {t('becomes the thread\'s name. It is only a starting point: nothing forces anyone to follow it.')}</p>
            {#if error}<p class="err" role="alert">{error}</p>{/if}

            <footer class="tpl-foot">
              {#if lead}
                <label class="text-sm"><input type="checkbox" bind:checked={editing.is_default} /> {t('default for new threads')}</label>
                <span class="grow"></span>
                <SaveState state={auto.state} />
                {#if editing.id}
                  <button type="button" class="btn btn-sm preset-tonal-error" disabled={busy} onclick={() => editing && remove(editing.id)}>{t('Delete')}</button>
                {/if}
                <button class="btn btn-sm preset-filled-primary-500" disabled={busy}>{t('Done')}</button>
              {:else}
                <span class="grow"></span>
                <button type="button" class="btn btn-sm preset-tonal-surface" onclick={() => (editing = null)}>{t('Close')}</button>
              {/if}
            </footer>
          </form>
        </Dialog.Content>
      </Dialog.Positioner>
    </Portal>
  </Dialog>
{/if}

<style>
  /* Opens like every other section of a team (SettingsTeams: --section-gap,
     --title-gap). */
  .tpl { display: grid; gap: var(--title-gap, 0.6rem); margin-top: var(--section-gap, 1.75rem); }
  .block-title { margin: 0; font-size: 1.05rem; font-weight: 700; }

  /* A row of little documents that wraps. */
  .docs { display: flex; flex-wrap: wrap; gap: 0.9rem; }
  .doc {
    display: grid; justify-items: start; gap: 0.35rem; width: 9.5rem;
    padding: 0; border: 0; background: none; text-align: left; color: inherit;
  }
  .paper {
    position: relative; display: block; overflow: hidden;
    width: 100%; aspect-ratio: 3 / 4;
    border: 1px solid var(--line); border-radius: 10px;
    background: var(--surface-solid);
    box-shadow: 0 1px 2px var(--shadow, rgb(0 0 0 / 0.08)), 0 6px 16px -10px var(--shadow-strong, rgb(0 0 0 / 0.25));
    transition: transform 0.15s ease, box-shadow 0.15s ease, border-color 0.15s ease;
  }
  .doc:hover .paper, .doc:focus-visible .paper { transform: translateY(-2px); border-color: color-mix(in oklab, var(--accent) 45%, var(--line)); }
  .doc:focus-visible { outline: none; }
  /* The preview: the real render, at half size, faded out at the bottom. */
  .mini {
    position: absolute; top: 0; left: 0; width: 200%;
    padding: 1rem 1.1rem; transform: scale(0.5); transform-origin: top left;
    pointer-events: none; font-size: 1.02rem;
  }
  .paper:not(.blank)::after {
    content: ''; position: absolute; inset: auto 0 0 0; height: 35%;
    background: linear-gradient(transparent, var(--surface-solid));
  }
  .paper.blank { display: grid; place-items: center; border-style: dashed; background: transparent; color: var(--muted); box-shadow: none; }
  .doc.add:hover .paper { color: var(--text); }
  .doc-name { max-width: 100%; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-size: 0.96rem; font-weight: 600; }
  .doc.add .doc-name { color: var(--muted); font-weight: 500; }
  .badge { font-size: 0.75rem; color: var(--muted); }
  .faint { color: var(--muted); }
  .err { color: var(--color-error-500, #c33); font-size: 0.92rem; }

  /* The dialog: focused, most of the screen, the document in the middle. */
  :global(.tpl-dialog) { width: min(52rem, 100%); height: min(46rem, 90dvh); padding: 1.1rem 1.25rem; }
  .tpl-form { display: flex; flex-direction: column; gap: 0.7rem; height: 100%; }
  .tpl-head { display: flex; align-items: center; gap: 0.8rem; flex-wrap: wrap; }
  :global(.tpl-name) {
    flex: 1; min-width: 12rem; margin: 0; padding: 0.15rem 0.4rem;
    border: 1px solid transparent; border-radius: 8px; background: transparent;
    font-family: var(--font-display); font-size: 1.6rem; font-weight: 400; color: var(--text);
  }
  input:global(.tpl-name):hover, input:global(.tpl-name):focus { border-color: var(--line); background: var(--surface); outline: none; }
  .tabs { display: inline-flex; padding: 0.2rem; gap: 0.2rem; border: 1px solid var(--line); border-radius: 999px; }
  .tabs button { padding: 0.25rem 0.85rem; border: 0; border-radius: 999px; background: transparent; color: var(--muted); font-size: 0.9rem; font-weight: 600; }
  .tabs button.on { background: var(--accent); color: var(--color-primary-contrast-500); }
  .tpl-body { flex: 1; min-height: 0; display: flex; }
  .page { flex: 1; overflow-y: auto; padding: 1.25rem 1.5rem; border: 1px solid var(--line); border-radius: 12px; background: var(--surface-solid); }
  .md { flex: 1; min-height: 0; display: flex; flex-direction: column; }
  .tpl-foot { display: flex; align-items: center; gap: 0.5rem; flex-wrap: wrap; }
  .grow { flex: 1; }
</style>
