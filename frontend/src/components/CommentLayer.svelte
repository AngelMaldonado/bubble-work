<script module lang="ts">
  export type { DraftComment } from '../lib/anchor';

  // There is ONE highlight registry per page (CSS.highlights, with names fixed
  // in the CSS), and several layers can exist at once (the summary and each
  // README): each leaves its ranges here and the union is painted.
  const HL = 'grill-comment';
  const HL_ON = 'grill-comment-on';
  const canPaint = typeof CSS !== 'undefined' && 'highlights' in CSS;
  const painted = new Map<object, { all: Range[]; on: Range | null }>();
  function flush() {
    if (!canPaint) return;
    const all: Range[] = [];
    const on: Range[] = [];
    for (const v of painted.values()) {
      all.push(...v.all);
      if (v.on) on.push(v.on);
    }
    if (all.length) CSS.highlights.set(HL, new Highlight(...all));
    else CSS.highlights.delete(HL);
    if (on.length) CSS.highlights.set(HL_ON, new Highlight(...on));
    else CSS.highlights.delete(HL_ON);
  }
</script>

<script lang="ts">
  // Commenting on what the AI proposed, as in Antigravity's artifacts: select a
  // piece of the document, «Comment» appears, write, and it stays highlighted.
  // Comments are gathered and sent to the AI at once.
  //
  // No library: Recogito Text Annotator anchors by position (breaks when the
  // document changes, which is normal here) and brings its own painting. What
  // is needed is small: the browser selection, anchoring by quote, and painting
  // with the CSS Custom Highlight API, which highlights ranges WITHOUT touching
  // the DOM — Prose draws the document with {@html}, and mermaid swaps blocks
  // for SVG; wrapping text in <mark> would fight both.
  import type { Snippet } from 'svelte';
  import { anchor, blockKey, blocksOf, readable, type DraftComment } from '../lib/anchor';
  import Quote from './Quote.svelte';
  import { onDestroy } from 'svelte';
  import { t } from '../lib/i18n';
  import MessageSquarePlusIcon from '@lucide/svelte/icons/message-square-plus';

  let {
    comments = [],
    onadd,
    onupdate,
    onremove,
    onfound,
    marks = [],
    onseen,
    children,
  }: {
    comments?: DraftComment[];
    onadd: (c: DraftComment) => void;
    onupdate: (id: string, note: string) => void;
    onremove: (id: string) => void;
    /** Which comments still find their quote in the document. */
    onfound?: (found: Record<string, boolean>) => void;
    /** The blocks the AI changed while addressing comments (lib/anchor →
     *  blockKey): yellow until the person sees them. */
    marks?: string[];
    /** A marked block was seen: it faded and is no longer marked. */
    onseen?: (key: string) => void;
    children: Snippet;
  } = $props();

  const CONTEXT = 40;
  const me = {};
  let lastFound = '';
  const DIAGRAM = '.mermaid-diagram, .excalidraw-diagram';
  const COMMENT_ICON =
    '<svg xmlns="http://www.w3.org/2000/svg" width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M22 17a2 2 0 0 1-2 2H6.828a2 2 0 0 0-1.414.586l-2.202 2.202A.71.71 0 0 1 2 21.286V5a2 2 0 0 1 2-2h16a2 2 0 0 1 2 2z"/><path d="M12 8v6"/><path d="M9 11h6"/></svg>';

  let host = $state<HTMLElement>();
  /** The selection that can be commented on, with where to put the button. */
  let pick = $state<{ x: number; y: number } | null>(null);
  /** The open comment: a new one (no id) or an existing one. */
  let editor = $state<{ id?: string; quote: string; shown?: string; prefix: string; suffix: string; note: string; x: number; y: number; above: boolean } | null>(null);
  let pickRange: Range | null = null;
  let editRange: Range | null = null;
  let ranges = new Map<string, Range>();
  let textarea = $state<HTMLTextAreaElement>();

  /** The rendered document: only there can one comment (not in «markdown»). */
  const root = () => host?.querySelector<HTMLElement>('.prose') ?? null;

  function index(el: HTMLElement) {
    const nodes: { node: Text; start: number }[] = [];
    let text = '';
    // Without the CSS mermaid puts inside its SVG: it is not text anyone reads.
    const walk = document.createTreeWalker(el, NodeFilter.SHOW_TEXT, {
      acceptNode: (n) => (n.parentElement?.closest('style, script') ? NodeFilter.FILTER_REJECT : NodeFilter.FILTER_ACCEPT),
    });
    for (let n = walk.nextNode() as Text | null; n; n = walk.nextNode() as Text | null) {
      nodes.push({ node: n, start: text.length });
      text += n.data;
    }
    return { text, nodes };
  }
  /** The position of a DOM point in the index text. */
  function offsetOf(ix: ReturnType<typeof index>, node: Node, offset: number): number {
    const hit = ix.nodes.find((x) => x.node === node);
    if (hit) return hit.start + offset;
    // A point between elements (or inside what is not indexed): the first text
    // that comes after it.
    const at = document.createRange();
    at.setStart(node, offset);
    for (const x of ix.nodes) if (at.comparePoint(x.node, 0) >= 0) return x.start;
    return ix.text.length;
  }
  function rangeAt(ix: ReturnType<typeof index>, start: number, end: number): Range | null {
    const at = (pos: number, isEnd: boolean) => {
      for (let i = 0; i < ix.nodes.length; i++) {
        const { node, start: s } = ix.nodes[i];
        const e = s + node.data.length;
        if (pos < e || (isEnd && pos === e) || (pos === e && i === ix.nodes.length - 1)) return { node, off: pos - s };
      }
      return null;
    };
    const a = at(start, false);
    const b = at(end, true);
    if (!a || !b) return null;
    const r = document.createRange();
    r.setStart(a.node, a.off);
    r.setEnd(b.node, b.off);
    return r;
  }

  // ---- painting -------------------------------------------------------------
  let frame = 0;
  function schedule() {
    cancelAnimationFrame(frame);
    frame = requestAnimationFrame(paint);
  }
  function paint() {
    const el = root();
    ranges = new Map();
    const seen: Record<string, boolean> = {};
    if (el) {
      const ix = index(el);
      for (const c of comments) {
        const at = anchor(ix.text, c);
        const r = at && rangeAt(ix, at[0], at[1]);
        if (r) ranges.set(c.id, r);
        seen[c.id] = !!r;
      }
    } else {
      for (const c of comments) seen[c.id] = false;
    }
    const f = JSON.stringify(seen);
    if (f !== lastFound) {
      lastFound = f;
      onfound?.(seen);
    }
    if (el) {
      decorateDiagrams(el);
      applyMarks(el);
    }
    const on = (editor?.id ? ranges.get(editor.id) : editRange) ?? null;
    painted.set(me, { all: [...ranges.values()].filter((r) => r !== on), on });
    flush();
  }
  $effect(() => {
    void comments.map((c) => c.id + c.quote).join();
    void marks.join('\u0000');
    void editor?.id;
    schedule();
  });

  // ---- diagrams: a button to comment on the whole of one -------------------
  function decorateDiagrams(el: HTMLElement) {
    for (const d of el.querySelectorAll<HTMLElement>(DIAGRAM)) {
      const tools = d.querySelector('.diagram-tools');
      if (tools && !tools.querySelector('[data-diagram="comment"]') && d.textContent?.trim()) {
        const b = document.createElement('button');
        b.type = 'button';
        b.className = 'diagram-btn';
        b.dataset.diagram = 'comment';
        b.title = t('Comment on the diagram');
        b.setAttribute('aria-label', t('Comment on the diagram'));
        b.innerHTML = COMMENT_ICON;
        tools.prepend(b);
      }
      // One with a comment shows it with its border; a click opens it.
      const id = comments.find((c) => ranges.get(c.id) && d.contains(ranges.get(c.id)!.commonAncestorContainer))?.id;
      d.classList.toggle('commented', !!id);
      if (id) d.dataset.commentId = id;
      else delete d.dataset.commentId;
    }
  }
  /** Quotes a whole diagram: its text, to find it again, and its source, which
   *  is what the AI has to change. */
  function startDiagram(d: HTMLElement) {
    const el = root();
    if (!el) return;
    const ix = index(el);
    const inside = ix.nodes.filter((x) => d.contains(x.node));
    if (!inside.length) return;
    const start = inside[0].start;
    const end = inside[inside.length - 1].start + inside[inside.length - 1].node.data.length;
    editRange = rangeAt(ix, start, end);
    const kind = d.matches('.mermaid-diagram') ? 'mermaid' : 'excalidraw';
    const shown = '```' + kind + '\n' + (d.dataset.source ?? '').trim() + '\n```';
    getSelection()?.removeAllRanges();
    pick = null;
    if (editRange) {
      openAt(d.getBoundingClientRect(), {
        quote: ix.text.slice(start, end), shown,
        prefix: ix.text.slice(Math.max(0, start - CONTEXT), start), suffix: ix.text.slice(end, end + CONTEXT), note: '',
      });
    }
    schedule();
  }

  // ---- what the AI addressed: yellow until seen ----------------------------
  let watch: IntersectionObserver | null = null;
  const timers = new Map<Element, ReturnType<typeof setTimeout>>();
  function applyMarks(el: HTMLElement) {
    const want = new Set(marks);
    watch?.disconnect();
    for (const tm of timers.values()) clearTimeout(tm);
    timers.clear();
    const marked: Element[] = [];
    for (const b of blocksOf(el)) {
      const on = want.has(blockKey(b));
      if (on && !b.classList.contains('seen')) marked.push(b);
      b.classList.toggle('addressed', on);
      if (!on) b.classList.remove('seen');
    }
    if (!marked.length || typeof IntersectionObserver === 'undefined') return;
    // Seen = in view for a while, not just scrolled past.
    watch = new IntersectionObserver((entries) => {
      for (const e of entries) {
        if (e.isIntersecting) {
          if (!timers.has(e.target)) timers.set(e.target, setTimeout(() => fade(e.target), 2200));
        } else {
          clearTimeout(timers.get(e.target));
          timers.delete(e.target);
        }
      }
    }, { threshold: 0.6 });
    for (const b of marked) watch.observe(b);
  }
  function fade(b: Element) {
    if (!b.classList.contains('addressed') || b.classList.contains('seen')) return;
    b.classList.add('seen');
    const key = blockKey(b);
    setTimeout(() => onseen?.(key), 1200);
  }
  function hover(e: PointerEvent) {
    const b = (e.target as Element | null)?.closest?.('.addressed:not(.seen)');
    if (b && host?.contains(b)) fade(b);
  }
  $effect(() => {
    if (!host) return;
    // The document is redrawn (autosave, the AI changes it, mermaid finishes):
    // look for the quotes again.
    const mo = new MutationObserver(schedule);
    mo.observe(host, { childList: true, subtree: true, characterData: true });
    return () => mo.disconnect();
  });
  onDestroy(() => {
    cancelAnimationFrame(frame);
    watch?.disconnect();
    for (const tm of timers.values()) clearTimeout(tm);
    painted.delete(me);
    flush();
  });

  // ---- selecting ---------------------------------------------------------
  function place(r: Range) {
    const rects = r.getClientRects();
    const last = rects[rects.length - 1] ?? r.getBoundingClientRect();
    return { x: last.right, y: last.bottom };
  }
  function onSelection() {
    if (editor && !editor.id) return;
    const sel = getSelection();
    const el = root();
    if (!sel || !sel.rangeCount || sel.isCollapsed || !el) {
      pick = null;
      pickRange = null;
      return;
    }
    const r = sel.getRangeAt(0);
    if (!el.contains(r.commonAncestorContainer) || !r.toString().trim()) {
      pick = null;
      pickRange = null;
      return;
    }
    pickRange = r.cloneRange();
    pick = place(pickRange);
  }
  $effect(() => {
    const h = () => requestAnimationFrame(onSelection);
    document.addEventListener('selectionchange', h);
    return () => document.removeEventListener('selectionchange', h);
  });

  function openAt(r: Range | DOMRect, data: Omit<NonNullable<typeof editor>, 'x' | 'y' | 'above'>) {
    const b = r instanceof Range ? r.getBoundingClientRect() : r;
    const above = b.bottom + 220 > innerHeight;
    editor = { ...data, x: Math.max(12, Math.min(b.left, innerWidth - 340)), y: above ? b.top - 8 : b.bottom + 8, above };
    requestAnimationFrame(() => textarea?.focus());
  }

  function startNew() {
    const el = root();
    if (!pickRange || !el) return;
    const ix = index(el);
    let start = offsetOf(ix, pickRange.startContainer, pickRange.startOffset);
    let end = offsetOf(ix, pickRange.endContainer, pickRange.endOffset);
    // What is read, with its line breaks: that is how it shows and how it
    // reaches the AI. The index quote (no breaks) is only for finding it again.
    const shown = readable(getSelection()?.toString() ?? '');
    // Without the edge whitespace: the quote is what was read.
    while (start < end && /\s/.test(ix.text[start])) start++;
    while (end > start && /\s/.test(ix.text[end - 1])) end--;
    if (start >= end) return;
    editRange = rangeAt(ix, start, end);
    const quote = ix.text.slice(start, end);
    const prefix = ix.text.slice(Math.max(0, start - CONTEXT), start);
    const suffix = ix.text.slice(end, end + CONTEXT);
    getSelection()?.removeAllRanges();
    pick = null;
    if (editRange) openAt(editRange, { quote, shown: shown || quote, prefix, suffix, note: '' });
    schedule();
  }

  /** A click on a commented piece opens its comment. */
  function click(e: MouseEvent) {
    const tg = e.target as Element | null;
    const btn = tg?.closest?.('[data-diagram="comment"]');
    if (btn) {
      const d = btn.closest<HTMLElement>(DIAGRAM);
      if (d?.dataset.commentId) {
        const c = comments.find((x) => x.id === d.dataset.commentId);
        const r = c && ranges.get(c.id);
        if (c && r) openExisting(c, r);
      } else if (d) startDiagram(d);
      return;
    }
    if (tg?.closest?.('.diagram-tools')) return;
    const sel = getSelection();
    if (sel && !sel.isCollapsed) return;
    const el = root();
    if (!el || !ranges.size) return;
    const d = tg?.closest?.<HTMLElement>('.commented[data-comment-id]');
    if (d && el.contains(d)) {
      const c = comments.find((x) => x.id === d.dataset.commentId);
      const r = c && ranges.get(c.id);
      if (c && r) return openExisting(c, r);
    }
    const doc = document as Document & { caretPositionFromPoint?: (x: number, y: number) => { offsetNode: Node; offset: number } | null };
    const cp = doc.caretPositionFromPoint?.(e.clientX, e.clientY);
    const cr = cp ? null : document.caretRangeFromPoint?.(e.clientX, e.clientY);
    const node = cp?.offsetNode ?? cr?.startContainer;
    const off = cp?.offset ?? cr?.startOffset ?? 0;
    if (!node || !el.contains(node)) return;
    let hit: { c: DraftComment; r: Range; len: number } | null = null;
    for (const c of comments) {
      const r = ranges.get(c.id);
      if (!r) continue;
      let inside = false;
      try { inside = r.isPointInRange(node, off); } catch { inside = false; }
      if (inside && (!hit || c.quote.length < hit.len)) hit = { c, r, len: c.quote.length };
    }
    if (hit) openExisting(hit.c, hit.r);
  }
  function openExisting(c: DraftComment, r: Range) {
    editRange = null;
    const d = r.commonAncestorContainer instanceof Element ? r.commonAncestorContainer.closest(DIAGRAM)
      : r.commonAncestorContainer.parentElement?.closest(DIAGRAM);
    openAt(d ? d.getBoundingClientRect() : r, { id: c.id, quote: c.quote, shown: c.shown, prefix: c.prefix, suffix: c.suffix, note: c.note });
  }

  /** Goes to a comment: from the pending list. */
  export function focus(id: string) {
    const c = comments.find((x) => x.id === id);
    const r = ranges.get(id);
    if (!c || !r) return;
    (r.startContainer.parentElement ?? host)?.scrollIntoView({ block: 'center', behavior: 'smooth' });
    setTimeout(() => openExisting(c, r), 350);
  }

  function close() {
    editor = null;
    editRange = null;
    schedule();
  }
  function save() {
    if (!editor) return;
    const note = editor.note.trim();
    if (!note) return;
    if (editor.id) onupdate(editor.id, note);
    else {
      const id = globalThis.crypto?.randomUUID?.() ?? `c${Date.now()}${Math.random().toString(36).slice(2)}`;
      onadd({ id, quote: editor.quote, shown: editor.shown, prefix: editor.prefix, suffix: editor.suffix, note });
    }
    close();
  }
  function remove() {
    if (editor?.id) onremove(editor.id);
    close();
  }
  function keys(e: KeyboardEvent) {
    if (e.key === 'Escape') { e.preventDefault(); close(); }
    else if (e.key === 'Enter' && (e.metaKey || e.ctrlKey)) { e.preventDefault(); save(); }
  }

  // The panel scrolls: the button and the card follow their text.
  function follow() {
    if (pick && pickRange) pick = place(pickRange);
    const r = editor?.id ? ranges.get(editor.id) : editRange;
    if (editor && r) {
      const b = r.getBoundingClientRect();
      editor = { ...editor, x: Math.max(12, Math.min(b.left, innerWidth - 340)), y: editor.above ? b.top - 8 : b.bottom + 8 };
    }
  }
</script>

<svelte:window onscrollcapture={follow} onresize={follow} />

<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
<div class="annot" bind:this={host} onclick={click} onpointerover={hover}>
  {@render children()}
</div>

{#if pick && !editor}
  <button type="button" class="pick btn btn-sm preset-filled-primary-500" style:left="{Math.min(pick.x, innerWidth - 130)}px" style:top="{pick.y + 6}px"
    onpointerdown={(e) => e.preventDefault()} onclick={startNew}>
    <MessageSquarePlusIcon size={15} /> {t('Comment')}
  </button>
{/if}

{#if editor}
  <div class="pop card preset-outlined-surface-200-800" class:above={editor.above} role="dialog" aria-label={t('Comment box')}
    style:left="{editor.x}px" style:top="{editor.y}px">
    <Quote text={editor.shown || editor.quote} lines={3} />
    <textarea bind:this={textarea} bind:value={editor.note} rows="3" onkeydown={keys}
      placeholder={t('What would you change, what is missing, what does not add up…')} aria-label={t('Your comment')}></textarea>
    <div class="row">
      {#if editor.id}<button type="button" class="btn btn-sm preset-tonal-error" onclick={remove}>{t('Delete')}</button>{/if}
      <span class="kb">⌘↵</span>
      <button type="button" class="btn btn-sm preset-tonal-surface ml-auto" onclick={close}>{t('Cancel')}</button>
      <button type="button" class="btn btn-sm preset-filled-primary-500" disabled={!editor.note.trim()} onclick={save}>
        {editor.id ? t('Save') : t('Comment')}
      </button>
    </div>
  </div>
{/if}

<style>
  .annot { display: contents; }
  :global(::highlight(grill-comment)) {
    background-color: color-mix(in oklab, var(--color-warning-500) 26%, transparent);
    text-decoration: underline 2px color-mix(in oklab, var(--color-warning-500) 80%, transparent);
    text-underline-offset: 3px;
  }
  :global(::highlight(grill-comment-on)) {
    background-color: color-mix(in oklab, var(--color-primary-500) 34%, transparent);
    text-decoration: underline 2px var(--color-primary-500);
    text-underline-offset: 3px;
  }
  /* What the AI changed while addressing comments: yellow, fading once seen. */
  .annot :global(.addressed) {
    border-radius: 4px;
    background-color: color-mix(in oklab, var(--color-warning-400) 32%, transparent);
    box-shadow: 0 0 0 4px color-mix(in oklab, var(--color-warning-400) 32%, transparent);
    transition: background-color 1.1s ease, box-shadow 1.1s ease;
  }
  .annot :global(.mermaid-diagram.addressed),
  .annot :global(.excalidraw-diagram.addressed) {
    background-color: var(--surface-solid);
    box-shadow: 0 0 0 3px color-mix(in oklab, var(--color-warning-400) 85%, transparent);
  }
  .annot :global(.addressed.seen) { background-color: transparent; box-shadow: 0 0 0 4px transparent; }
  .annot :global(.mermaid-diagram.addressed.seen),
  .annot :global(.excalidraw-diagram.addressed.seen) { background-color: var(--surface-solid); }
  /* A commented diagram: its border, in the comments' colour. */
  .annot :global(.commented) { outline: 2px solid color-mix(in oklab, var(--color-warning-500) 80%, transparent); outline-offset: 2px; cursor: pointer; }
  @media (prefers-reduced-motion: reduce) { .annot :global(.addressed) { transition: none; } }
  .pick {
    position: fixed;
    z-index: var(--z-float);
    display: inline-flex;
    align-items: center;
    gap: 0.35rem;
    box-shadow: 0 8px 22px rgb(0 0 0 / 0.3);
  }
  .pop {
    position: fixed;
    z-index: var(--z-float);
    width: min(20rem, calc(100vw - 24px));
    display: flex;
    flex-direction: column;
    gap: 0.5rem;
    padding: 0.7rem;
    border-radius: 14px;
    background: var(--surface-solid);
    box-shadow: 0 16px 40px rgb(0 0 0 / 0.35);
  }
  .pop.above { transform: translateY(-100%); }
  textarea {
    width: 100%;
    resize: vertical;
    min-height: 4.5rem;
    padding: 0.45rem 0.55rem;
    border: 1px solid var(--line);
    border-radius: 10px;
    background: var(--bg);
    color: var(--text);
    font: inherit;
    font-size: 0.92rem;
  }
  textarea:focus { outline: 2px solid var(--color-primary-500); outline-offset: -1px; }
  .row { display: flex; align-items: center; gap: 0.4rem; }
  .kb { font-size: 0.7rem; color: var(--faint); }
</style>
