// Focus: what I am doing in the ongoing cycle, and nothing else.
//
// A view over the board, never a filter saved into it: my threads that are
// committed, in progress or in review, the bubbles that hold them, and the
// open bubbles I own. Everything else is still there when focus goes off.
import type { Board } from './api';

/** The state groups that mean "on it now". */
const DOING = new Set(['unstarted', 'started', 'review']);

export function focusBoard(board: Board, me: string): Board {
  const threads = board.threads.filter((t) => DOING.has(t.state_group ?? '') && (t.assignees ?? []).includes(me));
  const holding = new Set(threads.map((t) => t.bubble).filter(Boolean));
  const bubbles = board.bubbles.filter((b) => holding.has(b.id) || (!b.closed && (b.owners ?? []).includes(me)));
  const ids = new Set(threads.map((t) => t.id));
  const links = board.links?.filter((l) => ids.has(l.from) && ids.has(l.to));
  return { ...board, threads, bubbles, ...(board.links ? { links } : {}) };
}
