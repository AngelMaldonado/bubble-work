/**
 * Who owns the keyboard right now.
 *
 * A global shortcut has to know when to stay quiet: inside a field, a menu, a
 * dialog or the editor, keys already mean something, and stealing them is how
 * a shortcut becomes a surprise.
 *
 * It lives here and not inside a component because two ask — the omnibar and
 * the workspace switcher — and two copies of this list drift apart: one learns
 * to respect the editor and the other does not.
 */
export function isEditable(el: EventTarget | null): boolean {
  if (!(el instanceof HTMLElement)) return false;
  if (el.isContentEditable) return true;
  return (
    ['INPUT', 'TEXTAREA', 'SELECT'].includes(el.tagName) ||
    el.closest('[role="menu"]') !== null ||
    el.closest('[role="dialog"]') !== null ||
    el.closest('.cm-editor') !== null
  );
}
