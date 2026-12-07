<script lang="ts">
  // The repositories of a project, managed in one focused place: the cube in
  // the corner opens it. Two views. The list: each repository, whether GitHub
  // reports to it, and its verbs. Adding: from GitHub with the project's
  // token (or the token itself, first), or by its URL. With nothing linked yet
  // it opens on adding, the only thing there is to do.
  import { Dialog, Portal, Tooltip } from '@skeletonlabs/skeleton-svelte';
  import type { Component } from 'svelte';
  import { untrack } from 'svelte';
  import PlugZapIcon from '@lucide/svelte/icons/plug-zap';
  import UnlinkIcon from '@lucide/svelte/icons/unlink';
  import { api, type GitHubConn, type Repo } from '../lib/api';
  import { filterGitHubRepos, githubName, type GitHubRepo } from '../lib/githubRepos';
  import Loading from './Loading.svelte';
  import { t } from '../lib/i18n';

  let {
    workspace,
    canWrite = false,
    repos = $bindable(),
    reload,
    onclose,
  }: {
    workspace: { id: string; name: string };
    /** the workspace's lead (or the global one) is who links and removes */
    canWrite?: boolean;
    repos: Repo[];
    /** Read the list again: the server finishes a connection a moment later. */
    reload: () => void;
    onclose: () => void;
  } = $props();

  // Nothing linked: straight to adding. Decided once, on opening.
  let view = $state<'list' | 'add'>(untrack(() => (!repos.length && canWrite ? 'add' : 'list')));
  let error = $state('');
  /** A destructive step, asked IN this modal, which turns into the question:
   *  a second modal over the first is one too many. */
  type Ask = {
    title: string; body: string; verb: string;
    /** A second thing to destroy as well, off unless ticked: the wiki folder. */
    also?: string; alsoHint?: string;
    go: (also: boolean) => Promise<void>;
  };
  let doom = $state<Ask | null>(null);
  let alsoOn = $state(false);
  let doing = $state(false);
  async function confirmDoom() {
    if (!doom || doing) return;
    doing = true;
    error = '';
    try {
      await doom.go(alsoOn);
      doom = null;
      alsoOn = false;
    } catch (e) {
      error = (e as Error).message || t('could not unlink');
    } finally {
      doing = false;
    }
  }
  let busy = $state(false);
  /** The webhook just connected by hand: its URL and secret, shown once. */
  let hook = $state<{ repo: string; url: string; secret: string } | null>(null);

  // The project's GitHub token (a lead's): pasted once, never shown again.
  let gh = $state<GitHubConn>({ connected: false });
  let ghLoaded = $state(false);
  let tokenDraft = $state('');
  let ghRepos = $state<GitHubRepo[] | null>(null);
  let ghQuery = $state('');
  let draft = $state('');
  /** What was just linked, on the adding view, which stays open for more. */
  let linked = $state('');
  const shown = $derived(ghRepos ? filterGitHubRepos(ghRepos, ghQuery) : []);

  $effect(() => {
    const id = workspace.id;
    if (!canWrite) return;
    api
      .githubConn(id)
      .then((c) => {
        if (id === workspace.id) gh = c;
      })
      .catch(() => {})
      .finally(() => (ghLoaded = true));
  });

  // On the adding view with a token, what GitHub sees is listed.
  $effect(() => {
    if (view !== 'add' || !gh.connected || ghRepos) return;
    const id = workspace.id;
    api
      .githubRepos(id)
      .then((rows) => {
        if (id === workspace.id) ghRepos = rows;
      })
      .catch((e) => (error = (e as Error).message || t('could not connect')));
  });

  function goAdd() {
    error = '';
    linked = '';
    ghQuery = '';
    draft = '';
    view = 'add';
  }
  function goList() {
    error = '';
    view = 'list';
  }

  /** What a repository is called out loud: `owner/repo`. */
  function label(r: Repo) {
    if (r.name) return r.name;
    try {
      const path = new URL(r.url).pathname.replace(/^\/+|\/+$|\.git$/g, '');
      return path || r.url;
    } catch {
      return r.url;
    }
  }

  /** A line only when something needs saying: all is well says nothing. */
  function status(r: Repo) {
    if (!r.hooked) return t('Not connected: GitHub does not report here');
    if (r.wiki_error) return t('docs/ did not sync: {error}', { error: r.wiki_error });
    if (r.wiki_pending) return t('docs/ is syncing');
    return '';
  }

  /** What each square verb does, said in its tooltip. */
  function connectWhy(r: Repo) {
    return gh.connected && githubName(r.url)
      ? t('GitHub then reports commits and PRs that say BW-n here, and its docs/ comes into the wiki.')
      : t('Gives you a webhook URL and secret to add on GitHub, so it reports BW-n here.');
  }
  function unlinkWhy(r: Repo) {
    if (r.gh_hook) return t('Takes it off this project and deletes its webhook on GitHub. docs/ stops syncing; its pages stay.');
    if (r.hooked) return t('Takes it off this project; GitHub can no longer report here.');
    return t('Takes it off this project. The repository is not touched.');
  }

  /** After the server's first sync: read how it went a moment later. */
  function later() {
    const id = workspace.id;
    setTimeout(() => id === workspace.id && reload(), 4000);
  }

  async function saveToken(e: SubmitEvent) {
    e.preventDefault();
    const token = tokenDraft.trim();
    if (!token) return;
    error = '';
    busy = true;
    try {
      gh = await api.setGithubToken(workspace.id, { token });
      tokenDraft = '';
      ghRepos = null;
    } catch (err) {
      error = (err as Error).message || t('could not connect');
    } finally {
      busy = false;
    }
  }
  function clearToken() {
    doom = {
      title: t('Forget the GitHub token?'),
      body: t('Repositories stay linked and their webhooks keep reporting, but docs/ stops syncing until a token is set again.'),
      verb: t('Forget'),
      go: async () => {
        gh = await api.setGithubToken(workspace.id, { clear: true });
        ghRepos = null;
      },
    };
  }

  async function pick(r: GitHubRepo) {
    if (busy || r.linked) return;
    error = '';
    busy = true;
    try {
      await api.linkGithubRepo(workspace.id, r.full_name);
      // Stay: the next one is a click away.
      ghRepos = ghRepos?.map((x) => (x.full_name === r.full_name ? { ...x, linked: true } : x)) ?? null;
      linked = r.full_name;
      reload();
      later();
    } catch (e) {
      error = (e as Error).message || t('could not link');
    } finally {
      busy = false;
    }
  }

  async function add(e: SubmitEvent) {
    e.preventDefault();
    const url = draft.trim();
    if (!url) return;
    error = '';
    busy = true;
    try {
      // `github.com/a/b` is how people copy it: completed, not refused.
      const full = /^https?:\/\//.test(url) ? url : `https://${url}`;
      const row = await api.addRepo(workspace.id, full);
      repos = [...repos, row];
      draft = '';
      linked = label(row);
    } catch (err) {
      error = (err as Error).message || t('could not link');
    } finally {
      busy = false;
    }
  }

  // Connecting: GitHub then reports commits, pull requests, reviews and
  // deployments that name a thread as BW-n.
  async function connect(r: Repo) {
    error = '';
    busy = true;
    try {
      // With the project's token, GitHub is told directly: no URL to paste.
      if (gh.connected && githubName(r.url)) {
        const row = await api.connectRepoGithub(r.id);
        repos = repos.map((x) => (x.id === r.id ? { ...x, ...row } : x));
        later();
        return;
      }
      const out = await api.connectRepoHook(r.id);
      hook = { repo: r.id, url: location.origin + out.path, secret: out.secret };
      repos = repos.map((x) => (x.id === r.id ? { ...x, hooked: true } : x));
    } catch (e) {
      error = (e as Error).message || t('could not connect');
    } finally {
      busy = false;
    }
  }
  function drop(r: Repo) {
    alsoOn = false;
    doom = {
      title: t('Unlink «{repo}»?', { repo: label(r) }),
      body: r.gh_hook
        ? t('It stops appearing in this box, and Bubble Work deletes its webhook on GitHub and stops syncing docs/. The repository itself is not touched.')
        : t('It stops appearing in this box. The repository is not touched.'),
      // Its wiki folder is the one thing left behind: offered, never assumed.
      also: r.wiki_dir ? t('Also delete docs/{dir}/ from the wiki', { dir: r.wiki_dir }) : undefined,
      alsoHint: r.wiki_dir ? t('Unticked, its pages stay as ordinary pages you can edit.') : undefined,
      verb: t('Unlink'),
      go: async (purge) => {
        await api.removeRepo(r.id, purge);
        repos = repos.filter((x) => x.id !== r.id);
        if (!repos.length) view = 'add';
      },
    };
  }
</script>

<!-- A square verb: the icon, and in its tooltip what it is called and does. -->
{#snippet square(kind: string, name: string, why: string, Glyph: Component<{ class?: string }>, run: () => void)}
  <Tooltip positioning={{ placement: 'top' }} openDelay={120} closeDelay={60}>
    <Tooltip.Trigger>
      {#snippet element(attributes: Record<string, unknown>)}
        <button type="button" class="sq {kind}" {...attributes} disabled={busy} onclick={run} aria-label={`${name}: ${why}`}>
          <Glyph class="size-5" />
        </button>
      {/snippet}
    </Tooltip.Trigger>
    <Portal>
      <Tooltip.Positioner><Tooltip.Content><span class="repo-tip"><b>{name}</b><span>{why}</span></span></Tooltip.Content></Tooltip.Positioner>
    </Portal>
  </Tooltip>
{/snippet}

<Dialog open onOpenChange={(e: { open: boolean }) => {
  if (e.open) return;
  // Escape on the question steps back to the list rather than closing all.
  if (doom) { if (!doing) doom = null; } else onclose();
}}>
  <Portal>
    <Dialog.Backdrop class="scrim" style="z-index: var(--z-drawer-scrim)" />
    <Dialog.Positioner class="fixed inset-0 flex items-center justify-center p-4" style="z-index: var(--z-drawer)">
      <Dialog.Content class="card bg-surface-100-900 repos-dialog shadow-xl">
        <header class="head">
          <div class="titles">
            <Dialog.Title class="repos-title">
              {doom ? doom.title : view === 'add' ? t('Link a repository') : t('Repositories of {workspace}', { workspace: workspace.name })}
            </Dialog.Title>
            {#if !doom}
              <Dialog.Description class="dialog-sub">
                {view === 'add'
                  ? t('Where the code of {workspace} lives. A commit or PR that says BW-12 leaves evidence on thread 12.', { workspace: workspace.name })
                  : t('Where its code lives, and what GitHub reports here.')}
              </Dialog.Description>
            {/if}
          </div>
          <button type="button" class="x" aria-label={t('Close')} onclick={onclose}>✕</button>
        </header>

        <div class="body">
          {#if doom}
            <p class="ask">{doom.body}</p>
            {#if doom.also}
              <label class="also">
                <input type="checkbox" class="checkbox" bind:checked={alsoOn} disabled={doing} />
                <span><b>{doom.also}</b>{#if doom.alsoHint}<small>{doom.alsoHint}</small>{/if}</span>
              </label>
            {/if}
          {:else if view === 'list'}
            {#if !repos.length}
              <p class="faint empty">{t('No repository linked yet.')}</p>
            {:else}
              <ul class="list">
                {#each repos as r (r.id)}
                  {@const said = status(r)}
                  <li class="repo">
                    <img class="logo" src="/marks/github.png" alt="" draggable="false" />
                    <div class="who">
                      <a href={r.url} target="_blank" rel="noopener noreferrer">{label(r)}</a>
                      {#if said || (r.gh_hook && r.wiki_dir)}
                        <span class="state" class:failed={!!r.wiki_error}>
                          {#if r.gh_hook && r.wiki_dir}<code>docs/{r.wiki_dir}</code>{/if}
                          {said}
                        </span>
                      {/if}
                    </div>
                    {#if canWrite}
                      <div class="acts">
                        <!-- One way out: unlinking also takes its webhook off GitHub. -->
                        {#if !r.hooked}
                          {@render square('go', t('Connect GitHub'), connectWhy(r), PlugZapIcon, () => connect(r))}
                        {/if}
                        {@render square('bad', t('Unlink'), unlinkWhy(r), UnlinkIcon, () => drop(r))}
                      </div>
                    {/if}
                  </li>
                {/each}
              </ul>
            {/if}

            {#if hook}
              <div class="panel">
                <p>{t('On GitHub:')} <b>Settings → Webhooks → Add webhook</b>. Content type <code>application/json</code>{t('; events: pushes, pull requests, pull request reviews and deployment statuses. The secret is not shown again.')}</p>
                <label>Payload URL <input readonly value={hook.url} onfocus={(e) => e.currentTarget.select()} /></label>
                <label>Secret <input readonly value={hook.secret} onfocus={(e) => e.currentTarget.select()} /></label>
                <div class="end"><button type="button" class="btn btn-sm preset-tonal-surface" onclick={() => (hook = null)}>{t('Done')}</button></div>
              </div>
            {/if}
          {:else}
            <!-- From GitHub: with the project's token, or the token first. -->
            <section class="way">
              <h3><img class="gh" src="/marks/github.png" alt="" /> {t('From GitHub')}</h3>
              {#if !ghLoaded}
                <Loading compact label={t('Asking GitHub…')} />
              {:else if gh.connected}
                <p class="faint">
                  {t('As {login} ({hint}).', { login: gh.login ?? '', hint: gh.key_hint ?? '' })}
                  <button type="button" class="link" onclick={clearToken}>{t('Forget the token')}</button>
                </p>
                <!-- svelte-ignore a11y_autofocus -->
                <input class="input" autofocus bind:value={ghQuery} placeholder={t('Filter repositories')} autocomplete="off" />
                <div class="picker">
                  {#if !ghRepos}
                    <p class="faint">{t('Asking GitHub…')}</p>
                  {:else if !shown.length}
                    <p class="faint">{t('No repository matches.')}</p>
                  {:else}
                    <ul>
                      {#each shown as r (r.full_name)}
                        <li>
                          <button type="button" disabled={busy || r.linked} onclick={() => pick(r)}
                            title={r.linked ? t('already linked') : r.admin ? r.description ?? '' : t('this token may not add webhooks to it')}>
                            <span class="name">{r.full_name}</span>
                            {#if r.private}<span class="faint">{t('private')}</span>{/if}
                            {#if r.linked}<span class="faint">{t('linked')}</span>{/if}
                          </button>
                        </li>
                      {/each}
                    </ul>
                  {/if}
                </div>
                <p class="faint">{t('Picking one links it, adds its webhook on GitHub and brings its docs/ into this wiki, read-only.')}</p>
              {:else}
                <form class="token" onsubmit={saveToken}>
                  <p class="faint">{t('Paste a GitHub token for this project. It needs to read the repositories’ contents and manage their webhooks. It is never shown again.')}</p>
                  <p class="faint">{t('A fine-grained token: Contents read-only and Webhooks read and write, on the repositories you will link.')}</p>
                  <div class="inline">
                    <input class="input" type="password" autocomplete="off" data-1p-ignore data-lpignore="true"
                      bind:value={tokenDraft} placeholder="github_pat_…" />
                    <button class="btn btn-sm preset-filled-primary-500" disabled={busy || !tokenDraft.trim()}>{t('Save')}</button>
                  </div>
                </form>
              {/if}
            </section>

            <!-- By its URL: no token needed; GitHub can be connected by hand later. -->
            <section class="way">
              <h3>{t('By its URL')}</h3>
              <form class="inline" onsubmit={add}>
                <input class="input" bind:value={draft} placeholder="github.com/owner/repo" autocomplete="off" />
                <button class="btn btn-sm preset-tonal-surface" disabled={busy || !draft.trim()}>{t('Link')}</button>
              </form>
            </section>
          {/if}

          {#if linked && view === 'add'}<p class="ok" role="status">{t('Linked {repo}. Pick another, or go back to the list.', { repo: linked })}</p>{/if}
          {#if error}<p class="err" role="alert">{error}</p>{/if}
        </div>

        <footer class="foot">
          {#if doom}
            <span class="grow"></span>
            <button type="button" class="btn btn-sm preset-tonal-surface" disabled={doing} onclick={() => (doom = null)}>{t('Cancel')}</button>
            <button type="button" class="btn btn-sm preset-filled-error-500" disabled={doing} onclick={confirmDoom}>
              {#if doing}<Loading compact label={doom.verb} />{:else}{doom.verb}{/if}
            </button>
          {:else}
          {#if view === 'add' && repos.length}
            <button type="button" class="btn btn-sm preset-tonal-surface" onclick={goList}>{linked ? t('See the list') : t('Back')}</button>
          {/if}
          <span class="grow"></span>
          <button type="button" class="btn btn-sm preset-tonal-surface" onclick={onclose}>{t('Close')}</button>
          {#if view === 'list' && canWrite}
            <button type="button" class="btn btn-sm preset-filled-primary-500" onclick={goAdd}>+ {t('Link a repository')}</button>
          {/if}
          {/if}
        </footer>
      </Dialog.Content>
    </Dialog.Positioner>
  </Portal>
</Dialog>

<style>
  :global(.repos-dialog) {
    display: flex; flex-direction: column; gap: 0.9rem; padding: 1.1rem 1.25rem; overflow: hidden;
    width: min(38rem, calc(100vw - 2rem)); max-height: min(40rem, calc(100dvh - 2rem));
  }
  :global(.repos-dialog > :is(header, footer)) { flex-shrink: 0; }
  :global(.repos-title) { margin: 0; font-family: var(--font-display); font-size: 1.4rem; font-weight: 400; }
  :global(.repos-dialog .dialog-sub) { margin: 0; font-size: 0.85rem; color: var(--muted); }
  .head { display: flex; align-items: flex-start; gap: 0.7rem; }
  .titles { flex: 1; display: grid; gap: 0.15rem; }
  .x { padding: 0.2rem 0.5rem; border: 0; border-radius: 8px; background: var(--hover); color: var(--text); }

  /* Room for the scrollbar's thumb, so it never sits on the rows. */
  .body {
    flex: 1 1 auto; min-height: 0; overflow-y: auto; display: grid; align-content: start; gap: 1rem;
    scrollbar-gutter: stable; padding-right: 0.5rem; margin-right: -0.5rem;
  }
  .faint { margin: 0; font-size: 0.82rem; color: var(--muted); }
  .empty { padding: 1rem 0; text-align: center; }
  .err { margin: 0; font-size: 0.85rem; color: var(--p1, tomato); overflow-wrap: anywhere; }
  code { font-family: ui-monospace, monospace; font-size: 0.75rem; }

  .list { display: grid; gap: 0.5rem; margin: 0; padding: 0; list-style: none; }
  .repo {
    display: grid; grid-template-columns: 3.25rem minmax(0, 1fr) auto; align-items: center; gap: 0.85rem;
    padding: 0.7rem 0.8rem; border: 1px solid var(--line); border-radius: 14px; background: var(--surface-solid);
  }
  /* The asset as it is: its own shape on no background, and big. */
  .logo {
    width: 3.25rem; height: 3.25rem; object-fit: contain; background: none; border-radius: 0;
    user-select: none; -webkit-user-drag: none; pointer-events: none;
    filter: drop-shadow(0 6px 10px rgb(0 0 0 / 0.25));
  }
  .gh { width: 1.3rem; height: 1.3rem; object-fit: contain; }
  .who { display: grid; gap: 0.15rem; min-width: 0; }
  .who a { color: var(--text); font-weight: 600; text-decoration: none; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .who a:hover { text-decoration: underline; }
  .state { display: flex; flex-wrap: wrap; align-items: center; gap: 0.4rem; font-size: 0.78rem; color: var(--muted); overflow-wrap: anywhere; }
  .state.failed { color: var(--p1, tomato); }
  .state code { padding: 0.05rem 0.4rem; border: 1px solid var(--line); border-radius: 999px; color: var(--muted); }
  .acts { display: flex; gap: 0.45rem; }
  /* Square verbs: an icon, its name in the tooltip. */
  .sq {
    display: grid; place-items: center; width: 2.6rem; height: 2.6rem; padding: 0;
    border: 1px solid var(--line); border-radius: 12px; background: var(--hover); color: var(--text); cursor: pointer;
    transition: background 0.15s ease, color 0.15s ease, border-color 0.15s ease;
  }
  .sq:hover:not(:disabled) { border-color: color-mix(in oklab, var(--text) 25%, var(--line)); }
  .sq.go { color: var(--accent); }
  .sq.go:hover:not(:disabled) { background: color-mix(in oklab, var(--accent) 16%, transparent); border-color: color-mix(in oklab, var(--accent) 45%, var(--line)); }
  /* The danger, themed: always tinted, stronger under the cursor. */
  .sq.bad {
    color: var(--color-error-500, tomato);
    background: color-mix(in oklab, var(--color-error-500, tomato) 14%, transparent);
    border-color: color-mix(in oklab, var(--color-error-500, tomato) 35%, var(--line));
  }
  .sq.bad:hover:not(:disabled) {
    background: color-mix(in oklab, var(--color-error-500, tomato) 24%, transparent);
    border-color: color-mix(in oklab, var(--color-error-500, tomato) 60%, var(--line));
  }
  /* Tooltips are one line app-wide (nowrap); this one explains, so it wraps. */
  :global(.repo-tip) { display: grid; gap: 0.15rem; width: max-content; max-width: 17rem; white-space: normal; }
  :global(.repo-tip span) { font-weight: 500; opacity: 0.85; }
  .also {
    display: grid; grid-template-columns: auto minmax(0, 1fr); gap: 0.6rem; align-items: start;
    padding: 0.7rem 0.8rem; border: 1px solid var(--line); border-radius: 12px; cursor: pointer;
  }
  .also:has(input:checked) { border-color: color-mix(in oklab, var(--color-error-500, tomato) 55%, var(--line)); }
  .also input { margin-top: 0.15rem; }
  .also span { display: grid; gap: 0.15rem; font-size: 0.88rem; }
  .also small { font-size: 0.78rem; color: var(--muted); }
  .ask { margin: 0; font-size: 0.92rem; line-height: 1.5; color: var(--text); }
  .sq:disabled { opacity: 0.45; cursor: default; }
  .sq:focus-visible { outline: 2px solid var(--accent); outline-offset: 2px; }
  .ok { margin: 0; font-size: 0.85rem; color: var(--color-success-500, #2a2); }

  .panel { display: grid; gap: 0.45rem; padding: 0.7rem 0.8rem; border: 1px solid var(--line); border-radius: 12px; font-size: 0.82rem; }
  .panel p { margin: 0; }
  .panel label { display: grid; gap: 0.15rem; }
  .panel input { font-family: ui-monospace, monospace; font-size: 0.75rem; padding: 0.25rem 0.45rem; border: 1px solid var(--line); border-radius: 6px; background: var(--bg); }
  .end { display: flex; justify-content: flex-end; }

  .way { display: grid; gap: 0.5rem; }
  .way + .way { padding-top: 1rem; border-top: 1px solid var(--line); }
  .way h3 { display: flex; align-items: center; gap: 0.4rem; margin: 0; font-size: 0.85rem; font-weight: 700; }
  .inline { display: flex; gap: 0.5rem; }
  .inline .input { flex: 1; min-width: 0; }
  .token { display: grid; gap: 0.5rem; }
  .link { border: 0; background: none; padding: 0; color: var(--muted); font-size: 0.82rem; text-decoration: underline; cursor: pointer; }

  .picker {
    max-height: 14rem; overflow-y: auto; border: 1px solid var(--line); border-radius: 10px;
    padding: 0.25rem 0.6rem 0.25rem 0.25rem; scrollbar-gutter: stable;
  }
  .picker p { padding: 0.4rem; }
  .picker ul { margin: 0; padding: 0; list-style: none; }
  .picker li button {
    display: flex; gap: 0.5rem; align-items: baseline; width: 100%;
    padding: 0.35rem 0.5rem; border: 0; border-radius: 6px; background: none; color: var(--text); text-align: left;
  }
  .picker li button:hover:not(:disabled) { background: var(--hover); }
  .picker li button:disabled { opacity: 0.55; cursor: default; }
  .picker .name { font-family: ui-monospace, monospace; font-size: 0.8rem; }

  .foot { display: flex; align-items: center; gap: 0.5rem; }
  .grow { flex: 1; }

  @media (max-width: 30rem) {
    .repo { grid-template-columns: 3.25rem minmax(0, 1fr); }
    .acts { grid-column: 1 / -1; justify-content: flex-end; }
  }
</style>
