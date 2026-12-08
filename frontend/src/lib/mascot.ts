/**
 * A project's mascot, as the screen needs it: which picture shows for a band,
 * the iterations in order, what is still to draw. Pure, so it is tested
 * without a browser (tests/mascot.test.ts).
 *
 * An iteration is one base image; its four variants (one per band) are edits
 * of that base. The chosen one is `workspaces.avatar`; the sidebar shows the
 * variant of the project's current band.
 *
 * Drawing is a job stored on the iteration (`job`, `job_started`,
 * `job_error`); the server runs it in the background. A job older than
 * JOB_WINDOW_MS was cut off and is not running.
 */
import type { Lifecycle } from './api';

export const BANDS: Lifecycle[] = ['hot', 'dormant', 'rip', 'closed'];

/** One iteration, as `GET /api/workspaces/{id}/avatars` lists it (file URLs). */
export type MascotIteration = {
  id: string;
  prompt: string;
  parent?: string;
  author?: string;
  created: string;
  base: string;
  variants: Partial<Record<Lifecycle, string>>;
  /** what is being drawn: its base, its variants, or nothing ('' also when
   *  the job is stale) */
  job?: MascotJob;
  /** when the last job began */
  job_started?: string;
  /** why the last job failed, if it did */
  job_error?: string;
};

export type MascotJob = '' | 'draw' | 'variants';

/** A `project_avatars` record with a job, as the sidebar reads them. */
export type MascotJobRow = { id: string; workspace: string; job?: string; job_started?: string };

/** How long a job counts as running (the server's AvatarJobWindow). */
export const JOB_WINDOW_MS = 5 * 60 * 1000;

/** A PocketBase date ("2026-12-07 10:00:00.000Z", or ISO) in ms; NaN if none. */
export function parseTime(s: string | undefined): number {
  if (!s) return NaN;
  return Date.parse(s.includes('T') ? s : s.replace(' ', 'T'));
}

/** Whether a job started at `started` still runs at `now` (ms). */
export function jobLive(job: string | undefined, started: string | undefined, now: number): boolean {
  const at = parseTime(started);
  return !!job && Number.isFinite(at) && now - at < JOB_WINDOW_MS;
}

/** Whole seconds since `started`, never negative (the clocks may differ). */
export function elapsedSeconds(started: string | undefined, now: number): number {
  const at = parseTime(started);
  return Number.isFinite(at) ? Math.max(0, Math.round((now - at) / 1000)) : 0;
}

/** The iteration whose drawing is under way, if any (the server says which). */
export function pendingJob(list: MascotIteration[]): MascotIteration | undefined {
  return list.find((it) => !!it.job);
}

/** The projects with a drawing under way at `now`. */
export function drawingProjects(rows: MascotJobRow[], now: number): Set<string> {
  return new Set(rows.filter((r) => jobLive(r.job, r.job_started, now)).map((r) => r.workspace));
}

/** The chosen mascot of a project: its base and one picture per band. */
export type MascotSet = { id: string; base: string } & Record<Lifecycle, string>;

/** A `project_avatars` record as PocketBase expands it (file names). */
export type MascotRow = { id: string; base?: string } & Partial<Record<Lifecycle, string>>;

const fileUrl = (id: string, name: string) => `/api/files/project_avatars/${id}/${name}`;

/** The set from an expanded record; none unless it has all four variants. */
export function mascotFromRow(row: MascotRow | null | undefined): MascotSet | undefined {
  if (!row?.id || !row.base || BANDS.some((b) => !row[b])) return undefined;
  const set = { id: row.id, base: fileUrl(row.id, row.base) } as MascotSet;
  for (const b of BANDS) set[b] = fileUrl(row.id, row[b] as string);
  return set;
}

/** The set from a listed iteration; none unless it has all four variants. */
export function mascotFromIteration(it: MascotIteration | null | undefined): MascotSet | undefined {
  if (!it?.base || BANDS.some((b) => !it.variants[b])) return undefined;
  const set = { id: it.id, base: it.base } as MascotSet;
  for (const b of BANDS) set[b] = it.variants[b] as string;
  return set;
}

/** A PocketBase thumbnail of a file URL (the sizes the migration declares). */
export function thumb(url: string, size: '64x64' | '128x128' | '256x256'): string {
  return url ? `${url}?thumb=${size}` : '';
}

/** The picture for a band: its variant, else the base, else nothing (the band
 *  icon shows). */
export function mascotFor(set: MascotSet | undefined, band: Lifecycle | undefined): string {
  if (!set) return '';
  return set[band ?? 'dormant'] || set.base || '';
}

/** Newest first; equal times by id, so the order never flickers. */
export function newestFirst(list: MascotIteration[]): MascotIteration[] {
  return [...list].sort((a, b) => (a.created === b.created ? b.id.localeCompare(a.id) : b.created.localeCompare(a.created)));
}

/** The bands an iteration has no variant for yet. */
export function missingBands(it: MascotIteration | undefined): Lifecycle[] {
  return it ? BANDS.filter((b) => !it.variants[b]) : [];
}

/** Which iteration shows when the modal opens: the chosen one, else the
 *  newest. */
export function initialPick(list: MascotIteration[], chosen: string): string {
  if (chosen && list.some((it) => it.id === chosen)) return chosen;
  return newestFirst(list)[0]?.id ?? '';
}

/** One iteration replaced (or added) in a list, newest first. */
export function upsert(list: MascotIteration[], it: MascotIteration): MascotIteration[] {
  return newestFirst([...list.filter((x) => x.id !== it.id), it]);
}
