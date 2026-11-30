// Opening a chat about something: the screen that asks (a pitch's "Plan")
// leaves what to cite and the mode, goes to a new chat, and the chat takes it
// once, as if the person had cited it with @.
import type { GrillMode, GrillRef } from './api';
import { chatUrl } from './routes';

export type ChatSeed = { refs: GrillRef[]; mode: GrillMode };

let pending: ChatSeed | null = null;
/** `n` is bumped on every seed, so an open new chat notices one left for it;
 *  `on`: chats exist here (Grill Me is on for the team in view), set by App. */
export const chatSeed = $state({ n: 0, on: false });

/** Go to a new chat that starts citing `seed.refs`, in `seed.mode`. */
export function openChatWith(seed: ChatSeed) {
  pending = seed;
  chatSeed.n++;
  if (location.pathname !== chatUrl()) {
    history.pushState({}, '', chatUrl());
    dispatchEvent(new PopStateEvent('popstate'));
  }
}

/** What was left for the next new chat; taken once. */
export function takeChatSeed(): ChatSeed | null {
  const s = pending;
  pending = null;
  return s;
}

/** Plan a pitch in a new chat: it goes as a citation, in planning mode. */
export function planPitch(p: { id: string; title: string }) {
  openChatWith({ mode: 'plan', refs: [{ kind: 'pitch', id: p.id, label: p.title }] });
}
