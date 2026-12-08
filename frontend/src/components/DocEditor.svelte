<script lang="ts">
  import Loading from './Loading.svelte';
  import FormatBar from './FormatBar.svelte';
  import Icon from './Icon.svelte';
  // A document, read or written — the pane a thread has always had, extracted so
  // the wiki has the SAME one.
  //
  // They are the same kind of thing: markdown in a workspace's repository,
  // rendered by the server, written with a base hash. Two panes would be two
  // renderers, two slash menus and two sets of keys to learn, and they would
  // drift the week after somebody improved one of them.
  //
  // What it owns: the rendered/markdown switch, the vim preference, the
  // editor itself, the slash menu, and saving. What it does NOT own is where
  // the text comes from or where it goes — that is the caller's, because one
  // writes a thread's document and the other a page.
  import { canPasteByButton, clipboardImage, droppedFile, insertAttachment, pastedImage } from '../lib/attach';
  import { annotate } from '../lib/annotate';
  import { acceptUploads } from '../lib/limits.svelte';
  import { onDestroy, untrack } from 'svelte';
  import Prose from './Prose.svelte';
  import SlashMenu from './SlashMenu.svelte';
  import ThreadToc from './ThreadToc.svelte';
  import { SlashMenu as SlashMenuState } from '../lib/slashmenu.svelte';
  import { vimPref } from '../lib/vim.svelte';
  import type { MarkdownEditor } from '../lib/editor';
  import type { Heading } from '../lib/prose';
  import { toggleMarkdownTodo } from '../lib/markdownTodo';
  import { rememberMarkdownScroll, scrollParent } from '../lib/markdownScroll';
  import { blocksOf, lineAt, topOf } from '../lib/docPosition';
  import { t } from '../lib/i18n';
  import AiEditBar, { type AiProposal } from './AiEditBar.svelte';
  import InlineDiff from './InlineDiff.svelte';
  import { ai, checkAi } from '../lib/aiReady.svelte';
  import { api } from '../lib/api';
  import EyeIcon from '@lucide/svelte/icons/eye';
  import CodeIcon from '@lucide/svelte/icons/code-xml';
  import DiffIcon from '@lucide/svelte/icons/git-compare';
  import { locate } from '../lib/textDiff';

  let {
    markdown = '',
    html = '',
    editing = $bindable(false),
    ondiff,
    /** somebody else wrote while this was open */
    elsewhere = false,
    onsave,
    onreload,
    onheadings,
    onattach,
    ontodo,
    scrollKey,
    autosave = true,
    diffWindow = true,
    onmode,
    aiWhat = '',
    aiDock = 'inline',
    readonly = false,
  }: {
    /** Read only: no markdown view to write in (a wiki page synced from
     *  GitHub is changed there). The changes view stays. */
    readonly?: boolean;
    /** where the "Edit with AI" bar sits: under the document, or floating in
     *  the HUD at the bottom centre (a full page, such as a thread's) */
    aiDock?: 'inline' | 'hud';
    /** what this document is, for "Edit with AI" ("a thread's document"…) */
    aiWhat?: string;
    markdown?: string;
    /** Which document `markdown` is (`workspace/path` where there is one). It
     *  keys the remembered scroll, and it is what every save names: a text is
     *  written to the document it came from, whatever is open by then. */
    scrollKey?: string;
    ontodo?: (index: number, done: boolean) => void | Promise<void>;
    html?: string;
    editing?: boolean;
    elsewhere?: boolean;
    /** Save `markdown` into the document `key` (the `scrollKey` it was read
     *  under). `false` (or an error) means «not saved»: the indicator says so
     *  instead of showing a ✓ that is not true. */
    onsave?: (markdown: string, key: string) => void | boolean | Promise<void | boolean>;
    /** Save on its own while typing, with the indicator. False where saving is
     *  a separate step (Prompts has its own button). */
    autosave?: boolean;
    onreload?: () => void;
    onheadings?: (h: Heading[]) => void;
    /** Both sides of a diff, as the server gives them. Without this the tab is
     *  not drawn: a button that opens an empty screen is worse than no button. */
    ondiff?: (since: string) => Promise<{ before: string; after: string; diff: string }>;
    /** Attach a file to the workspace and say what the document should call
     *  it. The caller owns the upload because it owns the workspace; this only
     *  puts the reference where the caret is. */
    onattach?: (file: File) => Promise<{ path: string } | null | void>;
    /** Choose what to compare against («this cycle», «last change»). Without it
     *  there is a single diff: a proposal against the document (Grill Me). */
    diffWindow?: boolean;
    /** The view changed (for a caller that also offers it in its own bar). */
    onmode?: (m: 'read' | 'write' | 'diff') => void;
  } = $props();

  // Three modes, not two: read, write, and see what changed. The third is not a
  // variant of the second (you look, you don't touch), so it lives in the same
  // switch and not inside the editor.
  let mode = $state<'read' | 'write' | 'diff'>('read');
  let since = $state('window');
  let patch = $state<{ before: string; after: string; diff: string } | null>(null);
  let loadingDiff = $state(false);

  // The mode is the one truth: the tabs and the view both read it, so they
  // cannot disagree. `editing` only mirrors it for the caller, which looks at
  // whether someone is writing; nothing here reads it back.
  $effect(() => {
    editing = mode === 'write';
  });
  $effect(() => {
    if (mode !== 'diff' || !ondiff) return;
    const window = since;
    loadingDiff = true;
    patch = null;
    ondiff(window)
      .then((p) => (patch = p))
      .catch(() => (patch = null))
      .finally(() => (loadingDiff = false));
  });

  let editor = $state<MarkdownEditor | null>(null);

  // ---- Edit with AI ----
  // The bar under the document (AiEditBar). While a proposal stands, it is
  // shown against the text instead of the read or write view (both stay
  // mounted underneath: the editor keeps its undo); applying it puts the text
  // in the draft and saves it the way typing does.
  checkAi();
  let aiProposal = $state<AiProposal | null>(null);
  const aiText = () => (editor && editorKey === draftKey ? editor.value() : draft);
  function aiSelection() {
    if (mode === 'write' && editor) return editor.selection();
    const sel = window.getSelection();
    if (!sel || sel.isCollapsed || !readBox || !readBox.contains(sel.anchorNode)) return null;
    return locate(aiText(), sel.toString());
  }
  async function applyAi(md: string) {
    draft = md;
    if (editor && editorKey === draftKey) editor.setDoc(md);
    if (autosave) await save();
    else saveState = 'dirty';
  }
  // Another document: a proposal for the one that left does not apply here.
  $effect(() => {
    void scrollKey;
    untrack(() => (aiProposal = null));
  });

  let attaching = $state(false);
  let picker = $state<HTMLInputElement | null>(null);
  let editorBox = $state<HTMLElement | null>(null);
  let caretAt = 0;
  let draft = $state('');
  const slash = new SlashMenuState();

  // The last text sent to save. When the server returns it, it is this editor's
  // own echo and is NOT written back into it: with autosave typing continues
  // while it travels, and rewriting the document with what was sent erased
  // what was typed meanwhile.
  let sentText: string | null = null;
  // Which document the draft is, and that document's text as the server last
  // gave it. One editor serves several documents (a thread's pages, the wiki),
  // so "unsaved" is the draft against ITS document, never against whatever
  // `markdown` holds now: comparing against the new one, and saving to it, is
  // how a page's text landed on the thread's own document.
  let draftKey = '';
  let loaded = '';
  // The document the open editor was built with.
  let editorKey = '';
  $effect(() => {
    const m = markdown, key = scrollKey ?? '';
    untrack(() => {
      if (key !== draftKey) {
        // Another document. What was not saved belongs to the one leaving, so
        // it goes there; the new one starts from what the server says.
        flushTo(draftKey);
        draftKey = key;
        sentText = null;
      } else if (m === sentText) {
        loaded = m;
        return;
      }
      loaded = m;
      draft = m;
      // And into the editor, if one is open. The editor is built ONCE (it reads
      // `draft` untracked, or every keystroke would rebuild it), so without this
      // a reload after a conflict changed the document underneath and left the
      // old text on screen — the reload appeared to do nothing.
      if (editor) {
        editor.setDoc(m);
        editorKey = key;
      }
      if (!inflight) saveState = 'saved';
    });
  });

  async function tickFromMarkdown(index: number, done: boolean) {
    await onsave?.(toggleMarkdownTodo(markdown, index, done), scrollKey ?? '');
  }

  // ---- saving ----
  //
  // On its own, a moment after typing stops, and also with ⌘S, `:w`, on leaving
  // the editor and on switching view. One at a time: two writes with the same
  // base are a conflict against yourself. What is typed while one travels goes
  // in the next.
  //
  // The indicator says what really happened: «Saved» only when the owner said
  // yes. Before, a save that never arrived (on a tablet, say) went unreported,
  // and the text vanished on switching to rendered.
  const AUTOSAVE_MS = 1200;
  const RETRY_MS = 5000;
  let saveState = $state<'saved' | 'dirty' | 'saving' | 'failed'>('saved');
  let inflight: Promise<void> | null = null;
  let again = false;
  let autoTimer: ReturnType<typeof setTimeout> | undefined;

  function schedule() {
    if (!autosave) return;
    clearTimeout(autoTimer);
    autoTimer = setTimeout(() => void save(), saveState === 'failed' ? RETRY_MS : AUTOSAVE_MS);
  }

  export function save(): Promise<void> {
    clearTimeout(autoTimer);
    // What the editor holds, not what it last reported: a touch keyboard may
    // still have a half word not yet delivered.
    // Only when it holds THIS document: an editor built for another one is
    // not this draft.
    if (editor && editorKey === draftKey) draft = editor.value();
    if (inflight) { again = true; return inflight; }
    if (draft === loaded) { saveState = 'saved'; return Promise.resolve(); }
    const sent = draft, key = draftKey;
    sentText = sent;
    saveState = 'saving';
    const run = (async () => {
      let ok = false;
      try { ok = (await onsave?.(sent, key)) !== false; } catch { ok = false; }
      inflight = null;
      if (key !== draftKey) {
        // Another document opened meanwhile: this result was the old one's.
        again = false;
        saveState = draft === loaded ? 'saved' : 'dirty';
        if (draft !== loaded) schedule();
        return;
      }
      if (!ok) { saveState = 'failed'; again = false; if (draft !== loaded) schedule(); return; }
      if (draft === sent) { saveState = 'saved'; again = false; return; }
      saveState = 'dirty';
      if (again) { again = false; void save(); } else schedule();
    })();
    inflight = run;
    return run;
  }

  /** What is unsaved of document `key`, to `key`, when another document
   *  takes its place in this editor. After any save in flight, since the two
   *  go to the same file. Best effort: the indicator is the new document's. */
  function flushTo(key: string) {
    clearTimeout(autoTimer);
    again = false;
    if (!key || draft === loaded) return;
    const text = draft;
    const send = () => { void onsave?.(text, key); };
    if (inflight) void inflight.then(send);
    else send();
  }

  onDestroy(() => {
    clearTimeout(autoTimer);
    // Leaving for another screen is also stopping writing.
    if (draft !== loaded && !inflight) void save();
  });

  // ---- the same place in both views ----
  //
  // Switching to rendered carries the line at the top of the editor; switching
  // back, the one at the top of what was read. The caret returns where it was
  // if the reading did not move; if another part was read, it goes to the start
  // of what was being read — that is where one wants to write.
  let bar = $state<HTMLElement | null>(null);
  let readBox = $state<HTMLElement | null>(null);
  let switched = $state(false);
  let editorLine: number | null = null; // top of the editor when leaving it
  let readTarget: number | null = null; // where to take the rendered view
  let readShown: number | null = null; // where it landed
  let writeTarget: { line: number; caret: boolean } | null = null;

  /** The top edge of what is read: below the bar, which is sticky. */
  function viewTop(of: HTMLElement): { scroller: HTMLElement; top: number } {
    const scroller = scrollParent(of);
    const top = scroller === document.scrollingElement ? 0 : scroller.getBoundingClientRect().top;
    return { scroller, top: Math.max(top, bar?.getBoundingClientRect().bottom ?? top) };
  }

  function placeRead() {
    if (readTarget === null || !readBox) return;
    const line = readTarget;
    readTarget = null;
    const { scroller, top } = viewTop(readBox);
    const y = topOf(blocksOf(readBox), line);
    if (y === null) return;
    scroller.scrollTop += y - top;
    readShown = lineAt(blocksOf(readBox), viewTop(readBox).top);
  }

  function toRead() {
    if (editor) editorLine = editor.topLine();
    void save();
    if (mode === 'write' && editorLine !== null) { readTarget = editorLine; switched = true; }
    mode = 'read';
  }

  $effect(() => onmode?.(mode));
  /** Switch view from outside: the same as the bar's tabs. */
  export function view(m: 'read' | 'write' | 'diff') {
    if (m === mode) return;
    if (m === 'read') toRead();
    else if (m === 'write') toWrite();
    else if (ondiff) {
      if (editor) editorLine = editor.topLine();
      void save();
      mode = 'diff';
    }
  }

  // A page that turns read-only while it is open (it was synced meanwhile)
  // leaves the editor.
  $effect(() => {
    if (readonly && mode === 'write') mode = 'read';
  });

  function toWrite() {
    if (readonly) return;
    if (mode === 'read' && readBox) {
      const at = lineAt(blocksOf(readBox), viewTop(readBox).top);
      const still = at !== null && readShown !== null && Math.abs(at - readShown) < 0.5;
      if (at !== null && !still) writeTarget = { line: Math.floor(at), caret: true };
      else if (editorLine !== null) writeTarget = { line: editorLine, caret: false };
      else writeTarget = null;
    } else {
      writeTarget = editorLine !== null ? { line: editorLine, caret: false } : null;
    }
    if (writeTarget) switched = true;
    mode = 'write';
  }

  /** Upload, then write `![nombre](assets/x.png)` where the caret is.
   *
   *  The SHORT path goes in the document — `assets/x.png`, what the layout says
   *  a picture is called from anywhere — and the server rewrites it to the route
   *  that serves it when it renders. A document that spells out the route is one
   *  that cannot be moved or read from a git clone. */
  async function attach(file: File | null | undefined) {
    if (!file || !onattach || attaching) return;
    attaching = true;
    try {
      // The same insertion as a bubble's brief and a note's body: a single
      // definition of «what a pasted image is».
      const next = await insertAttachment(editor, file, onattach);
      if (next !== null) draft = next;
    } finally {
      attaching = false;
    }
  }

  /** Pasting a screenshot is the fastest path there is, and the one people try
   *  first. The clipboard carries the image as a file with no name worth using;
   *  the caller's slug decides what it is called on disk. */
  function pasted(e: ClipboardEvent) {
    const file = onattach ? pastedImage(e) : null;
    if (file) {
      // Before CodeMirror, and without letting it continue: if the image comes
      // as a base64 URL, pasting it as text writes the whole image into the
      // document.
      e.preventDefault();
      e.stopPropagation();
      // Pasted after annotating it, or not at all if cancelled.
      annotate(file).then((out) => out && attach(out));
    }
  }

  /** «Paste image» as a button, for tablets: see `clipboardImage`. */
  const pasteButton = canPasteByButton();
  let clipNote = $state('');
  let clipNoteTimer: ReturnType<typeof setTimeout> | undefined;
  function noteClip(text: string) {
    clipNote = text;
    clearTimeout(clipNoteTimer);
    clipNoteTimer = setTimeout(() => (clipNote = ''), 3500);
  }
  function pasteFromClipboard() {
    // No `await` before reading: the read has to originate from the click.
    clipboardImage()
      .then((file) => {
        if (!file) return noteClip(t('There is no image on the clipboard.'));
        return annotate(file).then((out) => out && attach(out));
      })
      .catch((err) =>
        noteClip(
          err?.name === 'NotAllowedError'
            ? t('The browser did not allow reading the clipboard.')
            : err?.message || t('Could not read the clipboard.'),
        ),
      );
  }

  function dropped(e: DragEvent) {
    const file = droppedFile(e);
    if (file) {
      e.preventDefault();
      // Only an image goes through the annotate modal. A PDF is not annotated
      // or cropped: it is uploaded as is and linked.
      if (file.type.startsWith('image/')) annotate(file).then((out) => out && attach(out));
      else attach(file);
    }
  }

  /** The diff, with the same editor and theme as the markdown next to it. */
  function mountDiff(el: HTMLElement) {
    const p = patch;
    if (!p) return;
    let live = true;
    let made: { destroy(): void } | null = null;
    import('../lib/editor').then(({ createDiffView }) =>
      createDiffView({
        parent: el,
        before: p.before,
        after: p.after,
        dark: document.documentElement.getAttribute('data-mode') === 'dark',
      }).then((v) => {
        if (!live) return v.destroy();
        made = v;
      }),
    );
    return () => {
      live = false;
      made?.destroy();
    };
  }

  function mountEditor(el: HTMLElement) {
    // What this attachment depends on, spelled out. `vimPref.on` is READ here,
    // synchronously, because toggling vim has to rebuild the editor — read
    // inside the dynamic import's callback it is outside the reactive context
    // and the toggle does nothing. `draft` is read UNTRACKED for the opposite
    // reason: it changes on every keystroke, and tracking it would tear the
    // editor down and build a new one per character.
    const useVim = vimPref.on;
    const identity = scrollKey || location.pathname;
    // Switching document rebuilds the editor (the scroll identity changed),
    // and this can run before the draft has been moved to the new document:
    // then the draft is still the old one's, and the new document is
    // `markdown`. Building with the old draft put a page's text in the
    // thread's own document, and the next save wrote it there.
    const key = scrollKey ?? '';
    const doc = untrack(() => (draftKey === key ? draft : markdown));
    let releaseScroll: (() => void) | undefined;

    let live = true;
    let made: MarkdownEditor | null = null;
    // Imported HERE, not at the top of the file. A static import puts
    // CodeMirror and its markdown grammar in the main bundle, which everyone
    // downloads to look at a board they may never edit — measured at +240 kB
    // gzip before this line was a function call.
    import('../lib/editor')
      .then(({ createMarkdownEditor }) =>
        createMarkdownEditor({
          parent: el,
          doc,
          dark: document.documentElement.getAttribute('data-mode') === 'dark',
          vim: useVim,
          cursor: caretAt,
          onChange: (next) => {
            if (next !== draft) {
              draft = next;
              if (!inflight && saveState !== 'failed') saveState = next === loaded ? 'saved' : 'dirty';
              if (next !== loaded) schedule();
            }
            slash.detect(made, next);
          },
          // The menu owns these keys while it is open — that is the whole
          // reason `onKey` exists in the editor.
          onKey: (key) => slash.key(key, made, untrack(() => draft)),
          onSave: save,
          // Escape (and vim's :q, :wq) stops writing: the same as the
          // «rendered» tab, which saves. Setting `editing` alone left the
          // tab on «markdown» over the rendered view.
          onEscape: () => toRead(),
          onBlur: save,
        }),
      )
      .then((made_) => {
        // The mode can change while the dynamic import is in flight; without
        // this the editor lands in a box that is no longer on the page.
        if (!live) return made_.destroy();
        made = made_;
        editor = made_;
        editorKey = key;
        made_.focus();
        const target = writeTarget;
        writeTarget = null;
        if (target) {
          // The page keeps the reading's scroll, and the (fixed-height) editor
          // would end up with its top edge under the sticky bar.
          const { scroller, top } = viewTop(el);
          scroller.scrollTop += el.getBoundingClientRect().top - top - 8;
          made_.revealLine(target.line, target.caret);
        }
        const content = el.querySelector<HTMLElement>('.cm-content');
        if (content) releaseScroll = rememberMarkdownScroll(content, identity + '.markdown', { restore: !target });
      });
    return () => {
      live = false;
      releaseScroll?.();
      caretAt = made?.cursor() ?? caretAt;
      slash.open = null;
      made?.destroy();
      if (editor === made) editor = null;
    };
  }
</script>

<!-- Only the view switch lives in the document's own bar: it changes how you
     READ this page, so it belongs to the page. What you can DO to the thread or
     the page is in the HUD, where the board keeps its verbs. -->
<!-- Sticky on scroll: the view switch, the save indicator and formatting are
     reachable from anywhere in a long document. -->
<div class="doc-bar" class:writing={mode === 'write'} bind:this={bar}>
<div class="edit-bar">
  {#if autosave && (mode === 'write' || saveState !== 'saved')}
    <span class="autosave" data-state={saveState} role="status" aria-live="polite">
      {#if saveState === 'saving'}<Loading compact label={t('Saving')} /> {t('Saving…')}
      {:else if saveState === 'saved'}<Icon of="check" /> {t('Saved')}
      {:else if saveState === 'dirty'}<span class="dot" aria-hidden="true"></span> {t('Unsaved')}
      {:else}⚠ {t('Not saved')} <button type="button" class="link" onclick={() => save()}>{t('retry')}</button>{/if}
    </span>
  {/if}
  <div class="seg" role="group" aria-label={t('view mode')}>
    <button
      class:on={mode === 'read'}
      aria-pressed={mode === 'read'}
      onclick={() => mode !== 'read' && toRead()}><EyeIcon class="seg-i" aria-hidden="true" />{t('rendered')}</button>
    {#if !readonly}
      <button
        class:on={mode === 'write'}
        aria-pressed={mode === 'write'}
        onclick={() => mode !== 'write' && toWrite()}><CodeIcon class="seg-i" aria-hidden="true" />markdown</button>
    {/if}
    {#if ondiff}
      <button
        class:on={mode === 'diff'}
        aria-pressed={mode === 'diff'}
        onclick={() => {
          if (editor) editorLine = editor.topLine();
          save();
          mode = 'diff';
        }}><DiffIcon class="seg-i" aria-hidden="true" />{t('changes')}</button>
    {/if}
  </div>
  {#if mode === 'write' && onattach}
    <!-- Attaching lives where you write, because what it produces is a line of
         markdown in the document. Drag and paste do the same; the button is for
         whoever doesn't know they can. -->
    <button class="vim" disabled={attaching} onclick={() => picker?.click()} title={t('attach a file')}>
      {#if attaching}<Loading compact label={t('Uploading file')} />{:else}<Icon of="paperclip" />{/if}
    </button>
    {#if pasteButton}
      <!-- On a tablet the system paste does not always bring the image as an
           event: this button asks the clipboard for it. -->
      <button class="vim" disabled={attaching} onclick={pasteFromClipboard} title={t('paste image from the clipboard')}>
        <Icon of="image" />
      </button>
      {#if clipNote}<span class="clip-note" role="status">{clipNote}</span>{/if}
    {/if}
    <input
      class="hidden-file"
      type="file"
      accept={acceptUploads()}
      bind:this={picker}
      onchange={(e) => {
        const el = e.currentTarget as HTMLInputElement;
        attach(el.files?.[0]);
        el.value = '';
      }} />
  {/if}
  {#if mode === 'diff' && diffWindow}
    <!-- Against what. The cycle by default, because it is the window everything
         else is measured against; "last change" is for when the cycle is empty
         and what you wanted was the last thing somebody did. -->
    <div class="seg since" role="group" aria-label={t('diff window')}>
      <button class:on={since === 'window'} onclick={() => (since = 'window')}>{t('this heat window')}</button>
      <button class:on={since === 'last'} onclick={() => (since = 'last')}>{t('last change')}</button>
    </div>
  {/if}
  {#if mode === 'write'}
    <!-- Only while there is an editor to apply it to. A preference for how to
         type, shown where you chose to type. -->
    <button
      class="vim"
      class:on={vimPref.on}
      aria-pressed={vimPref.on}
      title={vimPref.on ? t('vim keys (on)') : t('vim keys (off)')}
      onclick={() => vimPref.toggle()}>vim</button>
  {/if}
</div>
{#if mode === 'write'}<FormatBar {editor} />{/if}
</div>

{#if elsewhere}
  <!-- Not an error and not a refusal: the base hash says so, and reloading is a
       choice offered rather than a save silently lost. -->
  <p class="elsewhere">
    {t('This document changed elsewhere, so your writing was not saved. What you wrote is still in the editor.')}
    <button type="button" class="link" onclick={onreload}>{t('reload')}</button>
  </p>
{/if}

{#if mode === 'diff'}
  <div class="editors-wrap">
    {#if loadingDiff}
      <Loading label={t('Reading changes')} />
    {:else if patch && patch.diff}
      <div class="editors" {@attach mountDiff}></div>
    {:else}
      <p class="faint p-4 text-sm">
        {!diffWindow
          ? t('No changes.')
          : since === 'window'
            ? t('Nothing changed in this heat window. Try "last change".')
            : t('This document has no history yet.')}
      </p>
    {/if}
  </div>
{:else if mode === 'write'}
  <!-- The menu is a SIBLING of the editor, in a box that positions it: the
       editor's own box clips its overflow (that is what keeps CodeMirror inside
       its rounded corner), and a menu inside it would be cut off the moment the
       caret was near an edge. -->
  <div class="editors-wrap" style:display={aiProposal ? 'none' : undefined}>
    <!-- `role="group"`: the box receives drops and CodeMirror puts its own
         textbox inside, so the role describing the box is the group's, not the
         field's — the editor already brings that one. -->
    <div
      class="editors"
      role="group"
      bind:this={editorBox}
      onpastecapture={pasted}
      ondrop={dropped}
      ondragover={(e) => onattach && e.preventDefault()}
      {@attach mountEditor}></div>
    <SlashMenu menu={slash} field={editorBox} onpick={(c) => slash.run(editor, draft, c)} />
  </div>
{:else}
  <div bind:this={readBox} style:display={aiProposal ? 'none' : undefined}>
    <Prose {html} {onheadings} {scrollKey} restore={!switched} onrendered={placeRead}
      ontodo={ontodo || (onsave ? tickFromMarkdown : undefined)} />
  </div>
{/if}
{#if aiProposal && mode !== 'diff'}
  <div class="ai-diff"><InlineDiff before={aiProposal.before} after={aiProposal.after} mode={mode === 'write' ? 'source' : 'rendered'} render={(md) => api.renderMarkdown(md)} /></div>
{/if}
{#if ai.ready && onsave && mode !== 'diff'}
  <div class="ai-dock" class:hud={aiDock === 'hud'}>
    <AiEditBar text={aiText} selection={aiSelection} what={aiWhat} bind:proposal={aiProposal} onapply={applyAi} />
  </div>
{/if}

<style>
  /* The bar stays at the foot of what is in view while the document scrolls. */
  .ai-dock { position: sticky; bottom: 1rem; z-index: 6; margin-top: 1.5rem; }
  /* In the HUD: floating at the bottom centre of the screen, as wide as it can
     be without reaching the HUD's buttons in the bottom-right corner (about
     22rem of them); on a narrow screen, just above them. */
  .ai-dock.hud {
    position: fixed; left: 50%; bottom: calc(1rem + var(--safe-b)); z-index: var(--z-chrome); margin: 0;
    width: min(38rem, calc(100vw - 48rem)); transform: translateX(-50%);
  }
  @media (max-width: 68rem) {
    .ai-dock.hud { width: min(38rem, calc(100vw - 2rem)); bottom: calc(1rem + 42px + 0.75rem + var(--safe-b)); }
  }
  /* A phone or a tablet: the HUD is a row across the bottom (app.css,
     HUD_ROW); the dock clears its top with a gap, not just touching it, and
     is centred on the page beside the tree (TreePanel's --tree-edge), not on
     the screen. */
  @media (max-width: 720px), (pointer: coarse) and (max-width: 1366px) {
    .ai-dock.hud {
      bottom: calc(0.75rem + var(--hud-size) + 12px + 1rem + var(--safe-b));
      left: calc(var(--tree-edge, 0px) + (100vw - var(--tree-edge, 0px)) / 2);
      width: min(38rem, calc(100vw - var(--tree-edge, 0px) - 2rem));
    }
  }
  .ai-diff { padding: 0.25rem 0; }
  .doc-bar {
    position: sticky;
    /* Whoever puts it under another sticky bar says at what height. */
    top: var(--doc-bar-top, 0);
    z-index: 6;
    margin-bottom: 1rem;
    padding-block: 0.4rem;
  }
  .edit-bar { display: flex; flex-wrap: wrap; align-items: center; gap: 0.4rem; }
  .doc-bar > :global(* + *) { margin-top: 0.4rem; }
  /* Formatting keeps its own row, right-aligned like the view switch. */
  .doc-bar > :global(.format-bar) { justify-content: flex-end; }
  /* On the right, next to the tabs: its `margin-left: auto` pushes, and the
     tabs follow right behind. */
  .autosave { margin-left: auto; display: inline-flex; align-items: center; gap: 0.35rem; font-size: 0.76rem; color: var(--faint); }
  .autosave + .seg { margin-left: 0.4rem; }
  .autosave[data-state='saved'] { color: var(--muted); }
  .autosave[data-state='dirty'] { color: var(--muted); }
  .autosave[data-state='failed'] { color: var(--color-error-500); }
  .autosave .dot { width: 0.45rem; height: 0.45rem; border-radius: 999px; background: var(--warm, var(--accent)); }
  .autosave .link { border: 0; background: none; padding: 0; color: inherit; text-decoration: underline; cursor: pointer; }
  /* The view switch: frosted glass over the document scrolling under it,
     each view with its icon (what it shows: the page, its source, its
     changes). */
  .seg {
    margin-left: auto; display: flex; gap: 2px; padding: 3px; border: 1px solid var(--line); border-radius: 999px;
    background: color-mix(in oklab, var(--surface-solid) 45%, transparent);
    backdrop-filter: blur(18px) saturate(1.5); -webkit-backdrop-filter: blur(18px) saturate(1.5);
    box-shadow: 0 6px 20px rgb(0 0 0 / 0.14);
  }
  .seg button { display: inline-flex; align-items: center; gap: 0.35rem; border: none; border-radius: 999px; padding: 0.25rem 0.75rem; color: var(--muted); }
  .seg button:hover { color: var(--text); }
  .seg button.on { background: color-mix(in oklab, var(--accent) 22%, var(--surface-solid)); color: var(--text); }
  .seg :global(.seg-i) { width: 15px; height: 15px; flex: none; }
  .seg button.on :global(.seg-i) { color: var(--accent); }
  /* A phone: the switch across the row, each view an equal share. */
  @media (max-width: 720px) {
    .seg { flex: 1 1 100%; margin-left: 0; }
    .seg button { flex: 1; justify-content: center; padding: 0.3rem 0.4rem; font-size: 0.86rem; }
  }
  /* Next to the view switch, both at the right edge. With a `margin-right:
     auto` here and the other's `margin-left: auto`, they pushed in opposite
     directions and the pair ended up centred. */
  .since { margin-left: 0.4rem; font-size: 0.76rem; }

  .vim {
    padding: 0.28rem 0.6rem;
    border: 1px solid var(--line);
    border-radius: 8px;
    background: transparent;
    color: var(--faint);
    font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
    font-size: 0.76rem;
  }
  .vim:hover { color: var(--text); background: var(--hover); }
  .vim:disabled { opacity: 0.5; }
  .hidden-file { display: none; }
  .clip-note { font-size: 0.75rem; color: var(--muted); }
  .vim.on { color: var(--accent); border-color: color-mix(in oklab, var(--accent) 45%, transparent); }

  .elsewhere {
    margin: 0 0 1rem;
    padding: 0.5rem 0.75rem;
    border: 1px solid color-mix(in oklab, var(--warm) 40%, transparent);
    border-radius: 10px;
    background: color-mix(in oklab, var(--warm) 16%, transparent);
    color: var(--text);
    font-size: 0.82rem;
  }

  /* The positioning box IS the editor's box: the caret's coordinates come back
     relative to CodeMirror's own element, so a wider wrapper would put the slash
     menu one margin to the left. */
  .editors-wrap {
    position: relative;
    max-width: 1200px;
    margin-inline: auto;
  }
  .editors {
    /* The host can give it the height it has left (Grill Me). */
    height: var(--editor-h, calc(100dvh - var(--topbar-h) - 8rem));
    border: 1px solid var(--line);
    border-radius: 12px;
    background: var(--surface-solid);
    overflow: hidden;
    /* CodeMirror numbers its layers for itself (panels 300, gutters 200,
       tooltips 500), and without its own context those numbers compete with the
       page's: the `--INSERT--` bar showed above the image-annotate modal.
       Isolated, they count only inside the editor. */
    isolation: isolate;
  }
  .editors :global(.cm-vim-panel) {
    padding: 0.2rem 0.6rem;
    border-top: 1px solid var(--line);
    background: var(--surface);
    color: var(--muted);
    font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
    font-size: 0.78rem;
  }
  .editors :global(.cm-vim-panel input) { color: var(--text); background: transparent; }
</style>
