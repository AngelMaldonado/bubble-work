<script lang="ts">
  import { api, type Lifecycle } from '../lib/api';
  import { bandFace, bandName } from '../lib/bands';
  import { t } from '../lib/i18n';
  import {
    ALL_PUBLIC_BANDS,
    publicBoardCurl,
    toggleBand,
    toggleExcluded,
    type PublicBoardConfig,
    type PublicBoardPatch,
  } from '../lib/publicBoard';
  import { ago } from '../lib/when';
  import Confirm, { type Doom } from './Confirm.svelte';

  let { team, teamName }: { team: string; teamName: string } = $props();

  let cfg = $state<PublicBoardConfig | null>(null);
  let revealedToken = $state('');
  let revealedViewUrl = $state('');
  let loading = $state(true);
  let busy = $state(false);
  let error = $state('');
  let copied = $state('');
  let doom = $state<Doom>(null);

  async function load() {
    loading = true;
    try {
      cfg = await api.publicBoard(team);
      error = '';
    } catch (e) {
      error = (e as Error).message;
    } finally {
      loading = false;
    }
  }
  load();

  async function save(patch: PublicBoardPatch) {
    busy = true;
    error = '';
    try {
      const next = await api.savePublicBoard(team, patch);
      cfg = next;
      if (next.token) {
        revealedToken = next.token;
        revealedViewUrl = next.public_view_url ?? '';
      }
    } catch (e) {
      error = (e as Error).message;
    } finally {
      busy = false;
    }
  }

  function askRotate() {
    doom = {
      title: t('Rotate the public board token for «{team}»?', { team: teamName }),
      body: t('The previous token and standalone public link stop working immediately.'),
      verb: t('Rotate token'),
      go: async () => {
        busy = true;
        error = '';
        try {
          const next = await api.rotatePublicBoard(team);
          cfg = next;
          revealedToken = next.token ?? '';
          revealedViewUrl = next.public_view_url ?? '';
        } catch (e) {
          error = (e as Error).message;
        } finally {
          busy = false;
        }
      },
    };
  }

  async function copy(key: string, text: string) {
    try {
      await navigator.clipboard.writeText(text);
      copied = key;
      setTimeout(() => {
        if (copied === key) copied = '';
      }, 1800);
    } catch {
      // Clipboard unavailable outside secure contexts.
    }
  }

  function toggleOneBand(b: Lifecycle) {
    if (!cfg) return;
    void save({ bands: toggleBand(cfg.bands, b) });
  }

  function toggleOneWorkspace(id: string) {
    if (!cfg) return;
    void save({ excluded_workspaces: toggleExcluded(cfg.excluded_workspaces, id) });
  }
</script>

<div class="pub-cfg">
  <div class="pub-cfg-head">
    <h4 class="block-title">{t('Public board')}</h4>
    {#if cfg}
      <span class="pub-count">
        {cfg.matching_count === 1
          ? t('1 project')
          : t('{n} projects', { n: cfg.matching_count })}
      </span>
    {/if}
  </div>
  <p class="faint text-sm">
    {t('Read-only feed of this team’s active projects for displays or external widgets, with a standalone public view enabled by default.')}
  </p>

  {#if error}
    <p class="err text-sm">{error}</p>
  {/if}

  {#if loading && !cfg}
    <p class="faint text-sm">{t('Loading public board settings…')}</p>
  {:else if cfg}
    <div class="pub-row">
      <span class="label">{t('Status')}</span>
      <span class="seg" role="radiogroup" aria-label={t('Public board status in {team}', { team: teamName })}>
        <button type="button" role="radio" aria-checked={cfg.enabled} class:sel={cfg.enabled} disabled={busy}
          onclick={() => !cfg?.enabled && save({ enabled: true })}>{t('Enabled')}</button>
        <button type="button" role="radio" aria-checked={!cfg.enabled} class:sel={!cfg.enabled} disabled={busy}
          onclick={() => cfg?.enabled && save({ enabled: false })}>{t('Disabled')}</button>
      </span>
    </div>

    {#if cfg.enabled || cfg.has_token}
      <div class="pub-row">
        <span class="label">{t('Standalone public view')}</span>
        <span class="seg" role="radiogroup" aria-label={t('Standalone public view in {team}', { team: teamName })}>
          <button type="button" role="radio" aria-checked={cfg.public_view} class:sel={cfg.public_view} disabled={busy}
            onclick={() => !cfg?.public_view && save({ public_view: true })}>{t('Yes')}</button>
          <button type="button" role="radio" aria-checked={!cfg.public_view} class:sel={!cfg.public_view} disabled={busy}
            onclick={() => cfg?.public_view && save({ public_view: false })}>{t('No')}</button>
        </span>
      </div>

      {#if revealedToken}
        <div class="token-box">
          <p class="text-sm font-semibold">{t('Shown only once — save this token now.')}</p>
          {#if cfg.public_view && revealedViewUrl}
            <div class="token-line">
              <span class="faint text-xs">{t('Standalone view')}</span>
              <code>{revealedViewUrl}</code>
              <div class="token-acts">
                <button type="button" class="btn btn-sm preset-tonal-primary" onclick={() => copy('view', revealedViewUrl)}>
                  {copied === 'view' ? t('Copied') : t('Copy link')}
                </button>
                <a class="btn btn-sm preset-tonal-surface" href={revealedViewUrl} target="_blank" rel="noreferrer">{t('Open')}</a>
              </div>
            </div>
          {/if}
          <div class="token-line">
            <span class="faint text-xs">{t('API token')}</span>
            <code>{revealedToken}</code>
            <div class="token-acts">
              <button type="button" class="btn btn-sm preset-tonal-surface" onclick={() => copy('tok', revealedToken)}>
                {copied === 'tok' ? t('Copied') : t('Copy token')}
              </button>
              <button type="button" class="btn btn-sm preset-tonal-surface" onclick={() => cfg && copy('curl', publicBoardCurl(cfg.endpoint, revealedToken))}>
                {copied === 'curl' ? t('Copied') : t('Copy curl')}
              </button>
            </div>
          </div>
        </div>
      {:else if cfg.has_token}
        <div class="pub-row">
          <span class="label">{t('Token')}</span>
          <code class="prefix">{cfg.token_prefix}…</code>
          {#if cfg.last_used_at}
            <span class="faint text-xs">{t('Last polled {ago}', { ago: ago(cfg.last_used_at) })}</span>
          {/if}
          <button type="button" class="btn btn-sm preset-tonal-surface" disabled={busy} onclick={askRotate}>
            {t('Rotate token')}
          </button>
        </div>
      {/if}

      <div class="pub-row">
        <span class="label">{t('Bands')}</span>
        <div class="chips">
          {#each ALL_PUBLIC_BANDS as b (b)}
            {@const on = cfg.bands.includes(b)}
            <button type="button" class="chip" class:on disabled={busy} aria-pressed={on} onclick={() => toggleOneBand(b)}>
              {bandFace(b)} {bandName(b)}
            </button>
          {/each}
        </div>
      </div>

      <div class="pub-row">
        <span class="label">{t('Display')}</span>
        <div class="chips">
          <button type="button" class="chip" class:on={cfg.include_empty} disabled={busy} aria-pressed={cfg.include_empty}
            onclick={() => cfg && save({ include_empty: !cfg.include_empty })}>{t('Include empty projects')}</button>
          <button type="button" class="chip" class:on={cfg.show_owners} disabled={busy} aria-pressed={cfg.show_owners}
            onclick={() => cfg && save({ show_owners: !cfg.show_owners })}>{t('Show owners')}</button>
          <button type="button" class="chip" class:on={cfg.show_fury} disabled={busy} aria-pressed={cfg.show_fury}
            onclick={() => cfg && save({ show_fury: !cfg.show_fury })}>{t('Show fury')}</button>
        </div>
      </div>

      {#if cfg.workspaces.length > 0}
        <div class="pub-row">
          <span class="label">{t('Hidden projects')}</span>
          <div class="chips">
            {#each cfg.workspaces as ws (ws.id)}
              {@const hidden = cfg.excluded_workspaces.includes(ws.id)}
              <button type="button" class="chip" class:hidden-ws={hidden} disabled={busy} aria-pressed={hidden}
                onclick={() => toggleOneWorkspace(ws.id)}>
                {hidden ? '× ' : ''}{ws.name}
              </button>
            {/each}
          </div>
        </div>
      {/if}
    {/if}
  {/if}
</div>

<Confirm bind:ask={doom} />

<style>
  .pub-cfg {
    display: grid;
    gap: 0.65rem;
    margin-top: var(--section-gap, 1.75rem);
  }
  .pub-cfg-head {
    display: flex;
    align-items: center;
    gap: 0.5rem;
  }
  .pub-cfg-head .block-title {
    margin: 0;
    font-size: 1.05rem;
    font-weight: 700;
  }
  .pub-count {
    padding: 0.05rem 0.5rem;
    border-radius: 999px;
    background: var(--hover);
    color: var(--muted);
    font-size: 0.8rem;
    font-weight: 700;
  }
  .pub-row {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 0.55rem 0.85rem;
  }
  .label {
    font-size: 0.94rem;
    font-weight: 600;
    min-width: 9rem;
  }
  .seg {
    display: inline-flex;
    padding: 2px;
    border-radius: 999px;
    background: var(--line);
  }
  .seg button {
    padding: 0.15rem 0.7rem;
    border-radius: 999px;
    color: var(--muted);
    font-size: 0.84rem;
  }
  .seg button.sel {
    background: var(--surface, #fff);
    color: var(--text);
    font-weight: 700;
    box-shadow: 0 1px 2px rgb(0 0 0 / 0.12);
  }
  .chips {
    display: flex;
    flex-wrap: wrap;
    gap: 0.4rem;
  }
  .chip {
    padding: 0.2rem 0.65rem;
    border-radius: 999px;
    border: 1px solid var(--line);
    background: var(--hover);
    color: var(--muted);
    font-size: 0.84rem;
    font-weight: 600;
  }
  .chip.on {
    background: color-mix(in oklab, var(--accent) 18%, transparent);
    border-color: color-mix(in oklab, var(--accent) 45%, var(--line));
    color: var(--text);
  }
  .chip.hidden-ws {
    background: color-mix(in oklab, #ef4444 14%, transparent);
    border-color: color-mix(in oklab, #ef4444 40%, var(--line));
    color: var(--text);
    text-decoration: line-through;
  }
  .token-box {
    display: grid;
    gap: 0.6rem;
    padding: 0.85rem;
    border-radius: 12px;
    border: 1px solid color-mix(in oklab, var(--accent) 40%, var(--line));
    background: color-mix(in oklab, var(--accent) 8%, transparent);
  }
  .token-line {
    display: grid;
    gap: 0.3rem;
  }
  .token-line code, .prefix {
    padding: 0.3rem 0.55rem;
    border-radius: 8px;
    background: var(--hover);
    font-size: 0.82rem;
    word-break: break-all;
  }
  .token-acts {
    display: flex;
    flex-wrap: wrap;
    gap: 0.4rem;
  }
  .err {
    color: var(--color-error-500, #ef4444);
  }
</style>
