// A Report's items as its answers leave them: the preview of what publishing
// will write. It mirrors the server's `effective` (internal/report): each
// question takes its answer, or its recommendation when unanswered, and the
// chosen choice's patch overrides the items it names.
import type { Report, ReportItem } from './api';

export type Effective = ReportItem & {
  /** left out by an answer */
  excluded: boolean;
  /** changed by a recommendation nobody chose (yet) */
  byRecommendation: boolean;
};

export function effectiveItems(r: Pick<Report, 'items' | 'questions' | 'answers'>): Effective[] {
  const items: Effective[] = r.items.map((it) => ({
    ...it,
    proposed: { ...it.proposed, ticks: [...(it.proposed.ticks ?? [])] },
    excluded: false,
    byRecommendation: false,
  }));
  const byId = new Map(items.map((it) => [it.id, it]));
  for (const q of r.questions) {
    const answered = r.answers[q.id];
    const choice = q.choices.find((c) => c.id === (answered || q.recommendation));
    if (!choice) continue;
    for (const p of choice.patch ?? []) {
      const it = byId.get(p.item);
      if (!it) continue;
      if (!answered) it.byRecommendation = true;
      if (p.include !== undefined) it.excluded = !p.include;
      if (p.thread !== undefined) {
        it.thread = p.thread;
        it.destination = 'thread';
        it.problem = undefined;
      }
      if (p.logbook !== undefined) it.proposed.logbook = p.logbook;
      if (p.ticks !== undefined) it.proposed.ticks = [...p.ticks];
      if (p.state !== undefined) it.proposed.state = p.state;
    }
  }
  return items;
}

/** Minutes until a time, never below 0; null without one. */
export function minutesLeft(at: string | undefined, now = Date.now()): number | null {
  if (!at) return null;
  const t = Date.parse(at.replace(' ', 'T'));
  if (Number.isNaN(t)) return null;
  return Math.max(0, Math.round((t - now) / 60_000));
}
