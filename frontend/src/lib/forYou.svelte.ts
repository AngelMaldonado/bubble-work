import { api, type ForYouItem } from './api';
import { askersOf } from './forYou';
import { resource } from './resource.svelte';

/** A fallback for what the stream does not tell us (a grill addressed to me
 *  may not reach my stream). Only while the tab is visible. */
const EVERY = 60_000;

/** What waits on my answers: read on sign-in, again when grills or Grill Me
 *  chats change, and on a timer. Quiet on failure: a server without the route
 *  leaves the list empty. Must be created while a component initialises. */
export function createForYou(owner: () => string) {
  const list = resource<ForYouItem[]>(() => (owner() ? api.forYou() : Promise.resolve([])), {
    initial: [], key: owner, debounce: 600,
    watch: ['artifacts', 'artifact_entries', 'grillme_sessions', 'grillme_messages'],
  });

  $effect(() => {
    if (!owner()) return;
    const visible = () => document.visibilityState === 'visible';
    const tick = setInterval(() => { if (visible()) void list.reload(); }, EVERY);
    const back = () => { if (visible()) void list.reload(); };
    document.addEventListener('visibilitychange', back);
    return () => {
      clearInterval(tick);
      document.removeEventListener('visibilitychange', back);
    };
  });

  const items = $derived(list.data ?? []);
  const askers = $derived(askersOf(items));
  return {
    get items() { return items; },
    get askers() { return askers; },
    reload: () => list.reload(),
  };
}
