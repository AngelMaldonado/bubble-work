<script lang="ts">
  import Loading from './components/Loading.svelte';
  import { browserZone } from './lib/checkout';
  import Icon from './components/Icon.svelte';
  import { effectiveFeatures } from './lib/features';
  import { api, type Board as BoardData, type Features, type Person, type Prefs, type ThreadHeat, type ThreadTemplate, type Version, type Workspace } from './lib/api';
  import { i18n, t } from './lib/i18n';
  import { isEditable } from './lib/keys';
  import { ruleOf, type Who, promptsUrl, allUrl, artifactUrl, chatUrl, boardUrl, inventoryUrl, parse, plannerUrl, dumpUrl, inboxUrl, reportUrl, roadmapUrl, flowUrl, sequenceUrl, settingsUrl, spaceUrl, threadUrl, wikiUrl } from './lib/routes';
  import SignIn from './components/SignIn.svelte';
  import Confirm, { type Doom } from './components/Confirm.svelte';
  import Board from './components/Board.svelte';
  import Thread from './components/Thread.svelte';
  import Wiki from './components/Wiki.svelte';
  import Planner from './components/Planner.svelte';
  import ReadPlanner from './components/ReadPlanner.svelte';
  import Roadmap from './components/Roadmap.svelte';
  import Flow from './components/Flow.svelte';
  import { rememberAttentionReturn, takeAttentionReturn } from './lib/attentionReturn';
  import { workspaceBuoyancy } from './lib/workspaceBuoyancy';
  import Inventory from './components/Inventory.svelte';
  import PromptsView from './components/PromptsView.svelte';
  import Repos from './components/Repos.svelte';
  import ArtifactOrb from './components/ArtifactOrb.svelte';
  import FuryOrb from './components/FuryOrb.svelte';
  import { lastOpenBubble } from './lib/filters.svelte';
  import ArtifactView from './components/ArtifactView.svelte';
  import BwLogin from './components/BwLogin.svelte';
  import ReportView from './components/ReportView.svelte';
  import PublicBoardView from './components/PublicBoardView.svelte';
  import PersonalSpace from './components/PersonalSpace.svelte';
  import { projectColors } from './lib/projectColors.svelte';
  import { weekStart } from './lib/weekStart.svelte';
  import Omnibar, { type Command, type Hit } from './components/Omnibar.svelte';
  import { bandFace } from './lib/bands';
  import { theme } from './lib/theme.svelte';
  import NewWorkspace from './components/NewWorkspace.svelte';
  import Onboarding from './components/Onboarding.svelte';
  import { onboarding } from './lib/onboarding.svelte';
  import ReleaseWelcome from './components/ReleaseWelcome.svelte';
  import { releaseWelcome } from './lib/releaseWelcome.svelte';
  import { teams, ALL_TEAMS } from './lib/teams.svelte';
  import { boardView, LAYOUTS, type Layout } from './lib/boardView.svelte';
  import CycleBadge from './components/CycleBadge.svelte';
  import CycleFrame from './components/CycleFrame.svelte';
  import BrainPanel from './components/BrainPanel.svelte';
  import type { BrainEntry, BrainTab } from './lib/brain';
  import { createBrain } from './lib/brain.svelte';
  import { createForYou } from './lib/forYou.svelte';
  import Inbox from './components/Inbox.svelte';
  import GrillMe from './components/GrillMe.svelte';
  import WrapUpNote from './components/WrapUpNote.svelte';
  import ProjectMascot from './components/ProjectMascot.svelte';
  import { drawingProjects, mascotFor, thumb, type MascotSet } from './lib/mascot';
  import { chatSeed } from './lib/chatSeed.svelte';
  import { resource } from './lib/resource.svelte';
  import Mascot from './components/Mascot.svelte';
  import { pitchJump } from './lib/pitchJump.svelte';
  import { focusBoard } from './lib/focus';
  import { sidebar, type OptionalPlace, type SidebarEntry } from './lib/sidebar.svelte';
  import { backdrops, applyBackdrop } from './lib/backdrop.svelte';
  import People from './components/People.svelte';
  import Presence from './components/Presence.svelte';
  import { presence } from './lib/presence.svelte';
  import { Dialog, Menu, Portal, Tooltip } from '@skeletonlabs/skeleton-svelte';
  import Shell from './components/Shell.svelte';
  import Settings from './components/Settings.svelte';
  import SequenceView from './components/SequenceView.svelte';
  import WorkspaceSwitcher from './components/WorkspaceSwitcher.svelte';
  import ThemeToggle from './components/ThemeToggle.svelte';
  import { narrow, hudSlot, touch, hudRow } from './lib/viewport.svelte';
  import PlusIcon from '@lucide/svelte/icons/plus';
  import { limited } from './lib/limits.svelte';

  // The address IS the screen. `lib/routes.ts` says what each one looks like;
  // here it is only read, and every navigation goes through `go`.
  const address = () => location.pathname + location.search;
  let path = $state(address());
  addEventListener('popstate', () => (path = address()));
  function go(to: string, replace = false) {
    if (to === address()) return;
    history[replace ? 'replaceState' : 'pushState']({}, '', to);
    path = to;
  }
  const route = $derived(parse(path.split('?')[0]));

  let ready = $state(false);
  let signedIn = $state(false);
  // WHO is signed in, as state. `api.me` is a plain property on the client, so
  // a `$derived` that reads it has no reactive dependency at all: it is computed
  // once — while the session is still being refreshed and `api.me` is null — and
  // never again. That is how "you are lead" stayed false after the answer
  // arrived, and why a screen gated on it looked like a button that did nothing.
  let me = $state<Person | null>(null);
  // Seeing the inventory is ASSIGNED, so the sidebar row only exists for whoever
  // has it: a place you cannot enter, listed, is a locked door with your name
  // on it.
  let seesInv = $state(false);
  // Which parts of the product the department has turned on. Off, the sequence
  // appears nowhere: not in the column, the planner or the drawer.
  // The department's, as the server stores them (Settings → Features edits
  // them). What is seen is `features`: refined by the team in view, or by those
  // of "All teams" (lib/features.ts).
  let globalFeatures = $state<Features>({ id: '' });
  const features = $derived(
    effectiveFeatures(globalFeatures, teams.viewing ? teams.sharedTeams : teams.team ? [teams.team] : []),
  );
  let workspaces = $state<Workspace[]>([]);

  // The person's chats with the AI (Grill Me), for the sidebar: the team in
  // view's, or all of them in "All teams". Only where Grill Me is on.
  const chatScope = $derived(teams.viewing ? '' : (teams.current ?? ''));
  const chatList = resource(
    () => (features.grillme && signedIn ? api.grillSessions(chatScope).then((r) => r.sessions) : Promise.resolve([])),
    { key: () => [features.grillme, signedIn, chatScope], watch: ['grillme_sessions'], debounce: 400, keep: true, initial: [] },
  );
  function dropChat(id: string) {
    const c = chatList.data?.find((x) => x.id === id);
    doom = {
      title: t('Delete "{name}"?', { name: c?.title ?? t('this chat') }),
      body: t('The conversation, its attachments and its proposal go. What it already created in Bubble stays.'),
      go: () => reallyDropChat(id),
    };
  }
  $effect(() => {
    chatSeed.on = !!features.grillme;
  });
  async function pinChat(id: string, pinned: boolean) {
    try {
      await api.grillPin(id, pinned);
      await chatList.reload();
    } catch (e) {
      error = (e as Error).message;
    }
  }
  async function reallyDropChat(id: string) {
    try {
      await api.grillDelete(id);
      chatList.set((chatList.data ?? []).filter((c) => c.id !== id));
      if (route.kind === 'chat' && route.id === id) go(chatUrl(), true);
    } catch (e) {
      error = (e as Error).message;
    }
  }

  // Which workspace is on screen is a question the address answers. Landing on
  // `/` with no slug picks the first one and REPLACES the entry, so the back
  // button does not walk through a redirect nobody typed.
  //
  // All is the exception, on purpose: there is NO workspace on screen there,
  // and filling it with the first one would make the verbs —create, rename, the
  // wiki— write into a project nobody chose.
  const isAll = $derived(route.kind === 'all');
  // What this route shows, and to whom: one table (lib/routes.ts, ROUTES).
  const rule = $derived(ruleOf(route));
  /** the screens the shell draws, and so have a corner */
  const onShell = $derived(!!rule.shell);
  const current = $derived(
    isAll
      ? null
      : (('slug' in route ? workspaces.find((w) => w.slug === route.slug) : null) ??
        workspaces[0] ??
        null),
  );
  const who = $derived<Who>({ signedIn, me: !!me, leadsHere: teams.leadsHere, hasProject: !!current });
  const screen = $derived(rule.screen(who));
  const readPlanning = $derived(rule.readPlanning?.(who) ?? false);
  // Only a BOARD with no slug gets filled in. Asking "does this route carry a
  // slug?" caught `/planeador` too, and sent them straight back to
  // the board — the planner button looked like it did nothing, because the
  // address it set was rewritten before the screen could draw.
  $effect(() => {
    if (ready && signedIn && current && route.kind === 'board' && !route.slug) {
      go(boardUrl(current.slug), true);
    }
  });
  // A lead here is the global lead or whoever leads at least one team. The
  // planner and the flow metrics are for them; a member sees neither.

  // The opt-in places of the left column that exist for this person. Views
  // have no switch: only their role (planner, flow) and a lead's invitation
  // (inventory) decide. Which of these show is the person's choice (`sidebar`,
  // Settings → Me).
  const optionalPlaces = $derived<SidebarEntry[]>([
    // The Dump is everyone's: a lead triages it, a member reads it. It works in
    // "All teams" too: it shows every shared team's, and what is captured there
    // goes to the team picked for new items.
    { id: 'dump', name: t('Dump'), face: '🗃' },
    // The planner is the leads' of the team in view; Cycles, everyone's (it
    // measures the team, never a person).
    ...(teams.leadsHere ? [{ id: 'planner' as const, name: t('Planner'), face: '🗓' }] : []),
    { id: 'space', name: t('My space'), face: '📌' },
    { id: 'sequence', name: t('Sequence'), face: '🧭' },
    { id: 'roadmap', name: 'Roadmap', face: '🗺' },
    { id: 'flow' as const, name: t('Cycles'), face: 'cycles' },
    ...(seesInv ? [{ id: 'inventory' as const, name: t('Inventory'), face: '🗄' }] : []),
  ]);
  $effect(() => {
    sidebar.available = optionalPlaces;
  });
  // The backdrop follows the team in view ("All teams" has its own).
  $effect(() => {
    applyBackdrop(backdrops.of(teams.viewing ? ALL_TEAMS : teams.current));
  });
  const placeUrl: Record<OptionalPlace, string> = {
    dump: dumpUrl,
    planner: plannerUrl,
    space: spaceUrl,
    sequence: sequenceUrl,
    roadmap: roadmapUrl,
    flow: flowUrl,
    inventory: inventoryUrl,
  };
  // The box that scrolls. The minimap needs it: the shell holds still and the
  // pane moves, so a spy listening to the window sees a page that never scrolls.
  let paneEl = $state<HTMLElement | null>(null);
  /** the last thing that blew up while drawing, if anything did */
  let crash = $state<unknown>(null);
  $effect(() => {
    if (crash) console.error('bubble: the screen crashed', crash);
  });


  async function boot() {
    me = await api.refresh();
    signedIn = !!me;
    if (signedIn) {
      [workspaces] = await Promise.all([api.workspaces(), teams.load().catch(() => {})]);
      // Says "here" and starts reading everybody else's. Only once signed in:
      // presence is about people, and there is nobody yet.
      presence.start();
      api.seesInventory().then((yes) => (seesInv = yes));
      Promise.all([api.features(), api.prefs().catch(() => ({}) as Prefs)]).then(([f, p]) => {
        globalFeatures = f;
        i18n.set(f.language, p.language);
        focus = !!p.focus;
        sidebar.take(me?.id ?? '', p.sidebar);
        backdrops.take(p.team_themes);
      });
      api.version().then((v) => (serverVersion = devLatest(v)));
      loadHeat();
      projectColors.load().catch(() => {});
      weekStart.load().catch(() => {});
      // The checkout is read in the person's time zone: the browser says it
      // the first time (they change it in Settings → Me).
      api.checkout().then((c) => {
        const tz = browserZone();
        if (!c.tz_set && tz) api.setCheckout({ tz }).catch(() => {});
      }, () => {});
      onboarding.check();
      releaseWelcome.check();
    }
    ready = true;
  }
  boot();

  // ---- the board, fetched HERE ---------------------------------------------
  //
  // One copy, above every screen that needs it: the board draws it, the omnibar
  // searches it, and a link straight to `/w/alpha/t/14` has to resolve `#14`
  // into a thread before the board component is even on the page. Refetched
  // rather than recomputed — heat is a pure function of evidence and TIME, and
  // the server holds both.
  let board = $state<BoardData | null>(null);
  let loadingBoard = $state(false);
  let boardGeneration = 0;
  async function loadBoard() {
    const turn = ++boardGeneration;
    const owner = api.me?.id;
    const ws = current;
    const browsing = readPlanning;
    const aggregate = isAll;
    // "All teams" is trimmed by the server: the personal team does not travel.
    const shared = teams.viewing;
    if (!ws && !aggregate && !browsing) return;
    loadingBoard = true;
    try {
      // The SERVER composes the all-board. Asking for each workspace's board
      // from here would be N answers computed at N instants, and heat is a
      // function of time: two bubbles measured against two "nows" cannot be
      // compared, which is the only thing this screen does.
      const got = browsing ? (await api.readPlanner()).board : aggregate ? await api.allBoard(shared ? 'shared' : '') : await api.board(ws!.id);
      if (turn !== boardGeneration || owner !== api.me?.id || browsing !== readPlanning || aggregate !== isAll || shared !== teams.viewing || ws?.id !== current?.id) return;
      board = got;
      loadHeat();
      error = '';
    } catch (e) {
      if (turn === boardGeneration) error = (e as Error).message;
    } finally {
      if (turn === boardGeneration) loadingBoard = false;
    }
  }
  $effect(() => {
    me?.id;
    current?.id;
    isAll;
    readPlanning;
    teams.viewing;
    board = null;
    loadBoard();
  });

  // What burns in each project, for the left column.
  //
  // It comes from the ALL board, which the server composes at a single
  // instant: asking for each workspace's would be N answers computed at N
  // "nows", and heat is a function of time. Two projects measured against two
  // clocks cannot be ordered against each other, which is exactly what this
  // does.
  //
  // Fetched apart from the screen's board because the column is always there,
  // whatever is being looked at.
  let burning = $state<Record<string, number>>({});
  let projectBuoyancy = $state<ReturnType<typeof workspaceBuoyancy>>({});
  /** The project in view's mascot, in its band's variant; empty without one. */
  const projectFace = $derived(current ? thumb(mascotFor(current.mascot, projectBuoyancy[current.id]?.life ?? 'dormant'), '64x64') : '');
  async function loadHeat() {
    try {
      const all = readPlanning ? (await api.readPlanner()).board : await api.allBoard();
      const by: Record<string, number> = {};
      for (const b of all.bubbles) {
        if (b.heat.lifecycle === 'hot') by[b.workspace] = (by[b.workspace] ?? 0) + 1;
      }
      burning = by;
      projectBuoyancy = workspaceBuoyancy(all);
    } catch {
      // Without this the column still works: it sorts by name and tints
      // nothing. A list that disappears because a computation failed is worse
      // than a list without decoration.
    }
  }

  /** The projects, sorted by what burns.
   *
   *  The same idea as the board: what produces floats. A project with three
   *  hot bubbles sits above one with one, and those with none sort by name —
   *  alphabetical is the order that does not move by itself, and a column that
   *  reorders for no reason is one where you click the wrong row. */
  const sortedAll = $derived(
    [...workspaces].sort((a, b) => {
      const d = (burning[b.id] ?? 0) - (burning[a.id] ?? 0);
      return d !== 0 ? d : a.name.localeCompare(b.name);
    }),
  );
  /** The projects of the team being worked in, plus those of another team you
   *  were invited to (those always go, apart). */
  const sorted = $derived(sortedAll.filter((w) => teams.inScope(w)));
  /** The ALL board, of the chosen team: another context's work is not mixed in. */
  // Focus: Everything and the boards narrowed to what I am doing now (my
  // committed, in progress and in review threads). Saved in the person's
  // prefs, so it follows them to another device.
  let focus = $state(false);
  function toggleFocus() {
    focus = !focus;
    api.setPrefs({ focus }).catch(() => {});
  }

  const scopedBoard = $derived.by(() => {
    if (!board || !isAll || teams.list.length < 2) return board;
    const ids = new Set(sorted.map((w) => w.id));
    return {
      ...board,
      workspaces: board.workspaces?.filter((w) => ids.has(w.id)),
      bubbles: board.bubbles.filter((b) => ids.has(b.workspace)),
      threads: board.threads.filter((t) => ids.has(t.workspace)),
    } as typeof board;
  });
  const shownBoard = $derived(focus && me && scopedBoard ? focusBoard(scopedBoard, me.id) : scopedBoard);

  // The thread being read, resolved from the seq in the address. Null while the
  // board is still on its way — which is what makes a pasted link work.
  const open = $derived(
    route.kind === 'thread' ? (board?.threads.find((t) => t.seq === route.seq) ?? null) : null,
  );

  /** Back to the board, and ask the server what it says now: writing in a
   *  thread warms its bubble, so the board that was true when it opened is not
   *  any more. */
  // Where "← board" leads when it is not the board: the planner, if the thread
  // was opened from there. Kept in the session and consumed on use, like the
  // card the planner returns to (`plannerReturn`).
  const backTo = {
    set(url: string) {
      try {
        sessionStorage.setItem('bw.back-to', url);
      } catch {
        // without session storage, back goes to the board
      }
    },
    take(): string {
      try {
        const url = sessionStorage.getItem('bw.back-to') ?? '';
        sessionStorage.removeItem('bw.back-to');
        return url;
      } catch {
        return '';
      }
    },
  };

  function attentionGo(to: string, fromBrain?: BrainTab) {
    rememberAttentionReturn(api.me?.id ?? 'local', path, to, fromBrain);
    go(to);
  }

  // Your fury items: a thread opens the thread; a bubble, its board with its
  // drawer open (as from the sequence).
  function openFury(it: { kind: string; id: string; workspace: string; seq?: number }) {
    if (it.kind === 'thread' && it.seq) attentionGo(threadUrl(it.workspace, it.seq));
    else {
      lastOpenBubble.set(it.id);
      attentionGo(boardUrl(it.workspace));
    }
  }

  // The planner's tab to open on: the betting table when a pitch was just
  // shaped from the Dump (it opens there with its draft).
  let plannerStart = $state<'betting' | undefined>(undefined);

  // A bubble by its id, on its board with its drawer open (a bet, from the betting table).
  async function openBubble(id: string) {
    try {
      const rec = await api.bubbleRecord(id);
      const ws = workspaces.find((w) => w.id === rec.workspace);
      if (!ws) return;
      lastOpenBubble.set(id);
      go(boardUrl(ws.slug));
    } catch (e) {
      error = (e as Error).message;
    }
  }

  function back() {
    const origin = takeAttentionReturn(api.me?.id ?? 'local', path);
    const to = origin?.from || (route.kind === 'thread' ? backTo.take() : '');
    const tab = origin?.brainTab ?? (route.kind === 'report' ? 'reports' : route.kind === 'artifact' ? 'recent' : null);
    if (tab) brainTab = tab;
    if (to) {
      go(to);
      return;
    }
    // Always somewhere. It used to navigate only when there WAS a workspace, so
    // on an account that belongs to none — a fresh install, or the moment after
    // wiping one — every "← board" was a button that did nothing, and the
    // planner became a screen with no way out of it.
    go(isAll ? allUrl : current ? boardUrl(current.slug) : '/');
    loadBoard();
  }

  // ---- the workspaces in the column ----------------------------------------
  //
  // Founding one takes a name AND a slug: the slug is its address on disk — the
  // git repository's directory — so it is derived once here and never follows a
  // rename. A name changes on a Tuesday; a repository must not move with it.
  // Creating one is a wizard (ProjectMascot with `create`): its name, then its
  // mascot. `creating` holds the team it is born in until then.
  let creating = $state<{ team: string } | null>(null);
  function createWorkspace(team?: string) {
    // In "All teams" the creator names the team ("New project in …"); the
    // current one from the preferences is hidden and is not guessed.
    if (!team && teams.viewing) {
      error = t('Choose which team the project is born in.');
      return;
    }
    creating = { team: team || teams.current };
  }
  async function foundWorkspace(name: string, team: string): Promise<Workspace> {
    const slug = 'ws-' + Math.random().toString(36).slice(2, 8);
    const made = await api.createWorkspace(name, slug, team);
    workspaces = [...workspaces, made];
    // Go to it. Which workspace is on screen is the address's answer now, so
    // a new one is somewhere you navigate rather than a variable you set.
    go(boardUrl(made.slug));
    return made;
  }

  /** Move a project to another team: the server requires a global lead who
   *  leads both. */
  async function renameWorkspace(id: string, name: string) {
    try {
      const out = await api.renameWorkspace(id, name);
      // The slug does not change with the name, so the address stays valid.
      workspaces = workspaces.map((w) => (w.id === id ? out : w));
    } catch (e) {
      error = (e as Error).message;
    }
  }

  // A project's mascot, from "Avatar…" in its menu (the wizard that creates a
  // project has it as its second step).
  let mascotOf = $state<{ ws: Workspace } | null>(null);
  function openMascot(id: string) {
    const ws = workspaces.find((w) => w.id === id);
    if (ws) mascotOf = { ws };
  }
  function mascotChosen(set: MascotSet | undefined, id: string) {
    workspaces = workspaces.map((w) => (w.id === id ? { ...w, avatar: set?.id ?? '', mascot: set } : w));
  }

  // Which projects are drawing their mascot, for the spinner in the sidebar:
  // the iterations with a job, re-read on the realtime stream and, while one
  // runs, every 15 s (a job also ends by going stale, with no event).
  const mascotJobs = resource(
    () => (signedIn ? api.avatarJobs() : Promise.resolve([])),
    { key: () => signedIn, watch: ['project_avatars'], debounce: 500, keep: true, initial: [], onload: () => (jobsNow = Date.now()) },
  );
  let jobsNow = $state(Date.now());
  const drawingIds = $derived(drawingProjects(mascotJobs.data ?? [], jobsNow));
  $effect(() => {
    if (!drawingIds.size) return;
    const id = setInterval(() => {
      jobsNow = Date.now();
      mascotJobs.reload();
    }, 15_000);
    return () => clearInterval(id);
  });

  // Deleting a workspace takes its rows with it — threads, bubbles, evidence —
  // because the relations cascade. The markdown survives on disk, in its repo,
  // which is the whole point of keeping it there; the board that indexed it does
  // not. That is not a click to honour without asking.
  let doomed = $state<Workspace | null>(null);

  async function deleteWorkspace(id: string) {
    doomed = workspaces.find((w) => w.id === id) ?? null;
  }

  async function reallyDelete() {
    const id = doomed?.id;
    doomed = null;
    if (!id) return;
    try {
      await api.deleteWorkspace(id);
      const gone = current?.id === id;
      workspaces = workspaces.filter((w) => w.id !== id);
      if (gone && workspaces[0]) go(boardUrl(workspaces[0].slug), true);
    } catch (e) {
      error = (e as Error).message;
    }
  }

  // What the server refused, said out loud. A rename that silently does nothing
  // is worse than one that fails.
  let error = $state('');
  /** the question at hand. One way of asking in the whole product. */
  let doom = $state<Doom>(null);

  // ---- making one -----------------------------------------------------------
  //
  // Right-click on the empty part of the board. Both need a NAME and nothing
  // else: a bubble needs an outcome too, but that is a sentence somebody writes
  // once they have opened it, not a second box at the door.
  let naming = $state<'bubble' | 'thread' | null>(null);
  let crew = $state(false);
  // Connecting an agent no longer copies the SESSION: it leads to Settings →
  // Tokens, where the agent gets its own token and the prompt comes with it.
  // The session expired with the browser and could not be revoked on its own.
  const connectAgent = () => go(settingsUrl('tokens'));
  let fresh = $state('');
  /** Which bubble a new thread goes into. A thread is work; a bubble is what
   *  the work is FOR, and one without the other is the row that later nobody
   *  can explain. Where a bubble can be missing entirely — nothing has been
   *  started here yet — the answer is to make that first, not to file work
   *  under nothing. */
  let intoBubble = $state('');
  const openBubbles = $derived((board?.bubbles ?? []).filter((b) => !b.closed));
  $effect(() => {
    if (naming === 'thread') intoBubble = openBubbles[0]?.id ?? '';
  });
  // The team's templates, offered when a thread is made; '' is the default.
  let templates = $state<ThreadTemplate[]>([]);
  let template = $state('');
  $effect(() => {
    if (naming !== 'thread' || !current?.team) return;
    template = '';
    api.teamTemplates(current.team).then((ts) => (templates = ts), () => (templates = []));
  });

  async function make() {
    const what = naming;
    const name = fresh.trim();
    if (!what || !name || !current) return;
    if (what === 'thread' && !intoBubble) return;
    naming = null;
    fresh = '';
    try {
      if (what === 'bubble') {
        await api.createBubble({ workspace: current.id, name });
        await loadBoard();
      } else {
        // Straight into it: what you just made is what you were about to write.
        const th = await api.createThread({ workspace: current.id, name, bubble: intoBubble, ...(template ? { template } : {}) });
        await loadBoard();
        go(threadUrl(current.slug, th.seq));
      }
    } catch (e) {
      error = (e as Error).message;
    }
  }

  // The planner. A view like the others, and only for a lead: planning is the
  // strategic layer's job, and a screen full of verbs somebody cannot use reads
  // as a broken screen rather than as one that is not theirs.
  // Which version this runs, for the column's header.
  //
  // A number is only shown when it IS a number. `git describe` in development
  // gives `v1.0.0-12-gabc1234-dirty`, which is not true as a version —the
  // binary is not that version, it is twelve commits after it— so there it
  // says `dev`, the exact answer to "what am I looking at?".
  let serverVersion = $state<Version>({ version: '', latest: '', stale: false, boot: false });

  /** In development, a fake newer version. A local server never has one newer
   *  than itself, so without this the coloured badge and its tooltip would only
   *  be seen in production, the day one ships. `?latest=off` shows the normal
   *  badge. Only in `vite dev`: the build strips it. */
  function devLatest(v: Version): Version {
    if (!import.meta.env.DEV || v.stale) return v;
    if (new URLSearchParams(location.search).get('latest') === 'off') return v;
    return { ...v, latest: 'v9.9.9', stale: true };
  }
  const versionLabel = $derived(
    /^v\d+\.\d+\.\d+$/.test(serverVersion.version)
      ? serverVersion.version
      : serverVersion.version
        ? 'dev'
        : '',
  );


  const isLead = $derived(me?.role === 'lead');
  // A leads-only route (the planner) sends anyone else where the table says
  // (the Dump). Only once their teams are known, or a lead would bounce too.
  let lastTeamLink = '';
  $effect(() => {
    if (!me || teams.owner !== me.id || !teams.list.length) return;
    const linkKey = `${me.id}:${path}`;
    if (lastTeamLink !== linkKey) {
      lastTeamLink = linkKey;
      const query = new URLSearchParams(path.split('?')[1]);
      const team = query.get('team');
      if (team && teams.mine(team) && (route.kind === 'flow' || route.kind === 'planner')) {
        teams.all = false;
        teams.current = team;
        const pitch = query.get('pitch');
        if (route.kind === 'planner' && pitch && teams.leads(team)) {
          pitchJump.id = pitch;
          plannerStart = 'betting';
        }
      }
    }
    if (rule.leadsOnly && !teams.leadsHere) go(rule.leadsOnly, true);
  });
  // The board's layouts as the HUD button names and draws them.
  const LAYOUT_NAME: Record<Layout, string> = { flotation: t('Buoyancy'), blobs: 'Blobs', '3d': '3D' };
  const LAYOUT_ICON: Record<Layout, 'buoyancy' | 'blobs' | 'graph3d'> = { flotation: 'buoyancy', blobs: 'blobs', '3d': 'graph3d' };
  // The HUD's view buttons read the person's view before the board mounts.
  $effect(() => { if (me) boardView.load(me.id); });

  // Updating, from the label.
  //
  // Offered only if there is something newer AND this instance runs under the
  // watchful boot: without it nobody can undo a version that does not come up,
  // and a button that cannot go back is a button that one day leaves the
  // instance down with nobody watching.
  const canUpdate = $derived(serverVersion.stale && serverVersion.boot && isLead);
  // Why it is not offered, when there is a newer one and it cannot be. The
  // tooltip says so instead of staying quiet: a new-version notice with no way
  // out looks broken.
  const updateNote = $derived(
    !isLead
      ? t("the department's lead updates it")
      : !serverVersion.boot
        ? t('this instance does not run under the watchful boot')
        : '',
  );
  let updating = $state('');

  function askUpdate() {
    const to = serverVersion.latest;
    doom = {
      title: t('Update to {to}?', { to }),
      body: t(
        'It is downloaded, checked, the database is copied and the server restarts. If the new version does not answer, it goes back to the current one by itself — although going back restores the binary and not the schema: a migration is not undone.',
      ),
      verb: t('Update'),
      go: () => runUpdate(to),
    };
  }

  async function runUpdate(to: string) {
    updating = t('updating to {to}…', { to });
    try {
      await api.selfUpdate(to);
    } catch (e) {
      updating = '';
      error = (e as Error).message;
      return;
    }
    // Wait for the number to change, the only honest signal: the server leaves
    // without saying goodbye, so for a few seconds nobody answers and that is
    // NOT a failure.
    const was = serverVersion.version;
    const until = Date.now() + 3 * 60 * 1000;
    while (Date.now() < until) {
      await new Promise((r) => setTimeout(r, 3000));
      const v = await api.version();
      if (v.version && v.version !== was) {
        serverVersion = v;
        updating = '';
        // The embedded app changed with the binary: what is drawn belongs to
        // the previous version.
        location.reload();
        return;
      }
    }
    updating = '';
    error = t('I asked for {to}, and in three minutes the instance did not change version. Check the boot log.', { to });
  }


  /** The role HERE, which is not the global one: linking a repository is the
   *  workspace lead's job. Re-read when the workspace changes. */
  let hereLead = $state(false);
  $effect(() => {
    const ws = current;
    if (!ws) {
      hereLead = false;
      return;
    }
    api.myRole(ws.id).then((role) => (hereLead = role === 'lead'));
  });
  const openPlanner = () => go(plannerUrl);

  /** Sign out: stop the heartbeat BEFORE dropping the token, or the next beat
   *  arrives without a credential and is answered with a 401 to nobody. */
  function signOut() {
    presence.stop();
    api.signOut();
    signedIn = false;
    me = null;
  }

  const openWiki = (page = '', replace = false) => current && go(wikiUrl(current.slug, page), replace);
  /** A thread's address is made from the slug of ITS workspace, which on the
   *  all-board is not the screen's — there is none there. That is why each row
   *  comes saying where it is from. */
  function openThread(t: ThreadHeat) {
    const slug = (board?.workspaces ?? []).find((w) => w.id === t.workspace)?.slug ??
      (current?.id === t.workspace ? current.slug : undefined);
    // Opened from the board: its way back is the board, even if another was
    // noted for a thread opened earlier from the planner.
    backTo.take();
    if (slug) go(threadUrl(slug, t.seq));
  }

  // ---- the omnibar -----------------------------------------------------------
  //
  // What the browser already holds answers instantly; what only the repository
  // knows is asked for after a pause. Both land in one list because "find the
  // thread called X" and "find where it says X" are the same question asked
  // with different confidence.
  let omni = $state(false);
  let found = $state<Hit[]>([]);

  // ---- capture -----------------------------------------------------------------
  //
  // ⌘K keeps what was typed: in the team's Dump (in "All teams", the global
  // lead's goes to the global bucket) or, with /brain, in one's private Brain.
  let brainTab = $state<BrainTab | null>(null);
  const brain = createBrain(
    () => signedIn ? me?.id ?? '' : '',
    () => !!effectiveFeatures(globalFeatures, teams.list).grillme,
    () => brainTab !== null,
  );
  // What waits on my answers: the Brain glows and askers' faces float by it.
  const forYou = createForYou(() => signedIn ? me?.id ?? '' : '');
  let kept = $state('');
  let keptTimer: ReturnType<typeof setTimeout> | undefined;
  async function capture(text: string, where: 'dump' | 'brain') {
    try {
      if (where === 'brain') {
        await api.brainCapture(text);
        void brain.reloadNotes();
      } else await api.sendToDump(text, '', teams.global && teams.viewing ? 'global' : teams.current);
      kept = where === 'brain' ? t('Kept in your Brain') : t('Dumped');
      clearTimeout(keptTimer);
      keptTimer = setTimeout(() => (kept = ''), 2500);
    } catch (e) {
      error = (e as Error).message;
    }
  }
  let searching = $state(false);

  const items = $derived<Hit[]>([
    ...(board?.threads ?? []).map((th) => ({
      id: 't:' + th.id,
      kind: t('thread'),
      icon: bandFace(th.heat.lifecycle),
      title: th.name,
      hint: '#' + th.seq,
      group: t('Threads'),
    })),
    ...(board?.bubbles ?? []).map((b) => ({
      id: 'b:' + b.id,
      kind: t('bubble'),
      icon: bandFace(b.heat.lifecycle),
      title: b.name,
      hint: b.outcome,
      group: t('Bubbles'),
    })),
  ]);

  const commands = $derived<Command[]>([
    // Making something comes first: it is the reason somebody opens this with
    // nothing in mind, and the right-click that also makes one is on a board
    // they may not be looking at.
    //
    // The first four need to know WHERE they land, so in All they are not
    // listed. A command that is offered and does nothing teaches that the
    // palette cannot be trusted, and then it stops being used for everything.
    ...(current && !readPlanning
      ? [
          { id: 'new-bubble', icon: '🫧', title: t('New bubble'), hint: t('a grouping of work'), run: () => (naming = 'bubble') },
          { id: 'new-thread', icon: '🧵', title: t('New thread'), hint: t('a unit of work'), run: () => (naming = 'thread') },
          { id: 'wiki', icon: '📖', title: t('Open the wiki'), hint: 'docs/', run: () => openWiki() },
          { id: 'people', icon: '👥', title: t("This project's people"), hint: t('invite · roles'), run: () => (crew = true) },
    ...(seesInv
      ? [{ id: 'inventory', icon: '🗄', title: t('Open the inventory'), hint: t('VPS · domains · services'), run: () => go(inventoryUrl) }]
      : []),
        ]
      : []),
    { id: 'all', icon: '∗', title: t('Everything'), hint: t('one board · Shift+Tab'), run: () => go(allUrl) },
    ...(teams.leadsHere
      ? [{ id: 'planner', icon: '🗓', title: t('Open the planner'), hint: t('Dump · calendar · sequence'), run: openPlanner }]
      : []),
    { id: 'board', icon: '🫧', title: t('Back to the board'), run: back },
    { id: 'brain', icon: '🧠', title: t('Your Brain'), hint: t('/brain text keeps it there'), run: () => (brainTab = 'recent') },
    { id: 'dump', icon: '🗃', title: t('Open the Dump'), hint: t('what came in, not work yet'), run: () => go(dumpUrl) },
    ...(features.grillme ? [{ id: 'chat', icon: '💬', title: t('New chat'), hint: t('with the AI, about your work'), run: () => go(chatUrl()) }] : []),
    // The same three states the floating control cycles, named so they can be
    // reached directly: from the keyboard, picking is faster than cycling.
    { id: 'light', icon: '☀️', title: t('Light theme'), run: () => theme.set('light') },
    { id: 'dark', icon: '🌙', title: t('Dark theme'), run: () => theme.set('dark') },
    { id: 'system', icon: '🌗', title: t('Automatic theme'), hint: t('like the system'), run: () => theme.set('system') },
    { id: 'connect', icon: '🤖', title: t('Connect your AI'), hint: t('MCP · generates a token'), run: connectAgent },
    { id: 'sequence', icon: '🧭', title: t('Sequence'), hint: t('what goes now and what comes next'), run: () => go(sequenceUrl) },
    { id: 'roadmap', icon: '🗺', title: 'Roadmap', hint: t('the calendar as a road: who goes where'), run: () => go(roadmapUrl) },
    { id: 'settings', icon: '⚙', title: t('Settings'), hint: isLead ? t('buoyancy · users · my user · tokens') : t('my user · tokens'), run: () => go(settingsUrl()) },
    { id: 'signout', icon: '🚪', title: t('Sign out of the session'), run: signOut },
  ]);

  // One request per pause, and the last one wins: an answer that arrives after
  // the query moved on is an answer to a question nobody is asking any more.
  let asked = 0;
  $effect(() => {
    readPlanning;
    asked++;
    found = [];
    searching = false;
  });
  async function query(q: string) {
    const mine = ++asked;
    if (readPlanning || !current || q.length < 2) {
      found = [];
      searching = false;
      return;
    }
    searching = true;
    try {
      const out = await api.search(current.id, q);
      if (mine !== asked || readPlanning) return;
      found = out.hits.map((h: { path: string; title: string; line: number; text: string }) => ({
        id: `p:${h.path}:${h.line}`,
        kind: h.path.startsWith('threads/') ? t('thread') : t('page'),
        icon: '¶',
        title: h.text,
        hint: `${h.path}:${h.line}`,
      }));
    } catch {
      if (mine === asked) found = [];
    } finally {
      if (mine === asked) searching = false;
    }
  }

  function pick(hit: Hit) {
    const [what, ...rest] = hit.id.split(':');
    const rest0 = rest.join(':');
    if (what === 't') {
      const th = board?.threads.find((x) => x.id === rest0);
      if (th) openThread(th);
    } else if (what === 'b') {
      // A bubble is not a screen: it is a place ON the board, and the board is
      // what shows whether it is floating or sunk.
      back();
      requestAnimationFrame(() =>
        document.getElementById('bw-' + rest0)?.scrollIntoView({ behavior: 'smooth', block: 'center' }),
      );
    } else if (what === 'p') {
      const file = rest0.slice(0, rest0.lastIndexOf(':'));
      // A hit inside a thread's document belongs to the thread, not to the wiki.
      // The path carries the seq the server derived it from, which is how the
      // one maps back to the other without a second round trip.
      const seq = Number(file.match(/^threads\/(\d+)-/)?.[1]);
      const th = seq ? board?.threads.find((x) => x.seq === seq) : undefined;
      if (th) openThread(th);
      else openWiki(file);
    }
  }

  // ⌘K from anywhere, including inside a thread. Not bound in the editor: there
  // ⌘K is CodeMirror's, and stealing a key from the thing that has focus is how
  // a shortcut becomes a surprise.
  //
  // Listened in CAPTURE. In the bubble phase, anything in between calling
  // `stopPropagation` —a Zag menu left listening, a dialog layer that did not
  // unmount— turned the shortcut off app-wide without a trace: it stopped
  // working and there was no error to look at. `isEditable` is what keeps
  // handing the key to whoever really needs it.
  function hotkeys(e: KeyboardEvent) {
    if ((e.metaKey || e.ctrlKey) && e.key?.toLowerCase() === 'k') {
      if (isEditable(e.target)) return;
      e.preventDefault();
      omni = true;
    }
  }

  function openBrainSpace() {
    brainTab = null;
    go(spaceUrl);
  }

  function openBrainEntry(entry: BrainEntry, tab: BrainTab) {
    brainTab = null;
    switch (entry.kind) {
      case 'artifact': attentionGo(artifactUrl(entry.id), tab); break;
      case 'report': attentionGo(reportUrl(entry.id), tab); break;
      case 'session':
        if (entry.session.team && !features.grillme) void teams.set(entry.session.team);
        attentionGo(chatUrl(entry.id));
        break;
      case 'note': openBrainSpace(); break;
    }
  }

  /** What can be said about an error, in order of usefulness. Never empty. */
  function crashText(error: unknown): string {
    const e = error as Error | undefined;
    const stack = e?.stack ?? '';
    const msg = e?.message ?? '';
    if (stack && msg && !stack.includes(msg)) return `${msg}\n\n${stack}`;
    return stack || msg || String(error) || t('no detail');
  }
</script>

<svelte:window onkeydowncapture={hotkeys} />

{#snippet cornerOrbs()}
  {#if current && route.kind !== 'sequence' && route.kind !== 'roadmap' && route.kind !== 'flow' && route.kind !== 'space' && route.kind !== 'inbox'}
    {#if features.code}<Repos workspace={current} canWrite={hereLead} />{/if}
  {/if}
  {@render brainButton()}
  {#if features.fury}<FuryOrb onopen={openFury} />{/if}
{/snippet}

{#snippet brainButton()}
  <ArtifactOrb counts={brain.feed.counts} agentLive={brain.agentLive} waiting={brain.waiting}
    calling={forYou.items.length} askers={forYou.askers}
    onopen={(tab) => (brainTab = tab)} onask={(id) => attentionGo(artifactUrl(id))} />
{/snippet}


<!-- These screens put the theme in their HUD; the global one stayed underneath
     and drew a second circle (especially visible in the planner). -->
<!-- On a phone or a tablet (hudRow) the floating row spans the bottom and carries the theme
     itself (below), so it is not left alone in the corner. -->
{#if !(signedIn && ready && (['planner', 'thread', 'wiki', 'inventory', 'chat'].includes(route.kind) || screen === 'planner'))
  && !(hudRow.on && signedIn && ready && screen === 'shell' && route.kind !== 'chat')
  && !(hudRow.on && signedIn && ready && route.kind === 'prompts')}
  <ThemeToggle />
{/if}

<!-- Shift+Tab, for workspaces. Back from v0 with the property that made it
     worth it: the ring goes by RECENCY with the current one first, so the second
     slot is always where you came from — one press to leave, one to return.

     Mounted above the screens and not inside the board, because switching
     project is something you think of while reading a thread as much as while
     looking at the board. It turns off when something else owns the keyboard:
     the omnibar, a dialog or the field asking for a name have their own idea of
     what Tab means. -->
{#if signedIn && route.kind !== 'publicBoard'}
  <WorkspaceSwitcher
    workspaces={workspaces.map((w) => ({ id: w.id, slug: w.slug, name: w.name }))}
    current={isAll ? '' : (current?.slug ?? '')}
    enabled={!omni && !naming && !crew && !doomed && !mascotOf && !creating}
    onpick={(url) => go(url)} />
{/if}

<!-- A screen that crashes says so.
     Until now an error while mounting or unmounting a view aborted the update
     SILENTLY: the state had already changed —the address, for example— and the
     DOM stayed as it was, so the button that caused the change seemed to do
     nothing. An error that freezes the interface without a word costs an
     afternoon; said on screen, it costs a minute. -->
<svelte:boundary onerror={(e: unknown) => (crash = e)}>
{#if screen === 'publicBoard' && route.kind === 'publicBoard'}
  <PublicBoardView token={route.token} />
{:else if screen === 'planner'}
  <!-- The strategic layer gets a screen, not a tab inside the operative one —
       and no workspace: the plan is the department's, not this project's.
       The inbox is the same planner showing only its inbox, where a lead
       triages. -->
  <Planner
    startView={route.kind === 'dump' ? 'inbox' : plannerStart}
    onview={(v) => go(v === 'inbox' ? dumpUrl : plannerUrl, true)}
    betting={!!features.betting}
    onopenbubble={openBubble}
    onopenartifact={(id) => attentionGo(artifactUrl(id))}
    onpitch={!features.betting ? undefined : async (id) => {
      // A draft from the note, opened at the betting table.
      try { pitchJump.id = (await api.createPitch({ idea: id })).id; plannerStart = 'betting'; go(plannerUrl); }
      catch (e) { error = (e as Error).message; }
    }}
    onpitchtheme={!features.betting ? undefined : async (theme) => {
      // A draft from a whole theme: what was said in it, with its repeats.
      try { pitchJump.id = (await api.createPitch({ theme })).id; plannerStart = 'betting'; go(plannerUrl); }
      catch (e) { error = (e as Error).message; }
    }}
    onback={back}
    onsearch={() => (omni = true)}
    onopenthread={(slug, seq) => {
      // Coming back from that thread returns to the planner, not the board.
      backTo.set(route.kind === 'dump' ? dumpUrl : plannerUrl);
      go(threadUrl(slug, seq));
    }}
    onopenboard={(slug) => {
      backTo.set(route.kind === 'dump' ? dumpUrl : plannerUrl);
      go(boardUrl(slug));
    }} />
{:else if screen === 'readPlanner'}
  <!-- Whoever does not lead the team in view gets only its Dump (projected
       by /api/planner/read): the planner is the leads'. -->
  <ReadPlanner
    inboxOnly
    onback={back}
    onsearch={() => (omni = true)}
    onopenartifact={(id) => attentionGo(artifactUrl(id))}
    onopenthread={(slug, seq) => { backTo.set(route.kind === 'dump' ? dumpUrl : plannerUrl); go(threadUrl(slug, seq)); }}
    onopenboard={(slug) => { backTo.set(route.kind === 'dump' ? dumpUrl : plannerUrl); go(boardUrl(slug)); }} />
{:else if screen === 'settings' && route.kind === 'settings' && me}
  <!-- Like the planner: its own bar and its way back. The tab goes in the
       address, and changing it REPLACES the entry: the back button returns to
       the board, it does not walk the tabs one by one. -->
  <Settings
    {me}
    tab={route.tab}
    features={globalFeatures}
    onfeatures={(f) => (globalFeatures = f)}
    onback={back}
    ontab={(t) => go(settingsUrl(t), true)}
    onme={(p) => (me = p)} />
{:else if screen === 'inventory'}
  <!-- Guarded in the ADDRESS and not only in the sidebar row: hiding a place
       is not closing it, and a link pasted in a chat is exactly how you enter a
       screen that is not yours. Whoever is not assigned to it sees an empty
       gallery because the server sends them nothing — so we also tell them. -->
  <Inventory onback={back} onsearch={() => (omni = true)} canWrite={isLead} />
{:else if screen === 'prompts' && route.kind === 'prompts'}
  <!-- Everything said to the AI: the AGENTS.md files, the binary's prompts and
       each tool's description. The lead edits; the rest read what their agent
       receives. Switching prompt REPLACES the history entry. -->
  <PromptsView
    key={route.key}
    onback={back}
    onsearch={() => (omni = true)}
    onpick={(k) => go(promptsUrl(k), true)} />
{:else if screen === 'artifact' && route.kind === 'artifact'}
  <!-- An ephemeral artifact, where it is answered. Its own screen and its own
       address: it is the link the agent gives the person. -->
  <ArtifactView id={route.id} onback={back} />
{:else if screen === 'report' && route.kind === 'report'}
  <!-- A Report, where it is answered: the link `bw collect` prints. -->
  <ReportView id={route.id} onback={back} />
{:else if screen === 'bwlogin' && route.kind === 'bwlogin'}
  <!-- Approving a `bw login`: the link the CLI prints. -->
  <BwLogin code={route.code} onback={() => go('/', true)} />
{:else if screen === 'thread' && route.kind === 'thread'}
  <!-- Full screen: the thread carries its own bar, and the board behind it is
       noise while reading. It is resolved from the address, so this is also
       what a pasted link lands on — and while the board is on its way there is
       nothing to draw but the wait. -->
  {#if open && current}
    <!-- Opening a thread is seeing it: it leaves the Inbox of unseen tasks. -->
    {#key open.id}<span hidden {@attach () => { api.markSeen(open.id).catch(() => {}); }}></span>{/key}
    <Thread
      thread={open}
      workspace={current}
      onback={back}
      onchanged={loadBoard}
      onnavigate={(url) => go(url)}
      onsearch={() => (omni = true)} />
  {:else if loadingBoard || !board}
    <Loading viewport />
  {:else}
    <p class="card glass m-6 p-4 text-sm">
      {t('There is no thread #{seq} in {name}.', { seq: route.seq, name: current?.name ?? t('this project') })}
      <button class="link" onclick={back}>{t('back to the board')}</button>
    </p>
  {/if}
{:else if screen === 'wiki' && route.kind === 'wiki' && current}
  <!-- The wiki wears the thread's shell: same bar, same way back. -->
  <Wiki
    workspace={current}
    path={route.page}
    onback={back}
    onopen={(page) => openWiki(page)}
    onsearch={() => (omni = true)} />
{:else if !ready}
  <Loading viewport />
{:else if !signedIn}
  <SignIn onDone={boot} />
{:else}
  <Shell
    items={sorted.map((w) => ({ id: w.id, name: w.name, hint: w.slug, hot: burning[w.id] ?? 0, life: projectBuoyancy[w.id]?.life ?? 'dormant', warmAt: projectBuoyancy[w.id]?.at ?? '', team: w.team, shared: teams.shared(w), mascot: thumb(mascotFor(w.mascot, projectBuoyancy[w.id]?.life ?? 'dormant'), '64x64'), drawing: drawingIds.has(w.id) }))}
    pins={[
      // The places that are not a project, in their own group above the
      // projects (`top`). Everything first: the whole board, in the team or
      // in "All teams", each person with their own scope.
      { id: 'all', name: t('Everything'), face: '∗', href: allUrl, top: true },
      // The bets one owns, as cards.
      { id: 'inbox', name: t('Inbox'), face: '🃏', href: inboxUrl, top: true },
      // The rest (the Dump first) are opt-in, per person (Settings → Me): only those they
      // turned on, and only while they exist for them.
      ...optionalPlaces
        .filter((p) => sidebar.shows(p.id))
        .map((p) => ({ ...p, href: placeUrl[p.id], top: true })),
      // The way of working agents read: the lead edits each role's.
      // Whoever operates sees only their own, to read it.
      // Everything said to the AI, in one entry.
      { id: 'prompts', name: 'Prompts', face: '📜', href: promptsUrl() },
      { id: 'connect', name: t('Connect your AI'), face: '🤖', href: settingsUrl('tokens') },
      { id: 'customize', name: t('Customize sidebar'), face: '✏', href: settingsUrl('me') },
      { id: 'settings', name: t('Settings'), face: '⚙', href: settingsUrl() },
    ]}
    pinned={rule.pin ?? ''}
    onpin={(id) =>
      go(
        id === 'all'
          ? allUrl
          : id === 'sequence'
            ? sequenceUrl
          : id === 'roadmap'
            ? roadmapUrl
          : id === 'inbox'
            ? inboxUrl
          : id === 'flow'
            ? flowUrl
          : id === 'space'
            ? spaceUrl
            : id === 'inventory'
              ? inventoryUrl
              : id === 'prompts'
              ? promptsUrl()
              : id === 'connect'
                ? settingsUrl('tokens')
              : id === 'customize'
                ? settingsUrl('me')
              : id === 'settings'
                ? settingsUrl()
              : id === 'dump'
                ? dumpUrl
                : plannerUrl,
      )}
    onsignout={signOut}
    onsearch={() => (omni = true)}
    {focus}
    onfocus={toggleFocus}
    current={rule.projectless ? '' : (current?.id ?? '')}
    label={t('Projects')}
    newLabel={t('New project')}
    version={updating || versionLabel}
    latest={serverVersion.stale && !updating ? serverVersion.latest : ''}
    {updateNote}
    onversion={canUpdate ? askUpdate : undefined}
    bind:pane={paneEl}
    onselect={(id) => {
      const w = workspaces.find((x) => x.id === id);
      if (w) go(boardUrl(w.slug));
    }}
    onrename={renameWorkspace}
    ondelete={deleteWorkspace}
    onavatar={(id) => openMascot(id)}
    oncreate={createWorkspace}
    teamList={teams.list}
    team={teams.current}
    allTeams={teams.canAll}
    viewingAll={teams.viewing}
    createIn={teams.viewing ? teams.sharedTeams : []}
    onteam={(id) => {
      if (id === ALL_TEAMS) teams.showAll(true);
      else teams.set(id);
      // Only a screen of ONE project loses its floor when the team changes.
      // Roadmap, Sequence and My space follow the team: they stay where they
      // are (`current` falls back to `workspaces[0]` there too, and does not count).
      if (current && 'slug' in route && route.slug && !teams.inScope(current)) go(allUrl);
    }}
    chats={features.grillme ? (chatList.data ?? []) : undefined}
    chat={route.kind === 'chat' ? route.id : undefined}
    chatHref={chatUrl}
    onchat={(id) => go(chatUrl(id))}
    ondropchat={dropChat}
    onpinchat={pinChat}>
    {#snippet note(rail: boolean)}<WrapUpNote {rail} />{/snippet}
    {#if route.kind === 'chat' && me}
      {#if features.grillme}
        <div class="chat-screen">
          <GrillMe team={teams.current ?? ''} lead={me.role === 'lead'} session={route.id}
            onsession={(id) => go(chatUrl(id), !route.id || !id)} />
        </div>
      {:else}
        <div class="mx-auto max-w-md p-6 sm:pt-16">
          <h1 class="display mb-2 text-2xl">{t('Chats are off')}</h1>
          <p class="muted text-sm">{t('Grill Me is not turned on for this team: a lead turns it on in Settings → Features.')}</p>
        </div>
      {/if}
    {:else if route.kind === 'space' && me}
      {#key me.id}<PersonalSpace workspaces={sorted} />{/key}
    {:else if route.kind === 'inbox' && me}
      <Inbox onopenthread={(slug, seq) => { backTo.set(inboxUrl); go(threadUrl(slug, seq)); }} />
    {:else if route.kind === 'flow' && me}
      <Flow onopen={(slug, seq) => { backTo.set(flowUrl); go(threadUrl(slug, seq)); }} />
    {:else if route.kind === 'roadmap' && me}
      <Roadmap
        onTeams={teams.viewing ? teams.sharedTeams.map((tm) => tm.id) : undefined}
        onopenboard={(slug) => { backTo.set(roadmapUrl); go(boardUrl(slug)); }}
        onopen={(slug, seq) => { backTo.set(roadmapUrl); go(threadUrl(slug, seq)); }} />
    {:else if route.kind === 'sequence' && me}
      <SequenceView
        {me}
        onTeams={teams.viewing ? teams.sharedTeams.map((tm) => tm.id) : undefined}
        onopenboard={(slug) => { backTo.set(sequenceUrl); go(boardUrl(slug)); }}
        onopen={(slug, seq) => {
          backTo.set(sequenceUrl);
          go(threadUrl(slug, seq));
        }} />
    {:else if current || isAll}
      <Board
        workspace={current}
        board={shownBoard}
        onOpen={openThread}
        onreload={loadBoard}
        onnew={(what) => (naming = what)}
        scroller={paneEl} />
    {:else}
      <!-- Belonging to nothing yet is a normal state, not a wizard. Founding a
           workspace used to be the ONLY way past this screen, which said the
           opposite of what a workspace is: a body of work people are invited
           into. So the shell stays, the column is empty, and both moves are on
           the table — start one, or wait to be let into somebody else's. -->
      <div class="mx-auto max-w-md p-6 sm:pt-16">
        <h1 class="display mb-2 text-2xl">{t('You are not in any project yet')}</h1>
        <p class="muted mb-5 text-sm">
          {t('A project is a body of work: its bubbles, its threads and its wiki. You can start one — whoever founds it becomes its lead — or ask somebody who already has theirs to invite you from')} <Icon of="people" />.
        </p>
        <NewWorkspace onDone={boot} />
      </div>
    {/if}

    <!-- Where the code lives: the bottom-left corner OF THE PANE. Opposite the
         HUD, and inside the board — fixed against the window it drew over the
         project column. Only with a workspace open: a repository belongs to
         one, and in ALL there is none to show. -->
    <!-- A chat keeps the screen to the conversation: no corner, no HUD. -->
    <!-- On a phone or a tablet (hudRow) the corner's orbs start the floating row instead (below). -->
    {#snippet corner()}
      {#if route.kind !== 'chat' && !hudRow.on}
      <div class="corner-dock">{@render cornerOrbs()}</div>
      {/if}
    {/snippet}
  </Shell>

  <!-- The verbs that live over the page rather than in it. The theme button
       holds the corner and these pack to its left — a row rather than fixed
       slots, because this screen has no planner and a reserved empty place
       reads as a button that failed to draw. -->
  {#if route.kind !== 'chat'}
  <Presence people={presence.around} me={api.me?.id ?? ''}>
    {#snippet ais()}
      <!-- The project in view, by its mascot in its band's mood, before the
           AIs and at their height. Only once it has one. -->
      {#if current && projectFace}
        <Tooltip positioning={{ placement: 'bottom' }} openDelay={120} closeDelay={60}>
          <Tooltip.Trigger>
            {#snippet element(attributes: Record<string, unknown>)}
              <span {...attributes} class="project-face" role="img" aria-label={current?.name}><img src={projectFace} alt="" /></span>
            {/snippet}
          </Tooltip.Trigger>
          <Portal>
            <Tooltip.Positioner><Tooltip.Content>{current.name}</Tooltip.Content></Tooltip.Positioner>
          </Portal>
        </Tooltip>
      {/if}
      {#each ['watcher', 'dumper'] as const as who (who)}
        <Tooltip positioning={{ placement: 'bottom' }} openDelay={120} closeDelay={60}>
          <Tooltip.Trigger>
            {#snippet element(attributes: Record<string, unknown>)}
              <button {...attributes} type="button" class="sleeping-mascot" aria-disabled="true"
                aria-label={who === 'watcher' ? t('Watcher') : t('Dumper')}>
                <Mascot {who} mood="asleep" size={34} />
              </button>
            {/snippet}
          </Tooltip.Trigger>
          <Portal>
            <Tooltip.Positioner><Tooltip.Content>{t('Coming soon')}</Tooltip.Content></Tooltip.Positioner>
          </Portal>
        </Tooltip>
      {/each}
    {/snippet}
  </Presence>
  {/if}


  <!-- The team's moment in its cycle around the screen: about to end, or the
       cooldown (and, once, the Super Cut scene when it begins). -->
  <!-- In "All teams" the real phase is not shown (whose cycle would it be?);
       the demo bubble still forces it, on the team it works on. -->
  {#if teams.viewing ? teams.sharedTeams[0] : teams.team}
    <CycleFrame team={(teams.viewing ? teams.sharedTeams[0] : teams.team)!} inView={!teams.viewing} />
  {/if}

  <!-- A chat keeps the screen to the conversation: none of these over it. -->
  {#if route.kind !== 'chat'}
  <div class="floats hud-row">
  {#if hudRow.on}<span class="hud-corner">{@render cornerOrbs()}</span><span class="hud-sep" aria-hidden="true"></span>{/if}
  <!-- A canvas's filter button lands here on a phone (PopButton). -->
  <span class="hud-slot" {@attach hudSlot.attach}></span>
  <!-- Making something, on a touch screen: there a long press on the board is
       also how a scroll starts, so the board's right-click menu is off
       (BubbleBoard) and its two entries are here. -->
  {#if touch.on && route.kind === 'board' && current}
    <Menu positioning={{ placement: 'top-start' }} onSelect={(e: { value: string }) => (naming = e.value as 'bubble' | 'thread')}>
      <Menu.Trigger>
        {#snippet element(attributes: Record<string, unknown>)}
          <button class="float-btn new-btn" {...attributes} aria-label={t('New…')}><PlusIcon class="size-7" /></button>
        {/snippet}
      </Menu.Trigger>
      <Portal>
        <Menu.Positioner>
          <Menu.Content>
            <Menu.Item value="bubble"><Menu.ItemText>{t('New bubble')}</Menu.ItemText></Menu.Item>
            <Menu.Item value="thread"><Menu.ItemText>{t('New thread')}</Menu.ItemText></Menu.Item>
          </Menu.Content>
        </Menu.Positioner>
      </Portal>
    </Menu>
  {/if}
  <!-- The team's cycle: the week it is in, and how far it has gone. -->
  {#if !teams.viewing && teams.team}
    <CycleBadge team={teams.team} onopen={() => go(flowUrl)} />
  {/if}
  {#if current}<People hover bind:open={crew} workspace={current} onchanged={loadBoard} />{/if}

  <!-- How the board is looked at, one click each (lib/boardView): the layout
       goes round Buoyancy → Blobs → 3D, and the points switch between bubbles
       and threads. The board's own bar changes the same thing. -->
  {#if route.kind === 'board' || route.kind === 'all'}
    {@const nextLayout = LAYOUTS[(LAYOUTS.indexOf(boardView.layout) + 1) % LAYOUTS.length]}
    <Tooltip positioning={{ placement: 'top' }} openDelay={120} closeDelay={60}>
      <Tooltip.Trigger>
        {#snippet element(attributes: Record<string, unknown>)}
          <button class="float-btn" {...attributes} onclick={() => boardView.nextLayout()}
            aria-label={t('{now} · click for {next}', { now: LAYOUT_NAME[boardView.layout], next: LAYOUT_NAME[nextLayout] })}>
            <Icon of={LAYOUT_ICON[boardView.layout]} size="1.6rem" tint />
          </button>
        {/snippet}
      </Tooltip.Trigger>
      <Portal>
        <Tooltip.Positioner><Tooltip.Content>{t('{now} · click for {next}', { now: LAYOUT_NAME[boardView.layout], next: LAYOUT_NAME[nextLayout] })}</Tooltip.Content></Tooltip.Positioner>
      </Portal>
    </Tooltip>
    <Tooltip positioning={{ placement: 'top' }} openDelay={120} closeDelay={60}>
      <Tooltip.Trigger>
        {#snippet element(attributes: Record<string, unknown>)}
          <button class="float-btn" {...attributes} onclick={() => boardView.toggleLevel()}
            aria-label={boardView.level === 'bubbles' ? t('Showing bubbles · click for threads') : t('Showing threads · click for bubbles')}>
            <Icon of={boardView.level === 'bubbles' ? 'bubble' : 'thread'} size="1.6rem" tint />
          </button>
        {/snippet}
      </Tooltip.Trigger>
      <Portal>
        <Tooltip.Positioner>
          <Tooltip.Content>{boardView.level === 'bubbles' ? t('Showing bubbles · click for threads') : t('Showing threads · click for bubbles')}</Tooltip.Content>
        </Tooltip.Positioner>
      </Portal>
    </Tooltip>
    <!-- Closed ones, on or off: a toggle, so it says its state. Off, the
         cabinet rests in clay (colour on hover); on, it is lit and ringed. -->
    <Tooltip positioning={{ placement: 'top' }} openDelay={120} closeDelay={60}>
      <Tooltip.Trigger>
        {#snippet element(attributes: Record<string, unknown>)}
          <button class="float-btn toggle-btn" class:on={boardView.closed} {...attributes} aria-pressed={boardView.closed}
            onclick={() => boardView.setClosed(!boardView.closed)}
            aria-label={boardView.closed ? t('Closed ones included · click to hide them') : t('Closed ones hidden · click to include them')}>
            <Icon of="cabinet" size="1.6rem" tint={boardView.closed} glow="tint" />
          </button>
        {/snippet}
      </Tooltip.Trigger>
      <Portal>
        <Tooltip.Positioner>
          <Tooltip.Content>{boardView.closed ? t('Closed ones included · click to hide them') : t('Closed ones hidden · click to include them')}</Tooltip.Content>
        </Tooltip.Positioner>
      </Portal>
    </Tooltip>
  {/if}


  <Tooltip positioning={{ placement: 'top' }} openDelay={120} closeDelay={60}>
    <Tooltip.Trigger>
      {#snippet element(attributes: Record<string, unknown>)}
        <button class="float-btn search-btn" {...attributes} onclick={() => (omni = true)}>
          <Icon of="search" size="1.6rem" tint />
        </button>
      {/snippet}
    </Tooltip.Trigger>
    <Portal>
      <Tooltip.Positioner><Tooltip.Content>{t('Search · ⌘K')}</Tooltip.Content></Tooltip.Positioner>
    </Portal>
  </Tooltip>

  <!-- The wiki belongs to ONE workspace. In All there is none to open, so the
       button is not there: one that cannot answer "whose" is a button that does
       nothing when pressed, which is worse than its absence. -->
  {#if current}
    <Tooltip positioning={{ placement: 'top' }} openDelay={120} closeDelay={60}>
      <Tooltip.Trigger>
        {#snippet element(attributes: Record<string, unknown>)}
          <button class="float-btn wiki-btn" {...attributes} onclick={() => openWiki()}>
            <Icon of="book" size="1.6rem" tint />
          </button>
        {/snippet}
      </Tooltip.Trigger>
      <Portal>
        <Tooltip.Positioner>
          <Tooltip.Content>{t('Wiki for {name}', { name: current.name })}</Tooltip.Content>
        </Tooltip.Positioner>
      </Portal>
    </Tooltip>
  {/if}
  {#if hudRow.on}<ThemeToggle floating={false} />{/if}
  </div>
  {/if}


  <!-- Signing out is not a floating button: it is rare, and a rare verb next to
       the two you press all day is the one you press by accident. It lives in
       the omnibar, behind `/`. -->
{/if}

<!-- The shell renders its own corner dock. Focus screens without a dedicated
     HUD put Brain and Fury in a floating dock instead. -->
{#if signedIn && ready && !onShell && !rule.ownPage}
  <div class="attention-dock">
    {@render brainButton()}
    {#if features.fury}<FuryOrb onopen={openFury} />{/if}
  </div>
{/if}

  {#snippet failed(error: unknown, reset: () => void)}
    <div class="crash" role="alert">
      <h1 class="display text-xl">{t('Something broke while drawing this screen')}</h1>
      <!-- Message AND stack, and whatever there is if neither. This printed only
           `stack`, and some errors carry none —those Svelte itself throws, for
           example—, so the error screen came out blank: the one thing an error
           screen cannot do. -->
      <pre>{crashText(error)}</pre>
      <div class="flex gap-2">
        <button class="btn btn-sm preset-tonal-surface" onclick={reset}>{t('Retry')}</button>
        <button class="btn btn-sm preset-filled-primary-500" onclick={() => location.reload()}>
          {t('Reload')}
        </button>
      </div>
    </div>
  {/snippet}
</svelte:boundary>

<Confirm bind:ask={doom} />

{#if naming}
  <Dialog open onOpenChange={() => (naming = null)}>
    <Portal>
      <Dialog.Backdrop class="scrim" style="z-index: var(--z-drawer-scrim)" />
      <Dialog.Positioner
        class="fixed inset-0 flex items-center justify-center p-4"
        style="z-index: var(--z-drawer)">
        <Dialog.Content class="card bg-surface-100-900 w-full max-w-sm space-y-4 p-5 shadow-xl">
          <Dialog.Title class="text-lg font-bold">
            {naming === 'bubble' ? t('New bubble') : t('New thread')}
          </Dialog.Title>
          <Dialog.Description class="muted text-sm">
            {naming === 'bubble'
              ? t('A durable grouping of related work. Its outcome is written inside.')
              : t('An executable unit of work. Its document is written inside.')}
          </Dialog.Description>

          {#if naming === 'thread' && !openBubbles.length}
            <!-- Refused, and told why. A thread with no bubble is work nobody
                 can say the purpose of, and it would not even appear on the
                 board — which draws bubbles, not loose threads. -->
            <p class="muted text-sm">
              {t('There is no open bubble in {name}, and a thread lives inside one. Create the bubble first: it is what says what the work is for.', { name: current?.name ?? t('this project') })}
            </p>
            <div class="flex justify-end gap-2">
              <button class="btn btn-sm preset-tonal-surface" onclick={() => (naming = null)}>{t('Cancel')}</button>
              <button class="btn btn-sm preset-filled-primary-500" onclick={() => (naming = 'bubble')}>
                {t('New bubble')}
              </button>
            </div>
          {:else}
            <form onsubmit={(e) => { e.preventDefault(); make(); }}>
              <input
                class="input"
                placeholder={t('What is it called?')}
                autocomplete="off" data-1p-ignore data-lpignore="true" data-bwignore data-form-type="other"
                bind:value={fresh} {@attach limited(naming === 'thread' ? 'threads.name' : 'bubbles.name')}
                {@attach (el: HTMLInputElement) => el.focus()} />

              {#if naming === 'thread'}
                <p class="cap mt-4">{t('Which bubble?')}</p>
                <ul class="pick">
                  {#each openBubbles as b (b.id)}
                    <li>
                      <button
                        type="button"
                        class="one"
                        class:on={intoBubble === b.id}
                        onclick={() => (intoBubble = b.id)}>
                        <Icon of={bandFace(b.heat.lifecycle)} tint />
                        {b.name}
                      </button>
                    </li>
                  {/each}
                </ul>
                {#if templates.length}
                  <p class="cap mt-4">{t('Which template?')}</p>
                  <ul class="pick">
                    {#each templates as tp (tp.id)}
                      <li>
                        <button type="button" class="one"
                          class:on={template === tp.name || (!template && tp.is_default)}
                          onclick={() => (template = tp.name)}>{tp.name}{tp.is_default ? ` · ${t('default')}` : ''}</button>
                      </li>
                    {/each}
                    <li>
                      <button type="button" class="one" class:on={template === 'none' || (!template && !templates.some((x) => x.is_default))}
                        onclick={() => (template = 'none')}>{t('Blank')}</button>
                    </li>
                  </ul>
                {/if}
              {/if}

              <div class="mt-4 flex justify-end gap-2">
                <button type="button" class="btn btn-sm preset-tonal-surface" onclick={() => (naming = null)}>
                  {t('Cancel')}
                </button>
                <button
                  class="btn btn-sm preset-filled-primary-500"
                  disabled={!fresh.trim() || (naming === 'thread' && !intoBubble)}>{t('Create')}</button>
              </div>
            </form>
          {/if}
        </Dialog.Content>
      </Dialog.Positioner>
    </Portal>
  </Dialog>
{/if}

{#if mascotOf}
  {@const ws = mascotOf.ws}
  <ProjectMascot workspace={workspaces.find((w) => w.id === ws.id) ?? ws}
    onclose={() => (mascotOf = null)} onchosen={mascotChosen} onjob={() => mascotJobs.reload()} />
{/if}
{#if creating}
  {@const team = creating.team}
  <ProjectMascot create={(name) => foundWorkspace(name, team)}
    onclose={() => (creating = null)} onchosen={mascotChosen} onjob={() => mascotJobs.reload()} />
{/if}

{#if doomed}
  <Dialog open onOpenChange={() => (doomed = null)}>
    <Portal>
      <Dialog.Backdrop class="scrim" style="z-index: var(--z-drawer-scrim)" />
      <Dialog.Positioner
        class="fixed inset-0 flex items-center justify-center p-4"
        style="z-index: var(--z-drawer)">
        <Dialog.Content class="card bg-surface-100-900 w-full max-w-md space-y-4 p-5 shadow-xl">
          <Dialog.Title class="text-lg font-bold">{t('Delete the project "{name}"?', { name: doomed.name })}</Dialog.Title>
          <Dialog.Description class="muted text-sm">
            {t('Its bubbles, its threads and its evidence go with it. The documents stay in the repository on disk — that is what they are there for —, but the board that ordered them does not come back.')}
          </Dialog.Description>
          <div class="flex justify-end gap-2">
            <button class="btn btn-sm preset-tonal-surface" onclick={() => (doomed = null)}>{t('Cancel')}</button>
            <button class="btn btn-sm preset-filled-error-500" onclick={reallyDelete}>{t('Delete project')}</button>
          </div>
        </Dialog.Content>
      </Dialog.Positioner>
    </Portal>
  </Dialog>
{/if}

{#if error}
  <!-- What the server refused. Fixed at the top rather than in the pane: the
       refusal belongs to the action, and the pane may have scrolled since. -->
  <div class="err" role="alert">
    <span>{error}</span>
    <button onclick={() => (error = '')} aria-label={t('close')}>×</button>
  </div>
{/if}
{#if kept}<div class="kept" role="status">{kept}</div>{/if}
<!-- iOS's status bar in the page's colour instead of a blur over it (app.css). -->
<div class="status-fill" aria-hidden="true"></div>
{#if brainTab && signedIn}
  <BrainPanel tab={brainTab} feed={brain.feed} forYou={forYou.items} loading={brain.loading} readError={brain.error}
    onclose={() => (brainTab = null)} onopen={openBrainEntry} onopenspace={openBrainSpace} onnoteschange={brain.reloadNotes} />
{/if}

<!-- Outside the branches on purpose: ⌘K has to answer on the board, inside a
     thread and inside the wiki, and a field that only exists on one screen is a
     field people stop reaching for. -->
<!-- The welcome, once, to whoever arrives new. Outside the branches: it is
     also requested from Settings, which does not live in the Shell. -->
{#if signedIn && ready && onboarding.open}
  <Onboarding
    lead={me?.role === 'lead' || teams.list.some((t) => t.role === 'lead')}
    role={me?.role === 'lead' ? 'global' : teams.list.some((t) => t.role === 'lead') ? 'team' : 'member'}
    fury={!!globalFeatures.fury}
    onconnect={() => go(settingsUrl('tokens'))} />
{/if}
<!-- The 2.0 welcome: once, for whoever was already here (lib/releaseWelcome);
     replayed from Settings → My user. Never over the first-run welcome. -->
{#if signedIn && ready && releaseWelcome.open && !onboarding.open}
  <ReleaseWelcome {features} />
{/if}

{#if signedIn && current}
  <Omnibar bind:open={omni} {items} {found} {commands} {searching} onquery={query} onpick={pick} oncapture={capture} />
{/if}

<style>
  /* A chat fills the pane: the conversation scrolls inside it, not the pane. */
  .chat-screen { display: flex; height: 100%; min-height: 0; }
  .project-face { display: inline-grid; place-items: center; width: 34px; height: 34px; margin-right: 0.3rem; }
  .project-face img { width: 100%; height: 100%; object-fit: contain; filter: drop-shadow(0 3px 5px rgb(11 18 32 / 0.25)); }
  .sleeping-mascot { display: inline-grid; place-items: center; padding: 0; border: 0; background: none; opacity: 0.75; cursor: not-allowed; }
  .attention-dock { position: fixed; right: 1rem; bottom: 4.1rem; z-index: var(--z-chrome); display: flex; align-items: center; gap: 0.5rem; }
  .attention-dock :global(.brain-orb .fan) { inset-inline-start: auto; inset-inline-end: 0; }
  /* The crash, readable: above everything, with the full trace. */
  .crash {
    position: fixed;
    inset: 0;
    z-index: 9999;
    display: flex;
    flex-direction: column;
    gap: 0.8rem;
    padding: 2rem;
    overflow: auto;
    background: var(--surface-solid);
    color: var(--text);
  }
  .crash pre {
    margin: 0;
    padding: 0.8rem;
    border: 1px solid var(--line);
    border-radius: 10px;
    background: var(--surface);
    font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
    font-size: 0.78rem;
    white-space: pre-wrap;
  }


  .cap { color: var(--faint); font-size: 0.7rem; font-weight: 700; letter-spacing: 0.03em; }
  .pick {
    display: flex;
    flex-direction: column;
    gap: 0.25rem;
    max-height: 40vh;
    overflow-y: auto;
    margin: 0.35rem 0 0;
    padding: 0;
    list-style: none;
  }
  .one {
    display: flex;
    align-items: center;
    gap: 0.45rem;
    width: 100%;
    padding: 0.45rem 0.6rem;
    border: 1px solid var(--line);
    border-radius: 9px;
    background: transparent;
    color: var(--muted);
    text-align: left;
    font-size: 0.9rem;
  }
  .one:hover { background: var(--hover); color: var(--text); }
  .one.on { border-color: var(--accent, var(--line)); color: var(--text); font-weight: 600; }

  .err {
    position: fixed;
    top: 1rem;
    left: 50%;
    transform: translateX(-50%);
    z-index: var(--z-toast);
    display: flex;
    align-items: center;
    gap: 0.75rem;
    max-width: min(92vw, 520px);
    padding: 0.6rem 0.8rem;
    border: 1px solid var(--color-error-500);
    border-radius: 12px;
    background: var(--surface-solid);
    color: var(--text);
    font-size: 0.85rem;
    box-shadow: 0 8px 24px rgb(0 0 0 / 0.22);
  }
  .err button { color: var(--faint); font-size: 1rem; line-height: 1; }
  .kept {
    position: fixed; top: 1rem; left: 50%; transform: translateX(-50%); z-index: var(--z-toast);
    padding: 0.5rem 0.9rem; border: 1px solid var(--accent); border-radius: 12px;
    background: var(--surface-solid); color: var(--text); font-size: 0.85rem; box-shadow: 0 8px 24px rgb(0 0 0 / 0.22);
  }
</style>
