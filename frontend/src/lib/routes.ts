/**
 * The URL is the state, not a copy of it.
 *
 * Until now a view was a variable: opening a thread set `open`, and reloading
 * put you back on the board because the variable was gone and the address had
 * never said otherwise. That is fine for a mock and wrong for a product — a
 * screen you cannot link to is a screen you cannot send anybody.
 *
 * The shape reads as what it is:
 *
 *     /everything                  every workspace's bubbles on one board
 *     /w/alpha                     the board of a workspace
 *     /w/alpha/t/14                thread #14 of that workspace
 *     /w/alpha/wiki/docs/adr.md    a page in its wiki
 *     /planner                     the department's planner — no workspace
 *     /dump                        the team's Dump: a lead triages it, a member reads it
 *     /inbox                       the bets I own, as cards
 *     /sequence                    the execution sequence, as the viewer sees it
 *     /flow                        a team's iterations and flow metrics
 *     /prompts/agents/operators    what the AI is told: AGENTS.md, the system prompts, the tools
 *     /settings/tokens             settings, one tab per address
 *     /artifact/<id>               an ephemeral artifact (a grill), where it is answered
 *     /chats/<id>                  a chat with the AI (Grill Me); /chats starts a new one
 *
 * The slug and the seq, not ids: both are what people already say out loud
 * ("alpha, catorce"), both are stable, and an id in an address is a string
 * nobody can check against what they are looking at.
 */
export type Route =
  | { kind: 'board'; slug?: string }
  | { kind: 'all' }
  | { kind: 'thread'; slug: string; seq: number }
  | { kind: 'wiki'; slug: string; page: string }
  | { kind: 'planner' }
  | { kind: 'dump' }
  | { kind: 'inbox' }
  | { kind: 'inventory' }
  | { kind: 'sequence' }
  | { kind: 'roadmap' }
  | { kind: 'flow' }
  | { kind: 'prompts'; key: string }
  | { kind: 'settings'; tab: string }
  | { kind: 'artifact'; id: string }
  | { kind: 'chat'; id: string }
  | { kind: 'bwlogin'; code: string }
  | { kind: 'report'; id: string }
  | { kind: 'space' }
  | { kind: 'publicBoard'; token: string };

export function parse(pathname: string): Route {
  const p = pathname.replace(/\/+$/, '') || '/';
  if (p === '/planner') return { kind: 'planner' };
  if (p === '/dump') return { kind: 'dump' };
  if (p === '/inbox') return { kind: 'inbox' };
  if (p === '/inventory') return { kind: 'inventory' };
  if (p === '/sequence') return { kind: 'sequence' };
  if (p === '/roadmap') return { kind: 'roadmap' };
  if (p === '/flow') return { kind: 'flow' };
  if (p === '/space') return { kind: 'space' };
  // Standalone public board view: capability token in the path, no sign-in required.
  const pub = p.match(/^\/public\/([A-Za-z0-9_-]+)$/);
  if (pub) return { kind: 'publicBoard', token: pub[1] };
  // An ephemeral artifact by its id: it has no number or stable name, and it
  // is the link an agent gives the person to answer.
  const art = p.match(/^\/artifact\/([a-z0-9]+)$/);
  if (art) return { kind: 'artifact', id: art[1] };
  // A Report by its id; without one, your newest. The link `bw collect` prints.
  const rep = p.match(/^\/report(?:\/([a-z0-9]+))?$/);
  if (rep) return { kind: 'report', id: rep[1] ?? '' };
  // A `bw login` waiting for its person: the link bw prints.
  const bw = p.match(/^\/bw\/([A-Za-z0-9]{4}-?[A-Za-z0-9]{4})$/);
  if (bw) return { kind: 'bwlogin', code: bw[1].toUpperCase() };
  // A chat with the AI by its id; without one, a new chat.
  const chat = p.match(/^\/chats(?:\/([a-z0-9]+))?$/);
  if (chat) return { kind: 'chat', id: chat[1] ?? '' };
  // Everything the AI is told, including the two AGENTS.md (one per role).
  const pr = p.match(/^\/prompts(?:\/(.+))?$/);
  if (pr) return { kind: 'prompts', key: pr[1] ? decodeURIComponent(pr[1]) : '' };
  // The tab is in the address: "look at your tokens" is a link, not
  // instructions. Empty, the screen picks the first one you may see.
  const set = p.match(/^\/settings(?:\/([a-z-]+))?$/);
  if (set) return { kind: 'settings', tab: set[1] ?? '' };
  // Everything is an ADDRESS, not a saved filter: a screen that cannot be
  // linked to cannot be sent to anybody.
  if (p === '/everything') return { kind: 'all' };

  const m = p.match(/^\/w\/([^/]+)(?:\/(t|wiki)(?:\/(.*))?)?$/);
  if (!m) return { kind: 'board' };
  const [, slug, what, rest = ''] = m;
  if (what === 't' && /^\d+$/.test(rest)) return { kind: 'thread', slug, seq: Number(rest) };
  // The wiki's rest IS a path, slashes and all, so it is decoded whole rather
  // than split: `docs/arquitectura/overview.md` is one thing, not three.
  if (what === 'wiki') return { kind: 'wiki', slug, page: decodeURIComponent(rest) };
  return { kind: 'board', slug };
}

export const boardUrl = (slug: string) => `/w/${slug}`;
export const allUrl = '/everything';
export const threadUrl = (slug: string, seq: number) => `/w/${slug}/t/${seq}`;
export const wikiUrl = (slug: string, page = '') =>
  `/w/${slug}/wiki${page ? '/' + page.split('/').map(encodeURIComponent).join('/') : ''}`;
export const plannerUrl = '/planner';
export const dumpUrl = '/dump';
export const inboxUrl = '/inbox';
export const inventoryUrl = '/inventory';
export const sequenceUrl = '/sequence';
/** The calendar as a road: the past above, the future below. */
export const roadmapUrl = '/roadmap';
export const flowUrl = '/flow';
export const spaceUrl = '/space';
export const artifactUrl = (id: string) => `/artifact/${id}`;
export const reportUrl = (id: string) => `/report/${id}`;
/** A chat with the AI; without an id, a new one. */
export const chatUrl = (id = '') => (id ? `/chats/${id}` : '/chats');
export const promptsUrl = (key = '') => (key ? `/prompts/${key}` : '/prompts');
export const settingsUrl = (tab = '') => (tab ? `/settings/${tab}` : '/settings');
export const publicBoardUrl = (token: string) => `/public/${encodeURIComponent(token)}`;

// ---- What each route shows, and to whom ----------------------------------
//
// One table instead of conditions spread over App.svelte: for each kind of
// route, the screen it draws for whoever is looking, the sidebar entry it
// lights, whether the shell draws it (and so whether it has a project in
// view), and where a person who may not see it goes instead. Being a lead is
// per team in view (`teams.leadsHere`), never the global role.

/** The screens App draws; `shell` is the board and the views inside it. */
export type Screen = 'planner' | 'readPlanner' | 'settings' | 'inventory' | 'prompts' | 'artifact' | 'bwlogin' | 'report' | 'thread' | 'wiki' | 'publicBoard' | 'shell';

/** Who is looking: what the table needs to know about them. */
export type Who = {
  signedIn: boolean;
  /** their profile is loaded */
  me: boolean;
  /** they lead the team in view */
  leadsHere: boolean;
  /** a project is in view */
  hasProject: boolean;
};

export type RouteRule = {
  /** the screen drawn for this person */
  screen: (w: Who) => Screen;
  /** the sidebar entry it lights */
  pin?: string;
  /** drawn inside the shell (the board's frame, with its corner) */
  shell?: boolean;
  /** a view of the team, not of a project: no project is in view */
  projectless?: boolean;
  /** a page of its own: the floating HUD does not show over it */
  ownPage?: boolean;
  /** reads the planner read-only */
  readPlanning?: (w: Who) => boolean;
  /** only the team's leads: anyone else is sent here */
  leadsOnly?: string;
};

const planning = (w: Who): Screen => (w.leadsHere ? 'planner' : w.signedIn ? 'readPlanner' : 'shell');
const signedIn = (s: Screen) => (w: Who): Screen => (w.signedIn ? s : 'shell');

export const ROUTES: Record<Route['kind'], RouteRule> = {
  board: { screen: () => 'shell', shell: true },
  all: { screen: () => 'shell', shell: true, pin: 'all' },
  thread: { screen: () => 'thread', ownPage: true },
  wiki: { screen: (w) => (w.hasProject ? 'wiki' : 'shell'), ownPage: true },
  // The planner is the leads'; anyone else reaches the Dump, read-only.
  planner: { screen: planning, pin: 'planner', ownPage: true, readPlanning: (w) => !w.leadsHere, leadsOnly: '/dump' },
  dump: { screen: planning, pin: 'dump', ownPage: true, readPlanning: (w) => !w.leadsHere },
  inbox: { screen: () => 'shell', shell: true, projectless: true, pin: 'inbox' },
  inventory: { screen: signedIn('inventory'), pin: 'inventory' },
  sequence: { screen: () => 'shell', shell: true, projectless: true, pin: 'sequence', readPlanning: () => true },
  roadmap: { screen: () => 'shell', shell: true, projectless: true, pin: 'roadmap' },
  flow: { screen: () => 'shell', shell: true, projectless: true, pin: 'flow' },
  prompts: { screen: signedIn('prompts'), pin: 'prompts', ownPage: true },
  settings: { screen: (w) => (w.signedIn && w.me ? 'settings' : 'shell'), ownPage: true },
  artifact: { screen: signedIn('artifact'), ownPage: true },
  // Approving a `bw login`: whoever is signed in, for their own account.
  bwlogin: { screen: signedIn('bwlogin'), ownPage: true },
  // A Report: its person answers it; their team's leads read it.
  report: { screen: signedIn('report'), ownPage: true },
  space: { screen: () => 'shell', shell: true, projectless: true, pin: 'space' },
  // Chats are the person's own, in the shell: the sidebar lists them.
  chat: { screen: () => 'shell', shell: true, projectless: true },
  // Standalone public board: readable without a session using its team token.
  publicBoard: { screen: () => 'publicBoard', ownPage: true },
};

/** A route's rule. */
export const ruleOf = (route: Route): RouteRule => ROUTES[route.kind];
