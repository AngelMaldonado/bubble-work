/**
 * Pasting or dropping a file into a markdown editor.
 *
 * Once, for every editor: a thread's document, a bubble's brief and an inbox
 * note's body. Three copies of "what a pasted image is" drift apart, and the
 * one left behind is the one that one day uploads a PDF or writes the
 * reference in the wrong place.
 *
 * What it does NOT decide is where it is stored: that depends on who owns what
 * is being written. A thread and a bubble have a workspace, so the image goes
 * to its `assets/`, cited by the short path. A note has no workspace — not
 * having one is what makes it a note — so it is stored in the record itself,
 * cited by its URL. The caller provides `upload`; this only puts the reference
 * at the cursor.
 */
import type { MarkdownEditor } from './editor';
import { t } from './i18n';

/** The image a paste carries, or nothing.
 *
 *  Three ways a clipboard brings an image, and all three must be checked:
 *
 *  - as a FILE (`files`): a system screenshot;
 *  - as a file-kind ITEM (`items`): some browsers put it there and not in
 *    `files`;
 *  - as TEXT, a `data:image/…;base64,…` URL: what several screenshot tools and
 *    some browsers' "copy image" copy.
 *
 *  The third is what broke: it did not arrive as a file, so nobody intercepted
 *  it, and the editor pasted the base64 as is — hundreds of thousands of
 *  characters inside the text, which the server refused as too long. An image
 *  must never end up written INSIDE the markdown: it is uploaded and cited. */
export function pastedImage(e: ClipboardEvent): File | null {
  const data = e.clipboardData;
  if (!data) return null;

  const file = [...(data.files ?? [])].find((f) => f.type.startsWith('image/'));
  if (file) return file;

  for (const item of [...(data.items ?? [])]) {
    if (item.kind === 'file' && item.type.startsWith('image/')) {
      const f = item.getAsFile();
      if (f) return f;
    }
  }

  const text = data.getData('text/plain') || '';
  const html = data.getData('text/html') || '';
  const url =
    text.trim().match(/^data:image\/[a-z0-9.+-]+;base64,[a-z0-9+/=\s]+$/i)?.[0] ??
    html.match(/src=["'](data:image\/[a-z0-9.+-]+;base64,[a-z0-9+/=\s]+)["']/i)?.[1];
  return url ? fromDataUrl(url) : null;
}

/** The clipboard's image, read on demand — without a `paste` event.
 *
 *  A tablet has no Cmd+V, and whether the system "Paste" or the keyboard's
 *  clipboard arrives as a `paste` event with the image depends on the browser
 *  and keyboard (on a Samsung, it did not). `clipboard.read()` asks directly:
 *  Chrome asks for permission once; Safari and Firefox show a "Paste" to tap.
 *  HTTPS only.
 *
 *  Called INSIDE the click, with no `await` before: the user activation is
 *  what lets it read.
 *
 *  Returns `null` if there is no image; throws if the browser does not allow reading. */
export async function clipboardImage(): Promise<File | null> {
  if (!navigator.clipboard?.read) throw new Error(t('This browser does not allow reading the clipboard.'));
  for (const item of await navigator.clipboard.read()) {
    const type = item.types.find((t) => t.startsWith('image/'));
    if (type) {
      const blob = await item.getType(type);
      const ext = type.split('/')[1].replace('jpeg', 'jpg').replace(/\+.*/, '');
      return new File([blob], `imagen.${ext}`, { type });
    }
    // The same third way as in `pastedImage`: a base64 URL copied as text.
    if (item.types.includes('text/plain')) {
      const text = (await (await item.getType('text/plain')).text()).trim();
      if (/^data:image\//i.test(text)) {
        const f = fromDataUrl(text);
        if (f) return f;
      }
    }
  }
  return null;
}

/** Does offering "paste image" as a button make sense? Where the pointer is a
 *  finger and the clipboard can be read. With mouse and keyboard, Cmd+V
 *  already pastes, and one more button would be one more permission to ask. */
export function canPasteByButton(): boolean {
  return (
    typeof navigator !== 'undefined' &&
    !!navigator.clipboard?.read &&
    typeof matchMedia === 'function' &&
    matchMedia('(pointer: coarse)').matches
  );
}

/** A `data:` URL turned into a real file, to upload like any other. The
 *  `imagen.*` file name is stored data, not UI text. */
function fromDataUrl(url: string): File | null {
  const m = url.match(/^data:(image\/[a-z0-9.+-]+);base64,(.*)$/is);
  if (!m) return null;
  try {
    const bin = atob(m[2].replace(/\s+/g, ''));
    const bytes = new Uint8Array(bin.length);
    for (let i = 0; i < bin.length; i++) bytes[i] = bin.charCodeAt(i);
    const ext = m[1].split('/')[1].replace('jpeg', 'jpg').replace(/\+.*/, '');
    return new File([bytes], `imagen.${ext}`, { type: m[1] });
  } catch {
    return null;
  }
}

/** The file dropped on it, or nothing. */
export function droppedFile(e: DragEvent): File | null {
  return [...(e.dataTransfer?.files ?? [])][0] ?? null;
}

/** Uploads and writes the reference at the cursor. Returns the resulting
 *  markdown, or nothing if nothing was written.
 *
 *  An image is EMBEDDED — `![name](path)`, shown inside the document — and an
 *  attached document is LINKED — `[report.pdf](path)`, opened —. The server
 *  says which, in `image`: the list of image extensions lives in
 *  `internal/tree/layout.go` and a copy here would be a second list to keep.
 *
 *  The full name, with extension, for an attachment: `report` does not say it
 *  is a PDF, and it is all a passer-by will read. The fallback labels are
 *  written into the document, so they are data, not UI text. */
export async function insertAttachment(
  editor: MarkdownEditor | null,
  file: File,
  upload: (file: File) => Promise<{ path: string; image?: boolean } | null | void>,
): Promise<string | null> {
  const out = await upload(file);
  const path = out?.path;
  if (!path || !editor) return null;
  const image = out?.image ?? file.type.startsWith('image/');
  const label = image ? file.name.replace(/\.[^.]+$/, '') || 'imagen' : file.name || 'adjunto';
  const at = editor.cursor();
  const text = image ? `![${label}](${path})` : `[${label}](${path})`;
  editor.replace(at, at, text, text.length);
  return editor.value();
}
