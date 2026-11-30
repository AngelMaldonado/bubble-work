/**
 * What the viewer chose: a preference and a "where you were".
 *
 * The project filter of the All board also lived here — chips over the bands —
 * and was removed entirely: in All, what is asked for is to see EVERYTHING
 * together, and limiting it to a few projects is looking at a project again,
 * which the left column does with one click and without hiding anything.
 *
 * Neither goes in the address, the same decision v0 made for the same reason:
 * the address carries WHAT you are looking at — a board, a thread, a page — and
 * that is why it can be sent to someone. A link dragging along the sender's
 * collapsed column would show whoever opens it an app that is not theirs.
 */

/**
 * Whether the left column is collapsed.
 *
 * In `localStorage` because it is a PREFERENCE: whoever works with a narrow
 * column wants it narrow tomorrow, and collapsing it again on every reload is
 * asking them to repeat a decision already made.
 */
const RAIL_KEY = 'bw.rail';

export const rail = {
  get(): boolean {
    try {
      return localStorage.getItem(RAIL_KEY) === '1';
    } catch {
      // A private tab, or a browser that blocks storage, opens with the wide
      // column — which is the default, not an error.
      return false;
    }
  },
  set(on: boolean): void {
    try {
      localStorage.setItem(RAIL_KEY, on ? '1' : '0');
    } catch {
      // Without storage, the choice holds for this session. No reason not to
      // be able to collapse it.
    }
  },
};

/**
 * How wide the open left column is, in px. Dragged by its edge; a preference
 * like the rail.
 */
const SIDE_W_KEY = 'bw.sidebar-w';
export const SIDE_W = { min: 220, max: 440, start: 280 };
export const sidebarWidth = {
  get(): number {
    try {
      const n = Number(localStorage.getItem(SIDE_W_KEY));
      if (n >= SIDE_W.min && n <= SIDE_W.max) return n;
    } catch {
      // the default width
    }
    return SIDE_W.start;
  },
  set(px: number): void {
    try {
      localStorage.setItem(SIDE_W_KEY, String(Math.round(px)));
    } catch {
      // without storage, it holds for this session
    }
  },
};

/**
 * Whether the projects list in the left column is folded. A preference like
 * the rail, and kept the same way.
 */
const PROJECTS_KEY = 'bw.projects-folded';

export const projectsFolded = {
  get(): boolean {
    try {
      return localStorage.getItem(PROJECTS_KEY) === '1';
    } catch {
      return false;
    }
  },
  set(on: boolean): void {
    try {
      localStorage.setItem(PROJECTS_KEY, on ? '1' : '0');
    } catch {
      // without storage, it holds for this session
    }
  },
};

/** Whether the chats list in the left column is folded, like the projects. */
const CHATS_KEY = 'bw.chats-folded';

export const chatsFolded = {
  get(): boolean {
    try {
      return localStorage.getItem(CHATS_KEY) === '1';
    } catch {
      return false;
    }
  },
  set(on: boolean): void {
    try {
      localStorage.setItem(CHATS_KEY, on ? '1' : '0');
    } catch {
      // without storage, it holds for this session
    }
  },
};

/**
 * Which bubble was open when you went to a thread.
 *
 * In `sessionStorage`, not next to the above: this is NOT a preference, it is
 * where you were — it holds for this tab and this while, and finding it
 * tomorrow when opening the board would be a window nobody asked for.
 */
const OPEN_KEY = 'bw.open-bubble';

export const lastOpenBubble = {
  get(): string {
    try {
      return sessionStorage.getItem(OPEN_KEY) ?? '';
    } catch {
      return '';
    }
  },
  set(id: string): void {
    try {
      if (id) sessionStorage.setItem(OPEN_KEY, id);
      else sessionStorage.removeItem(OPEN_KEY);
    } catch {
      // same as above: without storage, the board opens without a drawer
    }
  },
};

/**
 * Where to return in the planner after opening a thread from a card.
 *
 * In `sessionStorage`, like the board's open bubble: it is "where you were" in
 * this tab, not a preference. Written on leaving and CONSUMED on returning —
 * reading it twice would reopen the card every time someone enters the planner.
 */
const RETURN_KEY = 'bw.planner-return';

// `face` values are stored identifiers, not text.
export type PlannerReturn = { card: string; face: 'plan' | 'hilos'; scroll: number };

export const plannerReturn = {
  set(v: PlannerReturn): void {
    try {
      sessionStorage.setItem(RETURN_KEY, JSON.stringify(v));
    } catch {
      // without session storage, returning leaves the planner as it was
    }
  },
  peek(): PlannerReturn | null {
    try {
      return JSON.parse(sessionStorage.getItem(RETURN_KEY) ?? 'null');
    } catch {
      return null;
    }
  },
  clear(): void {
    try {
      sessionStorage.removeItem(RETURN_KEY);
    } catch {
      // nothing to clear
    }
  },
};

/**
 * What the planner is hiding right now.
 *
 * FILTER, not search: ⌘K navigates — takes you to a card, a thread, a page —
 * and this hides from the board what does not match, without moving you. Two
 * surfaces because they are two different questions: "take me to this" and
 * "show me only this".
 *
 * In `localStorage`, like the order of columns and panels, for the same
 * reason: arranging my board is not arranging everyone else's. And in the
 * browser, not the address: a link dragging along the sender's filters would
 * show whoever opens it a board with hidden things and no clue why.
 */
const PLANNER_KEY = 'bw.planner-filters';

export type PlannerFilters = {
  /** free text, against the card's name */
  q: string;
  /** workspace id */
  project: string;
  /** person id */
  owner: string;
  /** objective id; `none` is "no objective", which is an answer */
  objective: string;
  /** the heat band: hot, dormant, rip, closed */
  band: string;
};

export const NO_FILTERS: PlannerFilters = {
  q: '',
  project: '',
  owner: '',
  objective: '',
  band: '',
};

export const plannerFilters = {
  get(): PlannerFilters {
    try {
      const raw = JSON.parse(localStorage.getItem(PLANNER_KEY) ?? 'null');
      return raw && typeof raw === 'object' ? { ...NO_FILTERS, ...raw } : { ...NO_FILTERS };
    } catch {
      // Without storage, the board opens hiding nothing — which is the default,
      // not an error.
      return { ...NO_FILTERS };
    }
  },
  set(v: PlannerFilters): void {
    try {
      localStorage.setItem(PLANNER_KEY, JSON.stringify(v));
    } catch {
      // holds for this session
    }
  },
};
