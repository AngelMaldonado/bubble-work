<script lang="ts">
  import Loading from './Loading.svelte';
  import FormatBar from './FormatBar.svelte';
  // A markdown field that shows the DOCUMENT by default and the source when you
  // ask for it.
  //
  // Preview first is the point: a description is written once and read many
  // times, so the resting state is the reading state. Clicking the preview
  // starts editing, which is the gesture people already expect from a note.
  //
  // The HTML is not produced here. Rendering markdown is the server's job in
  // this system — one renderer, so every surface shows the identical thing —
  // and this component takes a `render` function so the real app can hand it the
  // server and a mock can hand it something local. Two renderers agree until
  // they do not.
  import Prose from './Prose.svelte';
  import { untrack } from 'svelte';
  import type { MarkdownEditor } from '../lib/editor';
  import SlashMenu from './SlashMenu.svelte';
  import { SlashMenu as SlashMenuState } from '../lib/slashmenu.svelte';
  import { vimPref } from '../lib/vim.svelte';
  import { droppedFile, insertAttachment, pastedImage } from '../lib/attach';
  import { annotate } from '../lib/annotate';
  import { fit, overText } from '../lib/limits.svelte';
  import { i18n, t } from '../lib/i18n';
  import AiEditBar, { type AiProposal } from './AiEditBar.svelte';
  import InlineDiff from './InlineDiff.svelte';
  import { ai, checkAi } from '../lib/aiReady.svelte';

  let {
    value = $bindable(''),
    editing = $bindable(false),
    placeholder = t('Write in markdown…'),
    minHeight = '9rem',
    /** hide the built-in switch, for a caller that drives editing from its own
        section header — the way a card's "Edit" button does */
    chrome = true,
    render,
    onattach,
    limit = '',
    fill = false,
    aiWhat = '',
    modes = true,
    ai: aiOn = true,
  }: {
    /** offer the rendered/markdown switch; false where the host has its own
     *  tabs (the vim button stays) */
    modes?: boolean;
    /** the "Edit with AI" bar; false where the host draws its own */
    ai?: boolean;
    /** what this text is, for "Edit with AI" ("a module's description"…) */
    aiWhat?: string;
    value?: string;
    editing?: boolean;
    placeholder?: string;
    minHeight?: string;
    chrome?: boolean;
    /** markdown → html. The server in the real app; anything in a mock. */
    render?: (md: string) => string | Promise<string>;
    /** store a pasted or dropped image and say how to cite it. The caller
     *  decides, because it knows whose writing this is: a workspace has
     *  `assets/`, an inbox note does not. Without this, pasting an image does
     *  what the browser would do — nothing. */
    onattach?: (file: File) => Promise<{ path: string } | null | void>;
    /** `collection.field` where this is stored, to know its limit (see
     *  `lib/limits`). Past it the server refuses the whole write: warn here,
     *  while typing, instead of with a save that never happens. */
    limit?: string;
    /** fill the whole height its container gives (a column flex) instead of
     *  `minHeight`. For a panel where the field IS what there is. */
    fill?: boolean;
  } = $props();

  const room = $derived(limit ? fit(limit, value) : null);

  // Edit with AI, while writing in markdown: the proposal shows against the
  // text in the editor's place (the editor stays mounted, with its undo), and
  // applying it is as if it had been typed: the host saves it as it saves
  // what is typed.
  checkAi();
  let aiProposal = $state<AiProposal | null>(null);
  // While a proposal stands, the switch shows it rendered or as Markdown
  // without leaving the editor (leaving would drop it).
  let aiView = $state<'rendered' | 'source'>('source');
  $effect(() => {
    if (!aiProposal) untrack(() => (aiView = 'source'));
  });
  function applyAi(md: string) {
    editor?.setDoc(md);
    value = md;
  }
  $effect(() => {
    if (!editing) untrack(() => (aiProposal = null));
  });

  let attaching = $state(false);
  async function attach(file: File | null) {
    if (!file || !onattach || attaching) return;
    attaching = true;
    try {
      const next = await insertAttachment(editor, file, onattach);
      if (next !== null) value = next;
    } finally {
      attaching = false;
    }
  }
  let html = $state('');

  // The slash menu, at the caret. Same class and same list as the thread's
  // editor uses — one catalogue of blocks, not two that drift.
  const slash = new SlashMenuState();
  let editor = $state<MarkdownEditor | null>(null);
  let fieldEl = $state<HTMLElement | null>(null);

  $effect(() => {
    const md = value;
    if (editing || !render) return;
    Promise.resolve(render(md)).then((out) => (html = out));
  });

  function mount(el: HTMLElement) {
    // Read synchronously so toggling vim rebuilds the editor; `value` untracked
    // so typing does not.
    const useVim = vimPref.on;
    const doc = untrack(() => value);
    let live = true;
    let made: MarkdownEditor | null = null;
    import('../lib/editor').then(({ createMarkdownEditor }) =>
      createMarkdownEditor({
        parent: el,
        doc,
        dark: document.documentElement.getAttribute('data-mode') === 'dark',
        vim: useVim,
        placeholder,
        onChange: (next) => {
          value = next;
          slash.detect(made, next);
        },
        onKey: (key) => slash.key(key, made, untrack(() => value)),
        onSave: () => (editing = false),
        onEscape: () => (editing = false),
        onBlur: () => {},
      }),
    ).then((m) => {
      if (!live) return m.destroy();
      made = m;
      editor = m;
      m.focus();
    });
    return () => {
      live = false;
      slash.open = null;
      if (editor === made) editor = null;
      made?.destroy();
    };
  }
</script>

<div class="field" class:fill style="--min: {minHeight}">
  {#if chrome}
  <div class="bar">
    {#if modes}
    <div class="seg" role="group" aria-label={t('mode')}>
      {#if aiProposal}
        <button class:on={aiView === 'rendered'} aria-pressed={aiView === 'rendered'} onclick={() => (aiView = 'rendered')}>
          {t('rendered')}
        </button>
        <button class:on={aiView === 'source'} aria-pressed={aiView === 'source'} onclick={() => (aiView = 'source')}>
          markdown
        </button>
      {:else}
        <button class:on={!editing} aria-pressed={!editing} onclick={() => (editing = false)}>
          {t('rendered')}
        </button>
        <button class:on={editing} aria-pressed={editing} onclick={() => (editing = true)}>
          markdown
        </button>
      {/if}
    </div>
    {/if}
    {#if editing}
      <button
        class="vim"
        class:on={vimPref.on}
        aria-pressed={vimPref.on}
        title={t('vim keys')}
        onclick={() => vimPref.toggle()}>vim</button>
    {/if}
  </div>
  {/if}

  {#if editing}
    <!-- No key handling here. Stopping Escape on the way up never kept it from
         the dialog — Zag listens on the DOCUMENT, which runs first — and a
         listener sitting between the editor and the page is exactly the kind of
         thing that swallows a key nobody meant it to. Whoever HOSTS this field
         turns `closeOnEscape` off while it is being written in. -->
    <!-- The menu is positioned against the EDITOR's rectangle, because that is
         what the caret's coordinates are relative to. Against the whole field
         it would be off by the toolbar above it. -->
    <!-- `role="group"`: the box receives pastes and drops, and CodeMirror puts
         its own `textbox` inside. Same arrangement as a thread's editor, for the
         same reason: an image is pasted over what is being written. -->
    {#if aiProposal}
      <div class="ai-diff"><InlineDiff before={aiProposal.before} after={aiProposal.after} mode={aiView} {render} /></div>
    {/if}
    <div
      class="editor-wrap"
      class:attaching
      style:display={aiProposal ? 'none' : undefined}
      role="group"
      onpastecapture={(e) => {
        // In CAPTURE, before CodeMirror: in the bubble phase the editor had
        // already pasted the clipboard text — and when the image comes as a
        // base64 URL, that is the whole image written into the markdown.
        const f = onattach ? pastedImage(e) : null;
        if (f) {
          e.preventDefault();
          e.stopPropagation();
          // Pasted after annotating it, or not at all if cancelled.
          annotate(f).then((out) => out && attach(out));
        }
      }}
      ondragover={(e) => onattach && e.preventDefault()}
      ondrop={(e) => {
        const f = droppedFile(e);
        if (f && onattach) {
          e.preventDefault();
          // Only an image goes through the annotate modal. A PDF is not
          // annotated or cropped: it is uploaded as is and linked.
          if (f.type.startsWith('image/')) annotate(f).then((out) => out && attach(out));
          else attach(f);
        }
      }}>
      <FormatBar {editor} />
      <div class="editor" bind:this={fieldEl} {@attach mount}></div>
      {#if attaching}<span class="uploading"><Loading compact label={t('Uploading file')} /></span>{/if}

      <SlashMenu menu={slash} field={fieldEl} onpick={(c) => slash.run(editor, value, c)} />
    </div>
    {#if ai.ready && aiOn}
      <AiEditBar text={() => editor?.value() ?? value} selection={() => editor?.selection() ?? null} what={aiWhat}
        bind:proposal={aiProposal} onapply={applyAi} />
    {/if}
  {:else if value.trim()}
    <!-- svelte-ignore a11y_click_events_have_key_events -->
    <!-- svelte-ignore a11y_no_static_element_interactions -->
    <div class="preview" ondblclick={() => (editing = true)} title={t('double-click to edit')}>
      <Prose {html} compact />
    </div>
  {:else}
    <button class="empty" onclick={() => (editing = true)}>{placeholder}</button>
  {/if}

  <!-- Below the field and in both modes: what does not fit still does not fit
       when editing stops, and that is when it matters most to know. -->
  {#if room?.over}
    <p class="room over" role="alert">{overText(room)}</p>
  {:else if room?.near && editing}
    <p class="room">{t('{used} / {max} characters', { used: room.used.toLocaleString(i18n.lang), max: room.max.toLocaleString(i18n.lang) })}</p>
  {/if}
</div>

<style>
  .field { display: flex; flex-direction: column; gap: 0.35rem; }
  .ai-diff { min-height: var(--min); padding: 0.4rem 0.8rem; border: 1px solid var(--line); border-radius: 10px; background: var(--surface); }
  /* Only a positioning box: it takes the editor's place in the column and the
     editor fills it, so the menu's coordinates and the editor's rectangle are
     the same rectangle. */
  .editor-wrap { position: relative; display: flex; flex-direction: column; }
  .bar { display: flex; align-items: center; gap: 0.4rem; }
  .seg {
    display: inline-flex;
    padding: 2px;
    border: 1px solid var(--line);
    border-radius: 9px;
    background: var(--surface);
  }
  .seg button {
    padding: 0.15rem 0.5rem;
    border-radius: 7px;
    color: var(--faint);
    font-size: 0.72rem;
  }
  .seg button.on { background: var(--hover); color: var(--text); font-weight: 600; }
  .vim {
    padding: 0.12rem 0.45rem;
    border: 1px solid var(--line);
    border-radius: 7px;
    color: var(--faint);
    font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
    font-size: 0.7rem;
  }
  .vim.on { color: var(--accent); border-color: color-mix(in oklab, var(--accent) 45%, transparent); }

  .editor,
  .preview,
  .empty {
    min-height: var(--min);
    border: 1px solid var(--line);
    border-radius: 10px;
    background: var(--surface);
  }
  /* A DEFINITE height, not a minimum.
     With a minimum the box is as tall as its content, and CodeMirror's panels —
     vim's `--INSERT--` among them — sit right after the last line, which put a
     status bar through the middle of the editor and across the slash menu. A
     definite height lets the editor fill it and the panel land at the bottom,
     which is where it is in a thread and where a status bar belongs. */
  /* `isolation`: CodeMirror's layers (panels 300, gutters 200) count only
     inside the editor, not against the page's modals. */
  .editor { height: var(--min); overflow: hidden; isolation: isolate; }
  .editor :global(.cm-editor) { height: 100%; }

  /* The same status bar the thread's editor has. */
  .editor :global(.cm-vim-panel) {
    padding: 0.2rem 0.6rem;
    border-top: 1px solid var(--line);
    background: var(--surface);
    color: var(--muted);
    font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
    font-size: 0.78rem;
  }
  .editor :global(.cm-vim-panel input) { color: var(--text); background: transparent; }
  .preview {
    padding: 0.6rem 0.8rem;
    overflow: auto;
    /* Reading room. The cap is what stops a long document from pushing the rest
       of a dialog off the screen; it was 40vh, which on a laptop is about eight
       lines. */
    max-height: 60vh;
  }
  .empty {
    display: flex;
    align-items: flex-start;
    padding: 0.6rem 0.8rem;
    color: var(--faint);
    font-size: 0.85rem;
    text-align: left;
  }
  .empty:hover { background: var(--hover); }

  /* The container's full height: the editor and the rendered view stretch to
     the bottom and scroll inside, without the rendered view's 60vh cap. */
  .field.fill { flex: 1 1 auto; min-height: 0; }
  .fill .editor-wrap { flex: 1 1 auto; min-height: 0; }
  .fill .editor { flex: 1 1 auto; height: auto; min-height: 0; }
  .fill .preview,
  .fill .empty { flex: 1 1 auto; min-height: 0; max-height: none; }

  .uploading {
    position: absolute;
    right: 0.5rem;
    bottom: 0.4rem;
    padding: 0.1rem 0.45rem;
    border-radius: 999px;
    background: var(--hover);
    color: var(--faint);
    font-size: 0.7rem;
  }
  .editor-wrap.attaching .editor { opacity: 0.85; }
  .room {
    margin: 0;
    font-size: 0.75rem;
    color: var(--muted);
  }
  .room.over {
    padding: 0.35rem 0.6rem;
    border-radius: 8px;
    color: var(--color-error-500);
    background: color-mix(in oklab, var(--color-error-500) 10%, transparent);
    border: 1px solid color-mix(in oklab, var(--color-error-500) 40%, transparent);
  }
</style>
