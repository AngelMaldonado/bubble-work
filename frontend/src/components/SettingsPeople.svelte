<script lang="ts">
  import FilterPick from './FilterPick.svelte';
  import Loading from './Loading.svelte';
  import Icon from './Icon.svelte';
  import { t } from '../lib/i18n';
  // Users: the global lead adds, changes the role (member, team lead of some
  // shared teams, global lead), deletes and restores.
  //
  // Deleting is MARKING: the person can no longer sign in, their sessions and
  // agents are cut, and what they wrote stays signed with their name. Their
  // memberships are kept, so restoring them leaves them as they were. The locks
  // —not deleting yourself, not leaving the department without a global lead—
  // live on the server; here we only avoid offering what it will refuse.
  import { api, avatarUrl, type AgentReleases, type Person, type PersonAdmin, type Team } from '../lib/api';
  import { deptRole, ledTeamsByPerson, type DeptRole } from '../lib/personRole';
  import { agentsByPerson, type PersonAgents } from '../lib/agentClients';
  import { ago } from '../lib/when';
  import Confirm, { type Doom } from './Confirm.svelte';
  import PersonTile from './PersonTile.svelte';
  import { Dialog, Portal } from '@skeletonlabs/skeleton-svelte';
  import ClientLogo from './ClientLogo.svelte';
  import AgentsMdBadge from './AgentsMdBadge.svelte';

  let { me }: { me: Person } = $props();

  let people = $state<PersonAdmin[]>([]);
  let projects = $state<Record<string, string[]>>({});
  // When each one last beat: the closest thing to "last access" the server
  // knows without storing anything new.
  let beats = $state<Record<string, string>>({});
  // Which agents each one works with and which AGENTS.md reached them: it comes
  // from their tokens, all of which the global lead sees. If it fails (an older
  // server), the list shows as before.
  let agents = $state<Record<string, PersonAgents>>({});
  let releases = $state<AgentReleases | null>(null);
  let loaded = $state(false);
  let error = $state('');
  let doom = $state<Doom>(null);
  let showDeleted = $state(false);
  // The teams, with their members: who leads which shared team (team lead).
  let teams = $state<Team[]>([]);
  const shared = $derived(teams.filter((t) => !t.personal));
  const led = $derived(ledTeamsByPerson(teams));
  const roleOf = (p: PersonAdmin) => deptRole(p, led);
  const teamName = (id: string) => teams.find((t) => t.id === id)?.name ?? '?';

  async function load() {
    try {
      const [all, by, pulse, tm] = await Promise.all([api.allPeople(), api.membershipsByPerson(), api.presence(), api.teams()]);
      people = all;
      projects = by;
      teams = tm.teams;
      beats = Object.fromEntries(pulse.map((r) => [r.id, r.at]));
      error = '';
      Promise.all([api.tokens(), api.agentReleases()]).then(
        ([tokens, cur]) => {
          releases = cur;
          agents = agentsByPerson(tokens, cur);
        },
        () => (agents = {}),
      );
    } catch (e) {
      error = (e as Error).message;
    } finally {
      loaded = true;
    }
  }
  $effect(() => {
    load();
  });

  const liveLeads = $derived(people.filter((p) => p.role === 'lead' && !p.deleted_at).length);
  const deletedCount = $derived(people.filter((p) => p.deleted_at).length);
  const shown = $derived(showDeleted ? people : people.filter((p) => !p.deleted_at));

  // Ten per page: a department grows, and a list past the fold is a list
  // nobody reads to the end.
  const PER_PAGE = 10;
  let page = $state(0);
  const pages = $derived(Math.max(1, Math.ceil(shown.length / PER_PAGE)));
  // Showing the deleted ones, or deleting the last of a page, can leave the
  // page past the end.
  $effect(() => {
    if (page > pages - 1) page = pages - 1;
  });
  const pageItems = $derived(shown.slice(page * PER_PAGE, page * PER_PAGE + PER_PAGE));
  const seen = (id: string) => beats[id] ?? '';

  async function run(p: Promise<unknown>) {
    try {
      await p;
      error = '';
    } catch (e) {
      error = (e as Error).message;
    }
    await load();
  }

  // `email` may be missing: PocketBase hides it if the account did not make it visible.
  const nameOf = (p: PersonAdmin) => p.display_name || p.email || t('no name');

  // Member, team lead or global lead. Team lead asks which teams first; the
  // server writes it as the person's lead rows in those teams.
  const ROLE_PICK = [
    { value: 'member', label: 'member' },
    { value: 'team_lead', label: t('team lead') },
    { value: 'lead', label: t('global lead') },
  ];
  const roleLabel = (r: DeptRole) => ROLE_PICK.find((x) => x.value === r)?.label ?? r;
  // Bumped to redraw a role picker that shows a choice that was not applied
  // (team lead, cancelled), so it reads the person's role again.
  let pickKey = $state(0);

  function setRole(p: PersonAdmin, role: DeptRole) {
    if (role === 'team_lead') return openLeads(p);
    if (role === roleOf(p)) return;
    run(api.setPersonRole(p.id, role));
  }

  // ---- which teams a team lead leads ----
  let leading = $state<PersonAdmin | null>(null);
  let leadPick = $state<string[]>([]);

  function openLeads(p: PersonAdmin) {
    leadPick = [...(led[p.id] ?? [])];
    leading = p;
  }

  function closeLeads() {
    leading = null;
    pickKey += 1;
  }

  async function saveLeads(e: SubmitEvent) {
    e.preventDefault();
    const p = leading;
    if (!p || !leadPick.length) return;
    leading = null;
    await run(api.setPersonRole(p.id, 'team_lead', leadPick));
    pickKey += 1;
  }

  function remove(p: PersonAdmin) {
    doom = {
      title: t('Delete user «{name}»?', { name: nameOf(p) }),
      body: t(
        'They can no longer sign in, and their sessions and agents are closed. What they wrote stays signed with their name, and their projects are kept: restoring them leaves them as they were.',
      ),
      verb: t('Delete'),
      go: () => run(api.deletePerson(p.id)),
    };
  }

  // ---- adding ----
  // In a dialog, opened from the table: adding someone is an action on the
  // list, not a fixed section taking the screen every time you come in.
  let adding = $state(false);
  let addErr = $state('');
  let email = $state('');
  let fullName = $state('');
  let role = $state<'member' | 'lead'>('member');
  const ROLES = [{ value: 'member', label: 'member' }, { value: 'lead', label: t('global lead') }];
  let password = $state('');
  let creating = $state(false);
  let created = $state<{ email: string; password: string } | null>(null);
  let copied = $state(false);

  function generate() {
    const bytes = crypto.getRandomValues(new Uint8Array(12));
    password = btoa(String.fromCharCode(...bytes)).replace(/[+/=]/g, '').slice(0, 16);
  }

  function openAdd() {
    email = fullName = password = '';
    role = 'member';
    created = null;
    addErr = '';
    adding = true;
  }

  async function create(e: SubmitEvent) {
    e.preventDefault();
    creating = true;
    addErr = '';
    try {
      await api.createPerson({ email: email.trim(), name: fullName.trim(), password, role });
      // The dialog switches to showing the password: the only time it is seen.
      created = { email: email.trim(), password };
      email = fullName = password = '';
      role = 'member';
      await load();
    } catch (err) {
      addErr = (err as Error).message;
    } finally {
      creating = false;
    }
  }

  async function copyCreds() {
    if (!created) return;
    try {
      await navigator.clipboard.writeText(`${location.origin}\n${created.email}\n${created.password}`);
      copied = true;
      setTimeout(() => (copied = false), 1800);
    } catch {
      addErr = t('The browser did not allow copying to the clipboard.');
    }
  }
</script>

<section class="set-section">
  <p class="set-lead">
    {t('Who has an account. Deleting someone does not delete what they did: they stop signing in, and what they wrote stays signed with their name. To give someone access to a project, invite them from')} <Icon of="people" /> {t('in that project.')}
  </p>

  {#if error}<p class="set-err" role="alert">{error}</p>{/if}

  <div class="set-card">
    <div class="set-row">
      <h3 class="m-0">{t('People')}</h3>
      {#if deletedCount}
        <label class="faint ml-auto text-xs">
          <input type="checkbox" bind:checked={showDeleted} /> {t('show the deleted ones ({n})', { n: deletedCount })}
        </label>
      {/if}
      <button class="btn btn-sm preset-filled-primary-500" class:ml-auto={!deletedCount} onclick={openAdd}>{t('+ Add someone')}</button>
    </div>

    {#if !loaded}
      <Loading label={t('Reading people')} />
    {:else}
      <div class="cols" aria-hidden="true">
        <span>{t('Person')}</span>
        <span class="c-right">{t('Agents · role')}</span>
      </div>
      <ul class="list">
        {#each pageItems as p (p.id)}
          {@const self = p.id === me.id}
          {@const lastLead = p.role === 'lead' && liveLeads <= 1}
          <PersonTile person={p} name={nameOf(p)} you={self} dead={!!p.deleted_at}>
            {#snippet meta()}
              {p.display_name ? p.email : ''}
              {#if p.deleted_at}
                · {t('deleted {ago}', { ago: ago(p.deleted_at) })}
                {#if p.purged_at}· {t('data purged')}{:else}· {t('their data is purged after 30 days')}{/if}
              {:else}
                {p.display_name ? '·' : ''}
                {(projects[p.id] ?? []).length
                  ? projects[p.id].length === 1 ? t('1 project') : t('{n} projects', { n: projects[p.id].length })
                  : t('no projects')}
                {#if seen(p.id)}· {t('seen {ago}', { ago: ago(seen(p.id)) })}{/if}
              {/if}
            {/snippet}
            {#snippet actions()}
              {@const ag = p.deleted_at ? undefined : agents[p.id]}
              {#if ag}
                <!-- Each agent's CLIENT (MCP does not tell the model) and the latest
                     agents_md release that reached any of them. -->
                <span class="clients">
                  {#each ag.clients as c (c.key)}
                    <ClientLogo brand={c}
                      tip={`${c.name}${c.version ? ' ' + c.version : ''} · ${c.tokens === 1 ? t('1 token') : t('{n} tokens', { n: c.tokens })} · ${t('used {ago}', { ago: ago(c.last) })}`} />
                  {/each}
                </span>
                {#if ag.release || ag.neverRead}
                  {@const role = ag.release?.role ?? (p.role === 'lead' ? 'planner' : 'operators')}
                  <AgentsMdBadge read={ag.release?.id} at={ag.release?.at} {role}
                    want={(role === 'planner' ? releases?.planner : releases?.operators) ?? ''} />
                {/if}
              {/if}
              {#if p.deleted_at}
                <button class="btn btn-sm preset-tonal-surface" onclick={() => run(api.restorePerson(p.id))}
                  title={p.purged_at ? t('Comes back without their projects, teams or tokens: they were purged') : ''}>{t('Restore')}</button>
              {:else}
                {#if self || lastLead}
                  <!-- Locked: say why instead of offering an inert menu. -->
                  <span class="role-fixed" title={self ? t('another lead changes your own role') : t('is the last global lead')}>
                    {roleLabel(roleOf(p))}
                  </span>
                {:else}
                  {#if roleOf(p) === 'team_lead'}
                    <button class="btn btn-sm preset-tonal-surface led" onclick={() => openLeads(p)} title={t('Which teams they lead')}>
                      {(led[p.id] ?? []).map(teamName).join(', ')}
                    </button>
                  {/if}
                  {#key `${p.id}:${roleOf(p)}:${pickKey}`}
                    <span class="role-pick"><FilterPick items={ROLE_PICK} value={roleOf(p)} allowEmpty={false} label={t('role of {name}', { name: p.display_name || p.email || '' })}
                      onchange={(r) => r && setRole(p, r as DeptRole)} /></span>
                  {/key}
                {/if}
                <button
                  class="btn btn-sm preset-tonal-error"
                  onclick={() => remove(p)}
                  disabled={self || lastLead}
                  title={self ? t('you cannot delete yourself') : lastLead ? t('is the last global lead') : ''}>
                  <Icon of="trash" danger /> {t('Delete')}
                </button>
              {/if}
            {/snippet}
          </PersonTile>
        {/each}
      </ul>
      {#if pages > 1}
        <nav class="pager" aria-label={t('Pages')}>
          <span class="faint text-xs">{t('{from}–{to} of {n}', { from: page * PER_PAGE + 1, to: Math.min(shown.length, (page + 1) * PER_PAGE), n: shown.length })}</span>
          <span class="grow"></span>
          <button class="btn btn-sm preset-tonal-surface" disabled={page === 0} onclick={() => (page -= 1)} aria-label={t('Previous page')}>‹</button>
          {#each Array.from({ length: pages }, (_, i) => i) as i (i)}
            <button class="btn btn-sm pg" class:preset-filled-primary-500={i === page} class:preset-tonal-surface={i !== page}
              aria-current={i === page ? 'page' : undefined} onclick={() => (page = i)}>{i + 1}</button>
          {/each}
          <button class="btn btn-sm preset-tonal-surface" disabled={page === pages - 1} onclick={() => (page += 1)} aria-label={t('Next page')}>›</button>
        </nav>
      {/if}
    {/if}
  </div>
</section>

<Confirm bind:ask={doom} />

{#if adding}
  <Dialog open onOpenChange={(e: { open: boolean }) => { if (!e.open) adding = false; }}>
    <Portal>
      <Dialog.Backdrop class="scrim" style="z-index: var(--z-drawer-scrim)" />
      <Dialog.Positioner class="fixed inset-0 flex items-center justify-center p-4" style="z-index: var(--z-drawer)">
        <Dialog.Content class="card bg-surface-100-900 w-full max-w-md space-y-4 p-5 shadow-xl">
          {#if created}
            <Dialog.Title class="text-lg font-bold">{t('✓ {email} can sign in now', { email: created.email })}</Dialog.Title>
            <Dialog.Description class="muted text-sm">
              {t('Send them the address, their email and this password through a private channel. It is not shown again; they can change it from Settings → My user.')}
            </Dialog.Description>
            <code class="secret">{created.password}</code>
            {#if addErr}<p class="dlg-err" role="alert">{addErr}</p>{/if}
            <div class="flex flex-wrap justify-end gap-2">
              <button class="btn btn-sm preset-tonal-surface" onclick={openAdd}>{t('Add another')}</button>
              <button class="btn btn-sm preset-filled-primary-500" onclick={copyCreds}>
                {copied ? t('✓ copied') : t('Copy address, email and password')}
              </button>
              <button class="btn btn-sm preset-tonal-surface" onclick={() => (adding = false)}>{t('Done')}</button>
            </div>
          {:else}
            <Dialog.Title class="text-lg font-bold">{t('Add someone')}</Dialog.Title>
            <form class="form" onsubmit={create}>
              <input class="input" type="email" required placeholder={t('email')} aria-label={t('Email')}
                {@attach (el: HTMLInputElement) => el.focus()}
                autocomplete="off" data-1p-ignore data-lpignore="true" data-bwignore data-form-type="other" bind:value={email} />
              <input class="input" placeholder={t('display name (optional)')} aria-label={t('Display name')} autocomplete="off" data-1p-ignore data-lpignore="true" data-bwignore data-form-type="other" maxlength="100" bind:value={fullName} />
              <div class="pw">
                <input class="input grow" type="text" required minlength="8" placeholder={t('password (min. 8)')} aria-label={t('Password')} autocomplete="off" data-1p-ignore data-lpignore="true" data-bwignore data-form-type="other" bind:value={password} />
                <button type="button" class="btn btn-sm preset-tonal-surface" onclick={generate}>{t('generate')}</button>
              </div>
              <span class="role-pick"><FilterPick items={ROLES} bind:value={role} allowEmpty={false} label={t('role')} /></span>
              {#if addErr}<p class="dlg-err" role="alert">{addErr}</p>{/if}
              <div class="flex justify-end gap-2">
                <button type="button" class="btn btn-sm preset-tonal-surface" onclick={() => (adding = false)}>{t('Cancel')}</button>
                <button class="btn btn-sm preset-filled-primary-500" type="submit" disabled={creating || !email.trim() || password.length < 8}>
                  {#if creating}<Loading compact label={t('Creating person')} />{:else}{t('Add someone')}{/if}
                </button>
              </div>
            </form>
          {/if}
        </Dialog.Content>
      </Dialog.Positioner>
    </Portal>
  </Dialog>
{/if}

{#if leading}
  <Dialog open onOpenChange={(e: { open: boolean }) => { if (!e.open) closeLeads(); }}>
    <Portal>
      <Dialog.Backdrop class="scrim" style="z-index: var(--z-drawer-scrim)" />
      <Dialog.Positioner class="fixed inset-0 flex items-center justify-center p-4" style="z-index: var(--z-drawer)">
        <Dialog.Content class="card bg-surface-100-900 w-full max-w-md space-y-4 p-5 shadow-xl">
          <Dialog.Title class="text-lg font-bold">{t('Teams {name} leads', { name: nameOf(leading) })}</Dialog.Title>
          <Dialog.Description class="muted text-sm">
            {t('A team lead leads the teams checked here, and stays a member of the others they are in.')}
          </Dialog.Description>
          <form class="form" onsubmit={saveLeads}>
            {#if shared.length}
              <ul class="teams">
                {#each shared as team (team.id)}
                  <li><label><input type="checkbox" value={team.id} bind:group={leadPick} /> {team.name}</label></li>
                {/each}
              </ul>
            {:else}
              <p class="faint text-sm">{t('There are no shared teams yet: create one in Settings → Teams.')}</p>
            {/if}
            <div class="flex justify-end gap-2">
              <button type="button" class="btn btn-sm preset-tonal-surface" onclick={closeLeads}>{t('Cancel')}</button>
              <button class="btn btn-sm preset-filled-primary-500" type="submit" disabled={!leadPick.length}>{t('Save')}</button>
            </div>
          </form>
        </Dialog.Content>
      </Dialog.Positioner>
    </Portal>
  </Dialog>
{/if}

<style>
  /* The list's column titles. */
  .cols { display: flex; align-items: center; gap: 0.75rem; margin-top: 0.8rem; padding: 0 0 0.4rem 44px; font-size: 0.78rem; font-weight: 700; letter-spacing: 0.06em; text-transform: uppercase; color: var(--faint); }
  .cols .c-right { margin-left: auto; }
  /* On a phone each person is a card with its actions under the name: the
     columns' heading names columns that are no longer there. */
  @media (max-width: 640px) { .cols { display: none; } .list { margin-top: 0.6rem; } }
  .pager { display: flex; align-items: center; gap: 0.35rem; margin-top: 0.8rem; padding-top: 0.7rem; border-top: 1px solid var(--line); }
  .pager .grow { flex: 1; }
  .pager .pg { min-width: 2.2rem; justify-content: center; }
  .form { display: flex; flex-direction: column; gap: 0.6rem; }
  .grow { flex: 1; min-width: 0; }
  /* The dialog is drawn in a portal, outside Settings' `.body`, so its
     `.set-row` and `.set-err` do not reach it: its own, here. */
  .pw { display: flex; align-items: center; gap: 0.6rem; }
  .dlg-err { margin: 0; padding: 0.45rem 0.7rem; border-radius: 8px; background: color-mix(in oklab, var(--color-error-500) 12%, transparent); font-size: 0.9rem; }
  .secret {
    display: block;
    margin: 0 0 0.75rem;
    padding: 0.5rem 0.7rem;
    border-radius: 8px;
    background: var(--hover);
    font-size: 0.92rem;
    user-select: all;
  }
  .list { margin: 0.6rem 0 0; padding: 0; list-style: none; }
  .role-pick { width: 10rem; flex: 0 1 10rem; }
  /* A team lead's teams: what they lead, and the way to change it. */
  .led { max-width: 12rem; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .teams { display: flex; flex-direction: column; gap: 0.4rem; margin: 0; padding: 0; list-style: none; }
  /* Their agents: one ClientLogo per client (logo or initial). */
  .clients { display: inline-flex; align-items: center; gap: 0.3rem; }
  .role-fixed { padding: 0.2rem 0.6rem; border-radius: 999px; background: var(--hover); color: var(--muted); font-size: 0.88rem; font-weight: 700; }
</style>
