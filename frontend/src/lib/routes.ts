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
 *     /inbox                       the bets I own: cards to break down into threads
 *     /sequence                    the execution sequence, as the viewer sees it
 *     /flow                        a team's iterations and flow metrics
 *     /prompts/agents/operators    what the AI is told: AGENTS.md, the system prompts, the tools
 *     /settings/tokens             settings, one tab per address
 *     /artifact/<id>               an ephemeral artifact (a grill), where it is answered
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
  | { kind: 'space' };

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
  // An ephemeral artifact by its id: it has no number or stable name, and it
  // is the link an agent gives the person to answer.
  const art = p.match(/^\/artifact\/([a-z0-9]+)$/);
  if (art) return { kind: 'artifact', id: art[1] };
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
export const promptsUrl = (key = '') => (key ? `/prompts/${key}` : '/prompts');
export const settingsUrl = (tab = '') => (tab ? `/settings/${tab}` : '/settings');
