// Grill Me's reading of a conversation, apart from its drawing: what a tool
// call carries, which option the AI recommends, which round of questions is
// open and what was answered, who speaks when, and the order of the proposal.
// And a grill artifact's questions: which wait for which, and their arrows.
import type { GrillBox, GrillMessage, GrillToolCall } from './api';
import { priorityOf } from './priority';

/** A question of an `ask_user` round. */
export type Question = {
  id: string; title: string; body?: string; choices: string[]; recommendation?: string; suggested?: string;
  round?: number; depends_on?: string[];
};

/** A tool call's arguments; `{}` when they are not JSON. */
// eslint-disable-next-line @typescript-eslint/no-explicit-any
export function toolArgs(c: GrillToolCall): Record<string, any> {
  try { return JSON.parse(c.function.arguments || '{}'); } catch { return {}; }
}

/** The option the AI recommends. It says so in `suggested`; a model that did
 *  not usually words the recommended one as the «Sí, …» (the prompt asks for it). */
export function suggestedOf(q: Question): string {
  const cs = q.choices ?? [];
  if (q.suggested && cs.includes(q.suggested)) return q.suggested;
  const r = (q.recommendation ?? '').toLowerCase();
  const bare = (c: string) => c.toLowerCase().replace(/^\(\w\)\s*/, '').trim();
  return (
    cs.find((c) => { const m = c.match(/^\(\w\)/); return !!m && r.startsWith(m[0].toLowerCase()); }) ??
    cs.find((c) => bare(c).length > 3 && r.startsWith(bare(c))) ??
    cs.find((c) => /^s[ií][,\s]/i.test(c)) ??
    ''
  );
}

/** Each question's recommended option, where there is one: what comes pre-picked. */
export function suggestedPicks(questions: Question[]): Record<string, string> {
  const out: Record<string, string> = {};
  for (const q of questions) {
    const s = suggestedOf(q);
    if (s) out[q.id] = s;
  }
  return out;
}

/** The answer to a round, one line per picked question («- Q1 · title → option»),
 *  with `tag` after the ones that took the suggestion. */
export function answerLines(questions: Question[], picks: Record<string, string>, tag: string): string[] {
  return questions.filter((q) => picks[q.id]).map((q) => {
    const took = picks[q.id] === suggestedOf(q) ? ` (${tag})` : '';
    return `- ${q.id} · ${q.title} → ${picks[q.id]}${took}`;
  });
}

/** What was chosen in an already answered round: read from the message that
 *  answered it («- Q1 · … → option»), which is the record. The tag is matched
 *  in either language, since old sessions keep the one they were written in. */
export function chosenAnswers(messages: GrillMessage[], askId: string): Record<string, string> {
  const at = messages.findIndex((m) => m.data?.tool_calls?.some((c) => c.id === askId));
  const reply = messages.slice(at + 1).find((m) => m.role === 'user');
  const out: Record<string, string> = {};
  for (const line of (reply?.content ?? '').split('\n')) {
    const m = line.match(/^-?\s*(\S+) · .*? → (.*?)(?: \((?:la sugerida|the suggested one)\))?$/);
    if (m) out[m[1]] = m[2];
  }
  return out;
}

/** The round of questions awaiting an answer: the last one, if nobody wrote after it. */
export function openAsk(messages: GrillMessage[]): GrillToolCall | null {
  for (let i = messages.length - 1; i >= 0; i--) {
    const m = messages[i];
    if (m.role === 'user') return null;
    const ask = m.data?.tool_calls?.find((c) => c.function.name === 'ask_user');
    if (ask) return ask;
  }
  return null;
}

/** The ids of the tool calls whose answer says they failed. */
export function failedCalls(messages: GrillMessage[]): Set<string | undefined> {
  return new Set(messages.filter((m) => m.role === 'tool' && m.data?.failed).map((m) => m.data?.tool_call_id));
}

/** Whether a message draws anything: tool answers never do. */
export const visible = (m: GrillMessage) =>
  m.role !== 'tool' && !!(m.html || m.data?.tool_calls?.length || m.data?.files?.length || m.data?.refs?.length || m.data?.comments?.length);

const speaker = (m: GrillMessage) => (m.role === 'user' ? 'user' : 'assistant');

/** The messages that open a run of the same speaker: the avatar goes on the
 *  first of each run, not on every bubble (the AI often sends text and then a
 *  round of questions). */
export function speakerHeads(messages: GrillMessage[]): Set<string> {
  const out = new Set<string>();
  let prev = '';
  for (const m of messages) {
    if (!visible(m)) continue;
    const r = speaker(m);
    if (r !== prev) out.add(m.id);
    prev = r;
  }
  return out;
}

/** Who spoke last, among what is drawn; empty with nothing drawn. */
export function lastSpeaker(messages: GrillMessage[]): 'user' | 'assistant' | '' {
  const v = messages.filter(visible);
  const l = v[v.length - 1];
  return l ? speaker(l) : '';
}

// ---- a grill artifact, answered in the app --------------------------------------
//
// A question may depend on others (`depends_on`, always ones asked before it):
// it follows from their answers, so it waits for them. The server refuses an
// answer to a question whose parents are not answered; here, a parent answered
// in the draft already unlocks its children, and the draft goes out parents
// first.

/** What the gating needs of a question: its id, its state on the server and
 *  what it depends on. */
export type Gated = { id: string; state: string; depends_on?: string[] };
/** An answer not sent yet. */
export type Draft = { verdict: 'accepted' | 'override'; text: string };
type Drafts = Record<string, Draft>;

/** What a question still waits for: the questions it depends on that are
 *  neither answered nor answered in the draft. Empty: it can be answered. */
export function waitsFor(q: Gated, questions: Gated[], drafts: Drafts): string[] {
  const byId = new Map(questions.map((x) => [x.id, x]));
  return (q.depends_on ?? []).filter((d) => {
    const p = byId.get(d);
    return !!p && p.state !== 'answered' && !drafts[d];
  });
}

/** A question's state as the person sees it: answered, askable now (its
 *  parents answered, here or in the draft), or blocked. */
export function stateOf(q: Gated, questions: Gated[], drafts: Drafts): 'answered' | 'frontier' | 'blocked' {
  if (q.state === 'answered') return 'answered';
  return waitsFor(q, questions, drafts).length ? 'blocked' : 'frontier';
}

/** The drafts that still hold: for a question that exists, is not answered
 *  (unless it is being answered again) and waits for nothing. A question only
 *  depends on earlier ones, so one pass in asked order drops whole chains:
 *  undoing a parent undoes what it had unlocked. */
export function keptDrafts(questions: Gated[], drafts: Drafts, reopened: Record<string, boolean> = {}): Drafts {
  const out: Drafts = {};
  for (const q of questions) {
    const d = drafts[q.id];
    if (!d || (q.state === 'answered' && !reopened[q.id])) continue;
    if (!waitsFor(q, questions, out).length) out[q.id] = d;
  }
  return out;
}

/** «Accept all»: the recommendation for every unanswered question that can be
 *  answered, each accepted parent unlocking its children. */
export function acceptAll(questions: Gated[], drafts: Drafts): Drafts {
  const out: Drafts = { ...drafts };
  for (const q of questions) {
    if (q.state === 'answered' || out[q.id]) continue;
    if (!waitsFor(q, questions, out).length) out[q.id] = { verdict: 'accepted', text: '' };
  }
  return out;
}

/** The draft as the answers to send, parents first (asked order). */
export function answersOf(questions: Gated[], drafts: Drafts): { question: string; verdict: Draft['verdict']; text: string }[] {
  return questions.filter((q) => drafts[q.id]).map((q) => {
    const d = drafts[q.id];
    return { question: q.id, verdict: d.verdict, text: d.verdict === 'override' ? d.text.trim() : '' };
  });
}

/** The option the recommendation names: «(b) …» by its letter, or one whose
 *  text the recommendation starts with. Empty when it names none. */
export function recommendedChoice(choices: string[] | undefined, recommendation: string): string {
  const r = recommendation.trim().toLowerCase();
  const cs = choices ?? [];
  return (
    cs.find((c) => { const m = c.match(/^\(\w+\)/); return !!m && r.startsWith(m[0].toLowerCase()); }) ??
    cs.find((c) => c.trim().length > 3 && r.startsWith(c.trim().toLowerCase())) ??
    ''
  );
}

/** The option shown as chosen on a card: the draft's, or else (unless it is
 *  being answered again) the answer's. Accepting is choosing the recommended
 *  option; an answer of their own lights an option only when it is one. */
export function pickedChoice(
  q: { choices?: string[]; recommendation: string; answer?: { verdict: Draft['verdict']; text?: string } },
  draft?: Draft, reopened = false,
): string {
  const v = draft ?? (q.answer && !reopened ? { verdict: q.answer.verdict, text: q.answer.text ?? '' } : undefined);
  if (!v) return '';
  const c = v.verdict === 'accepted' ? recommendedChoice(q.choices, q.recommendation) : v.text.trim();
  return (q.choices ?? []).includes(c) ? c : '';
}

/** A grill's unsent answers as kept on the server, back: only the drafts of
 *  questions it still has (what no longer holds is `keptDrafts`'s call). */
export function restoredDrafts(questionIds: string[] | null, stored: unknown): { drafts: Drafts; reopened: Record<string, boolean> } {
  const s = (stored ?? {}) as { drafts?: Record<string, Partial<Draft>>; reopened?: Record<string, boolean> };
  const known = (id: string) => !questionIds || questionIds.includes(id);
  const drafts: Drafts = {};
  for (const [id, d] of Object.entries(s.drafts ?? {})) {
    if (known(id) && (d?.verdict === 'accepted' || d?.verdict === 'override')) drafts[id] = { verdict: d.verdict, text: String(d.text ?? '') };
  }
  const reopened: Record<string, boolean> = {};
  for (const [id, on] of Object.entries(s.reopened ?? {})) if (on === true && known(id)) reopened[id] = true;
  return { drafts, reopened };
}

type Kept = { drafts: Drafts; reopened: Record<string, boolean> };
/** The draft the server kept, with what was picked here while it was being
 *  read on top: what is on screen is never lost to it. */
export function mergedDrafts(saved: Kept, here: Kept): Kept {
  return { drafts: { ...saved.drafts, ...here.drafts }, reopened: { ...saved.reopened, ...here.reopened } };
}

/** Grill Me: the picks of an open round, the suggested ones unless the person
 *  changed them (kept on the server): an option the round has, or '' for one
 *  they unpicked. */
export function restoredPicks(questions: Question[], stored?: Record<string, unknown> | null): Record<string, string> {
  const out = suggestedPicks(questions);
  for (const q of questions) {
    const s = stored?.[q.id];
    if (s === '' || (typeof s === 'string' && (q.choices ?? []).includes(s))) out[q.id] = s;
  }
  return out;
}

/** An arrow from a question to one that depends on it, between the cards:
 *  `y1` on the parent, `y2` on the child, and its lane (0 is the nearest to
 *  the cards). */
export type Arrow = { from: string; to: string; y1: number; y2: number; lane: number };

/** The dependency arrows among the questions on screen, given each card's
 *  anchor (`y`, from the top of the list). Shorter spans take the inner lanes,
 *  so arrows nest instead of crossing; two arrows share a lane only when their
 *  spans do not touch. */
export function depArrows(questions: Gated[], anchors: Record<string, number>): Arrow[] {
  const out: Arrow[] = [];
  for (const q of questions) {
    for (const d of new Set(q.depends_on ?? [])) {
      if (d === q.id || anchors[d] === undefined || anchors[q.id] === undefined) continue;
      out.push({ from: d, to: q.id, y1: anchors[d], y2: anchors[q.id], lane: 0 });
    }
  }
  const lo = (a: Arrow) => Math.min(a.y1, a.y2);
  const hi = (a: Arrow) => Math.max(a.y1, a.y2);
  const lanes: Arrow[][] = [];
  for (const a of [...out].sort((x, y) => hi(x) - lo(x) - (hi(y) - lo(y)) || lo(x) - lo(y))) {
    let i = lanes.findIndex((l) => l.every((b) => hi(a) < lo(b) || lo(a) > hi(b)));
    if (i < 0) i = lanes.push([]) - 1;
    lanes[i].push(a);
    a.lane = i;
  }
  return out;
}

/** An arrow's path in a gutter whose right edge (`edge`) touches the cards:
 *  out of the parent to the left, along its lane, and back into the child,
 *  with rounded corners. Lanes are `step` apart; lane 0 runs `inset` left of
 *  the edge. */
export function arrowPath(a: Arrow, edge: number, step = 7, inset = 9, gap = 0): string {
  // Out a little below the parent's id, in a little above the child's: a
  // question that is both (a child of one, a parent of another) keeps its two
  // arrows apart instead of merging them into one line.
  const y1 = a.y1 + gap;
  const y2 = a.y2 - gap;
  const x = edge - inset - a.lane * step;
  const s = y2 >= y1 ? 1 : -1;
  // The corner grows with the inset: a bigger arrow, a rounder bend.
  const r = Math.min(Math.round(inset * 0.45), Math.abs(y2 - y1) / 2);
  return `M ${edge - 1} ${y1} H ${x + r} Q ${x} ${y1} ${x} ${y1 + s * r} ` +
    `V ${y2 - s * r} Q ${x} ${y2} ${x + r} ${y2} H ${edge - 3}`;
}

/** A box's priority: impact × urgency, the same table as the server's (lib/priority). */
export const boxPriority = (b: GrillBox) => priorityOf(b.impact, b.urgency);

/** The proposal's boxes, most urgent first (P1 … P4, then those without one). */
export function byPriority(boxes: GrillBox[]): GrillBox[] {
  const rank = (p: string) => (p ? Number(p.slice(1)) : 9);
  return [...boxes].sort((a, b) => rank(boxPriority(a)) - rank(boxPriority(b)));
}
