import { expect, test } from 'bun:test';
import type { Artifact, GrillSession, PersonalNote, Report } from '../src/lib/api';
import { brainFeed, grillGroups } from '../src/lib/brain';

const at = (day: number) => `2026-11-${day} 08:00:00.000Z`;
const note = (id: string, day: number): PersonalNote => ({
  id, title: id, body: '', color: '', owner: 'me', workspace: '', updated: at(day), x: 0, y: 0, w: 200, h: 0,
});
const artifact = (id: string, kind: Artifact['kind'], status: Artifact['status'], day: number): Artifact => ({
  id, kind, status, title: id, creator: 'me', touched_at: at(day), pinned: false, live: false, watched: false,
  total: 2, answered: 1, waiting: 1,
});
const session = (id: string, mode: GrillSession['mode'], day: number): GrillSession => ({
  id, mode, team: 'team', title: id, created: at(day), updated: at(day), status: 'idle', error: '', boxes: 0, spec: false,
});

test('Brain counts distinct categories and sorts every source by recent activity', () => {
  const report: Report = {
    id: 'collected', person: 'me', person_name: 'Luna', day: '2026-11-23', status: 'published', published_at: at(27),
    summary: 'Verified scanner calibration.', items: [], questions: [], answers: {}, missing_required: [], parts: [], mine: true,
  };
  const feed = brainFeed({
    thoughts: [note('thought', 26)], notes: [note('sticky', 22)],
    artifacts: [artifact('old grill', 'grill', 'open', 21), artifact('new grill', 'grill', 'handed_off', 28), artifact('markdown', 'markdown', 'open', 25)],
    sessions: [session('hosted grill', 'plan', 24), session('ordinary chat', 'chat', 29)],
    reports: [report],
  });
  expect(feed.entries.map((e) => e.id)).toEqual(['new grill', 'collected', 'thought', 'markdown', 'hosted grill', 'sticky', 'old grill']);
  expect(feed.counts).toEqual({ thoughts: 1, grills: 3, artifacts: 1, notes: 1, reports: 1 });
});

test('Grills split into to answer and answered', () => {
  const done = { ...artifact('done', 'grill', 'open', 20), answered: 2, waiting: 0 };
  const empty = { ...artifact('not asked yet', 'grill', 'open', 20), total: 0, answered: 0, waiting: 0 };
  const feed = brainFeed({
    thoughts: [], notes: [], reports: [],
    artifacts: [artifact('half', 'grill', 'open', 21), done, empty, artifact('handed', 'grill', 'handed_off', 22)],
    sessions: [session('chat waiting', 'plan', 23), session('chat idle', 'spec', 24)],
  });
  const { pending, answered } = grillGroups(feed.entries, (e) => e.id === 'chat waiting');
  expect(pending.map((e) => e.id).sort()).toEqual(['chat waiting', 'half', 'not asked yet']);
  expect(answered.map((e) => e.id).sort()).toEqual(['chat idle', 'done', 'handed']);
});
