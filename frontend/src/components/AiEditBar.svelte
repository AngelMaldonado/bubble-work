<script lang="ts" module>
  /** A proposal: the text it started from, the text after the edit, and what
   *  the model says it did. */
  export type AiProposal = { before: string; after: string; message: string };
</script>

<script lang="ts">
  /**
   * "Edit with AI", under a Markdown editor, Notion style: a one-line
   * request. While the model works the bar says so; when it is done the bar
   * says what it did, the cursor is back in it (to ask for more on top of the
   * proposal), and two buttons revert or apply. The host shows the proposal
   * against its text (InlineDiff) while there is one, and applies it through
   * its own save: the same as if the person had typed it.
   *
   * A selection, when there is one, is what gets edited; otherwise the whole
   * text. Enter sends; Escape reverts.
   */
  import ArrowUpIcon from '@lucide/svelte/icons/arrow-up';
  import CheckIcon from '@lucide/svelte/icons/check';
  import LoaderIcon from '@lucide/svelte/icons/loader-circle';
  import SparklesIcon from '@lucide/svelte/icons/sparkles';
  import UndoIcon from '@lucide/svelte/icons/undo-2';
  import { tick } from 'svelte';
  import { api } from '../lib/api';
  import { t } from '../lib/i18n';

  let {
    text,
    selection,
    what = '',
    proposal = $bindable(null),
    onapply,
  }: {
    /** the text as it is now */
    text: () => string;
    /** the selected range, if any (offsets in the text) */
    selection?: () => { from: number; to: number } | null;
    /** what the text is, for the model ("a thread's document"…) */
    what?: string;
    proposal?: AiProposal | null;
    /** put the edited text in place and save it as the host saves */
    onapply: (markdown: string) => void | Promise<void>;
  } = $props();

  let prompt = $state('');
  let working = $state(false);
  let error = $state('');
  let input = $state<HTMLInputElement | null>(null);

  const refocus = () => tick().then(() => input?.focus());

  async function send(e?: SubmitEvent) {
    e?.preventDefault();
    const instruction = prompt.trim();
    if (!instruction || working) return;
    // A second request works on top of the proposal; the first, on the text
    // (or what is selected of it).
    const before = proposal?.before ?? text();
    const base = proposal?.after ?? before;
    const sel = proposal ? null : (selection?.() ?? null);
    working = true;
    error = '';
    try {
      const r = await api.aiEdit({
        markdown: base,
        instruction,
        what,
        ...(sel && sel.from < sel.to ? { from: sel.from, to: sel.to } : {}),
      });
      proposal = { before, after: r.markdown, message: r.message };
      prompt = '';
    } catch (err) {
      error = (err as Error).message;
    } finally {
      working = false;
      refocus();
    }
  }

  function revert() {
    proposal = null;
    error = '';
    refocus();
  }

  async function apply() {
    if (!proposal) return;
    const next = proposal.after;
    working = true;
    try {
      await onapply(next);
      proposal = null;
    } catch (err) {
      error = (err as Error).message;
    } finally {
      working = false;
      refocus();
    }
  }

  const unchanged = $derived(!!proposal && proposal.after === proposal.before);
</script>

<form class="ai-bar" class:working class:proposed={!!proposal} onsubmit={send}>
  <span class="face" aria-hidden="true">
    {#if working}<LoaderIcon class="size-4 spin" />{:else}<SparklesIcon class="size-4" />{/if}
  </span>
  <input
    bind:this={input}
    bind:value={prompt}
    disabled={working}
    aria-label={t('Edit with AI')}
    placeholder={working
      ? t('Working…')
      : proposal
        ? proposal.message || (unchanged ? t('Nothing to change.') : t('Done.'))
        : t('Edit with AI')}
    onkeydown={(e) => {
      if (e.key === 'Escape' && proposal) {
        e.preventDefault();
        e.stopPropagation();
        revert();
      }
    }} />
  {#if proposal && !working}
    <button type="button" class="act" title={t('Revert')} aria-label={t('Revert')} onclick={revert}><UndoIcon class="size-4" /></button>
    <button type="button" class="act apply" title={t('Apply')} aria-label={t('Apply')} disabled={unchanged} onclick={apply}><CheckIcon class="size-4" /></button>
  {/if}
  {#if prompt.trim() && !working}
    <button type="submit" class="act send" aria-label={t('Send')}><ArrowUpIcon class="size-4" /></button>
  {/if}
</form>
{#if error}<p class="ai-err" role="alert">{error}</p>{/if}

<style>
  .ai-bar {
    display: flex; align-items: center; gap: 0.5rem; padding: 0.4rem 0.45rem 0.4rem 0.6rem;
    border: 1px solid var(--line); border-radius: 14px; background: var(--surface-solid);
    box-shadow: 0 10px 28px -16px rgb(0 0 0 / 0.55);
  }
  .ai-bar:focus-within { border-color: color-mix(in oklab, var(--accent) 45%, var(--line)); }
  .face { display: grid; place-items: center; flex: none; width: 1.7rem; height: 1.7rem; border-radius: 999px; background: var(--hover); color: var(--accent); }
  .working .face { color: var(--muted); background: transparent; }
  input { flex: 1; min-width: 0; padding: 0.3rem 0; border: 0; background: transparent; color: var(--text); font-size: 0.92rem; outline: none; }
  input::placeholder { color: var(--muted); }
  .proposed input::placeholder { color: var(--text); }
  input:disabled { cursor: progress; }
  .act { display: grid; place-items: center; flex: none; width: 1.8rem; height: 1.8rem; border: 0; border-radius: 8px; background: var(--hover); color: var(--text); cursor: pointer; transition: background 0.12s ease, transform 0.12s ease; }
  .act:hover:not(:disabled) { transform: translateY(-1px); background: color-mix(in oklab, var(--text) 14%, transparent); }
  .act:disabled { opacity: 0.4; cursor: default; }
  .act.apply { background: color-mix(in oklab, var(--accent) 22%, transparent); color: var(--accent); }
  .act.send { border-radius: 999px; background: var(--accent); color: var(--color-primary-contrast-500, white); }
  :global(.spin) { animation: ai-spin 0.9s linear infinite; }
  @keyframes ai-spin { to { transform: rotate(360deg); } }
  .ai-err { margin: 0.35rem 0.2rem 0; font-size: 0.8rem; color: var(--color-error-500, #c33); }
  @media (prefers-reduced-motion: reduce) { :global(.spin) { animation: none; } }
</style>
