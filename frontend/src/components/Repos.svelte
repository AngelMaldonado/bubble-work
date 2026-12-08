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
  // Closed it is a box; hovering fans out one mark per repository, as links
  // (a preview), and clicking it opens ReposDialog, where they are managed. The same clay → colour as the inventory pieces, because it is
  // the same gesture: at rest it does not compete with the screen, and under
  // the cursor it says it is alive.
  import { api, type Repo } from '../lib/api';
  import ReposDialog from './ReposDialog.svelte';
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
  /** Hovered: the fan previews the repositories, as links. */
  let open = $state(false);
  /** Clicked: the focused modal, where they are managed. */
  let managing = $state(false);

  function load(id = workspace.id) {
    api
      .repos(id)
      .then((rows) => {
        if (id === workspace.id) repos = rows;
      })
      .catch(() => (repos = []));
  }

  $effect(() => {
    load(workspace.id);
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

  /** How the docs/ sync of a repository connected with the token is going. */
  function syncState(r: Repo) {
    if (r.wiki_error) return t('docs/ did not sync: {error}', { error: r.wiki_error });
    if (r.wiki_pending) return t('docs/ is syncing');
    return t('docs/ from GitHub, read-only here');
  }

  function manage() {
    open = false;
    managing = true;
  }
</script>

<!-- A box that opens onto nothing is noise. With no repositories and a viewer
     who cannot link any, there is no box. -->
{#if repos.length || canWrite}
  <div
    class="repos"
    class:open={open && repos.length > 0}
    role="group"
    aria-label={t('Repositories of {workspace}', { workspace: workspace.name })}
    onmouseenter={() => (open = true)}
    onmouseleave={() => (open = false)}>
    <!-- A preview, read-only: the links. Everything else is in the modal. -->
    <div class="fan">
      {#each repos as r (r.id)}
        <div class="row">
          <a class="mark" href={r.url} target="_blank" rel="noopener noreferrer" tabindex={open ? 0 : -1}>
            <img src="/marks/github.png" alt="" />
            <span class="tag">{label(r)}</span>
          </a>
          {#if r.gh_hook && r.wiki_dir}
            <span class="wiki" class:failed={!!r.wiki_error} title={syncState(r)}>docs/{r.wiki_dir}</span>
          {/if}
        </div>
      {/each}
    </div>

    <!-- The cube. Literally a box: what is inside are links, and a folder would
         have promised files that do not exist here. -->
    <button
      class="box"
      class:has={repos.length > 0}
      aria-haspopup="dialog"
      onclick={manage}
      title={t('Repositories of {workspace}', { workspace: workspace.name })}>
      <img class="still" src="/3dicons/clay/cube.png" alt="" />
      <img class="lit" src="/3dicons/tint/cube.png" alt="" aria-hidden="true" />
      {#if repos.length}<span class="count">{repos.length}</span>{/if}
    </button>
  </div>
{/if}

{#if managing}
  <ReposDialog {workspace} {canWrite} bind:repos reload={() => load()} onclose={() => (managing = false)} />
{/if}

<style>
  /* Where its docs/ lands in the wiki: a fact for everyone, not a verb. */
  .wiki {
    font-family: ui-monospace, monospace;
    font-size: 0.7rem;
    padding: 0.1rem 0.45rem;
    border: 1px solid var(--line);
    border-radius: 999px;
    background: var(--surface-solid);
    color: var(--muted);
    white-space: nowrap;
  }
  .wiki.failed {
    color: var(--p1, tomato);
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
     the screen being looked at. OUT of the flow and anchored over the box, so
     what you can point at is the box. The gap to the box is PADDING, not
     margin: a margin left a dead band where the hover went off just as the
     cursor reached the first row. The right-hand padding does the same for
     diagonal movement, which is how a real hand moves. */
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

  .mark {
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
  .mark:hover {
    background: var(--hover);
    transform: translateX(2px);
  }
  .mark img {
    width: 26px;
    height: 26px;
    object-fit: contain;
  }
  .tag {
    font-size: 0.8rem;
    max-width: 15rem;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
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
  .box:hover img, .repos.open .box img { transform: scale(1.12) translateY(-2px); }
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
    .fan, .box img, .mark { transition: opacity 0.16s ease; }
    .box:hover img, .repos.open .box img, .mark:hover { transform: none; }
  }
</style>
