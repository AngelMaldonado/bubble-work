// Where a text is saved is decided by the document it was READ from, never by
// what happens to be on screen when the save fires.
//
// One editor serves every file of a thread (and every page of the wiki). A save
// that chose its target from the current selection, with the hash of whatever
// was loaded last, wrote a page's text over the thread's own document when the
// selection changed while the text travelled. The key names the document; the
// hash is the one this screen last read or wrote it at. Without both, nothing
// is written.

export const docKey = (workspace: string, path: string) => `${workspace}/${path}`;

/** A key back into its workspace and path. Workspace ids carry no `/`. */
export function splitDocKey(key: string): { workspace: string; path: string } | null {
  const at = key.indexOf('/');
  if (at <= 0 || at === key.length - 1) return null;
  return { workspace: key.slice(0, at), path: key.slice(at + 1) };
}

export type DocTarget = { workspace: string; path: string; base: string };

/** The hash each document was last read or written at, by key. */
export class DocBases {
  private hashes = new Map<string, string>();

  seen(doc: { workspace: string; path: string; hash: string }) {
    this.hashes.set(docKey(doc.workspace, doc.path), doc.hash);
  }

  /** Where a text read from `key` is written, or null when this screen never
   *  read that document: a text with no document of its own goes nowhere. */
  target(key: string): DocTarget | null {
    const where = splitDocKey(key);
    const base = this.hashes.get(key);
    return where && base ? { ...where, base } : null;
  }
}
