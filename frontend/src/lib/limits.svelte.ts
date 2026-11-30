/**
 * How much fits in each field, said BEFORE saving.
 *
 * The server refuses what does not fit, and did so correctly — with a 400
 * nobody saw. This screen saves by itself: on pausing typing, leaving a field,
 * closing a panel. A refusal at that moment has nowhere to appear, and what had
 * been written was lost on reload with nothing having said so. The worst thing
 * an editor can do.
 *
 * So the cap is shown while typing — near it, how much is left; past it, by how
 * much — and what does not fit is not sent: it stays in the field, in red,
 * until someone trims it.
 *
 * The caps come from the server's schema (`/api/limits`), not a copy here: two
 * lists drift apart, and the one left behind says "fits" about something that
 * will be refused.
 */
import type { Attachment } from 'svelte/attachments';
import { api } from './api';
import { i18n, t } from './i18n';

let table = $state<Record<string, number>>({});
/** The extensions the server accepts in `assets/`, for the file dialog. Empty
 *  while unknown: an empty `accept` lets anything be chosen and the server
 *  answer, which is better than filtering by a guessed list. */
let uploads = $state<string[]>([]);
let asking: Promise<void> | null = null;

/** Asks for the caps once. Without a session yet it fails, and is asked again
 *  on next use; meanwhile nothing is flagged and the server still decides. */
function ready(): Promise<void> {
  asking ??= api
    .limits()
    .then((t) => {
      table = t.fields ?? {};
      uploads = t.accept ?? [];
    })
    .catch(() => {
      asking = null;
    });
  return asking;
}

/** What the file dialog should offer: `.png,.pdf,…`. Empty while unknown,
 *  which lets anything be chosen — the server still decides. */
export function acceptUploads(): string {
  ready();
  return uploads.join(',');
}

/** How much fits in `collection.field`, or 0 if not known (yet). */
export function limitOf(key: string): number {
  ready();
  return table[key] ?? 0;
}

export type Fit = { used: number; max: number; over: number; near: boolean };

/** How a text stands against its cap. `null` if that field has no known cap.
 *
 *  The server counts CHARACTERS (runes), and `length` counts UTF-16 units: an
 *  emoji counts two. Counting runes on every keystroke over two million
 *  characters is not free, so it counts cheaply and only counts properly near
 *  the cap — far from it, the difference does not change the answer. */
export function fit(key: string, value: string | null | undefined): Fit | null {
  const max = limitOf(key);
  if (!max) return null;
  const text = value ?? '';
  let used = text.length;
  if (used >= max * 0.9) {
    used = 0;
    for (const _ of text) used++;
  }
  return { used, max, over: Math.max(0, used - max), near: used >= max * 0.9 };
}

const n = (x: number) => x.toLocaleString(i18n.lang);

/** What is said to whoever went over. What happens, by how much, and what to do. */
export function overText(f: Fit): string {
  return t("It is over by {over} characters ({used} of {max}). It won't save like this: trim it.", {
    over: n(f.over),
    used: n(f.used),
    max: n(f.max),
  });
}

/** The message if `value` does not fit in `key`; `null` if it fits. For code
 *  that saves without a `limited` field: a panel that saves on closing. */
export function tooLong(key: string, value: string | null | undefined): string | null {
  const f = fit(key, value);
  return f && f.over ? overText(f) : null;
}

/**
 * A field that knows its cap: `{@attach limited('bubbles.name')}`.
 *
 * - Near the cap it shows how much is left; past it, by how much, below the
 *   field and in red — for as long as it lasts, wherever the focus is.
 * - Past it, it does NOT let the field save, whatever the saving gesture here:
 *   Enter (or ⌘/Ctrl+Enter in a textarea), leaving the field, `change` or
 *   submitting the form. The text stays where it is.
 *
 * The latter is done by stopping the event before it reaches whoever saves,
 * instead of asking every field to check: there are thirty fields, and the one
 * that forgets to check is the one that silently loses something again.
 */
export function limited(key: string): Attachment<HTMLElement> {
  return (el) => {
    const input = el instanceof HTMLInputElement || el instanceof HTMLTextAreaElement ? el : null;
    const read = () => (input ? input.value : (el.textContent ?? ''));

    // In the top layer (`popover`), not next to the field: fields live inside
    // flex, dialogs and cards with `overflow: hidden`, and a hint that gets
    // clipped or shifts the row warns of nothing.
    const hint = document.createElement('div');
    hint.className = 'limit-hint';
    hint.setAttribute('popover', 'manual');
    hint.setAttribute('role', 'status');
    hint.setAttribute('aria-live', 'polite');
    document.body.append(hint);

    let state: Fit | null = null;
    const over = () => !!state?.over;

    const place = () => {
      const r = el.getBoundingClientRect();
      hint.style.left = `${Math.max(8, r.left)}px`;
      hint.style.top = `${r.bottom + 4}px`;
      hint.style.maxWidth = `${Math.max(220, r.width)}px`;
    };

    const update = () => {
      state = fit(key, read());
      const bad = over();
      input?.setCustomValidity(bad ? overText(state!) : '');
      if (bad) el.setAttribute('aria-invalid', 'true');
      else el.removeAttribute('aria-invalid');

      const show = !!state && el.isConnected && (bad || (state.near && document.activeElement === el));
      if (!show) {
        if (hint.matches(':popover-open')) hint.hidePopover();
        return;
      }
      hint.textContent = bad ? overText(state!) : `${n(state!.used)} / ${n(state!.max)}`;
      hint.classList.toggle('over', bad);
      place();
      if (!hint.matches(':popover-open')) hint.showPopover();
    };

    /** An attempt to save what does not fit: it is stopped, and said again. */
    const refuse = (e: Event) => {
      e.preventDefault();
      e.stopImmediatePropagation();
      hint.classList.remove('nudge');
      void hint.offsetWidth; // restarts the animation
      hint.classList.add('nudge');
    };

    const onKey = (e: KeyboardEvent) => {
      if (e.key !== 'Enter' || !over()) return;
      // In a textarea, Enter alone is a line break, not a save.
      if (el instanceof HTMLTextAreaElement && !(e.metaKey || e.ctrlKey)) return;
      if (e.shiftKey && !(e.metaKey || e.ctrlKey)) return;
      refuse(e);
    };
    const onLeave = (e: Event) => {
      if (over()) refuse(e);
      else update();
    };
    const onSubmit = (e: Event) => {
      update();
      if (over()) refuse(e);
    };
    const onMove = () => {
      if (hint.matches(':popover-open')) place();
    };

    // In CAPTURE: on the field itself, capture listeners run before the
    // `onblur`/`onchange` that save, and `stopImmediatePropagation` skips them.
    el.addEventListener('input', update);
    el.addEventListener('focus', update);
    el.addEventListener('keydown', onKey, true);
    el.addEventListener('blur', onLeave, true);
    el.addEventListener('change', onLeave, true);
    const form = input?.form ?? null;
    form?.addEventListener('submit', onSubmit, true);
    window.addEventListener('scroll', onMove, true);
    window.addEventListener('resize', onMove);

    // A field that arrives already over — brought from the server before a cap
    // was lowered — is flagged on appearing, not on the first keystroke.
    ready().then(update);
    // `bind:value` changes the value without an `input` event (opening another card).
    const watch = new MutationObserver(update);
    if (!input) watch.observe(el, { characterData: true, subtree: true, childList: true });

    return () => {
      el.removeEventListener('input', update);
      el.removeEventListener('focus', update);
      el.removeEventListener('keydown', onKey, true);
      el.removeEventListener('blur', onLeave, true);
      el.removeEventListener('change', onLeave, true);
      form?.removeEventListener('submit', onSubmit, true);
      window.removeEventListener('scroll', onMove, true);
      window.removeEventListener('resize', onMove);
      watch.disconnect();
      hint.remove();
    };
  };
}
