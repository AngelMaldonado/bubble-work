// Grill Me's reading of a conversation, apart from its drawing: what a tool
// call carries, which option the AI recommends, which round of questions is
// open and what was answered, who speaks when, and the order of the proposal.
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

/** A box's priority: impact × urgency, the same table as the server's (lib/priority). */
export const boxPriority = (b: GrillBox) => priorityOf(b.impact, b.urgency);

/** The proposal's boxes, most urgent first (P1 … P4, then those without one). */
export function byPriority(boxes: GrillBox[]): GrillBox[] {
  const rank = (p: string) => (p ? Number(p.slice(1)) : 9);
  return [...boxes].sort((a, b) => rank(boxPriority(a)) - rank(boxPriority(b)));
}
