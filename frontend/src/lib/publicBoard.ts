import type { Lifecycle } from './api';

export const ALL_PUBLIC_BANDS: Lifecycle[] = ['hot', 'dormant', 'rip', 'closed'];

export type PublicBoardWorkspace = {
  id: string;
  slug: string;
  name: string;
};

export type PublicBoardConfig = {
  team: string;
  enabled: boolean;
  public_view: boolean;
  has_token: boolean;
  token_prefix?: string;
  /** Returned only once when issued on first enable or rotate. */
  token?: string;
  bands: Lifecycle[];
  excluded_workspaces: string[];
  include_empty: boolean;
  show_owners: boolean;
  show_fury: boolean;
  last_used_at?: string;
  endpoint: string;
  /** Returned only once alongside `token`. */
  public_view_url?: string;
  workspaces: PublicBoardWorkspace[];
  matching_count: number;
};

export type PublicBoardPatch = Partial<{
  enabled: boolean;
  public_view: boolean;
  bands: Lifecycle[];
  excluded_workspaces: string[];
  include_empty: boolean;
  show_owners: boolean;
  show_fury: boolean;
}>;

export type PublicBoardMascot = {
  current: string;
  base: string;
  variants: Partial<Record<Lifecycle, string>>;
};

export type PublicBoardFury = {
  level: number;
  mood: string;
  color: string;
  blink: boolean;
};

export type PublicBoardProject = {
  id: string;
  slug: string;
  name: string;
  band: Lifecycle;
  score: number;
  warm_at?: string;
  at?: string;
  mascot?: PublicBoardMascot;
  counts: {
    hot_bubbles: number;
    open_bubbles: number;
    open_threads: number;
  };
  owners?: { id: string; name: string }[];
  fury?: PublicBoardFury;
};

export type PublicBoardSnapshot = {
  team: { id: string; name: string };
  at: string;
  public_view: boolean;
  cycle?: {
    kind: 'cycle' | 'cooldown';
    number: number;
    start: string;
    end: string;
  };
  tuning: Record<string, number | boolean>;
  projects: PublicBoardProject[];
};

/** Toggles a band while keeping canonical buoyancy order. */
export function toggleBand(current: Lifecycle[], band: Lifecycle): Lifecycle[] {
  const set = new Set(current);
  if (set.has(band)) set.delete(band);
  else set.add(band);
  return ALL_PUBLIC_BANDS.filter((b) => set.has(b));
}

/** Toggles a workspace id in the excluded list. */
export function toggleExcluded(current: string[], id: string): string[] {
  return current.includes(id) ? current.filter((x) => x !== id) : [...current, id];
}

/** Curl snippet for testing or wiring an external consumer (e.g. a TV widget). */
export function publicBoardCurl(endpoint: string, token: string): string {
  return `curl -H "Authorization: Bearer ${token}" "${endpoint}"`;
}
