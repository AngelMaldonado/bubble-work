// The one place that talks to the server.
//
// Two kinds of call live here and they are not the same thing: PocketBase's own
// record API for structure, and Bubble's routes for everything the rules cannot
// express — the board, documents, the tree, search, assets. Both are the same
// origin (vite proxies in development), so nothing here deals with CORS.

import { i18n, t } from './i18n';
import { named } from './people';
import type { DeptRole } from './personRole';
import { forYouList } from './forYou';
import { mascotFromRow, type MascotIteration, type MascotJobRow, type MascotRow, type MascotSet } from './mascot';
import type { PublicBoardConfig, PublicBoardPatch, PublicBoardSnapshot } from './publicBoard';
import type { GitHubRepo } from './githubRepos';

export type Lifecycle = 'hot' | 'dormant' | 'rip' | 'closed';

export type Heat = {
  lifecycle: Lifecycle;
  score: number;
  reason: string;
  code: string;
  args?: Record<string, string>;
};

export type ThreadHeat = {
  id: string;
  seq: number;
  /** which workspace this row belongs to. Redundant on a one-workspace board, and
   *  the only thing that makes it openable on the all-workspaces board: the
   *  address is made from its workspace's slug and the seq. */
  workspace: string;
  name: string;
  bubble?: string;
  heat: Heat;
  pulse: boolean;
  /** the group of its state; empty when it has none. Decides which verbs it offers. */
  state_group?: State['group'];
  /** its state's id, empty when it has none */
  state?: string;
  /** who has it */
  assignees?: string[];
  /** when anything last happened to it, RFC3339 — the row says it in words */
  at?: string;
  /** the tags in its document's frontmatter, in written order */
  tags?: string[];
  /** words in its Markdown (document and pages, without frontmatter) */
  words?: number;
  /** pages in its folder and images it cites */
  files?: number;
  /** its OWN priority (P1…P4), separate from its bubble's */
  priority?: string;
  /** its step in the department's sequence; 0 or absent, outside it */
  sequence?: number;
  /** its order inside that step, 1 first; 0 or absent, unranked */
  sequence_rank?: number;
  /** its place in the whole department's live line: 1 = now; 0 if it is not
   *  in the sequence or already finished */
  step?: number;
  /** when THIS piece is due, a day. Independent of its bubble's deadline: that
   *  one is the commitment, this one is how it is split up. */
  due_date?: string;
  /** AI fury: only with the feature on and if some rule fired */
  fury?: Fury;
};

/** What happens on a date and is not work: a meeting, a closing, a visit.
 *
 *  Not a thread on purpose: a thread completes, produces evidence and warms,
 *  and a weekly meeting reborn as a thread would keep a bubble 🔥 forever
 *  without anybody working. */
export type CalendarEvent = {
  id: string;
  name: string;
  /** when the FIRST one is; the next ones are computed */
  start: string;
  /** empty is "does not repeat" */
  repeat?: '' | 'daily' | 'weekly' | 'biweekly' | 'monthly';
  notes?: string;
  team?: string;
};

/** What the server accepts: how much fits in each field and what can be uploaded.
 *
 *  From the schema, on every request, not from a copy in the browser: two lists
 *  drift apart, and the one left behind says "fits" or "not allowed" about
 *  something the server answers the other way. */
export type Limits = {
  /** `collection.field` → characters */
  fields: Record<string, number>;
  /** extensions allowed into `assets/`, with the dot */
  accept: string[];
  /** the per-file cap, in bytes */
  bytes: number;
};

/** A row in one of the sequence's side columns: just enough to draw the same
 *  card as the kanban. No heat — a row in those columns already says the only
 *  thing worth knowing about it. */
export type QueueCard = {
  id: string;
  seq?: number;
  workspace: string;
  name: string;
  bubble?: string;
  priority?: string;
  due_date?: string;
  created: string;
  /** who has it: a thread's assignees, a module's owners */
  people?: string[];
};

export type QueuePage = {
  items: QueueCard[];
  page: number;
  /** there is another page after this one. Not a total: counting everything to
   *  draw a button is an expensive query for an answer you get by asking for
   *  one more. */
  more: boolean;
};

export type BubbleHeat = {
  id: string;
  workspace: string;
  name: string;
  /** what this body of work is for */
  objective?: string;
  /** derived from impact × urgency. Never mixed with the band: one says whether
   *  reality is changing, the other how much it matters that it does. */
  priority?: string;
  /** who is accountable. Plural: the 🪦 band asks whether ANYBODY is. */
  owners?: string[];
  outcome?: string;
  closed: boolean;
  /** how it ended, if it did */
  closure?: string;
  /** when it last produced anything, RFC3339 — what the cycle bar measures */
  warm_at?: string;
  /** the freshest thing that happened to it, warm or not (its creation or its threads' latest), RFC3339 */
  at?: string;
  /** its step in the MODULES line, which is not the threads' line: that one
   *  orders pieces and this one bodies of work. 0 or absent, outside it. */
  sequence?: number;
  /** its order inside that step, 1 first; 0 or absent, unranked */
  sequence_rank?: number;
  due_date?: string;
  heat: Heat;
  /** AI fury: its own and its open threads', the most serious */
  fury?: Fury;
  /** a bet: the pitch it carries, the cycle it was bet for, its appetite */
  pitch?: string;
  bet_cycle?: number;
  appetite?: Appetite;
  /** its cycle ended with it open (derived) */
  over_appetite?: boolean;
};

/** Shape Up's appetite: a small batch (up to two weeks) or a big one (the cycle). */
export type Appetite = 'small' | 'big';
/** A shaped idea a team's leads bet on (internal/bubble/pitches.go). */
export type Pitch = {
  id: string; team: string; team_name: string; title: string; body?: string;
  appetite: Appetite; status: 'draft' | 'ready' | 'bet';
  author?: string; author_name?: string; ideas?: string[]; bubble?: string;
  passed_at?: string; created: string; updated: string;
  /** once bet, read from its bubble */
  bet_cycle?: number; owners?: { id: string; name: string }[]; bet_at?: string; closed?: boolean;
  /** its card, derived from its Dump notes: the kind that weighs most (the
   *  suit) and how strongly the Dump says it (A…2); none = a lead's own */
  kind?: string; rank?: string;
  /** crafted from the Dump and untouched since: crafting may throw it away */
  crafted?: boolean;
};
export type CyclePeriod = { kind: 'cycle' | 'cooldown'; number: number; start: string; end: string };
/** A thread assigned to you and not opened yet (a team without the betting table). */
export type TaskCard = {
  id: string; seq: number; name: string; workspace: string; workspace_name: string;
  team: string; team_name: string; bubble_name?: string; priority?: string; due?: string;
  group: string; updated: string;
};
/** A bet as the Inbox shows it: its bubble, its pitch, its cycle. */
export type BetCard = {
  bubble: string; name: string; workspace: string; workspace_name: string;
  team: string; team_name: string; pitch: Pitch; cycle: CyclePeriod;
  when: 'current' | 'next' | 'past'; owners: { id: string; name: string }[];
  mine: boolean; closed: boolean; over_appetite: boolean;
};

/** AI fury (internal/fury): a level from 1 to 3 and the rules that fired.
 *  Computed on its own; it changes neither heat nor order. */
export type FuryLevel = { level: number; name: string; emoji: string; color: string; blink: boolean };
export type FuryReason = { rule: string; level: number; text: string; thread?: string; thread_name?: string };
export type Fury = FuryLevel & { reasons: FuryReason[] };

/** The rule catalogue the global lead edits. */
export type FuryRules = {
  inflated: { on: boolean; threads: number; words: number; active_days: number; age_days: number; level: number; double_level: number };
  overdue: { on: boolean; level: number; late_days: number; late_level: number };
  forgotten: { on: boolean; dormant_level: number; rip_level: number };
  ownerless: { on: boolean; level: number };
  late_in_cycle: { on: boolean; last_days: number; level: number };
  cooldown_spill: { on: boolean; level: number };
};
/** How the Watcher runs (internal/watcher). Set by the global lead. */
/** The Watcher for a team: on, running now, whether its last run failed (the
 *  error only to the team's leads), and its schedule. */
export type WatcherStatus = {
  on: boolean; working: boolean; failed: boolean; error?: string;
  last_status?: string; last_at?: string; every_days: number; at: string;
};
export type WatcherConfig = {
  every_days: 1 | 2 | 7; at: string; strictness: number; lead_summary: boolean;
  model_wrap: string; model_assess: string; model_member: string; updated?: string;
};
/** The Watcher's say on a person: −1, 0 or +1 over their fury, why, and the
 *  threads it cited. Always shown to whoever it moves. */
export type WatcherNote = {
  factor: -1 | 1; reason: string; team: string; team_name: string; window_end: string;
  threads: { ref: string; workspace: string; seq: number; name: string }[];
};
/** A style of the Watcher's personality catalogue (Hermes Agent's presets). */
export type Soul = { key: string; name: string; description: string; emoji: string; kaomoji: string; sample: string; text: string };
/** What the Watcher wrote me. */
export type MemberWrapUp = { body: string; teams: string[]; window_start: string; window_end: string; created: string };
/** A stretch of a team, as the Watcher summed it up for its leads. */
export type LeadSummary = { team: string; team_name: string; window_start: string; window_end: string; body: string };
export type WatchFinding = { text: string; refs: string[] };
export type WatchPerson = { person: string; did: string; refs: string[]; findings: WatchFinding[] };
/** One wrap-up of one team's window. */
export type WatchRun = {
  id: string; team: string; team_name: string; window_start: string; window_end: string;
  period_kind: 'cycle' | 'cooldown'; period_number: number; status: 'running' | 'done' | 'skipped' | 'failed';
  manual: boolean; attempts: number; calls: number; error?: string; finished_at?: string;
  summary?: string; people?: WatchPerson[];
};
export type FuryHook = { url: string; has_secret: boolean; last_status: string; last_at: string; last_sent: number };
/** A destination Bubble tells what happens (integrations such as cuby.work). */
export type Webhook = {
  id: string; name: string; url: string; events: string[]; active: boolean;
  /** the email of the account whose activity it is not told about (the integration's own) */
  skip_actor: string; has_secret: boolean;
  last_status: string; last_at: string; pending: number; dead: number;
};
export type WebhookEdit = { name?: string; url?: string; events?: string[]; active?: boolean; skip_actor?: string };
export type FuryPreview = {
  counts: { thread: number; bubble: number };
  /** how many there are at each level, 0 to 3 */
  levels: number[];
  items: { kind: 'thread' | 'bubble'; id: string; name: string; workspace: string; seq?: number; fury: Fury }[];
};

export type Board = {
  /** the board's workspace, or "" when the board is ALL of them */
  workspace: string;
  at: string;
  tuning: Record<string, number | boolean>;
  /** what this board was made of. Always present, and on a one-workspace board
   *  it holds that one: a client that has to tell "field absent" from "empty
   *  list" is a client with two shapes to handle. */
  workspaces: BoardWorkspace[];
  bubbles: BubbleHeat[];
  threads: ThreadHeat[];
  /** declared relations between threads of this board and of the same team: the
   *  edges of the Blobs view. An old server does not send them. */
  links?: BoardLink[];
};

/** A relation between two threads. `dependency` goes from what is done first
 *  to what waits; `related` has no direction. */
export type BoardLink = { from: string; to: string; kind: 'dependency' | 'related' };

/** Just enough of a workspace to label a row and build the address that
 *  opens it. */
export type BoardWorkspace = { id: string; slug: string; name: string; team?: string; team_name?: string };

export type Workspace = {
  id: string; name: string; slug: string; team?: string;
  /** the chosen mascot's iteration (`project_avatars`), if any */
  avatar?: string;
  /** that mascot's pictures, from the expanded relation */
  mascot?: MascotSet;
};

/** A workspace record with its mascot expanded, as the column reads it. */
type WorkspaceRow = Workspace & { expand?: { avatar?: MascotRow } };
const withMascot = ({ expand, ...w }: WorkspaceRow): Workspace => ({ ...w, mascot: mascotFromRow(expand?.avatar) });

/** A project's mascot iterations, newest first; `can_edit`: may draw and
 *  choose (who may rename it); `images`: the instance has an image model;
 *  `drawing`: a job is under way in the project. */
export type MascotList = { iterations: MascotIteration[]; chosen: string; can_edit: boolean; images: boolean; drawing: boolean };

/** A team's thread template: a named starting document. */
export type ThreadTemplate = { id: string; name: string; body: string; is_default: boolean; position: number };

/** A team: a CONTEXT with its projects, objectives, sequence, calendar, inbox
 *  and channel. `role` is yours; `implicit`, that you hold it by being a global
 *  lead. A `personal` one is seen only by whoever is in it. */
export type Team = {
  id: string;
  name: string;
  personal: boolean;
  owner?: string;
  role: 'lead' | 'member';
  implicit?: boolean;
  members?: { user: string; name: string; role: 'lead' | 'member'; global?: boolean }[];
  /** what the team decides for each feature: 'on', 'off' or '' (inherits the
   *  department's). An old server does not send it. */
  features?: Partial<Record<TeamFeatureKey, TeamFeatureValue>>;
  /** the team's cycle: weeks of building (1–8), then weeks of cooldown (1–2),
   *  from the day the first one started (YYYY-MM-DD). Every team has one. */
  cycle_weeks?: number;
  cooldown_weeks?: number;
  cycle_start?: string;
  /** minutes its people's Reports wait for answers before publishing themselves (15–180) */
  report_expiry_minutes?: number;
  /** days before its cycle's end that the cycle is about to end (1–14, 3 by default) */
  ending_days?: number;
  /** its people's checkout: when their Reports are collected by themselves
   *  ("18:30"; "" none), the working days (ISO, 1 Monday … 7 Sunday) and the
   *  holidays (YYYY-MM-DD). */
  checkout_time?: string;
  checkout_days?: number[];
  holidays?: string[];
};

/** What a lead sets on a team: any of these. */
export type TeamSettings = {
  cycle_weeks?: number; cooldown_weeks?: number; cycle_start?: string; report_expiry_minutes?: number; ending_days?: number;
  checkout_time?: string; checkout_days?: number[]; holidays?: string[];
};

/** A person's checkout (`checkout_get`): when their Report is collected by
 *  itself, theirs or their team's, in their time zone. */
export type Checkout = {
  time: string;
  from?: 'you' | 'team';
  team_time?: string;
  own_time?: string;
  tz: string;
  tz_set: boolean;
  days: number[];
  today: string;
  not_today: boolean;
  holiday?: boolean;
  next_at?: string;
  due: string[];
};

/** What Super Cut closed at the end of a team's cycle: its bets still open. */
export type CycleCut = {
  team: string;
  cycle: number;
  bubbles: { id: string; name: string; workspace: string; workspace_name: string }[];
  /** how the cycle ended: done against open (internal/bubble/supercut.go) */
  stats?: CycleStats;
};

export type Tally = { done: number; open: number };
export type CycleStats = {
  /** bets finished by a person, against still open at the end (cut) */
  bets: Tally;
  /** the team's bubbles closed during the cycle, against open at its end */
  bubbles: Tally;
  /** threads completed in the cycle, against still in progress at its end */
  threads: Tally;
  /** the viewer's own grills of the cycle: answered, against still open */
  grills: Tally;
};

/** Durations of one metric, in hours. */
export type FlowSummary = { n: number; median_hours: number; p85_hours: number; max_hours: number };

/** One period of a team's cadence —a cycle, or the cooldown after it—,
 *  measured from the flow log. `number` counts cycles from 1; a cooldown
 *  carries its cycle's. */
export type FlowPeriod = {
  kind: 'cycle' | 'cooldown';
  number: number;
  start: string;
  end: string;
  plan: string[];
  interruptions: string[];
  completed: string[];
  cycle_time: FlowSummary;
  active_age: FlowSummary;
  review_wait: FlowSummary;
  rework: number;
  reopened: number;
  failed_deployments: number;
};

export type TeamFlow = {
  team: string;
  cycle_weeks: number;
  cooldown_weeks: number;
  cycle_start?: string;
  /** newest first; the first is the current period */
  periods: FlowPeriod[];
  threads: Record<string, { name: string; seq: number; workspace: string }>;
};

/** The features a team can decide on its own. */
export type TeamFeatureKey = 'code' | 'fury' | 'grillme' | 'watcher' | 'dumper' | 'betting';
export type TeamFeatureValue = 'on' | 'off' | '';


/** A bubble as a row: what the planner organises. */
export type BubbleRecord = {
  id: string;
  workspace: string;
  name: string;
  outcome?: string;
  owners?: string[];
  objective?: string;
  impact?: string;
  urgency?: string;
  /** when this body of work is due. It belongs to the bubble, not its threads:
   *  whoever orchestrates decides the deadline. */
  due_date?: string;
  closed_at?: string;
  closure?: string;
  /** when it was born. Set by the server, and what the card counts as age */
  created?: string;
  /** the plan's notebook, in markdown. The outcome is the one-sentence contract;
   *  this is the long form, with its diagrams and images. */
  brief?: string;
};

/** A column of the planner's board: the workflow the workspace defined. */
export type State = {
  id: string;
  name: string;
  group: 'backlog' | 'unstarted' | 'started' | 'review' | 'completed' | 'cancelled';
  position: number;
  is_default: boolean;
};

/** A thread as the planner reads it — the record, not the board's heat view. */
export type ThreadRecord = {
  id: string;
  seq: number;
  name: string;
  workspace: string;
  bubble?: string;
  state?: string;
  completed_at?: string;
  /** its own priority, P1…P4 */
  priority?: string;
  /** its step in the department's sequence */
  sequence?: number;
  /** its order inside that step, 1 first; 0 or absent, unranked */
  sequence_rank?: number;
  assignees?: string[];
};

export type Objective = {
  id: string;
  team?: string;
  name: string;
  outcome?: string;
  due_date?: string;
  position?: number;
  closed_at?: string;
};

export type DumpItem = {
  id: string;
  note: string;
  /** what was understood from the capture, in markdown. In the database and not
   *  in a workspace's tree: a note has no workspace yet, and not having one is
   *  exactly what makes it a note and not work. */
  body?: string;
  captured_by: string;
  thread?: string;
  /** the bubble it became when triaged. It stays pointing instead of being
   *  deleted: its body and images still belong somewhere. */
  bubble?: string;
  created: string;
  /** which channel it came in by (`whatsapp`), if it was not written in the app */
  source?: string;
  /** who sent it over that channel, as the channel puts it */
  source_from?: string;
  /** signed by whoever linked the channel, for a sender nobody linked: then
   *  `captured_by` is not who sent it */
  sender_unknown?: boolean;
  /** who it is signed by, expanded by `dump()` for their name and face */
  expand?: { captured_by?: { id: string; name?: string; email?: string; avatar?: string } };
  /** the team, the context it was born in; empty: the global bucket */
  team?: string;
  /** a voice note (file name), and what was heard of it */
  audio?: string;
  transcript_state?: 'pending' | 'done' | 'failed' | 'off' | '';
  /** in the read-only planner: what the Dumper says, and the fade */
  title?: string; kind?: DumpKind; theme_label?: string; repeats?: number; fade?: 'fresh' | 'faint' | 'archived';
};

/** What the Dumper says of a Dump item (suggestions a person overrides), and
 *  how faded it is (derived). */
export type DumpKind = 'bug' | 'request' | 'idea' | 'question' | 'chore';
export type DumpLabels = {
  id: string; title?: string; kind?: DumpKind; summary?: string;
  theme?: string; theme_label?: string; signal?: string; repeats?: number;
  suggested_team?: string; label_human?: boolean; fade: 'fresh' | 'faint' | 'archived';
};
/** A theme of a team's Dump. */
export type DumpTheme = {
  id: string; team: string; label: string; summary?: string; pinned: boolean; human: boolean;
  items: number; signals: number; last?: string;
};
/** What the Dumper is doing for a team: its avatar's state. */
export type DumperStatus = {
  on: boolean; labeled: number; waiting: number; failed: number; last_tidy?: string;
  /** labels or tidyings under way now */
  working?: number;
  /** the last error, if nothing has worked since */
  error?: string; error_at?: string;
  /** when it tidies (HH:MM UTC) */
  at?: string;
};
export type DumperConfig = { at: string; model: string; embed_model: string; embed_dims: number; updated?: string };

/** How an inbox channel is doing. `extra` is each channel's own. */
export type ChannelStatus = {
  kind: string;
  enabled: boolean;
  state: 'disabled' | 'unlinked' | 'pairing' | 'connecting' | 'connected' | 'error';
  detail?: string;
  extra?: Record<string, unknown>;
};
/** What runs here, and whether there is anything newer. `boot` says whether
 *  this instance can update itself: one launched with `serve` by hand has
 *  nobody to undo an update that does not start, so it is not offered one. */
export type Version = { version: string; latest: string; stale: boolean; boot: boolean };

export type Person = {
  id: string;
  email: string;
  display_name?: string;
  role?: string;
  /** file name in the record itself; `avatarUrl` builds the URL */
  avatar?: string;
  created?: string;
};

/** Which parts of the product the department has switched on. One row. */
export type Features = { id: string; /** AI fury */ fury?: boolean; /** linked repos, GitHub, BW-n */ code?: boolean; /** server-side AI planning */ grillme?: boolean; /** the AI that wraps up each window of work */ watcher?: boolean; /** the AI that keeps the Dump in order */ dumper?: boolean; /** pitches, bets and the Inbox of bets */ betting?: boolean; /** the instance's language */ language?: 'en' | 'es'; updated?: string };

/** What a person chose and has to follow them across devices.
 *
 *  Almost all view state stays in `localStorage` (see `lib/filters.svelte`):
 *  this is only for what cannot. A bag, not a schema — nobody queries or
 *  filters it, only its owner reads and writes it. */
export type Prefs = {
  /** How the Watcher talks to me: a style of its catalogue, or my own soul. */
  watcher?: { style?: string; soul?: string };
  /** the UI language this person chose; absent follows the instance */
  language?: 'en' | 'es' | '';
  /** how the planner is viewed: by modules (bubbles) or by tasks (threads) */
  planner?: 'bubbles' | 'tasks';
  /** Personal shortcuts to threads; they change neither heat, priority nor sequence. */
  thread_pins?: string[];
  project_colors?: Record<string,string>;
  /** the team being worked in; the server uses it as the default team, for the
   *  AI too */
  team?: string;
  /** the board's shape: the execution line or the kanban. Only means something
   *  with the sequence feature on. */
  view?: 'sequence' | 'pool';
  /** the day the week starts on (`Date.getDay()`: 0 Sunday … 6 Saturday);
   *  without it, Monday */
  week_start?: number;
  /** when they saw (or skipped) the welcome; without it, it opens on sign-in */
  onboarded_at?: string;
  /** the last release whose welcome this person saw (lib/releaseWelcome) */
  seen_release?: string;
  /** focus view: Everything and the boards show only what they are doing now */
  focus?: boolean;
  /** the optional places shown in the left column (lib/sidebar.svelte.ts) */
  sidebar?: string[];
  /** the backdrop per team: colour, intensity, grain (lib/backdrop.svelte.ts) */
  team_themes?: Record<string, { color?: string; intensity?: number; grain?: number }>;
};

/** Whose an AGENTS.md is: the planner's (the lead) or the operator's. */
export type AgentsRole = 'planner' | 'operators';

/** A version of an AGENTS.md. Every save is a new row. */
export type AgentsVersion = {
  id: string;
  role: AgentsRole;
  content: string;
  author: string;
  authorName?: string;
  created: string;
};

/** The buoyancy calibration: a single row for the whole department. */
export type Tuning = {
  id: string;
  cycle_hours: number;
  dormant_cycles: number;
  decay_cycles: number;
  grace_cycles: number;
  ownerless_is_rip: boolean;
  /** how many days after its last movement an unpinned temporary artifact is
   *  deleted; without a value (or 0), 30 */
  artifact_days?: number;
  updated?: string;
};

/** One person's place in one workspace. `id` is the MEMBERSHIP's — that is what
 *  a role change or a removal edits — and `user` is the person's. */
export type Member = {
  id: string;
  user: string;
  name: string;
  role: 'lead' | 'member';
  /** the person is deleted: their membership is kept to restore them */
  deleted?: boolean;
  /** their avatar's URL, or empty */
  avatar?: string;
};

/** The inventory: where what makes all this work lives. It is not work and
 *  warms nothing; it is the first thing somebody looks for at three a.m. */
/** A code repository linked to the workspace. `name` may be empty: then the
 *  URL says it, which is how a repository is called out loud. */
export type Repo = {
  id: string;
  workspace: string;
  url: string;
  name?: string;
  hooked?: boolean;
  /** connected with the project's GitHub token: the webhook's id on GitHub */
  gh_hook?: number;
  /** the folder under docs/ its docs/ is synced into (read-only while connected) */
  wiki_dir?: string;
  wiki_pending?: boolean;
  wiki_error?: string;
  wiki_synced?: string;
};

/** A project's GitHub connection. The token never comes back: only its last
 *  four characters, to a lead. */
export type GitHubConn = { connected: boolean; login?: string; key_hint?: string };

export type InvGroup = {
  id: string;
  name: string;
  note?: string;
  /** the slug of the piece that represents it — `computer`, `key`, `servidor`… */
  art?: string;
  image?: string;
  /** how many things are inside — the gallery says so without opening the group */
  items?: number;
  position?: number;
};

export type InvItem = {
  id: string;
  group: string;
  name: string;
  art?: string;
  provider?: string;
  url?: string;
  /** the link to the vault. NEVER the password. */
  vault?: string;
  notes?: string;
  renews_at?: string;
  cost?: string;
  image?: string;
  position?: number;
};

export type Doc = {
  workspace: string;
  path: string;
  thread?: string;
  hash: string;
  /** the markdown — the record, and what an `edits` quote must match */
  content: string;
  /** the same text rendered by the SERVER, so every surface shows one thing */
  html: string;
  done: number;
  /** a wiki page synced from GitHub: `owner/repo`; read-only here */
  source?: string;
  /** the file on GitHub, where it is changed */
  source_url?: string;
  /** the repositories the project's wiki is synced from: while there is one,
   *  every page under docs/ is read-only here and changed with a commit there */
  wiki_from?: string[];
};

/** How much was written to a file within a window. Added and removed kept
 *  apart: "+120 −4" and "+124 −8" are two different afternoons, and a net
 *  hides them. */
export type Churn = { path: string; added: number; removed: number };

export type Entry = {
  path: string;
  name: string;
  title?: string;
  dir: boolean;
  area?: 'thread' | 'doc' | 'asset';
  size?: number;
};

const TOKEN = 'bubble.token';

/**
 * A failed call, with the status kept.
 *
 * The status is what tells a caller WHICH failure this is: 409 means somebody
 * wrote first and the honest answer is to offer a reload, not to show the
 * sentence and lose the edit. Matching on the message would work until the
 * message is reworded.
 */
export class ApiError extends Error {
  constructor(
    message: string,
    readonly status: number,
  ) {
    super(message);
    this.name = 'ApiError';
  }

  get conflict() {
    return this.status === 409;
  }
}

/** An agent token, as the server shows it: never the hash. */
export type AgentToken = {
  id: string;
  owner: string;
  name: string;
  prefix: string;
  expires_at: string;
  last_used_at: string;
  revoked_at: string;
  created: string;
  /** only in the create response: the one time it comes out */
  token?: string;
  // What the server sees this agent has. Empty if it never saw it, or if the
  // server predates this.
  /** `clientInfo` from its last initialize: "claude-code 2.1.2" */
  client?: string;
  /** the X-Bubble-Connect header: which section it was installed with */
  connect_version?: string;
  /** the last agents_md release delivered to it, for which role and when */
  release_read?: string;
  release_role?: string;
  release_read_at?: string;
  /** Which MCP surface it opens: Lean, Work, or Full. */
  profile?: TokenProfile;
};

export type TokenProfile = 'lean' | 'work' | 'full';

/** A person's Report of a day (internal/report): what the collector's AI
 *  drafted from their machine, the questions it asks, and their answers. */
export type ReportPatch = { item: string; include?: boolean; thread?: string; logbook?: string; ticks?: string[]; state?: string };
export type ReportChoice = { id: string; label: string; effect?: string; patch?: ReportPatch[] };
export type ReportQuestion = { id: string; text: string; why?: string; choices: ReportChoice[]; recommendation: string; required: boolean; depends_on?: string[] };
export type ReportItem = {
  id: string;
  title: string;
  kind: 'work' | 'decision' | 'blocker';
  what: string;
  destination: 'thread' | 'new-thread' | 'dump' | 'unmatched';
  thread?: string;
  new_thread_name?: string;
  new_thread_bubble?: string;
  project?: string;
  proposed: { logbook: string; ticks?: string[]; state?: string; evidence?: string[] };
  sources?: string[];
  confidence?: 'high' | 'medium' | 'low';
  problem?: string;
};
export type ReportOutcome = { item: string; ok: boolean; skipped?: boolean; thread?: string; ticked?: string[]; missing?: string[]; error?: string };
export type Report = {
  id: string;
  person: string;
  person_name: string;
  day: string;
  status: 'waiting' | 'ready' | 'published';
  checkout_at?: string;
  expires_at?: string;
  published_at?: string;
  by_expiry?: boolean;
  summary: string;
  items: ReportItem[];
  questions: ReportQuestion[];
  answers: Record<string, string>;
  /** questions answered in the person's own words instead of a choice */
  own_answers?: Record<string, string>;
  parts: { host: string; at: string; drafted_by?: string; sources?: string[] }[];
  outcome?: ReportOutcome[];
  missing_required: string[];
  mine: boolean;
  /** The projects it touches that the reader sees, with the draft's TL;DR. */
  projects?: ReportProject[];
  /** The project (slug) of each thread and bubble its items and choices name. */
  homes?: Record<string, string>;
  /** A scoped /collect Report's project (slug). */
  scope?: string;
};
export type ReportProject = { slug: string; name: string; tldr?: string };

/** A person's own hardware: the ESP collector (internal/devices). */
export type Device = { id: string; name: string; kind: 'collector'; online: boolean; last_seen_at?: string; firmware?: string; created: string };
export type DeviceClaim = Device & { secret: string; mqtt_host: string; mqtt_port: number; ca_pem?: string };

/** A `bw login` waiting for its person's approval, by its code. */
export type BwLogin = { host: string; expires_at: string };

/** The current releases: `agents_md`'s per role and that of the section the
 *  connect prompt installs. Hashes of the text. */
export type AgentReleases = {
  operators?: string;
  planner?: string;
  /** what a lean token reads: the short guide */
  operators_lean?: string;
  planner_lean?: string;
  operators_work?: string;
  planner_work?: string;
  connect?: string;
};

/** A person as seen from user management. */
export type PersonAdmin = Person & { deleted_at?: string; /** when the job purged their personal data */ purged_at?: string };

/** A person's avatar URL, or empty. `thumb` asks for one of the thumbnails
 *  the migration declares (`64x64`, `160x160`). */
export function avatarUrl(p: Pick<Person, 'id' | 'avatar'> | null | undefined, thumb = '') {
  if (!p?.avatar) return '';
  const q = thumb ? `?thumb=${thumb}` : '';
  return `/api/files/users/${p.id}/${encodeURIComponent(p.avatar)}${q}`;
}

/** Ephemeral artifacts: thinking before the work exists. A grill is the first kind. */
export interface ArtifactAnswer {
  verdict: 'accepted' | 'override';
  text?: string;
  via: 'app' | 'harness';
  at?: string;
  /** rendered by the server (same engine as a thread) */
  html?: string;
}
export interface ArtifactQuestion {
  id: string;
  round: number;
  title: string;
  body: string;
  choices?: string[];
  recommendation: string;
  depends_on?: string[];
  answer?: ArtifactAnswer;
  state: 'answered' | 'frontier' | 'blocked';
  body_html?: string;
  recommendation_html?: string;
}
export interface ArtifactEntry {
  seq: number;
  type: string;
  data: Record<string, unknown>;
  author?: string;
  via?: string;
  at?: string;
  html?: string;
}
export interface Artifact {
  id: string;
  kind: string;
  title: string;
  status: 'open' | 'handed_off';
  pinned: boolean;
  creator: string;
  touched_at: string;
  expires_at?: string;
  live: boolean;
  /** an agent is blocked right now, waiting for these answers */
  watched: boolean;
  url?: string;
  total: number;
  answered: number;
  waiting: number;
  questions?: ArtifactQuestion[];
  entries?: ArtifactEntry[];
  document?: { filename: string; seq: number; markdown?: string; html?: string };
  /** present only on a grill addressed to someone: who answers it */
  for?: ArtifactPerson;
  /** present only on a grill addressed to someone: who asked (its creator) */
  from?: ArtifactPerson;
}
/** Someone named on an artifact. `avatar` is the file name in their user
 *  record (`avatarUrl({ id, avatar })`); `avatar_url` is the server's full URL. */
export interface ArtifactPerson {
  id: string;
  name: string;
  avatar?: string;
  avatar_url?: string;
}
/** Something waiting on the signed-in person's answers (`GET /api/for-you`):
 *  an open grill that is theirs to answer (`from` is whoever addressed it to
 *  them, else null), or one of their Grill Me chats with an open round. */
export interface ForYouItem {
  kind: 'grill' | 'grillme';
  /** the artifact's id (`grill`) or the chat's (`grillme`) */
  id: string;
  title: string;
  url: string;
  from: ArtifactPerson | null;
  unanswered: number;
  total: number;
  /** an agent is blocked waiting right now */
  watched: boolean;
  at: string;
}
/** What a person picked in a grill and has not sent yet, kept on the server
 *  (theirs only). On an artifact: answers and reopened questions; in a Grill Me
 *  chat: the open round's picks. Saving an empty one forgets it. */
export interface GrillDraft {
  round?: string;
  drafts?: Record<string, { verdict: 'accepted' | 'override'; text: string }>;
  reopened?: Record<string, boolean>;
  picks?: Record<string, string>;
  updated?: string;
}
export interface AgentStatus {
  live: boolean;
  last_used_at: string;
}

/** What the AI is told (Prompts screen). */
export interface PersonalNote {id:string;owner:string;workspace:string;kind?:'note'|'dump';title:string;body:string;color:string;created?:string;updated:string;x:number;y:number;w:number;h:number;}
export interface PersonalAsset {id:string;collectionId:string;owner:string;workspace:string;note:string;name:string;file:string;}

export interface ToolSpec {
  input_schema: {
    properties?: Record<string, { type?: string | string[]; description?: string }>;
    required?: string[];
  };
  read_only: boolean;
  destructive: boolean;
  arguments: Record<string, unknown>;
  result: unknown;
  format?: 'text' | 'protocol' | 'image';
}

export interface PromptInfo {
  key: string;
  title: string;
  group: 'agentes' | 'sistema' | 'in_app' | 'skills' | 'tools';
  category?: string;
  category_label?: string;
  hint: string;
  edited: boolean;
  /** the binary's original changed since the current version was written */
  stale: boolean;
  updated?: string;
  author?: string;
  content?: string;
  tool_spec?: ToolSpec;
}

/** Development only: the demo bubble (lib/demo.svelte.ts) puts a function
 *  here to slow, fail or reshape answers. Nothing sets it in a build. */
export const devHook: { run?: (path: string, init: RequestInit, go: () => Promise<unknown>) => Promise<unknown> } = {};

class Api {
  token = localStorage.getItem(TOKEN) ?? '';
  me: Person | null = null;

  private async call<T>(path: string, init: RequestInit = {}): Promise<T> {
    if (devHook.run) return devHook.run(path, init, () => this.send<T>(path, init)) as Promise<T>;
    return this.send<T>(path, init);
  }

  private async send<T>(path: string, init: RequestInit = {}): Promise<T> {
    const headers = new Headers(init.headers);
    if (this.token) headers.set('Authorization', this.token);
    // The language the person reads: the server answers in it.
    headers.set('X-Bubble-Lang', i18n.lang);
    // FormData carries its own multipart boundary in the Content-Type. Setting
    // JSON over it produces a body the server cannot parse and an error that
    // blames the upload.
    if (init.body && !(init.body instanceof FormData) && !headers.has('Content-Type')) {
      headers.set('Content-Type', 'application/json');
    }
    const res = await fetch(path, { ...init, headers });
    const text = await res.text();
    let body: any = null;
    try {
      body = text ? JSON.parse(text) : null;
    } catch {
      body = text;
    }
    if (!res.ok) {
      // The server's own sentence is almost always the useful one — "quote more
      // of it", "the document changed since you read it". Do not replace it.
      //
      // But on a validation rejection that sentence is only "Failed to update
      // record.", and what says WHICH field and WHY comes separately, in `data`.
      // Without it, a text that did not fit read as a failure with no cause.
      const fields = body?.data && typeof body.data === 'object'
        ? Object.entries(body.data as Record<string, { message?: string }>)
            .filter(([, v]) => v && typeof v === 'object' && v.message)
            .map(([k, v]) => `${k}: ${v.message}`)
        : [];
      const said = body?.message || res.statusText || `HTTP ${res.status}`;
      const err = new ApiError(fields.length ? `${said} ${fields.join('; ')}` : said, res.status);
      throw err;
    }
    return body as T;
  }

  get signedIn() {
    return !!this.token;
  }

  async signIn(identity: string, password: string) {
    const out = await this.call<{ token: string; record: Person }>(
      '/api/collections/users/auth-with-password',
      { method: 'POST', body: JSON.stringify({ identity, password }) },
    );
    this.token = out.token;
    this.me = out.record;
    localStorage.setItem(TOKEN, out.token);
    return out.record;
  }

  signOut() {
    this.token = '';
    this.me = null;
    localStorage.removeItem(TOKEN);
  }

  async refresh(): Promise<Person | null> {
    if (!this.token) return null;
    try {
      const out = await this.call<{ token: string; record: Person }>(
        '/api/collections/users/auth-refresh',
        { method: 'POST' },
      );
      this.token = out.token;
      this.me = out.record;
      localStorage.setItem(TOKEN, out.token);
      return out.record;
    } catch {
      this.signOut();
      return null;
    }
  }

  async workspaces() {
    // The chosen mascot comes expanded: the column draws it with no second request.
    const out = await this.call<{ items: WorkspaceRow[] }>(
      '/api/collections/workspaces/records?perPage=200&sort=name&expand=avatar',
    );
    return out.items.map(withMascot);
  }

  createWorkspace(name: string, slug: string, team = '') {
    return this.call<Workspace>('/api/collections/workspaces/records', {
      method: 'POST',
      body: JSON.stringify({ name, slug, team }),
    });
  }

  // ---- teams ----

  teams() {
    return this.call<{ teams: Team[]; default: string }>('/api/teams');
  }
  createTeam(name: string) {
    return this.call<{ id: string; name: string }>('/api/teams', { method: 'POST', body: JSON.stringify({ name }) });
  }
  createPersonalTeam(name = '') {
    return this.call<{ id: string; name: string }>('/api/teams/personal', { method: 'POST', body: JSON.stringify({ name }) });
  }
  renameTeam(id: string, name: string) {
    return this.call<{ id: string; name: string }>(`/api/teams/${id}`, { method: 'PATCH', body: JSON.stringify({ name }) });
  }
  setTeamCycle(id: string, cycle: TeamSettings) {
    return this.call<{ id: string }>(`/api/teams/${id}`, { method: 'PATCH', body: JSON.stringify(cycle) });
  }
  /** My checkout: when my Report is collected by itself. */
  checkout() {
    return this.call<Checkout>('/api/me/checkout');
  }
  /** My own checkout time ("" follows the team's), time zone, or "not today". */
  setCheckout(patch: { time?: string; tz?: string; not_today?: boolean }) {
    return this.call<Checkout>('/api/me/checkout', { method: 'PATCH', body: JSON.stringify(patch) });
  }
  /** What Super Cut closed at the end of the team's cycle `cycle`. */
  cycleCut(team: string, cycle: number) {
    return this.call<CycleCut>(`/api/teams/${team}/cut?cycle=${cycle}`);
  }
  async teamTemplates(team: string) {
    return (await this.call<{ templates: ThreadTemplate[] }>(`/api/teams/${team}/templates`)).templates;
  }
  saveTemplate(team: string, id: string, t: { name: string; body: string; is_default: boolean }) {
    return id
      ? this.call<ThreadTemplate>(`/api/templates/${id}`, { method: 'PATCH', body: JSON.stringify(t) })
      : this.call<ThreadTemplate>(`/api/teams/${team}/templates`, { method: 'POST', body: JSON.stringify(t) });
  }
  deleteTemplate(id: string) {
    return this.call<unknown>(`/api/templates/${id}`, { method: 'DELETE' });
  }
  publicBoard(team: string) {
    return this.call<PublicBoardConfig>(`/api/teams/${team}/public-board`);
  }
  savePublicBoard(team: string, patch: PublicBoardPatch) {
    return this.call<PublicBoardConfig>(`/api/teams/${team}/public-board`, {
      method: 'PUT',
      body: JSON.stringify(patch),
    });
  }
  rotatePublicBoard(team: string) {
    return this.call<PublicBoardConfig>(`/api/teams/${team}/public-board/rotate`, { method: 'POST' });
  }
  /** Standalone public board fetch: uses the team's `pb_` token, never the user's session. */
  async fetchPublicBoard(token: string, view = true): Promise<PublicBoardSnapshot> {
    const res = await fetch(`/api/public/board${view ? '?view=1' : ''}`, {
      headers: {
        Authorization: `Bearer ${token}`,
        'X-Bubble-Lang': i18n.lang,
      },
    });
    const text = await res.text();
    let body: any = null;
    try {
      body = text ? JSON.parse(text) : null;
    } catch {
      body = text;
    }
    if (!res.ok) {
      throw new ApiError(body?.message || res.statusText || `HTTP ${res.status}`, res.status);
    }
    return body as PublicBoardSnapshot;
  }
  // ---- the Dumper ----
  dumpLabels(team = '') {
    return this.call<{ items: DumpLabels[] }>(`/api/dump/labels${team ? `?team=${encodeURIComponent(team)}` : ''}`);
  }
  dumpThemes(team: string) {
    return this.call<{ themes: DumpTheme[] }>(`/api/dump/themes?team=${encodeURIComponent(team)}`);
  }
  saveDumpTheme(id: string, body: { label?: string; summary?: string; pinned?: boolean }) {
    return this.call<DumpTheme>(`/api/dump/themes/${id}`, { method: 'PATCH', body: JSON.stringify(body) });
  }
  mergeDumpTheme(id: string, into: string) {
    return this.call<{ into: string }>(`/api/dump/themes/${id}/merge`, { method: 'POST', body: JSON.stringify({ into }) });
  }
  labelDumpItem(id: string, body: { kind?: string; theme?: string; new_theme?: string; unrepeat?: boolean }) {
    return this.call<{ id: string }>(`/api/dump/items/${id}/label`, { method: 'POST', body: JSON.stringify(body) });
  }
  dumperConfig() { return this.call<{ config: DumperConfig; defaults: DumperConfig; ai_ready: boolean }>('/api/dumper/config'); }
  saveDumperConfig(config: DumperConfig | null, reset = false) {
    return this.call<{ config: DumperConfig }>('/api/dumper/config', { method: 'POST', body: JSON.stringify(reset ? { reset: true } : { config }) });
  }
  dumperRun(team: string) { return this.call<{ started: boolean }>('/api/dumper/run', { method: 'POST', body: JSON.stringify({ team }) }); }
  dumperStatus(team: string) {
    return this.call<DumperStatus>(
      `/api/dumper/status?team=${encodeURIComponent(team)}`);
  }

  // ---- pitches, the betting table and the Inbox ----
  pitches(team: string) {
    return this.call<{ pitches: Pitch[]; cycles?: { current?: CyclePeriod; next: CyclePeriod }; deck?: number }>(
      `/api/pitches?team=${encodeURIComponent(team)}`);
  }
  pitch(id: string) { return this.call<Pitch>(`/api/pitches/${id}`); }
  createPitch(body: { team?: string; title?: string; idea?: string; theme?: string }) {
    return this.call<Pitch>('/api/pitches', { method: 'POST', body: JSON.stringify(body) });
  }
  savePitch(id: string, body: Partial<Pick<Pitch, 'title' | 'body' | 'appetite'>> & { status?: 'draft' | 'ready' }) {
    return this.call<Pitch>(`/api/pitches/${id}`, { method: 'PATCH', body: JSON.stringify(body) });
  }
  async deletePitch(id: string) { await this.call<unknown>(`/api/pitches/${id}`, { method: 'DELETE' }); }
  bet(id: string, body: { workspace: string; owners: string[]; cycle: number }) {
    return this.call<Pitch>(`/api/pitches/${id}/bet`, { method: 'POST', body: JSON.stringify(body) });
  }
  pass(id: string) { return this.call<Pitch>(`/api/pitches/${id}/pass`, { method: 'POST' }); }
  /** Takes a bet back, while its bubble has no threads: the pitch goes back on the table. */
  unbet(id: string) { return this.call<Pitch>(`/api/pitches/${id}/unbet`, { method: 'POST' }); }
  /** Crafts the leads' hand from the Dump: the crafted drafts not held go to
   *  the bottom of the deck, and the hand is filled up to 10. */
  craftHand(team: string, hold: string[]) {
    return this.call<{ hand: Pitch[]; dealt: string[]; thrown: string[]; deck: number }>('/api/pitches/craft', { method: 'POST', body: JSON.stringify({ team, hold }) });
  }
  /** The Inbox: the bets one owns (teams with the betting table) and the
   *  threads assigned and not opened yet (teams without it). */
  inbox() { return this.call<{ bets: BetCard[]; tasks: TaskCard[] }>('/api/inbox'); }
  /** The person opened a thread: it leaves their Inbox of unseen tasks. */
  async markSeen(thread: string) { await this.call<unknown>(`/api/threads/${thread}/seen`, { method: 'POST' }); }
  /** A bubble's own row: where it lives. */
  bubbleRecord(id: string) { return this.call<{ id: string; workspace: string }>(`/api/collections/bubbles/records/${id}`); }

  teamFlow(id: string, n = 6) {
    return this.call<TeamFlow>(`/api/teams/${id}/flow?n=${n}`);
  }
  deleteTeam(id: string) {
    return this.call<unknown>(`/api/teams/${id}`, { method: 'DELETE' });
  }
  setTeamMember(team: string, user: string, role: 'lead' | 'member') {
    return this.call<{ members: Team['members'] }>(`/api/teams/${team}/members`, { method: 'POST', body: JSON.stringify({ user, role }) });
  }
  removeTeamMember(team: string, user: string) {
    return this.call<{ members: Team['members'] }>(`/api/teams/${team}/members/${user}`, { method: 'DELETE' });
  }

  /** What a team decides for a feature; '' inherits again. */
  setTeamFeature(team: string, key: TeamFeatureKey, value: TeamFeatureValue) {
    return this.call<{ features: Team['features'] }>(`/api/teams/${team}/features`, {
      method: 'POST',
      body: JSON.stringify({ key, value }),
    });
  }

  async renameWorkspace(id: string, name: string) {
    const out = await this.call<WorkspaceRow>(`/api/collections/workspaces/records/${id}?expand=avatar`, {
      method: 'PATCH',
      body: JSON.stringify({ name }),
    });
    return withMascot(out);
  }

  // ---- a project's mascot (drawn by the instance's image model) ----

  avatars(workspace: string) {
    return this.call<MascotList>(`/api/workspaces/${workspace}/avatars`);
  }
  /** Starts drawing an iteration: from the project's name, or an edit of
   *  `from`. Answers at once with the iteration and its job ("draw"); the
   *  drawing takes 20–60 s in the background. While the project has a job
   *  under way, answers that one's iteration and starts nothing. */
  avatarCreate(workspace: string, body: { prompt?: string; from?: string }) {
    return this.call<MascotIteration>(`/api/workspaces/${workspace}/avatars`, { method: 'POST', body: JSON.stringify(body) });
  }
  /** Starts drawing an iteration's missing band variants, in parallel in the
   *  background; answers at once (its job "variants"). */
  avatarVariants(avatar: string) {
    return this.call<MascotIteration>(`/api/avatars/${avatar}/variants`, { method: 'POST' });
  }
  /** The mascot iterations with a job (live or stale: `drawingProjects`
   *  tells), across the projects the person sees. */
  async avatarJobs() {
    const q = new URLSearchParams({ perPage: '200', filter: "job != ''", fields: 'id,workspace,job,job_started', skipTotal: '1' });
    const out = await this.call<{ items: MascotJobRow[] }>(`/api/collections/project_avatars/records?${q}`);
    return out.items;
  }
  /** Chooses the project's mascot ('' goes back to the band icons). */
  avatarChoose(workspace: string, avatar: string) {
    return this.call<MascotList>(`/api/workspaces/${workspace}/avatar`, { method: 'POST', body: JSON.stringify({ avatar }) });
  }

  // The slug is NOT renamed with it. It is the workspace's address on disk —
  // the repository's directory — and a name people change on a Tuesday must not
  // move a git repo.
  deleteWorkspace(id: string) {
    return this.call<unknown>(`/api/collections/workspaces/records/${id}`, { method: 'DELETE' });
  }

  /** `template`: a team template's name, or 'none'; absent uses the team's default. */
  createThread(fields: { workspace: string; bubble?: string; name: string; template?: string }) {
    return this.call<{ id: string; seq: number }>('/api/collections/threads/records', {
      method: 'POST',
      body: JSON.stringify(fields),
    });
  }

  deleteBubble(id: string) {
    return this.call<unknown>(`/api/collections/bubbles/records/${id}`, { method: 'DELETE' });
  }

  deleteThread(id: string) {
    return this.call<unknown>(`/api/collections/threads/records/${id}`, { method: 'DELETE' });
  }

  createBubble(fields: { workspace: string; name: string; outcome?: string }) {
    return this.call<{ id: string }>('/api/collections/bubbles/records', {
      method: 'POST',
      body: JSON.stringify(fields),
    });
  }

  // ---- the planner ---------------------------------------------------------
  //
  // Plain record calls: the planner reads and writes the same collections the
  // board does, and every rule that guards them is the server's. What is NOT
  // here is a card: the kanban's columns are `states` and what moves across
  // them is a thread.
  states(workspace: string) {
    return this.list<State>('states', workspace, 'position,name');
  }

  threads(workspace: string) {
    return this.list<ThreadRecord>('threads', workspace, '-created');
  }

  /** Every thread this person can see, across every workspace. What the
   *  department's planner is looking at; the rules decide what "can see" means
   *  and the global lead's includes everything. */
  async allThreads() {
    const out = await this.call<{ items: ThreadRecord[] }>(
      '/api/collections/threads/records?perPage=500&sort=-created',
    );
    return out.items;
  }

  /** …and the priorities derived from their BUBBLES, with the same reach.
   *
   *  From the bubble and not the thread: an objective and a priority describe a
   *  body of work, and whoever orchestrates decides them. The operator already
   *  has their own way of ordering the day inside a bubble. */
  async allPriorities() {
    const out = await this.call<{ items: { id: string; priority: string }[] }>(
      '/api/collections/bubble_priority/records?perPage=500',
    );
    return out.items;
  }

  /** A bubble's brief: what the planner wrote about what it is. The board does
   *  not carry it — it is long, with diagrams, and the board is fetched whole on
   *  every change — so it is read when somebody opens it. */
  async bubbleBrief(id: string) {
    const out = await this.call<{ brief?: string }>(
      `/api/collections/bubbles/records/${id}?fields=brief`,
    );
    return out.brief ?? '';
  }

  /** The bubbles you reach, across all your workspaces: what the planner
   *  organises. */
  async allBubbles() {
    const out = await this.call<{ items: BubbleRecord[] }>(
      '/api/collections/bubbles/records?perPage=500&sort=name',
    );
    return out.items;
  }

  // No workspace: the plan belongs to the DEPARTMENT. Everybody signed in reads
  // it, the global lead shapes it, and a thread from any project can hang from
  // any objective — which is what makes the objective worth stating.
  async objectives() {
    const out = await this.call<{ items: Objective[] }>(
      '/api/collections/objectives/records?perPage=500&sort=position,created',
    );
    return out.items;
  }

  /** Who works HERE: the workspace's roster, membership row and all.
   *
   *  Read from `memberships` rather than from `users` on purpose. Everybody
   *  signed in can list people — that is what makes inviting possible — but the
   *  question a workspace asks is not "who exists", it is "who is in this", and
   *  that is a membership. The row's own id comes back because changing a role
   *  or removing somebody edits THE MEMBERSHIP, not the person. */
  async members(workspace: string): Promise<Member[]> {
    const out = await this.call<{
      items: {
        id: string;
        user: string;
        role: 'lead' | 'member';
        expand?: { user?: { display_name?: string; email?: string; deleted_at?: string; avatar?: string } };
      }[];
    }>(
      `/api/collections/memberships/records?perPage=200&expand=user` +
        `&filter=${encodeURIComponent(`workspace='${workspace}'`)}`,
    );
    return out.items.map((m) => ({
      id: m.id,
      user: m.user,
      role: m.role,
      // `display_name` is optional, and PocketBase HIDES another person's email
      // unless they made it visible — so the email is a second try, not the
      // fallback. The last resort is to say so, not to print an id.
      name: named(m.expand?.user, t('no name')),
      deleted: !!m.expand?.user?.deleted_at,
      avatar: avatarUrl({ id: m.user, avatar: m.expand?.user?.avatar }, '64x64'),
    }));
  }

  /** The same roster, shaped for a field that only needs to name a person. */
  async roster(workspace: string) {
    const rows = await this.members(workspace);
    // Without deleted people: their membership is kept so they can be restored,
    // but nobody who can no longer sign in is put in charge.
    return rows.filter((m) => !m.deleted).map((m) => ({ id: m.user, name: m.name, avatar: m.avatar ?? '' }));
  }

  // ---- settings ----------------------------------------------------------

  /** The calibration. One row, seeded by the migration: anybody signed in reads
   *  it and only the global lead changes it. */
  async tuning(): Promise<Tuning> {
    const out = await this.call<{ items: Tuning[] }>('/api/collections/tuning/records?perPage=1');
    if (!out.items[0]) throw new Error(t('no calibration: the tuning row is missing'));
    return out.items[0];
  }

  setTuning(id: string, fields: Partial<Omit<Tuning, 'id' | 'updated'>>) {
    return this.update<Tuning>('tuning', id, fields);
  }

  // ---- inbox channels (global lead) ----

  // Each team has its channel: `team` says which (empty: the default team).
  channels(team = '') {
    return this.call<ChannelStatus[]>(`/api/channels?team=${encodeURIComponent(team)}`);
  }

  setChannel(kind: string, on: boolean, team = '') {
    return this.call<ChannelStatus>(`/api/channels/${kind}/${on ? 'enable' : 'disable'}?team=${encodeURIComponent(team)}`, { method: 'POST' });
  }

  /** A channel's own actions: link, choose a group, unlink… */
  channelAction<T = ChannelStatus>(kind: string, action: string, body: Record<string, unknown> = {}, team = '') {
    return this.call<T>(`/api/channels/${kind}/${action}?team=${encodeURIComponent(team)}`, { method: 'POST', body: JSON.stringify(body) });
  }

  /** The current QR of a channel being linked, as a blob URL. The route needs
   *  a session and an `<img>` sends no headers. Empty if there is none. */
  async channelQR(kind: string, team = ''): Promise<string> {
    const res = await fetch(`/api/channels/${kind}/qr.png?t=${Date.now()}&team=${encodeURIComponent(team)}`, {
      headers: this.token ? { Authorization: this.token } : {},
    });
    return res.ok ? URL.createObjectURL(await res.blob()) : '';
  }

  /** The features switched on. Without a row, everything off: a screen that
   *  shows something the server has not switched on is a broken promise. */
  async features(): Promise<Features> {
    try {
      const out = await this.call<{ items: Features[] }>('/api/collections/features/records?perPage=1');
      return out.items[0] ?? { id: '' };
    } catch {
      return { id: '' };
    }
  }

  setFeatures(id: string, fields: Partial<Omit<Features, 'id' | 'updated'>>) {
    return this.update<Features>('features', id, fields);
  }

  // ---- the viewer's preferences ----
  //
  // The row is born the first time something is saved, not on sign-in: someone
  // who never changed anything needs no row saying they changed nothing. So
  // reading without a row returns `{}` and is not an error.

  /** My row's id, cached so it is not asked on every save. */
  private prefWrite: Promise<void> = Promise.resolve();

  /** A page of one of the sequence's two side columns.
   *
   *  Real paging and not a cut in the client: a department's finished work
   *  grows without a ceiling, and `/api/board` builds the WHOLE set so it can
   *  sort it by heat. That answer is right for a board read at a glance, and
   *  wrong for a list you scroll through. */
  queue(opts: {
    kind: 'threads' | 'bubbles';
    state: 'open' | 'done';
    page?: number;
    /** only this team's projects: the sequence belongs to a team */
    team?: string;
  }): Promise<QueuePage> {
    const q = new URLSearchParams({
      kind: opts.kind,
      state: opts.state,
      page: String(opts.page ?? 1),
    });
    if (opts.team) q.set('team', opts.team);
    return this.call<QueuePage>(`/api/queue?${q}`);
  }

  /** What happens on a date and is not work. The department's, like the
   *  objectives: the global lead writes it and everybody sees it. */
  async calendarEvents(): Promise<CalendarEvent[]> {
    const out = await this.call<{ items: CalendarEvent[] }>(
      '/api/collections/calendar_events/records?perPage=500&sort=start',
    );
    return out.items;
  }

  async prefs(strict = false): Promise<Prefs> {
    if (!this.me) return {};
    try {
      const out = await this.call<{ items: { id: string; value?: Prefs }[] }>(
        '/api/collections/prefs/records?perPage=1',
      );
      const row = out.items[0];
      return row?.value ?? {};
    } catch (e) {
      if (strict) throw e;
      // Without preferences, the usual view. A list that fails is no reason to
      // keep anybody out.
      return {};
    }
  }

  /** Personal patch. Re-read before writing, and this app's changes are
   *  serialised: choosing Modules must not erase the pins (nor the reverse). A
   *  failed read aborts the save; it never replaces the preferences with {}. */
  async setPrefs(patch: Prefs): Promise<void> {
    const user = this.me?.id;
    if (!user) return;
    const write = this.prefWrite.catch(() => {}).then(async () => {
      if (this.me?.id !== user) return;
      const out = await this.call<{ items: { id: string; value?: Prefs }[] }>(
        '/api/collections/prefs/records?perPage=1',
      );
      if (this.me?.id !== user) return;
      const row = out.items[0];
      const value = { ...row?.value, ...patch };
      if (row) await this.update('prefs', row.id, { value });
      else {
        await this.create('prefs', { user, value });
      }
    });
    this.prefWrite = write;
    await write;
  }

  threadRecord(id: string) {
    return this.call<ThreadRecord>(`/api/collections/threads/records/${encodeURIComponent(id)}`);
  }

  // ---- read-only prompt catalog ----
  async prompts() {
    return this.call<PromptInfo[]>('/api/prompts');
  }
  async prompt(key: string) {
    return this.call<PromptInfo>(`/api/prompt?key=${encodeURIComponent(key)}`);
  }

  // ---- agent tokens ----

  /** Mine; the global lead gets everybody's (the rule decides). */
  async tokens(): Promise<(AgentToken & { ownerName: string })[]> {
    const out = await this.call<{
      items: (AgentToken & { expand?: { owner?: { display_name?: string; email?: string; deleted_at?: string } } })[];
    }>('/api/collections/agent_tokens/records?perPage=500&sort=-created&expand=owner');
    return out.items.map((t) => ({ ...t, ownerName: named(t.expand?.owner, '') }));
  }

  createToken(name: string, days: number, profile: TokenProfile = 'work') {
    return this.call<AgentToken>('/api/tokens', { method: 'POST', body: JSON.stringify({ name, days, profile }) });
  }

  /** Which surface a token opens; it takes effect on the agent's next request. */
  tokenProfile(id: string, profile: TokenProfile) {
    return this.call<AgentToken>(`/api/tokens/${id}/profile`, { method: 'POST', body: JSON.stringify({ profile }) });
  }

  // ---- Reports ----

  /** A Report by id, or (no id) your newest one. */
  report(id = '') {
    return this.call<Report>(id ? `/api/reports/${encodeURIComponent(id)}` : '/api/reports/mine');
  }

  /** Answers with one of the question's choices, or (`text`) in your own words. */
  reportAnswer(id: string, question: string, answer: { choice: string } | { text: string }) {
    return this.call<Report>(`/api/reports/${encodeURIComponent(id)}/answer`, { method: 'POST', body: JSON.stringify({ question, ...answer }) });
  }

  reportPublish(id: string) {
    return this.call<Report>(`/api/reports/${encodeURIComponent(id)}/publish`, { method: 'POST', body: '{}' });
  }

  /** Your Reports of the last days, or (team) its people's, for its leads. */
  reports(team = '', days = 14) {
    const q = new URLSearchParams({ days: String(days), ...(team ? { team } : {}) });
    return this.call<Report[]>(`/api/reports?${q}`);
  }

  // ---- devices (the ESP collector) ----

  devices() {
    return this.call<Device[]>('/api/devices');
  }

  deviceStatus() {
    return this.call<{ enabled: boolean; mqtt_host?: string; mqtt_port?: number }>('/api/devices/status');
  }

  /** Claims a device: its id and secret come back once, for the browser to hand it over USB. */
  claimDevice(name: string) {
    return this.call<DeviceClaim>('/api/devices/claim', { method: 'POST', body: JSON.stringify({ name }) });
  }

  deleteDevice(id: string) {
    return this.call<void>(`/api/devices/${encodeURIComponent(id)}`, { method: 'DELETE' });
  }

  /** A waiting `bw login`, to approve or deny. */
  bwLogin(code: string) {
    return this.call<BwLogin>(`/api/bw/login/${encodeURIComponent(code)}`);
  }

  bwDecide(code: string, approve: boolean) {
    return this.call<void>(`/api/bw/login/${encodeURIComponent(code)}/${approve ? 'approve' : 'deny'}`, { method: 'POST', body: '{}' });
  }

  /** `days` from today or from the current expiry, whichever is later; 0 removes it. */
  extendToken(id: string, days: number) {
    return this.call<AgentToken>(`/api/tokens/${id}/extend`, { method: 'POST', body: JSON.stringify({ days }) });
  }

  renameToken(id: string, name: string) {
    return this.call<AgentToken>(`/api/tokens/${id}/rename`, { method: 'POST', body: JSON.stringify({ name }) });
  }

  revokeToken(id: string) {
    return this.call<AgentToken>(`/api/tokens/${id}/revoke`, { method: 'POST', body: '{}' });
  }

  /** What each agent's reading is compared against. */
  agentReleases() {
    return this.call<AgentReleases>('/api/agents/release');
  }

  // ---- the instance's AI and Grill Me ----

  /** Whether there is AI and with which model. URL and key hint, only to the global lead. */
  aiConfig() {
    return this.call<AiConfig>('/api/ai/config');
  }
  /** Edit with AI: the model's proposal for a Markdown text (or the passage
   *  `from`–`to` of it). Nothing is written: the screen applies it, or not. */
  aiEdit(body: { markdown: string; instruction: string; from?: number; to?: number; what?: string }) {
    return this.call<{ markdown: string; message: string }>('/api/ai/edit', { method: 'POST', body: JSON.stringify(body) });
  }
  /** Global lead only. An empty key keeps the saved one. */
  saveAiConfig(body: { base_url?: string; api_key?: string; model?: string; transcribe_model?: string; image_model?: string; clear?: boolean }) {
    return this.call<AiConfig>('/api/ai/config', { method: 'POST', body: JSON.stringify(body) });
  }
  /** Lists the proxy's models: with what was typed, or with what is saved. */
  testAi(body: { base_url?: string; api_key?: string } = {}) {
    return this.call<{ models: string[]; ms: number; base_url?: string }>('/api/ai/test', { method: 'POST', body: JSON.stringify(body) });
  }
  /** Draws one small, low-quality image with the saved proxy and `model` (or
   *  the saved image model). */
  testImage(model = '') {
    return this.call<{ ok: boolean; model: string; ms: number }>('/api/ai/test-image', { method: 'POST', body: JSON.stringify({ model }) });
  }
  grillSessions(team = '') {
    return this.call<{ sessions: GrillSession[]; configured: boolean }>(
      `/api/grillme/sessions${team ? `?team=${encodeURIComponent(team)}` : ''}`);
  }
  /** A session is born with its first message and its mode; the turn runs on the server. */
  grillCreate(team: string, mode: GrillMode, msg: GrillOutgoing) {
    return this.call<GrillSession>('/api/grillme/sessions', { method: 'POST', body: JSON.stringify({ team, mode, ...msg }) });
  }
  grillGet(id: string) {
    return this.call<GrillDetail>(`/api/grillme/sessions/${id}`);
  }
  grillDraft(id: string) {
    return this.call<GrillDraft>(`/api/grillme/sessions/${id}/draft`);
  }
  saveGrillDraft(id: string, draft: Pick<GrillDraft, 'round' | 'picks'>) {
    return this.call<GrillDraft>(`/api/grillme/sessions/${id}/draft`, { method: 'PUT', body: JSON.stringify(draft) });
  }
  grillSend(id: string, msg: GrillOutgoing) {
    return this.call<GrillSession>(`/api/grillme/sessions/${id}/messages`, { method: 'POST', body: JSON.stringify(msg) });
  }
  /** Uploads a loose image or audio; it is tied to the session when sent. */
  grillUpload(file: File, transcript = '') {
    const form = new FormData();
    form.append('file', file, file.name);
    if (transcript) form.append('transcript', transcript);
    return this.call<GrillFile>('/api/grillme/files', { method: 'POST', body: form });
  }
  /** The transcription the browser made. */
  grillTranscript(id: string, transcript: string) {
    return this.call<GrillFile>(`/api/grillme/files/${id}`, { method: 'PATCH', body: JSON.stringify({ transcript }) });
  }
  async grillDropFile(id: string) {
    await this.call<unknown>(`/api/grillme/files/${id}`, { method: 'DELETE' });
  }
  /** The @ menu: the projects (or what is inside `kind`/`id`), or whatever is named like `q`. */
  grillRefs(p: { team?: string; kind?: string; id?: string; q?: string }) {
    const qs = new URLSearchParams();
    for (const [k, v] of Object.entries(p)) if (v) qs.set(k, v);
    return this.call<GrillRef[]>(`/api/grillme/refs?${qs}`);
  }
  grillRename(id: string, title: string) {
    return this.call<GrillSession>(`/api/grillme/sessions/${id}`, { method: 'PATCH', body: JSON.stringify({ title }) });
  }
  /** Pin a chat to the top of the person's list, or unpin it. */
  grillPin(id: string, pinned: boolean) {
    return this.call<GrillSession>(`/api/grillme/sessions/${id}`, { method: 'PATCH', body: JSON.stringify({ pinned }) });
  }
  async grillDelete(id: string) {
    await this.call<unknown>(`/api/grillme/sessions/${id}`, { method: 'DELETE' });
  }
  /** What the person corrected by hand in the proposal's summary. */
  /** Corrects by hand the README of a new project in the proposal. */
  grillReadmeEdit(id: string, key: string, markdown: string) {
    return this.call<{ readme: string; readme_html: string }>(`/api/grillme/sessions/${id}/projects/${encodeURIComponent(key)}/readme`, {
      method: 'PUT', body: JSON.stringify({ markdown }),
    });
  }
  /** Corrects by hand a proposed wiki page, before writing it. */
  grillDocEdit(id: string, key: string, markdown: string) {
    return this.call<{ markdown: string; html: string }>(`/api/grillme/sessions/${id}/docs/${encodeURIComponent(key)}`, {
      method: 'PUT', body: JSON.stringify({ markdown }),
    });
  }
  grillSummaryEdit(id: string, markdown: string) {
    return this.call<{ summary: string; summary_html: string }>(`/api/grillme/sessions/${id}/summary`, {
      method: 'PUT', body: JSON.stringify({ markdown }),
    });
  }
  /** What the person corrected by hand in the spec. */
  grillSpecEdit(id: string, markdown: string) {
    return this.call<GrillSpec>(`/api/grillme/sessions/${id}/spec`, { method: 'PUT', body: JSON.stringify({ markdown }) });
  }
  /** Create the proposal's structure, as whoever presses it. */
  grillBubble(id: string) {
    return this.call<GrillBubbled>(`/api/grillme/sessions/${id}/bubble`, { method: 'POST', body: '{}' });
  }

  // ---- the Watcher ----

  watcherConfig() {
    return this.call<{ config: WatcherConfig; defaults: WatcherConfig; ai_ready: boolean }>('/api/watcher/config');
  }
  /** Global lead only. `reset` goes back to the defaults. */
  saveWatcherConfig(config: WatcherConfig | null, reset = false) {
    return this.call<{ config: WatcherConfig }>('/api/watcher/config', {
      method: 'POST',
      body: JSON.stringify(reset ? { reset: true } : { config }),
    });
  }
  /** Global lead only: wraps up a team's work up to now, in the background. */
  watcherRun(team: string) {
    return this.call<{ started: boolean }>('/api/watcher/run', { method: 'POST', body: JSON.stringify({ team }) });
  }
  /** The Watcher's personality catalogue, in my language. */
  watcherSouls() {
    return this.call<{ souls: Soul[]; default: string; max_chars: number }>('/api/watcher/souls');
  }
  /** My newest wrap-up from the Watcher, if it wrote me one. */
  watcherMe() {
    return this.call<{ message: MemberWrapUp | null }>('/api/watcher/me');
  }
  /** Leads: with `team`, that team's lead summaries, newest first; without,
   *  the newest of each team you lead where the Watcher works. */
  watcherLeads(team = '', limit = 20) {
    const q = new URLSearchParams({ limit: String(limit), ...(team ? { team } : {}) });
    return this.call<{ summaries: LeadSummary[] }>(`/api/watcher/leads?${q}`);
  }
  /** Global lead only: the latest runs, with each one's team summary. */
  /** What the Watcher is doing for a team: its avatar's mood. */
  watcherStatus(team: string) {
    return this.call<WatcherStatus>(`/api/watcher/status?team=${encodeURIComponent(team)}`);
  }
  watcherRuns(team = '', limit = 20) {
    const q = new URLSearchParams({ limit: String(limit), ...(team ? { team } : {}) });
    return this.call<{ runs: WatchRun[] }>(`/api/watcher/runs?${q}`);
  }

  // ---- AI fury ----

  furyRules() {
    return this.call<{ on: boolean; rules: FuryRules; defaults: FuryRules; levels: FuryLevel[] }>('/api/fury/rules');
  }

  /** Global lead only. `reset` goes back to the defaults. */
  saveFuryRules(rules: FuryRules | null, reset = false) {
    return this.call<{ on: boolean; rules: FuryRules }>('/api/fury/rules', {
      method: 'POST',
      body: JSON.stringify(reset ? { reset: true } : { rules }),
    });
  }

  /** My fury: what is assigned to me and the bubbles I answer for. */
  myFury() {
    return this.call<{ on: boolean; level: FuryLevel; items: FuryPreview['items']; watcher?: WatcherNote }>('/api/fury/me');
  }

  /** The traffic-light webhook (global lead). `secret` only arrives when it is
   *  first configured or rotated. */
  furyHook() {
    return this.call<FuryHook>('/api/fury/hook');
  }
  saveFuryHook(body: { url?: string; rotate?: boolean }) {
    return this.call<FuryHook & { secret?: string }>('/api/fury/hook', { method: 'POST', body: JSON.stringify(body) });
  }
  testFuryHook() {
    return this.call<FuryHook & { sent: number; failed: number; status: string }>('/api/fury/hook/test', { method: 'POST', body: '{}' });
  }

  /** The integrations' webhooks (global lead only) and the events available. */
  webhooks() {
    return this.call<{ webhooks: Webhook[]; events: string[] }>('/api/webhooks');
  }
  /** Create one: the secret comes out in the response, and it is the only time. */
  createWebhook(body: WebhookEdit) {
    return this.call<Webhook & { secret: string }>('/api/webhooks', { method: 'POST', body: JSON.stringify(body) });
  }
  saveWebhook(id: string, body: WebhookEdit & { rotate?: boolean }) {
    return this.call<Webhook & { secret?: string }>(`/api/webhooks/${id}`, { method: 'POST', body: JSON.stringify(body) });
  }
  testWebhook(id: string) {
    return this.call<Webhook & { ok: boolean }>(`/api/webhooks/${id}/test`, { method: 'POST', body: '{}' });
  }
  async deleteWebhook(id: string) {
    await this.call<unknown>(`/api/webhooks/${id}`, { method: 'DELETE' });
  }

  /** What would fire now with these rules, even with the feature off. */
  furyPreview(rules: FuryRules) {
    return this.call<FuryPreview>('/api/fury/preview', { method: 'POST', body: JSON.stringify({ rules }) });
  }

  // ---- people management (global lead) ----

  // ---- a thread's priority and sequence (global lead) ----

  /** A thread's OWN priority; empty removes it. */
  setThreadPriority(id: string, priority: string) {
    return this.update<ThreadRecord>('threads', id, { priority });
  }

  /** A thread's step in the sequence; 0 takes it out. */
  setSequence(id: string, sequence: number) {
    return this.update<ThreadRecord>('threads', id, { sequence });
  }

  /** Finish a thread: it moves to its project's "completed" state. */
  completeThread(id: string) {
    return this.call<{ id: string; state: string }>(`/api/threads/${id}/complete`, { method: 'POST' });
  }

  /** All of them, deleted included: restoring needs to see them. */
  async allPeople(): Promise<PersonAdmin[]> {
    const out = await this.call<{ items: PersonAdmin[] }>(
      '/api/collections/users/records?perPage=500&sort=display_name,email',
    );
    return out.items;
  }

  /** How many projects each person has, `user` → names. */
  async membershipsByPerson(): Promise<Record<string, string[]>> {
    const out = await this.call<{
      items: { user: string; expand?: { workspace?: { name?: string } } }[];
    }>('/api/collections/memberships/records?perPage=1000&expand=workspace');
    const by: Record<string, string[]> = {};
    for (const m of out.items) (by[m.user] ??= []).push(m.expand?.workspace?.name ?? '?');
    return by;
  }

  createPerson(fields: { email: string; name: string; password: string; role: 'lead' | 'member' }) {
    return this.call<PersonAdmin>('/api/people', { method: 'POST', body: JSON.stringify(fields) });
  }

  /** A person's role in the department: member, team lead of `teams` (shared
   *  teams, written as their lead rows) or global lead. Global lead only. Not
   *  to be confused with `setRole`, which is their membership's in a project. */
  setPersonRole(id: string, role: DeptRole, teams: string[] = []) {
    return this.call<{ person: string; role: DeptRole; teams: string[] }>(`/api/people/${id}/role`, {
      method: 'PUT',
      body: JSON.stringify({ role, teams }),
    });
  }

  deletePerson(id: string) {
    return this.call<PersonAdmin>(`/api/people/${id}/delete`, { method: 'POST', body: '{}' });
  }

  restorePerson(id: string) {
    return this.call<PersonAdmin>(`/api/people/${id}/restore`, { method: 'POST', body: '{}' });
  }

  /** Change my own: name, or the avatar (with `FormData`). Keeps `me` up to
   *  date, which is what the rest of the app reads. */
  async updateMe(fields: Record<string, unknown> | FormData): Promise<Person> {
    if (!this.me) throw new Error(t('not signed in'));
    const out = await this.call<Person>(`/api/collections/users/records/${this.me.id}`, {
      method: 'PATCH',
      body: fields instanceof FormData ? fields : JSON.stringify(fields),
    });
    this.me = { ...this.me, ...out };
    return this.me;
  }

  /** Change the password.
   *
   *  PocketBase rotates the person's `tokenKey` when it changes, so the token
   *  the request was made with stops working that same instant — and with it
   *  that of any agent using this session. We sign in again with the new one so
   *  the screen is not left without a session mid-sentence. */
  async changePassword(oldPassword: string, password: string) {
    if (!this.me) throw new Error(t('not signed in'));
    const email = this.me.email;
    await this.call(`/api/collections/users/records/${this.me.id}`, {
      method: 'PATCH',
      body: JSON.stringify({ oldPassword, password, passwordConfirm: password }),
    });
    return this.signIn(email, password);
  }

  /** Everybody with an account. Listing people is open to anybody signed in —
   *  that is what makes an invitation possible — and it is deliberately NOT the
   *  same list as a workspace's roster. */
  async people() {
    const out = await this.call<{ items: Person[] }>(
      `/api/collections/users/records?perPage=500&sort=display_name,email` +
        // Whoever is invited has to be able to sign in.
        `&filter=${encodeURIComponent(`deleted_at = ""`)}`,
    );
    return out.items;
  }

  /** How much fits in each text field, `collection.field` → characters. The
   *  server's schema says so; see `lib/limits`. */
  limits(): Promise<Limits> {
    return this.call<Limits>('/api/limits');
  }

  /** What is running. No session: it is the same answer the container's
   *  healthcheck looks at, and one that needed a session would be no use for
   *  that. */
  async version(): Promise<Version> {
    try {
      const out = await this.call<Version>('/api/version');
      return { version: out.version ?? '', latest: out.latest ?? '', stale: !!out.stale, boot: !!out.boot };
    } catch {
      return { version: '', latest: '', stale: false, boot: false };
    }
  }

  /** Update this instance. Answers 202 and the server goes away: what changes
   *  the version and knows how to undo it is the launcher, not the server. What
   *  follows is waiting for `/api/version` to say another number. */
  selfUpdate(version?: string) {
    return this.call<{ from: string; to: string; backup: string }>('/api/update', {
      method: 'POST',
      body: JSON.stringify(version ? { version } : {}),
    });
  }

  // ---- where the code lives ---------------------------------------------
  //
  // One row per repository. Not the workspace's markdown tree — this server
  // writes that and it is not chosen — but the link to where the code is,
  // which this server does not touch.

  async repos(workspace: string): Promise<Repo[]> {
    const out = await this.call<{ items: Repo[] }>(
      `/api/collections/workspace_repos/records?perPage=100&sort=created` +
        `&filter=${encodeURIComponent(`workspace='${workspace}'`)}`,
    );
    return out.items;
  }

  addRepo(workspace: string, url: string, name = '') {
    return this.create<Repo>('workspace_repos', { workspace, url, name });
  }

  /** Connect a forge's webhook: a new secret, shown once. */
  connectRepoHook(id: string) {
    return this.call<{ path: string; secret: string }>(`/api/repos/${id}/hook`, { method: 'POST' });
  }
  disconnectRepoHook(id: string) {
    return this.call<unknown>(`/api/repos/${id}/hook`, { method: 'DELETE' });
  }

  /** Unlink a repository (`repo_unlink`). `purge`: its wiki folder
   *  (docs/<dir>/) goes too; otherwise its pages stay as ordinary ones. */
  removeRepo(id: string, purge = false) {
    return this.call<{ repo: string; deleted: boolean; purged?: string; removed?: number }>(
      `/api/repos/${id}${purge ? '?purge=true' : ''}`, { method: 'DELETE' });
  }

  // ---- the project's GitHub token -----------------------------------------
  //
  // A lead pastes it once; it never comes back. With it the box lists the
  // repositories it sees, and linking one registers its webhook on GitHub and
  // syncs its docs/ into the wiki.

  githubConn(workspace: string) {
    return this.call<GitHubConn>(`/api/workspaces/${workspace}/github`);
  }
  /** An empty token keeps the one there is; `clear` removes it. */
  setGithubToken(workspace: string, body: { token?: string; clear?: boolean }) {
    return this.call<GitHubConn>(`/api/workspaces/${workspace}/github`, { method: 'POST', body: JSON.stringify(body) });
  }
  githubRepos(workspace: string) {
    return this.call<GitHubRepo[]>(`/api/workspaces/${workspace}/github/repos`);
  }
  /** Link `owner/repo` with the token: the webhook on GitHub, then its docs/. */
  linkGithubRepo(workspace: string, repo: string) {
    return this.call<Repo>(`/api/workspaces/${workspace}/github/repos`, { method: 'POST', body: JSON.stringify({ repo }) });
  }
  /** Connect a repository already linked, with the token instead of by hand. */
  connectRepoGithub(id: string) {
    return this.call<Repo>(`/api/repos/${id}/github`, { method: 'POST' });
  }

  /** My role HERE. The global lead writes everywhere; everybody else, only
   *  where their membership says lead. Asked with one row and not the whole
   *  roster because the answer is one word. */
  async myRole(workspace: string): Promise<'lead' | 'member' | ''> {
    if (this.me?.role === 'lead') return 'lead';
    try {
      const out = await this.call<{ items: { role: 'lead' | 'member' }[] }>(
        `/api/collections/memberships/records?perPage=1&fields=role` +
          `&filter=${encodeURIComponent(
            `workspace='${workspace}' && user='${this.me?.id ?? ''}'`,
          )}`,
      );
      return out.items[0]?.role ?? '';
    } catch {
      return '';
    }
  }

  // ---- the inventory -----------------------------------------------------
  //
  // Seeing it is ASSIGNED, with a row. Asking "is it mine?" is reading your own:
  // the rule shows yours and no other, so the app can find out whether it has
  // permission without asking permission to find out.
  async seesInventory() {
    if (this.me?.role === 'lead') return true;
    try {
      const out = await this.call<{ totalItems: number }>(
        `/api/collections/inventory_access/records?perPage=1` +
          `&filter=${encodeURIComponent(`user='${this.me?.id ?? ''}'`)}`,
      );
      return out.totalItems > 0;
    } catch {
      return false;
    }
  }

  /** Who can see it. Only the global lead reads all of it: handing it out is
   *  their job. */
  async inventoryAccess() {
    const out = await this.call<{
      items: { id: string; user: string; expand?: { user?: { display_name?: string; email?: string } } }[];
    }>('/api/collections/inventory_access/records?perPage=200&expand=user');
    return out.items.map((r) => ({
      id: r.id,
      user: r.user,
      name: r.expand?.user?.display_name || r.expand?.user?.email || t('no name'),
    }));
  }

  grantInventory(user: string) {
    return this.create<{ id: string }>('inventory_access', { user });
  }

  async invGroups(): Promise<InvGroup[]> {
    const out = await this.call<{ items: (InvGroup & { collectionId: string })[] }>(
      '/api/collections/inventory_groups/records?perPage=200&sort=position,name',
    );
    // The counts are fetched separately and in one call: a gallery that costs a
    // request per card is a gallery that stops being drawn.
    const items = await this.call<{ items: { group: string }[] }>(
      '/api/collections/inventory_items/records?perPage=500&fields=group',
    );
    const by: Record<string, number> = {};
    for (const i of items.items) by[i.group] = (by[i.group] ?? 0) + 1;
    return out.items.map((g) => ({
      ...g,
      items: by[g.id] ?? 0,
      image: g.image ? this.fileUrl('inventory_groups', g.id, String(g.image)) : '',
    }));
  }

  createInvGroup(fields: { name: string; note?: string; art?: string }) {
    return this.create<{ id: string }>('inventory_groups', fields);
  }

  createInvItem(fields: Record<string, unknown>) {
    return this.create<{ id: string }>('inventory_items', fields);
  }

  async invItems(group: string): Promise<InvItem[]> {
    const out = await this.call<{ items: (InvItem & { collectionId: string })[] }>(
      `/api/collections/inventory_items/records?perPage=500&sort=position,name` +
        `&filter=${encodeURIComponent(`group='${group}'`)}`,
    );
    return out.items.map((i) => ({
      ...i,
      image: i.image ? this.fileUrl('inventory_items', i.id, String(i.image)) : '',
    }));
  }

  /** A PocketBase file's url. Inventory images do not go into the workspace's
   *  `assets/` on purpose: that tree belongs to one project, and a domain
   *  invoice belongs to none. */
  fileUrl(collection: string, id: string, file: string) {
    return `/api/files/${collection}/${id}/${file}`;
  }

  /** "Still here." The server stamps the time; this only says who asked. */
  beat() {
    return this.call<{ at: string }>('/api/presence', { method: 'POST' });
  }

  /** Claim a realtime stream as this person, and say what to hear about.
   *
   *  The EventSource that opened the stream is ANONYMOUS — it cannot carry a
   *  header — so this is where the token arrives and where the connection stops
   *  being a stranger's. Sending it again with a different list replaces the
   *  subscriptions rather than adding to them, which is PocketBase's contract
   *  and not ours. */
  subscribe(clientId: string, subscriptions: string[]) {
    return this.call<unknown>('/api/realtime', {
      method: 'POST',
      body: JSON.stringify({ clientId, subscriptions }),
    });
  }

  /** Who has said it lately. One row per person, so this is small by
   *  construction; WHAT counts as online is decided by the reader, not stored. */
  async presence() {
    const out = await this.call<{
      items: { user: string; at: string; expand?: { user?: { display_name?: string; email?: string; deleted_at?: string; avatar?: string } } }[];
    }>('/api/collections/presence/records?perPage=200&expand=user');
    return out.items.filter((r) => !r.expand?.user?.deleted_at).map((r) => ({
      id: r.user,
      at: r.at,
      avatar: avatarUrl({ id: r.user, avatar: r.expand?.user?.avatar }, '64x64'),
      name: r.expand?.user?.display_name || r.expand?.user?.email || 'alguien',
    }));
  }

  /** An invitation is a ROW: one person, one workspace, one role. The server
   *  decides who may write it — this workspace's lead, or the global one. */
  invite(workspace: string, user: string, role: 'lead' | 'member' = 'member') {
    return this.create<{ id: string }>('memberships', { workspace, user, role });
  }

  setRole(membership: string, role: 'lead' | 'member') {
    return this.update('memberships', membership, { role });
  }

  bubbles(workspace: string) {
    return this.list<{ id: string; name: string; closed_at?: string }>('bubbles', workspace, 'name');
  }

  /** The derived priorities, by BUBBLE. A VIEW collection: the server computes
   *  it from impact × urgency, and nothing writes to it. */
  priorities(workspace: string) {
    return this.list<{ id: string; priority: string }>('bubble_priority', workspace, 'id');
  }

  /** The Dump this person sees: their teams' and, for the global lead, the
   *  global bucket. What was captured before anybody decided it is work. */
  async dump() {
    const out = await this.call<{ items: DumpItem[] }>(
      '/api/collections/dump_items/records?perPage=500&sort=-created&expand=captured_by',
    );
    return out.items;
  }

  /** This person's own WhatsApp number (hidden from everyone else), and
   *  setting it: what they send to a team's WhatsApp is then signed by them,
   *  and what they sent before is claimed (`claimed`). Empty unlinks it. */
  myWhatsApp() {
    return this.call<{ number: string }>('/api/me/whatsapp');
  }
  setMyWhatsApp(number: string) {
    return this.call<{ number: string; claimed?: number }>('/api/me/whatsapp', {
      method: 'PUT',
      body: JSON.stringify({ number }),
    });
  }

  private async list<T>(collection: string, workspace: string, sort: string) {
    const out = await this.call<{ items: T[] }>(
      `/api/collections/${collection}/records?perPage=500&sort=${sort}` +
        `&filter=${encodeURIComponent(`workspace='${workspace}'`)}`,
    );
    return out.items;
  }

  create<T>(collection: string, fields: Record<string, unknown>) {
    return this.call<T>(`/api/collections/${collection}/records`, {
      method: 'POST',
      body: JSON.stringify(fields),
    });
  }

  update<T>(collection: string, id: string, fields: Record<string, unknown>) {
    return this.call<T>(`/api/collections/${collection}/records/${id}`, {
      method: 'PATCH',
      body: JSON.stringify(fields),
    });
  }

  remove(collection: string, id: string) {
    return this.call<unknown>(`/api/collections/${collection}/records/${id}`, { method: 'DELETE' });
  }

  board(workspace: string) {
    return this.call<Board>(`/api/workspaces/${workspace}/board`);
  }

  /** ALL: the bubbles of every workspace you reach, on one board.
   *
   *  The server aggregates it, not this client. Asking for a board per
   *  workspace would be N answers computed at N different instants — heat is a
   *  function of time — and comparing two bubbles measured against two "nows"
   *  is exactly what this screen exists not to do.
   *
   *  `shared` is "All teams" (global lead only): the server leaves out every
   *  project of a personal team, yours included. */
  allBoard(scope: '' | 'shared' = '') {
    return this.call<Board>(scope ? `/api/board?scope=${scope}` : '/api/board');
  }

  /** What moved, per file. Computed by git, which already has the answer:
   *  every write here is a commit. Empty `since` is THE CYCLE — the same window
   *  everything else is measured against. */
  async changes(workspace: string, since = '') {
    const out = await this.call<{ changes: Churn[] }>(
      `/api/workspaces/${workspace}/changes${since ? `?since=${encodeURIComponent(since)}` : ''}`,
    );
    return out.changes;
  }

  /** And the same in words: the patch git writes, PLUS both sides. A patch is
   *  what git prints; two documents are what a diff view needs, and rebuilding
   *  one side from the other in the browser would be a second implementation of
   *  "what changed". */
  diff(workspace: string, path: string, since = '') {
    return this.call<{ path: string; diff: string; before: string; after: string }>(
      `/api/workspaces/${workspace}/diff?path=${encodeURIComponent(path)}` +
        (since ? `&since=${encodeURIComponent(since)}` : ''),
    );
  }

  tree(workspace: string) {
    return this.call<{ entries: Entry[] }>(`/api/workspaces/${workspace}/tree`);
  }

  search(workspace: string, q: string) {
    return this.call<{ hits: any[] }>(
      `/api/workspaces/${workspace}/search?q=${encodeURIComponent(q)}`,
    );
  }

  /** The board one reaches, the Dump one sees, and one's own artifacts. */
  readPlanner() {
    return this.call<{ board: Board; dump: DumpItem[]; artifacts: Artifact[] }>('/api/planner/read');
  }

  /** My space's notes: the canvas. Quick dumps live in the Brain, off it. */
  personalNotes() { return this.call<{items:PersonalNote[]}>('/api/collections/personal_notes/records?perPage=500&sort=-updated&filter=' + encodeURIComponent("kind != 'dump'")); }
  /** The Brain's quick dumps, newest first. */
  async brainDumps() {
    const out = await this.call<{ items: PersonalNote[] }>('/api/collections/personal_notes/records?perPage=200&sort=-created&filter=' + encodeURIComponent("kind = 'dump'"));
    return out.items;
  }
  /** Keep something in the Brain: the first line is its title. */
  brainCapture(text: string) {
    const all = text.trim();
    const first = all.split('\n')[0].trim();
    const title = first.length > 150 ? first.slice(0, 149) + '…' : first;
    return this.call<PersonalNote>('/api/collections/personal_notes/records', {
      method: 'POST', headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ owner: this.me?.id ?? '', kind: 'dump', title, body: all === first ? '' : all }),
    });
  }
  /** A quick dump becomes a My space note: it lands on the canvas. */
  brainToNote(id: string) {
    return this.call<PersonalNote>(`/api/collections/personal_notes/records/${id}`, {
      method: 'PATCH', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ kind: 'note' }),
    });
  }
  /** Send something from the Brain to a team's Dump (empty team: the default;
   *  'global': the bucket). A copy: the Brain keeps its own. */
  sendToDump(note: string, body: string, team = '') {
    return this.call<DumpItem>('/api/collections/dump_items/records', {
      method: 'POST', headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ note: note.slice(0, 2000), body, team: team === 'global' ? '' : team }),
    });
  }
  personalAssets() { return this.call<{items:PersonalAsset[]}>('/api/collections/personal_assets/records?perPage=500&sort=-created'); }
  fileToken() { return this.call<{token:string}>('/api/files/token',{method:'POST'}); }
  uploadPersonal(file:File,workspace='',note='') {
    const form=new FormData();form.set('owner',this.me?.id??'');form.set('workspace',workspace);form.set('note',note);form.set('name',file.name.slice(0,200));form.set('file',file);
    return this.call<PersonalAsset>('/api/collections/personal_assets/records',{method:'POST',body:form});
  }
  personalFile(a:PersonalAsset,token:string,download=false) {return `/api/files/${a.collectionId}/${a.id}/${encodeURIComponent(a.file)}?token=${encodeURIComponent(token)}${download?'&download=1':''}`;}

  /** My artifacts: the Brain's grills and ephemeral markdown. */
  async artifacts() {
    return this.call<{ agent: AgentStatus; artifacts: Artifact[] }>('/api/artifacts');
  }

  async artifact(id: string) {
    return this.call<Artifact>(`/api/artifacts/${id}`);
  }

  /** What waits on my answers, newest first. Whatever the server sends is
   *  narrowed to what the web reads (`forYouList`). */
  async forYou() {
    return forYouList(await this.call<unknown>('/api/for-you'));
  }

  deleteArtifact(id: string) {
    return this.call(`/api/artifacts/${id}`, { method: 'DELETE' });
  }

  async answerArtifact(
    id: string,
    answers: { question: string; verdict: 'accepted' | 'override'; text?: string }[],
  ) {
    return this.call<Artifact>(`/api/artifacts/${id}/answers`, {
      method: 'POST',
      body: JSON.stringify({ answers }),
    });
  }

  artifactDraft(id: string) {
    return this.call<GrillDraft>(`/api/artifacts/${id}/draft`);
  }
  saveArtifactDraft(id: string, draft: Pick<GrillDraft, 'drafts' | 'reopened'>) {
    return this.call<GrillDraft>(`/api/artifacts/${id}/draft`, { method: 'PUT', body: JSON.stringify(draft) });
  }

  async pinArtifact(id: string, pinned: boolean) {
    return this.call<Artifact>(`/api/artifacts/${id}/pin`, {
      method: 'POST',
      body: JSON.stringify({ pinned }),
    });
  }

  /** Markdown → HTML by the server's renderer. The browser has none, and a
   *  second one is how two screens show the same document differently. */
  async renderMarkdown(content: string, workspace = '') {
    const out = await this.call<{ html: string }>('/api/markdown', {
      method: 'POST',
      body: JSON.stringify({ content, workspace }),
    });
    return out.html;
  }

  /** An image for a Dump note.
   *
   *  It goes into no `assets/`: a note has no workspace, which is exactly what
   *  makes it a note. It is stored as a file of the record itself — like the
   *  inventory images — and the note cites it by its full URL, which in a
   *  database record does not have the problem it would have in a git
   *  document: nobody here will read it from a clone.
   *
   *  `files+` ADDS to the field instead of replacing it; without the `+` every
   *  paste would erase the previous image, and the note would cite files that
   *  no longer exist. */
  async attachToNote(note: string, file: File): Promise<{ path: string }> {
    const form = new FormData();
    form.append('files+', file);
    const rec = await this.call<{ files?: string[] }>(
      `/api/collections/dump_items/records/${note}`,
      { method: 'PATCH', body: form },
    );
    const names = rec.files ?? [];
    const name = names[names.length - 1];
    if (!name) throw new Error(t('the image was not saved'));
    return { path: this.fileUrl('dump_items', note, name) };
  }

  /** Attach an image. It lands in `assets/`, is committed like every other
   *  write, and comes back as the path a document refers to it by — the SHORT
   *  one, because that is what the layout says and what survives a move. */
  async uploadAsset(workspace: string, file: File, name = '') {
    const form = new FormData();
    form.append('file', file);
    if (name) form.append('name', name);
    return this.call<{ path: string; url: string; bytes: number; image: boolean }>(
      `/api/workspaces/${workspace}/asset`,
      { method: 'POST', body: form },
    );
  }

  readThread(thread: string) {
    return this.call<Doc>(`/api/threads/${thread}/document`);
  }

  readPath(workspace: string, path: string) {
    return this.call<Doc>(
      `/api/workspaces/${workspace}/document?path=${encodeURIComponent(path)}`,
    );
  }

  // Every write goes through here, and every write carries the hash it read.
  // That is the only thing standing between two editors and a lost paragraph.
  patchThread(thread: string, patch: Record<string, unknown>) {
    return this.call<Doc>(`/api/threads/${thread}/document`, {
      method: 'PATCH',
      body: JSON.stringify(patch),
    });
  }

  /** Remove a page. Only under `docs/` — a thread's document belongs to the
   *  thread, and the server refuses it by that door for the same reason. */
  removePath(workspace: string, path: string) {
    return this.call<unknown>(
      `/api/workspaces/${workspace}/document?path=${encodeURIComponent(path)}`,
      { method: 'DELETE' },
    );
  }

  /** Renames a file: a wiki page (in docs/) or a thread's page (in its
   *  folder). Returns the new path. Does not overwrite another. */
  renamePath(workspace: string, from: string, to: string) {
    return this.call<{ from: string; path: string }>(`/api/workspaces/${workspace}/document/move`, {
      method: 'POST',
      body: JSON.stringify({ from, to }),
    });
  }

  patchPath(workspace: string, path: string, patch: Record<string, unknown>) {
    return this.call<Doc>(`/api/workspaces/${workspace}/document`, {
      method: 'PATCH',
      body: JSON.stringify({ path, ...patch }),
    });
  }
}

/** The instance's AI (Settings → AI). The key never travels: `key_hint`. */
export type AiConfig = { configured: boolean; model: string; base_url?: string; key_hint?: string; updated?: string;
  /** the model behind /audio/transcriptions, for voice notes (global lead) */
  transcribe_model?: string; transcribes?: boolean;
  /** the model behind /images/*, for project mascots (global lead) */
  image_model?: string; images?: boolean };

export type GrillMode = 'chat' | 'plan' | 'spec';
export type GrillSession = {
  id: string; title: string; team: string; mode: GrillMode; status: 'idle' | 'thinking' | 'failed';
  error: string; boxes: number; spec: boolean; created: string; updated: string;
  /** kept at the top of the person's list */
  pinned?: boolean;
};
/** An image or audio of a session (the audio, with the browser's transcription). */
export type GrillFile = { id: string; kind: 'image' | 'audio'; name: string; file: string; transcript?: string };
/** Something cited with @: a project, a module, a thread, a file (of a project:
 *  `id` + `path`), or a pitch brought to plan. */
export type GrillRef = {
  kind: 'project' | 'bubble' | 'thread' | 'file' | 'pitch'; id: string; path?: string; label: string;
  sub?: string; more?: boolean; done?: boolean;
};
/** A comment on what was proposed: the marked text and the note. */
export type GrillComment = { on: 'spec' | 'summary' | 'map' | `readme:${string}` | `doc:${string}`; quote: string; note: string };
export type GrillOutgoing = { text: string; files?: string[]; refs?: GrillRef[]; comments?: GrillComment[] };
export type GrillSpec = {
  title: string; html: string; markdown: string; manual: boolean; summary_html: string; applied: boolean; edits: number;
  where?: string; url?: string; thread?: string; before?: string; after?: string;
};
export type GrillToolCall = { id: string; type: string; function: { name: string; arguments: string } };
export type GrillMessage = {
  id: string; role: 'user' | 'assistant' | 'tool'; content: string; html?: string; created: string;
  data?: { tool_calls?: GrillToolCall[]; tool_call_id?: string; name?: string; failed?: boolean;
    files?: GrillFile[]; refs?: GrillRef[];
    /** The body of each ask_user question, already in HTML: it may carry diagrams. */
    q_html?: Record<string, string>; comments?: GrillComment[] };
};
export type GrillLevel = 'high' | 'mid' | 'low' | '';
export type GrillItem = {
  key: string; title: string; why?: string; next?: string; thread?: string;
  steps?: string[]; priority?: string; step?: number;
};
export type GrillBox = {
  key: string; title: string; why?: string; project: { id?: string; key?: string; name?: string };
  bubble?: string; outcome?: string; impact?: GrillLevel; urgency?: GrillLevel; items: GrillItem[];
};
/** A project the proposal creates, with its README. */
export type GrillNewProject = { key: string; name: string; why?: string; readme?: string; edited?: boolean };
/** A wiki page the proposal writes: the project's specification. */
export type GrillWikiDoc = { key: string; title: string; project: { id?: string; key?: string }; path: string; markdown: string; edited?: boolean };
export type GrillBoard = { summary?: string; projects?: GrillNewProject[]; docs?: GrillWikiDoc[]; boxes: GrillBox[]; edited?: boolean };
export type GrillLog = {
  key: string; kind: 'project' | 'readme' | 'doc' | 'bubble' | 'thread' | 'sequence' | 'priority';
  did: 'created' | 'linked' | 'set' | 'written' | 'skipped' | 'failed'; name?: string; id?: string; url?: string; note?: string;
};
export type GrillBubbled = {
  projects?: Record<string, string>; bubbles?: Record<string, string>; threads?: Record<string, string>; log?: GrillLog[];
  /** the new projects already created, by key; and their READMEs already written */
  new_projects?: Record<string, string>; readmes?: Record<string, boolean>;
  /** the wiki pages already written, by key */
  docs?: Record<string, { workspace: string; path: string }>;
};
export type GrillDetail = {
  session: GrillSession; messages: GrillMessage[]; board: GrillBoard; bubbled: GrillBubbled; spec: GrillSpec | null;
  summary_html: string; readme_html?: Record<string, string>; project_links?: Record<string, string>;
  doc_html?: Record<string, string>; doc_links?: Record<string, string>;
  names: Record<string, string>; links: Record<string, string>; lead: boolean; running: boolean;
};

export const api = new Api();
