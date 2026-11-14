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
  import { live } from '../lib/live.svelte';
  import { Dialog, Portal } from '@skeletonlabs/skeleton-svelte';
  import Crumbs from './Crumbs.svelte';
  import { lastOpenBubble } from '../lib/filters.svelte';
  import { boardUrl } from '../lib/routes';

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
  let states = $state<State[]>([]);
  let bubbles = $state<{ id: string; name: string }[]>([]);

  // La prioridad que se enseña arriba es la de su BURBUJA. Un thread ya no tiene
  // la suya: la decide quien orquesta, y repetirla por pieza diría que cada una
  // vale distinto dentro del mismo cuerpo de trabajo. Vacía si el thread no está
  // en ninguna burbuja, que es una respuesta y no un hueco.
  let prios = $state<Record<string, string>>({});
  const bubblePriority = $derived(thread.bubble ? (prios[thread.bubble] ?? '') : '');

  // Dónde está este hilo, para la cabecera de cada modal que se abre desde
  // aquí. `bubbles` llega después que el thread: hasta entonces el nivel del
  // módulo simplemente no está, y `Crumbs` no pinta lo que no existe.
  const bubbleName = $derived(
    thread.bubble ? (bubbles.find((b) => b.id === thread.bubble)?.name ?? '') : '',
  );
  const where = $derived([workspace.name, bubbleName]);
  $effect(() => {
    workspace.id;
    api.states(workspace.id).then((x) => (states = x)).catch(() => {});
    api.bubbles(workspace.id).then((x) => (bubbles = x)).catch(() => {});
    api
      .priorities(workspace.id)
      .then((rows) => (prios = Object.fromEntries(rows.map((r) => [r.id, r.priority]))))
      .catch(() => {});
  });

  // Los comentarios. El conteo se lee al abrir el thread para poder ponerlo en
  // el verbo: obligar a abrir el cajón para saber si hay algo que leer es
  // exactamente lo que un contador evita.
  let talking = $state(false);
  let talk = $state(0);
  async function countTalk() {
    try {
      talk = (await api.comments(thread.id)).length;
    } catch {
      talk = 0;
    }
  }
  $effect(() => {
    thread.id;
    countTalk();
    // El contador se mueve aunque el cajón esté cerrado: saber que hay algo
    // nuevo que leer es la mitad del valor de un contador.
    return live.watch('comments', (data) => {
      const rec = (data as { record?: { thread?: string } } | null)?.record;
      if (rec?.thread && rec.thread !== thread.id) return;
      countTalk();
    });
  });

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
      error = 'Este proyecto no tiene un estado para eso. Defínelo en su flujo de trabajo.';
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
  // Cuánto se escribió en cada archivo dentro del ciclo. Una sola llamada para
  // todo el repositorio: los números son para una columna, y una columna que
  // cuesta una petición por fila deja de dibujarse.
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

  // Renombrar un archivo del hilo: dentro de su carpeta, sólo cambia el nombre.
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
      title: `¿Borrar «${pages.find((p) => p.path === at)?.name ?? at}»?`,
      body: 'Sale del hilo y del repositorio. Lo escrito sigue en la historia de git, que es de donde se recupera si hacía falta.',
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
    if (!doc || saving || elsewhere || doc.thread !== thread.id || doc.workspace !== workspace.id || doc.path !== (openPage || mainPath)) throw new Error('Espera o recarga el documento antes de marcar otro checkbox.');
    const before = doc, who = thread.id, page = openPage;
    saving = true;
    try {
      const patch = { base: before.hash, todo: { index, done } };
      const next = page ? await api.patchPath(workspace.id, page, patch) : await api.patchThread(who, patch);
      if (thread.id === who && openPage === page) { readGeneration++; doc = next; }
      onchanged?.();
    } catch (e) {
      if (e instanceof ApiError && e.conflict) elsewhere = true;
      throw e;
    } finally { saving = false; }
  }

  async function save(markdown: string): Promise<boolean> {
    if (!doc || saving) return false;
    // With a conflict standing, the base we hold is old and every write is
    // another 409 — including the blur-save that fires when the pointer leaves
    // the editor to press "recargar", which raced the reload it was answering.
    if (elsewhere) return false;
    saving = true;
    try {
      // The base is the hash we READ, not the one we hold: they differ exactly
      // when somebody else wrote, which is the case this exists for.
      doc = openPage
        ? await api.patchPath(workspace.id, openPage, { base: doc.hash, content: markdown })
        : await api.patchThread(thread.id, { base: doc.hash, content: markdown });
      elsewhere = false;
      error = '';
      return true;
    } catch (e) {
      if (e instanceof ApiError && e.conflict) {
        // Not an error to apologise for. Somebody wrote first; the edit is
        // still in the editor, and reloading is a choice offered rather than a
        // save silently lost.
        elsewhere = true;
      } else {
        error = (e as Error).message;
      }
      return false;
    } finally {
      saving = false;
    }
  }
</script>

<Confirm bind:ask={doom} />

{#if error}
  <p class="card glass m-6 p-4 text-sm text-error-500">{error}</p>
{:else if !doc}
  <Loading viewport label="Leyendo documento" />
{:else}
  <ThreadView
    scrollKey={`${doc.workspace}/${doc.path}`}
    ontodo={tickTodo}
    seq={thread.seq}
    title={thread.name}
    context={[{name:workspace.name,href:boardUrl(workspace.slug)},{name:thread.bubble ? bubbleName || 'Módulo' : 'Sin módulo',href:thread.bubble ? boardUrl(workspace.slug)+'?bubble='+thread.bubble : undefined}]}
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
        // Un día, o nada. La fecha de la BURBUJA no se toca: aquélla es el
        // compromiso del cuerpo de trabajo y ésta es cómo se reparte.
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

  <!-- Comentar es PULSO, no calor: mantiene al thread fuera de la tumba y no lo
       despierta. Por eso al decir algo se vuelve a pedir el board —el pulso
       cambió— y el documento no se toca. -->
  <Comments
    bind:open={talking}
    thread={thread.id}
    workspace={workspace.id}
    crumbs={where}
    title="#{thread.seq} · {thread.name}"
    onposted={() => { countTalk(); onchanged?.(); }} />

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
              <Dialog.Title class="text-lg font-bold">Renombrar «{renamingPage.split('/').pop()}»</Dialog.Title>
            </div>
            <Dialog.Description class="muted text-sm">Se queda en la carpeta del hilo; sólo cambia su nombre.</Dialog.Description>
            <form onsubmit={(e) => { e.preventDefault(); renamePage(); }}>
              <input
                class="input"
                autocomplete="off" data-1p-ignore data-lpignore="true" data-bwignore data-form-type="other"
                bind:value={pageName}
                {@attach (el: HTMLInputElement) => { el.focus(); el.select(); }} />
              <div class="mt-4 flex justify-end gap-2">
                <button type="button" class="btn btn-sm preset-tonal-surface" onclick={() => (renamingPage = '')}>Cancelar</button>
                <button class="btn btn-sm preset-filled-primary-500" disabled={!pageName.trim()}>Renombrar</button>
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
              <Dialog.Title class="text-lg font-bold">¿A qué burbuja?</Dialog.Title>
            </div>
            <Dialog.Description class="muted text-sm">
              Una burbuja es la unidad de atención: mover un hilo cambia lo que
              flota y lo que se hunde.
            </Dialog.Description>
            <ul class="pick">
              <li>
                <button class="one" class:on={!thread.bubble} onclick={() => moveTo('')}>
                  Sin burbuja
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
              <Dialog.Title class="text-lg font-bold">¿Borrar «{thread.name}»?</Dialog.Title>
            </div>
            <Dialog.Description class="muted text-sm">
              Se va el hilo y su documento del repositorio. Lo escrito sigue en
              la historia de git, que es de donde se recupera si hizo falta.
            </Dialog.Description>
            <div class="flex justify-end gap-2">
              <button class="btn btn-sm preset-tonal-surface" onclick={() => (doomed = false)}>
                Cancelar
              </button>
              <button class="btn btn-sm preset-filled-error-500" onclick={reallyDelete}>Borrar</button>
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
