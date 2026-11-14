<script lang="ts">
  import Loading from './Loading.svelte';
  import FilterPick from './FilterPick.svelte';
  import { t } from '../lib/i18n';
  const ROLES = [{ value: 'member', label: t('member') }, { value: 'lead', label: 'lead' }];
  // Who is in this workspace, and how somebody else gets in.
  //
  // Belonging was a row nobody could write from the product: the rules have
  // supported inviting since phase 1 — a workspace's lead adds a membership, and
  // the last lead can neither leave nor demote themselves — and the only way to
  // exercise any of it was the PocketBase dashboard. So a fresh account had one
  // move available, founding a workspace of its own, which is the opposite of
  // what a workspace is for.
  //
  // Reading the roster is every member's; writing it is the lead's. The panel
  // shows the same list to both and simply stops offering the verbs, because a
  // button that always answers 404 is worse than no button.
  import { Combobox, Dialog, Portal, useListCollection } from '@skeletonlabs/skeleton-svelte';
  import { api, type Member, type Person, type Workspace } from '../lib/api';
  import Confirm, { type Doom } from './Confirm.svelte';
  import { limited } from '../lib/limits.svelte';
  import { tick } from 'svelte';
  import Icon from './Icon.svelte';
  import { rowSquare } from '../lib/rowSquare';

  let {
    open = $bindable(false),
    workspace,
    onchanged,
    hover = false,
  }: {
    open?: boolean;
    hover?: boolean;
    workspace: Workspace;
    /** somebody joined or left — the roster the board reads is stale */
    onchanged?: () => void;
  } = $props();

  let members = $state<Member[]>([]);
  let details = $state(false);
  let busy = $state(false);
  let loading = $state(false);
  let root = $state<HTMLElement>();
  let shift = $state(0);
  function fitPopup() {
    const box = root?.querySelector('.people-panel')?.getBoundingClientRect();
    if (!box) return;
    const base = box.left - shift;
    shift = Math.max(16, Math.min(base, window.innerWidth - box.width - 16)) - base;
  }
  $effect(() => { if (hover && open) void tick().then(fitPopup); });
  let people = $state<Person[]>([]);
  let error = $state('');
  let doom = $state<Doom>(null);
  let picked = $state('');
  let hunting = $state('');
  // Your own name, editable where it is read. `display_name` is optional and an
  // account created from the dashboard almost never has one, so without this the
  // only way to stop being an email address was the dashboard again.
  let renamingMe = $state(false);
  let myName = $state('');

  const nameOf = (p: Person) => p.display_name || p.email || t('no name');

  // May I write here? The server is the authority — every rule below reads
  // `memberships.role = 'lead'`, plus the global lead's bypass — and this is
  // only what the panel offers.
  const mine = $derived(members.find((m) => m.user === api.me?.id));
  const canInvite = $derived(mine?.role === 'lead' || api.me?.role === 'lead');
  // The last lead is not removable and not demotable, and the server says so
  // with a 400. Saying it here too is the difference between a rule and a
  // surprise.
  const leads = $derived(members.filter((m) => m.role === 'lead').length);

  // Who is NOT in yet. Inviting somebody who already belongs is not an error
  // worth explaining — it is a name that should not have been on the list.
  const outsiders = $derived(
    people
      .filter((p) => !members.some((m) => m.user === p.id))
      .filter((p) => nameOf(p).toLowerCase().includes(hunting.trim().toLowerCase())),
  );
  const collection = $derived(
    useListCollection({
      items: outsiders,
      itemToString: nameOf,
      itemToValue: (p: Person) => p.id,
    }),
  );

  async function load() {
    const id = workspace.id;
    loading = true;
    try {
      const [roster, everyone] = await Promise.all([api.members(id), api.people()]);
      if (workspace.id !== id) return;
      members = roster; people = everyone;
      error = '';
    } catch (e) {
      error = (e as Error).message;
    } finally { loading = false; }
  }

  $effect(() => {
    if (open || details) {
      workspace.id;
      load();
    }
  });

  async function write(run: () => Promise<unknown>) {
    if (busy) return;
    busy = true;
    try {
      await run();
      await load();
      onchanged?.();
    } catch (e) {
      error = (e as Error).message;
    } finally { busy = false; }
  }

  function invite() {
    const who = picked;
    if (!who) return;
    picked = '';
    hunting = '';
    write(() => api.invite(workspace.id, who));
  }

  /** Your name, and the copy of you the rest of the app carries. Without the
   *  refresh the panel updates and the greeting up top still says the old one. */
  const renameMe = (name: string) =>
    write(async () => {
      await api.update('users', api.me!.id, { display_name: name });
      await api.refresh();
    });

  function drop(m: Member) {
    doom = {
      title: t('Remove {name} from {workspace}?', { name: m.name, workspace: workspace.name }),
      body: t('They stop seeing this project: its board, its threads and its wiki. What they wrote stays, and coming back takes another invitation.'),
      verb: t('Remove from project'),
      go: () => write(() => api.remove('memberships', m.id)),
    };
  }
</script>

<svelte:window onresize={() => { if (open) fitPopup(); }} onkeydown={(e) => { if (e.key === 'Escape') open = false; }} />
{#if hover}
  <div class="people-hover" role="group" aria-label={t('Users of {workspace}', { workspace: workspace.name })} bind:this={root}
    onmouseenter={() => (open = true)} onmouseleave={() => { if (!root?.contains(document.activeElement)) open = false; }}
    onfocusin={() => (open = true)} onfocusout={(e) => { if (!root?.contains(e.relatedTarget as Node)) open = false; }}>
    <button class="float-btn" aria-label={t('Users of {workspace}', { workspace: workspace.name })} aria-expanded={open} onclick={() => (open = true)}><Icon of="people" size="1.6rem" tint /></button>
    {#if open}
      <div class="people-bridge" style:transform={`translateX(${shift}px)`}>
        <section class="people-panel" aria-label={t('User list')}>
          <h3><Icon of="people" tint /> {t('Users · {workspace}', { workspace: workspace.name })}</h3>
          {#if error}<p class="err" role="alert">{error}</p>{/if}
          {#if loading}<Loading size={32} label={t('Loading users')} />{/if}
          <div class="people-list">
            <ul>
              {#each members as m (m.id)}
                <li class="person-row">
                  <span class="face" aria-hidden="true">{#if m.avatar}<img src={m.avatar} alt="" />{:else}{m.name.slice(0, 1).toUpperCase()}{/if}</span>
                  <span class="identity"><b>{m.name}</b><small>{m.role === 'lead' ? 'Lead' : t('Member')}{m.user === api.me?.id ? t(' · you') : ''}</small></span>
                  {#if canInvite}<button class="person-action" {@attach (el) => rowSquare(el, '.person-row')}
                    disabled={busy || loading || (m.role === 'lead' && leads <= 1)}
                    aria-label={t('Kick {name}', { name: m.name })} title={m.role === 'lead' && leads <= 1 ? t('The last lead cannot be kicked') : t('Kick {name}', { name: m.name })} onclick={() => drop(m)}>−</button>{/if}
                </li>
              {/each}
            </ul>
            {#if canInvite}
              <h4>{t('Invite to the board')}</h4>
              <input class="input" aria-label={t('Search for a user to invite')} placeholder={t('Search user…')} bind:value={hunting} />
              <ul>
                {#each outsiders as p (p.id)}
                  <li class="person-row">
                    <span class="face" aria-hidden="true">{nameOf(p).slice(0, 1).toUpperCase()}</span>
                    <span class="identity"><b>{nameOf(p)}</b><small>{p.email}</small></span>
                    <button class="person-action" {@attach (el) => rowSquare(el, '.person-row')} disabled={busy || loading} aria-label={t('Invite {name}', { name: nameOf(p) })} onclick={() => write(() => api.invite(workspace.id, p.id))}>+</button>
                  </li>
                {:else}<li class="muted text-sm p-2">{t('No users to invite with that name.')}</li>{/each}
              </ul>
            {/if}
          </div>
          <button class="link people-more" onclick={() => (details = true)}>{t('Roles and my profile')}</button>
        </section>
      </div>
    {/if}
  </div>
{/if}

<Dialog open={hover ? details : open} onOpenChange={(e: { open: boolean }) => { if (hover) details = e.open; else open = e.open; }}>
  <Portal>
    <Dialog.Backdrop class="scrim" style="z-index: var(--z-drawer-scrim)" />
    <Dialog.Positioner
      class="fixed inset-0 flex items-center justify-center p-4"
      style="z-index: var(--z-drawer)">
      <Dialog.Content class="card bg-surface-100-900 w-full max-w-lg space-y-4 p-5 shadow-xl">
        <header class="flex items-start gap-3">
          <Dialog.Title class="min-w-0 flex-1 text-lg font-bold">
            {t('People of {workspace}', { workspace: workspace.name })}
          </Dialog.Title>
          <Dialog.CloseTrigger class="btn btn-sm preset-tonal-surface">✕</Dialog.CloseTrigger>
        </header>

        {#if error}
          <p class="err" role="alert">{error}</p>
        {/if}

        <ul class="roster">
          {#each members as m (m.id)}
            <li class="row">
              <span class="face" aria-hidden="true">
                {#if m.avatar}<img src={m.avatar} alt="" />{:else}{(m.name[0] ?? '?').toUpperCase()}{/if}
              </span>
              {#if m.user === api.me?.id && renamingMe}
                <input
                  class="mine"
                  placeholder={t('What is your name?')}
                  autocomplete="off" data-1p-ignore data-lpignore="true" data-bwignore data-form-type="other"
                  bind:value={myName} {@attach limited('users.name')}
                  {@attach (el: HTMLInputElement) => { el.focus(); el.select(); }}
                  onblur={() => { renamingMe = false; }}
                  onkeydown={(e) => {
                    if (e.key === 'Escape') renamingMe = false;
                    if (e.key === 'Enter' && myName.trim()) {
                      renamingMe = false;
                      renameMe(myName.trim());
                    }
                  }} />
              {:else if m.user === api.me?.id}
                <button
                  class="min-w-0 flex-1 truncate text-left"
                  title={t('change your name')}
                  onclick={() => { myName = api.me?.display_name ?? ''; renamingMe = true; }}>
                  {m.name} <span class="faint text-xs">{t('(you)')}</span>
                </button>
              {:else}
                <span class="min-w-0 flex-1 truncate">{m.name}</span>
              {/if}
              {#if canInvite}
                <!-- The role is changed right here. `lead` in a workspace is who
                     invites and configures; it is not the global lead, which is
                     a field of the person and lives elsewhere. -->
                {#if m.role === 'lead' && leads === 1}
                  <span class="role-fixed" title={t('is the last lead')}>lead</span>
                {:else}
                  <span class="role-pick"><FilterPick portal={false} items={ROLES} value={m.role} allowEmpty={false} label={t('role of {name}', { name: m.name })}
                    onchange={(r) => r && r !== m.role && write(() => api.setRole(m.id, r as 'lead' | 'member'))} /></span>
                {/if}
                <button
                  class="x"
                  aria-label={t('take {name} out', { name: m.name })}
                  disabled={m.role === 'lead' && leads === 1}
                  title={m.role === 'lead' && leads === 1 ? t('is the last lead') : t('remove from project')}
                  onclick={() => drop(m)}>×</button>
              {:else}
                <span class="faint text-xs">{m.role === 'lead' ? 'lead' : t('member')}</span>
              {/if}
            </li>
          {:else}
            <li class="faint text-sm">{t('Nobody yet.')}</li>
          {/each}
        </ul>

        {#if canInvite}
          <div class="invite">
            <Combobox
              openOnClick
              class="min-w-0 flex-1"
              placeholder={t('Who are you inviting?')}
              {collection}
              value={picked ? [picked] : []}
              inputValue={hunting}
              onInputValueChange={(e: { inputValue: string }) => (hunting = e.inputValue)}
              onValueChange={(e: { value: string[] }) => (picked = e.value[0] ?? '')}>
              <Combobox.Control>
                <Combobox.Input autocomplete="off" data-1p-ignore data-lpignore="true" data-bwignore data-form-type="other" />
                <Combobox.Trigger />
              </Combobox.Control>
              <Portal>
                <Combobox.Positioner>
                  <Combobox.Content class="who-list">
                    {#each outsiders as p (p.id)}
                      <Combobox.Item item={p}>
                        <Combobox.ItemText>{nameOf(p)}</Combobox.ItemText>
                        <Combobox.ItemIndicator />
                      </Combobox.Item>
                    {:else}
                      <p class="faint px-2 py-1 text-xs">{t('everybody is already here')}</p>
                    {/each}
                  </Combobox.Content>
                </Combobox.Positioner>
              </Portal>
            </Combobox>
            <button class="btn btn-sm preset-filled-primary-500" disabled={!picked} onclick={invite}>
              {t('Invite')}
            </button>
          </div>
          <p class="faint text-xs">
            {t('They join as a member: they see the board, write and create work. A lead also invites and configures the flow.')}
          </p>
        {:else}
          <p class="faint text-xs">
            {t('Only a lead of this project can invite or remove somebody.')}
          </p>
        {/if}
      </Dialog.Content>
    </Dialog.Positioner>
  </Portal>
</Dialog>

<Confirm bind:ask={doom} />

<style>
  .people-hover { position: relative; }
  .people-bridge { position: absolute; right: 0; bottom: 100%; padding-bottom: 0.6rem; z-index: var(--z-float); }
  .people-panel { width: 22rem; max-width: calc(100vw - 2rem); background: var(--surface-solid); border: 1px solid var(--line); border-radius: 14px; padding: 0.7rem; box-shadow: 0 14px 40px rgb(0 0 0 / 0.23); }
  .people-panel h3 { display: flex; align-items: center; gap: 0.4rem; font-size: 0.85rem; font-weight: 750; margin: 0 0 0.5rem; }
  .people-panel h4 { font-size: 0.8rem; font-weight: 700; margin: 0.6rem 0; }
  .people-list { max-height: min(50vh, 25rem); overflow-y: auto; }
  .people-list ul { padding: 0; margin: 0; list-style: none; }
  .person-row { display: flex; gap: 0.5rem; align-items: center; }
  .identity { flex: 1; min-width: 0; padding: 0.5rem 0; display: flex; flex-direction: column; gap: 0.15rem; }
  .identity b, .identity small { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .identity b { font-size: 0.82rem; }
  .identity small { color: var(--muted); font-size: 0.7rem; }
  .person-action { flex: none; width: 28px; height: 28px; aspect-ratio: 1; padding: 0; border: none; border-radius: 8px; background: transparent; color: var(--accent); font-size: 1.35rem; cursor: pointer; }
  .person-action:hover:not(:disabled) { background: var(--hover); }
  .person-action:disabled { color: var(--faint); opacity: 0.5; cursor: not-allowed; }
  .people-more { display: block; margin-top: 0.7rem; font-size: 0.8rem; }
  /* Somebody's face in a row: their photo, or their initial. */
  .face {
    display: grid;
    flex: none;
    place-content: center;
    width: 22px;
    height: 22px;
    overflow: hidden;
    border-radius: 999px;
    background: var(--hover);
    color: var(--muted);
    font-size: 0.66rem;
    font-weight: 700;
  }
  .face img { width: 100%; height: 100%; object-fit: cover; }

  .roster { display: flex; flex-direction: column; gap: 0.15rem; margin: 0; padding: 0; list-style: none; }
  .row {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    padding: 0.3rem 0.4rem;
    border-radius: 8px;
    font-size: 0.88rem;
  }
  .row:hover { background: var(--hover); }
  .mine {
    flex: 1;
    min-width: 0;
    padding: 0.15rem 0.35rem;
    border: 1px solid var(--accent, var(--line));
    border-radius: 7px;
    background: var(--surface);
    color: var(--text);
    font-size: 0.85rem;
  }
  .x { width: 24px; color: var(--faint); font-size: 1rem; line-height: 1; }
  .x:hover:not(:disabled) { color: var(--text); }
  .x:disabled { opacity: 0.3; }

  .invite { display: flex; align-items: center; gap: 0.5rem; }
  .invite :global([data-scope='combobox'][data-part='root']) { min-width: 0; width: 100%; }
  .invite :global([data-scope='combobox'][data-part='control']) {
    display: flex;
    align-items: center;
    gap: 0.35rem;
    width: 100%;
    min-height: 2.1rem;
    padding: 0.1rem 0.45rem;
    border: 1px solid var(--line);
    border-radius: 8px;
    background: var(--surface);
  }
  .invite :global([data-scope='combobox'][data-part='control']:focus-within) {
    border-color: color-mix(in oklab, var(--accent) 60%, transparent);
  }
  .invite :global(input) {
    min-width: 0;
    padding: 0.15rem 0.25rem;
    border: none;
    border-radius: 0;
    background: transparent;
    box-shadow: none;
    color: var(--text);
    font-size: 0.85rem;
    outline: none;
  }
  .invite :global([data-scope='combobox'][data-part='trigger']) {
    flex: none;
    color: var(--faint);
    font-size: 0.8rem;
  }

  .err {
    margin: 0;
    padding: 0.5rem 0.7rem;
    border-radius: 9px;
    background: color-mix(in oklab, var(--p1, tomato) 14%, transparent);
    color: var(--text);
    font-size: 0.82rem;
  }
  .role-pick { width: 8.5rem; flex: none; }
  .role-fixed { padding: 0.15rem 0.55rem; border-radius: 999px; background: var(--hover); color: var(--muted); font-size: 0.78rem; font-weight: 700; }
</style>
