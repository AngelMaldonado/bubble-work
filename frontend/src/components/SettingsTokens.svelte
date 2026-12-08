<script lang="ts">
  import CopyIcon from '@lucide/svelte/icons/copy';
  import FilterPick from './FilterPick.svelte';
  import Loading from './Loading.svelte';
  import Icon from './Icon.svelte';
  import { t } from '../lib/i18n';
  // Tokens: the keys a person's agents enter the MCP with.
  //
  // A token belongs to the agent, not the session: one is revoked without
  // closing anything else, it expires when decided (or never) and says when it
  // was last used. The server keeps only its hash, so the token is shown ONCE,
  // when generated, next to the prompt that connects the assistant.
  import { Menu, Portal, Tooltip } from '@skeletonlabs/skeleton-svelte';
  import ClientLogo from './ClientLogo.svelte';
  import AgentsMdBadge from './AgentsMdBadge.svelte';
  import { api, type AgentReleases, type AgentToken, type Person, type TokenProfile } from '../lib/api';
  import { ANY_TOKEN, connectVersion, genericNote, placeholderNote, setupPrompt, skillInstallCommand, tokenPlaceholder } from '../lib/connect';
  import { agentHealth, short, wantedRelease } from '../lib/agentHealth';
  import { brandOf } from '../lib/agentClients';
  import HarnessCommands from './HarnessCommands.svelte';
  import { ago, when } from '../lib/when';
  import Confirm, { type Doom } from './Confirm.svelte';

  let { me }: { me: Person } = $props();
  const isLead = $derived(me.role === 'lead');

  type Row = AgentToken & { ownerName: string };
  let rows = $state<Row[]>([]);
  let loaded = $state(false);
  let error = $state('');
  let doom = $state<Doom>(null);
  // The global lead sees everyone's; by default, their own: that is what they
  // come to manage almost always.
  let everyone = $state(false);

  // What each agent's reading is compared against. If it fails (a server older
  // than this), the list shows as before, without state.
  let releases = $state<AgentReleases | null>(null);
  let version = $state('');

  async function load() {
    api.agentReleases().then((r) => (releases = r), () => (releases = null));
    connectVersion().then((v) => (version = v), () => (version = ''));
    try {
      rows = await api.tokens();
      error = '';
    } catch (e) {
      error = (e as Error).message;
    } finally {
      loaded = true;
    }
  }
  $effect(() => {
    load();
  });

  const shown = $derived(everyone ? rows : rows.filter((r) => r.owner === me.id));

  const EXPIRY = [
    { days: 30, label: t('30 days') },
    { days: 90, label: t('90 days') },
    { days: 365, label: t('1 year') },
    { days: 0, label: t('No expiry') },
  ];

  // Token profiles limit the MCP tools an agent can call. The CLI signs in separately.
  const PROFILES: { value: TokenProfile; label: string }[] = [
    { value: 'work', label: t('Work: plan, deliver, and request review') },
    { value: 'lean', label: t('Lean: reads, writes with bw') },
    { value: 'full', label: t('Full: every tool') },
  ];

  // ---- generate ----
  let name = $state('');
  let days = $state(90);
  let profile = $state<TokenProfile>('work');
  let creating = $state(false);
  let fresh = $state<AgentToken | null>(null);
  let copied = $state('');

  async function create(e: SubmitEvent) {
    e.preventDefault();
    if (!name.trim()) return;
    creating = true;
    error = '';
    try {
      fresh = await api.createToken(name.trim(), days, profile);
      name = '';
      await load();
    } catch (err) {
      error = (err as Error).message;
    } finally {
      creating = false;
    }
  }

  async function copy(what: 'token' | 'prompt') {
    if (!fresh?.token) return;
    try {
      const text = what === 'token' ? fresh.token : await setupPrompt(`${location.origin}/mcp`, fresh.token);
      await navigator.clipboard.writeText(text);
      copied = what;
      setTimeout(() => (copied = ''), 1800);
    } catch {
      error = t('The browser did not allow copying to the clipboard.');
    }
  }

  // Copy the prompt of a token that already exists. The server only has its
  // hash: the prompt carries a gap and a note saying which token to paste.
  let rowCopied = $state('');
  async function copyRow(tk: Row) {
    try {
      const text = placeholderNote(tk.name, tk.prefix) + (await setupPrompt(mcpUrl, tokenPlaceholder(tk.prefix)));
      await navigator.clipboard.writeText(text);
      rowCopied = tk.id;
      setTimeout(() => (rowCopied = ''), 1800);
    } catch {
      error = t('The browser did not allow copying to the clipboard.');
    }
  }
  const mcpUrl = `${location.origin}/mcp`;
  const skillCommand = skillInstallCommand(location.origin);
  let skillCopied = $state(false);
  async function copySkillCommand() {
    try {
      await navigator.clipboard.writeText(skillCommand);
      skillCopied = true;
      setTimeout(() => (skillCopied = false), 1800);
    } catch {
      error = t('The browser did not allow copying to the clipboard.');
    }
  }

  // Always at hand, tokens or not: with a freshly generated one it carries it;
  // without one, a gap and a note saying what to paste.
  let anyCopied = $state(false);
  async function copyAny() {
    try {
      const text = fresh?.token
        ? await setupPrompt(mcpUrl, fresh.token)
        : genericNote() + (await setupPrompt(mcpUrl, ANY_TOKEN));
      await navigator.clipboard.writeText(text);
      anyCopied = true;
      setTimeout(() => (anyCopied = false), 2200);
    } catch {
      error = t('The browser did not allow copying to the clipboard.');
    }
  }

  // ---- the rest ----
  type Status = { key: 'revoked' | 'expired' | 'soon' | 'ok' | 'forever'; text: string };
  function status(tk: AgentToken): Status {
    if (tk.revoked_at) return { key: 'revoked', text: t('revoked {ago}', { ago: ago(tk.revoked_at) }) };
    if (!tk.expires_at) return { key: 'forever', text: t('no expiry') };
    const left = when(tk.expires_at) - Date.now();
    if (left <= 0) return { key: 'expired', text: t('lapsed {ago}', { ago: ago(tk.expires_at) }) };
    const d = Math.ceil(left / 86_400_000);
    return { key: d <= 7 ? 'soon' : 'ok', text: d === 1 ? t('expires in 1 day') : t('expires in {n} days', { n: d }) };
  }

  async function run(p: Promise<unknown>) {
    try {
      await p;
      error = '';
      await load();
    } catch (e) {
      error = (e as Error).message;
    }
  }

  let renaming = $state('');
  let draft = $state('');
  function commitRename(tk: Row) {
    const next = draft.trim();
    renaming = '';
    if (next && next !== tk.name) run(api.renameToken(tk.id, next));
  }

  function act(tk: Row, value: string) {
    if (value === 'rename') {
      renaming = tk.id;
      draft = tk.name;
    } else if (value === 'revoke') {
      doom = {
        title: t('Revoke «{name}»?', { name: tk.name }),
        body: t(
          'The agent using it stops entering the MCP on its next call. It cannot be undone: if it is needed again, a new one is generated.',
        ),
        verb: t('Revoke'),
        go: () => run(api.revokeToken(tk.id)),
      };
    } else if (value.startsWith('extend:')) {
      run(api.extendToken(tk.id, Number(value.slice(7))));
    } else if (value.startsWith('profile:')) {
      run(api.tokenProfile(tk.id, value.slice(8) as TokenProfile));
    }
  }
</script>

<section class="set-section">
  <p class="set-lead">
    {t('Each agent —Claude Code, Codex, Antigravity— enters the MCP with a token of its own and works as you: same rules, and what it writes stays signed with your name. Revoking one does not touch the others or close your session.')}
  </p>

  {#if error}<p class="set-err" role="alert">{error}</p>{/if}

  <!-- Always available: setting up the agent should not depend on having a
       freshly generated token in view. -->
  <div class="set-card connect">
    <Icon of="robot" tint size="2.6rem" />
    <div class="grow">
      <h3>{t('Connect to the Bubble Work MCP server')}</h3>
      <p class="help">{t('Use MCP for routine work. No CLI required.')}</p>
      <p class="help">
        <code>{mcpUrl}</code> · {t('Paste the connection prompt into your agent.')}{fresh?.token ? ' ' + t('It carries the token you just generated.') : ''}
      </p>
    </div>
    <!-- Both faces share one cell, so the button keeps its width while one
         slides out and the other in; the tick draws itself and a ring pulses. -->
    <button class="btn btn-sm preset-filled-primary-500 copy-btn" class:done={anyCopied} onclick={copyAny}>
      <span class="copy-face idle" aria-hidden={anyCopied}><CopyIcon class="size-4" />{t('Copy connection prompt')}</span>
      <span class="copy-face ok" aria-hidden={!anyCopied}>
        <svg class="tick" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.6" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M5 12.5l4.5 4.5L19 7.5" /></svg>
        {t('Copied to the clipboard')}
      </span>
    </button>
    <span class="sr-only" aria-live="polite">{anyCopied ? t('Copied to the clipboard') : ''}</span>
  </div>

  <form class="set-card" onsubmit={create}>
    <h3>{t('Generate a token')}</h3>
    <div class="set-row">
      <input
        class="input grow"
        autocomplete="off" data-1p-ignore data-lpignore="true" data-bwignore data-form-type="other"
        placeholder={t('For which agent? e.g. Claude Code on the laptop')}
        maxlength="80"
        bind:value={name} />
      <span class="expiry"><FilterPick items={EXPIRY.map((x) => ({ value: String(x.days), label: x.label }))} value={String(days)}
        allowEmpty={false} label={t('expiry')} onchange={(v) => (days = Number(v))} /></span>
      <span class="expiry" title={t('Work covers routine MCP tasks. Full adds specialized tools, including pitch drafting. Lean is for limited MCP access.')}><FilterPick items={PROFILES} value={profile}
        allowEmpty={false} label={t('tools')} onchange={(v) => (profile = v as TokenProfile)} /></span>
      <button class="btn btn-sm preset-filled-primary-500" type="submit" disabled={creating || !name.trim()}>
        {#if creating}<Loading compact label={t('Generating token')} />{:else}{t('Generate')}{/if}
      </button>
    </div>
  </form>

  {#if fresh?.token}
    <!-- The only time the token exists outside the server. -->
    <div class="set-card fresh" role="status">
      <h3><Icon of="key" /> «{fresh.name}»</h3>
      <p class="help">
        {t('Copy it now: it is not shown again. The most direct way is to copy the prompt and paste it into your assistant, which sets itself up.')}
      </p>
      <code class="secret">{fresh.token}</code>
      <div class="set-row">
        <button class="btn btn-sm preset-filled-primary-500" onclick={() => copy('prompt')}>
          {copied === 'prompt' ? t('✓ copied') : t('Copy the connection prompt')}
        </button>
        <button class="btn btn-sm preset-tonal-surface" onclick={() => copy('token')}>
          {copied === 'token' ? t('✓ copied') : t('Copy only the token')}
        </button>
        <button class="btn btn-sm preset-tonal-surface ml-auto" onclick={() => (fresh = null)}>{t('I saved it')}</button>
      </div>
      <details class="manual">
        <summary>{t('Or add it by hand in your harness')}</summary>
        <HarnessCommands url={mcpUrl} token={fresh.token} {version} />
      </details>
    </div>
  {/if}

  <div class="set-card">
    <h3>{t('Optional skills and desktop tools')}</h3>
    <p class="help">{t('Install Operator and Grill Me, with optional Lead and Collect skills. Skills teach the workflow; they do not connect your agent to MCP.')}</p>
    <p class="help">{t('Install bw if you want a local checkout. The installer also offers BubbleBar on supported Macs. Both are optional.')}</p>
    <div class="skill-command">
      <pre class="select-all"><code>{skillCommand}</code></pre>
      <button class="btn btn-sm preset-tonal-surface" type="button" onclick={copySkillCommand}
        aria-label={t('Copy skill install command')}>
        <CopyIcon size={16} aria-hidden="true" />
        <span aria-live="polite">{skillCopied ? t('✓ copied') : t('Copy')}</span>
      </button>
    </div>
    <div class="set-row mt-3">
      <a class="btn btn-sm preset-tonal-surface" href="/skill/bubble-work.zip" download="bubble-work.zip">{t('Download Operator ZIP')}</a>
      <a class="btn btn-sm preset-tonal-surface" href="/skill/bubble-work-grill.zip" download="bubble-work-grill.zip">{t('Download Grill Me ZIP')}</a>
      <a class="btn btn-sm preset-tonal-surface" href="/skill/bubble-work-lead.zip" download="bubble-work-lead.zip">{t('Download Lead ZIP')}</a>
      <a class="btn btn-sm preset-tonal-surface" href="/skill/collect.zip" download="collect.zip">{t('Download Collect ZIP')}</a>
    </div>
  </div>

  <div class="set-card">
    <div class="set-row head">
      <h3>{everyone ? t('All tokens') : t('My tokens')}</h3>
      {#if isLead}
        <label class="faint ml-auto text-xs">
          <input type="checkbox" bind:checked={everyone} /> {t("show everyone's")}
        </label>
      {/if}
    </div>

    {#if !loaded}
      <Loading label={t('Reading tokens')} />
    {:else if !shown.length}
      <p class="faint text-sm">
        {t('None yet. An agent connected with your session instead of a token keeps working, but it cannot be revoked on its own: generate one and connect it again.')}
      </p>
    {:else}
      <ul class="list">
        {#each shown as tk (tk.id)}
          {@const st = status(tk)}
          {@const health = agentHealth(tk, releases)}
          {@const brand = tk.client ? brandOf(tk.client) : null}
          {@const role = tk.release_role || (tk.owner === me.id && isLead ? 'planner' : 'operators')}
          <li class="tok" class:dead={st.key === 'revoked' || st.key === 'expired'}>
            <!-- Its face: the client that connected with it (the clientInfo of its
                 initialize), or a key if nobody has connected yet. -->
            {#if brand}
              <ClientLogo {brand} size={32} tip={`${brand.name}${brand.version ? ' ' + brand.version : ''}`} />
            {:else}
              <span class="nokey" role="img" aria-label={t('no agent has connected yet')}><Icon of="key" size="16px" /></span>
            {/if}
            <div class="min-w-0 flex-1">
              {#if renaming === tk.id}
                <input
                  class="input"
                  maxlength="80"
                  bind:value={draft}
                  {@attach (el: HTMLInputElement) => el.focus()}
                  onblur={() => commitRename(tk)}
                  onkeydown={(e) => {
                    if (e.key === 'Enter') commitRename(tk);
                    if (e.key === 'Escape') renaming = '';
                  }} />
              {:else}
                <p class="tname">{tk.name}</p>
              {/if}
              <!-- The token, as a password is shown: the start that identifies it
                   and dots for what the server no longer has. -->
              <p class="meta">
                <span class="secret-mask" aria-label={t('token starting with {prefix}', { prefix: tk.prefix })}>{tk.prefix}<span class="dots" aria-hidden="true">••••••••••</span></span>
                {#if everyone}· {tk.owner === me.id ? t('yours') : tk.ownerName}{/if}
              </p>
              <!-- Below, when: its expiry (or revocation) and its times. -->
              <p class="meta when">
                <!-- A revoked token stays a week and a job deletes it (tokens.go). -->
                <span class="pill {st.key}" title={st.key === 'revoked' ? t('Deletes itself a week after being revoked') : undefined}>{st.text}</span>
                <span class="pill profile" title={PROFILES.find((p) => p.value === (tk.profile || 'lean'))?.label}>{tk.profile === 'full' ? t('full') : tk.profile === 'work' ? t('work') : t('lean')}</span>
                <span>{t('created {ago}', { ago: ago(tk.created) })} · {tk.last_used_at ? t('used {ago}', { ago: ago(tk.last_used_at) }) : t('never used')}</span>
              </p>
            </div>
            {#if health}
              <!-- What the server saw: proof the text arrived, not that it was followed. -->
              <AgentsMdBadge read={tk.release_read} at={tk.release_read_at} {role}
                want={wantedRelease(tk, releases, role)} />
              {#if health.install === 'old'}
                <!-- This measures the connection header, not the live guide. -->
                <Tooltip openDelay={120} closeDelay={60} positioning={{ placement: 'top' }}>
                  <Tooltip.Trigger>
                    {#snippet element(attributes: Record<string, unknown>)}
                      <span class="pill" aria-label={t('old install')} {...attributes}>{t('old install')}</span>
                    {/snippet}
                  </Tooltip.Trigger>
                  <Portal>
                    <Tooltip.Positioner>
                      <Tooltip.Content>
                        <span class="rel-tip">
                          <strong>{t('Previous install')}</strong>
                          <span>{t('installed with')} <b class="ver">{short(tk.connect_version)}</b></span>
                          <span>{t('current version')} <b class="ver">{short(releases?.connect)}</b></span>
                          <span>{t('Copy the current connection prompt to refresh this setup.')}</span>
                        </span>
                      </Tooltip.Content>
                    </Tooltip.Positioner>
                  </Portal>
                </Tooltip>
              {/if}
            {/if}
            {#if st.key !== 'revoked' && tk.owner === me.id}
              <!-- The connection prompt, with a gap for the token: the server does
                   not have it, only its hash. -->
              <button class="btn btn-sm preset-tonal-surface copy-prompt" onclick={() => copyRow(tk)}
                title={t('Copies the connection prompt; you paste the token (it starts with {prefix})', { prefix: tk.prefix })}>
                {rowCopied === tk.id ? t('✓ copied') : t('Copy prompt')}
              </button>
            {/if}
            {#if st.key !== 'revoked'}
              <Menu onSelect={(e: { value: string }) => act(tk, e.value)}>
                <Menu.Trigger class="token-actions" aria-label={t('actions of {name}', { name: tk.name })}>⋯</Menu.Trigger>
                <Portal>
                  <Menu.Positioner>
                    <Menu.Content>
                      {#if tk.owner === me.id}
                        <Menu.Item value="extend:30"><Menu.ItemText>{t('Extend 30 days')}</Menu.ItemText></Menu.Item>
                        <Menu.Item value="extend:90"><Menu.ItemText>{t('Extend 90 days')}</Menu.ItemText></Menu.Item>
                        <Menu.Item value="extend:365"><Menu.ItemText>{t('Extend 1 year')}</Menu.ItemText></Menu.Item>
                        <Menu.Item value="extend:0"><Menu.ItemText>{t('Remove the expiry')}</Menu.ItemText></Menu.Item>
                        <Menu.Separator />
                        <Menu.Item value="rename"><Menu.ItemText>{t('Rename')}</Menu.ItemText></Menu.Item>
                      {/if}
                      {#if tk.owner === me.id || isLead}
                        {#each PROFILES.filter((p) => p.value !== (tk.profile || 'lean')) as p (p.value)}
                          <Menu.Item value={'profile:' + p.value}><Menu.ItemText>{p.label}</Menu.ItemText></Menu.Item>
                        {/each}
                        <Menu.Separator />
                      {/if}
                      <Menu.Item value="revoke"><Menu.ItemText><span class="danger">{t('Revoke')}</span></Menu.ItemText></Menu.Item>
                    </Menu.Content>
                  </Menu.Positioner>
                </Portal>
              </Menu>
            {/if}
          </li>
        {/each}
      </ul>
    {/if}
  </div>
  <!-- Connecting by hand, without pasting a prompt into the assistant. -->
  <div class="set-card">
    <h3>{t('Commands per harness')}</h3>
    <p class="help">
      {t('To add the server yourself. Replace')} <code>{ANY_TOKEN}</code> {t('with a token of yours; when you generate a new one, they show up above with it.')}
    </p>
    <HarnessCommands url={mcpUrl} token={ANY_TOKEN} {version} />
  </div>
</section>

<Confirm bind:ask={doom} />

<style>
  .skill-command {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto;
    align-items: center;
    gap: 0.75rem;
    min-height: 3.5rem;
    padding: 0.65rem 0.75rem 0.65rem 1rem;
    border-radius: 0.75rem;
    background: var(--hover);
  }
  .skill-command pre { margin: 0; padding: 0; overflow-x: auto; background: transparent; }
  .skill-command code { padding: 0; background: transparent; }
  .skill-command button { white-space: nowrap; }

  /* ---- the copy button's confirmation ---- */
  .copy-btn { position: relative; display: inline-grid; overflow: hidden; isolation: isolate; transition: background-color 0.3s ease, transform 0.15s ease; }
  .copy-btn:active { transform: scale(0.97); }
  .copy-face {
    grid-area: 1 / 1;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    gap: 0.45rem;
    transition: transform 0.38s cubic-bezier(0.2, 0.9, 0.25, 1.2), opacity 0.25s ease;
  }
  .copy-face.ok { transform: translateY(120%); opacity: 0; }
  .copy-btn.done { background-color: var(--color-success-500) !important; }
  .copy-btn.done .idle { transform: translateY(-120%); opacity: 0; }
  .copy-btn.done .ok { transform: none; opacity: 1; }
  .tick { width: 1.05em; height: 1.05em; }
  .tick path { stroke-dasharray: 24; stroke-dashoffset: 24; }
  .copy-btn.done .tick path { animation: tick-draw 0.42s 0.12s ease-out forwards; }
  /* The ring is the button's own shadow: an overlay inside it would be cut
     by the `overflow` that clips the sliding faces. */
  .copy-btn.done { animation: copy-ring 0.75s ease-out; }
  @keyframes tick-draw { to { stroke-dashoffset: 0; } }
  @keyframes copy-ring {
    0% { box-shadow: 0 0 0 0 color-mix(in oklab, var(--color-success-500) 65%, transparent); }
    100% { box-shadow: 0 0 0 14px color-mix(in oklab, var(--color-success-500) 0%, transparent); }
  }
  @media (prefers-reduced-motion: reduce) {
    .copy-face, .copy-btn { transition: opacity 0.2s ease, background-color 0.2s ease; }
    .copy-face.ok, .copy-btn.done .idle { transform: none; }
    .copy-btn.done .tick path { animation: none; stroke-dashoffset: 0; }
    .copy-btn.done { animation: none; }
  }
  .grow { flex: 1; min-width: 14rem; }
  .connect { display: flex; flex-wrap: wrap; align-items: center; gap: 0.9rem; }
  .connect h3 { margin: 0 0 0.2rem; }
  .connect .help { margin: 0; }
  .help { margin: 0 0 0.6rem; color: var(--faint); font-size: 0.88rem; line-height: 1.45; }
  /* The freshly generated token is highlighted (it is shown once): a soft background. */
  .fresh { padding: 1rem !important; border-radius: 12px; background: color-mix(in oklab, var(--accent) 10%, transparent) !important; }
  .secret {
    display: block;
    margin: 0 0 0.75rem;
    padding: 0.5rem 0.7rem;
    overflow-x: auto;
    border-radius: 8px;
    background: var(--hover);
    font-size: 0.88rem;
    white-space: nowrap;
    user-select: all;
  }
  .head h3 { margin: 0; }
  .list { margin: 0.6rem 0 0; padding: 0; list-style: none; }
  .tok {
    display: flex;
    align-items: center;
    gap: 0.75rem;
    padding: 0.6rem 0;
    border-top: 1px solid var(--line);
  }
  .tok.dead { opacity: 0.55; }
  /* On a phone a token is a card: its face and name on top, what it is and
     what to do with it on a row of their own under the name. */
  @media (max-width: 720px) {
    .tok { flex-wrap: wrap; align-items: flex-start; row-gap: 0.5rem; padding: 0.8rem 0; }
    .tok > .flex-1 { flex: 1 1 calc(100% - 32px - 0.75rem); }
    .tok > :global(.flex-1 + *) { margin-left: calc(32px + 0.75rem); }
    .tok > :global(.token-actions) { margin-left: auto; }
  }
  .nokey { display: inline-grid; flex: none; place-content: center; width: 32px; height: 32px; border-radius: 9px; border: 1px dashed var(--line); color: var(--muted); }
  .tname { margin: 0; font-size: 0.98rem; font-weight: 600; }
  .meta { margin: 0.1rem 0 0; color: var(--faint); font-size: 0.82rem; }
  .meta.when { display: flex; flex-wrap: wrap; align-items: center; gap: 0.45rem; margin-top: 0.3rem; }
  /* The token: the prefix and dots, monospaced and without a box. */
  .secret-mask { font-family: var(--font-mono, ui-monospace, SFMono-Regular, Menlo, monospace); font-size: 0.8rem; color: var(--muted); }
  .secret-mask .dots { margin-left: 0.1em; letter-spacing: -0.12em; opacity: 0.7; }
  /* `pill`, not `badge`: Skeleton has a `badge` utility forcing ~0.6rem and
     bold, which won over this. Same measures as AgentsMdBadge. */
  .pill {
    flex: none;
    display: inline-flex;
    align-items: center;
    padding: 0.15rem 0.55rem;
    border-radius: 999px;
    background: var(--hover);
    color: var(--muted);
    font-size: 0.8rem;
    line-height: 1.35;
    white-space: nowrap;
  }
  .pill.profile { font-variant: small-caps; letter-spacing: 0.03em; }
  .pill.soon { background: color-mix(in oklab, var(--color-warning-500) 20%, transparent); color: var(--text); }
  .pill.expired,
  .pill.revoked { background: color-mix(in oklab, var(--color-error-500) 14%, transparent); }
  /* On a component (Menu.Trigger), so global: a name no other screen uses. */
  :global(.token-actions) {
    flex: none;
    width: 28px;
    height: 28px;
    border-radius: 7px;
    color: var(--muted);
  }
  :global(.token-actions:hover) { background: var(--hover); color: var(--text); }
  .danger { color: var(--color-error-500); }
  .expiry { width: 10rem; flex: none; }
  .copy-prompt { flex: none; }
  .manual { margin-top: 0.9rem; }
  .manual summary { cursor: pointer; font-size: 0.9rem; font-weight: 600; color: var(--muted); }
  .manual[open] summary { margin-bottom: 0.75rem; }
</style>
