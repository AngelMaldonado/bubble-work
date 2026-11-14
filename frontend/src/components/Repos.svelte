<script lang="ts">
  // The code box, in the bottom-left corner.
  //
  // A workspace has a markdown tree —the one this server writes— and, apart
  // from it, the place where the code lives. The latter was nowhere: it was
  // asked in the chat every time somebody new joined.
  //
  // Opposite the HUD on purpose. The buttons on the right are VERBS —search,
  // invite, connect an agent— and this is not a verb: it is a place. A place
  // you go to gets its own corner, and this was the one left free.
  //
  // Closed it is a box; hovering opens it and fans out one mark per
  // repository. The same clay → colour as the inventory pieces, because it is
  // the same gesture: at rest it does not compete with the screen, and under
  // the cursor it says it is alive.
  import { api, type Repo } from '../lib/api';
  import { rowSquare } from '../lib/rowSquare';
  import Confirm, { type Doom } from './Confirm.svelte';
  import { t } from '../lib/i18n';

  let {
    workspace,
    canWrite = false,
  }: {
    workspace: { id: string; name: string };
    /** the workspace's lead (or the global one) is who links and removes */
    canWrite?: boolean;
  } = $props();

  let repos = $state<Repo[]>([]);
  let open = $state(false);
  let adding = $state(false);
  let draft = $state('');
  let error = $state('');
  let doom = $state<Doom>(null);
  /** The webhook just connected: its URL and secret, shown once. */
  let hook = $state<{ repo: string; url: string; secret: string } | null>(null);

  $effect(() => {
    const id = workspace.id;
    api
      .repos(id)
      .then((rows) => (repos = rows))
      .catch(() => (repos = []));
  });

  /** What a repository is called out loud: `owner/repo`. The stored name wins,
   *  but it almost never needs writing — the URL already says it. */
  function label(r: Repo) {
    if (r.name) return r.name;
    try {
      const path = new URL(r.url).pathname.replace(/^\/+|\/+$|\.git$/g, '');
      return path || r.url;
    } catch {
      return r.url;
    }
  }

  async function add() {
    const url = draft.trim();
    if (!url) return;
    error = '';
    try {
      // Without a scheme it is not a URL to the server, and `github.com/a/b` is
      // how people copy it. It is completed here instead of refused.
      const full = /^https?:\/\//.test(url) ? url : `https://${url}`;
      const row = await api.addRepo(workspace.id, full);
      repos = [...repos, row];
      draft = '';
      adding = false;
    } catch (e) {
      error = (e as Error).message || t('could not link');
    }
  }

  // Connecting a forge: GitHub then reports commits, pull requests, reviews and
  // deployments that name a thread as BW-n. The secret is shown once.
  async function connect(r: Repo) {
    error = '';
    try {
      const out = await api.connectRepoHook(r.id);
      hook = { repo: r.id, url: location.origin + out.path, secret: out.secret };
      repos = repos.map((x) => (x.id === r.id ? { ...x, hooked: true } : x));
    } catch (e) {
      error = (e as Error).message || t('could not connect');
    }
  }
  function disconnect(r: Repo) {
    doom = {
      title: t('Disconnect «{repo}»?', { repo: label(r) }),
      body: t('GitHub can no longer report here: its webhook is refused until you connect it again.'),
      verb: t('Disconnect'),
      go: async () => {
        await api.disconnectRepoHook(r.id);
        repos = repos.map((x) => (x.id === r.id ? { ...x, hooked: false } : x));
        if (hook?.repo === r.id) hook = null;
      },
    };
  }

  function drop(r: Repo) {
    doom = {
      title: t('Unlink «{repo}»?', { repo: label(r) }),
      body: t('It stops appearing in this box. The repository is not touched.'),
      verb: t('Unlink'),
      go: async () => {
        await api.removeRepo(r.id);
        repos = repos.filter((x) => x.id !== r.id);
      },
    };
  }
</script>

<!-- A box that opens onto nothing is noise. With no repositories and a viewer
     who cannot link any, there is no box. -->
{#if repos.length || canWrite}
  <div
    class="repos"
    class:open
    role="group"
    aria-label={t('Repositories of {workspace}', { workspace: workspace.name })}
    onmouseenter={() => (open = true)}
    onmouseleave={() => {
      if (!adding && !hook) open = false;
    }}
    onfocusin={() => (open = true)}
    onfocusout={(e) => {
      // Focus leaves the whole group, not one button for another inside it.
      if (!adding && !hook && !e.currentTarget.contains(e.relatedTarget as Node)) open = false;
    }}>
    <div class="fan">
      {#each repos as r (r.id)}
        <div class="row">
          <a class="mark" href={r.url} target="_blank" rel="noopener noreferrer">
            <img src="/marks/github.png" alt="" />
            <span class="tag">{label(r)}</span>
          </a>
          {#if canWrite}
            <button class="drop" class:hooked={r.hooked} {@attach (el) => rowSquare(el, '.row')}
              title={r.hooked ? t('GitHub connected: disconnect') : t('connect GitHub (BW-n in commits and PRs)')}
              onclick={() => (r.hooked ? disconnect(r) : connect(r))}
              aria-label={r.hooked ? t('Disconnect GitHub') : t('Connect GitHub')}>⚡</button>
            <button class="drop" {@attach (el) => rowSquare(el, '.row')} title={t('unlink')} onclick={() => drop(r)} aria-label={t('Unlink')}>✕</button>
          {/if}
        </div>
      {/each}

      {#if hook}
        <div class="hookinfo">
          <p>{t('On GitHub:')} <b>Settings → Webhooks → Add webhook</b>. Content type <code>application/json</code>{t('; events: pushes, pull requests, pull request reviews and deployment statuses. The secret is not shown again.')}</p>
          <label>Payload URL <input readonly value={hook.url} onfocus={(e) => e.currentTarget.select()} /></label>
          <label>Secret <input readonly value={hook.secret} onfocus={(e) => e.currentTarget.select()} /></label>
          <p class="faint">{t('A commit, branch or PR that says')} <code>BW-12</code> {t('leaves evidence on thread 12 of this project.')}</p>
          <button class="row link" onclick={() => (hook = null)}><span class="tag">{t('Done')}</span></button>
        </div>
      {/if}

      {#if canWrite}
        {#if adding}
          <form
            class="row"
            onsubmit={(e) => {
              e.preventDefault();
              add();
            }}>
            <!-- svelte-ignore a11y_autofocus -->
            <input
              class="input url"
              autofocus
              bind:value={draft}
              placeholder="github.com/owner/repo"
              onkeydown={(e) => {
                if (e.key === 'Escape') {
                  adding = false;
                  draft = '';
                  error = '';
                }
              }} />
          </form>
        {:else}
          <button class="row link" onclick={() => (adding = true)}>
            <span class="plus">+</span>
            <span class="tag">{t('Link a repository')}</span>
          </button>
        {/if}
        {#if error}<p class="oops">{error}</p>{/if}
      {/if}
    </div>

    <!-- The cube. Literally a box: what is inside are links, and a folder would
         have promised files that do not exist here. -->
    <button
      class="box"
      class:has={repos.length > 0}
      aria-expanded={open}
      onclick={() => (open = !open)}
      title={t('Repositories of {workspace}', { workspace: workspace.name })}>
      <img class="still" src="/3dicons/clay/cube.png" alt="" />
      <img class="lit" src="/3dicons/tint/cube.png" alt="" aria-hidden="true" />
      {#if repos.length}<span class="count">{repos.length}</span>{/if}
    </button>
  </div>
{/if}

<Confirm bind:ask={doom} />

<style>
  .drop.hooked {
    color: var(--color-success-500, #2a2);
  }
  .hookinfo {
    display: grid;
    gap: 0.4rem;
    max-width: 26rem;
    padding: 0.6rem 0.7rem;
    border: 1px solid var(--line);
    border-radius: 10px;
    background: var(--surface);
    font-size: 0.8rem;
  }
  .hookinfo label {
    display: grid;
    gap: 0.15rem;
  }
  .hookinfo input {
    font-family: ui-monospace, monospace;
    font-size: 0.75rem;
    padding: 0.2rem 0.4rem;
    border: 1px solid var(--line);
    border-radius: 6px;
    background: var(--bg);
  }
  .hookinfo .faint {
    color: var(--muted);
  }

  /* Against the PANE, not the window: `fixed` measures from the screen's edge
     and on the left there is the projects column. The container is set by the
     shell, which knows where the pane starts. */
  .repos {
    position: relative;
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    gap: 0.4rem;
  }

  /* It fans UPWARD in a column: below is the window's edge, and to the right is
     the screen being looked at.

     OUT of the flow: closed, the fan kept taking its height in the column
     —invisible but present— and the area that opened the box was that whole
     column, half a screen tall. Anchored over the box, what you can point at
     is the box.

     The gap to the box is PADDING, not margin. With margin there was a dead
     band between the box and the first row where you are over neither: the
     cursor crossed it, the hover went off and the fan closed just as you were
     about to click. Padding belongs to the fan, so that band is part of it. The
     right-hand padding does the same for diagonal movement, which is how a
     real hand moves. */
  .fan {
    position: absolute;
    left: 0;
    bottom: 100%;
    padding: 0.35rem 3rem 0.5rem 0;
    display: flex;
    flex-direction: column-reverse;
    align-items: flex-start;
    gap: 0.35rem;
    opacity: 0;
    pointer-events: none;
    transform: translateY(6px);
    transition: opacity 0.16s ease, transform 0.16s cubic-bezier(0.2, 0.8, 0.3, 1);
  }
  .repos.open .fan {
    opacity: 1;
    pointer-events: auto;
    transform: none;
  }

  .row {
    display: flex;
    align-items: center;
    gap: 0.25rem;
  }

  .mark,
  .link {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    padding: 0.28rem 0.6rem 0.28rem 0.3rem;
    border: 1px solid var(--line);
    border-radius: 999px;
    background: var(--surface-solid);
    box-shadow: 0 6px 20px rgb(0 0 0 / 0.18);
    color: inherit;
    text-decoration: none;
    cursor: pointer;
    transition: transform 0.15s ease, background 0.15s ease;
  }
  .mark:hover,
  .link:hover {
    background: var(--hover);
    transform: translateX(2px);
  }
  .mark img {
    width: 26px;
    height: 26px;
    object-fit: contain;
  }
  .plus {
    width: 26px;
    display: grid;
    place-content: center;
    font-size: 1.05rem;
    line-height: 1;
    color: var(--muted);
  }
  .tag {
    font-size: 0.8rem;
    max-width: 15rem;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .drop {
    width: 22px;
    height: 22px;
    display: grid;
    place-content: center;
    border: none;
    border-radius: 999px;
    background: transparent;
    color: var(--muted);
    font-size: 0.7rem;
    cursor: pointer;
    opacity: 0;
    transition: opacity 0.15s ease, color 0.15s ease;
  }
  /* Remove appears once that row is being looked at. Always visible, it is a
     cross per repository competing with the link that will actually be clicked. */
  .row:hover .drop,
  .drop:focus-visible {
    opacity: 1;
  }
  .drop:hover { color: var(--p1, tomato); }

  .url {
    width: 15rem;
    font-size: 0.8rem;
  }
  .oops {
    max-width: 16rem;
    color: var(--p1, tomato);
    font-size: 0.75rem;
  }

  /* And the box carries its own aiming margin: 56px of drawing inside a
     slightly larger target, so getting close does not demand pixel precision. */
  .box {
    position: relative;
    margin: -0.4rem;
    padding: 0.4rem;
    display: grid;
    grid-template-areas: 'art';
    place-items: center;
    width: 56px;
    height: 56px;
    box-sizing: content-box;
    border: none;
    background: transparent;
    cursor: pointer;
  }
  .box img {
    grid-area: art;
    width: 52px;
    height: 52px;
    object-fit: contain;
    filter: drop-shadow(0 8px 12px rgb(11 18 32 / 0.22));
    transition: transform 0.18s cubic-bezier(0.2, 0.8, 0.3, 1), opacity 0.18s ease;
  }
  .lit { opacity: 0; }
  .box.has .still { opacity: 0; }
  .box.has .lit { opacity: 1; }
  .repos.open .box img { transform: scale(1.12) translateY(-2px); }
  .box:focus-visible { outline: 2px solid var(--accent); outline-offset: 4px; border-radius: 14px; }

  /* How many there are, without opening the box. */
  .count {
    position: absolute;
    top: -2px;
    right: -2px;
    min-width: 18px;
    height: 18px;
    padding: 0 3px;
    box-sizing: border-box;
    line-height: 1;
    display: grid;
    place-content: center;
    border-radius: 9999px;
    background: var(--surface-solid);
    border: 1px solid var(--line);
    font-size: 0.66rem;
    font-weight: 600;
  }

  @media (prefers-reduced-motion: reduce) {
    .fan, .box img, .mark, .link { transition: opacity 0.16s ease; }
    .repos.open .still, .repos.open .lit { transform: none; }
    .mark:hover, .link:hover { transform: none; }
  }
</style>
