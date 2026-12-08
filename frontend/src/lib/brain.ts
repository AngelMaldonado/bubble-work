import type { Artifact, GrillSession, PersonalNote, Report } from './api';
import { when } from './when';

export type BrainSection = 'thoughts' | 'grills' | 'artifacts' | 'notes' | 'reports';
export type BrainTab = 'recent' | BrainSection;

type BrainSource = {
  thoughts: PersonalNote[];
  notes: PersonalNote[];
  artifacts: Artifact[];
  sessions: GrillSession[];
  reports: Report[];
};

export type BrainEntry = { id: string; at: string } & (
  | { kind: 'thought'; section: 'thoughts'; note: PersonalNote }
  | { kind: 'note'; section: 'notes'; note: PersonalNote }
  | { kind: 'artifact'; section: 'grills' | 'artifacts'; artifact: Artifact }
  | { kind: 'session'; section: 'grills'; session: GrillSession }
  | { kind: 'report'; section: 'reports'; report: Report }
);

export type BrainFeed = {
  entries: BrainEntry[];
  counts: Record<BrainSection, number>;
};

/** All of the signed-in person's entries, newest activity first. The server's
 *  artifact and chat lists prioritize open or pinned items; Brain does not. */
export function brainFeed(source: BrainSource): BrainFeed {
  const entries: BrainEntry[] = [];
  const counts = { thoughts: 0, grills: 0, artifacts: 0, notes: 0, reports: 0 };
  const add = (entry: BrainEntry) => { entries.push(entry); counts[entry.section]++; };
  for (const note of source.thoughts) add({ kind: 'thought', section: 'thoughts', id: note.id, at: note.updated || note.created || '', note });
  for (const note of source.notes) add({ kind: 'note', section: 'notes', id: note.id, at: note.updated || note.created || '', note });
  for (const artifact of source.artifacts) {
    add({ kind: 'artifact', section: artifact.kind === 'grill' ? 'grills' : 'artifacts', id: artifact.id, at: artifact.touched_at, artifact });
  }
  for (const session of source.sessions) {
    if (session.mode === 'plan' || session.mode === 'spec') {
      add({ kind: 'session', section: 'grills', id: session.id, at: session.updated || session.created, session });
    }
  }
  for (const report of source.reports) {
    add({ kind: 'report', section: 'reports', id: report.id, at: report.published_at || report.checkout_at || `${report.day}T00:00:00Z`, report });
  }
  const timestamp = (at: string) => when(at) || 0;
  entries.sort((a, b) => timestamp(b.at) - timestamp(a.at));
  return { entries, counts };
}

/** The Grills tab in two: what still has questions open and what is answered.
 *  A grill is open while it is open with questions unanswered (mine, or of the
 *  person it was asked to), or before its agent asks anything; a Grill Me chat
 *  while a question round waits on me (`waiting`, from for_you). */
export function grillGroups(
  entries: readonly BrainEntry[],
  waiting: (entry: BrainEntry) => boolean,
): { pending: BrainEntry[]; answered: BrainEntry[] } {
  const pending: BrainEntry[] = [];
  const answered: BrainEntry[] = [];
  for (const entry of entries) {
    const open = entry.kind === 'artifact'
      ? (entry.artifact.status === 'open' && entry.artifact.answered < Math.max(1, entry.artifact.total)) || waiting(entry)
      : waiting(entry);
    (open ? pending : answered).push(entry);
  }
  return { pending, answered };
}
