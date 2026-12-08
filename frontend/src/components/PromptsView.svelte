<script lang="ts">
  import ChevronLeftIcon from '@lucide/svelte/icons/chevron-left';
  import Loading from './Loading.svelte';
  // Read-only catalog of prompts, shipped skills, and MCP tool references.
  import { t } from '../lib/i18n';
  import { api, type PromptInfo } from '../lib/api';
  import { ago } from '../lib/when';
  import ToolReference from './ToolReference.svelte';
  import Prose from './Prose.svelte';
  import Icon from './Icon.svelte';
  import SideTree from './SideTree.svelte';
  import { promptTree } from '../lib/promptTree';
  import TreePanel from './TreePanel.svelte';
  import { readTreeSelection, saveTreeSelection } from '../lib/treeSelection';
  import { narrow, hudRow } from '../lib/viewport.svelte';
  import ThemeToggle from './ThemeToggle.svelte';
  import FolderTreeIcon from '@lucide/svelte/icons/folder-tree';

  let {
    key = '',
    onback,
    onsearch,
    onpick,
  }: {
    key?: string;
    onback?: () => void;
    onsearch?: () => void;
    /** switching prompt changes the address */
    onpick?: (key: string) => void;
  } = $props();

  let list = $state<PromptInfo[]>([]);
  let remembered = $state('');
  let doc = $state<PromptInfo | null>(null);
  let html = $state('');
  let error = $state('');
  let filter = $state('');
  // On a phone the tree is a drawer, opened from the bar, as a thread's.
  let treeOpen = $state(false);

  const groups: { id: PromptInfo['group']; name: string; face: string }[] = $derived([
    { id: 'agentes', name: t('Agents'), face: 'robot' },
    { id: 'sistema', name: t('System'), face: 'gear' },
    { id: 'in_app', name: t('In-app agents'), face: 'eyes' },
    { id: 'skills', name: t('Skills'), face: 'book' },
    { id: 'tools', name: t('MCP tools'), face: 'tools' },
  ]);
  const current = $derived(key || remembered || list[0]?.key || '');
  const markdown = $derived(doc?.content ?? '');

  async function loadList() {
    try {
      list = await api.prompts();
      remembered = readTreeSelection(api.me?.id ?? 'local', 'prompts', list.map((p) => p.key));
    } catch (e) {
      error = (e as Error).message;
    }
  }
  loadList();

  async function loadDoc(k: string) {
    if (!k) return;
    doc = null;
    html = '';
    error = '';
    try {
      const next = await api.prompt(k);
      if (current !== k) return;
      doc = next;
      saveTreeSelection(api.me?.id ?? 'local', 'prompts', k);
    } catch (e) {
      if (current !== k) return;
      doc = null;
      error = (e as Error).message;
    }
  }
  $effect(() => {
    loadDoc(current);
  });

  $effect(() => {
    const md = markdown;
    api.renderMarkdown(md).then((h) => {
      if (md === markdown) html = h;
    }).catch(() => {});
  });

  const tree = $derived(promptTree(list, groups, filter));
  const defaultCollapsed = $derived((tree.find((g) => g.id === 'group:tools')?.children ?? [])
    .filter((g) => g.children && !g.children.some((p) => p.id === current))
    .map((g) => g.id));
</script>

<div class="screen" aria-label="prompts">
  <div class="topbar page-top">
    <button class="back" onclick={onback} aria-label={t('back to the board')}>
      <span class="back-text"><span aria-hidden="true">←</span> board</span><ChevronLeftIcon class="back-chev" aria-hidden="true" />
    </button>
    <span class="ttl"><Icon of="prompt" tint /> Prompts</span>
    {#if doc}
      <span class="sep" aria-hidden="true">/</span>
      <h2 class="doc">{doc.title}</h2>
      <span class="faint meta">
        {#if doc.group === 'agentes'}
          {doc.updated ? t('version from {ago} · by {author}', { ago: ago(doc.updated), author: doc.author || t('no name') }) : t('Shared default guidelines')}
        {:else if doc.edited}
          {t('edited {ago} · by {author}', { ago: ago(doc.updated ?? ''), author: doc.author || t('no name') })}
        {:else}
          {t('the binary\'s original')}
        {/if}
      </span>
    {:else if narrow.on}
      <h2 class="doc">Prompts</h2>
    {/if}
    <span class="grow"></span>
    {#if doc}
      <span class="pending">{t('read only')}</span>
    {/if}
    {#if narrow.on}
      <button type="button" class="tree-btn" class:on={treeOpen} aria-label="Prompts" title="Prompts"
        aria-expanded={treeOpen} onclick={() => (treeOpen = !treeOpen)}><FolderTreeIcon class="size-5" /></button>
    {/if}
  </div>

  <div class="body">
    <TreePanel name="prompts" drawer={narrow.on && treeOpen} onclose={() => (treeOpen = false)}>
    <aside class="side">
      <input class="input find" type="search" placeholder={t('Search a prompt…')} bind:value={filter}
        autocomplete="off" data-1p-ignore data-lpignore="true" data-bwignore data-form-type="other" />
      <div class="tree">
        <SideTree nodes={tree} selected={current} {defaultCollapsed} expandAll={!!filter.trim()}
          onselect={(n) => { if (n.children) return; treeOpen = false; onpick?.(n.id); }} />
      </div>
    </aside>
    </TreePanel>

    <main class="content" class:pending={!doc && !error}>
      {#if doc}
        <p class="hint"><Icon of="question" tint /> <span>{doc.hint}</span></p>
        {#if doc.stale}
          <p class="card warn">
            <Icon of="warning" tint /> {t('A published override is still in use. The shipped text has changed since it was published.')}
          </p>
        {/if}
        {#key doc.key}
          {#if markdown}
            <Prose {html} scrollKey={`prompts/${doc.key}`} />
          {:else}
            <p class="faint text-sm">{t('Nothing is written here yet.')}</p>
          {/if}
          {#if doc.tool_spec}
            <ToolReference name={doc.title} spec={doc.tool_spec} />
          {/if}
        {/key}
      {:else if error}
        <p class="err" role="alert">{error}</p>
      {:else}
        <Loading label={t('Reading prompt')} />
      {/if}
    </main>
  </div>
</div>

<div class="hud hud-row">
  <button class="hud-btn" onclick={onsearch} title={t('Search · ⌘K')}><Icon of="search" size="1.35rem" tint /></button>
  <!-- On a phone the theme rides in the row, beside search (App leaves its
       corner one out here). -->
  {#if hudRow.on}<ThemeToggle floating={false} />{/if}
</div>

<style>
  .screen { display: flex; flex-direction: column; height: 100dvh; overflow: hidden; }
  .topbar {
    flex: none;
    display: flex;
    align-items: center;
    gap: 0.6rem;
    height: 46px;
    padding: 0 0.9rem;
    border-bottom: 1px solid var(--line);
    background: var(--header-bg);
    -webkit-backdrop-filter: var(--header-blur);
    backdrop-filter: var(--header-blur);
  }
  .back {
    padding: 0.25rem 0.7rem;
    border: 1px solid var(--line);
    border-radius: 999px;
    background: var(--surface);
    color: var(--muted);
    font-size: 0.82rem;
  }
  .back:hover { color: var(--text); background: var(--hover); }
  .ttl { display: inline-flex; align-items: center; gap: 0.4rem; font-weight: 750; font-size: 0.95rem; }
  .sep { color: var(--faint); }
  .doc { margin: 0; font-size: 0.95rem; font-weight: 700; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .meta { font-size: 0.8rem; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .grow { flex: 1; }
  .pending { font-size: 0.8rem; color: var(--muted); }

  .body { flex: 1; min-height: 0; display: flex; }
  .side {
    flex: none;
    width: 100%;
    display: flex;
    flex-direction: column;
    gap: 0.6rem;
    padding: 0.8rem 0.7rem;
    border-right: 1px solid var(--line);
    overflow: hidden;
  }
  .find { font-size: 0.85rem; }
  .tree {
    flex: 1;
    min-height: 0;
    overflow-y: auto;
    /* Put the overlay thumb by the divider, outside the padded tree rows. */
    margin-inline: -0.7rem;
    padding-inline: 0.7rem 1rem;
  }
  .content { flex: 1; min-width: 0; overflow-y: auto; padding: 1rem 1.5rem 4rem; }
  .content.pending { padding: 0; display: flex; }
  .hint {
    display: flex;
    gap: 0.5rem;
    align-items: flex-start;
    max-width: 940px;
    margin: 0 auto 0.8rem;
    color: var(--muted);
    font-size: 0.88rem;
  }
  .warn, .err {
    display: flex;
    gap: 0.5rem;
    align-items: flex-start;
    max-width: 940px;
    margin: 0 auto 0.8rem;
    padding: 0.6rem 0.8rem;
    font-size: 0.86rem;
  }
  .warn { border: 1px solid #f59e0b; border-radius: 10px; }
  .err {
    border-radius: 10px;
    background: color-mix(in oklab, var(--p1, tomato) 14%, transparent);
    color: var(--text);
  }
  .hud { position: fixed; right: 1rem; bottom: calc(1rem + var(--safe-b)); z-index: var(--z-chrome); display: flex; gap: 0.5rem; }
  .hud-btn {
    width: var(--hud-size);
    height: var(--hud-size);
    display: grid;
    place-content: center;
    border: 1px solid var(--line);
    border-radius: 999px;
    background: var(--surface-solid);
  }
  .hud-btn:hover { background: var(--hover); }
  .tree-btn {
    flex: none; display: grid; place-items: center; width: 2.4rem; height: 2.4rem; margin-left: auto;
    border-radius: 999px; border: 1px solid var(--line); background: var(--surface); color: var(--muted);
  }
  .tree-btn.on { color: var(--text); background: var(--hover); }
  /* A phone: the bar says the prompt's name and nothing else; the tree is
     behind its button. */
  @media (max-width: 720px) {
    .ttl, .sep, .meta, .pending, .grow { display: none; }
    .doc { flex: 1 1 auto; min-width: 0; font-size: 1.05rem; }
    .side { border-right: 0; }
  }
</style>
