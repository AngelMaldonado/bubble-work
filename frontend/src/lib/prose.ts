// Post-processing for rendered markdown, shared by everything that shows a
// document: a thread's document, a wiki page, anything else that comes later.
//
// The SERVER renders markdown to HTML (internal/md, goldmark), so the browser's
// job is only what HTML cannot express on its own: diagrams, the headings a table
// of contents needs, and making a checkbox a real control. It lives here rather
// than in a component because "the same render" has to mean the same code, not
// two copies that agree today.
import { t } from './i18n';

/** maximize-2, from lucide: the button to view a diagram large. */
const FULL_ICON =
  '<svg xmlns="http://www.w3.org/2000/svg" width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M15 3h6v6"/><path d="m21 3-7 7"/><path d="m3 21 7-7"/><path d="M9 21H3v-6"/></svg>';

/**
 * A diagram's tools, in its corner: view it large (Prose handles it, by
 * delegation) and whatever another adds (commenting it, in Grill Me).
 * `data-source` keeps what it came from, for whoever wants to quote it.
 */
function diagramTools(holder: HTMLElement, source: string) {
  holder.dataset.source = source;
  const tools = document.createElement('div');
  tools.className = 'diagram-tools';
  const full = document.createElement('button');
  full.type = 'button';
  full.className = 'diagram-btn';
  full.dataset.diagram = 'full';
  full.title = t('View large');
  full.setAttribute('aria-label', t('View the diagram large'));
  full.innerHTML = FULL_ICON;
  tools.append(full);
  holder.prepend(tools);
}

/**
 * Replace ```excalidraw blocks with the drawing they describe.
 *
 * Same shape as the mermaid pass and lazy for the same reason: roughjs and the
 * renderer only load once a document actually contains a drawing.
 */
export async function renderExcalidraw(el: HTMLElement): Promise<void> {
  const blocks = [...el.querySelectorAll<HTMLElement>('pre > code.language-excalidraw')];
  if (!blocks.length) return;
  const { sceneToSvg } = await import('./excalidraw');
  for (const code of blocks) {
    const pre = code.parentElement;
    if (!pre) continue;
    const holder = document.createElement('div');
    holder.className = 'excalidraw-diagram';
    try {
      holder.append(sceneToSvg(JSON.parse(code.textContent ?? '{}')));
      diagramTools(holder, code.textContent ?? '');
    } catch (err) {
      // A scene that will not parse is a broken document, not a broken app: say
      // which one and leave the rest of the page alone.
      holder.innerHTML = `<div class="mermaid-error">excalidraw: ${String(err)}</div>`;
    }
    pre.replaceWith(holder);
  }
}

export interface Heading {
  id: string;
  title: string;
  depth: number;
}

// eslint-disable-next-line @typescript-eslint/no-explicit-any
let mermaidAPI: any = null;
let mmdSeq = 0;

/**
 * Replace ```mermaid code blocks with rendered SVG (mds-style), lazy-loading
 * mermaid only when a diagram is actually present — it is the single heaviest
 * dependency in the bundle and most documents have none.
 */
export async function renderMermaid(el: HTMLElement): Promise<void> {
  const blocks = [...el.querySelectorAll<HTMLElement>('pre > code.language-mermaid')];
  if (!blocks.length) return;
  mermaidAPI ||= (await import('mermaid')).default;
  const dark = document.documentElement.dataset.mode === 'dark';
  mermaidAPI.initialize({ startOnLoad: false, theme: dark ? 'dark' : 'default', securityLevel: 'strict' });
  for (const code of blocks) {
    const pre = code.parentElement;
    if (!pre) continue;
    const holder = document.createElement('div');
    holder.className = 'mermaid-diagram';
    try {
      const { svg } = await mermaidAPI.render(`mmd-${++mmdSeq}`, code.textContent ?? '');
      holder.innerHTML = svg;
      diagramTools(holder, code.textContent ?? '');
    } catch (err) {
      holder.innerHTML = `<div class="mermaid-error">${String(err)}</div>`;
    }
    pre.replaceWith(holder);
  }
}

/** Extract the rendered headings, for a table of contents or a minimap. */
export function extractHeadings(el: HTMLElement): Heading[] {
  const hs = [...el.querySelectorAll<HTMLElement>('h1, h2, h3')].filter((h) => h.id);
  const levels = hs.map((h) => Number(h.tagName[1]));
  const min = levels.length ? Math.min(...levels) : 1;
  return hs.map((h) => ({
    id: h.id,
    // strip a leading emoji/symbol/checkbox (e.g. ⬜) so the TOC reads cleanly
    title: (h.textContent ?? '').replace(/^[^\p{L}\p{N}]+/u, '').trim(),
    depth: Number(h.tagName[1]) - min,
  }));
}

/**
 * goldmark writes checkboxes as `<input type=checkbox disabled>`, and a disabled
 * input receives no mouse events at all — so an inline todo would look like a
 * control and be dead. Plane's own taskList shape is not disabled, hence "if
 * present". Re-run on every render: {@html} replaces the nodes.
 *
 * Every checkbox in the document, not a blessed section: the server counts and
 * toggles boxes ANYWHERE, so scoping them here would make live controls look
 * dead for no reason.
 */
export function enableCheckboxes(el: HTMLElement, writable = false): void {
  for (const box of el.querySelectorAll<HTMLInputElement>('input[type=checkbox]')) {
    box.disabled = !writable || !box.hasAttribute('data-todo-index');
  }
}

/** Pictures that need a token, drawn anyway.
 *
 *  A workspace's images are as private as its writing, so the route that serves
 *  them requires the Authorization header — and an `<img>` cannot send one. It
 *  is not a bug in the route: dropping the guard would make every picture public
 *  to anybody with the URL, and putting the token in the URL would leave it in
 *  the history and in every copied link.
 *
 *  So the fetch happens here, with the header, and the bytes become a blob URL
 *  the browser can draw. Cached by path for the life of the tab: the same
 *  diagram appears in a document that re-renders on every keystroke of a
 *  preview, and one request per keystroke is one request per keystroke.
 */
const drawn = new Map<string, Promise<string>>();

export async function showImages(el: HTMLElement, token: string): Promise<void> {
  const imgs = [...el.querySelectorAll<HTMLImageElement>('img[src^="/api/workspaces/"]')];
  await Promise.all(
    imgs.map(async (img) => {
      const src = img.getAttribute('src');
      if (!src) return;
      let job = drawn.get(src);
      if (!job) {
        job = fetch(src, { headers: token ? { Authorization: token } : {} })
          .then((r) => (r.ok ? r.blob() : Promise.reject(new Error(String(r.status)))))
          .then((b) => URL.createObjectURL(b));
        drawn.set(src, job);
        // A failure must not be cached: the next render should ask again rather
        // than remember a broken picture for the rest of the session.
        job.catch(() => drawn.delete(src));
      }
      try {
        img.src = await job;
      } catch {
        // Leave the original src. The browser draws its own broken-image mark,
        // which is the truth: that file is not there.
      }
    }),
  );
}

/** Attachments that are not images, as little boxes that open.
 *
 *  Same problem as images and same way out: the route requires the
 *  authorization header and an `<a href>` does not send it, so the browser
 *  would get a 401 on click. They are downloaded here, with the header, and the
 *  link points at the blob instead — which does open in a tab.
 *
 *  They are marked with `data-attachment` so the stylesheet draws them as a
 *  box. Nobody marks them by hand: a box IS a reference in the document, and a
 *  separate list would drift from what the markdown says. Deleting the
 *  reference removes the box, which is what one expects.
 */
export async function showAttachments(el: HTMLElement, token: string): Promise<void> {
  const links = [
    ...el.querySelectorAll<HTMLAnchorElement>('a[href^="/api/workspaces/"][href*="/file?path="]'),
  ];
  await Promise.all(
    links.map(async (a) => {
      const href = a.getAttribute('href');
      if (!href) return;
      a.dataset.attachment = '';
      let job = drawn.get(href);
      if (!job) {
        job = fetch(href, { headers: token ? { Authorization: token } : {} })
          .then((r) => (r.ok ? r.blob() : Promise.reject(new Error(String(r.status)))))
          .then((b) => URL.createObjectURL(b));
        drawn.set(href, job);
        job.catch(() => drawn.delete(href));
      }
      try {
        a.href = await job;
        // In another tab: a PDF opening on top would sweep away what was
        // being written.
        a.target = '_blank';
        a.rel = 'noopener';
      } catch {
        // The original path stays and the click will give 401 or 404 — which
        // is the truth: that file is not there. ('roto' is a CSS hook, not text.)
        a.dataset.attachment = 'roto';
      }
    }),
  );
}

/** Pictures arrive folded: a one-line chip that opens them in place.
 *
 *  A screenshot drawn at full width pushes the writing off the screen, and a
 *  document with five of them is mostly pictures nobody asked to see right now.
 *  So every raster image becomes a chip — its alt text, or its file name when the
 *  writer gave none — and a click opens it where it stands; another closes it.
 *
 *  Diagrams are NOT folded: mermaid and excalidraw are the part of a document
 *  people read first, and they are not <img> anyway.
 *
 *  Nothing is remembered: {@html} replaces the nodes on every render, and every
 *  render starts folded. That is the point, not a limitation. Idempotent, so a
 *  second pass over the same nodes changes nothing.
 */
export function foldImages(el: HTMLElement): void {
  for (const img of el.querySelectorAll<HTMLImageElement>('img')) {
    if (img.dataset.folded !== undefined) continue;
    img.dataset.folded = '';
    img.hidden = true;
    const chip = document.createElement('button');
    chip.type = 'button';
    chip.className = 'img-chip';
    chip.setAttribute('aria-expanded', 'false');
    // The 3D image icon, as in the rest of the app: the button's hover lights
    // it (app.css, `.icon`).
    const icon = document.createElement('span');
    icon.className = 'icon';
    icon.setAttribute('aria-hidden', 'true');
    for (const v of ['clay', 'color']) {
      const pic = document.createElement('img');
      pic.className = v === 'clay' ? 'still' : 'glow';
      pic.src = `/i3d/image-${v}.png`;
      pic.alt = '';
      icon.append(pic);
    }
    chip.append(icon, document.createTextNode(imageLabel(img)));
    chip.addEventListener('click', (e) => {
      // The article's own click delegation is for checkboxes; a chip is not one.
      e.stopPropagation();
      img.hidden = !img.hidden;
      chip.setAttribute('aria-expanded', String(!img.hidden));
    });
    img.before(chip);
  }
}

/** alt text, else the file name — of `assets/x.png` inside a `?path=` too. */
export function imageLabel(img: HTMLImageElement): string {
  const alt = img.getAttribute('alt')?.trim();
  if (alt) return alt;
  const src = img.getAttribute('src') ?? '';
  try {
    const u = new URL(src, location.origin);
    const p = u.searchParams.get('path') ?? u.pathname;
    return decodeURIComponent(p.split('/').pop() || '') || t('image');
  } catch {
    return t('image');
  }
}

/** The derived table of contents scrolls like the heading rail does, instead of
 *  writing a `#fragment` into an address that names a screen. */
export function wireToc(el: HTMLElement): void {
  for (const a of el.querySelectorAll<HTMLAnchorElement>('details.doc-toc a[href^="#"]')) {
    a.addEventListener('click', (e) => {
      e.preventDefault();
      e.stopPropagation();
      const id = decodeURIComponent(a.getAttribute('href')!.slice(1));
      document.getElementById(id)?.scrollIntoView({ behavior: 'smooth', block: 'start' });
    });
  }
}
