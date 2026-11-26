<script lang="ts">
  import Loading from './Loading.svelte';
  // A thread, against the real server.
  //
  // `ThreadView` draws; this holds the document, the hash it was read at, and
  // what happens when the write comes back 409.
  //
  // Every write carries the hash it read. That is the only thing standing
  // between two editors and a lost paragraph, and it is why a conflict is a
  // banner offering a reload rather than a save that quietly wins.
  import { ApiError, api, type Doc, type State, type ThreadHeat, type Workspace } from '../lib/api';
  import { bandName } from '../lib/bands';
  import { readTreeSelection, saveTreeSelection } from '../lib/treeSelection';
  import ThreadView from './ThreadView.svelte';
  import Confirm, { type Doom } from './Confirm.svelte';
  import Comments from './Comments.svelte';
  import { resource } from '../lib/resource.svelte';
  import { Dialog, Portal } from '@skeletonlabs/skeleton-svelte';
  import Crumbs from './Crumbs.svelte';
  import { lastOpenBubble } from '../lib/filters.svelte';
  import { boardUrl } from '../lib/routes';
  import { t } from '../lib/i18n';
  import { DocBases, docKey } from '../lib/docTarget';

  let {
    thread,
    workspace,
    onback,
    onsearch,
    onchanged,
    onnavigate,
  }: {
    thread: ThreadHeat;
    workspace: Workspace;
    onback?: () => void;
    onsearch?: () => void;
    /** the thread's row changed — the board is stale now */
    onchanged?: () => void;
    onnavigate?: (url:string)=>void;
  } = $props();

  // The workflow and the bubbles, for the two verbs that need them. Fetched
  // when the thread opens rather than kept in a store: they are small, they are
  // the workspace's configuration, and a copy that lives longer than the screen
  // is a copy that goes out of date.
  // Each read on its own: a failure keeps what was shown.
  const statesR = resource(() => api.states(workspace.id), { key: () => workspace.id, keep: true, initial: [] as State[] });
  const bubblesR = resource(() => api.bubbles(workspace.id), { key: () => workspace.id, keep: true, initial: [] as { id: string; name: string }[] });
  const states = $derived(statesR.data);
  const bubbles = $derived(bubblesR.data);

  // The priority shown at the top is its BUBBLE's. A thread no longer has its
  // own: whoever orchestrates decides it, and repeating it per piece would say
  // each is worth something different inside the same body of work. Empty if
  // the thread is in no bubble, which is an answer and not a gap.
  const priosR = resource(
    () => api.priorities(workspace.id).then((rows) => Object.fromEntries(rows.map((r) => [r.id, r.priority])) as Record<string, string>),
    { key: () => workspace.id, keep: true, initial: {} as Record<string, string> },
  );
  const prios = $derived(priosR.data);
  const bubblePriority = $derived(thread.bubble ? (prios[thread.bubble] ?? '') : '');

  // Where this thread lives, for the header of every modal opened from here.
  // `bubbles` arrives after the thread: until then the module level is simply
  // absent, and `Crumbs` does not draw what does not exist.
  const bubbleName = $derived(
    thread.bubble ? (bubbles.find((b) => b.id === thread.bubble)?.name ?? '') : '',
  );
  const where = $derived([workspace.name, bubbleName]);

  // The comments. The count is read when the thread opens so it can go on the
  // verb: making you open the drawer to learn whether there is anything to read
  // is exactly what a counter avoids.
  let talking = $state(false);
  // The counter moves even with the drawer closed: knowing there is something
  // new to read is half of a counter's value.
  const talkR = resource(() => api.comments(thread.id).then((c) => c.length).catch(() => 0), {
    key: () => thread.id,
    keep: true,
    initial: 0,
    watch: [{
      topic: 'comments',
      // Another thread is talking; not this one.
      when: (data) => {
        const rec = (data as { record?: { thread?: string } } | null)?.record;
        return !(rec?.thread && rec.thread !== thread.id);
      },
    }],
  });
  const talk = $derived(talkR.data);

  let moving = $state(false);
  let doomed = $state(false);
  let doom = $state<Doom>(null);

  /** Completing is a STATE reaching the completed group, never a field somebody
   *  writes: that is how the server decides it too (`internal/bubble/events.go`),
   *  and a second way of saying "done" is a second answer to it. */
  const completedState = $derived(states.find((s) => s.group === 'completed'));
  const openState = $derived(states.find((s) => s.is_default) ?? states.find((s) => s.group !== 'completed' && s.group !== 'cancelled'));
  // The flow: commit it, ask for a review, or send it back with changes. Each is
  // offered only from the group it makes sense from, and only if the workspace
  // has a state in the group it goes to.
  const group = $derived(thread.state_group ?? '');
  const firstOf = (g: State['group']) => states.find((s) => s.group === g);
  const commitTo = $derived(group === '' || group === 'backlog' ? firstOf('unstarted') : undefined);
  const reviewTo = $derived(group === 'started' ? firstOf('review') : undefined);
  const changesTo = $derived(group === 'review' ? firstOf('started') : undefined);

  async function setState(state?: State, leave = true) {
    if (!state) {
      error = t('This project has no state for that. Define it in its workflow.');
      return;
    }
    try {
      await api.update('threads', thread.id, { state: state.id });
      onchanged?.();
      if (leave) onback?.();
    } catch (e) {
      error = (e as Error).message;
    }
  }

  async function moveTo(bubble: string) {
    moving = false;
    try {
      await api.update('threads', thread.id, { bubble });
      onchanged?.();
    } catch (e) {
      error = (e as Error).message;
    }
  }

  async function reallyDelete() {
    doomed = false;
    try {
      await api.deleteThread(thread.id);
      onchanged?.();
      onback?.();
    } catch (e) {
      error = (e as Error).message;
    }
  }

  let doc = $state<Doc | null>(null);
  let error = $state('');
  let elsewhere = $state(false);
  let saving = $state(false);

  // A thread has ITS document, and — when the work asks for it — others beside
  // it, in `threads/<seq>-<slug>/`. `openPage` says which one is on screen; `''`
  // is the thread's own, the one heat, the todos and the Definition of Done are
  // read from. The others are ordinary documents that happen to belong here.
  let mainPath = $state('');
  let pages = $state<{ path: string; name: string }[]>([]);
  // How much was written in each file within the cycle. One call for the whole
  // repository: the numbers are for a column, and a column that costs one
  // request per row stops being drawn.
  let churn = $state<Record<string, { added: number; removed: number }>>({});
  async function loadChurn() {
    try {
      const rows = await api.changes(workspace.id);
      churn = Object.fromEntries(rows.map((c) => [c.path, { added: c.added, removed: c.removed }]));
    } catch {
      churn = {};
    }
  }
  let openPage = $state('');
  let restoredTree = '';
  const selectionScope = $derived(`thread.${workspace.id}.${thread.id}`);
  function pickPage(page: string) {
    if (page && !pages.some((p) => p.path === page)) return;
    restoredTree = selectionScope;
    saveTreeSelection(api.me?.id ?? 'local', selectionScope, page ? `page:${page}` : 'doc');
    openPage = page;
  }

  const pagesDir = $derived(mainPath.replace(/\.md$/, ''));

  async function loadPages() {
    if (!mainPath) return;
    const owner = workspace.id, who = thread.id, main = mainPath, scope = selectionScope;
    try {
      const { entries } = await api.tree(owner);
      if (owner !== workspace.id || who !== thread.id || main !== mainPath) return;
      const dir = main.replace(/\.md$/, '') + '/';
      pages = entries
        .filter((e) => !e.dir && e.path.startsWith(dir))
        .map((e) => ({ path: e.path, name: e.title || e.name }));
      if (restoredTree !== scope) {
        const selected = readTreeSelection(api.me?.id ?? 'local', scope, ['doc', ...pages.map((p) => `page:${p.path}`)]);
        pickPage(selected === 'doc' ? '' : selected.slice(5));
      } else if (openPage && !pages.some((p) => p.path === openPage)) pickPage('');
    } catch {
      if (owner === workspace.id && who === thread.id) pages = [];
    }
  }

  let readGeneration = 0;
  async function load() {
    const generation = ++readGeneration, selected = openPage, who = thread.id, owner = workspace.id;
    try {
      const next = selected ? await api.readPath(owner, selected) : await api.readThread(who);
      bases.seen(next);
      if (generation !== readGeneration || selected !== openPage || who !== thread.id || owner !== workspace.id) return;
      doc = next;
      // The thread's own path is what names its folder, so it is remembered
      // even while another page is open.
      if (!selected) mainPath = next.path;
      error = '';
      elsewhere = false;
    } catch (e) {
      if (generation === readGeneration) error = (e as Error).message;
    }
  }

  // Each thread owns its remembered file. Restore it only after its current
  // file list arrives; never reuse the previous thread's pages or selection.
  let openedThread = '';
  $effect(() => {
    const who = selectionScope;
    if (openedThread !== who) {
      openedThread = who; restoredTree = ''; mainPath = ''; pages = []; doc = null; openPage = '';
    }
  });
  $effect(() => {
    thread.id;
    openPage;
    load();
  });
  $effect(() => {
    mainPath;
    workspace.id;
    loadPages();
    loadChurn();
  });

  /** Another document for this thread. Named here for the same reason a thread
   *  is: a file's name IS its title, so asking is the whole of creating it. */
  async function newPage(name: string) {
    const slug =
      name
        .toLowerCase()
        .normalize('NFD')
        .replace(/[\u0300-\u036f]/g, '')
        .replace(/[^a-z0-9]+/g, '-')
        .replace(/^-+|-+$/g, '') || 'documento';
    const at = `${pagesDir}/${slug}.md`;
    try {
      const empty = await api.readPath(workspace.id, at);
      await api.patchPath(workspace.id, at, {
        base: empty.hash,
        content: `# ${name}\n\n`,
        message: `born: ${at}`,
      });
      await loadPages();
      pickPage(at);
    } catch (e) {
      error = (e as Error).message;
    }
  }

  // Renaming one of the thread's files: it stays in its folder, only the name changes.
  let renamingPage = $state('');
  let pageName = $state('');
  function askRenamePage(at: string) {
    renamingPage = at;
    pageName = at.split('/').pop()?.replace(/\.md$/, '') ?? '';
  }
  async function renamePage() {
    const from = renamingPage, to = pageName.trim();
    renamingPage = '';
    if (!to) return;
    try {
      const out = await api.renamePath(workspace.id, from, to);
      await loadPages();
      if (openPage === from) pickPage(out.path);
    } catch (e) {
      error = (e as Error).message;
    }
  }

  function askRemovePage(at: string) {
    doom = {
      title: t('Delete "{name}"?', { name: pages.find((p) => p.path === at)?.name ?? at }),
      body: t('It leaves the thread and the repository. What was written stays in the git history, which is where it is recovered from if needed.'),
      crumbs: [...where, thread.name],
      go: async () => {
        try {
          await api.removePath(workspace.id, at);
          if (openPage === at) pickPage('');
          await loadPages();
          await load();
        } catch (e) {
          error = (e as Error).message;
        }
      },
    };
  }

  async function tickTodo(index: number, done: boolean) {
    if (!doc || saving || elsewhere || doc.thread !== thread.id || doc.workspace !== workspace.id || doc.path !== (openPage || mainPath)) throw new Error(t('Wait or reload the document before ticking another checkbox.'));
    const before = doc, who = thread.id, page = openPage;
    saving = true;
    try {
      const patch = { base: before.hash, todo: { index, done } };
      const next = page ? await api.patchPath(workspace.id, page, patch) : await api.patchThread(who, patch);
      bases.seen(next);
      if (thread.id === who && openPage === page) { readGeneration++; doc = next; }
      onchanged?.();
    } catch (e) {
      if (e instanceof ApiError && e.conflict) elsewhere = true;
      throw e;
    } finally { saving = false; }
  }

  // Every save goes to the document its text was READ from (`key`), with the
  // hash this screen last read or wrote that document at. Never to `openPage`
  // and `doc.hash`: the selection moves the moment another file is picked,
  // and `doc` once it has loaded, while a page's text may still be on its way
  // — which is how a page's text was written over the thread's own document.
  // A document this screen never read is never written.
  const bases = new DocBases();
  const showing = (key: string) => !!doc && docKey(doc.workspace, doc.path) === key && doc.path === (openPage || mainPath);
  async function save(markdown: string, key: string): Promise<boolean> {
    const to = bases.target(key);
    if (!to) return false;
    const mine = showing(key);
    // With a conflict standing, the base we hold is old and every write is
    // another 409 — including the blur-save that fires when the pointer leaves
    // the editor to press "recargar", which raced the reload it was answering.
    if (mine && (saving || elsewhere)) return false;
    if (mine) saving = true;
    try {
      // The base is the hash we READ, not the one on disk: they differ exactly
      // when somebody else wrote, which is the case this exists for. By path
      // for the thread's own document too: the server treats both doors alike.
      const next = await api.patchPath(to.workspace, to.path, { base: to.base, content: markdown });
      bases.seen(next);
      if (showing(key)) {
        doc = next;
        elsewhere = false;
        error = '';
      }
      return true;
    } catch (e) {
      if (showing(key)) {
        if (e instanceof ApiError && e.conflict) {
          // Not an error to apologise for. Somebody wrote first; the edit is
          // still in the editor, and reloading is a choice offered rather than
          // a save silently lost.
          elsewhere = true;
        } else {
          error = (e as Error).message;
        }
      }
      return false;
    } finally {
      if (mine) saving = false;
    }
  }
</script>

<Confirm bind:ask={doom} />

{#if error}
  <p class="card glass m-6 p-4 text-sm text-error-500">{error}</p>
{:else if !doc}
  <Loading viewport label={t('Reading document')} />
{:else}
  <ThreadView
    scrollKey={`${doc.workspace}/${doc.path}`}
    ontodo={tickTodo}
    seq={thread.seq}
    title={thread.name}
    context={[{name:workspace.name,href:boardUrl(workspace.slug)},{name:thread.bubble ? bubbleName || t('Module') : t('No module'),href:thread.bubble ? boardUrl(workspace.slug)+'?bubble='+thread.bubble : undefined}]}
    oncontext={(href)=>{if(href.includes('?bubble=')&&thread.bubble)lastOpenBubble.set(thread.bubble);const target=boardUrl(workspace.slug);if(onnavigate)onnavigate(target);else location.assign(target);}}
    lifecycle={thread.heat.lifecycle}
    reason={thread.heat.reason}
    priority={bubblePriority}
    threadState={bandName(thread.heat.lifecycle)}
    threadPriority={thread.priority ?? ''}
    onpriority={api.me?.role === 'lead'
      ? async (p) => {
          try {
            await api.setThreadPriority(thread.id, p);
            onchanged?.();
          } catch (e) {
            error = (e as Error).message;
          }
        }
      : undefined}
    due={thread.due_date?.slice(0, 10) ?? ''}
    ondue={async (day) => {
      try {
        // A day, or nothing. The BUBBLE's date is not touched: that one is the
        // body of work's commitment and this is how it is split up.
        await api.update('threads', thread.id, {
          due_date: day ? `${day} 00:00:00.000Z` : '',
        });
        onchanged?.();
      } catch (e) {
        error = (e as Error).message;
      }
    }}
    markdown={doc.content}
    html={doc.html}
    {elsewhere}
    {onback}
    {onsearch}
    onsave={save}
    onattach={(file) => api.uploadAsset(workspace.id, file)}
    ondiff={(since) => api.diff(workspace.id, openPage || mainPath, since)}
    pages={pages.map((p) => ({ ...p, churn: churn[p.path] }))}
    mainChurn={churn[mainPath]}
    {openPage}
    onopenpage={pickPage}
    onnewpage={newPage}
    ondeletepage={askRemovePage}
    onrenamepage={askRenamePage}
    onreload={load}
    onfinish={thread.heat.lifecycle === 'closed' ? undefined : () => setState(completedState)}
    onreopen={thread.heat.lifecycle === 'closed' ? () => setState(openState) : undefined}
    oncommit={commitTo ? () => setState(commitTo, false) : undefined}
    onreview={reviewTo ? () => setState(reviewTo, false) : undefined}
    onchanges={changesTo ? () => setState(changesTo, false) : undefined}
    onmove={() => (moving = true)}
    ondelete={() => (doomed = true)}
    {talk}
    ontalk={() => (talking = true)} />

  <!-- Commenting is PULSE, not heat: it keeps the thread out of the grave and
       does not wake it. So saying something re-fetches the board — the pulse
       changed — and the document is not touched. -->
  <Comments
    bind:open={talking}
    thread={thread.id}
    workspace={workspace.id}
    crumbs={where}
    title="#{thread.seq} · {thread.name}"
    onposted={() => { void talkR.reload(); onchanged?.(); }} />

  {#if renamingPage}
    <Dialog open onOpenChange={() => (renamingPage = '')}>
      <Portal>
        <Dialog.Backdrop class="scrim" style="z-index: var(--z-drawer-scrim)" />
        <Dialog.Positioner
          class="fixed inset-0 flex items-center justify-center p-4"
          style="z-index: var(--z-drawer)">
          <Dialog.Content class="card bg-surface-100-900 w-full max-w-sm space-y-4 p-5 shadow-xl">
            <div>
              <Crumbs parts={[...where, thread.name]} />
              <Dialog.Title class="text-lg font-bold">{t('Rename "{name}"', { name: renamingPage.split('/').pop() ?? '' })}</Dialog.Title>
            </div>
            <Dialog.Description class="muted text-sm">{t('It stays in the thread\'s folder; only its name changes.')}</Dialog.Description>
            <form onsubmit={(e) => { e.preventDefault(); renamePage(); }}>
              <input
                class="input"
                autocomplete="off" data-1p-ignore data-lpignore="true" data-bwignore data-form-type="other"
                bind:value={pageName}
                {@attach (el: HTMLInputElement) => { el.focus(); el.select(); }} />
              <div class="mt-4 flex justify-end gap-2">
                <button type="button" class="btn btn-sm preset-tonal-surface" onclick={() => (renamingPage = '')}>{t('Cancel')}</button>
                <button class="btn btn-sm preset-filled-primary-500" disabled={!pageName.trim()}>{t('Rename')}</button>
              </div>
            </form>
          </Dialog.Content>
        </Dialog.Positioner>
      </Portal>
    </Dialog>
  {/if}

  {#if moving}
    <Dialog open onOpenChange={() => (moving = false)}>
      <Portal>
        <Dialog.Backdrop class="scrim" style="z-index: var(--z-drawer-scrim)" />
        <Dialog.Positioner
          class="fixed inset-0 flex items-center justify-center p-4"
          style="z-index: var(--z-drawer)">
          <Dialog.Content class="card bg-surface-100-900 w-full max-w-sm space-y-4 p-5 shadow-xl">
            <div>
              <Crumbs parts={[workspace.name, bubbleName, thread.name]} />
              <Dialog.Title class="text-lg font-bold">{t('To which bubble?')}</Dialog.Title>
            </div>
            <Dialog.Description class="muted text-sm">
              {t('A bubble is the unit of attention: moving a thread changes what floats and what sinks.')}
            </Dialog.Description>
            <ul class="pick">
              <li>
                <button class="one" class:on={!thread.bubble} onclick={() => moveTo('')}>
                  {t('No bubble')}
                </button>
              </li>
              {#each bubbles as b (b.id)}
                <li>
                  <button class="one" class:on={thread.bubble === b.id} onclick={() => moveTo(b.id)}>
                    {b.name}
                  </button>
                </li>
              {/each}
            </ul>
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
              <Crumbs parts={where} />
              <Dialog.Title class="text-lg font-bold">{t('Delete "{name}"?', { name: thread.name })}</Dialog.Title>
            </div>
            <Dialog.Description class="muted text-sm">
              {t('The thread and its document leave the repository. What was written stays in the git history, which is where it is recovered from if it was needed.')}
            </Dialog.Description>
            <div class="flex justify-end gap-2">
              <button class="btn btn-sm preset-tonal-surface" onclick={() => (doomed = false)}>
                {t('Cancel')}
              </button>
              <button class="btn btn-sm preset-filled-error-500" onclick={reallyDelete}>{t('Delete')}</button>
            </div>
          </Dialog.Content>
        </Dialog.Positioner>
      </Portal>
    </Dialog>
  {/if}
{/if}

<style>
  .pick { display: flex; flex-direction: column; gap: 0.25rem; margin: 0; padding: 0; list-style: none; }
  .one {
    width: 100%;
    padding: 0.45rem 0.6rem;
    border: 1px solid var(--line);
    border-radius: 9px;
    background: transparent;
    color: var(--muted);
    text-align: left;
    font-size: 0.9rem;
  }
  .one:hover { background: var(--hover); color: var(--text); }
  .one.on { border-color: var(--accent, var(--line)); color: var(--text); font-weight: 600; }
</style>
