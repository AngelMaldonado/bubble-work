<script lang="ts">
  // Grill Me: planear con la IA de la instancia, en el planeador.
  //
  // El historial de sesiones (se guardan) en la columna de la casa —abierta o
  // en rail, con la misma preferencia que la de proyectos—, la conversación y la
  // propuesta como un MAPA: un carril por área, una columna por paso de la
  // secuencia. La IA corre en el servidor; esta pantalla manda el mensaje y se
  // entera de cada paso en vivo (`grillme_messages` y `grillme_sessions` tienen
  // regla de lectura: la dueña). Nada de la derecha existe en Bubble hasta
  // «Bubblear».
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

  let { team = '', lead = false }: { team?: string; /** lead global: puede configurar la IA */ lead?: boolean } = $props();

  let sessions = $state<GrillSession[]>([]);
  let configured = $state(true);
  let loaded = $state(false);
  let current = $state<string>('');
  let detail = $state<GrillDetail | null>(null);
  let msg = $state('');
  // El modo de la sesión que va a empezar. Sin elegir, se conversa.
  let mode = $state<GrillMode>('chat');
  const modes: { k: GrillMode; label: string; what: string }[] = [
    { k: 'chat', label: 'Solo chatear', what: 'Pregúntale lo que quieras de tu trabajo en Bubble.' },
    { k: 'plan', label: 'Planeación', what: 'Te interroga y propone áreas, prioridades y orden, en un mapa.' },
    { k: 'spec', label: 'Spec de tarea', what: 'De una idea, unas notas o un audio, al documento de su hilo.' },
  ];
  const modeOf = (s?: GrillSession | null) => s?.mode ?? 'plan';
  let composer = $state<ReturnType<typeof GrillComposer> | null>(null);
  let sending = $state(false);
  // El alto del encabezado del panel, que va fijo arriba: la barra del
  // documento (renderizado · markdown) se pega justo debajo.
  let bheadH = $state(0);
  // Como el título y el badge del roadmap: al subir, la barra del documento
  // (renderizado · markdown) se encoge y se desvanece al llegar al encabezado,
  // y el encabezado la recibe. Al volver a bajar, sale de nuevo.
  let headEl = $state<HTMLElement>();
  let docBox = $state<HTMLElement>();
  let doc = $state<ReturnType<typeof DocEditor> | null>(null);
  let docMode = $state<'read' | 'write' | 'diff'>('read');
  let merged = $state(false);
  // El alto que le queda al editor (markdown): el del panel, menos el
  // encabezado y la barra del documento.
  let boardH = $state(0);
  let barH = $state(42);
  const MERGE = 56; // cuánto antes del encabezado empieza a fundirse
  const still = typeof matchMedia === 'function' && matchMedia('(prefers-reduced-motion: reduce)').matches;
  function mergeBar() {
    const bar = docBox?.querySelector<HTMLElement>('.doc-bar');
    const seg = bar?.querySelector<HTMLElement>('.seg');
    if (!bar || !seg || !headEl || !docBox) { merged = false; return; }
    barH = bar.offsetHeight;
    const line = headEl.getBoundingClientRect().bottom;
    // Sin el transform que se le pone aquí mismo: medirlo movería la medida.
    const top = bar.getBoundingClientRect().top + seg.offsetTop;
    // Pegada bajo el encabezado (escribiendo) cuenta como llegada.
    const mp = Math.max(0, Math.min(1, 1 - (top - line - 10) / MERGE));
    seg.style.opacity = mp ? String(1 - mp) : '';
    seg.style.transform = mp && !still ? `translateY(${-mp * 14}px) scale(${1 - mp * 0.25})` : '';
    seg.style.transformOrigin = 'right center';
    seg.style.pointerEvents = mp > 0.6 ? 'none' : '';
    // Recibida mientras el documento sigue debajo del encabezado; si ya se fue
    // (el mapa del plan está abajo), no hay de qué vista hablar.
    merged = mp >= 1 && docBox.getBoundingClientRect().bottom > line + 48;
  }
  // También al cambiar lo que se ve (otra sesión, el panel, el alto del
  // encabezado), no sólo al hacer scroll.
  $effect(() => {
    void bheadH;
    void detail;
    void docBox;
    const f = requestAnimationFrame(mergeBar);
    return () => cancelAnimationFrame(f);
  });

  // ---- comentarios sobre lo propuesto, como en los artefactos de Antigravity --
  // Un borrador de la persona: vive en SU navegador hasta que se manda, y
  // entonces viaja con su mensaje (y queda en el historial).
  // `ref`: en el mapa, la key del hilo comentado (vacío = el mapa entero).
  type Pending = DraftComment & { on: GrillComment['on']; ref?: string };
  const COMMENTS = 'bubble.grill.comments.';
  let drafts = $state<Pending[]>([]);
  // Una capa por documento comentable (el spec, el resumen, cada README): con
  // qué citas sigue encontrando y para ir a un comentario desde la bandeja.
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
    } catch { /* sin memoria: el borrador dura lo que la pestaña */ }
  }
  const pendingOn = (on: Pending['on']) => drafts.filter((c) => c.on === on);
  function addComment(on: Pending['on'], c: DraftComment) { drafts = [...drafts, { ...c, on }]; keepPending(); }
  function updateComment(id: string, note: string) { drafts = drafts.map((c) => (c.id === id ? { ...c, note } : c)); keepPending(); }
  function removeComment(id: string) { drafts = drafts.filter((c) => c.id !== id); keepPending(); }
  // Lo que la IA cambió al atenderlos: al mandar se guarda cómo estaba el
  // documento; al terminar el turno se compara y lo distinto va en amarillo
  // hasta que la persona lo ve. Por bloques del HTML del servidor, sin pintar,
  // así no hace falta que el panel esté abierto.
  const MARKS = 'bubble.grill.marks.';
  let marks = $state<Partial<Record<string, string[]>>>({});
  /** Cómo estaba cada documento comentado al mandar, esperando que la IA termine. */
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
      // La forma de antes: un solo documento.
      waiting = w?.on ? { before: { [w.on]: w.before } } : (w ?? null);
    } catch { marks = {}; waiting = null; }
  }
  function keepMarks(id = current) {
    try {
      if (!id) return;
      if (waiting || Object.values(marks).some((x) => x?.length)) localStorage.setItem(MARKS + id, JSON.stringify({ marks, waiting }));
      else localStorage.removeItem(MARKS + id);
    } catch { /* sin memoria */ }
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

  // Comentar el mapa: un hilo desde su ficha, o el mapa entero.
  let mapNote = $state('');
  let mapAll = $state(false);
  function commentNode(it: { key: string; title?: string; thread?: string }, areaTitle: string, note: string) {
    const t = it.title || name(it.thread) || it.key;
    const quote = `«${t}» (hilo ${it.key}, área «${areaTitle}»)`;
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
  // El panel de la propuesta, a la derecha (como el del turno en agents): sale
  // cuando hay trabajo que mostrar, abierto de entrada en una pantalla ancha.
  // En una angosta reemplaza al chat, así que empieza cerrado.
  let panelOpen = $state(!narrow.on);
  let confirmDel = $state('');

  // La columna de sesiones: la convención de la casa (proyectos, Ajustes).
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
        try { last = localStorage.getItem(SESSION) ?? ''; } catch { /* sin memoria */ }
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
    try { localStorage.setItem(SESSION, id); } catch { /* sin memoria */ }
    await refresh(true);
  }

  function fresh() {
    current = '';
    detail = null;
    drafts = [];
    marks = {};
    waiting = null;
    mode = 'chat';
    try { localStorage.removeItem(SESSION); } catch { /* sin memoria */ }
  }

  let scroller = $state<HTMLElement | null>(null);
  async function refresh(scroll = false) {
    if (!current) return;
    const id = current;
    try {
      const d = await api.grillGet(id);
      if (id !== current) return; // otra sesión pedida mientras tanto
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

  // En vivo: cada paso del turno es una fila. Se relee la sesión entera (trae el
  // render del servidor) y no se arma a mano desde el evento.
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

  /** Manda un mensaje (con lo adjunto y lo citado). true si salió. */
  async function send(out: GrillOutgoing): Promise<boolean> {
    if (thinking) return false;
    sending = true;
    msg = '';
    try {
      if (!current) {
        const s = await api.grillCreate(team, mode, out);
        // El aviso en vivo de la sesión nueva puede haber releído la lista ya.
        sessions = [s, ...sessions.filter((x) => x.id !== s.id)];
        await open(s.id);
      } else {
        // Los comentarios pendientes van con el mensaje, sea el de la bandeja o
        // uno escrito en el composer.
        const sent = drafts.map(({ on, quote, shown, note }) => ({ on, quote: shown || quote, note }));
        const id = current;
        const ons = [...new Set(sent.map((c) => c.on))].filter((on) => on !== 'map'); // el mapa no es un documento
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

  // Imágenes y audios protegidos: se piden con un token de archivo, que se
  // renueva antes de vencer (como en Mi espacio).
  let fileToken = $state('');
  const renewToken = () => api.fileToken().then((t) => (fileToken = t.token)).catch(() => {});
  renewToken();
  const renew = setInterval(renewToken, 100_000);
  onDestroy(() => clearInterval(renew));
  const fileSrc = (id: string, file: string) =>
    `${api.fileUrl('grillme_files', id, encodeURIComponent(file))}?token=${encodeURIComponent(fileToken)}`;

  async function drop(id: string) {
    try {
      await api.grillDelete(id);
      try { localStorage.removeItem(COMMENTS + id); localStorage.removeItem(MARKS + id); } catch { /* sin memoria */ }
      sessions = sessions.filter((s) => s.id !== id);
      if (current === id) fresh();
    } catch (e) {
      msg = (e as Error).message;
    } finally {
      confirmDel = '';
    }
  }

  // ---- la conversación --------------------------------------------------------

  type Question = {
    id: string; title: string; body?: string; choices: string[]; recommendation?: string; suggested?: string;
    round?: number; depends_on?: string[];
  };
  const args = (c: GrillToolCall) => {
    try { return JSON.parse(c.function.arguments || '{}'); } catch { return {}; }
  };
  /** La opción que la IA recomienda. La dice en `suggested`; un modelo que no lo
   *  hizo suele redactar la recomendada como el «Sí, …» (lo pide el prompt). */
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
  /** Lo que hizo una tool, en una frase. */
  function said(c: GrillToolCall): string {
    const a = args(c);
    const p = a.project ? ` de ${a.project}` : '';
    switch (c.function.name) {
      case 'plan_propose': return 'Actualizó la propuesta';
      case 'spec_propose': return 'Actualizó el spec';
      case 'project_list': return 'Miró los proyectos';
      case 'project_board': return `Leyó el tablero${p}`;
      case 'document_search': return `Buscó «${a.query ?? ''}»${p}`;
      case 'document_read': return 'Leyó un documento';
      case 'document_list': return `Listó los documentos${p}`;
      case 'thread_get': return 'Leyó un hilo';
      case 'thread_history': return 'Leyó la historia de un hilo';
      case 'comment_list': return 'Leyó comentarios';
      case 'sequence_next': return 'Miró la secuencia';
      case 'objective_list': return 'Miró los objetivos';
      case 'people_list': return 'Miró quiénes son';
      case 'change_list': return 'Miró qué cambió';
      case 'team_list': return 'Miró los equipos';
      case 'inbox_list': return 'Miró el inbox';
      case 'inbox_read': return 'Leyó una idea';
      default: return c.function.name;
    }
  }

  const failed = $derived(
    new Set((detail?.messages ?? []).filter((m) => m.role === 'tool' && m.data?.failed).map((m) => m.data?.tool_call_id)),
  );
  // La ronda de preguntas que espera respuesta: la última, si nadie ha escrito después.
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
  // Las sugeridas llegan marcadas: contestar es cambiar lo que no compartes.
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
      const tag = picks[q.id] === suggestedOf(q) ? ' (la sugerida)' : '';
      return `- ${q.id} · ${q.title} → ${picks[q.id]}${tag}`;
    });
    const extra = composer?.text().trim();
    if (extra) lines.push('', extra);
    composer?.submit(lines.join('\n'));
  }
  /** Lo que se eligió en una ronda ya contestada: sale del mensaje que la
   *  contestó («- Q1 · … → opción»), que es el registro. */
  function chosen(askId: string): Record<string, string> {
    const ms = detail?.messages ?? [];
    const at = ms.findIndex((m) => m.data?.tool_calls?.some((c) => c.id === askId));
    const reply = ms.slice(at + 1).find((m) => m.role === 'user');
    const out: Record<string, string> = {};
    for (const line of (reply?.content ?? '').split('\n')) {
      const m = line.match(/^-?\s*(\S+) · .*? → (.*?)(?: \(la sugerida\))?$/);
      if (m) out[m[1]] = m[2];
    }
    return out;
  }
  const visible = (m: GrillMessage) =>
    m.role !== 'tool' && (m.html || m.data?.tool_calls?.length || m.data?.files?.length || m.data?.refs?.length || m.data?.comments?.length);
  // Quién habla: el avatar va en el primer mensaje de cada racha, no en cada
  // burbuja (la IA suele mandar texto y luego una ronda de preguntas).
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
  /** Lo que se lee de un spec cuando ya no hay sesión (ver el panel). */
  const NO_SPEC: GrillSpec = { title: '', html: '', markdown: '', manual: false, summary_html: '', applied: false, edits: 0 };
  const refIcon = { project: '🗂', bubble: '🫧', thread: '🧵', file: '📄' } as const;

  // ---- la propuesta: un mapa ------------------------------------------------------

  const lv = { high: 0, mid: 1, low: 2 } as Record<string, number>;
  /** impacto × urgencia, el mismo cuadro del servidor (lib/priority). */
  function prio(b: GrillBox): string {
    if (!b.impact || !b.urgency) return '';
    return priorityMap.rows[lv[b.impact]]?.[lv[b.urgency] + 1] ?? '';
  }
  const rank = (p: string) => (p ? Number(p.slice(1)) : 9);
  const board = $derived<GrillBoard>(detail?.board ?? { boxes: [] });
  const lanes = $derived([...(board.boxes ?? [])].sort((a, b) => rank(prio(a)) - rank(prio(b))));
  // Con la secuencia encendida en el equipo, los hilos van en su paso.
  const ordered = $derived(!!detail?.sequence);
  const name = (id?: string) => (id && detail?.names[id]) || '';

  // Hay trabajo que mostrar: una propuesta, o lo que ya se bubbleó.
  const sessionMode = $derived(detail ? modeOf(detail.session) : mode);
  const hasWork = $derived(
    sessionMode === 'spec' ? !!detail?.spec : sessionMode === 'plan' && (lanes.length > 0 || !!board.projects?.length || !!board.docs?.length || !!detail?.bubbled.log?.length),
  );
  const showPanel = $derived(hasWork && panelOpen);
  // La primera propuesta de una sesión abre el panel (en una pantalla ancha);
  // después, lo que la persona haya elegido se respeta.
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
  // Sin conversación todavía, el chat va centrado en la pantalla.
  const empty = $derived(!current || (!!detail && !detail.messages.length));

  // Los mensajes se desvanecen en el borde que todavía tiene algo detrás.
  const feedFade = edgeFade(28);

  // El HUD del planeador flota abajo a la derecha. El composer baja hasta el
  // borde, salvo que el HUD le quede encima: entonces sube lo justo.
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

  // Lo que crearía «Bubblear» ahora: lo que no se creó en una vuelta anterior.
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
  // «Bubblear», en su modal: lo que se va a crear, con los íconos de la casa, y
  // cómo le fue a cada cosa, del informe del servidor.
  let bubbleOpen = $state(false);
  const bubbleItems = $derived.by<BubbleItem[]>(() => {
    const b = detail?.bubbled;
    if (sessionMode === 'spec') {
      const sp = detail?.spec;
      if (!sp || sp.applied) return [];
      return [{ id: 'spec:doc', icon: sp.thread ? 'pencil' : 'thread', kind: sp.thread ? 'Cambios a un hilo' : 'Hilo nuevo',
        name: sp.title, note: sp.where }];
    }
    const out: BubbleItem[] = [];
    for (const pr of board.projects ?? []) {
      if (!b?.new_projects?.[pr.key]) out.push({ id: `project:${pr.key}`, icon: 'board', kind: 'Proyectos nuevos', name: pr.name, note: 'con su README · tú quedas como lead' });
    }
    for (const d of board.docs ?? []) {
      if (!b?.docs?.[d.key]) out.push({ id: `doc:${d.key}`, icon: 'book', kind: 'Páginas de la wiki', name: d.title, note: d.path });
    }
    for (const x of board.boxes ?? []) {
      if (!x.project.id && !x.project.key && x.project.name && !b?.projects?.[x.key]) {
        out.push({ id: `project:${x.key}`, icon: 'board', kind: 'Proyectos nuevos', name: x.project.name });
      }
      if (!x.bubble && !b?.bubbles?.[x.key]) {
        out.push({ id: `bubble:${x.key}`, icon: 'bubble', kind: 'Módulos', name: x.title,
          note: x.project.id ? name(x.project.id) : projName(x.project.key) || x.project.name });
      }
    }
    let steps = 0;
    for (const x of board.boxes ?? []) for (const it of x.items ?? []) {
      if (b?.threads?.[it.key]) continue;
      if (it.step) steps++;
      out.push(it.thread
        ? { id: `thread:${it.key}`, icon: 'link', kind: 'Hilos que se acomodan', name: it.title || name(it.thread), note: `ya existe · a «${x.title}»` }
        : { id: `thread:${it.key}`, icon: 'thread', kind: 'Hilos nuevos', name: it.title, note: `en «${x.title}»` });
    }
    if (steps && detail?.sequence && detail?.lead) {
      out.push({ id: 'sequence:all', icon: 'compass', kind: 'Secuencia', name: `${steps} hilo${steps === 1 ? '' : 's'} en la secuencia`, note: 'después de lo que el equipo ya tiene' });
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
        return { 'spec:doc': { ok: !!sp?.applied, url: sp?.url, note: sp?.applied ? '' : 'no se aplicó' } };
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
  // El informe, contado: una línea por clase, y lo que falló a la vista.
  const report = $derived.by(() => {
    const log = detail?.bubbled.log ?? [];
    const n = (kind: string, did: string) => log.filter((l) => l.kind === kind && l.did === did).length;
    return {
      parts: [
        [n('project', 'created'), 'proyecto', 'proyectos'],
        [n('bubble', 'created'), 'módulo', 'módulos'],
        [n('thread', 'created'), 'hilo nuevo', 'hilos nuevos'],
        [n('thread', 'linked'), 'hilo acomodado', 'hilos acomodados'],
        [n('sequence', 'set'), 'en la secuencia', 'en la secuencia'],
      ].filter(([k]) => (k as number) > 0) as [number, string, string][],
      problems: log.filter((l) => l.did === 'failed' || l.did === 'skipped'),
      all: log,
    };
  });
  const did: Record<string, string> = { created: 'creó', linked: 'acomodó', set: 'ordenó', written: 'escribió', skipped: 'no aplicó', failed: 'falló' };
  const kind: Record<string, string> = { project: 'proyecto', readme: 'README', doc: 'página de la wiki', bubble: 'módulo', thread: 'hilo', sequence: 'secuencia', priority: 'prioridad' };

  // Los proyectos nuevos de la propuesta, con su README.
  const newProjects = $derived(board.projects ?? []);
  // Las pestañas del panel cuando hay más de un artefacto.
  // Un artefacto por pestaña, con su ícono: el mapa (el lienzo), el acuerdo (el
  // resumen) y el README de cada proyecto nuevo.
  type PTab = { k: string; label: string; icon: 'map' | 'document' | 'board' | 'book'; on?: Pending['on'] };
  const wikiDocs = $derived(board.docs ?? []);
  const ptabs = $derived<PTab[]>([
    ...(lanes.length ? [{ k: 'map', label: 'Mapa', icon: 'map' as const, on: 'map' as const }] : []),
    ...wikiDocs.map((d) => ({ k: `d:${d.key}`, label: d.title, icon: 'book' as const, on: `doc:${d.key}` as const })),
    { k: 'summary', label: 'Acuerdo', icon: 'document', on: 'summary' },
    ...newProjects.map((p) => ({ k: `p:${p.key}`, label: p.name, icon: 'board' as const, on: `readme:${p.key}` as const })),
  ]);
  let ptab = $state('');
  const tab = $derived(ptabs.some((t) => t.k === ptab) ? ptab : (ptabs[0]?.k ?? 'summary'));

  // El mapa en el lienzo de la secuencia: un nodo por hilo de la propuesta.
  let node = $state<string | null>(null);
  const mapNodes = $derived.by(() => {
    const orderedNodes: SeqThread[] = [];
    const loose: SeqThread[] = [];
    for (const b of lanes) {
      const project = b.project.id ? name(b.project.id) || 'proyecto' : `＋ ${b.project.key ? projName(b.project.key) : b.project.name ?? ''}`;
      for (const it of b.items ?? []) {
        const t: SeqThread = {
          id: it.key, name: it.title || name(it.thread) || 'hilo', project, workspace: b.project.id,
          bubble: b.title, priority: it.priority || prio(b), sequence: it.step ? it.step * 10 : 0,
          done: false, assignees: [],
        };
        // Con secuencia, cada hilo en su paso; sin ella (o sin paso), «Sin orden».
        (ordered && it.step ? orderedNodes : loose).push(t);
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
  /** Dónde va una página: el proyecto que existe, o el nuevo de la propuesta. */
  const whereOf = (pr: { id?: string; key?: string }) => (pr.id ? name(pr.id) || 'proyecto' : `＋ ${projName(pr.key)}`);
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
  /** Descomponer la especificación en el mapa: se lo pide a la IA, como un mensaje. */
  function decompose(d: { title: string; path: string }) {
    void send({ text: `Descompón la especificación «${d.title}» (${d.path}) en el mapa: módulos, hilos y su secuencia. Pregúntame antes lo que la página no decide.` });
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

  // El ancho del panel de la derecha: se arrastra desde su borde (la mano de
  // la casa, como el árbol) y se recuerda por persona.
  const PANEL_MIN = 360;
  const panelKey = () => `bubble.grillme.panel.${api.me?.id ?? 'local'}`;
  function rememberedPanel(): number {
    try {
      const n = Number(localStorage.getItem(panelKey()));
      return Number.isFinite(n) && n >= PANEL_MIN ? n : 0;
    } catch { return 0; }
  }
  let panelW = $state(rememberedPanel()); // 0 = el ancho de serie
  let resizing = $state(false);
  let col = $state<HTMLElement | null>(null);
  let startX = 0, startW = 0;
  const panelMax = () => Math.max(PANEL_MIN, innerWidth * 0.75);
  const setPanel = (n: number) => (panelW = Math.round(Math.max(PANEL_MIN, Math.min(panelMax(), n))));
  function savePanel() {
    try { localStorage.setItem(panelKey(), String(panelW)); } catch { /* sólo no se recuerda */ }
  }
  function edgeDown(e: PointerEvent) {
    if (e.button !== 0 || !col) return;
    e.preventDefault();
    startX = e.clientX;
    startW = col.getBoundingClientRect().width;
    resizing = true;
    try { (e.currentTarget as HTMLElement).setPointerCapture(e.pointerId); } catch { /* sin captura, igual se arrastra */ }
  }
  // El borde está a la IZQUIERDA del panel: ir a la izquierda lo ensancha.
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

  // Lo que la persona corrige a mano en el spec. false = no se guardó (el
  // indicador del editor lo dice).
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

<!-- Los comentarios todavía sin mandar sobre un documento, y el botón que los
     manda juntos. Sin comentarios, una línea que dice que se puede. -->
<!-- La barra del documento, recibida por el encabezado del panel. -->
{#snippet docSeg(diff: boolean)}
  <div class="seg-mini" role="group" aria-label="modo de vista"
    in:fly={{ y: 10, duration: still ? 0 : 240 }} out:fly={{ y: 10, duration: still ? 0 : 200 }}>
    <button class:on={docMode === 'read'} aria-pressed={docMode === 'read'} onclick={() => doc?.view('read')}>renderizado</button>
    <button class:on={docMode === 'write'} aria-pressed={docMode === 'write'} onclick={() => doc?.view('write')}>markdown</button>
    {#if diff}<button class:on={docMode === 'diff'} aria-pressed={docMode === 'diff'} onclick={() => doc?.view('diff')}>cambios</button>{/if}
  </div>
{/snippet}

<!-- El avatar de un turno: el de la persona, o el robot de la IA. Sin avatar
     (lo sigue otro mensaje del mismo lado), queda su hueco, para que las
     burbujas no bailen. -->
{#snippet who(role: 'user' | 'assistant', show: boolean)}
  <span class="who {role}" class:none={!show} aria-hidden={!show} title={show ? (role === 'user' ? meName : 'La IA') : undefined}>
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
        <b>{list.length} comentario{list.length === 1 ? '' : 's'}</b><span class="faint">para la IA</span>
        <button class="btn btn-sm preset-tonal-surface ml-auto" onclick={() => discardComments(on)}>Descartar</button>
        <button class="btn btn-sm preset-filled-primary-500" disabled={thinking} onclick={() => send({ text: '' })}>Mandar a la IA</button>
      </div>
      <ul>
        {#each list as c (c.id)}
          <li>
            <button type="button" class="tc" disabled={foundBy[on]?.[c.id] === false}
              onclick={() => (on === 'map' ? (c.ref ? (node = c.ref) : (mapAll = true)) : layers[on]?.focus(c.id))}>
              {#if c.shown || c.quote}<Quote text={c.shown || c.quote} lines={2} expandable={false} />{:else}<span class="tq-all">Sobre el mapa entero</span>{/if}
              <span class="tn">{c.note}</span>
              {#if foundBy[on]?.[c.id] === false}<span class="gone">ya no está en el documento: va igual, con su cita</span>{/if}
            </button>
          </li>
        {/each}
      </ul>
    </div>
  {:else}
    <p class="tip"><MessageSquareQuoteIcon size={14} />
      {on === 'map' ? 'Comenta un hilo desde su ficha (clic en el nodo), o el mapa entero; los comentarios se mandan juntos a la IA.'
        : 'Marca un pedazo del documento para comentarlo; los comentarios se mandan juntos a la IA.'}</p>
  {/if}
{/snippet}

<div class="gm">
  <!-- Las sesiones: la columna de la casa, abierta o en rail. -->
  <Navigation {layout} class="gm-nav">
    <Navigation.Content>
      <Navigation.Header>
        <Navigation.Trigger onclick={() => { railed = !railed; rail.set(railed); }} title={shut ? 'expandir' : 'colapsar'}>
          <PanelLeftIcon class={shut ? 'size-5' : 'size-4'} />
          {#if !shut}<span class="side-title">Sesiones</span>{/if}
        </Navigation.Trigger>
      </Navigation.Header>
      <Navigation.Group class="sess">
        <Navigation.Menu>
          <div class="row">
            <button class="ses new" data-scope="navigation" data-part="trigger" data-layout={layout}
              title="Nueva sesión" onclick={fresh} aria-current={!current ? 'page' : undefined}>
              <span class="mark plus"><PlusIcon size={15} /></span>
              <span data-scope="navigation" data-part="trigger-text" data-layout={layout}>Nueva sesión</span>
            </button>
          </div>
          {#if !loaded}
            {#if !shut}<Loading compact label="Cargando sesiones" />{/if}
          {:else if !sessions.length && !shut}
            <p class="faint pad">Aquí quedan tus sesiones. Sólo tú las ves.</p>
          {/if}
          {#each sessions as s (s.id)}
            <div class="row" class:on={s.id === current}>
              <button class="ses" data-scope="navigation" data-part="trigger" data-layout={layout}
                title={s.title} aria-current={s.id === current ? 'page' : undefined} onclick={() => open(s.id)}>
                <span class="mark m-{modeOf(s)}" class:think={s.status === 'thinking'} class:bad={s.status === 'failed'}>
                  {#if modeOf(s) === 'chat'}<MessageCircleIcon size={14} />{:else if modeOf(s) === 'spec'}<FileTextIcon size={14} />{:else}<MapIcon size={14} />{/if}
                </span>
                <!-- En rail, sólo la inicial: el título va en el tooltip. -->
                {#if !shut}
                  <span class="ses-text">
                    <span class="t">{s.title}</span>
                    <span class="meta">{ago(s.updated)}{#if s.boxes} · {s.boxes} área{s.boxes === 1 ? '' : 's'}{:else if s.spec} · spec{/if}</span>
                  </span>
                {/if}
              </button>
              {#if !shut}
                {#if confirmDel === s.id}
                  <span class="del-ask">
                    <button class="btn btn-xs preset-filled-error-500" onclick={() => drop(s.id)}>Borrar</button>
                    <button class="btn btn-xs preset-tonal-surface" onclick={() => (confirmDel = '')}>No</button>
                  </span>
                {:else}
                  <button class="del" aria-label="Borrar sesión" title="Borrar sesión" onclick={() => (confirmDel = s.id)}><TrashIcon size={14} /></button>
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
      <!-- Donde estaba el botón que lo cierra: se vuelve a abrir desde ahí. -->
      <button class="panel-reopen" aria-label="Mostrar la propuesta" title="Mostrar la propuesta"
        aria-expanded="false" onclick={() => (panelOpen = true)}>
        <PanelRightOpenIcon size={18} />
      </button>
    {/if}

    <!-- Conversación -->
    <section class="chat" class:empty aria-label="Conversación" style:--hud-gap="{hudGap}px">
      <div class="col">
        {#if empty}
          <div class="hello">
            <h3>Grill Me</h3>
            <!-- El modo se elige ANTES del primer mensaje; sin elegir, se conversa. -->
            <div class="modes" role="radiogroup" aria-label="Qué tipo de sesión">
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
              {#if mode === 'chat'}Lee Bubble y te contesta; no propone ni crea nada.
              {:else}Puedes adjuntar fotos de tus notas, audios y citar con @ proyectos, módulos, hilos o archivos. Nada se crea hasta que pulses <b>Bubblear</b>.{/if}
            </p>
            {#if !configured}
              <div class="card preset-tonal-warning p-3 warn">
                La IA no está configurada.
                {#if lead}<a href={settingsUrl('ia')} onclick={(e) => goto(e, settingsUrl('ia'))}>Configúrala en Ajustes → IA</a>.
                {:else}Pídele al lead global que la ponga en Ajustes → IA.{/if}
              </div>
            {/if}
          </div>
        {:else}
          <!-- Los mensajes se apilan desde abajo; el composer se queda abajo. -->
          <div class="feed" bind:this={scroller} style={feedFade.style} {@attach feedFade.attach}>
            <div class="stack">
              {#if !detail}
                <Loading label="Abriendo la sesión" />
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
                              <p class="sh"><MessageSquareQuoteIcon size={13} /> Sobre {c.on === 'spec' ? 'el spec' : c.on === 'summary' ? 'el acuerdo' : c.on === 'map' ? (c.quote ? 'un hilo del mapa' : 'el mapa') : c.on.startsWith('doc:') ? 'la especificación' : 'el README'}</p>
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
                                  <details><summary>Lo que se entendió</summary><p>{f.transcript}</p></details>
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
                              <p class="round">Ronda {qs[0].round} · {qs.length} decisi{qs.length === 1 ? 'ón' : 'ones'}{isOpen ? '' : ' · contestada'}</p>
                            {/if}
                            {#each qs as q (q.id)}
                              {@const sug = suggestedOf(q)}
                              <div class="q card preset-outlined-surface-200-800">
                                <p class="qt"><span class="qid">{q.id}</span>{q.title}</p>
                                {#if q.depends_on?.length}<p class="dep">Se abrió con {q.depends_on.join(', ')}</p>{/if}
                                {#if q.body}
                                  <!-- El cuerpo es markdown: puede traer un diagrama. -->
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
                                      {#if ch === sug}<span class="sug-tag">★ sugerida</span>{/if}
                                    </button>
                                  {/each}
                                </div>
                                {#if q.recommendation}<p class="rec"><b>Por qué:</b> {q.recommendation}</p>{/if}
                              </div>
                            {/each}
                            {#if isOpen}
                              <div class="ask-foot">
                                <span class="faint">Las sugeridas ya van marcadas; cambia las que no compartas. Lo que escribas abajo va con tus respuestas.</span>
                                <button class="btn preset-filled-primary-500" disabled={thinking || !Object.values(picks).some(Boolean)}
                                  onclick={() => answer(qs)}>Enviar respuestas</button>
                              </div>
                            {/if}
                          </div>
                        {:else}
                          {@const proposes = c.function.name === 'plan_propose' || c.function.name === 'spec_propose'}
                          <span class="step" class:bad={failed.has(c.id)} class:plan={proposes}>
                            {proposes ? '🗂' : '👀'} {said(c)}{failed.has(c.id) ? ' — no se pudo' : ''}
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
                    <div class="msg assistant"><span class="step think"><Loading compact label="Pensando" /> Pensando…</span></div>
                  </div>
                {:else if detail?.session.status === 'failed'}
                  <div class="card preset-tonal-error p-3 err" role="alert">
                    {detail?.session.error || 'El turno falló.'} Escribe de nuevo para reintentar.
                  </div>
                {/if}
              {/if}
            </div>
          </div>
        {/if}

        <div class="c-wrap" {@attach clearHud}>
          <GrillComposer bind:this={composer} {team} disabled={!configured} busy={thinking} hint={!showPanel}
            placeholder={current ? 'Responde, corrige o pide un cambio…' : mode === 'spec'
              ? 'Qué tarea quieres especificar (o adjunta tus notas)…'
              : mode === 'plan' ? 'Esta semana entra el cliente de comandas y…' : 'Pregúntale algo de tu trabajo…'}
            onsend={send}>
            {#snippet actions()}
              {#if drafts.length}
                <span class="c-chip" title="Tus comentarios van con tu próximo mensaje"><MessageSquareQuoteIcon size={14} /> {drafts.length}</span>
              {/if}
              {#if hasWork}
                <button type="button" class="btn btn-sm preset-tonal-surface work-toggle" aria-expanded={showPanel}
                  title={showPanel ? 'Ocultarla' : 'Mostrarla'} onclick={() => (panelOpen = !panelOpen)}>
                  {#if sessionMode === 'spec'}<FileTextIcon size={15} /> Spec{:else}<MapIcon size={15} /> Propuesta
                    <span class="count">{lanes.length}</span>{/if}
                </button>
              {/if}
            {/snippet}
          </GrillComposer>
        </div>
        {#if msg}<p class="gm-err" role="alert">{msg}</p>{/if}
      </div>
    </section>

    <!-- Propuesta: el panel de la derecha -->
    {#if showPanel}
      <div class="board-col" class:resizing class:sized={panelW > 0} bind:this={col}
        style:--panel-w={panelW ? `${panelW}px` : null} transition:fly={{ x: 48, duration: 180 }}>
      <!-- Separador ajustable (patrón Window Splitter de ARIA), con la mano de la casa. -->
      <!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_noninteractive_element_interactions -->
      <div class="edge" data-cursor={resizing ? 'grabbing' : 'resize'} role="separator" tabindex="0"
        aria-label="Ancho del panel" aria-orientation="vertical" aria-valuemin={PANEL_MIN}
        aria-valuenow={panelW || undefined}
        onpointerdown={edgeDown} onpointermove={edgeMove} onpointerup={edgeUp} onpointercancel={edgeUp}
        onlostpointercapture={() => (resizing = false)} onkeydown={edgeKeys}
        ondblclick={() => { panelW = 0; savePanel(); }}></div>
      <aside class="board" class:fill={sessionMode === 'plan' && tab === 'map' && lanes.length > 0} aria-label="Propuesta" style:--head-h="{bheadH}px" onscroll={mergeBar}
        bind:clientHeight={boardH} style:--editor-h="{Math.max(280, boardH - bheadH - barH - 28)}px">
        {#if sessionMode === 'spec' && detail?.spec}
          <!-- Nulo-seguro: al cambiar de sesión `detail` se vacía mientras el
               editor del spec todavía se desmonta, y su limpieza vuelve a leer
               `sp.markdown`. -->
          {@const sp = detail?.spec ?? NO_SPEC}
          <header class="bhead" bind:offsetHeight={bheadH} bind:this={headEl}>
           <div class="brow">
            <h3>Spec</h3>
            <!-- Un separador fijo empuja todo a la derecha: con márgenes automáticos
                 que cambian al fundirse, las pestañas saltaban al centro al irse. -->
            <span class="brow-grow" aria-hidden="true"></span>
            {#if merged}{@render docSeg(!!(sp.thread && sp.before !== undefined))}{/if}
            <button class="btn btn-sm preset-filled-primary-500" disabled={thinking || bubbling || sp.applied}
              title={sp.applied ? 'Ya está en Bubble' : 'Escribirlo en Bubble'} onclick={() => (bubbleOpen = true)}>🫧 Bubblear</button>
            <button class="panel-close" aria-label="Ocultar el spec" title="Ocultar el spec" onclick={() => (panelOpen = false)}>
              <PanelRightCloseIcon size={18} />
            </button>
           </div>
          </header>
          {#if sp.applied}
            <div class="report"><span class="ok-dot" aria-hidden="true">✓</span>
              En Bubble{#if sp.url}: <a href={sp.url} onclick={(e) => goto(e, sp.url!)}>{sp.where}</a>{/if}. Lo que pidas ahora serán cambios sobre ese hilo.
            </div>
          {/if}
          {#if sp.summary_html}<div class="summary card preset-tonal-surface"><Prose html={sp.summary_html} compact restore={false} /></div>{/if}
          <h2 class="spec-title">{sp.title}</h2>
          <!-- El spec es un documento: renderizado, editable a mano (markdown, con
               autoguardado) y, si va a un hilo que ya existe, sus cambios. El
               mismo editor de los hilos y la wiki. -->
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
                    ? async () => ({ before: sp.before ?? '', after: sp.after ?? '', diff: sp.before === sp.after ? '' : 'cambios' })
                    : undefined} />
              </CommentLayer>
            {/key}
          </div>
        {:else}
        <header class="bhead" bind:offsetHeight={bheadH} bind:this={headEl}>
         <div class="brow">
          <h3>Propuesta</h3>
          <span class="brow-grow" aria-hidden="true"></span>
          {#if merged}{@render docSeg(false)}{/if}
          {#if lanes.length || newProjects.length || wikiDocs.length}
            <button class="btn btn-sm preset-filled-primary-500" disabled={thinking || bubbling || nothing}
              title={nothing ? 'Todo ya está en Bubble' : 'Crear esta estructura en Bubble'}
              onclick={() => (bubbleOpen = true)}>🫧 Bubblear</button>
          {/if}
          <button class="panel-close" aria-label="Ocultar la propuesta" title="Ocultar la propuesta"
            onclick={() => (panelOpen = false)}>
            <PanelRightCloseIcon size={18} />
          </button>
         </div>
          <!-- Varios artefactos, uno por pestaña: el plan (el acuerdo y su mapa) y
               cada proyecto nuevo con su README. Con uno solo, no hay pestañas. -->
          {#if ptabs.length > 1}
            <div class="ptabs" role="tablist" aria-label="Qué ver de la propuesta">
              {#each ptabs as t (t.k)}
                {@const n = t.on ? pendingOn(t.on).length : 0}
                <button role="tab" class="ptab" class:on={tab === t.k} aria-selected={tab === t.k}
                  title={t.icon === 'board' ? `Proyecto nuevo: ${t.label}` : t.label}
                  onclick={() => { ptab = t.k; node = null; requestAnimationFrame(mergeBar); }}>
                  <Icon of={t.icon} size="1.15rem" tint />
                  <span class="pt-l">{t.label}</span>
                  {#if n}<span class="pt-n" title="comentarios sin mandar">{n}</span>{/if}
                </button>
              {/each}
            </div>
          {/if}
        </header>

      {#if report.all.length}
        <div class="report">
          <span class="ok-dot" aria-hidden="true">✓</span>
          <span>Bubbleado:</span>
          {#each report.parts as [n, one, many] (one)}<span class="stat"><b>{n}</b> {n === 1 ? one : many}</span>{/each}
          <details class="more">
            <summary>detalle</summary>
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
            {current ? 'Todavía no hay propuesta: la IA la deja aquí en cuanto tenga suficiente.' : 'La propuesta aparece aquí: un carril por área, una columna por paso.'}
          </p>
        </div>
      {:else}
        <!-- Un proyecto nuevo, primero: es la decisión más grande de la propuesta.
             Su README es un documento como el resumen —renderizado, editable a mano
             y comentable— hasta que se bubblea; después es del proyecto. -->
        <!-- Una página de la wiki: la especificación del proyecto. Se escribe al
             bubblear, y se descompone en el mapa cuando la persona lo pide. -->
        {#each wikiDocs.filter((d) => tab === `d:${d.key}`) as d (d.key)}
          {@const on = `doc:${d.key}` as const}
          {@const at = detail?.doc_links?.[d.key]}
          <section class="np" aria-label="Página de la wiki {d.title}">
            <header class="np-head">
              <span class="np-tag"><Icon of="book" size="1.05em" tint /> Especificación · wiki</span>
              <span class="np-where" title="{whereOf(d.project)} › {d.path}">{whereOf(d.project)} › {d.path}</span>
              {#if at}<a class="stat ok" href={at} onclick={(e) => goto(e, at)}>✓ en la wiki</a>{/if}
              <button class="btn btn-sm preset-tonal-primary ml-auto" disabled={thinking}
                title="Pedirle a la IA que la parta en módulos, hilos y su secuencia" onclick={() => decompose(d)}>
                <MapIcon size={15} /> Descomponer en mapa
              </button>
            </header>
            {#if at}
              <div class="readme-doc done"><Prose html={detail?.doc_html?.[d.key] ?? ''} restore={false} /></div>
              <p class="tip">Ya está en la wiki: se edita allá.</p>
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
          <section class="np" aria-label="Proyecto nuevo {pr.name}">
            <header class="np-head">
              <span class="np-tag">＋ Proyecto nuevo</span>
              <h3>{pr.name}</h3>
              {#if made}<a class="stat ok" href={made} onclick={(e) => goto(e, made)}>✓ en Bubble</a>{/if}
            </header>
            {#if pr.why}<p class="np-why">{pr.why}</p>{/if}
            {#if written}
              <div class="readme-doc done"><Prose html={detail?.readme_html?.[pr.key] ?? ''} restore={false} /></div>
              <p class="tip">Ya es el README del proyecto: se edita allá.</p>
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
        <!-- El acuerdo es un documento, como el spec: renderizado y editable a mano. -->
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
          <!-- El mapa es el lienzo de la secuencia, de sólo lectura: un nodo por
               hilo con su título; el detalle, al dar clic. -->
          {@render tray('map')}
          <div class="map-canvas">
            <button class="map-comment btn btn-sm preset-filled-surface-50-950" onclick={() => (mapAll = true)}>
              <MessageSquareQuoteIcon size={15} /> Comentar el mapa
            </button>
            {#key current}
              <SequenceCanvas threads={mapNodes.ordered} unordered={mapNodes.loose} readonly plain store="grillme"
                what="hilos" title="🗺 Mapa" onopen={(t) => { node = t.id; mapNote = ''; }} />
            {/key}
            {#if picked}
              {@const it = picked.it}
              {@const b = picked.box}
              <!-- El detalle de un nodo: un modal centrado, con su fondo. -->
              <Dialog open onOpenChange={(e: { open: boolean }) => { if (!e.open) node = null; }}>
                <Portal>
                  <Dialog.Backdrop class="scrim" style="z-index: 55" />
                  <Dialog.Positioner class="fixed inset-0 flex items-center justify-center p-4" style="z-index: 56">
                    <Dialog.Content class="card bg-surface-100-900 shadow-xl node-card">
                <header class="nc-head">
                  <span class="nc-step">{it.step && ordered ? `Paso ${it.step}` : 'Sin orden'}</span>
                  <PriorityBadge value={it.priority || prio(b)} />
                  <Dialog.CloseTrigger class="nc-x ml-auto" aria-label="Cerrar el detalle"><XIcon size={16} /></Dialog.CloseTrigger>
                </header>
                <Dialog.Title class="nc-title">
                  {#if detail?.links[it.key]}<a href={detail.links[it.key]} onclick={(e) => goto(e, detail?.links[it.key] ?? '')}>{it.title || name(it.thread)}</a>
                  {:else}{it.title || name(it.thread)}{/if}
                </Dialog.Title>
                <p class="nc-where">
                  {#if b.project.id}{name(b.project.id) || 'proyecto'}{:else}<span class="nc-new">＋ {b.project.key ? projName(b.project.key) : b.project.name}</span>{/if}
                  · {#if b.bubble}{name(b.bubble) || b.title}{:else}<span class="nc-new">＋ {b.title}</span>{/if}
                  {#if it.thread}· hilo que ya existe{/if}
                </p>
                {#if it.why}<p class="nc-why">{it.why}</p>{/if}
                {#if it.next}<p class="nc-next"><b>Siguiente:</b> {it.next}</p>{/if}
                {#if it.steps?.length}
                  <ul class="nc-steps">{#each it.steps as st, i (i)}<li>{st}</li>{/each}</ul>
                {/if}
                {#if b.why}<p class="nc-area"><b>{b.title}:</b> {b.why}</p>{/if}
                <!-- Comentarle a la IA este hilo: va a la bandeja del mapa. -->
                <section class="nc-comments">
                  {#each drafts.filter((c) => c.on === 'map' && c.ref === it.key) as c (c.id)}
                    <div class="nc-said">
                      <MessageSquareQuoteIcon size={14} /><span>{c.note}</span>
                      <button class="nc-x" aria-label="Borrar el comentario" onclick={() => removeComment(c.id)}><XIcon size={14} /></button>
                    </div>
                  {/each}
                  <textarea class="nc-note" rows="2" bind:value={mapNote} placeholder="Comentario para la IA sobre este hilo…"
                    onkeydown={(e) => { if (e.key === 'Enter' && (e.metaKey || e.ctrlKey) && mapNote.trim()) { e.preventDefault(); commentNode(it, b.title, mapNote); mapNote = ''; } }}></textarea>
                  <div class="nc-row">
                    <span class="faint">Se manda con los demás comentarios · ⌘↵</span>
                    <button class="btn btn-sm preset-filled-primary-500 ml-auto" disabled={!mapNote.trim()}
                      onclick={() => { commentNode(it, b.title, mapNote); mapNote = ''; }}>Comentar</button>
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
                        <Dialog.Title class="nc-title">Comentar el mapa</Dialog.Title>
                        <Dialog.CloseTrigger class="nc-x ml-auto" aria-label="Cerrar"><XIcon size={16} /></Dialog.CloseTrigger>
                      </header>
                      <p class="nc-where">Sobre el plan entero: el orden, lo que falta, lo que sobra. Para un hilo, abre su nodo.</p>
                      <section class="nc-comments">
                        {#each drafts.filter((c) => c.on === 'map' && !c.ref) as c (c.id)}
                          <div class="nc-said">
                            <MessageSquareQuoteIcon size={14} /><span>{c.note}</span>
                            <button class="nc-x" aria-label="Borrar el comentario" onclick={() => removeComment(c.id)}><XIcon size={14} /></button>
                          </div>
                        {/each}
                        <textarea class="nc-note" rows="3" bind:value={mapNote} placeholder="Comentario para la IA sobre el mapa…"
                          onkeydown={(e) => { if (e.key === 'Enter' && (e.metaKey || e.ctrlKey) && mapNote.trim()) { e.preventDefault(); commentMap(mapNote); mapNote = ''; } }}></textarea>
                        <div class="nc-row">
                          <span class="faint">Se manda con los demás comentarios · ⌘↵</span>
                          <button class="btn btn-sm preset-filled-primary-500 ml-auto" disabled={!mapNote.trim()}
                            onclick={() => { commentMap(mapNote); mapNote = ''; }}>Comentar</button>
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
  title={sessionMode === 'spec' ? '¿Lo escribimos en Bubble?' : '¿Lo bubbleamos?'} />

<style>
  .gm {
    flex: 1;
    display: flex;
    width: 100%;
    height: 100%;
    min-height: 0;
  }
  .faint { color: var(--faint); font-size: 0.82rem; margin: 0; }

  /* ---- la columna de sesiones (las reglas de la de Ajustes) ---- */
  .gm :global(.gm-nav) { flex: none; height: 100%; display: flex; flex-direction: column; overflow: hidden; border-right: 1px solid var(--line); background: transparent; }
  .gm :global(.gm-nav [data-part='content'][data-layout='sidebar']) { flex: 1 1 auto; min-height: 0; display: flex; flex-direction: column; align-items: stretch; gap: 0.75rem; width: 15rem; }
  .gm :global(.gm-nav [data-part='group']) { align-items: stretch; min-width: 0; }
  .gm :global(.gm-nav[data-layout='rail'] .sess) { display: flex; flex-direction: column; align-items: center; gap: 0.6rem; }
  /* En rail la lista empieza arriba, junto al botón que la abre. */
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

  /* El escenario: el chat, y a su derecha la propuesta cuando hay trabajo. Todo
     el alto: nada se reserva abajo para el HUD salvo donde de verdad lo tapa. */
  .stage { position: relative; flex: 1; min-width: 0; min-height: 0; display: flex; }

  /* ---- conversación: una columna centrada ---- */
  .chat { flex: 1 1 0; min-width: 0; min-height: 0; display: flex; justify-content: center; padding: 0 1.25rem; }
  .split .chat { flex: 1 1 0; min-width: 22rem; padding-right: 1rem; }
  .col {
    width: 100%; max-width: 60rem; min-height: 0;
    display: flex; flex-direction: column; gap: 0.5rem;
    padding-bottom: var(--hud-gap, 12px);
  }
  /* Sin conversación, el saludo y el composer en el centro de la pantalla. */
  .chat.empty .col { justify-content: center; padding-bottom: 12vh; }
  .feed { flex: 1; min-height: 0; overflow-y: auto; display: flex; flex-direction: column; padding: 0.85rem 0.25rem 0.75rem 0; scrollbar-width: thin; }
  /* Los mensajes se apilan desde abajo: el margen se come el hueco de arriba,
     y cuando no caben, el feed desplaza como siempre. */
  .stack { margin-top: auto; display: flex; flex-direction: column; gap: 0.85rem; }
  .hello { margin-bottom: 1rem; }
  .hello h3 { margin: 0 0 0.4rem; font-size: 1.5rem; }
  .hello p { color: var(--muted); line-height: 1.5; }
  .warn { margin-top: 0.75rem; font-size: 0.88rem; }
  /* Un turno: el avatar y lo que dijo. La persona a la derecha, la IA a la izquierda. */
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
  /* El chat se lee en sans y a tamaño de conversación: el serif de Prose es de
     documento, y a 0.86rem una respuesta larga cansaba. */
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

  /* El cuestionario: una tarjeta por pregunta, opciones grandes. */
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
  /* El texto se encoge y, si «sugerida» no cabe al lado, baja a su renglón. */
  .choice { flex-wrap: wrap; }
  .ch { flex: 1 1 6rem; min-width: 0; overflow-wrap: anywhere; }
  .sug-tag { flex: none; margin-left: auto; font-size: 0.68rem; font-weight: 700; color: var(--color-primary-600); white-space: nowrap; }
  .rec { margin: 0; font-size: 0.92rem; color: var(--muted); padding: 0.5rem 0.7rem; border-radius: 10px; background: var(--hover); }
  .ask-foot { display: flex; align-items: center; gap: 0.75rem; justify-content: space-between; flex-wrap: wrap; }
  .c-wrap { flex: none; }
  .work-toggle { gap: 0.35rem; }
  .work-toggle[aria-expanded='true'] { background: color-mix(in oklab, var(--color-primary-500) 16%, transparent); }
  .count { font-size: 0.7rem; font-weight: 700; padding: 0 0.4rem; border-radius: 999px; background: var(--hover); }

  /* El panel de la derecha y sus botones (los de agents: cerrar arriba a la
     derecha; al cerrarlo, abrir en el mismo sitio). */
  .panel-reopen, .panel-close {
    display: grid; place-content: center; width: 32px; height: 32px; border-radius: 8px; color: var(--muted);
  }
  .panel-reopen:hover, .panel-close:hover { background: var(--hover); color: var(--text); }
  .panel-reopen { position: absolute; top: 0.75rem; right: 0.75rem; z-index: 2; }

  /* ---- la propuesta: un mapa ---- */
  /* La columna del panel: de serie, un poco más de la mitad; arrastrada, lo que
     se eligió (sin dejar al chat con menos de 22rem). */
  .board-col { position: relative; flex: 0 0 auto; width: 58%; min-width: 0; min-height: 0; display: flex; }
  .board-col.sized { width: min(var(--panel-w), calc(100% - 22rem)); }
  .board-col.resizing { user-select: none; }
  /* Por encima del encabezado del panel, que llega hasta este borde. */
  .edge { position: absolute; top: 0; left: -4px; bottom: 0; width: 9px; z-index: 8; touch-action: none; }
  .edge::after { content: ''; position: absolute; left: 3px; top: 0; bottom: 0; width: 3px; border-radius: 3px; background: transparent; transition: background 0.15s; }
  .edge:hover::after, .edge:focus-visible::after, .resizing .edge::after { background: var(--accent, var(--color-primary-500)); }
  .edge:focus-visible { outline: none; }
  .board {
    flex: 1 1 0; min-width: 0; min-height: 0; overflow: auto;
    display: flex; flex-direction: column; gap: 0.85rem;
    /* Arriba, dentro de lo que desplaza: el contenido llega al borde al subir,
       sin una franja fija encima. Abajo, lo último se sube por encima del HUD. */
    padding: 0.85rem 0.75rem 5.5rem 1.25rem;
    border-left: 1px solid var(--line);
  }
  /* El panel es el que desplaza. Sin esto, sus hijos se encogían para caber; el
     mapa —con overflow-x, que también lo vuelve contenedor vertical— quedaba
     recortado y la rueda no tenía a dónde bajar. */
  .board > * { flex-shrink: 0; }
  .bhead { display: flex; flex-direction: column; gap: 0.5rem; }
  .brow { display: flex; align-items: center; gap: 0.6rem; flex-wrap: wrap; }
  /* Fijos al hacer scroll: Bubblear y ocultar el panel arriba, y la barra del
     documento debajo. El encabezado tapa también el aire de arriba del panel,
     para que lo que sube no se asome por encima. */
  .board > .bhead {
    /* Encima del panel, no dentro de su scroll: absoluto contra la columna, así
       cubre todo el ancho —también el scrollbar, que un sticky no puede tapar—
       y lo que sube pasa por debajo, borroso. El panel le deja su alto arriba. */
    position: absolute; top: 0; left: 1px; right: 0; z-index: 7;
    padding: 0.85rem 1rem 0.55rem 1.25rem;
    background: color-mix(in oklab, var(--bg) 70%, transparent);
    backdrop-filter: blur(14px) saturate(1.2);
    -webkit-backdrop-filter: blur(14px) saturate(1.2);
    border-bottom: 1px solid color-mix(in oklab, var(--line) 60%, transparent);
  }
  .board:has(> .bhead) { padding-top: calc(var(--head-h, 0px) + 0.85rem); }
  /* Leyendo, la barra no se queda: sube y se funde con el encabezado. Escribiendo
     sí, debajo de él, porque lleva el formato; sólo sus pestañas se funden. */
  .board :global(.doc-bar) { position: relative; top: auto; }
  /* Pegada bajo el encabezado: el contenido del panel empieza 0.85rem debajo
     de él, de ahí el top negativo. Con el mismo vidrio. */
  .board :global(.doc-bar.writing) {
    position: sticky; top: -0.85rem; z-index: 6;
    background: color-mix(in oklab, var(--bg) 70%, transparent);
    backdrop-filter: blur(14px) saturate(1.2);
    -webkit-backdrop-filter: blur(14px) saturate(1.2);
  }
  /* El editor de markdown, a sangre: de orilla a orilla del panel y con el alto
     que le queda (--editor-h), sin la caja con borde de los hilos. Lo último
     se puede subir por encima de la HUD. */
  .board :global(.editors-wrap) { max-width: none; margin-inline: -1.25rem -0.75rem; }
  .board :global(.editors) { border: 0; border-top: 1px solid var(--line); border-radius: 0; background: transparent; }
  .board :global(.editors .cm-scroller) { padding-bottom: 5rem; }

  /* Un proyecto nuevo de la propuesta: su tarjeta de título y su README. */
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
  /* Un renglón siempre: si al recibir las pestañas del documento se partiera en
     dos, su alto cambiaría la línea del merge y parpadearía. Lo que no cabe, «…». */
  .board > .bhead .brow { flex-wrap: nowrap; }
  .board > .bhead .brow > :global(*) { flex: none; }
  .board > .bhead .stat { white-space: nowrap; text-overflow: ellipsis; overflow: hidden; }
  .board > .bhead .stats { flex-wrap: nowrap; }
  /* Las pestañas de los artefactos, en el mismo vidrio. */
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

  /* El mapa: el lienzo de la secuencia llena lo que queda del panel, a sangre. */
  .board.fill { padding-bottom: 0; overflow: hidden; }
  .map-canvas {
    position: relative; flex: 1 1 0 !important; min-height: 320px;
    margin: 0 -0.75rem 0 -1.25rem; border-top: 1px solid var(--line);
  }
  .map-canvas :global(.wrap) { height: 100%; }
  /* Comentar el mapa entero: abajo a la izquierda, lejos de la HUD. */
  .map-comment { position: absolute; left: 0.9rem; bottom: 0.9rem; z-index: 5; display: inline-flex; align-items: center; gap: 0.35rem;
    box-shadow: 0 6px 18px rgb(0 0 0 / 0.18); }
  .tq-all { font-size: 0.8rem; font-style: italic; color: var(--muted); }
  /* El detalle de un nodo, en un modal: va en un Portal, fuera de este
     componente, así que sus estilos son globales (con su prefijo). */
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


  /* El modo, antes del primer mensaje. */
  .modes { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 0.6rem; margin: 1rem 0 0.75rem; text-align: left; }
  /* El ícono en la esquina, fuera del flujo: título y descripción quedan
     centrados en la tarjeta. */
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

  /* Lo que trajo un mensaje: citas, imágenes y notas de voz. */
  /* Comentarios: los enviados, en el chat; los pendientes, en su bandeja. */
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

  /* El spec. */
  .spec-title { margin: 0.25rem 0 0; font-size: 1.9rem; font-weight: 800; line-height: 1.15; }
  .spec-doc, .plan-doc { font-size: 0.95rem; }

  @keyframes pulse { 50% { opacity: 0.35; } }
  @media (prefers-reduced-motion: reduce) { .mark.think { animation: none; } }

  /* Angosta: la columna va en rail, y la propuesta reemplaza al chat. */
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
