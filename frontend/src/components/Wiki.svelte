<script lang="ts">
  // The wiki, against the real repository.
  //
  // Same split as `Thread.svelte`: `WikiView` draws, this holds the tree, the
  // page and what a click on a file means.
  import { ApiError, api, type Entry, type Workspace } from '../lib/api';
  import { Dialog, Portal } from '@skeletonlabs/skeleton-svelte';
  import type { TreeNode } from './SideTree.svelte';
  import FileTextIcon from '@lucide/svelte/icons/file-text';
  import FolderIcon from '@lucide/svelte/icons/folder';
  import WikiView from './WikiView.svelte';
  import Crumbs from './Crumbs.svelte';
  import { readTreeSelection, saveTreeSelection } from '../lib/treeSelection';
  import { t } from '../lib/i18n';
  import { DocBases, docKey } from '../lib/docTarget';

  let {
    workspace,
    path = '',
    onback,
    onopen,
    onsearch,
  }: {
    workspace: Workspace;
    path?: string;
    onback?: () => void;
    /** which page to go to. The caller owns it, because the page is in the URL */
    onopen?: (page: string, replace?: boolean) => void;
    onsearch?: () => void;
  } = $props();

  let entries = $state<Entry[]>([]);
  // The same numbers as in the thread, from the same call: how much was written
  // on each page within the cycle.
  let churn = $state<Record<string, { added: number; removed: number }>>({});
  let html = $state('');
  let error = $state('');
  // The page's markdown and the hash it was READ at. Same contract as a
  // thread's document, because it is the same file in the same repository:
  // every write carries the hash it read, and a 409 means somebody else wrote
  // first rather than a save that quietly wins.
  let content = $state('');
  let hash = $state('');
  let loadedPath = $state('');
  let loadedOwner = $state('');
  // A page synced from GitHub (`owner/repo`) is read here and changed there:
  // the server refuses the write, so the screen does not offer it.
  let source = $state('');
  let sourceUrl = $state('');
  // While a repository syncs the wiki, ALL of docs/ is changed with commits
  // there, not only its folder: no page is written, made, renamed or deleted
  // here. The README is not the wiki and stays editable.
  let wikiFrom = $state<string[]>([]);
  const locked = $derived(!!source || (path.startsWith('docs/') && wikiFrom.length > 0));
  let readGeneration = 0;
  let ticking = false;
  let naming = $state(false);
  let fresh = $state('');
  let doomed = $state(false);
  // Rename the open page: the path inside docs/, without the extension.
  let renaming = $state(false);
  let newName = $state('');
  function askRename() {
    newName = path.replace(/^docs\//, '').replace(/\.md$/, '');
    renaming = true;
  }
  async function rename() {
    const to = newName.trim().replace(/^\/+/, '');
    renaming = false;
    if (!to) return;
    try {
      const out = await api.renamePath(workspace.id, path, to.startsWith('docs/') ? to : `docs/${to}`);
      await loadTree();
      saveTreeSelection(api.me?.id ?? 'local', selectionScope, out.path);
      onopen?.(out.path, true);
    } catch (e) {
      error = (e as Error).message;
    }
  }

  // The tree comes back FLAT — a list of paths, which is what the filesystem
  // has. The nesting is derived here rather than on the server for the same
  // reason the heading rail nests in the browser: it is a way of drawing a list,
  // not a fact about it.
  const nodes = $derived.by((): TreeNode[] => {
    const roots: TreeNode[] = [];
    const dirs = new Map<string, TreeNode>();
    // Only what a person reads HERE. Images live in the repo too, and a wiki
    // that lists its own attachments is a file browser wearing a wiki's
    // clothes; a thread's document lives there too, and it is reached through
    // the thread — where its band, its evidence and its verbs are.
    const pages = entries.filter((e) => !e.dir && e.area !== 'asset' && e.area !== 'thread');
    for (const e of pages) {
      const parts = e.path.split('/');
      let list = roots;
      let at = '';
      for (const dir of parts.slice(0, -1)) {
        at = at ? at + '/' + dir : dir;
        let node = dirs.get(at);
        if (!node) {
          node = { id: 'd:' + at, name: dir, icon: FolderIcon, children: [] };
          dirs.set(at, node);
          list.push(node);
        }
        list = node.children!;
      }
      list.push({ id: e.path, name: e.title || e.name, icon: FileTextIcon, churn: churn[e.path] });
    }
    return roots;
  });

  const selectionScope = $derived(`wiki.${workspace.id}`);
  async function loadTree() {
    const owner = workspace.id;
    try {
      const freshEntries = (await api.tree(owner)).entries;
      if (owner !== workspace.id) return;
      entries = freshEntries;
      const files = entries.filter((e) => !e.dir && e.area !== 'asset' && e.area !== 'thread').map((e) => e.path);
      if (!path) onopen?.(readTreeSelection(api.me?.id ?? 'local', selectionScope, files.length ? files : ['README.md']), true);
      else if (files.includes(path)) saveTreeSelection(api.me?.id ?? 'local', selectionScope, path);
      error = '';
    } catch (e) {
      error = (e as Error).message;
    }
  }

  async function loadPage() {
    if (!path) return;
    const generation = ++readGeneration, selected = path, owner = workspace.id;
    try {
      const doc = await api.readPath(owner, selected);
      bases.seen(doc);
      if (generation !== readGeneration || owner !== workspace.id || selected !== path) return;
      html = doc.html;
      content = doc.content;
      hash = doc.hash;
      loadedPath = doc.path;
      loadedOwner = doc.workspace;
      source = doc.source ?? '';
      sourceUrl = doc.source_url ?? '';
      wikiFrom = doc.wiki_from ?? [];
      if (entries.some((e) => e.path === selected && e.area !== 'thread' && e.area !== 'asset')) saveTreeSelection(api.me?.id ?? 'local', selectionScope, selected);
      error = '';
    } catch (e) {
      if (generation === readGeneration) error = (e as Error).message;
    }
  }

  async function tickTodo(index: number, done: boolean) {
    if (ticking || !loadedPath || loadedOwner !== workspace.id || loadedPath !== path) throw new Error(t('Wait until this document is read or saved.'));
    ticking = true;
    const at = loadedPath, owner = workspace.id;
    try {
      const out = await api.patchPath(owner, at, { base: hash, todo: { index, done } });
      bases.seen(out);
      if (path === at && workspace.id === owner) { readGeneration++; html = out.html; content = out.content; hash = out.hash; }
    } finally { ticking = false; }
  }

  // To the page the text was read from, with that page's hash. Not `path`:
  // it moves the moment another page is picked, while the text it would be
  // given is still the old page's.
  const bases = new DocBases();
  const onScreen = (key: string) => docKey(loadedOwner, loadedPath) === key && loadedPath === path && loadedOwner === workspace.id;
  async function save(markdown: string, key: string): Promise<boolean> {
    const to = bases.target(key);
    if (!to) return false;
    try {
      const out = await api.patchPath(to.workspace, to.path, { base: to.base, content: markdown });
      bases.seen(out);
      if (onScreen(key)) {
        html = out.html;
        content = out.content;
        hash = out.hash;
        error = '';
      }
      await loadTree(); // a page that did not exist does now
      return true;
    } catch (e) {
      if (onScreen(key)) error =
        e instanceof ApiError && e.conflict
          ? t('This page changed elsewhere, so your writing was not saved. Reload it to see what is there.')
          : (e as Error).message;
      return false;
    }
  }

  /** A new page is a WRITE to a path that does not exist yet — there is no
   *  "create" anywhere in this model. The hash of nothing is what says "I know
   *  it is not there", and the server derives it. */
  async function create() {
    const name = fresh.trim();
    naming = false;
    fresh = '';
    if (!name) return;
    const file = (name.endsWith('.md') ? name : `${name}.md`).replace(/^\/+/, '');
    const page = file.startsWith('docs/') || file === 'README.md' ? file : `docs/${file}`;
    try {
      const empty = await api.readPath(workspace.id, page);
      await api.patchPath(workspace.id, page, {
        base: empty.hash,
        content: `# ${name.replace(/\.md$/, '')}\n\n`,
        message: `born: ${page}`,
      });
      await loadTree();
      onopen?.(page);
    } catch (e) {
      error = (e as Error).message;
    }
  }

  async function remove() {
    doomed = false;
    try {
      await api.removePath(workspace.id, path);
      await loadTree();
      // Resolve the first remaining file rather than an unavailable saved id.
      const files = entries.filter((e) => !e.dir && e.area !== 'asset' && e.area !== 'thread');
      const first = files[0]?.path ?? 'README.md';
      saveTreeSelection(api.me?.id ?? 'local', selectionScope, first);
      onopen?.(first, true);
    } catch (e) {
      error = (e as Error).message;
    }
  }

  $effect(() => {
    workspace.id;
    loadTree();
    api
      .changes(workspace.id)
      .then((rows) => {
        churn = Object.fromEntries(rows.map((c) => [c.path, { added: c.added, removed: c.removed }]));
      })
      .catch(() => (churn = {}));
  });
  $effect(() => {
    workspace.id;
    path;
    loadPage();
  });
</script>

{#if error}
  <p class="failed" role="alert">
    {error}
    <button onclick={() => (error = '')} aria-label={t('close')}>×</button>
  </p>
{/if}

<WikiView
  loading={!hash && !error}
  workspace={workspace.name}
  {path}
  {html}
  markdown={content}
  scrollKey={`${loadedOwner}/${loadedPath}`}
  {source}
  {sourceUrl}
  wikiFrom={path.startsWith('docs/') ? wikiFrom : []}
  {locked}
  ontodo={locked ? undefined : tickTodo}
  tree={nodes}
  {onback}
  {onsearch}
  onsave={locked ? undefined : save}
  onattach={(file) => api.uploadAsset(workspace.id, file)}
  ondiff={(since) => api.diff(workspace.id, path, since)}
  onnew={wikiFrom.length ? undefined : () => (naming = true)}
  ondelete={locked ? undefined : () => (doomed = true)}
  onrename={path.startsWith('docs/') && !locked ? askRename : undefined}
  onopen={(id) => {
    // A folder's row is not a page. Zag reports the selection either way, so
    // the filter lives here rather than in the tree.
    if (!id.startsWith('d:')) onopen?.(id);
  }} />

{#if naming}
  <Dialog open onOpenChange={() => (naming = false)}>
    <Portal>
      <Dialog.Backdrop class="scrim" style="z-index: var(--z-drawer-scrim)" />
      <Dialog.Positioner
        class="fixed inset-0 flex items-center justify-center p-4"
        style="z-index: var(--z-drawer)">
        <Dialog.Content class="card bg-surface-100-900 w-full max-w-sm space-y-4 p-5 shadow-xl">
          <div>
            <Crumbs parts={[workspace.name, 'docs']} />
            <Dialog.Title class="text-lg font-bold">{t('New page')}</Dialog.Title>
          </div>
          <Dialog.Description class="muted text-sm">
            {t('Goes under')} <code>docs/</code>. {t('You can nest it by writing the path:')}
            <code>{t('architecture/decisions.md')}</code>.
          </Dialog.Description>
          <form onsubmit={(e) => { e.preventDefault(); create(); }}>
            <input
              class="input"
              placeholder={t('What is it called?')}
              autocomplete="off" data-1p-ignore data-lpignore="true" data-bwignore data-form-type="other"
              bind:value={fresh}
              {@attach (el: HTMLInputElement) => el.focus()} />
            <div class="mt-4 flex justify-end gap-2">
              <button type="button" class="btn btn-sm preset-tonal-surface" onclick={() => (naming = false)}>
                {t('Cancel')}
              </button>
              <button class="btn btn-sm preset-filled-primary-500" disabled={!fresh.trim()}>{t('Create')}</button>
            </div>
          </form>
        </Dialog.Content>
      </Dialog.Positioner>
    </Portal>
  </Dialog>
{/if}

{#if renaming}
  <Dialog open onOpenChange={() => (renaming = false)}>
    <Portal>
      <Dialog.Backdrop class="scrim" style="z-index: var(--z-drawer-scrim)" />
      <Dialog.Positioner
        class="fixed inset-0 flex items-center justify-center p-4"
        style="z-index: var(--z-drawer)">
        <Dialog.Content class="card bg-surface-100-900 w-full max-w-sm space-y-4 p-5 shadow-xl">
          <div>
            <Crumbs parts={[workspace.name, 'docs']} />
            <Dialog.Title class="text-lg font-bold">{t('Rename "{path}"', { path })}</Dialog.Title>
          </div>
          <Dialog.Description class="muted text-sm">
            {t('Stays under')} <code>docs/</code>{t('; write a path to move it to another folder:')}
            <code>{t('architecture/decisions')}</code>{t('. Links other pages have to it do not change on their own.')}
          </Dialog.Description>
          <form onsubmit={(e) => { e.preventDefault(); rename(); }}>
            <input
              class="input"
              autocomplete="off" data-1p-ignore data-lpignore="true" data-bwignore data-form-type="other"
              bind:value={newName}
              {@attach (el: HTMLInputElement) => { el.focus(); el.select(); }} />
            <div class="mt-4 flex justify-end gap-2">
              <button type="button" class="btn btn-sm preset-tonal-surface" onclick={() => (renaming = false)}>
                {t('Cancel')}
              </button>
              <button class="btn btn-sm preset-filled-primary-500"
                disabled={!newName.trim() || `docs/${newName.trim().replace(/\.md$/, '')}.md` === path}>{t('Rename')}</button>
            </div>
          </form>
        </Dialog.Content>
      </Dialog.Positioner>
    </Portal>
  </Dialog>
{/if}

{#if doomed}
  <Dialog open onOpenChange={() => (doomed = false)}>
    <Portal>
      <Dialog.Backdrop class="scrim" style="z-index: var(--z-drawer-scrim)" />
      <Dialog.Positioner
        class="fixed inset-0 flex items-center justify-center p-4"
        style="z-index: var(--z-drawer)">
        <Dialog.Content class="card bg-surface-100-900 w-full max-w-md space-y-4 p-5 shadow-xl">
          <div>
            <Crumbs parts={[workspace.name, 'docs']} />
            <Dialog.Title class="text-lg font-bold">{t('Delete "{path}"?', { path })}</Dialog.Title>
          </div>
          <Dialog.Description class="muted text-sm">
            {t('It leaves the tree and the repository. What was written stays in the git history, which is where it is recovered from if needed.')}
          </Dialog.Description>
          <div class="flex justify-end gap-2">
            <button class="btn btn-sm preset-tonal-surface" onclick={() => (doomed = false)}>{t('Cancel')}</button>
            <button class="btn btn-sm preset-filled-error-500" onclick={remove}>{t('Delete')}</button>
          </div>
        </Dialog.Content>
      </Dialog.Positioner>
    </Portal>
  </Dialog>
{/if}

<style>
  .failed {
    position: fixed;
    top: 1rem;
    left: 50%;
    transform: translateX(-50%);
    z-index: var(--z-toast);
    display: flex;
    align-items: center;
    gap: 0.75rem;
    max-width: min(92vw, 560px);
    margin: 0;
    padding: 0.6rem 0.8rem;
    border: 1px solid var(--color-error-500);
    border-radius: 12px;
    background: var(--surface-solid);
    color: var(--text);
    font-size: 0.85rem;
    box-shadow: 0 8px 24px rgb(0 0 0 / 0.22);
  }
  .failed button { color: var(--faint); font-size: 1rem; line-height: 1; }
</style>
