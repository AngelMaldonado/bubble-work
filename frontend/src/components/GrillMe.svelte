<script lang="ts">
  // Grill Me: planning with the instance's AI, in the planner.
  //
  // The session history (sessions are kept) in the house column —open or as a
  // rail, with the same preference as the projects one—, the conversation, and
  // the proposal as a MAP: one lane per area, one column per sequence step. The
  // AI runs on the server; this screen sends the message and learns of each
  // step live (`grillme_messages` and `grillme_sessions` have a read rule: the
  // owner). Nothing on the right exists in Bubble until «Bubblear».
  import { onDestroy, tick } from 'svelte';
  import { Dialog, Navigation, Portal } from '@skeletonlabs/skeleton-svelte';
  import MessageCircleIcon from '@lucide/svelte/icons/message-circle';
  import FileTextIcon from '@lucide/svelte/icons/file-text';
  import GrillComposer from './GrillComposer.svelte';
  import PlusIcon from '@lucide/svelte/icons/plus';
  import TrashIcon from '@lucide/svelte/icons/trash-2';
  import PanelLeftIcon from '@lucide/svelte/icons/panel-left';
  import PanelRightOpenIcon from '@lucide/svelte/icons/panel-right-open';
  import PanelRightCloseIcon from '@lucide/svelte/icons/panel-right-close';
  import MapIcon from '@lucide/svelte/icons/map';
  import { fly } from 'svelte/transition';
  import { edgeFade } from '../lib/fade.svelte';
  import Prose from './Prose.svelte';
  import Loading from './Loading.svelte';
  import PriorityBadge from './PriorityBadge.svelte';
  import {
    api, avatarUrl, type GrillBoard, type GrillBox, type GrillDetail, type GrillMessage,
    type GrillComment, type GrillMode, type GrillSpec, type GrillOutgoing, type GrillSession, type GrillToolCall,
  } from '../lib/api';
  import DocEditor from './DocEditor.svelte';
  import CommentLayer, { type DraftComment } from './CommentLayer.svelte';
  import { blockKeysOfHtml, changedKeys } from '../lib/anchor';
  import Quote from './Quote.svelte';
  import Icon from './Icon.svelte';
  import BubbleModal, { type BubbleItem, type BubbleResult } from './BubbleModal.svelte';
  import SequenceCanvas from './SequenceCanvas.svelte';
  import type { SeqThread } from './SequencePane.svelte';
  import XIcon from '@lucide/svelte/icons/x';
  import MessageSquareQuoteIcon from '@lucide/svelte/icons/message-square-quote';
  import { live } from '../lib/live.svelte';
  import { ago } from '../lib/when';
  import { priorityMap } from '../lib/priority';
  import { settingsUrl } from '../lib/routes';
  import { rail } from '../lib/filters.svelte';
  import { narrow } from '../lib/viewport.svelte';
  import { t } from '../lib/i18n';

  let { team = '', lead = false }: { team?: string; /** global lead: can configure the AI */ lead?: boolean } = $props();

  let sessions = $state<GrillSession[]>([]);
  let configured = $state(true);
  let loaded = $state(false);
  let current = $state<string>('');
  let detail = $state<GrillDetail | null>(null);
  let msg = $state('');
  // The mode of the session about to start. Without a choice, it is a chat.
  let mode = $state<GrillMode>('chat');
  const modes: { k: GrillMode; label: string; what: string }[] = [
    { k: 'chat', label: t('Just chat'), what: t('Ask it anything about your work in Bubble.') },
    { k: 'plan', label: t('Planning'), what: t('It questions you and proposes areas, priorities and order, on a map.') },
    { k: 'spec', label: t('Task spec'), what: t('From an idea, some notes or an audio, to the document of its thread.') },
  ];
  const modeOf = (s?: GrillSession | null) => s?.mode ?? 'plan';
  let composer = $state<ReturnType<typeof GrillComposer> | null>(null);
  let sending = $state(false);
  // The height of the panel header, pinned at the top: the document bar
  // (rendered · markdown) sticks right below it.
  let bheadH = $state(0);
  // Like the roadmap's title and badge: scrolling up, the document bar
  // (rendered · markdown) shrinks and fades as it reaches the header, and the
  // header takes it. Scrolling back down, it comes out again.
  let headEl = $state<HTMLElement>();
  let docBox = $state<HTMLElement>();
  let doc = $state<ReturnType<typeof DocEditor> | null>(null);
  let docMode = $state<'read' | 'write' | 'diff'>('read');
  let merged = $state(false);
  // The height left for the (markdown) editor: the panel's, minus the header
  // and the document bar.
  let boardH = $state(0);
  let barH = $state(42);
  const MERGE = 56; // how far before the header it starts to merge
  const still = typeof matchMedia === 'function' && matchMedia('(prefers-reduced-motion: reduce)').matches;
  function mergeBar() {
    const bar = docBox?.querySelector<HTMLElement>('.doc-bar');
    const seg = bar?.querySelector<HTMLElement>('.seg');
    if (!bar || !seg || !headEl || !docBox) { merged = false; return; }
    barH = bar.offsetHeight;
    const line = headEl.getBoundingClientRect().bottom;
    // Without the transform set right here: measuring it would move the measure.
    const top = bar.getBoundingClientRect().top + seg.offsetTop;
    // Stuck under the header (while writing) counts as arrived.
    const mp = Math.max(0, Math.min(1, 1 - (top - line - 10) / MERGE));
    seg.style.opacity = mp ? String(1 - mp) : '';
    seg.style.transform = mp && !still ? `translateY(${-mp * 14}px) scale(${1 - mp * 0.25})` : '';
    seg.style.transformOrigin = 'right center';
    seg.style.pointerEvents = mp > 0.6 ? 'none' : '';
    // Taken while the document is still below the header; if it is gone (the
    // plan's map is below), there is no view to speak of.
    merged = mp >= 1 && docBox.getBoundingClientRect().bottom > line + 48;
  }
  // Also when what is shown changes (another session, the panel, the header
  // height), not only on scroll.
  $effect(() => {
    void bheadH;
    void detail;
    void docBox;
    const f = requestAnimationFrame(mergeBar);
    return () => cancelAnimationFrame(f);
  });

  // ---- comments on what is proposed, as in Antigravity's artifacts ----------
  // A person's draft: lives in THEIR browser until sent, and then travels with
  // their message (and stays in the history).
  // `ref`: on the map, the key of the commented thread (empty = the whole map).
  type Pending = DraftComment & { on: GrillComment['on']; ref?: string };
  const COMMENTS = 'bubble.grill.comments.';
  let drafts = $state<Pending[]>([]);
  // One layer per commentable document (the spec, the summary, each README):
  // which quotes it still finds, and to jump to a comment from the tray.
  let foundBy = $state<Record<string, Record<string, boolean>>>({});
  const layers: Record<string, ReturnType<typeof CommentLayer> | null> = $state({});
  const setFound = (on: string) => (f: Record<string, boolean>) => (foundBy = { ...foundBy, [on]: f });
  function loadPending(id: string) {
    try { drafts = id ? JSON.parse(localStorage.getItem(COMMENTS + id) ?? '[]') : []; } catch { drafts = []; }
  }
  function keepPending(id = current) {
    try {
      if (!id) return;
      if (drafts.length) localStorage.setItem(COMMENTS + id, JSON.stringify(drafts));
      else localStorage.removeItem(COMMENTS + id);
    } catch { /* no storage: the draft lasts as long as the tab */ }
  }
  const pendingOn = (on: Pending['on']) => drafts.filter((c) => c.on === on);
  function addComment(on: Pending['on'], c: DraftComment) { drafts = [...drafts, { ...c, on }]; keepPending(); }
  function updateComment(id: string, note: string) { drafts = drafts.map((c) => (c.id === id ? { ...c, note } : c)); keepPending(); }
  function removeComment(id: string) { drafts = drafts.filter((c) => c.id !== id); keepPending(); }
  // What the AI changed while handling them: on send, how the document was is
  // kept; when the turn ends it is compared and what differs goes yellow until
  // the person sees it. By blocks of the server's HTML, not the painted DOM, so
  // the panel need not be open.
  const MARKS = 'bubble.grill.marks.';
  let marks = $state<Partial<Record<string, string[]>>>({});
  /** How each commented document was on send, waiting for the AI to finish. */
  let waiting = $state<{ before: Record<string, string[]> } | null>(null);
  const docHtml = (on: string) =>
    (on === 'spec' ? detail?.spec?.html
      : on === 'summary' ? detail?.summary_html
      : on.startsWith('doc:') ? detail?.doc_html?.[on.slice('doc:'.length)]
      : detail?.readme_html?.[on.slice('readme:'.length)]) ?? '';
  function loadMarks(id: string) {
    try {
      const m = id ? JSON.parse(localStorage.getItem(MARKS + id) ?? 'null') : null;
      marks = m?.marks ?? {};
      const w = m?.waiting;
      // The older shape: a single document.
      waiting = w?.on ? { before: { [w.on]: w.before } } : (w ?? null);
    } catch { marks = {}; waiting = null; }
  }
  function keepMarks(id = current) {
    try {
      if (!id) return;
      if (waiting || Object.values(marks).some((x) => x?.length)) localStorage.setItem(MARKS + id, JSON.stringify({ marks, waiting }));
      else localStorage.removeItem(MARKS + id);
    } catch { /* no storage */ }
  }
  function markSeen(on: string, key: string) {
    marks = { ...marks, [on]: (marks[on] ?? []).filter((k) => k !== key) };
    keepMarks();
  }
  $effect(() => {
    if (!waiting || thinking || !detail || detail.session.id !== current) return;
    const next = { ...marks };
    for (const [on, before] of Object.entries(waiting.before)) next[on] = changedKeys(before, blockKeysOfHtml(docHtml(on)));
    marks = next;
    waiting = null;
    keepMarks();
  });

  // Commenting on the map: a thread from its card, or the whole map.
  let mapNote = $state('');
  let mapAll = $state(false);
  function commentNode(it: { key: string; title?: string; thread?: string }, areaTitle: string, note: string) {
    const title = it.title || name(it.thread) || it.key;
    const quote = t('«{title}» (thread {key}, area «{area}»)', { title, key: it.key, area: areaTitle });
    const id = globalThis.crypto?.randomUUID?.() ?? `c${Date.now()}${Math.random().toString(36).slice(2)}`;
    drafts = [...drafts, { id, on: 'map', ref: it.key, quote, shown: quote, prefix: '', suffix: '', note: note.trim() }];
    keepPending();
  }
  function commentMap(note: string) {
    const id = globalThis.crypto?.randomUUID?.() ?? `c${Date.now()}${Math.random().toString(36).slice(2)}`;
    drafts = [...drafts, { id, on: 'map', quote: '', prefix: '', suffix: '', note: note.trim() }];
    keepPending();
  }

  function discardComments(on: Pending['on']) { drafts = drafts.filter((c) => c.on !== on); keepPending(); }
  // The proposal panel, on the right (like the turn one in agents): shows when
  // there is work to show, open from the start on a wide screen. On a narrow
  // one it replaces the chat, so it starts closed.
  let panelOpen = $state(!narrow.on);
  let confirmDel = $state('');

  // The sessions column: the house convention (projects, Settings).
  let railed = $state(rail.get());
  const shut = $derived(narrow.on || railed);
  const layout = $derived(shut ? 'rail' : 'sidebar');

  const SESSION = 'bubble.grillme.session';

  async function loadList() {
    try {
      const r = await api.grillSessions(team);
      sessions = r.sessions;
      configured = r.configured;
      if (!current) {
        let last = '';
        try { last = localStorage.getItem(SESSION) ?? ''; } catch { /* no storage */ }
        if (last && r.sessions.some((s) => s.id === last)) open(last);
      }
    } catch (e) {
      msg = (e as Error).message;
    } finally {
      loaded = true;
    }
  }

  let lastTeam = '';
  $effect(() => {
    if (team === lastTeam) return;
    lastTeam = team;
    current = '';
    detail = null;
    loadList();
  });

  async function open(id: string) {
    current = id;
    msg = '';
    loadPending(id);
    loadMarks(id);
    ptab = '';
    node = null;
    try { localStorage.setItem(SESSION, id); } catch { /* no storage */ }
    await refresh(true);
  }

  function fresh() {
    current = '';
    detail = null;
    drafts = [];
    marks = {};
    waiting = null;
    mode = 'chat';
    try { localStorage.removeItem(SESSION); } catch { /* no storage */ }
  }

  let scroller = $state<HTMLElement | null>(null);
  async function refresh(scroll = false) {
    if (!current) return;
    const id = current;
    try {
      const d = await api.grillGet(id);
      if (id !== current) return; // another session was asked for meanwhile
      const grew = !detail || d.messages.length !== detail.messages.length;
      detail = d;
      const i = sessions.findIndex((s) => s.id === id);
      if (i >= 0) sessions[i] = d.session;
      if (scroll || grew) {
        await tick();
        scroller?.scrollTo({ top: scroller.scrollHeight, behavior: scroll ? 'auto' : 'smooth' });
      }
    } catch (e) {
      msg = (e as Error).message;
    }
  }

  // Live: each step of the turn is a row. The whole session is re-read (it
  // brings the server's render) rather than built by hand from the event.
  let timer: ReturnType<typeof setTimeout> | undefined;
  const soon = () => {
    clearTimeout(timer);
    timer = setTimeout(() => refresh(), 120);
  };
  const offMsgs = live.watch('grillme_messages', (data) => {
    const rec = (data as { record?: { session?: string } })?.record;
    if (rec?.session === current) soon();
  });
  const offSessions = live.watch('grillme_sessions', (data) => {
    const rec = (data as { record?: { id?: string } })?.record;
    if (rec?.id === current) soon();
    else loadList();
  });
  onDestroy(() => {
    clearTimeout(timer);
    offMsgs();
    offSessions();
  });

  const thinking = $derived(sending || detail?.session.status === 'thinking');

  /** Sends a message (with attachments and citations). true if it went out. */
  async function send(out: GrillOutgoing): Promise<boolean> {
    if (thinking) return false;
    sending = true;
    msg = '';
    try {
      if (!current) {
        const s = await api.grillCreate(team, mode, out);
        // The live notice of the new session may have re-read the list already.
        sessions = [s, ...sessions.filter((x) => x.id !== s.id)];
        await open(s.id);
      } else {
        // Pending comments go with the message, whether the tray's or one typed
        // in the composer.
        const sent = drafts.map(({ on, quote, shown, note }) => ({ on, quote: shown || quote, note }));
        const id = current;
        const ons = [...new Set(sent.map((c) => c.on))].filter((on) => on !== 'map'); // the map is not a document
        const before = Object.fromEntries(ons.map((on) => [on, blockKeysOfHtml(docHtml(on))]));
        await api.grillSend(id, sent.length ? { ...out, comments: sent } : out);
        if (sent.length) {
          drafts = [];
          keepPending(id);
          waiting = { before };
          keepMarks(id);
        }
        await refresh(true);
      }
      return true;
    } catch (e) {
      msg = (e as Error).message;
      return false;
    } finally {
      sending = false;
    }
  }

  // Protected images and audio: requested with a file token, renewed before
  // it expires (as in My space).
  let fileToken = $state('');
  const renewToken = () => api.fileToken().then((r) => (fileToken = r.token)).catch(() => {});
  renewToken();
  const renew = setInterval(renewToken, 100_000);
  onDestroy(() => clearInterval(renew));
  const fileSrc = (id: string, file: string) =>
    `${api.fileUrl('grillme_files', id, encodeURIComponent(file))}?token=${encodeURIComponent(fileToken)}`;

  async function drop(id: string) {
    try {
      await api.grillDelete(id);
      try { localStorage.removeItem(COMMENTS + id); localStorage.removeItem(MARKS + id); } catch { /* no storage */ }
      sessions = sessions.filter((s) => s.id !== id);
      if (current === id) fresh();
    } catch (e) {
      msg = (e as Error).message;
    } finally {
      confirmDel = '';
    }
  }

  // ---- the conversation -------------------------------------------------------

  type Question = {
    id: string; title: string; body?: string; choices: string[]; recommendation?: string; suggested?: string;
    round?: number; depends_on?: string[];
  };
  const args = (c: GrillToolCall) => {
    try { return JSON.parse(c.function.arguments || '{}'); } catch { return {}; }
  };
  /** The option the AI recommends. It says so in `suggested`; a model that did
   *  not usually words the recommended one as the «Sí, …» (the prompt asks for it). */
  function suggestedOf(q: Question): string {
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
  /** What a tool did, in one sentence. */
  function said(c: GrillToolCall): string {
    const a = args(c);
    const project = a.project ?? '';
    switch (c.function.name) {
      case 'plan_propose': return t('Updated the proposal');
      case 'spec_propose': return t('Updated the spec');
      case 'project_list': return t('Looked at the projects');
      case 'project_board': return project ? t('Read the board of {project}', { project }) : t('Read the board');
      case 'document_search': return project
        ? t('Searched «{query}» in {project}', { query: a.query ?? '', project })
        : t('Searched «{query}»', { query: a.query ?? '' });
      case 'document_read': return t('Read a document');
      case 'document_list': return project ? t('Listed the documents of {project}', { project }) : t('Listed the documents');
      case 'thread_get': return t('Read a thread');
      case 'thread_history': return t('Read the history of a thread');
      case 'comment_list': return t('Read comments');
      case 'sequence_next': return t('Looked at the sequence');
      case 'objective_list': return t('Looked at the objectives');
      case 'people_list': return t('Looked at who is who');
      case 'change_list': return t('Looked at what changed');
      case 'team_list': return t('Looked at the teams');
      case 'inbox_list': return t('Looked at the inbox');
      case 'inbox_read': return t('Read an idea');
      default: return c.function.name;
    }
  }

  const failed = $derived(
    new Set((detail?.messages ?? []).filter((m) => m.role === 'tool' && m.data?.failed).map((m) => m.data?.tool_call_id)),
  );
  // The round of questions awaiting an answer: the last one, if nobody wrote after it.
  const openAsk = $derived.by(() => {
    const ms = detail?.messages ?? [];
    for (let i = ms.length - 1; i >= 0; i--) {
      const m = ms[i];
      if (m.role === 'user') return null;
      const ask = m.data?.tool_calls?.find((c) => c.function.name === 'ask_user');
      if (ask) return ask;
    }
    return null;
  });
  // Suggested options come pre-picked: answering is changing what you disagree with.
  let picks = $state<Record<string, string>>({});
  let picksFor = '';
  $effect(() => {
    const ask = openAsk;
    if ((ask?.id ?? '') === picksFor) return;
    picksFor = ask?.id ?? '';
    const next: Record<string, string> = {};
    for (const q of (ask ? args(ask).questions ?? [] : []) as Question[]) {
      const s = suggestedOf(q);
      if (s) next[q.id] = s;
    }
    picks = next;
  });
  function answer(qs: Question[]) {
    const lines = qs.filter((q) => picks[q.id]).map((q) => {
      const tag = picks[q.id] === suggestedOf(q) ? ` (${t('the suggested one')})` : '';
      return `- ${q.id} · ${q.title} → ${picks[q.id]}${tag}`;
    });
    const extra = composer?.text().trim();
    if (extra) lines.push('', extra);
    composer?.submit(lines.join('\n'));
  }
  /** What was chosen in an already answered round: read from the message that
   *  answered it («- Q1 · … → option»), which is the record. The tag is matched
   *  in either language, since old sessions keep the one they were written in. */
  function chosen(askId: string): Record<string, string> {
    const ms = detail?.messages ?? [];
    const at = ms.findIndex((m) => m.data?.tool_calls?.some((c) => c.id === askId));
    const reply = ms.slice(at + 1).find((m) => m.role === 'user');
    const out: Record<string, string> = {};
    for (const line of (reply?.content ?? '').split('\n')) {
      const m = line.match(/^-?\s*(\S+) · .*? → (.*?)(?: \((?:la sugerida|the suggested one)\))?$/);
      if (m) out[m[1]] = m[2];
    }
    return out;
  }
  const visible = (m: GrillMessage) =>
    m.role !== 'tool' && (m.html || m.data?.tool_calls?.length || m.data?.files?.length || m.data?.refs?.length || m.data?.comments?.length);
  // Who speaks: the avatar goes on the first message of each run, not on every
  // bubble (the AI often sends text and then a round of questions).
  const heads = $derived.by(() => {
    const out = new Set<string>();
    let prev = '';
    for (const m of detail?.messages ?? []) {
      if (!visible(m)) continue;
      const r = m.role === 'user' ? 'user' : 'assistant';
      if (r !== prev) out.add(m.id);
      prev = r;
    }
    return out;
  });
  const lastRole = $derived.by(() => {
    const v = (detail?.messages ?? []).filter(visible);
    const l = v[v.length - 1];
    return l ? (l.role === 'user' ? 'user' : 'assistant') : '';
  });
  const meName = $derived(api.me?.display_name || api.me?.email || '');
  const meHue = $derived.by(() => {
    let h = 0;
    for (const ch of api.me?.id ?? '') h = (h * 31 + ch.charCodeAt(0)) % 360;
    return h;
  });
  /** What is read from a spec when there is no session anymore (see the panel). */
  const NO_SPEC: GrillSpec = { title: '', html: '', markdown: '', manual: false, summary_html: '', applied: false, edits: 0 };
  const refIcon = { project: '🗂', bubble: '🫧', thread: '🧵', file: '📄' } as const;

  // ---- the proposal: a map ---------------------------------------------------------

  const lv = { high: 0, mid: 1, low: 2 } as Record<string, number>;
  /** impact × urgency, the same table as the server's (lib/priority). */
  function prio(b: GrillBox): string {
    if (!b.impact || !b.urgency) return '';
    return priorityMap.rows[lv[b.impact]]?.[lv[b.urgency] + 1] ?? '';
  }
  const rank = (p: string) => (p ? Number(p.slice(1)) : 9);
  const board = $derived<GrillBoard>(detail?.board ?? { boxes: [] });
  const lanes = $derived([...(board.boxes ?? [])].sort((a, b) => rank(prio(a)) - rank(prio(b))));
  // With the sequence on in the team, threads go in their step.
  const ordered = $derived(!!detail?.sequence);
  const name = (id?: string) => (id && detail?.names[id]) || '';

  // There is work to show: a proposal, or what was already bubbled.
  const sessionMode = $derived(detail ? modeOf(detail.session) : mode);
  const hasWork = $derived(
    sessionMode === 'spec' ? !!detail?.spec : sessionMode === 'plan' && (lanes.length > 0 || !!board.projects?.length || !!board.docs?.length || !!detail?.bubbled.log?.length),
  );
  const showPanel = $derived(hasWork && panelOpen);
  // A session's first proposal opens the panel (on a wide screen); after
  // that, whatever the person chose is respected.
  let seenFor = '';
  $effect(() => {
    const id = current, n = lanes.length + (detail?.spec ? 1 : 0);
    if (!detail || detail.session.id !== id) return;
    if (seenFor === id) return;
    if (n > 0) {
      seenFor = id;
      if (!narrow.on) panelOpen = true;
    }
  });
  // With no conversation yet, the chat is centred on the screen.
  const empty = $derived(!current || (!!detail && !detail.messages.length));

  // Messages fade at the edge that still has something behind it.
  const feedFade = edgeFade(28);

  // The planner's HUD floats bottom right. The composer goes down to the edge,
  // unless the HUD sits over it: then it rises just enough.
  let hudGap = $state(12);
  function clearHud(el: HTMLElement) {
    const measure = () => {
      const hud = document.querySelector('.hud');
      if (!hud) return void (hudGap = 12);
      const a = el.getBoundingClientRect(), h = hud.getBoundingClientRect();
      const overlap = a.right > h.left - 8 && a.left < h.right + 8;
      hudGap = overlap ? Math.max(12, Math.round(innerHeight - h.top + 10)) : 12;
    };
    measure();
    const ro = new ResizeObserver(measure);
    ro.observe(el);
    addEventListener('resize', measure);
    return () => { ro.disconnect(); removeEventListener('resize', measure); };
  }

  // What «Bubblear» would create now: what was not created in an earlier pass.
  const pending = $derived.by(() => {
    const b = detail?.bubbled;
    const projects = new Set<string>();
    let bubbles = 0, threads = 0, linked = 0, steps = 0;
    const docs = (board.docs ?? []).filter((d) => !b?.docs?.[d.key]).length;
    for (const p of board.projects ?? []) if (!b?.new_projects?.[p.key]) projects.add('key:' + p.key);
    for (const x of board.boxes ?? []) {
      if (!x.project.id && !x.project.key && x.project.name && !b?.projects?.[x.key]) projects.add(x.project.name.toLowerCase());
      if (!x.bubble && !b?.bubbles?.[x.key]) bubbles++;
      for (const it of x.items ?? []) {
        if (b?.threads?.[it.key]) continue;
        if (it.thread) linked++; else threads++;
        if (it.step) steps++;
      }
    }
    return { projects: projects.size, docs, bubbles, threads, linked, steps };
  });
  const nothing = $derived(!pending.projects && !pending.docs && !pending.bubbles && !pending.threads && !pending.linked);
  let bubbling = $state(false);
  // «Bubblear», in its modal: what will be created, with the house icons, and
  // how each thing went, from the server's report.
  let bubbleOpen = $state(false);
  const bubbleItems = $derived.by<BubbleItem[]>(() => {
    const b = detail?.bubbled;
    if (sessionMode === 'spec') {
      const sp = detail?.spec;
      if (!sp || sp.applied) return [];
      return [{ id: 'spec:doc', icon: sp.thread ? 'pencil' : 'thread', kind: sp.thread ? t('Changes to a thread') : t('Thread to create'),
        name: sp.title, note: sp.where }];
    }
    const out: BubbleItem[] = [];
    for (const pr of board.projects ?? []) {
      if (!b?.new_projects?.[pr.key]) out.push({ id: `project:${pr.key}`, icon: 'board', kind: t('New projects'), name: pr.name, note: t('with its README · you stay as lead') });
    }
    for (const d of board.docs ?? []) {
      if (!b?.docs?.[d.key]) out.push({ id: `doc:${d.key}`, icon: 'book', kind: t('Wiki pages'), name: d.title, note: d.path });
    }
    for (const x of board.boxes ?? []) {
      if (!x.project.id && !x.project.key && x.project.name && !b?.projects?.[x.key]) {
        out.push({ id: `project:${x.key}`, icon: 'board', kind: t('New projects'), name: x.project.name });
      }
      if (!x.bubble && !b?.bubbles?.[x.key]) {
        out.push({ id: `bubble:${x.key}`, icon: 'bubble', kind: t('Modules'), name: x.title,
          note: x.project.id ? name(x.project.id) : projName(x.project.key) || x.project.name });
      }
    }
    let steps = 0;
    for (const x of board.boxes ?? []) for (const it of x.items ?? []) {
      if (b?.threads?.[it.key]) continue;
      if (it.step) steps++;
      out.push(it.thread
        ? { id: `thread:${it.key}`, icon: 'link', kind: t('Threads that get placed'), name: it.title || name(it.thread), note: t('already exists · to «{area}»', { area: x.title }) }
        : { id: `thread:${it.key}`, icon: 'thread', kind: t('New threads'), name: it.title, note: t('in «{area}»', { area: x.title }) });
    }
    if (steps && detail?.sequence && detail?.lead) {
      out.push({ id: 'sequence:all', icon: 'compass', kind: t('Sequence'),
        name: steps === 1 ? t('1 thread in the sequence') : t('{n} threads in the sequence', { n: steps }),
        note: t('after what the team already has') });
    }
    return out;
  });
  async function runBubble(): Promise<Record<string, BubbleResult>> {
    if (!current) return {};
    bubbling = true;
    msg = '';
    try {
      const got = await api.grillBubble(current);
      await refresh();
      if (sessionMode === 'spec') {
        const sp = detail?.spec;
        return { 'spec:doc': { ok: !!sp?.applied, url: sp?.url, note: sp?.applied ? '' : t('it was not applied') } };
      }
      const log = got.log ?? [];
      const out: Record<string, BubbleResult> = {};
      const find = (kind: string, key: string) => log.filter((l) => l.kind === kind && l.key === key);
      const verdict = (lines: typeof log): BubbleResult => {
        const bad = lines.find((l) => l.did === 'failed');
        const good = lines.find((l) => l.url);
        return bad ? { ok: false, note: bad.note } : { ok: true, url: good?.url };
      };
      for (const line of log) {
        if (line.kind === 'sequence') continue;
        const id = `${line.kind === 'readme' ? 'project' : line.kind}:${line.key}`;
        const lines = line.kind === 'project' || line.kind === 'readme'
          ? [...find('project', line.key), ...find('readme', line.key)] : find(line.kind, line.key);
        out[id] = verdict(lines);
      }
      const seq = log.filter((l) => l.kind === 'sequence');
      out['sequence:all'] = seq.some((l) => l.did === 'failed') ? { ok: false, note: seq.find((l) => l.did === 'failed')?.note } : { ok: true };
      return out;
    } finally {
      bubbling = false;
    }
  }
  // The report, counted: one line per kind, and what failed in view.
  const report = $derived.by(() => {
    const log = detail?.bubbled.log ?? [];
    const n = (kind: string, did: string) => log.filter((l) => l.kind === kind && l.did === did).length;
    return {
      parts: [
        [n('project', 'created'), t('project'), t('projects')],
        [n('bubble', 'created'), t('module'), t('modules')],
        [n('thread', 'created'), t('new thread'), t('new threads')],
        [n('thread', 'linked'), t('thread placed'), t('threads placed')],
        [n('sequence', 'set'), t('in the sequence'), t('in the sequence')],
      ].filter(([k]) => (k as number) > 0) as [number, string, string][],
      problems: log.filter((l) => l.did === 'failed' || l.did === 'skipped'),
      all: log,
    };
  });
  const did: Record<string, string> = {
    created: t('created'), linked: t('placed'), set: t('ordered'), written: t('wrote'), skipped: t('did not apply'), failed: t('failed'),
  };
  const kind: Record<string, string> = {
    project: t('project'), readme: 'README', doc: t('wiki page'), bubble: t('module'), thread: t('thread'), sequence: t('sequence'), priority: t('priority'),
  };

  // The proposal's new projects, with their README.
  const newProjects = $derived(board.projects ?? []);
  // The panel's tabs when there is more than one artifact.
  // One artifact per tab, with its icon: the map (the canvas), the agreement
  // (the summary) and the README of each new project.
  type PTab = { k: string; label: string; icon: 'map' | 'document' | 'board' | 'book'; on?: Pending['on'] };
  const wikiDocs = $derived(board.docs ?? []);
  const ptabs = $derived<PTab[]>([
    ...(lanes.length ? [{ k: 'map', label: t('Map'), icon: 'map' as const, on: 'map' as const }] : []),
    ...wikiDocs.map((d) => ({ k: `d:${d.key}`, label: d.title, icon: 'book' as const, on: `doc:${d.key}` as const })),
    { k: 'summary', label: t('Agreement'), icon: 'document', on: 'summary' },
    ...newProjects.map((p) => ({ k: `p:${p.key}`, label: p.name, icon: 'board' as const, on: `readme:${p.key}` as const })),
  ]);
  let ptab = $state('');
  const tab = $derived(ptabs.some((x) => x.k === ptab) ? ptab : (ptabs[0]?.k ?? 'summary'));

  // The map on the sequence canvas: one node per thread of the proposal.
  let node = $state<string | null>(null);
  const mapNodes = $derived.by(() => {
    const orderedNodes: SeqThread[] = [];
    const loose: SeqThread[] = [];
    for (const b of lanes) {
      const project = b.project.id ? name(b.project.id) || t('project') : `＋ ${b.project.key ? projName(b.project.key) : b.project.name ?? ''}`;
      for (const it of b.items ?? []) {
        const st: SeqThread = {
          id: it.key, name: it.title || name(it.thread) || t('thread'), project, workspace: b.project.id,
          bubble: b.title, priority: it.priority || prio(b), sequence: it.step ? it.step * 10 : 0,
          done: false, assignees: [],
        };
        // With a sequence, each thread in its step; without it (or a step), «Sin orden».
        (ordered && it.step ? orderedNodes : loose).push(st);
      }
    }
    return { ordered: orderedNodes, loose };
  });
  const picked = $derived.by(() => {
    if (!node) return null;
    for (const box of lanes) for (const it of box.items ?? []) if (it.key === node) return { box, it };
    return null;
  });
  const projName = (key?: string) => newProjects.find((p) => p.key === key)?.name ?? key ?? '';
  /** Where a page goes: the existing project, or the proposal's new one. */
  const whereOf = (pr: { id?: string; key?: string }) => (pr.id ? name(pr.id) || t('project') : `＋ ${projName(pr.key)}`);
  async function saveDoc(key: string, markdown: string): Promise<boolean> {
    if (!current) return false;
    try {
      await api.grillDocEdit(current, key, markdown);
      return true;
    } catch (e) {
      msg = (e as Error).message;
      return false;
    }
  }
  /** Break the specification down into the map: asked of the AI, as a message. */
  function decompose(d: { title: string; path: string }) {
    void send({ text: t('Break the specification «{title}» ({path}) down into the map: modules, threads and their sequence. Ask me first whatever the page does not decide.', { title: d.title, path: d.path }) });
  }

  async function saveReadme(key: string, markdown: string): Promise<boolean> {
    if (!current) return false;
    try {
      await api.grillReadmeEdit(current, key, markdown);
      return true;
    } catch (e) {
      msg = (e as Error).message;
      return false;
    }
  }

  async function saveSummary(markdown: string): Promise<boolean> {
    if (!current) return false;
    try {
      await api.grillSummaryEdit(current, markdown);
      return true;
    } catch (e) {
      msg = (e as Error).message;
      return false;
    }
  }

  // The right panel's width: dragged from its edge (the house hand, like the
  // tree) and remembered per person.
  const PANEL_MIN = 360;
  const panelKey = () => `bubble.grillme.panel.${api.me?.id ?? 'local'}`;
  function rememberedPanel(): number {
    try {
      const n = Number(localStorage.getItem(panelKey()));
      return Number.isFinite(n) && n >= PANEL_MIN ? n : 0;
    } catch { return 0; }
  }
  let panelW = $state(rememberedPanel()); // 0 = the default width
  let resizing = $state(false);
  let col = $state<HTMLElement | null>(null);
  let startX = 0, startW = 0;
  const panelMax = () => Math.max(PANEL_MIN, innerWidth * 0.75);
  const setPanel = (n: number) => (panelW = Math.round(Math.max(PANEL_MIN, Math.min(panelMax(), n))));
  function savePanel() {
    try { localStorage.setItem(panelKey(), String(panelW)); } catch { /* just not remembered */ }
  }
  function edgeDown(e: PointerEvent) {
    if (e.button !== 0 || !col) return;
    e.preventDefault();
    startX = e.clientX;
    startW = col.getBoundingClientRect().width;
    resizing = true;
    try { (e.currentTarget as HTMLElement).setPointerCapture(e.pointerId); } catch { /* no capture, it still drags */ }
  }
  // The edge is on the panel's LEFT: moving left widens it.
  const edgeMove = (e: PointerEvent) => resizing && setPanel(startW - (e.clientX - startX));
  function edgeUp() { resizing = false; savePanel(); }
  function edgeKeys(e: KeyboardEvent) {
    if (e.key === 'ArrowLeft' || e.key === 'ArrowRight') {
      e.preventDefault();
      setPanel((panelW || col?.getBoundingClientRect().width || 600) + (e.key === 'ArrowLeft' ? 20 : -20));
      savePanel();
    } else if (e.key === 'Home') {
      e.preventDefault(); panelW = 0; savePanel();
    }
  }

  // What the person fixes by hand in the spec. false = not saved (the editor's
  // indicator says so).
  async function saveSpec(markdown: string): Promise<boolean> {
    if (!current) return false;
    try {
      await api.grillSpecEdit(current, markdown);
      return true;
    } catch (e) {
      msg = (e as Error).message;
      return false;
    }
  }

  function goto(e: MouseEvent, url: string) {
    if (e.metaKey || e.ctrlKey || e.button !== 0) return;
    e.preventDefault();
    history.pushState({}, '', url);
    dispatchEvent(new PopStateEvent('popstate'));
  }
</script>

<!-- Comments not yet sent on a document, and the button that sends them
     together. With no comments, a line saying it can be done. -->
<!-- The document bar, taken by the panel header. -->
{#snippet docSeg(diff: boolean)}
  <div class="seg-mini" role="group" aria-label={t('view mode')}
    in:fly={{ y: 10, duration: still ? 0 : 240 }} out:fly={{ y: 10, duration: still ? 0 : 200 }}>
    <button class:on={docMode === 'read'} aria-pressed={docMode === 'read'} onclick={() => doc?.view('read')}>{t('rendered')}</button>
    <button class:on={docMode === 'write'} aria-pressed={docMode === 'write'} onclick={() => doc?.view('write')}>markdown</button>
    {#if diff}<button class:on={docMode === 'diff'} aria-pressed={docMode === 'diff'} onclick={() => doc?.view('diff')}>{t('changes')}</button>{/if}
  </div>
{/snippet}

<!-- A turn's avatar: the person's, or the AI's robot. Without an avatar (another
     message from the same side follows), its gap stays, so the bubbles do not
     jump. -->
{#snippet who(role: 'user' | 'assistant', show: boolean)}
  <span class="who {role}" class:none={!show} aria-hidden={!show} title={show ? (role === 'user' ? meName : t('The AI')) : undefined}>
    {#if show}
      {#if role === 'assistant'}<Icon of="robot" size="1.25rem" tint />
      {:else if avatarUrl(api.me, '64x64')}<img src={avatarUrl(api.me, '64x64')} alt="" />
      {:else}<span class="ini" style="--hue: {meHue}">{(meName[0] ?? '?').toUpperCase()}</span>{/if}
    {/if}
  </span>
{/snippet}

{#snippet tray(on: Pending['on'])}
  {@const list = pendingOn(on)}
  {#if list.length}
    <div class="tray card preset-tonal-warning">
      <div class="tray-head">
        <MessageSquareQuoteIcon size={16} />
        <b>{list.length === 1 ? t('1 comment') : t('{n} comments', { n: list.length })}</b><span class="faint">{t('for the AI')}</span>
        <button class="btn btn-sm preset-tonal-surface ml-auto" onclick={() => discardComments(on)}>{t('Discard')}</button>
        <button class="btn btn-sm preset-filled-primary-500" disabled={thinking} onclick={() => send({ text: '' })}>{t('Send to the AI')}</button>
      </div>
      <ul>
        {#each list as c (c.id)}
          <li>
            <button type="button" class="tc" disabled={foundBy[on]?.[c.id] === false}
              onclick={() => (on === 'map' ? (c.ref ? (node = c.ref) : (mapAll = true)) : layers[on]?.focus(c.id))}>
              {#if c.shown || c.quote}<Quote text={c.shown || c.quote} lines={2} expandable={false} />{:else}<span class="tq-all">{t('On the whole map')}</span>{/if}
              <span class="tn">{c.note}</span>
              {#if foundBy[on]?.[c.id] === false}<span class="gone">{t('no longer in the document: it goes anyway, with its quote')}</span>{/if}
            </button>
          </li>
        {/each}
      </ul>
    </div>
  {:else}
    <p class="tip"><MessageSquareQuoteIcon size={14} />
      {on === 'map' ? t('Comment on a thread from its card (click the node), or on the whole map; comments are sent to the AI together.')
        : t('Select a piece of the document to comment on it; comments are sent to the AI together.')}</p>
  {/if}
{/snippet}

<div class="gm">
  <!-- The sessions: the house column, open or as a rail. -->
  <Navigation {layout} class="gm-nav">
    <Navigation.Content>
      <Navigation.Header>
        <Navigation.Trigger onclick={() => { railed = !railed; rail.set(railed); }} title={shut ? t('expand') : t('collapse')}>
          <PanelLeftIcon class={shut ? 'size-5' : 'size-4'} />
          {#if !shut}<span class="side-title">{t('Sessions')}</span>{/if}
        </Navigation.Trigger>
      </Navigation.Header>
      <Navigation.Group class="sess">
        <Navigation.Menu>
          <div class="row">
            <button class="ses new" data-scope="navigation" data-part="trigger" data-layout={layout}
              title={t('New session')} onclick={fresh} aria-current={!current ? 'page' : undefined}>
              <span class="mark plus"><PlusIcon size={15} /></span>
              <span data-scope="navigation" data-part="trigger-text" data-layout={layout}>{t('New session')}</span>
            </button>
          </div>
          {#if !loaded}
            {#if !shut}<Loading compact label={t('Loading sessions')} />{/if}
          {:else if !sessions.length && !shut}
            <p class="faint pad">{t('Your sessions stay here. Only you see them.')}</p>
          {/if}
          {#each sessions as s (s.id)}
            <div class="row" class:on={s.id === current}>
              <button class="ses" data-scope="navigation" data-part="trigger" data-layout={layout}
                title={s.title} aria-current={s.id === current ? 'page' : undefined} onclick={() => open(s.id)}>
                <span class="mark m-{modeOf(s)}" class:think={s.status === 'thinking'} class:bad={s.status === 'failed'}>
                  {#if modeOf(s) === 'chat'}<MessageCircleIcon size={14} />{:else if modeOf(s) === 'spec'}<FileTextIcon size={14} />{:else}<MapIcon size={14} />{/if}
                </span>
                <!-- As a rail, only the initial: the title goes in the tooltip. -->
                {#if !shut}
                  <span class="ses-text">
                    <span class="t">{s.title}</span>
                    <span class="meta">{ago(s.updated)}{#if s.boxes} · {s.boxes === 1 ? t('1 area') : t('{n} areas', { n: s.boxes })}{:else if s.spec} · spec{/if}</span>
                  </span>
                {/if}
              </button>
              {#if !shut}
                {#if confirmDel === s.id}
                  <span class="del-ask">
                    <button class="btn btn-xs preset-filled-error-500" onclick={() => drop(s.id)}>{t('Delete')}</button>
                    <button class="btn btn-xs preset-tonal-surface" onclick={() => (confirmDel = '')}>{t('No')}</button>
                  </span>
                {:else}
                  <button class="del" aria-label={t('Delete session')} title={t('Delete session')} onclick={() => (confirmDel = s.id)}><TrashIcon size={14} /></button>
                {/if}
              {/if}
            </div>
          {/each}
        </Navigation.Menu>
      </Navigation.Group>
    </Navigation.Content>
  </Navigation>

  <div class="stage" class:split={showPanel}>
    {#if hasWork && !showPanel}
      <!-- Where the button that closes it was: it reopens from there. -->
      <button class="panel-reopen" aria-label={t('Show the proposal')} title={t('Show the proposal')}
        aria-expanded="false" onclick={() => (panelOpen = true)}>
        <PanelRightOpenIcon size={18} />
      </button>
    {/if}

    <!-- Conversation -->
    <section class="chat" class:empty aria-label={t('Conversation')} style:--hud-gap="{hudGap}px">
      <div class="col">
        {#if empty}
          <div class="hello">
            <h3>Grill Me</h3>
            <!-- The mode is chosen BEFORE the first message; without a choice, it is a chat. -->
            <div class="modes" role="radiogroup" aria-label={t('What kind of session')}>
              {#each modes as m (m.k)}
                <button class="mode" class:on={mode === m.k} role="radio" aria-checked={mode === m.k} onclick={() => (mode = m.k)}>
                  <span class="mode-ic">
                    {#if m.k === 'chat'}<MessageCircleIcon size={18} />{:else if m.k === 'plan'}<MapIcon size={18} />{:else}<FileTextIcon size={18} />{/if}
                  </span>
                  <span class="mode-t">{m.label}</span>
                  <span class="mode-w">{m.what}</span>
                </button>
              {/each}
            </div>
            <p class="faint">
              {#if mode === 'chat'}{t('It reads Bubble and answers you; it neither proposes nor creates anything.')}
              {:else}{t('You can attach photos of your notes, audio, and cite projects, modules, threads or files with @. Nothing is created until you press')} <b>{t('Bubble it')}</b>.{/if}
            </p>
            {#if !configured}
              <div class="card preset-tonal-warning p-3 warn">
                {t('The AI is not configured.')}
                {#if lead}<a href={settingsUrl('ai')} onclick={(e) => goto(e, settingsUrl('ai'))}>{t('Configure it in Settings → AI')}</a>.
                {:else}{t('Ask the global lead to set it up in Settings → AI.')}{/if}
              </div>
            {/if}
          </div>
        {:else}
          <!-- Messages stack from the bottom; the composer stays at the bottom. -->
          <div class="feed" bind:this={scroller} style={feedFade.style} {@attach feedFade.attach}>
            <div class="stack">
              {#if !detail}
                <Loading label={t('Opening the session')} />
              {:else}
                {#each detail?.messages ?? [] as m (m.id)}
                  {#if visible(m)}
                    <div class="turn {m.role}" class:cont={!heads.has(m.id)}>
                    {@render who(m.role === 'user' ? 'user' : 'assistant', heads.has(m.id))}
                    <div class="msg {m.role}">
                      {#if m.html}
                        <div class="bubble card {m.role === 'user' ? 'preset-tonal-primary' : 'preset-tonal-surface'}">
                          <Prose html={m.html} compact restore={false} />
                        </div>
                      {/if}
                      {#if m.role === 'user' && m.data?.comments?.length}
                        <div class="sent-c">
                          {#each m.data.comments as c, i (i)}
                            <div class="sc card preset-tonal-surface">
                              <p class="sh"><MessageSquareQuoteIcon size={13} /> {c.on === 'spec' ? t('On the spec') : c.on === 'summary' ? t('On the agreement') : c.on === 'map' ? (c.quote ? t('On a thread of the map') : t('On the map')) : c.on.startsWith('doc:') ? t('On the specification') : t('On the README')}</p>
                              {#if c.quote}<Quote text={c.quote} lines={3} />{/if}
                              <p class="sn">{c.note}</p>
                            </div>
                          {/each}
                        </div>
                      {/if}
                      {#if m.role === 'user' && (m.data?.files?.length || m.data?.refs?.length)}
                        <div class="att">
                          {#each m.data?.refs ?? [] as r, i (`${i}:${r.kind}:${r.id}:${r.path ?? ''}`)}
                            <span class="chip ref" title={r.sub ?? ''}>{refIcon[r.kind]} {r.kind === 'file' ? (r.path?.split('/').pop() ?? r.label) : r.label}</span>
                          {/each}
                          {#each m.data?.files ?? [] as f (f.id)}
                            {#if f.kind === 'image'}
                              <a class="thumb" href={fileSrc(f.id, f.file)} target="_blank" rel="noreferrer" title={f.name}>
                                <img src={fileSrc(f.id, f.file)} alt={f.name} loading="lazy" />
                              </a>
                            {:else}
                              <div class="voice card preset-outlined-surface-200-800">
                                <span class="v-name">🎙 {f.name}</span>
                                <audio controls preload="none" src={fileSrc(f.id, f.file)}></audio>
                                {#if f.transcript}
                                  <details><summary>{t('What was understood')}</summary><p>{f.transcript}</p></details>
                                {/if}
                              </div>
                            {/if}
                          {/each}
                        </div>
                      {/if}
                      {#each m.data?.tool_calls ?? [] as c (c.id)}
                        {#if c.function.name === 'ask_user'}
                          {@const qs = (args(c).questions ?? []) as Question[]}
                          {@const isOpen = c.id === openAsk?.id}
                          {@const past = isOpen ? {} : chosen(c.id)}
                          <div class="ask" class:past={!isOpen}>
                            {#if qs[0]?.round}
                              <p class="round">{t('Round {n}', { n: qs[0].round })} · {qs.length === 1 ? t('1 decision') : t('{n} decisions', { n: qs.length })}{isOpen ? '' : ` · ${t('answered')}`}</p>
                            {/if}
                            {#each qs as q (q.id)}
                              {@const sug = suggestedOf(q)}
                              <div class="q card preset-outlined-surface-200-800">
                                <p class="qt"><span class="qid">{q.id}</span>{q.title}</p>
                                {#if q.depends_on?.length}<p class="dep">{t('Opened by {ids}', { ids: q.depends_on.join(', ') })}</p>{/if}
                                {#if q.body}
                                  <!-- The body is markdown: it may carry a diagram. -->
                                  {#if m.data?.q_html?.[q.id]}<div class="qb"><Prose html={m.data.q_html[q.id]} compact restore={false} /></div>
                                  {:else}<p class="qb">{q.body}</p>{/if}
                                {/if}
                                <div class="choices">
                                  {#each q.choices ?? [] as ch (ch)}
                                    {@const on = isOpen ? picks[q.id] === ch : past[q.id] === ch}
                                    <button class="choice" class:on class:sug={ch === sug} disabled={!isOpen || thinking}
                                      aria-pressed={on} onclick={() => (picks[q.id] = picks[q.id] === ch ? '' : ch)}>
                                      <span class="radio" aria-hidden="true"></span>
                                      <span class="ch">{ch}</span>
                                      {#if ch === sug}<span class="sug-tag">★ {t('suggested')}</span>{/if}
                                    </button>
                                  {/each}
                                </div>
                                {#if q.recommendation}<p class="rec"><b>{t('Why:')}</b> {q.recommendation}</p>{/if}
                              </div>
                            {/each}
                            {#if isOpen}
                              <div class="ask-foot">
                                <span class="faint">{t('The suggested ones are already picked; change the ones you disagree with. What you type below goes with your answers.')}</span>
                                <button class="btn preset-filled-primary-500" disabled={thinking || !Object.values(picks).some(Boolean)}
                                  onclick={() => answer(qs)}>{t('Send answers')}</button>
                              </div>
                            {/if}
                          </div>
                        {:else}
                          {@const proposes = c.function.name === 'plan_propose' || c.function.name === 'spec_propose'}
                          <span class="step" class:bad={failed.has(c.id)} class:plan={proposes}>
                            {proposes ? '🗂' : '👀'} {said(c)}{failed.has(c.id) ? ` — ${t('could not')}` : ''}
                          </span>
                        {/if}
                      {/each}
                    </div>
                    </div>
                  {/if}
                {/each}
                {#if thinking}
                  <div class="turn assistant" class:cont={lastRole === 'assistant'}>
                    {@render who('assistant', lastRole !== 'assistant')}
                    <div class="msg assistant"><span class="step think"><Loading compact label={t('Thinking')} /> {t('Thinking…')}</span></div>
                  </div>
                {:else if detail?.session.status === 'failed'}
                  <div class="card preset-tonal-error p-3 err" role="alert">
                    {detail?.session.error || t('The turn failed.')} {t('Write again to retry.')}
                  </div>
                {/if}
              {/if}
            </div>
          </div>
        {/if}

        <div class="c-wrap" {@attach clearHud}>
          <GrillComposer bind:this={composer} {team} disabled={!configured} busy={thinking} hint={!showPanel}
            placeholder={current ? t('Answer, correct or ask for a change…') : mode === 'spec'
              ? t('Which task you want to specify (or attach your notes)…')
              : mode === 'plan' ? t('This week the order-ticket client comes in and…') : t('Ask it something about your work…')}
            onsend={send}>
            {#snippet actions()}
              {#if drafts.length}
                <span class="c-chip" title={t('Your comments go with your next message')}><MessageSquareQuoteIcon size={14} /> {drafts.length}</span>
              {/if}
              {#if hasWork}
                <button type="button" class="btn btn-sm preset-tonal-surface work-toggle" aria-expanded={showPanel}
                  title={showPanel ? t('Hide it') : t('Show it')} onclick={() => (panelOpen = !panelOpen)}>
                  {#if sessionMode === 'spec'}<FileTextIcon size={15} /> Spec{:else}<MapIcon size={15} /> {t('Proposal')}
                    <span class="count">{lanes.length}</span>{/if}
                </button>
              {/if}
            {/snippet}
          </GrillComposer>
        </div>
        {#if msg}<p class="gm-err" role="alert">{msg}</p>{/if}
      </div>
    </section>

    <!-- Proposal: the right panel -->
    {#if showPanel}
      <div class="board-col" class:resizing class:sized={panelW > 0} bind:this={col}
        style:--panel-w={panelW ? `${panelW}px` : null} transition:fly={{ x: 48, duration: 180 }}>
      <!-- Adjustable separator (ARIA Window Splitter pattern), with the house hand. -->
      <!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_noninteractive_element_interactions -->
      <div class="edge" data-cursor={resizing ? 'grabbing' : 'resize'} role="separator" tabindex="0"
        aria-label={t('Panel width')} aria-orientation="vertical" aria-valuemin={PANEL_MIN}
        aria-valuenow={panelW || undefined}
        onpointerdown={edgeDown} onpointermove={edgeMove} onpointerup={edgeUp} onpointercancel={edgeUp}
        onlostpointercapture={() => (resizing = false)} onkeydown={edgeKeys}
        ondblclick={() => { panelW = 0; savePanel(); }}></div>
      <aside class="board" class:fill={sessionMode === 'plan' && tab === 'map' && lanes.length > 0} aria-label={t('Proposal')} style:--head-h="{bheadH}px" onscroll={mergeBar}
        bind:clientHeight={boardH} style:--editor-h="{Math.max(280, boardH - bheadH - barH - 28)}px">
        {#if sessionMode === 'spec' && detail?.spec}
          <!-- Null-safe: on a session change `detail` empties while the spec
               editor is still unmounting, and its cleanup reads `sp.markdown`
               again. -->
          {@const sp = detail?.spec ?? NO_SPEC}
          <header class="bhead" bind:offsetHeight={bheadH} bind:this={headEl}>
           <div class="brow">
            <h3>Spec</h3>
            <!-- A fixed spacer pushes everything right: with auto margins that
                 change while merging, the tabs jumped to the centre as they left. -->
            <span class="brow-grow" aria-hidden="true"></span>
            {#if merged}{@render docSeg(!!(sp.thread && sp.before !== undefined))}{/if}
            <button class="btn btn-sm preset-filled-primary-500" disabled={thinking || bubbling || sp.applied}
              title={sp.applied ? t('Already in Bubble') : t('Write it in Bubble')} onclick={() => (bubbleOpen = true)}>🫧 {t('Bubble it')}</button>
            <button class="panel-close" aria-label={t('Hide the spec')} title={t('Hide the spec')} onclick={() => (panelOpen = false)}>
              <PanelRightCloseIcon size={18} />
            </button>
           </div>
          </header>
          {#if sp.applied}
            <div class="report"><span class="ok-dot" aria-hidden="true">✓</span>
              {t('In Bubble')}{#if sp.url}: <a href={sp.url} onclick={(e) => goto(e, sp.url!)}>{sp.where}</a>{/if}. {t('What you ask for now will be changes to that thread.')}
            </div>
          {/if}
          {#if sp.summary_html}<div class="summary card preset-tonal-surface"><Prose html={sp.summary_html} compact restore={false} /></div>{/if}
          <h2 class="spec-title">{sp.title}</h2>
          <!-- The spec is a document: rendered, editable by hand (markdown, with
               autosave) and, if it goes to an existing thread, its changes. The
               same editor as threads and the wiki. -->
          {#if !sp.applied}{@render tray('spec')}{/if}
          <div class="spec-doc" bind:this={docBox}>
            {#key current}
              <CommentLayer bind:this={layers.spec} onfound={setFound('spec')} comments={pendingOn('spec')} onadd={(c) => addComment('spec', c)}
                marks={marks.spec ?? []} onseen={(k) => markSeen('spec', k)}
                onupdate={updateComment} onremove={removeComment}>
                <DocEditor bind:this={doc} onmode={(m) => { docMode = m; requestAnimationFrame(mergeBar); }}
                  markdown={sp.markdown} html={sp.html} onsave={saveSpec} diffWindow={false}
                  scrollKey={`grillme-spec-${current}`}
                  ondiff={sp.thread && sp.before !== undefined
                    ? async () => ({ before: sp.before ?? '', after: sp.after ?? '', diff: sp.before === sp.after ? '' : 'changes' })
                    : undefined} />
              </CommentLayer>
            {/key}
          </div>
        {:else}
        <header class="bhead" bind:offsetHeight={bheadH} bind:this={headEl}>
         <div class="brow">
          <h3>{t('Proposal')}</h3>
          <span class="brow-grow" aria-hidden="true"></span>
          {#if merged}{@render docSeg(false)}{/if}
          {#if lanes.length || newProjects.length || wikiDocs.length}
            <button class="btn btn-sm preset-filled-primary-500" disabled={thinking || bubbling || nothing}
              title={nothing ? t('Everything is already in Bubble') : t('Create this structure in Bubble')}
              onclick={() => (bubbleOpen = true)}>🫧 {t('Bubble it')}</button>
          {/if}
          <button class="panel-close" aria-label={t('Hide the proposal')} title={t('Hide the proposal')}
            onclick={() => (panelOpen = false)}>
            <PanelRightCloseIcon size={18} />
          </button>
         </div>
          <!-- Several artifacts, one per tab: the plan (the agreement and its map)
               and each new project with its README. With only one, no tabs. -->
          {#if ptabs.length > 1}
            <div class="ptabs" role="tablist" aria-label={t('What to see of the proposal')}>
              {#each ptabs as pt (pt.k)}
                {@const n = pt.on ? pendingOn(pt.on).length : 0}
                <button role="tab" class="ptab" class:on={tab === pt.k} aria-selected={tab === pt.k}
                  title={pt.icon === 'board' ? t('New project: {name}', { name: pt.label }) : pt.label}
                  onclick={() => { ptab = pt.k; node = null; requestAnimationFrame(mergeBar); }}>
                  <Icon of={pt.icon} size="1.15rem" tint />
                  <span class="pt-l">{pt.label}</span>
                  {#if n}<span class="pt-n" title={t('comments not sent yet')}>{n}</span>{/if}
                </button>
              {/each}
            </div>
          {/if}
        </header>

      {#if report.all.length}
        <div class="report">
          <span class="ok-dot" aria-hidden="true">✓</span>
          <span>{t('Bubbled:')}</span>
          {#each report.parts as [n, one, many] (one)}<span class="stat"><b>{n}</b> {n === 1 ? one : many}</span>{/each}
          <details class="more">
            <summary>{t('detail')}</summary>
            <ul>
              {#each report.all as l, i (i)}
                <li class={l.did}>
                  <b>{kind[l.kind]}</b> {did[l.did]}{#if l.name}: {#if l.url}<a href={l.url} onclick={(e) => goto(e, l.url!)}>{l.name}</a>{:else}{l.name}{/if}{/if}
                  {#if l.note}<span class="faint"> — {l.note}</span>{/if}
                </li>
              {/each}
            </ul>
          </details>
        </div>
        {#if report.problems.length}
          <ul class="problems">
            {#each report.problems as l, i (i)}
              <li class={l.did}>⚠ <b>{kind[l.kind]}</b> {did[l.did]}{#if l.name}: {l.name}{/if}{#if l.note} — {l.note}{/if}</li>
            {/each}
          </ul>
        {/if}
      {/if}

      {#if !lanes.length && !newProjects.length && !wikiDocs.length}
        <div class="empty">
          <div class="ghost" aria-hidden="true">
            <span></span><span></span><span></span>
          </div>
          <p class="faint">
            {current ? t('No proposal yet: the AI leaves it here as soon as it has enough.') : t('The proposal shows up here: one lane per area, one column per step.')}
          </p>
        </div>
      {:else}
        <!-- A new project first: it is the proposal's biggest decision. Its
             README is a document like the summary —rendered, editable by hand and
             commentable— until it is bubbled; after that it belongs to the project. -->
        <!-- A wiki page: the project's specification. Written when bubbling, and
             broken down into the map when the person asks. -->
        {#each wikiDocs.filter((d) => tab === `d:${d.key}`) as d (d.key)}
          {@const on = `doc:${d.key}` as const}
          {@const at = detail?.doc_links?.[d.key]}
          <section class="np" aria-label={t('Wiki page {title}', { title: d.title })}>
            <header class="np-head">
              <span class="np-tag"><Icon of="book" size="1.05em" tint /> {t('Specification · wiki')}</span>
              <span class="np-where" title="{whereOf(d.project)} › {d.path}">{whereOf(d.project)} › {d.path}</span>
              {#if at}<a class="stat ok" href={at} onclick={(e) => goto(e, at)}>✓ {t('in the wiki')}</a>{/if}
              <button class="btn btn-sm preset-tonal-primary ml-auto" disabled={thinking}
                title={t('Ask the AI to split it into modules, threads and their sequence')} onclick={() => decompose(d)}>
                <MapIcon size={15} /> {t('Break down into map')}
              </button>
            </header>
            {#if at}
              <div class="readme-doc done"><Prose html={detail?.doc_html?.[d.key] ?? ''} restore={false} /></div>
              <p class="tip">{t('Already in the wiki: it is edited there.')}</p>
            {:else}
              {@render tray(on)}
              <div class="readme-doc" bind:this={docBox}>
                {#key `${current}:doc:${d.key}`}
                  <CommentLayer bind:this={layers[on]} onfound={setFound(on)} comments={pendingOn(on)} onadd={(c) => addComment(on, c)}
                    marks={marks[on] ?? []} onseen={(k) => markSeen(on, k)}
                    onupdate={updateComment} onremove={removeComment}>
                    <DocEditor bind:this={doc} onmode={(m) => { docMode = m; requestAnimationFrame(mergeBar); }}
                      markdown={d.markdown} html={detail?.doc_html?.[d.key] ?? ''}
                      onsave={(md) => saveDoc(d.key, md)} scrollKey={`grillme-doc-${current}-${d.key}`} />
                  </CommentLayer>
                {/key}
              </div>
            {/if}
          </section>
        {/each}

        {#each newProjects.filter((p) => tab === `p:${p.key}`) as pr (pr.key)}
          {@const on = `readme:${pr.key}` as const}
          {@const made = detail?.project_links?.[pr.key]}
          {@const written = !!detail?.bubbled.readmes?.[pr.key]}
          <section class="np" aria-label={t('New project {name}', { name: pr.name })}>
            <header class="np-head">
              <span class="np-tag">＋ {t('Project to create')}</span>
              <h3>{pr.name}</h3>
              {#if made}<a class="stat ok" href={made} onclick={(e) => goto(e, made)}>✓ {t('in Bubble')}</a>{/if}
            </header>
            {#if pr.why}<p class="np-why">{pr.why}</p>{/if}
            {#if written}
              <div class="readme-doc done"><Prose html={detail?.readme_html?.[pr.key] ?? ''} restore={false} /></div>
              <p class="tip">{t('Already the project README: it is edited there.')}</p>
            {:else}
              {@render tray(on)}
              <div class="readme-doc" bind:this={docBox}>
                {#key `${current}:${pr.key}`}
                  <CommentLayer bind:this={layers[on]} onfound={setFound(on)} comments={pendingOn(on)} onadd={(c) => addComment(on, c)}
                    marks={marks[on] ?? []} onseen={(k) => markSeen(on, k)}
                    onupdate={updateComment} onremove={removeComment}>
                    <DocEditor bind:this={doc} onmode={(m) => { docMode = m; requestAnimationFrame(mergeBar); }}
                      markdown={pr.readme ?? ''} html={detail?.readme_html?.[pr.key] ?? ''}
                      onsave={(md) => saveReadme(pr.key, md)} scrollKey={`grillme-readme-${current}-${pr.key}`} />
                  </CommentLayer>
                {/key}
              </div>
            {/if}
          </section>
        {/each}

        {#if tab === 'summary'}
        <!-- The agreement is a document, like the spec: rendered and editable by hand. -->
        {@render tray('summary')}
        <div class="plan-doc" bind:this={docBox}>
          {#key current}
            <CommentLayer bind:this={layers.summary} onfound={setFound('summary')} comments={pendingOn('summary')} onadd={(c) => addComment('summary', c)}
              marks={marks.summary ?? []} onseen={(k) => markSeen('summary', k)}
              onupdate={updateComment} onremove={removeComment}>
              <DocEditor bind:this={doc} onmode={(m) => { docMode = m; requestAnimationFrame(mergeBar); }}
                markdown={board.summary ?? ''} html={detail?.summary_html ?? ''} onsave={saveSummary}
                scrollKey={`grillme-plan-${current}`} />
            </CommentLayer>
          {/key}
        </div>
        {/if}

        {#if tab === 'map' && lanes.length}
          <!-- The map is the sequence canvas, read-only: one node per thread with
               its title; the detail, on click. -->
          {@render tray('map')}
          <div class="map-canvas">
            <button class="map-comment btn btn-sm preset-filled-surface-50-950" onclick={() => (mapAll = true)}>
              <MessageSquareQuoteIcon size={15} /> {t('Comment on the map')}
            </button>
            {#key current}
              <SequenceCanvas threads={mapNodes.ordered} unordered={mapNodes.loose} readonly plain store="grillme"
                what="hilos" title={`🗺 ${t('Map')}`} onopen={(x) => { node = x.id; mapNote = ''; }} />
            {/key}
            {#if picked}
              {@const it = picked.it}
              {@const b = picked.box}
              <!-- A node's detail: a centred modal, with its backdrop. -->
              <Dialog open onOpenChange={(e: { open: boolean }) => { if (!e.open) node = null; }}>
                <Portal>
                  <Dialog.Backdrop class="scrim" style="z-index: 55" />
                  <Dialog.Positioner class="fixed inset-0 flex items-center justify-center p-4" style="z-index: 56">
                    <Dialog.Content class="card bg-surface-100-900 shadow-xl node-card">
                <header class="nc-head">
                  <span class="nc-step">{it.step && ordered ? t('Step {n}', { n: it.step }) : t('Unordered')}</span>
                  <PriorityBadge value={it.priority || prio(b)} />
                  <Dialog.CloseTrigger class="nc-x ml-auto" aria-label={t('Close the detail')}><XIcon size={16} /></Dialog.CloseTrigger>
                </header>
                <Dialog.Title class="nc-title">
                  {#if detail?.links[it.key]}<a href={detail.links[it.key]} onclick={(e) => goto(e, detail?.links[it.key] ?? '')}>{it.title || name(it.thread)}</a>
                  {:else}{it.title || name(it.thread)}{/if}
                </Dialog.Title>
                <p class="nc-where">
                  {#if b.project.id}{name(b.project.id) || t('project')}{:else}<span class="nc-new">＋ {b.project.key ? projName(b.project.key) : b.project.name}</span>{/if}
                  · {#if b.bubble}{name(b.bubble) || b.title}{:else}<span class="nc-new">＋ {b.title}</span>{/if}
                  {#if it.thread}· {t('thread that already exists')}{/if}
                </p>
                {#if it.why}<p class="nc-why">{it.why}</p>{/if}
                {#if it.next}<p class="nc-next"><b>{t('Next:')}</b> {it.next}</p>{/if}
                {#if it.steps?.length}
                  <ul class="nc-steps">{#each it.steps as st, i (i)}<li>{st}</li>{/each}</ul>
                {/if}
                {#if b.why}<p class="nc-area"><b>{b.title}:</b> {b.why}</p>{/if}
                <!-- Commenting this thread to the AI: it goes to the map's tray. -->
                <section class="nc-comments">
                  {#each drafts.filter((c) => c.on === 'map' && c.ref === it.key) as c (c.id)}
                    <div class="nc-said">
                      <MessageSquareQuoteIcon size={14} /><span>{c.note}</span>
                      <button class="nc-x" aria-label={t('Delete the comment')} onclick={() => removeComment(c.id)}><XIcon size={14} /></button>
                    </div>
                  {/each}
                  <textarea class="nc-note" rows="2" bind:value={mapNote} placeholder={t('Comment for the AI on this thread…')}
                    onkeydown={(e) => { if (e.key === 'Enter' && (e.metaKey || e.ctrlKey) && mapNote.trim()) { e.preventDefault(); commentNode(it, b.title, mapNote); mapNote = ''; } }}></textarea>
                  <div class="nc-row">
                    <span class="faint">{t('Sent with the other comments · ⌘↵')}</span>
                    <button class="btn btn-sm preset-filled-primary-500 ml-auto" disabled={!mapNote.trim()}
                      onclick={() => { commentNode(it, b.title, mapNote); mapNote = ''; }}>{t('Comment')}</button>
                  </div>
                </section>
                    </Dialog.Content>
                  </Dialog.Positioner>
                </Portal>
              </Dialog>
            {/if}
            {#if mapAll}
              <Dialog open onOpenChange={(e: { open: boolean }) => { if (!e.open) mapAll = false; }}>
                <Portal>
                  <Dialog.Backdrop class="scrim" style="z-index: 55" />
                  <Dialog.Positioner class="fixed inset-0 flex items-center justify-center p-4" style="z-index: 56">
                    <Dialog.Content class="card bg-surface-100-900 shadow-xl node-card">
                      <header class="nc-head">
                        <Dialog.Title class="nc-title">{t('Comment on the map')}</Dialog.Title>
                        <Dialog.CloseTrigger class="nc-x ml-auto" aria-label={t('Close')}><XIcon size={16} /></Dialog.CloseTrigger>
                      </header>
                      <p class="nc-where">{t('On the whole plan: the order, what is missing, what is extra. For a thread, open its node.')}</p>
                      <section class="nc-comments">
                        {#each drafts.filter((c) => c.on === 'map' && !c.ref) as c (c.id)}
                          <div class="nc-said">
                            <MessageSquareQuoteIcon size={14} /><span>{c.note}</span>
                            <button class="nc-x" aria-label={t('Delete the comment')} onclick={() => removeComment(c.id)}><XIcon size={14} /></button>
                          </div>
                        {/each}
                        <textarea class="nc-note" rows="3" bind:value={mapNote} placeholder={t('Comment for the AI on the map…')}
                          onkeydown={(e) => { if (e.key === 'Enter' && (e.metaKey || e.ctrlKey) && mapNote.trim()) { e.preventDefault(); commentMap(mapNote); mapNote = ''; } }}></textarea>
                        <div class="nc-row">
                          <span class="faint">{t('Sent with the other comments · ⌘↵')}</span>
                          <button class="btn btn-sm preset-filled-primary-500 ml-auto" disabled={!mapNote.trim()}
                            onclick={() => { commentMap(mapNote); mapNote = ''; }}>{t('Comment')}</button>
                        </div>
                      </section>
                    </Dialog.Content>
                  </Dialog.Positioner>
                </Portal>
              </Dialog>
            {/if}
          </div>
        {/if}
      {/if}
        {/if}
      </aside>
      </div>
    {/if}
  </div>
</div>


<BubbleModal open={bubbleOpen} items={bubbleItems} run={runBubble} onclose={() => (bubbleOpen = false)}
  title={sessionMode === 'spec' ? t('Shall we write it in Bubble?') : t('Shall we bubble it?')} />

<style>
  .gm {
    flex: 1;
    display: flex;
    width: 100%;
    height: 100%;
    min-height: 0;
  }
  .faint { color: var(--faint); font-size: 0.82rem; margin: 0; }

  /* ---- the sessions column (the rules of the Settings one) ---- */
  .gm :global(.gm-nav) { flex: none; height: 100%; display: flex; flex-direction: column; overflow: hidden; border-right: 1px solid var(--line); background: transparent; }
  .gm :global(.gm-nav [data-part='content'][data-layout='sidebar']) { flex: 1 1 auto; min-height: 0; display: flex; flex-direction: column; align-items: stretch; gap: 0.75rem; width: 15rem; }
  .gm :global(.gm-nav [data-part='group']) { align-items: stretch; min-width: 0; }
  .gm :global(.gm-nav[data-layout='rail'] .sess) { display: flex; flex-direction: column; align-items: center; gap: 0.6rem; }
  /* As a rail the list starts at the top, next to the button that opens it. */
  .gm :global(.gm-nav[data-layout='rail'] [data-part='menu']) { justify-content: flex-start; }
  .gm :global(.gm-nav .sess) {
    flex: 1 1 auto; min-height: 0; overflow-y: auto;
    width: auto; margin-inline: -1rem; padding-inline: 1rem 1.25rem;
    scrollbar-width: thin;
    scrollbar-color: color-mix(in oklab, var(--muted) 35%, transparent) transparent;
  }
  .gm :global(.gm-nav[data-layout='rail'] .sess) { scrollbar-width: none; }
  .side-title { font-size: 0.7rem; font-weight: 800; letter-spacing: 0.09em; text-transform: uppercase; color: var(--faint); }
  .row { position: relative; display: flex; align-items: center; width: 100%; }
  .row.on .ses { background: var(--hover); box-shadow: inset 0 0 0 1px var(--line); }
  .ses { flex: 1; min-width: 0; text-align: left; }
  .ses-text { display: flex; flex-direction: column; min-width: 0; gap: 1px; }
  .ses-text .t { font-size: 0.85rem; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .ses-text .meta { font-size: 0.7rem; color: var(--faint); }
  .row.on .ses-text .t { font-weight: 600; }
  .mark {
    flex: none; display: grid; place-content: center; width: 24px; height: 24px; border-radius: 8px;
    background: var(--hover); color: var(--muted); font-size: 0.72rem; font-weight: 700;
  }
  .mark.plus { background: var(--color-primary-500); color: white; }
  .mark.think { box-shadow: 0 0 0 2px var(--color-primary-500); animation: pulse 1.2s infinite; }
  .mark.bad { box-shadow: 0 0 0 2px var(--color-error-500); }
  .pad { padding: 0.25rem 0.5rem; }
  .del { position: absolute; right: 0.2rem; opacity: 0; padding: 0.3rem; color: var(--faint); border-radius: 6px; }
  .row:hover .del, .del:focus-visible { opacity: 1; background: var(--hover); }
  .del-ask { position: absolute; right: 0.2rem; display: flex; gap: 2px; }

  /* The stage: the chat, and to its right the proposal when there is work. Full
     height: nothing is reserved below for the HUD except where it really covers. */
  .stage { position: relative; flex: 1; min-width: 0; min-height: 0; display: flex; }

  /* ---- conversation: a centred column ---- */
  .chat { flex: 1 1 0; min-width: 0; min-height: 0; display: flex; justify-content: center; padding: 0 1.25rem; }
  .split .chat { flex: 1 1 0; min-width: 22rem; padding-right: 1rem; }
  .col {
    width: 100%; max-width: 60rem; min-height: 0;
    display: flex; flex-direction: column; gap: 0.5rem;
    padding-bottom: var(--hud-gap, 12px);
  }
  /* With no conversation, the greeting and the composer in the centre of the screen. */
  .chat.empty .col { justify-content: center; padding-bottom: 12vh; }
  .feed { flex: 1; min-height: 0; overflow-y: auto; display: flex; flex-direction: column; padding: 0.85rem 0.25rem 0.75rem 0; scrollbar-width: thin; }
  /* Messages stack from the bottom: the margin eats the gap above, and when
     they do not fit, the feed scrolls as usual. */
  .stack { margin-top: auto; display: flex; flex-direction: column; gap: 0.85rem; }
  .hello { margin-bottom: 1rem; }
  .hello h3 { margin: 0 0 0.4rem; font-size: 1.5rem; }
  .hello p { color: var(--muted); line-height: 1.5; }
  .warn { margin-top: 0.75rem; font-size: 0.88rem; }
  /* A turn: the avatar and what was said. The person on the right, the AI on the left. */
  .turn { display: flex; align-items: flex-start; gap: 0.55rem; }
  .turn.user { flex-direction: row-reverse; }
  .turn.cont { margin-top: -0.35rem; }
  .turn > .msg { flex: 1; min-width: 0; }
  .who {
    flex: none;
    width: 30px;
    height: 30px;
    display: grid;
    place-items: center;
    overflow: hidden;
    border-radius: 999px;
    background: var(--hover);
  }
  .who.none { background: none; }
  .who img { width: 100%; height: 100%; object-fit: cover; }
  .who .ini {
    width: 100%; height: 100%; display: grid; place-items: center;
    background: oklch(0.72 0.13 var(--hue)); color: oklch(0.22 0.05 var(--hue));
    font-size: 0.8rem; font-weight: 700;
  }
  .msg { display: flex; flex-direction: column; gap: 0.4rem; align-items: flex-start; }
  .msg.user { align-items: flex-end; }
  .bubble { padding: 0.6rem 0.85rem; max-width: 92%; border-radius: 14px; }
  /* The chat reads in sans at conversation size: Prose's serif is for
     documents, and at 0.86rem a long answer was tiring. */
  .bubble :global(.prose.compact),
  .qb :global(.prose.compact) { font-family: var(--sans); font-size: 1rem; line-height: 1.6; }
  .qb :global(.prose.compact) { font-size: 0.95rem; color: var(--muted); }
  .bubble :global(.mermaid-diagram),
  .qb :global(.mermaid-diagram) { margin: 0.6rem 0; padding: 0.75rem; box-shadow: none; }
  .msg.user .bubble { border-top-right-radius: 4px; }
  .msg.assistant .bubble { border-top-left-radius: 4px; }
  .step { font-size: 0.76rem; color: var(--faint); display: inline-flex; align-items: center; gap: 0.35rem; padding: 0.15rem 0.55rem; border-radius: 999px; background: var(--hover); }
  .step.plan { color: var(--color-primary-600); }
  .step.bad { color: var(--color-error-500); }
  .err { font-size: 0.86rem; }
  .gm-err { margin: 0; font-size: 0.82rem; color: var(--color-error-500); }

  /* The questionnaire: one card per question, large options. */
  .ask { width: 100%; display: flex; flex-direction: column; gap: 0.75rem; }
  .ask.past { opacity: 0.72; }
  .q { padding: 1rem 1.1rem; border-radius: 16px; display: flex; flex-direction: column; gap: 0.6rem; }
  .qt { margin: 0; font-size: 1.08rem; font-weight: 600; line-height: 1.35; display: flex; gap: 0.5rem; align-items: baseline; }
  .qid { flex: none; font-size: 0.72rem; font-weight: 800; padding: 0.1rem 0.45rem; border-radius: 6px; background: var(--hover); color: var(--muted); }
  .round { margin: 0; font-size: 0.72rem; font-weight: 800; letter-spacing: 0.06em; text-transform: uppercase; color: var(--faint); }
  .dep { margin: -0.35rem 0 0; font-size: 0.72rem; color: var(--faint); }
  .qb { margin: 0; font-size: 0.95rem; color: var(--muted); line-height: 1.5; white-space: pre-wrap; }
  div.qb { white-space: normal; }
  .choices { display: grid; grid-template-columns: repeat(auto-fill, minmax(12.5rem, 1fr)); gap: 0.5rem; }
  .choice {
    display: flex; align-items: center; gap: 0.6rem; text-align: left;
    min-height: 3rem; padding: 0.65rem 0.85rem; border-radius: 12px;
    border: 1.5px solid var(--line); background: var(--surface, transparent);
    font-size: 1rem; line-height: 1.3; transition: border-color 0.12s, background 0.12s;
  }
  .choice:hover:not(:disabled) { border-color: color-mix(in oklab, var(--color-primary-500) 55%, var(--line)); background: var(--hover); }
  .choice.sug { border-style: dashed; border-color: color-mix(in oklab, var(--color-primary-500) 60%, var(--line)); }
  .choice.on { border-style: solid; border-color: var(--color-primary-500); background: color-mix(in oklab, var(--color-primary-500) 14%, transparent); }
  .choice:disabled { cursor: default; }
  .radio { flex: none; width: 1.05rem; height: 1.05rem; border-radius: 50%; border: 2px solid var(--line); }
  .choice.on .radio { border-color: var(--color-primary-500); background: radial-gradient(circle, var(--color-primary-500) 45%, transparent 50%); }
  /* The text shrinks and, if «suggested» does not fit beside it, drops to its own line. */
  .choice { flex-wrap: wrap; }
  .ch { flex: 1 1 6rem; min-width: 0; overflow-wrap: anywhere; }
  .sug-tag { flex: none; margin-left: auto; font-size: 0.68rem; font-weight: 700; color: var(--color-primary-600); white-space: nowrap; }
  .rec { margin: 0; font-size: 0.92rem; color: var(--muted); padding: 0.5rem 0.7rem; border-radius: 10px; background: var(--hover); }
  .ask-foot { display: flex; align-items: center; gap: 0.75rem; justify-content: space-between; flex-wrap: wrap; }
  .c-wrap { flex: none; }
  .work-toggle { gap: 0.35rem; }
  .work-toggle[aria-expanded='true'] { background: color-mix(in oklab, var(--color-primary-500) 16%, transparent); }
  .count { font-size: 0.7rem; font-weight: 700; padding: 0 0.4rem; border-radius: 999px; background: var(--hover); }

  /* The right panel and its buttons (as in agents: close at the top right;
     once closed, open from the same spot). */
  .panel-reopen, .panel-close {
    display: grid; place-content: center; width: 32px; height: 32px; border-radius: 8px; color: var(--muted);
  }
  .panel-reopen:hover, .panel-close:hover { background: var(--hover); color: var(--text); }
  .panel-reopen { position: absolute; top: 0.75rem; right: 0.75rem; z-index: 2; }

  /* ---- the proposal: a map ---- */
  /* The panel column: by default a bit over half; dragged, whatever was chosen
     (never leaving the chat under 22rem). */
  .board-col { position: relative; flex: 0 0 auto; width: 58%; min-width: 0; min-height: 0; display: flex; }
  .board-col.sized { width: min(var(--panel-w), calc(100% - 22rem)); }
  .board-col.resizing { user-select: none; }
  /* Above the panel header, which reaches this edge. */
  .edge { position: absolute; top: 0; left: -4px; bottom: 0; width: 9px; z-index: 8; touch-action: none; }
  .edge::after { content: ''; position: absolute; left: 3px; top: 0; bottom: 0; width: 3px; border-radius: 3px; background: transparent; transition: background 0.15s; }
  .edge:hover::after, .edge:focus-visible::after, .resizing .edge::after { background: var(--accent, var(--color-primary-500)); }
  .edge:focus-visible { outline: none; }
  .board {
    flex: 1 1 0; min-width: 0; min-height: 0; overflow: auto;
    display: flex; flex-direction: column; gap: 0.85rem;
    /* At the top, inside what scrolls: content reaches the edge when scrolling
       up, with no fixed strip above. At the bottom, the last bit rises above the HUD. */
    padding: 0.85rem 0.75rem 5.5rem 1.25rem;
    border-left: 1px solid var(--line);
  }
  /* The panel is what scrolls. Without this, its children shrank to fit; the
     map —with overflow-x, which also makes it a vertical container— got
     clipped and the wheel had nowhere to go. */
  .board > * { flex-shrink: 0; }
  .bhead { display: flex; flex-direction: column; gap: 0.5rem; }
  .brow { display: flex; align-items: center; gap: 0.6rem; flex-wrap: wrap; }
  /* Pinned while scrolling: Bubblear and hiding the panel at the top, and the
     document bar below. The header also covers the panel's top padding, so
     what scrolls up does not peek above it. */
  .board > .bhead {
    /* Over the panel, not inside its scroll: absolute against the column, so it
       covers the full width —the scrollbar too, which a sticky cannot cover—
       and what scrolls up passes beneath, blurred. The panel leaves its height on top. */
    position: absolute; top: 0; left: 1px; right: 0; z-index: 7;
    padding: 0.85rem 1rem 0.55rem 1.25rem;
    background: color-mix(in oklab, var(--bg) 70%, transparent);
    backdrop-filter: blur(14px) saturate(1.2);
    -webkit-backdrop-filter: blur(14px) saturate(1.2);
    border-bottom: 1px solid color-mix(in oklab, var(--line) 60%, transparent);
  }
  .board:has(> .bhead) { padding-top: calc(var(--head-h, 0px) + 0.85rem); }
  /* While reading, the bar does not stay: it rises and merges into the header.
     While writing it stays, under it, since it holds the formatting; only its tabs merge. */
  .board :global(.doc-bar) { position: relative; top: auto; }
  /* Stuck under the header: the panel content starts 0.85rem below it, hence
     the negative top. With the same glass. */
  .board :global(.doc-bar.writing) {
    position: sticky; top: -0.85rem; z-index: 6;
    background: color-mix(in oklab, var(--bg) 70%, transparent);
    backdrop-filter: blur(14px) saturate(1.2);
    -webkit-backdrop-filter: blur(14px) saturate(1.2);
  }
  /* The markdown editor, full-bleed: edge to edge of the panel with the height
     left (--editor-h), without the bordered box threads have. The last bit can
     be scrolled above the HUD. */
  .board :global(.editors-wrap) { max-width: none; margin-inline: -1.25rem -0.75rem; }
  .board :global(.editors) { border: 0; border-top: 1px solid var(--line); border-radius: 0; background: transparent; }
  .board :global(.editors .cm-scroller) { padding-bottom: 5rem; }

  /* A new project of the proposal: its title card and its README. */
  .np { display: flex; flex-direction: column; gap: 0.5rem; }
  .np-head { display: flex; align-items: center; gap: 0.5rem; flex-wrap: wrap; }
  .np-head h3 { margin: 0; font-size: 1.15rem; }
  .np-tag {
    padding: 0.12rem 0.55rem; border-radius: 999px; font-size: 0.7rem; font-weight: 800;
    letter-spacing: 0.04em; text-transform: uppercase;
    color: var(--color-primary-600); background: color-mix(in oklab, var(--color-primary-500) 16%, transparent);
  }
  .np-where { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-size: 0.8rem; color: var(--muted); }
  .np-tag { display: inline-flex; align-items: center; gap: 0.3rem; }
  .np-why { margin: 0; color: var(--muted); font-size: 0.92rem; }
  .readme-doc { font-size: 0.95rem; }
  .readme-doc.done { opacity: 0.85; }
  .stat.new { color: var(--color-primary-600); background: color-mix(in oklab, var(--color-primary-500) 14%, transparent); }
  .board > .bhead .brow > .brow-grow { flex: 1 1 auto; min-width: 0; }
  .seg-mini { display: inline-flex; padding: 2px; border-radius: 999px; background: var(--hover); }
  .seg-mini button { padding: 0.2rem 0.65rem; border-radius: 999px; font-size: 0.76rem; color: var(--muted); }
  .seg-mini button.on { background: var(--surface-solid); color: var(--text); font-weight: 600; box-shadow: 0 1px 3px var(--shadow); }
  .seg-mini button:hover:not(.on) { color: var(--text); }
  .bhead h3 { margin: 0; font-size: 1rem; flex: none; }
  /* Always one line: if it wrapped in two when taking the document's tabs, its
     height would move the merge line and flicker. What does not fit, «…». */
  .board > .bhead .brow { flex-wrap: nowrap; }
  .board > .bhead .brow > :global(*) { flex: none; }
  .board > .bhead .stat { white-space: nowrap; text-overflow: ellipsis; overflow: hidden; }
  .board > .bhead .stats { flex-wrap: nowrap; }
  /* The artifact tabs, in the same glass. */
  .ptabs { display: flex; gap: 0.25rem; overflow-x: auto; scrollbar-width: none; margin-bottom: -0.55rem; }
  .ptab {
    display: inline-flex; align-items: center; gap: 0.35rem; max-width: 16rem;
    padding: 0.4rem 0.75rem 0.5rem; border-bottom: 2px solid transparent;
    font-size: 0.84rem; font-weight: 600; color: var(--muted); white-space: nowrap;
  }
  .ptab:hover { color: var(--text); }
  .ptab.on { color: var(--text); border-bottom-color: var(--color-primary-500); }
  .pt-l { overflow: hidden; text-overflow: ellipsis; }
  .np-plus { color: var(--color-primary-500); font-weight: 800; }
  .pt-n { padding: 0 0.4rem; border-radius: 999px; font-size: 0.7rem; background: color-mix(in oklab, var(--color-warning-500) 25%, transparent); }
  .stats, .report { display: flex; align-items: center; gap: 0.35rem; flex-wrap: wrap; }
  .stat { font-size: 0.74rem; padding: 0.12rem 0.55rem; border-radius: 999px; background: var(--hover); color: var(--muted); }
  .stat b { color: var(--text); }
  .stat.hot { background: color-mix(in oklab, var(--p1) 18%, transparent); }
  .stat.ok { color: var(--color-success-500); }
  .report { font-size: 0.82rem; color: var(--muted); }
  .ok-dot { display: grid; place-content: center; width: 1.3rem; height: 1.3rem; border-radius: 50%; background: var(--color-success-500); color: white; font-size: 0.75rem; }
  .more { display: inline-block; }
  .more[open] { flex-basis: 100%; }
  .more summary { display: inline; cursor: pointer; font-size: 0.76rem; color: var(--faint); list-style: none; }
  .more summary::-webkit-details-marker { display: none; }
  .more summary::after { content: ' ▾'; }
  .more ul { margin: 0.4rem 0 0; padding-left: 1.1rem; font-size: 0.8rem; display: flex; flex-direction: column; gap: 2px; }
  .problems { margin: 0; padding: 0.5rem 0.75rem; list-style: none; border-radius: 10px; font-size: 0.8rem; background: color-mix(in oklab, var(--color-warning-500) 12%, transparent); }
  .problems .failed { color: var(--color-error-500); }
  .summary { padding: 0.75rem 0.95rem; border-radius: 14px; font-size: 0.88rem; }

  .empty { margin-top: 2rem; display: flex; flex-direction: column; align-items: center; gap: 1rem; text-align: center; }
  .ghost { display: grid; grid-template-columns: repeat(3, 4.5rem); gap: 0.5rem; opacity: 0.5; }
  .ghost span { height: 3.5rem; border-radius: 10px; border: 1.5px dashed var(--line); }

  /* The map: the sequence canvas fills the rest of the panel, full-bleed. */
  .board.fill { padding-bottom: 0; overflow: hidden; }
  .map-canvas {
    position: relative; flex: 1 1 0 !important; min-height: 320px;
    margin: 0 -0.75rem 0 -1.25rem; border-top: 1px solid var(--line);
  }
  .map-canvas :global(.wrap) { height: 100%; }
  /* Commenting on the whole map: bottom left, away from the HUD. */
  .map-comment { position: absolute; left: 0.9rem; bottom: 0.9rem; z-index: 5; display: inline-flex; align-items: center; gap: 0.35rem;
    box-shadow: 0 6px 18px rgb(0 0 0 / 0.18); }
  .tq-all { font-size: 0.8rem; font-style: italic; color: var(--muted); }
  /* A node's detail, in a modal: it goes in a Portal, outside this component,
     so its styles are global (with their prefix). */
  :global(.node-card) {
    width: min(34rem, 100%); max-height: min(80dvh, 44rem); overflow-y: auto;
    display: flex; flex-direction: column; gap: 0.65rem;
    padding: 1.1rem 1.25rem; border-radius: 16px;
  }
  :global(.node-card .nc-head) { display: flex; align-items: center; gap: 0.45rem; }
  :global(.node-card .nc-step) { font-size: 0.72rem; font-weight: 800; letter-spacing: 0.05em; text-transform: uppercase; color: var(--faint); }
  :global(.node-card .nc-x) { display: grid; place-items: center; width: 1.8rem; height: 1.8rem; border-radius: 8px; color: var(--muted); }
  :global(.node-card .nc-x:hover) { background: var(--hover); color: var(--text); }
  :global(.node-card .nc-title) { margin: 0; font-size: 1.2rem; font-weight: 750; line-height: 1.3; }
  :global(.node-card .nc-title a) { color: var(--color-primary-600); }
  :global(.node-card .nc-where) { margin: 0; font-size: 0.82rem; color: var(--muted); }
  :global(.node-card .nc-new) { color: var(--color-primary-600); }
  :global(.node-card .nc-why), :global(.node-card .nc-next), :global(.node-card .nc-area) { margin: 0; font-size: 0.95rem; line-height: 1.5; }
  :global(.node-card .nc-area) { color: var(--muted); font-size: 0.86rem; }
  :global(.node-card .nc-comments) { display: flex; flex-direction: column; gap: 0.45rem; padding-top: 0.65rem; border-top: 1px solid var(--line); }
  :global(.node-card .nc-said) { display: flex; align-items: flex-start; gap: 0.4rem; font-size: 0.88rem; padding: 0.4rem 0.55rem; border-radius: 10px;
    background: color-mix(in oklab, var(--color-warning-500) 14%, transparent); }
  :global(.node-card .nc-said span) { flex: 1; white-space: pre-wrap; }
  :global(.node-card .nc-note) { width: 100%; resize: vertical; padding: 0.5rem 0.6rem; border: 1px solid var(--line); border-radius: 10px;
    background: var(--bg); color: var(--text); font: inherit; font-size: 0.92rem; }
  :global(.node-card .nc-note:focus) { outline: 2px solid var(--color-primary-500); outline-offset: -1px; }
  :global(.node-card .nc-row) { display: flex; align-items: center; gap: 0.5rem; font-size: 0.75rem; }
  :global(.node-card .nc-steps) { margin: 0; padding-left: 1.15rem; font-size: 0.92rem; display: flex; flex-direction: column; gap: 0.2rem; }


  /* The mode, before the first message. */
  .modes { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 0.6rem; margin: 1rem 0 0.75rem; text-align: left; }
  /* The icon in the corner, out of the flow: title and description stay
     centred in the card. */
  .mode {
    position: relative;
    display: flex; flex-direction: column; align-items: center; justify-content: center; gap: 0.25rem;
    min-height: 7.5rem; padding: 1rem 1rem 1rem; border-radius: 14px; text-align: center;
    border: 1.5px solid var(--line); background: var(--surface, transparent); transition: border-color 0.12s, background 0.12s;
  }
  .mode-ic { position: absolute; top: 0.75rem; left: 0.8rem; display: flex; }
  .mode:hover { border-color: color-mix(in oklab, var(--color-primary-500) 50%, var(--line)); }
  .mode.on { border-color: var(--color-primary-500); background: color-mix(in oklab, var(--color-primary-500) 10%, transparent); }
  .mode-ic { color: var(--color-primary-600); }
  .mode-t, .mode-w { padding-inline: 0.75rem; }
  .mode-t { font-weight: 700; font-size: 0.92rem; }
  .mode-w { font-size: 0.78rem; color: var(--muted); line-height: 1.35; }
  .mark.m-chat { color: var(--muted); }
  .mark.m-plan, .mark.m-spec { color: var(--color-primary-600); }

  /* What a message brought: citations, images and voice notes. */
  /* Comments: sent ones in the chat; pending ones in their tray. */
  .sent-c { display: flex; flex-direction: column; align-items: flex-end; gap: 0.35rem; max-width: 92%; }
  .sc { padding: 0.5rem 0.75rem; border-radius: 12px; max-width: 100%; }
  .sc { display: flex; flex-direction: column; gap: 0.35rem; }
  .sh { margin: 0; display: flex; gap: 0.3rem; align-items: center; font-size: 0.7rem; font-weight: 700;
    letter-spacing: 0.04em; text-transform: uppercase; color: var(--faint); }
  .sn { margin: 0; font-size: 0.95rem; line-height: 1.5; white-space: pre-wrap; }
  .c-chip { display: inline-flex; align-items: center; gap: 0.25rem; padding: 0.1rem 0.5rem; border-radius: 999px;
    font-size: 0.75rem; font-weight: 700; background: color-mix(in oklab, var(--color-warning-500) 22%, transparent); }
  .tray { padding: 0.65rem 0.8rem; border-radius: 14px; display: flex; flex-direction: column; gap: 0.45rem; }
  .tray-head { display: flex; align-items: center; gap: 0.4rem; flex-wrap: wrap; font-size: 0.88rem; }
  .tray ul { margin: 0; padding: 0; list-style: none; display: flex; flex-direction: column; gap: 0.25rem; max-height: 14rem; overflow-y: auto; }
  .tc { width: 100%; display: flex; flex-direction: column; gap: 0.25rem; padding: 0.35rem 0.5rem; border-radius: 8px; text-align: left; }
  .tc:hover:not(:disabled) { background: var(--hover); }
  .tc:disabled { cursor: default; }
  .tn { font-size: 0.86rem; display: -webkit-box; -webkit-line-clamp: 2; line-clamp: 2; -webkit-box-orient: vertical; overflow: hidden; }
  .gone { font-size: 0.7rem; color: var(--color-warning-600); }
  .tip { margin: 0; display: flex; align-items: center; gap: 0.35rem; font-size: 0.78rem; color: var(--faint); }
  .att { display: flex; flex-wrap: wrap; justify-content: flex-end; align-items: flex-start; gap: 0.4rem; max-width: 92%; }
  .chip.ref { color: var(--color-primary-600); background: color-mix(in oklab, var(--color-primary-500) 12%, transparent); font-size: 0.74rem; }
  .thumb img { display: block; width: 96px; height: 96px; object-fit: cover; border-radius: 12px; border: 1px solid var(--line); }
  .voice { display: flex; flex-direction: column; gap: 0.35rem; padding: 0.5rem 0.6rem; border-radius: 12px; min-width: 16rem; }
  .v-name { font-size: 0.78rem; color: var(--muted); }
  .voice audio { width: 100%; height: 32px; }
  .voice summary { cursor: pointer; font-size: 0.74rem; color: var(--faint); }
  .voice p { margin: 0.3rem 0 0; font-size: 0.82rem; line-height: 1.45; white-space: pre-wrap; }

  /* The spec. */
  .spec-title { margin: 0.25rem 0 0; font-size: 1.9rem; font-weight: 800; line-height: 1.15; }
  .spec-doc, .plan-doc { font-size: 0.95rem; }

  @keyframes pulse { 50% { opacity: 0.35; } }
  @media (prefers-reduced-motion: reduce) { .mark.think { animation: none; } }

  /* Narrow: the column goes as a rail, and the proposal replaces the chat. */
  @media (max-width: 960px) {
    .chat { padding: 0 0.75rem; }
    .split .chat { display: none; }
    .board-col, .board-col.sized { width: 100%; }
    .edge { display: none; }
    .board { padding-left: 0.75rem; border-left: 0; }
    .board > .bhead { left: 0; padding-left: 0.75rem; }
    .board :global(.editors-wrap) { margin-inline: -0.75rem; }
    .modes { grid-template-columns: 1fr; }
  }
</style>
