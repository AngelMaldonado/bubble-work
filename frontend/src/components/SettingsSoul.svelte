<script lang="ts">
  // Settings → My user → the Watcher: how it talks to me, my SOUL.md. A style
  // from its catalogue (Hermes Agent's /personality presets, as illustrated
  // tiles), how the chosen one sounds, or my own text instead. It shapes the
  // tone of my wrap-up only: never the facts, nor my fury, nor anyone else's.
  import { Dialog, Portal } from '@skeletonlabs/skeleton-svelte';
  import PencilIcon from '@lucide/svelte/icons/pencil';
  import UndoIcon from '@lucide/svelte/icons/rotate-ccw';
  import Loading from './Loading.svelte';
  import { api, type Soul } from '../lib/api';
  import { t } from '../lib/i18n';
  import MarkdownField from './MarkdownField.svelte';
  import SaveState from './SaveState.svelte';
  import { Autosave } from '../lib/autosave.svelte';
  import { untrack } from 'svelte';

  /** Each tile's hue: its illustration's background. */
  const HUE: Record<string, number> = {
    concise: 25, helpful: 150, technical: 220, creative: 300, teacher: 45, kawaii: 340, catgirl: 280,
    pirate: 15, shakespeare: 265, surfer: 195, noir: 250, uwu: 320, philosopher: 85, hype: 5,
  };

  let souls = $state<Soul[]>([]);
  let fallback = $state('concise');
  let maxChars = $state(2000);
  let style = $state('');
  let soul = $state('');
  let editing = $state<string | null>(null);
  let busy = $state(false);
  let error = $state('');

  Promise.all([api.watcherSouls(), api.prefs()])
    .then(([c, p]) => {
      souls = c.souls;
      fallback = c.default;
      maxChars = c.max_chars;
      style = p.watcher?.style || c.default;
      soul = p.watcher?.soul ?? '';
    })
    .catch((e) => (error = (e as Error).message));

  // SOUL.md saves on its own a moment after typing stops; «Done» saves what is
  // pending and closes. Left as its style's text, it stays on the style.
  let soulEditing = $state(true);
  const soulAuto = new Autosave(async () => {
    const text = (editing ?? '').trim();
    if (!text || text.length > maxChars) return false;
    return save({ style, soul: text === chosen?.text ? '' : text });
  });
  $effect(() => {
    void editing;
    if (untrack(() => editing !== null && (editing.trim() === chosen?.text ? '' : editing.trim()) !== soul)) soulAuto.touch();
  });
  async function doneSoul() {
    await soulAuto.flush();
    editing = null;
  }
  const chosen = $derived(souls.find((s) => s.key === style) ?? souls.find((s) => s.key === fallback));

  async function save(next: { style: string; soul: string }) {
    busy = true;
    error = '';
    try {
      await api.setPrefs({ watcher: next });
      style = next.style;
      soul = next.soul;
      return true;
    } catch (e) {
      error = (e as Error).message;
      return false;
    } finally {
      busy = false;
    }
  }
</script>

<div class="set-card soul">
  <h3>{t('The Watcher')}</h3>
  <p class="help">
    {t('How the Watcher talks to you when it wraps up your work: pick a style or write your own. It changes the tone of your message, never what it says nor your fury. It only applies in teams with the Watcher on.')}
  </p>
  {#if !souls.length}
    {#if error}<p class="set-err" role="alert">{error}</p>{:else}<Loading label={t('Reading the styles')} />{/if}
  {:else}
    <div class="grid" role="radiogroup" aria-label={t('Style')}>
      {#each souls as s (s.key)}
        <button type="button" role="radio" aria-checked={!soul && s.key === style} disabled={busy}
          class="tile" class:on={!soul && s.key === style} class:base={!!soul && s.key === style}
          style="--tone: {HUE[s.key] ?? 220}" title={s.sample} onclick={() => save({ style: s.key, soul: '' })}>
          <span class="art" aria-hidden="true">
            <span class="emoji">{s.emoji}</span>
            <span class="kao">{s.kaomoji}</span>
          </span>
          <span class="name">{s.name}</span>
          <span class="desc">{s.description}</span>
        </button>
      {/each}
    </div>

    <div class="sample">
      <span class="label">{soul ? t('Your own style') : t('This is how {name} sounds', { name: chosen?.name ?? '' })}</span>
      <p class="bubble">{soul ? soul.split('\n')[0] : chosen?.sample}</p>
      <div class="set-row">
        <button class="btn btn-sm preset-tonal-surface" disabled={busy} onclick={() => (editing = soul || chosen?.text || '')}>
          <PencilIcon class="size-4" /> {t('Customize')}
        </button>
        {#if soul}
          <button class="btn btn-sm preset-tonal-surface" disabled={busy} onclick={() => save({ style, soul: '' })}>
            <UndoIcon class="size-4" /> {t('Back to {name}', { name: chosen?.name ?? '' })}
          </button>
        {/if}
      </div>
    </div>
    {#if error}<p class="set-err" role="alert">{error}</p>{/if}
  {/if}
</div>

{#if editing !== null}
  <Dialog open closeOnEscape={false} onOpenChange={(e: { open: boolean }) => { if (!e.open) void doneSoul(); }}>
    <Portal>
      <Dialog.Backdrop class="scrim" style="z-index: var(--z-drawer-scrim)" />
      <Dialog.Positioner class="fixed inset-0 flex items-center justify-center p-4" style="z-index: var(--z-drawer)">
        <Dialog.Content class="card bg-surface-100-900 soul-dialog shadow-xl">
          <Dialog.Title class="soul-title">SOUL.md</Dialog.Title>
          <Dialog.Description class="faint text-sm">
            {t('Who the Watcher is when it talks to you and how it sounds: tone, what to avoid and, better still, an example. What it says comes from your work, not from here.')}
          </Dialog.Description>
          <div class="md"><MarkdownField bind:value={editing} bind:editing={soulEditing} modes={false} minHeight="16rem"
            aiWhat="a person's SOUL.md: how the Watcher talks to them" render={(md) => api.renderMarkdown(md)} /></div>
          <p class="faint text-sm">{t('{n} of {max} characters', { n: editing.length, max: maxChars })}</p>
          <footer class="set-row">
            <span class="ml-auto"><SaveState state={soulAuto.state} /></span>
            <button class="btn btn-sm preset-filled-primary-500" disabled={busy} onclick={doneSoul}>{t('Done')}</button>
          </footer>
        </Dialog.Content>
      </Dialog.Positioner>
    </Portal>
  </Dialog>
{/if}

<style>
  .soul { display: grid; gap: 0.8rem; }
  .help { margin: 0; color: var(--faint); font-size: 0.88rem; line-height: 1.45; }
  .grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(8.5rem, 1fr)); gap: 0.6rem; }
  .tile {
    display: grid; justify-items: center; gap: 0.25rem; padding: 0.7rem 0.5rem 0.75rem;
    border: 1px solid var(--line); border-radius: 14px; background: var(--surface);
    text-align: center; color: inherit; cursor: pointer;
    transition: transform 0.15s ease, border-color 0.15s ease, box-shadow 0.15s ease;
  }
  .tile:hover:not(:disabled) { transform: translateY(-2px); border-color: color-mix(in oklab, var(--accent) 45%, var(--line)); }
  .tile.on { border-color: var(--accent); box-shadow: 0 0 0 2px color-mix(in oklab, var(--accent) 35%, transparent); }
  .tile.base { border-style: dashed; border-color: var(--accent); }
  .art {
    display: grid; place-items: center; width: 3.6rem; height: 3.6rem; border-radius: 999px;
    background: oklch(0.9 0.07 var(--tone)); position: relative;
  }
  :global([data-mode='dark']) .art { background: oklch(0.38 0.08 var(--tone)); }
  .emoji { font-size: 1.7rem; line-height: 1; }
  .kao { position: absolute; bottom: -0.55rem; padding: 0 0.35rem; border-radius: 999px; background: var(--surface-solid); border: 1px solid var(--line); font-size: 0.62rem; white-space: nowrap; color: var(--muted); }
  .name { margin-top: 0.45rem; font-weight: 700; font-size: 0.95rem; }
  .desc { color: var(--muted); font-size: 0.8rem; line-height: 1.3; }
  .sample { display: grid; gap: 0.45rem; }
  .label { font-size: 0.82rem; font-weight: 600; color: var(--muted); }
  .bubble {
    margin: 0; padding: 0.6rem 0.85rem; max-width: 36rem; border-radius: 14px 14px 14px 4px;
    background: color-mix(in oklab, var(--accent) 12%, var(--surface-solid)); font-size: 0.95rem;
  }
  :global(.soul-dialog) { display: grid; gap: 0.7rem; width: min(44rem, 100%); padding: 1.1rem 1.25rem; }
  :global(.soul-title) { margin: 0; font-family: var(--font-display); font-size: 1.6rem; font-weight: 400; }
  .md { width: 100%; display: flex; flex-direction: column; }
  .md:focus { outline: none; border-color: color-mix(in oklab, var(--accent) 55%, var(--line)); }
  .faint { color: var(--muted); }
</style>
