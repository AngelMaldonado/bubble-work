// The betting table's arithmetic (Shape Up's pitches, bets and pots), apart
// from its drawing: what is where on the table, what changed between two
// reads, where each seat sits on the felt, and how a pot is going. Pure: the
// clock is a parameter, as in the server.
import type { Appetite, CyclePeriod, Pitch, ThreadHeat } from './api';

const DAY = 86_400_000;

export type Cycles = { current?: CyclePeriod; next: CyclePeriod };

/** Where each pitch is: the hand (drafts), the felt (ready), the pot (bets on
 *  the next cycle) and the side pot (bets on the cycle in play). */
export function tableOf(pitches: Pitch[], cycles: Cycles | undefined) {
  const hand = pitches.filter((p) => p.status === 'draft');
  const board = pitches.filter((p) => p.status === 'ready');
  const live = pitches.filter((p) => p.status === 'bet' && !p.closed);
  const pot = cycles ? live.filter((p) => p.bet_cycle === cycles.next.number) : [];
  const sidePot = cycles?.current ? live.filter((p) => p.bet_cycle === cycles.current!.number) : [];
  return { hand, board, live, pot, sidePot };
}

export type PitchChange = 'bet' | 'unbet' | 'passed' | 'table' | 'dealt';

/** What changed between two reads of the table, one entry per pitch whose
 *  status moved: bet, its bet taken back (on the felt again), passed (back to
 *  the hand from the felt), put on the table, or dealt (new in the hand). */
export function pitchChanges(before: Pitch[], after: Pitch[]): { pitch: Pitch; change: PitchChange }[] {
  const was = new Map(before.map((p) => [p.id, p.status]));
  const out: { pitch: Pitch; change: PitchChange }[] = [];
  for (const p of after) {
    const old = was.get(p.id);
    if (old === p.status) continue;
    if (p.status === 'bet') out.push({ pitch: p, change: 'bet' });
    else if (p.status === 'ready' && old === 'bet') out.push({ pitch: p, change: 'unbet' });
    else if (p.status === 'draft' && old === 'ready') out.push({ pitch: p, change: 'passed' });
    else if (p.status === 'ready') out.push({ pitch: p, change: 'table' });
    else if (!old) out.push({ pitch: p, change: 'dealt' });
  }
  return out;
}

/** The team around the table: `me` first, the rest by name. */
export function seatOrder<T extends { user: string; name: string }>(members: T[], me: string): T[] {
  return [...members].sort((a, b) => Number(b.user === me) - Number(a.user === me) || a.name.localeCompare(b.name));
}

/** The gap at the top of the felt, where the plaque is (radians). */
const GAP = (56 * Math.PI) / 180;

/** Where seat `i` of `n` sits on the felt's ellipse, in % of the table.
 *  Seats go round but for a gap at the top. With `meFirst`, seat 0 is you at
 *  the bottom centre and the rest split between the two sides. */
export function seatPosition(i: number, n: number, meFirst: boolean): { x: number; y: number } {
  let u = (i + 0.5) / Math.max(n, 1);
  if (meFirst) {
    const others = n - 1, leftN = Math.ceil(others / 2), rightN = others - leftN, j = i - 1;
    u = i === 0 ? 0.5 : j < leftN ? 0.5 + ((j + 1) / (leftN + 1)) * 0.5 : 0.5 - ((j - leftN + 1) / (rightN + 1)) * 0.5;
  }
  const a = 1.5 * Math.PI + GAP / 2 + u * (2 * Math.PI - GAP);
  return { x: 50 + 47 * Math.cos(a), y: 50 + 45 * Math.sin(a) };
}

/** How much the hand's cards overlap (px) so `n` of them fit in `room` px
 *  without scrolling: at least 26, at most all but 18 px of a card. */
export function handOverlap(n: number, fanWidth: number, cardWidth: number): number {
  if (n < 2 || !fanWidth) return 26;
  const room = fanWidth - 48; // the fan's side padding, and its tilt
  return Math.min(cardWidth - 18, Math.max(26, (n * cardWidth - room) / (n - 1)));
}

/** A countdown, a tournament's level clock: `2d 5h`, or `5h 12m` under a day.
 *  Empty when the moment has come (or the date is not one). */
export function countdown(iso: string, now: number): string {
  const ms = new Date(iso).getTime() - now;
  if (!(ms > 0)) return '';
  const d = Math.floor(ms / DAY), h = Math.floor((ms % DAY) / 3_600_000), m = Math.floor((ms % 3_600_000) / 60_000);
  return d ? `${d}d ${h}h` : `${h}h ${m}m`;
}

export type WorkCount = { done: number; review: number; started: number; todo: number; total: number };

/** A bet's threads by state group: done, in review, started, still to start
 *  (cancelled ones do not count). */
export function workCount(threads: Pick<ThreadHeat, 'state_group'>[]): WorkCount {
  const n = { done: 0, review: 0, started: 0, todo: 0 };
  for (const th of threads) {
    const g = th.state_group ?? '';
    if (g === 'cancelled') continue;
    if (g === 'completed') n.done++;
    else if (g === 'review') n.review++;
    else if (g === 'started') n.started++;
    else n.todo++;
  }
  return { ...n, total: n.done + n.review + n.started + n.todo };
}

/** How much of its appetite a bet has used, 0–1: a small batch has two weeks
 *  from the cycle's start, a big one the whole cycle. Times in ms. */
export function appetiteUsed(appetite: Pitch['appetite'], start: number, end: number, now: number): number {
  const stop = appetite === 'small' ? Math.min(end, start + 14 * DAY) : end;
  return Math.min(1, Math.max(0, (now - start) / (stop - start)));
}

/** A pitch's problem in a few words: the first section of its body that has
 *  text, flattened and without markdown marks, up to 220 characters. */
export function pitchGist(body: string | undefined): string {
  const text = (body ?? '').replace(/\r/g, '');
  const sections = text.split(/^## /m).filter(Boolean);
  const first = sections.find((s) => s.split('\n').slice(1).join('\n').trim()) ?? '';
  return first.split('\n').slice(1).join(' ').replace(/[>#*_`]/g, '').replace(/\s+/g, ' ').trim().slice(0, 220);
}

/**
 * The hand's slots, kept from one read to the next: a card stays where it
 * is (the server's order changes on every edit), a card that left frees its
 * slot, and a new one takes the next slot at the end.
 */
export function keepSlots(slots: string[], ids: string[]): string[] {
  const here = new Set(ids);
  const kept = slots.filter((id) => here.has(id));
  const known = new Set(kept);
  return [...kept, ...ids.filter((id) => !known.has(id))];
}

/**
 * The slots after a draw, as in video poker: each dealt card takes the slot
 * of a thrown one, in order; more dealt than thrown go at the end; fewer, and
 * the thrown slots left over close.
 */
export function dealInto(slots: string[], thrown: string[], dealt: string[]): string[] {
  const gone = new Set(thrown);
  const queue = [...dealt];
  const out: string[] = [];
  for (const id of slots) {
    if (!gone.has(id)) out.push(id);
    else if (queue.length) out.push(queue.shift()!);
  }
  return [...out, ...queue];
}

/** The chips a bet of this size puts in: one for a small batch, three for a big one. */
export function chipStack(appetite: Appetite): Appetite[] {
  return Array<Appetite>(appetite === 'big' ? 3 : 1).fill(appetite);
}

/** A team as an option among a bet's owners: those of its people who may own
 *  it (members of the pitch's team), all picked or dropped at once. */
export type OwnerTeam = { id: string; name: string; people: string[]; whole: boolean };

type TeamLike = { id: string; name: string; personal?: boolean; members?: { user: string }[] };

/** The teams to offer after the people: the pitch's own team first (all of
 *  it), then any other team that shares people with it, by name. A private
 *  team, or one with nobody here, is not offered. */
export function ownerTeams(team: TeamLike, others: TeamLike[]): OwnerTeam[] {
  const here = new Set((team.members ?? []).map((m) => m.user));
  const own: OwnerTeam = { id: team.id, name: team.name, people: [...here], whole: true };
  const rest = others
    .filter((o) => o.id !== team.id && !o.personal)
    .map((o) => {
      const people = (o.members ?? []).map((m) => m.user).filter((u) => here.has(u));
      return { id: o.id, name: o.name, people, whole: people.length === (o.members ?? []).length };
    })
    .filter((o) => o.people.length > 0)
    .sort((a, b) => a.name.localeCompare(b.name));
  return here.size ? [own, ...rest] : rest;
}

/** Picking a team: if any of its people is missing, all come in; otherwise
 *  all of them go. The rest of the owners stay, in their order. */
export function toggleTeam(owners: string[], people: string[]): string[] {
  const all = people.every((p) => owners.includes(p));
  return all ? owners.filter((o) => !people.includes(o)) : [...owners, ...people.filter((p) => !owners.includes(p))];
}

/** How much of a team is among the owners. */
export function teamPicked(owners: string[], people: string[]): 'all' | 'some' | 'none' {
  const n = people.filter((p) => owners.includes(p)).length;
  return n === 0 ? 'none' : n === people.length ? 'all' : 'some';
}
