<script lang="ts">
  // ONE renderer for every document in the app.
  //
  // A thread's document and a wiki page show the same thing — markdown the
  // server rendered — and in v0 they each owned a copy of the styling and the
  // post-processing. Copies agree until they don't: pages never got mermaid
  // diagrams or heading ids at all, because that code lived inside ThreadView.
  //
  // Content arrives as `html` — the server's render. Svelte's scoping puts the
  // class on the .prose element here and every rule below reaches into it with
  // :global, so nothing about the styling depends on who is calling.
  import type { Snippet } from 'svelte';
  import {
    enableCheckboxes,
    extractHeadings,
    foldImages,
    renderExcalidraw,
    renderMermaid,
    showAttachments,
    showImages,
    wireToc,
    type Heading,
  } from '../lib/prose';
  import { api } from '../lib/api';
  import DiagramModal from './DiagramModal.svelte';
  import { rememberMarkdownScroll } from '../lib/markdownScroll';

  let {
    html = '',
    children,
    ticking = false,
    compact = false,
    onheadings,
    onrendered,
    onclick,
    key,
    scrollKey,
    restore = true,
    ontodo,
  }: {
    /** rendered HTML from the server. Ignored when `children` is given. */
    html?: string;
    children?: Snippet;
    /** a todo is being written: checkboxes show as busy rather than clickable */
    ticking?: boolean;
    /** drop the page-column sizing, for prose inside something small (a chat bubble) */
    compact?: boolean;
    onheadings?: (h: Heading[]) => void;
    /**
     * Fired once the document has actually settled — diagrams rendered, headings
     * read. A caller restoring a scroll position has to wait for this: a diagram
     * changes the page height, so restoring before it lands lands somewhere else.
     */
    onrendered?: () => void;
    onclick?: (e: MouseEvent) => void;
    /**
     * Re-run the pipeline when this changes. With `html` the content is its own
     * trigger, but a snippet is opaque from here, so a caller passing children
     * has to say when what is inside them changed.
     */
    key?: unknown;
    scrollKey?: string;
    /** Imponer al montar la posición que se recordaba. Falso cuando quien la
     *  monta ya sabe a dónde ir: al volver del markdown, al mismo sitio. */
    restore?: boolean;
    ontodo?: (index: number, done: boolean) => void | Promise<void>;
  } = $props();

  let el = $state<HTMLElement | null>(null);
  let checking = $state(false);
  let checkError = $state('');
  $effect(() => { if (el) enableCheckboxes(el, !!ontodo && !ticking && !checking); });
  async function change(e: Event) {
    const box = e.target;
    if (!(box instanceof HTMLInputElement) || box.type !== 'checkbox') return;
    if (!ontodo || checking || ticking) { box.checked = box.hasAttribute('checked'); return; }
    checking = true; checkError = '';
    try { await ontodo(Number(box.dataset.todoIndex), box.checked); }
    catch (e) { checkError = (e as Error).message; }
    finally { box.checked = box.hasAttribute('checked'); checking = false; }
  }

  // Diagrams and heading extraction both need the DOM {@html} just produced, so
  // this waits a frame rather than reading during the update.
  $effect(() => {
    void html;
    void key;
    const identity = scrollKey || location.pathname;
    const node = el;
    if (!node) return;
    let active = true;
    let release: (() => void) | undefined;
    const frame = requestAnimationFrame(() => {
      enableCheckboxes(node, !!ontodo && !ticking && !checking);
      foldImages(node);
      wireToc(node);
      void (async () => {
        await showImages(node, api.token);
        await showAttachments(node, api.token);
        await renderMermaid(node);
        await renderExcalidraw(node);
        if (!active) return;
        release = rememberMarkdownScroll(node, identity, { restore });
        onheadings?.(extractHeadings(node));
        onrendered?.();
      })();
    });
    return () => { active = false; cancelAnimationFrame(frame); release?.(); };
  });

  // El botón de la esquina de un diagrama lo abre en grande. Por delegación: el
  // diagrama lo dibujó lib/prose.ts, fuera de Svelte.
  let fullSvg = $state('');
  function clicked(e: MouseEvent) {
    const b = (e.target as Element | null)?.closest?.('[data-diagram="full"]');
    if (b) {
      e.preventDefault();
      fullSvg = b.closest('.mermaid-diagram, .excalidraw-diagram')?.querySelector('svg')?.outerHTML ?? '';
      return;
    }
    onclick?.(e);
  }
</script>

{#if checkError}<p class="check-error" role="alert">{checkError}</p>{/if}
<!-- The click is for the todo checkboxes inside, which are themselves real
     focusable controls — the handler on the article is delegation, not a
     keyboard-inaccessible affordance of its own. -->
<!-- svelte-ignore a11y_click_events_have_key_events -->
<!-- svelte-ignore a11y_no_static_element_interactions -->
<!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
<article class="prose" class:ticking={ticking || checking} class:compact bind:this={el} onclick={clicked} onchange={change}>
  {#if children}{@render children()}{:else}{@html html}{/if}
</article>
{#if fullSvg}<DiagramModal svg={fullSvg} onclose={() => (fullSvg = '')} />{/if}

<style>
  .check-error { color: var(--color-error-500); font-size: 0.85rem; }
  /* `--wip` was v0's name for the accent and does not exist here. Ported
     unchanged, every rule that used it resolved to nothing: links, quotes,
     inline code and — the one that mattered — a TICKED checkbox, which was
     drawn exactly like an empty one. */
  /* ---- prose: matches the mds tool's render (serif body, sans headings) ---- */
  .prose {
    --code-bg: color-mix(in oklab, var(--text) 7%, transparent);
    --sans:
      Inter, ui-sans-serif, system-ui, -apple-system, BlinkMacSystemFont, 'Segoe UI', sans-serif;
    width: 100%;
    max-width: 1200px;
    margin: 0 auto;
    font-family: 'Iowan Old Style', 'Palatino Linotype', Palatino, ui-serif, Georgia, Cambria,
      'Times New Roman', serif;
    font-size: 18px;
    line-height: 1.72;
    color: var(--text);
    overflow-wrap: break-word;
  }
  .prose :global(> :first-child) {
    margin-top: 0;
  }
  .prose :global(h1),
  .prose :global(h2),
  .prose :global(h3),
  .prose :global(h4),
  .prose :global(h5),
  .prose :global(h6) {
    color: var(--text);
    font-family: var(--sans);
    font-weight: 750;
    line-height: 1.2;
    scroll-margin-top: 80px;
  }
  .prose :global(h1) {
    margin: 0 0 28px;
    font-size: clamp(2rem, 4vw, 3.1rem);
    letter-spacing: -0.04em;
  }
  .prose :global(h2) {
    margin: 2.3em 0 0.7em;
    padding-bottom: 0.35em;
    font-size: 1.75rem;
    border-bottom: 1px solid var(--line);
  }
  .prose :global(h3) {
    margin: 1.8em 0 0.6em;
    font-size: 1.35rem;
  }
  .prose :global(h4),
  .prose :global(h5),
  .prose :global(h6) {
    margin: 1.5em 0 0.5em;
  }
  .prose :global(p),
  .prose :global(ul),
  .prose :global(ol),
  .prose :global(blockquote),
  .prose :global(table) {
    margin: 1em 0;
  }
  .prose :global(ul),
  .prose :global(ol) {
    padding-left: 1.5em;
  }
  /* El marcador, explícito. El preflight de Tailwind pone `list-style: none` a
     toda `ul` y `ol`, así que una lista salía como párrafos sangrados sin
     viñeta ni número. Cada nivel anidado cambia de forma, como en un editor. */
  .prose :global(ul) { list-style: disc; }
  .prose :global(ul ul) { list-style: circle; }
  .prose :global(ul ul ul) { list-style: square; }
  .prose :global(ol) { list-style: decimal; }
  .prose :global(li::marker) { color: var(--muted); }
  .prose :global(li) {
    margin: 0.3em 0;
  }
  .prose :global(a) {
    color: var(--accent);
    text-decoration: underline;
    text-decoration-thickness: 0.08em;
    text-underline-offset: 0.18em;
  }
  /* Un adjunto no es un enlace más: es un archivo, y se dibuja como tal.
     `data-attachment` lo pone `showAttachments`, sobre las referencias que el
     documento YA tiene — no hay una segunda lista que mantener. */
  .prose :global(a[data-attachment]) {
    display: inline-flex;
    align-items: center;
    gap: 0.45rem;
    max-width: 100%;
    padding: 0.3rem 0.6rem;
    border: 1px solid var(--line);
    border-radius: 9px;
    background: var(--hover);
    color: var(--text);
    font-family: var(--sans);
    font-size: 0.86rem;
    text-decoration: none;
    vertical-align: middle;
  }
  /* El clip es el ícono 3D: barro en reposo, color bajo el cursor. Un
     pseudo-elemento no puede llevar un <img>, pero sí un fondo. */
  .prose :global(a[data-attachment])::before {
    content: '';
    width: 1.25em;
    height: 1.25em;
    flex: none;
    background: url('/i3d/paperclip-clay.png') center / contain no-repeat;
  }
  .prose :global(a[data-attachment]:hover)::before { background-image: url('/i3d/paperclip-color.png'); }
  .prose :global(a[data-attachment]:hover) { border-color: var(--accent); }
  /* El que no se pudo traer se dice, en vez de parecer un adjunto sano que no
     abre nada. */
  .prose :global(a[data-attachment='roto']) {
    border-style: dashed;
    color: var(--faint);
  }
  .prose :global(a[data-attachment='roto'])::before,
  .prose :global(a[data-attachment='roto']:hover)::before { background-image: url('/i3d/warning-clay.png'); }

  .prose :global(img) {
    display: block;
    max-width: 100%;
    height: auto;
    margin: 26px auto;
    border-radius: 10px;
    box-shadow: 0 18px 48px var(--shadow);
  }
  /* A picture is folded into a chip until somebody opens it (lib/prose.ts). */
  .prose :global(button.img-chip) {
    display: inline-flex;
    align-items: center;
    gap: 0.4em;
    max-width: 100%;
    margin: 0.3em 0.4em 0.3em 0;
    padding: 0.25em 0.7em;
    border: 1px solid var(--line);
    border-radius: 9px;
    background: transparent;
    color: var(--muted);
    font-family: var(--sans);
    font-size: 0.82em;
    cursor: pointer;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .prose :global(button.img-chip:hover),
  .prose :global(button.img-chip[aria-expanded='true']) {
    color: var(--accent);
    border-color: color-mix(in oklab, var(--accent) 55%, var(--line));
    background: color-mix(in oklab, var(--accent) 8%, transparent);
  }
  .prose :global(button.img-chip + img) { margin-top: 10px; }
  /* `display: block` above would beat the attribute: say it outright. */
  .prose :global(img[hidden]) { display: none; }

  /* The derived table of contents: one line until it is opened. */
  .prose :global(details.doc-toc) {
    margin: 0 0 1.4em;
    padding: 0.35em 0.9em;
    border: 1px solid var(--line);
    border-radius: 10px;
    font-family: var(--sans);
    font-size: 0.86em;
  }
  .prose :global(details.doc-toc > summary) {
    cursor: pointer;
    color: var(--muted);
    font-weight: 650;
  }
  .prose :global(details.doc-toc ul) { margin: 0.3em 0; padding-left: 1.1em; }
  .prose :global(details.doc-toc li) { margin: 0.1em 0; }
  .prose :global(details.doc-toc a) { text-decoration: none; }

  /* Plane description images can't be fetched via the API — link to Plane instead */
  .prose :global(a.plane-img) {
    display: inline-flex;
    align-items: center;
    gap: 0.4em;
    margin: 0.3em 0.4em 0.3em 0;
    padding: 0.25em 0.7em;
    border: 1px dashed var(--line);
    border-radius: 9px;
    color: var(--muted);
    text-decoration: none;
    font-family: var(--sans);
    font-size: 0.82em;
  }
  .prose :global(a.plane-img:hover) {
    color: var(--accent);
    border-color: color-mix(in oklab, var(--accent) 55%, var(--line));
    background: color-mix(in oklab, var(--accent) 8%, transparent);
  }
  /* Plane @mentions. Invisible until ARTIFACT-EDITING.md Phase 2 — a
     <mention-component> rendered to nothing at all — so this is the first time
     they show up in the interior. */
  .prose :global(span.plane-mention) {
    padding: 0.05em 0.4em;
    border-radius: 6px;
    font-family: var(--sans);
    font-size: 0.88em;
    font-weight: 600;
    color: var(--accent);
    background: color-mix(in oklab, var(--accent) 12%, transparent);
    white-space: nowrap;
  }
  .prose :global(blockquote) {
    margin-left: 0;
    padding: 0.25em 1.15em;
    color: var(--muted);
    border-left: 4px solid var(--accent);
    background: color-mix(in oklab, var(--text) 4%, transparent);
    border-radius: 0 10px 10px 0;
  }
  .prose :global(code) {
    padding: 0.15em 0.38em;
    border-radius: 5px;
    background: var(--code-bg);
    font: 0.86em ui-monospace, SFMono-Regular, Menlo, monospace;
  }
  .prose :global(pre) {
    overflow: auto;
    padding: 18px 20px;
    border: 1px solid var(--line);
    border-radius: 12px;
    background: var(--code-bg);
    box-shadow: 0 18px 48px var(--shadow);
  }
  .prose :global(pre code) {
    padding: 0;
    background: transparent;
    font-size: 14px;
  }
  .prose :global(table) {
    display: block;
    width: max-content;
    max-width: 100%;
    overflow: auto;
    border-collapse: collapse;
    font-family: var(--sans);
    font-size: 15px;
  }
  .prose :global(th),
  .prose :global(td) {
    padding: 9px 13px;
    border: 1px solid var(--line);
  }
  .prose :global(th) {
    background: color-mix(in oklab, var(--text) 5%, transparent);
    text-align: left;
  }
  .prose :global(hr) {
    height: 1px;
    margin: 2.5em 0;
    background: var(--line);
    border: 0;
  }
  /* Task-list items: a HANGING INDENT, not a flex row.
     Flex was the obvious way to keep wrapped text from tucking back under the
     checkbox, and it was wrong: it makes every child of the <li> a flex item, so
     each text run, `code` span and **bold** run became its own box and the item
     stopped flowing as a sentence. Padding plus a negative margin gets the same
     hanging indent while leaving the content as ordinary inline text.
     1.55em = the checkbox's 1.05em width + its 0.5em right margin. */
  /* La casilla va en el margen, centrada en la PRIMERA línea (`1lh` es la
     altura de línea del propio <li>), así cuadra con cualquier tamaño de letra.
     Y la lista "suelta" —con una línea en blanco entre elementos— mete la
     casilla dentro de un <p>: sin el segundo selector, esa salía con viñeta Y
     casilla. */
  .prose :global(li:has(> input[type='checkbox'])),
  .prose :global(li:has(> p:first-child > input[type='checkbox']:first-child)) {
    position: relative;
    list-style: none;
    padding-left: 1.6em;
  }
  .prose :global(li > input[type='checkbox']),
  .prose :global(li > p:first-child > input[type='checkbox']:first-child) {
    position: absolute;
    left: 0;
    top: calc((1lh - 1.05em) / 2);
    margin: 0;
  }
  /* custom task-list checkboxes (ported from mds) */
  .prose :global(input[type='checkbox']) {
    display: inline-grid;
    width: 1.05em;
    height: 1.05em;
    margin: 0 0.5em 0 0;
    appearance: none;
    vertical-align: -0.12em;
    border: 1.5px solid color-mix(in oklab, var(--faint) 82%, var(--text));
    border-radius: 0.28em;
    background: color-mix(in oklab, var(--text) 6%, transparent);
    place-content: center;
  }
  .prose :global(input[type='checkbox']:checked) {
    border-color: var(--accent);
    background: var(--accent);
  }
  .prose :global(input[type='checkbox']:checked::before) {
    width: 0.5em;
    height: 0.28em;
    border-bottom: 0.14em solid white;
    border-left: 0.14em solid white;
    content: '';
    transform: translate(0, -0.06em) rotate(-45deg);
  }
  /* Diagrams — mermaid and excalidraw sit in the same card, because they are
     the same thing to a reader: a picture the document drew for itself. */
  .prose :global(.mermaid-diagram),
  .prose :global(.excalidraw-diagram) {
    margin: 28px 0;
    padding: 20px;
    overflow: auto;
    border: 1px solid var(--line);
    border-radius: 14px;
    background: var(--surface-solid);
    box-shadow: 0 18px 48px var(--shadow);
    text-align: center;
  }
  /* Las herramientas del diagrama, en su esquina: se ven al pasar por encima (y
     siempre en pantallas táctiles, donde no hay «encima»). */
  .prose :global(.mermaid-diagram),
  .prose :global(.excalidraw-diagram) { position: relative; }
  .prose :global(.diagram-tools) {
    position: absolute;
    top: 0.5rem;
    right: 0.5rem;
    z-index: 2;
    display: flex;
    gap: 0.25rem;
    opacity: 0;
    transition: opacity 0.15s ease;
  }
  .prose :global(.mermaid-diagram:hover .diagram-tools),
  .prose :global(.excalidraw-diagram:hover .diagram-tools),
  .prose :global(.diagram-tools:focus-within) { opacity: 1; }
  @media (hover: none) { .prose :global(.diagram-tools) { opacity: 1; } }
  .prose :global(.diagram-btn) {
    display: grid;
    place-items: center;
    width: 1.9rem;
    height: 1.9rem;
    padding: 0;
    border: 1px solid var(--line);
    border-radius: 8px;
    background: var(--surface-solid);
    color: var(--muted);
    cursor: pointer;
    box-shadow: 0 2px 8px var(--shadow);
  }
  .prose :global(.diagram-btn:hover) { color: var(--text); background: var(--hover); }
  .prose :global(.mermaid-diagram svg),
  .prose :global(.excalidraw-diagram svg) {
    max-width: 100%;
    height: auto;
  }
  /* A drawing is ink on paper: its strokes carry their own colours from the
     scene, and `currentColor` is only used by the note an unknown element
     leaves behind. */
  .prose :global(.excalidraw-diagram) { color: var(--muted); }
  .prose :global(.mermaid-error) {
    color: oklch(0.62 0.2 20);
    font-family: var(--sans);
  }

  /* a rendered todo is a control, not decoration (Phase 6) */
  .prose :global(input[type='checkbox']) {
    cursor: pointer;
    accent-color: var(--accent);
  }
  .prose.ticking :global(input[type='checkbox']) {
    cursor: progress;
    opacity: 0.6;
  }

  /* inside a chat bubble: no page column, no serif display size */
  .prose.compact {
    max-width: none;
    margin: 0;
    font-size: 0.86rem;
    line-height: 1.5;
  }
  .prose.compact :global(p) {
    margin: 0.25rem 0;
  }
  .prose.compact :global(p:first-child) {
    margin-top: 0;
  }
  .prose.compact :global(p:last-child) {
    margin-bottom: 0;
  }
  /* Headings come down with the body. Left at page scale a `##` inside a field
     is larger than the dialog's own title, which reads as the field shouting. */
  .prose.compact :global(h1) { font-size: 1.15rem; margin: 0.6rem 0 0.3rem; padding: 0; border: none; }
  .prose.compact :global(h2) { font-size: 1rem; margin: 0.7rem 0 0.3rem; padding: 0; border: none; }
  .prose.compact :global(h3),
  .prose.compact :global(h4) { font-size: 0.92rem; margin: 0.6rem 0 0.25rem; }
  .prose.compact :global(h1:first-child),
  .prose.compact :global(h2:first-child) { margin-top: 0; }
  .prose.compact :global(ul),
  .prose.compact :global(ol) { margin: 0.3rem 0; }
  .prose.compact :global(li) { margin: 0.15rem 0; }

  @media (max-width: 640px) {
    .prose {
      font-size: 16px;
    }
  }
</style>
