<script lang="ts" module>
  /** What came in over WhatsApp and nobody has decided yet: an inbox note. */
  export type SeqEntry = { id: string; text: string; from: string; when: string };
</script>

<script lang="ts">
  // The sequence as a canvas: an infinite canvas on the backdrop, a collapsible toolbox
  // with what is still unsequenced, and nodes connected by dragging from their «+».
  //
  // The model does NOT change: the sequence is still one number per row
  // (`sequence`, in steps of 10; same number = in parallel). The arrows the canvas
  // draws are DERIVED from those steps —from every node of one step to every node
  // of the next— and connecting A → B means «B goes in the step right after A».
  // So there is no second datum (the edges) that could contradict the first.
  //
  // What belongs only to this screen lives in the browser: where each person left
  // each node, and the nodes placed on the canvas but not yet connected.
  import { t } from '../lib/i18n';
  import FitIcon from '@lucide/svelte/icons/maximize-2';
  import type { Snippet } from 'svelte';
  import type { SeqThread } from './SequencePane.svelte';
  import Glyphs from './Glyphs.svelte';
  import Icon from './Icon.svelte';
  import { Navigation, Menu, Portal } from '@skeletonlabs/skeleton-svelte';
  import ChevronDownIcon from '@lucide/svelte/icons/chevron-down';
  import CheckIcon from '@lucide/svelte/icons/check';
  import BackIcon from '@lucide/svelte/icons/undo-2';
  import Loading from './Loading.svelte';
  import { api } from '../lib/api';
  import { sequenceLayers, connectSequence, insertStep, sequenceChanges, rankChanges } from '../lib/sequencePlan';
  import { autoLayout, linkPath, parallelFrames, sequenceLinks, type Point } from '../lib/sequenceLayout';
  import { bounds, fitView, pinchView, toWorld as worldAt, zoomAround } from '../lib/canvas';
  import { narrow, hudSlot, touch } from '../lib/viewport.svelte';
  import { tick as haptic } from '../lib/haptics';
  import SendIcon from '@lucide/svelte/icons/send-horizontal';
  import { projectColors } from '../lib/projectColors.svelte';

  let {
    threads = [],
    queue = [],
    queueMore = false,
    onqueuemore,
    onreorder,
    oncomplete,
    onopen,
    ondelete,
    onrank,
    onnew,
    title = t('🧭 Sequence'),
    what = 'módulos',
    completeLabel = t('🏆 Close'),
    modes,
    filters,
    readonly = false,
    loading = false,
    edgeToEdge = false,
    entries = [],
    entriesOn = false,
    onentry,
    onentrydrop,
    titleMenu,
    unordered = [],
    plain = false,
    store,
  }: {
    threads?: SeqThread[];
    queue?: SeqThread[];
    queueMore?: boolean;
    onqueuemore?: () => void;
    onreorder?: (changes: { id: string; sequence: number }[]) => void | Promise<void>;
    oncomplete?: (id: string) => void | Promise<void>;
    onopen?: (t: SeqThread) => void;
    /** Delete it for good (the caller asks first). The ✕ only takes it out of
     *  the line, back to the tray: without this, something with no module left
     *  had no way out of the planner. */
    ondelete?: (t: SeqThread) => void;
    /** Reorder inside a parallel step: which goes first (rank 1). Only the
     *  rows whose rank changes. */
    onrank?: (changes: { id: string; rank: number }[]) => void | Promise<void>;
    onnew?: () => void;
    title?: string;
    what?: string;
    completeLabel?: string;
    modes?: Snippet;
    /** beside the zoom pill, on its right: a filters button (the Sequence screen's) */
    filters?: Snippet;
    readonly?: boolean;
    loading?: boolean;
    edgeToEdge?: boolean;
    /** The WhatsApp entries, for the tab that shows them in the sidebar. */
    entries?: SeqEntry[];
    /** The sidebar shows the entries instead of what is still unsequenced. */
    entriesOn?: boolean;
    /** Open an entry to read it. */
    onentry?: (id: string) => void;
    /** Dropping an entry on the canvas: the caller turns it into a task and
     *  returns the new thread's id (or nothing if cancelled). The canvas leaves
     *  it where it was dropped, like something dragged from the queue. */
    onentrydrop?: (id: string) => Promise<string | null | undefined> | string | null | undefined;
    /** The title becomes a menu: pick which sequence is shown (in «All teams»,
     *  the team). `title` is still what the badge reads. */
    titleMenu?: { label: string; options: { value: string; label: string }[]; value: string; onselect: (value: string) => void };
    /** Read-only: what has no step yet (a Grill Me proposal in a team with no
     *  sequence). It goes in an «Unordered» grid below. */
    unordered?: SeqThread[];
    /** Steps are labelled «Step N», without «Now» or «Next»: a proposal is not
     *  running yet. */
    plain?: boolean;
    /** The name the view and positions are remembered under (default `what`):
     *  another canvas with the same `what` does not overwrite the real sequence's. */
    store?: string;
  } = $props();

  const W = 230; // node width
  const H = 128; // fixed height: the arrows and the «+» anchor to the real edge

  // `what` is a key the callers pass ('módulos', 'hilos', 'tareas'); English
  // keys are accepted too. What a person reads is its translation.
  const isModules = $derived(what === 'módulos' || what === 'modules');
  const WHAT: Record<string, string> = { 'módulos': 'modules', modules: 'modules', hilos: 'threads', threads: 'threads', tareas: 'tasks', tasks: 'tasks' };
  const noun = $derived(WHAT[what] ? t(WHAT[what]) : what);
  const key = (k: string) => `bubble.seqcanvas.${api.me?.id ?? 'local'}.${k}.${store ?? what}`;
  function readLS<T>(k: string, fallback: T): T {
    try {
      return JSON.parse(localStorage.getItem(key(k)) ?? 'null') ?? fallback;
    } catch {
      return fallback;
    }
  }
  function writeLS(k: string, v: unknown) {
    try {
      localStorage.setItem(key(k), JSON.stringify(v));
    } catch {
      // not being able to remember it does not stop the work
    }
  }

  // ---- what there is ----
  /** Only ids in the browser; the name and permissions are re-read from the server. */
  // svelte-ignore state_referenced_locally
  let stagedIds = $state<string[]>(readLS('staged-ids', []));
  const staged = $derived(stagedIds.map((id) => threads.find((t) => t.id === id) ?? queue.find((t) => t.id === id))
    .filter((t): t is SeqThread => !!t && !t.done && !t.sequence));
  // svelte-ignore state_referenced_locally
  let pos = $state<Record<string, { x: number; y: number }>>(readLS('pos', {}));
  $effect(() => writeLS('staged-ids', stagedIds));
  $effect(() => writeLS('pos', pos));

  const live = $derived(threads.filter((t) => t.sequence > 0 && !t.done));
  // What was placed and meanwhile entered the sequence (or was closed) is no
  // longer «unconnected».
  $effect(() => {
    const inLine = new Set(threads.filter((t) => t.sequence > 0 || t.done).map((t) => t.id));
    if (stagedIds.some((id) => inLine.has(id))) stagedIds = stagedIds.filter((id) => !inLine.has(id));
  });

  /** The steps, in order: each one, the ids that go in parallel. */
  const layers = $derived(sequenceLayers(threads));
  const layerOf = $derived(
    new Map(layers.flatMap((l, i) => l.map((t) => [t.id, i] as [string, number]))),
  );

  /** Where a node goes: where it was left, or where its step puts it. */
  const auto = $derived(autoLayout(layers, unordered, W, H));
  const looseCols = $derived(auto.looseCols);
  const looseTop = $derived(auto.looseTop);
  function at(t: SeqThread): { x: number; y: number } {
    return pos[t.id] || auto.position(t.id);
  }
  const nodes = $derived(readonly ? [...live, ...unordered] : [...live, ...staged]);
  const parallel = $derived(parallelFrames(layers, at, W, H));
  const tray = $derived.by(() => {
    const placed = new Set(nodes.map((n) => n.id));
    // The queue arrives in pages fetched at some point; `threads` is the board
    // now. What the board already knows is done or in line is not offered as
    // «unsequenced», even if the page that brought it is stale.
    const settled = new Set(threads.filter((t) => t.done || t.sequence > 0).map((t) => t.id));
    const q = find.trim().toLowerCase();
    return queue.filter(
      (t) => !placed.has(t.id) && !settled.has(t.id) && !t.done &&
        (!q || `${t.name} ${t.project} ${t.bubble}`.toLowerCase().includes(q)),
    );
  });

  /** The arrows and the gaps between steps: see `sequenceLinks`. */
  const net = $derived(sequenceLinks(layers, at, W, H));
  const bend = linkPath;
  function curve(a: Point, b: Point) {
    return bend({ x: a.x + W / 2, y: a.y + H + 14 }, { x: b.x + W / 2, y: b.y - 6 });
  }

  // ---- writing the sequence ----
  /** Renumbers in steps of 10 and sends only what changed. */
  let saving = $state(false);
  let saveError = $state('');
  const ROW = H + 90; // from one step to the next, in the automatic layout
  const ids = () => layers.map((r) => r.map((t) => t.id));

  /** Writes the new line. `subject` is the task being placed: it goes where its
   *  step puts it. The others somebody arranged by hand shift as many rows as
   *  their step shifted, so inserting or removing a step does not leave arrows
   *  crossing the canvas or cards on top of each other.
   *  Returns whether it was saved. */
  async function commit(rows: string[][], subject?: string): Promise<boolean> {
    if (readonly || saving || !onreorder) return false;
    const changes = sequenceChanges(threads, rows);
    if (!changes.length) return true;
    const next = new Map(rows.filter((r) => r.length).flatMap((r, i) => r.map((id) => [id, i] as [string, number])));
    if (subject) delete pos[subject];
    for (const [id, was] of layerOf) {
      const now = next.get(id);
      if (id === subject || now === undefined || now === was || !pos[id]) continue;
      pos[id] = { x: pos[id].x, y: pos[id].y + (now - was) * ROW };
    }
    saving = true;
    saveError = '';
    try { await onreorder(changes); return true; }
    catch (e) { saveError = (e as Error).message; return false; }
    finally { saving = false; }
  }

  /** A → B: B goes in the step right after A (in parallel with whatever was
   *  already there). If A was not in line, it enters as its own step right
   *  before B. */
  function connect(a: string, b: string) {
    if (a === b) return;
    commit(connectSequence(ids(), a, b), b);
  }

  /** `id` as a new step in gap `gap`. */
  function insertAt(id: string, gap: number) {
    if (readonly || saving) return;
    commit(insertStep(ids(), id, gap), id);
  }

  /** From the tray on a phone, where nothing is dragged: it becomes the
   *  sequence's last step, and the tray closes so it is seen landing. */
  function send(id: string) {
    if (readonly || saving || nodes.some((n) => n.id === id)) return;
    insertAt(id, layers.length);
    toolboxOpen = false;
  }

  /** Cutting the arrow into a task: it leaves the sequence and stays loose on
   *  the canvas, where it was, to be connected properly again. Without it, a
   *  wrong connection could only be fixed by removing the task and dragging it
   *  again from the box. */
  //
  // From the arrow, the one at its tip. From the grey knot in the middle, the
  // ones leaving it downwards: a single one for a direct arrow, a choice when the
  // step below runs in parallel.
  let cut = $state<{ ids: string[]; x: number; y: number } | null>(null);
  async function cutLink(id: string) {
    cut = null;
    const t = live.find((x) => x.id === id);
    if (readonly || saving || !t) return;
    pos[id] = at(t);
    const ok = await commit(ids().map((r) => r.filter((x) => x !== id)));
    // After saving: while the row is still in line, the effect above would
    // drop it from «unconnected» as soon as it entered.
    if (ok && !stagedIds.includes(id)) stagedIds = [...stagedIds, id];
  }

  /** Back to the automatic layout: each step in its row. Loose nodes stay
   *  where they are. */
  function tidy() {
    const keep = new Set(staged.map((s) => s.id));
    pos = Object.fromEntries(Object.entries(pos).filter(([id]) => keep.has(id)));
  }

  /** Take out of the line (back to the box), or off the canvas if it was not in it. */
  function remove(id: string) {
    if (readonly || saving) return;
    if (staged.some((s) => s.id === id)) {
      stagedIds = stagedIds.filter((x) => x !== id);
      delete pos[id];
      return;
    }
    delete pos[id];
    commit(ids().map((r) => r.filter((x) => x !== id)));
  }

  /** The gap under the pointer, if any. `elementsFromPoint`, not
   *  `elementFromPoint`: while dragging a task, the first thing under the
   *  pointer is the task itself. */
  let hoverGap = $state(0);
  function gapAt(cx: number, cy: number): number {
    const el = document.elementsFromPoint(cx, cy).find((x) => x instanceof HTMLElement && x.dataset.gap);
    return el ? Number((el as HTMLElement).dataset.gap) : 0;
  }

  // ---- the canvas: pan, zoom ----
  let canvas = $state<HTMLElement | null>(null);
  // svelte-ignore state_referenced_locally
  let view = $state<{ x: number; y: number; z: number }>(readLS('view', { x: 0, y: 0, z: 1 }));
  $effect(() => writeLS('view', view));
  let centered = readLS('view', null) !== null;
  $effect(() => {
    // The first time, step 1 at the top centre.
    if (centered || !canvas) return;
    centered = true;
    const r = canvas.getBoundingClientRect();
    view = { x: r.width / 2 - W / 2 + 120, y: 112, z: 1 };
  });

  // A proposal opens fitted, and is fitted again when its nodes change (the AI
  // redid it): there is no view worth remembering.
  let fitted = '';
  $effect(() => {
    if (!plain || !canvas) return;
    const ids = nodes.map((n) => n.id).join();
    if (ids === fitted) return;
    fitted = ids;
    requestAnimationFrame(fit);
  });

  // An empty sequence opens with its message in the centre.
  let emptyCentered = false;
  $effect(() => {
    if (loading || nodes.length || !canvas) { if (nodes.length) emptyCentered = false; return; }
    if (emptyCentered) return;
    emptyCentered = true;
    centerOrigin();
  });

  function toWorld(cx: number, cy: number) {
    const r = canvas!.getBoundingClientRect();
    return worldAt(view, cx, cy, r.left, r.top);
  }

  function wheel(e: WheelEvent) {
    if ((e.target as HTMLElement).closest('.toolbox, .ctrl-wrap, .head')) return;
    e.preventDefault();
    if (e.ctrlKey || e.metaKey) {
      // trackpad pinch or ⌘+wheel: zoom around the pointer
      const r = canvas!.getBoundingClientRect();
      const px = e.clientX - r.left, py = e.clientY - r.top;
      const z = Math.min(1.8, Math.max(0.35, view.z * Math.exp(-e.deltaY * 0.01)));
      view = zoomAround(view, px, py, z);
    } else {
      view = { ...view, x: view.x - e.deltaX, y: view.y - e.deltaY };
    }
  }
  function zoomBy(f: number) {
    const r = canvas!.getBoundingClientRect();
    const px = r.width / 2, py = r.height / 2;
    const z = Math.min(1.8, Math.max(0.35, view.z * f));
    view = zoomAround(view, px, py, z);
  }
  // With no steps, the message lives at the canvas origin (as in My space):
  // fitting means centring it.
  function centerOrigin() {
    if (!canvas) return;
    const r = canvas.getBoundingClientRect();
    view = { x: r.width / 2, y: r.height / 2, z: 1 };
  }
  function fit() {
    if (!canvas) return;
    if (!nodes.length) { centerOrigin(); return; }
    // Each node with its head above and its foot below.
    const boxes = nodes.map(at).map((p) => ({ x: p.x, y: p.y - 44, w: W, h: H + 80 }));
    const r = canvas.getBoundingClientRect();
    // Sidebar width (sidebar 17.5rem / rail 4.25rem) plus some air.
    // The sidebar is a separate column, it does not cover the canvas.
    const left = readonly ? 24 : 76; // no sidebar, just the air
    view = fitView(bounds(boxes), { width: r.width - left - 60, height: r.height - 210, left, top: 100 }, 0.35, 1.4);
  }

  // One gesture at a time: pan the canvas, move a node or connect.
  type Gesture =
    | { kind: 'pan'; sx: number; sy: number; vx: number; vy: number; node?: string; moved: boolean }
    | { kind: 'node'; id: string; sx: number; sy: number; ox: number; oy: number; moved: boolean }
    | { kind: 'link'; from: string };
  let gesture = $state<Gesture | null>(null);
  let pointer = $state<{ x: number; y: number } | null>(null);
  let hoverTarget = $state('');

  // Two fingers zoom (lib/canvas: pinchView); one pans or moves, as before.
  const fingers = new Map<number, { x: number; y: number }>();
  let pinch: { view: typeof view; from: [{ x: number; y: number }, { x: number; y: number }] } | null = null;
  const local = (e: PointerEvent) => { const r = canvas!.getBoundingClientRect(); return { x: e.clientX - r.left, y: e.clientY - r.top }; };
  const pair = () => [...fingers.values()].slice(0, 2) as [{ x: number; y: number }, { x: number; y: number }];
  // On touch a node is picked up by holding it: a finger that slides at once
  // is panning, so a card under it does not move by accident. The pick-up
  // ticks (lib/haptics) and the card lifts.
  const HOLD_MS = 380;
  let hold: ReturnType<typeof setTimeout> | undefined;
  let lifted = $state('');
  let lastTouch = { x: 0, y: 0 };
  function letGo() { clearTimeout(hold); hold = undefined; lifted = ''; }
  function down(e: PointerEvent) {
    letGo();
    if (e.pointerType === 'touch' && canvas) {
      fingers.set(e.pointerId, local(e));
      if (fingers.size === 2) {
        gesture = null;
        pointer = null;
        pinch = { view, from: pair() };
        canvas.setPointerCapture(e.pointerId);
        return;
      }
    }
    if (e.button !== 0 || pinch) return;
    const el = e.target as HTMLElement;
    if (!el.closest('.cut')) cut = null;
    const hit = el.closest<SVGElement>('[data-cut]');
    if (hit && !readonly) {
      const p = toWorld(e.clientX, e.clientY);
      cut = { ids: [hit.dataset.cut!], x: p.x, y: p.y };
      return;
    }
    const knot = el.closest<HTMLElement>('[data-gap]');
    if (knot && !readonly && !gesture) {
      const g = net.gaps.find((x) => x.at === Number(knot.dataset.gap));
      const ids = layers[Number(knot.dataset.gap)]?.map((t) => t.id) ?? [];
      if (g && ids.length) cut = { ids, x: g.x, y: g.y + 22 };
      return;
    }
    // A card's title is a button for the keyboard; under a finger it is the
    // card, so holding it picks the card up (a tap still opens it: below).
    const onTitle = e.pointerType === 'touch' && !!el.closest('[data-node] .name');
    if (!onTitle && el.closest('button, a, input, select, .toolbox, .ctrl-wrap, .head, .read-modes')) return;
    e.preventDefault();
    window.getSelection()?.removeAllRanges();
    const node = el.closest<HTMLElement>('[data-node]');
    (e.currentTarget as HTMLElement).setPointerCapture(e.pointerId);
    if (node && !readonly && e.pointerType === 'touch') {
      const id = node.dataset.node!;
      gesture = { kind: 'pan', sx: e.clientX, sy: e.clientY, vx: view.x, vy: view.y, node: id, moved: false };
      lastTouch = { x: e.clientX, y: e.clientY };
      hold = setTimeout(() => {
        hold = undefined;
        // `gesture` is state, so a proxy: compared by what it holds.
        const g = gesture;
        if (g?.kind !== 'pan' || g.node !== id || g.moved || pinch) return;
        const t = nodes.find((n) => n.id === id);
        if (!t) return;
        const p = at(t);
        gesture = { kind: 'node', id, sx: lastTouch.x, sy: lastTouch.y, ox: p.x, oy: p.y, moved: false };
        lifted = id;
        haptic();
      }, HOLD_MS);
    } else if (node && !readonly) {
      const id = node.dataset.node!;
      const t = nodes.find((n) => n.id === id)!;
      const p = at(t);
      gesture = { kind: 'node', id, sx: e.clientX, sy: e.clientY, ox: p.x, oy: p.y, moved: false };
    } else {
      gesture = { kind: 'pan', sx: e.clientX, sy: e.clientY, vx: view.x, vy: view.y, node: node?.dataset.node, moved: false };
    }
  }
  function startLink(e: PointerEvent, id: string) {
    if (readonly || saving || e.button !== 0) return;
    e.stopPropagation();
    e.preventDefault();
    canvas!.setPointerCapture(e.pointerId);
    gesture = { kind: 'link', from: id };
    pointer = toWorld(e.clientX, e.clientY);
  }
  function move(e: PointerEvent) {
    if (fingers.has(e.pointerId)) fingers.set(e.pointerId, local(e));
    if (e.pointerType === 'touch') lastTouch = { x: e.clientX, y: e.clientY };
    if (pinch) {
      letGo();
      if (fingers.size >= 2) view = pinchView(pinch.view, pinch.from, pair(), 0.35, 1.8);
      return;
    }
    const g = gesture;
    if (!g) return;
    if (g.kind === 'pan') {
      // A finger has a little play: a hold is not broken by a few pixels.
      if (!g.moved && Math.hypot(e.clientX - g.sx, e.clientY - g.sy) < (hold ? 8 : 4)) return;
      if (hold) { clearTimeout(hold); hold = undefined; }
      g.moved = true;
      view = { ...view, x: g.vx + e.clientX - g.sx, y: g.vy + e.clientY - g.sy };
    } else if (g.kind === 'node') {
      const dx = (e.clientX - g.sx) / view.z, dy = (e.clientY - g.sy) / view.z;
      if (!g.moved && Math.hypot(e.clientX - g.sx, e.clientY - g.sy) < 4) return;
      g.moved = true;
      pos[g.id] = { x: Math.round(g.ox + dx), y: Math.round(g.oy + dy) };
      hoverGap = gapAt(e.clientX, e.clientY);
    } else {
      pointer = toWorld(e.clientX, e.clientY);
      const under = document.elementFromPoint(e.clientX, e.clientY)?.closest<HTMLElement>('[data-node]');
      hoverTarget = under && under.dataset.node !== g.from ? under.dataset.node! : '';
      hoverGap = hoverTarget ? 0 : gapAt(e.clientX, e.clientY);
    }
  }
  function up(e: PointerEvent) {
    fingers.delete(e.pointerId);
    // Picked up and put back where it was: neither a move nor a tap.
    const putBack = !!lifted && gesture?.kind === 'node' && !gesture.moved;
    letGo();
    if (putBack) { gesture = null; return; }
    if (pinch) {
      if (fingers.size === 0) pinch = null;
      return;
    }
    const g = gesture;
    gesture = null;
    const gap = g && g.kind !== 'pan' ? gapAt(e.clientX, e.clientY) : 0;
    hoverGap = 0;
    if (g?.kind === 'link') {
      const under = document.elementFromPoint(e.clientX, e.clientY)?.closest<HTMLElement>('[data-node]');
      if (under?.dataset.node && under.dataset.node !== g.from) connect(g.from, under.dataset.node);
      else if (gap) insertAt(g.from, gap);
      pointer = null;
      hoverTarget = '';
    } else if (g?.kind === 'node' && g.moved && gap) {
      insertAt(g.id, gap);
    } else if (g && !g.moved && Math.hypot(e.clientX - g.sx, e.clientY - g.sy) < 4) {
      // Capture retargets pointerup to the canvas, not to the card clicked.
      const id = g.kind === 'node' ? g.id : g.node;
      const t = nodes.find((n) => n.id === id);
      if (t) onopen?.(t);
    }
  }

  // ---- from the box to the canvas ----
  // On a phone the sidebar would cover the canvas: it starts as a rail.
  let toolboxOpen = $state(typeof window === 'undefined' || window.innerWidth > 650);
  let find = $state('');
  let dropping = $state(false);
  function dragStart(e: DragEvent, t: SeqThread) {
    e.dataTransfer?.setData('text/x-seq', t.id);
    if (e.dataTransfer) e.dataTransfer.effectAllowed = 'move';
  }
  function entryDrag(e: DragEvent, n: SeqEntry) {
    e.dataTransfer?.setData('text/x-entry', n.id);
    if (e.dataTransfer) e.dataTransfer.effectAllowed = 'copy';
  }
  const entryTray = $derived.by(() => {
    const q = find.trim().toLowerCase();
    return entries.filter((n) => !q || `${n.text} ${n.from}`.toLowerCase().includes(q));
  });
  async function placeEntry(entry: string, at: { x: number; y: number }) {
    const id = await onentrydrop?.(entry);
    if (!id) return;
    pos[id] = { x: Math.round(at.x - W / 2), y: Math.round(at.y - H / 2) };
    if (!live.length && !staged.length) { await commit([[id]]); return; }
    if (!stagedIds.includes(id)) stagedIds = [...stagedIds, id];
  }
  function drop(e: DragEvent) {
    e.preventDefault();
    dropping = false;
    if (readonly || saving) return;
    const entry = e.dataTransfer?.getData('text/x-entry');
    if (entry) { void placeEntry(entry, toWorld(e.clientX, e.clientY)); return; }
    const id = e.dataTransfer?.getData('text/x-seq');
    const t = queue.find((q) => q.id === id);
    if (!t || nodes.some((n) => n.id === id)) return;
    const gap = gapAt(e.clientX, e.clientY);
    hoverGap = 0;
    if (gap) { insertAt(t.id, gap); return; }
    const p = toWorld(e.clientX, e.clientY);
    pos[t.id] = { x: Math.round(p.x - W / 2), y: Math.round(p.y - H / 2) };
    // The first one in an empty line needs no connection: it is step 1.
    if (!live.length && !staged.length) {
      commit([[t.id]]);
      return;
    }
    stagedIds = [...stagedIds, t.id];
  }

  /** Its place inside its parallel step (1 first), or nothing alone in it. */
  function placeIn(th: SeqThread): { at: number; of: number; li: number } | null {
    const li = layerOf.get(th.id);
    if (li === undefined || layers[li].length < 2) return null;
    return { at: layers[li].findIndex((x) => x.id === th.id) + 1, of: layers[li].length, li };
  }

  /** Move it to place `to` in its step. The step's saved positions go, so the
   *  cards flow left to right in the new order. */
  function setRank(th: SeqThread, to: number) {
    const p = placeIn(th);
    if (!p || !onrank || to === p.at) return;
    const row = layers[p.li];
    const changes = rankChanges(row.map((x) => ({ id: x.id, rank: x.rank })), th.id, to);
    for (const x of row) delete pos[x.id];
    void onrank(changes);
  }

  function stepTag(th: SeqThread) {
    const i = layerOf.get(th.id);
    if (i === undefined) return readonly ? t('unordered') : t('unconnected');
    if (plain) return t('Step {n}', { n: i + 1 });
    return i === 0 ? t('1 · Now') : i === 1 ? t('2 · Next') : t('Step {n}', { n: i + 1 });
  }
</script>

<div class="wrap" class:edge-to-edge={edgeToEdge}>
  <div class="stage">
  {#if !readonly}
    <!-- The sidebar with the SAME look as the main panel's: Skeleton
         Navigation, its own column with no background (the app gradient shows),
         full-width rows with icon and text, fixed footer. Collapsed it is
         Skeleton's rail, like the main one. -->
    <!-- On a phone the tray is a drawer, opened from the HUD (a column beside
         the canvas leaves it no room), and its rows are sent with a button:
         nothing is dragged there. -->
    {#if narrow.on && hudSlot.el}
      <Portal target={hudSlot.el}>
        <button type="button" class="hud-pool" class:on={toolboxOpen} aria-expanded={toolboxOpen}
          aria-label={entriesOn ? 'WhatsApp' : t('Unsequenced')} title={entriesOn ? 'WhatsApp' : t('Unsequenced')}
          onclick={() => (toolboxOpen = !toolboxOpen)}>
          <Icon of={entriesOn ? 'chat' : isModules ? 'bubble' : 'thread'} size="1.6rem" tint />
          {#if (entriesOn ? entries.length : tray.length)}<span class="pool-n">{entriesOn ? entries.length : tray.length}{queueMore && !entriesOn ? '+' : ''}</span>{/if}
        </button>
      </Portal>
    {/if}
    {#if narrow.on && toolboxOpen}<button type="button" class="tray-scrim" aria-label={t('Close toolbox')} onclick={() => (toolboxOpen = false)}></button>{/if}
    <Navigation layout={toolboxOpen || narrow.on ? 'sidebar' : 'rail'} class="seq-nav toolbox{narrow.on ? ` drawer${toolboxOpen ? ' open' : ''}` : ''}" role="complementary" aria-label={t('Sequence toolbox')}>
      <Navigation.Content>
        <Navigation.Header>
          <div class="brand" class:railed={!toolboxOpen}>
            <Navigation.Trigger onclick={() => (toolboxOpen = !toolboxOpen)} aria-expanded={toolboxOpen}
              aria-controls="sequence-toolbox-body" aria-label={toolboxOpen ? t('Close toolbox') : t('Open toolbox')}
              title={toolboxOpen ? t('Close toolbox') : t('Open toolbox')}>
              <Icon of={entriesOn ? 'chat' : isModules ? 'bubble' : 'thread'} size="26px" tint />
              {#if toolboxOpen}<span class="display text-base">{entriesOn ? 'WhatsApp' : t('Unsequenced')}</span>{/if}
            </Navigation.Trigger>
            <span class="n" title={entriesOn ? t('undecided entries') : t('unsequenced')}>{entriesOn ? entries.length : `${tray.length}${queueMore ? '+' : ''}`}</span>
          </div>
        </Navigation.Header>
        {#if toolboxOpen}
          {#if modes}<div class="tb-modes">{@render modes()}</div>{/if}
          <input class="input find" type="search" placeholder={t('Search…')} bind:value={find} aria-label={t('Search the sidebar')}
            autocomplete="off" data-1p-ignore data-lpignore="true" data-bwignore data-form-type="other" />
          <Navigation.Label>{entriesOn ? t('WhatsApp entries') : isModules ? t('Unsequenced modules') : t('Unsequenced threads')}</Navigation.Label>
        {/if}
        <Navigation.Group class="tb-list" id="sequence-toolbox-body">
          <Navigation.Menu>
            {#if entriesOn}
              {#each entryTray as n (n.id)}
                <Navigation.Trigger class="item" draggable="true" data-cursor="grab" ondragstart={(e: DragEvent) => entryDrag(e, n)}
                  onclick={() => onentry?.(n.id)} title={`${n.text} — ${n.from} · ${n.when} · ${t('click to read it, drag it onto the canvas to make it a task')}`}>
                  <Icon of="chat" size="26px" tint />
                  <span class="txt">
                    <Navigation.TriggerText class="iname">{n.text}</Navigation.TriggerText>
                    {#if toolboxOpen}<span class="iproj">{n.from} · {n.when}</span>{/if}
                  </span>
                </Navigation.Trigger>
              {:else}
                {#if toolboxOpen}<p class="none">{find ? t('No entry matches.') : t('Nothing new over WhatsApp.')}</p>{/if}
              {/each}
            {:else}
              {#each tray as th (th.id)}
                <!-- Click to open it (to read, edit or delete), drag it onto the canvas to place it. -->
                <div class="tray-row" class:with-trash={(toolboxOpen && !!ondelete && !readonly) || (narrow.on && !readonly)}>
                  <Navigation.Trigger class="item" draggable="true" data-cursor="grab" ondragstart={(e: DragEvent) => dragStart(e, th)}
                    onclick={() => onopen?.(th)}
                    title={`${th.name}${th.project ? ` — ${th.project}${!isModules ? ` · ${th.bubble || t('No module')}` : ''}` : ''} · ${t('click to open it, drag it onto the canvas')}`}>
                    <Icon of={isModules ? 'bubble' : 'thread'} size="26px" tint />
                    <span class="txt">
                      <Navigation.TriggerText class="iname">{th.name}</Navigation.TriggerText>
                      {#if toolboxOpen && th.project}<span class="iproj">{th.project}{#if !isModules} · {th.bubble || t('No module')}{/if}</span>{/if}
                    </span>
                  </Navigation.Trigger>
                  {#if narrow.on && !readonly}
                    <button class="tray-send" title={t('Send to the sequence')} aria-label={t('Send «{name}» to the sequence', { name: th.name })}
                      onclick={() => send(th.id)}><SendIcon class="size-5" /></button>
                  {:else if toolboxOpen && ondelete && !readonly}
                    <button class="tray-trash" title={t('Delete…')} aria-label={t('Delete «{name}»…', { name: th.name })}
                      onclick={() => ondelete?.(th)}><Icon of="trash" danger size="17px" /></button>
                  {/if}
                </div>
              {:else}
                {#if toolboxOpen}<p class="none">{t('Everything is on the canvas.')}</p>{/if}
              {/each}
              {#if queueMore && toolboxOpen}<button class="more" onclick={onqueuemore}>{t('load more')}</button>{/if}
            {/if}
          </Navigation.Menu>
        </Navigation.Group>
        {#if toolboxOpen}
          <Navigation.Footer>
            {#if !entriesOn && onnew}<button class="new" onclick={() => { find = ''; onnew?.(); }}>{t('+ new')}</button>{/if}
          </Navigation.Footer>
        {/if}
      </Navigation.Content>
    </Navigation>
  {/if}
  <!-- svelte-ignore a11y_no_static_element_interactions -->
  <div
    class="canvas"
    class:panning={gesture?.kind === 'pan'}
    data-cursor={gesture ? 'grabbing' : 'grab'}
    class:dropping
    bind:this={canvas}
    onpointerdown={down}
    onpointermove={move}
    onpointerup={up}
    onpointercancel={(e) => { fingers.delete(e.pointerId); if (!fingers.size) pinch = null; gesture = null; pointer = null; letGo(); }}
    oncontextmenu={(e) => { if (touch.on) e.preventDefault(); }}
    onwheel={wheel}
    ondragover={(e) => {
      if (readonly) return;
      e.preventDefault();
      dropping = true;
      hoverGap = (e.target as HTMLElement).closest?.('[data-gap]') ? gapAt(e.clientX, e.clientY) : 0;
    }}
    ondragleave={() => ((dropping = false), (hoverGap = 0))}
    ondrop={drop}>
    <!-- Top: the controls on the left edge and the badge in the centre (the
         third column is empty and takes no events). -->
    <div class="topbar">
      <div class="ctrl-wrap">
        <div class="ctrl">
          <button onclick={() => zoomBy(1 / 1.2)} title={t('Zoom out')}>−</button>
          <span>{Math.round(view.z * 100)}%</span>
          <button onclick={() => zoomBy(1.2)} title={t('Zoom in')}>+</button>
          <button onclick={fit} title={t('Fit all')}><span class="fit-g">⤢</span><FitIcon class="fit-i" aria-hidden="true" /></button>
          {#if !readonly}<button onclick={tidy} title={t('Tidy: each step in its row (loose nodes stay where they are)')}>≡</button>{/if}
        </div>
        {#if filters}<div class="tools">{@render filters()}</div>{/if}
      </div>
      <header class="head">
        {#if titleMenu}
          <Menu positioning={{ placement: 'bottom' }} onSelect={(e: { value: string }) => titleMenu.onselect(e.value)}>
            <Menu.Trigger>
              {#snippet element(attributes: Record<string, unknown>)}
                <button {...attributes} class="title-pick" aria-label={`${titleMenu.label}: ${titleMenu.options.find((o) => o.value === titleMenu.value)?.label ?? ''}`}>
                  <span class="pane-name display"><Glyphs text={title} tint /></span>
                  <ChevronDownIcon class="size-4 chev" aria-hidden="true" />
                </button>
              {/snippet}
            </Menu.Trigger>
            <Portal>
              <Menu.Positioner>
                <Menu.Content class="shell-menu team-menu">
                  {#each titleMenu.options as o (o.value)}
                    <Menu.Item value={o.value}>
                      <span class="face"><Icon of="people" tint /></span>
                      <Menu.ItemText>{o.label}</Menu.ItemText>
                      {#if o.value === titleMenu.value}<CheckIcon class="size-4 check" aria-label={t('current')} />{/if}
                    </Menu.Item>
                  {/each}
                </Menu.Content>
              </Menu.Positioner>
            </Portal>
          </Menu>
        {:else}
          <span class="pane-name display"><Glyphs text={title} tint /></span>
        {/if}
        <span class="count" title={t('steps in the sequence')}>{layers.length}</span>
        {#if saving}<Loading compact label={t('Saving sequence')} />{/if}
        {#if saveError}<span class="sync" role="alert">{saveError}</span>{/if}
      </header>
    </div>

    <div class="world" style:transform="translate({view.x}px, {view.y}px) scale({view.z})">
      {#each parallel as group (group.step)}
        <div class="parallel-group" class:current={group.step === 0}
          style:left="{group.x}px" style:top="{group.y}px"
          style:width="{group.width}px" style:height="{group.height}px">
          <span class="group-label" id="parallel-step-{group.step}">
            <b>{t('∥ In parallel')}</b>
            <span>{t('Step {n}', { n: group.step + 1 })} · {group.count} {noun}</span>
          </span>
        </div>
      {/each}
      <svg class="edges" aria-hidden="true">
        <defs>
          <marker id="seq-arrow" viewBox="0 0 10 10" refX="8" refY="5" markerWidth="7" markerHeight="7" orient="auto-start-reverse">
            <path d="M 0 0 L 10 5 L 0 10 z" fill="currentColor" />
          </marker>
        </defs>
        {#each net.links as l (l.key)}
          <g class="link" class:cuttable={!!l.cut && !readonly} class:picked={!!l.cut && !!cut?.ids.includes(l.cut)}>
            <path class="line" d={bend(l.from, l.to)} marker-end={l.arrow ? 'url(#seq-arrow)' : undefined} />
            {#if l.cut && !readonly}<path class="hit" d={bend(l.from, l.to)} data-cut={l.cut} />{/if}
          </g>
        {/each}
        {#if gesture?.kind === 'link' && pointer}
          {@const f = nodes.find((n) => n.id === (gesture as { from: string }).from)}
          {#if f}
            <path class="draft" d={curve(at(f), { x: pointer.x - W / 2, y: pointer.y + 6 })} marker-end="url(#seq-arrow)" />
          {/if}
        {/if}
      </svg>
      <!-- The gaps between steps: dropping a task there (dragged, from its «+»
           or from the box) inserts it as a new step in between. -->
      {#if !readonly}
        {#each net.gaps as g (g.at)}
          <div class="gap" class:armed={dropping || gesture?.kind === 'link' || (gesture?.kind === 'node' && gesture.moved)}
            class:hot={hoverGap === g.at} data-gap={g.at} style:left="{g.x}px" style:top="{g.y}px"
            title={t('Click to cut · drop a task here to insert it as a new step between these')}>
            <span>{t('+ step')}</span>
          </div>
        {/each}
      {/if}
      {#if cut}
        <div class="cut" style:left="{cut.x}px" style:top="{cut.y}px">
          {#each cut.ids as id (id)}
            {@const who = nodes.find((n) => n.id === id)}
            <button onclick={() => cutLink(id)}
              title={t('«{name}» leaves the sequence and stays loose on the canvas', { name: who?.name ?? '' })}>
              ✂ {cut.ids.length > 1 ? t('cut «{name}»', { name: who?.name ?? '' }) : t('cut')}
            </button>
          {/each}
        </div>
      {/if}

      {#if readonly && unordered.length}
        {@const cols = Math.min(looseCols, unordered.length)}
        <span class="loose-label" style:left="{-((cols - 1) / 2) * (W + 40)}px" style:top="{looseTop - 34}px">{t('Unordered')} · {unordered.length} {noun}</span>
      {/if}
      {#each nodes as th (th.id)}
        {@const p = at(th)}
        {@const li = layerOf.get(th.id)}
        <div
          class="node"
          class:clickable={!!onopen}
          class:now={li === 0 && !plain}
          class:loose={li === undefined}
          class:parallel-node={li !== undefined && layers[li].length > 1}
          class:target={hoverTarget === th.id}
          class:review={!!th.review && !th.done}
          class:moving={gesture?.kind === 'node' && gesture.id === th.id}
          class:lifted={lifted === th.id}
          data-node={th.id}
          style:left="{p.x}px"
          style:top="{p.y}px"
          style:width="{W}px">
          <!-- In review: a tag hung over the card's top-right corner by a
               dashed stem, clear of the line coming into its top centre. -->
          {#if th.review && !th.done}
            <span class="review-tag" title={t('Waiting for a review')}><span class="in-review">👀 {t('In review')}</span><span class="stem" aria-hidden="true"></span></span>
          {/if}
          <div class="top">
            {#if !plain}
              {@const place = placeIn(th)}
              {#if place}
                {#if !readonly && onrank}
                  <!-- A menu, not a native select: its trigger is a button, which the
                       canvas leaves alone instead of taking the press for the card. -->
                  <Menu positioning={{ placement: 'bottom-start' }} onSelect={(e: { value: string }) => setRank(th, Number(e.value))}>
                    <Menu.Trigger>
                      {#snippet element(attributes: Record<string, unknown>)}
                        <button {...attributes} class="order pick" title={t('Order in this step: which goes first')}
                          aria-label={t('Order of «{name}» in its step', { name: th.name })}>{place.at}.<ChevronDownIcon class="size-3" aria-hidden="true" /></button>
                      {/snippet}
                    </Menu.Trigger>
                    <Portal>
                      <Menu.Positioner>
                        <Menu.Content class="shell-menu order-menu">
                          {#each Array.from({ length: place.of }, (_, i) => i + 1) as n (n)}
                            <Menu.Item value={String(n)}>
                              <Menu.ItemText>{n === 1 ? t('{n}. first', { n }) : `${n}.`}</Menu.ItemText>
                              {#if n === place.at}<CheckIcon class="size-4 check" aria-label={t('current')} />{/if}
                            </Menu.Item>
                          {/each}
                        </Menu.Content>
                      </Menu.Positioner>
                    </Portal>
                  </Menu>
                {:else}
                  <span class="order" title={t('Order in this step: which goes first')}>{place.at}.</span>
                {/if}
              {/if}
            {/if}
            <span class="step">{stepTag(th)}</span>
            {#if plain}
              <!-- The proposal: the project at the top right; priority and module, at the foot. -->
              {#if th.project}<span class="proj top-proj" title={th.project}>{#if th.workspace && projectColors.get(th.workspace)}<span class="swatch" style:background={projectColors.get(th.workspace)}></span>{/if}{th.project}</span>{/if}
            {/if}
            <!-- On the right, together: its priority, then its two verbs. Delete is
                 the app's danger trash (Icon `danger`), always shown; back to the
                 tray is an arrow, not a ✕, so it does not read as delete. -->
            <span class="acts">
              {#if !plain && th.priority}<span class="prio p-{th.priority.toLowerCase()}">{th.priority}</span>{/if}
              {#if !readonly && ondelete}<button class="trash-btn" title={t('Delete…')} aria-label={t('Delete «{name}»…', { name: th.name })}
                onclick={() => ondelete?.(th)}><Icon of="trash" danger size="15px" /></button>{/if}
              {#if !readonly}<button class="x"
                title={li === undefined ? t('Remove from the canvas') : t('Take out of the sequence')}
                aria-label={li === undefined ? t('Remove from the canvas') : t('Take out of the sequence')}
                onclick={() => remove(th.id)}><BackIcon class="size-3.5" aria-hidden="true" /></button>{/if}
            </span>
          </div>
          <button class="name" class:two={plain} title={th.name}
            aria-describedby={li !== undefined && layers[li].length > 1 ? `parallel-step-${li}` : undefined}
            onclick={() => onopen?.(th)}><span class="name-text">{th.name}</span></button>
          {#if !plain && (th.project || !isModules)}<span class="where" title={[th.project, !isModules ? th.bubble || t('No module') : ''].filter(Boolean).join(' · ')}>{#if th.workspace && projectColors.get(th.workspace)}<span class="swatch" style:background={projectColors.get(th.workspace)}></span>{/if}<span class="proj">{th.project}</span>{#if !isModules}<span class="sep" aria-hidden="true">·</span><span class="mod">{th.bubble || t('No module')}</span>{/if}</span>{/if}
          <div class="foot">
            {#if plain}
              {#if th.priority}<span class="prio p-{th.priority.toLowerCase()}">{th.priority}</span>{/if}
              {#if !isModules}<span class="mod foot-mod" title={th.bubble || t('No module')}>{th.bubble || t('No module')}</span>{/if}
            {/if}
            <span class="faces">
              {#each th.assignees.slice(0, 3) as a (a.id)}
                {#if a.avatar}<img src={a.avatar} alt={a.name} title={a.name} />{:else}<span title={a.name}>{a.name.slice(0, 1)}</span>{/if}
              {/each}
            </span>
            {#if li !== undefined && !readonly && oncomplete}
              <button class="done" onclick={() => oncomplete?.(th.id)}><Glyphs text={completeLabel} /></button>
            {/if}
          </div>
          <!-- The «+»: holding it and dropping on another node says «that one goes after». -->
          {#if !readonly}<button class="plus" disabled={saving} title={t('Hold and drop on another node: it goes after this one')}
            onpointerdown={(e) => startLink(e, th.id)}>+</button>{/if}
        </div>
      {/each}
      {#if !loading && !nodes.length}
        <!-- At the canvas origin, not stuck to the screen: it moves with it,
             as in My space. -->
        <div class="origin">
          <Icon of="compass" size="3.5rem" tint />
          <p>{readonly ? t('There are no steps of this sequence within your reach yet.') : t('Drag {what} from the box to build the sequence. The first one you drop is step 1.', { what: noun })}</p>
        </div>
      {/if}
    </div>

    {#if loading}<div class="loading-layer"><Loading /></div>{/if}

    {#if readonly && modes}<div class="read-modes">{@render modes()}</div>{/if}
  </div>
  </div>
</div>

<style>
  .read-modes { position: absolute; left: 1rem; top: 1rem; z-index: 5; max-width: calc(50% - 7rem); }
  .loading-layer { position: absolute; inset: 0; pointer-events: none; }
  @media (max-width: 1000px) { .read-modes { top: 4.75rem; max-width: min(18rem, calc(100% - 2rem)); } }
  .wrap { display: flex; flex-direction: column; height: 100%; min-height: 0; }
  .topbar {
    position: absolute; top: 1rem; left: 1rem; right: 1rem; z-index: 4;
    display: grid; grid-template-columns: minmax(0, 1fr) auto minmax(0, 1fr); align-items: center; gap: 0.6rem;
    pointer-events: none;
  }
  .topbar > * { pointer-events: auto; }
  .topbar > .ctrl-wrap { grid-column: 1; justify-self: start; position: relative; }
  .tools { position: absolute; top: 50%; left: calc(100% + 0.5rem); transform: translateY(-50%); }
  .topbar > .head { grid-column: 2; max-width: none; }
  .head {
    position: relative;
    display: flex;
    align-items: center;
    gap: 0.5rem;
    min-height: 42px;
    max-width: calc(100% - 2rem);
    flex-wrap: wrap;
    justify-content: center;
    padding: 0.5rem 0.9rem;
    border: 1px solid var(--line);
    border-radius: 26px;
    background: var(--surface-solid);
    box-shadow: 0 4px 16px rgb(0 0 0 / 0.16);
    cursor: default;
  }
  .pane-name { font-size: 1.5rem; white-space: nowrap; }
  .title-pick { display: inline-flex; align-items: center; gap: 0.35rem; padding: 0 0.2rem 0 0; border-radius: 12px; }
  .title-pick:hover { color: var(--accent); }
  .title-pick:focus-visible { outline: 2px solid var(--accent); outline-offset: 3px; }
  .title-pick :global(.chev) { color: var(--muted); }
  .count { padding: 0 0.45rem; border-radius: 999px; background: var(--hover); font-size: 0.75rem; }
  .sync { font-size: 0.76rem; color: var(--muted); }

  .plus:disabled { opacity: 0.5; cursor: wait; }

  /* The canvas: no grid of its own. The cards lie on the backdrop's grain,
     under a soft light, like the Blobs, 3D and Buoyancy views. */
  .canvas {
    position: relative;
    flex: 1;
    min-height: 0;
    overflow: hidden;
    background: radial-gradient(ellipse at 50% 45%, color-mix(in oklab, var(--surface-solid) 70%, transparent), transparent 75%);
    cursor: grab;
    touch-action: none;
    /* A trackpad gesture reaching the edge does not bounce the whole pane. */
    overscroll-behavior: contain;
    user-select: none;
    -webkit-user-select: none;
  }
  .canvas.panning { cursor: grabbing; }
  .canvas.dropping { box-shadow: inset 0 0 0 2px color-mix(in oklab, var(--accent) 50%, transparent); }
  .world { position: absolute; left: 0; top: 0; transform-origin: 0 0; }
  .parallel-group {
    position: absolute;
    border: 1px dashed color-mix(in oklab, var(--accent) 48%, var(--line));
    border-radius: 20px;
    background: color-mix(in oklab, var(--accent) 5%, transparent);
    pointer-events: none;
  }
  .parallel-group.current { border-color: var(--accent); background: color-mix(in oklab, var(--accent) 8%, transparent); }
  .group-label {
    position: absolute;
    left: 18px;
    top: 8px;
    z-index: 1;
    display: flex;
    align-items: center;
    gap: 0.7rem;
    padding: 0.15rem 0.45rem;
    border: 1px solid var(--line);
    border-radius: 999px;
    background: var(--surface-solid);
    font-size: 0.72rem;
    color: var(--muted);
  }
  .group-label b { color: var(--accent); font-weight: 750; }
  .parallel-node:not(.now) { border-color: color-mix(in oklab, var(--accent) 36%, var(--line)); }
  .edges { position: absolute; left: 0; top: 0; width: 1px; height: 1px; overflow: visible; color: var(--muted); pointer-events: none; }
  /* Only the strokes: the marker's triangle is filled. */
  .edges .link path, .edges path.draft { fill: none; }
  .edges .line { stroke: currentColor; stroke-width: 1.8; opacity: 0.7; }
  .edges .hit { stroke: transparent; stroke-width: 16; pointer-events: stroke; cursor: pointer; }
  .edges .cuttable:hover, .edges .picked { color: var(--accent); }
  .edges .cuttable:hover .line, .edges .picked .line { opacity: 1; stroke-width: 2.4; }
  .edges .picked .line { stroke-dasharray: 6 4; }
  .edges path.draft { stroke: var(--accent); color: var(--accent); stroke-width: 1.8; stroke-dasharray: 6 5; }
  /* The knot between two steps. At rest it is a dot; while something is being
     dragged, a pill to drop it on. */
  .gap {
    position: absolute; z-index: 2; width: 10px; height: 10px; transform: translate(-50%, -50%);
    display: grid; place-items: center; border-radius: 999px;
    background: color-mix(in oklab, var(--muted) 70%, transparent);
    transition: width 0.12s ease, height 0.12s ease, background-color 0.12s ease;
  }
  /* The dot is small; the click target is not. */
  .gap::before { content: ''; position: absolute; inset: -9px; border-radius: 999px; }
  .gap:not(.armed) { cursor: pointer; }
  .gap:not(.armed):hover { background: var(--accent); }
  .gap span { display: none; font-size: 0.72rem; font-weight: 750; white-space: nowrap; }
  .gap.armed {
    width: auto; height: 30px; padding: 0 0.7rem; border: 1px dashed var(--accent);
    background: var(--surface-solid); color: var(--accent);
  }
  .gap.armed span { display: inline; }
  .gap.hot { background: var(--accent); color: white; border-style: solid; }
  .cut {
    position: absolute; z-index: 4; transform: translate(-50%, -50%);
    display: flex; flex-direction: column; align-items: center; gap: 0.25rem;
  }
  .cut button {
    max-width: 16rem; overflow: hidden; text-overflow: ellipsis;
    padding: 0.2rem 0.6rem; border: 1px solid var(--accent); border-radius: 999px;
    background: var(--surface-solid); color: var(--accent); font-size: 0.75rem; font-weight: 700;
    white-space: nowrap; box-shadow: 0 4px 12px rgb(0 0 0 / 0.2); cursor: pointer;
  }
  .cut button:hover { background: var(--accent); color: white; }

  /* In review: done by its author, waiting for someone else. A violet edge
     and tint, and the pill, so it reads apart from what is still being made. */
  .node.review {
    border-color: color-mix(in oklab, #7c5cff 70%, var(--line));
    background: color-mix(in oklab, #7c5cff 10%, var(--surface-solid));
    box-shadow: 0 0 0 1px color-mix(in oklab, #7c5cff 45%, transparent), 0 8px 22px -12px rgb(124 92 255 / 0.55);
  }
  .review-tag {
    position: absolute; bottom: 100%; right: 1.1rem; z-index: 1;
    display: flex; flex-direction: column; align-items: center; pointer-events: none;
  }
  .review-tag .stem { width: 0; height: 12px; border-left: 2px dashed #7c5cff; }
  .in-review {
    flex: none; box-shadow: 0 4px 12px -4px rgb(124 92 255 / 0.6); padding: 0.05rem 0.45rem; border-radius: 999px; background: #7c5cff; color: white;
    font-size: 0.66rem; font-weight: 800; white-space: nowrap;
  }
  .node {
    position: absolute;
    height: 128px;
    display: flex;
    flex-direction: column;
    gap: 0.35rem;
    padding: 0.55rem 0.7rem 0.6rem;
    border: 1px solid var(--line);
    border-radius: 14px;
    background: var(--surface-solid);
    box-shadow: 0 8px 22px rgb(0 0 0 / 0.18);
    cursor: grab;
    user-select: none;
    transition: border-color 0.16s ease, background-color 0.16s ease, box-shadow 0.16s ease;
  }
  .node.moving { cursor: grabbing; z-index: 3; box-shadow: 0 14px 34px rgb(0 0 0 / 0.3); }
  /* Picked up by a held finger: it rises, so it is clear it now follows. */
  .node.lifted { scale: 1.05; box-shadow: 0 22px 44px rgb(0 0 0 / 0.38), 0 0 0 2px var(--accent); transition: scale 0.14s ease; }
  .node.now { border-color: color-mix(in oklab, var(--accent) 60%, var(--line)); box-shadow: 0 0 0 3px color-mix(in oklab, var(--accent) 18%, transparent), 0 8px 22px rgb(0 0 0 / 0.18); }
  .node.loose { border-style: dashed; }
  .node.clickable:not(.moving):is(:hover, :focus-within) {
    border-color: var(--accent);
    background: color-mix(in oklab, var(--accent) 5%, var(--surface-solid));
    box-shadow: 0 0 0 3px color-mix(in oklab, var(--accent) 24%, transparent), 0 12px 28px rgb(0 0 0 / 0.24);
  }
  .node.clickable:is(:hover, :focus-within) .name { color: var(--accent); }
  .node.target { border-color: var(--accent); box-shadow: 0 0 0 3px color-mix(in oklab, var(--accent) 35%, transparent); }
  .top { display: flex; align-items: center; gap: 0.4rem; }
  .step { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-size: 0.68rem; font-weight: 800; letter-spacing: 0.06em; text-transform: uppercase; color: var(--faint); }
  .acts { flex: none; margin-left: auto; display: inline-flex; align-items: center; gap: 0.3rem; }
  .node.now .step { color: var(--accent); }
  .prio { padding: 0 0.35rem; border-radius: 5px; font-size: 0.66rem; font-weight: 800; color: white; background: var(--muted); }
  .p-p1 { background: oklch(0.55 0.2 25); }
  .p-p2 { background: oklch(0.6 0.16 55); }
  .p-p3 { background: oklch(0.6 0.12 95); }
  .p-p4 { background: oklch(0.55 0.12 150); }
  /* Its order inside a parallel step: the number a person reads first. */
  .order {
    flex: none;
    min-width: 1.7rem;
    padding: 0.05rem 0.3rem;
    border: 1px solid color-mix(in oklab, var(--accent) 45%, transparent);
    border-radius: 7px;
    background: color-mix(in oklab, var(--accent) 16%, transparent);
    color: var(--text);
    font-size: 0.78rem;
    font-weight: 800;
    text-align: center;
  }
  .x { display: inline-grid; place-items: center; padding: 0.15rem; border: 0; border-radius: 6px; background: none; color: var(--faint); cursor: pointer; }
  .x:hover { color: var(--text); background: var(--hover); }
  /* Delete sits before the ✕, faint until the card is hovered: it is the rarer
     and the heavier of the two, so it does not shout. */
  /* Delete: the app's danger icon button (as the Brain's): round, clear, a
     red tint on hover. Not called `del`: Skeleton has a utility by that name
     (a red block with a "−" before it, for deleted text). */
  .trash-btn {
    display: inline-grid;
    place-items: center;
    width: 1.45rem;
    height: 1.45rem;
    padding: 0;
    border: 0;
    border-radius: 999px;
    background: transparent;
    transition: background 0.15s ease;
  }
  .trash-btn:hover, .trash-btn:focus-visible { background: color-mix(in oklab, var(--color-error-500) 14%, transparent); }
  .order.pick { display: inline-flex; align-items: center; gap: 0.1rem; cursor: pointer; }
  .order.pick:hover { background: color-mix(in oklab, var(--accent) 26%, transparent); }
  .tray-row { position: relative; }
  /* Room at the end of the row for its trash: the name stops before it. */
  .tray-row.with-trash :global(.item) { padding-right: 2.3rem; }
  .tray-trash {
    position: absolute;
    top: 50%;
    right: 0.35rem;
    translate: 0 -50%;
    display: inline-grid;
    place-items: center;
    width: 1.7rem;
    height: 1.7rem;
    padding: 0;
    border: 0;
    border-radius: 999px;
    background: transparent;
    opacity: 0;
    transition: opacity 0.15s ease, background 0.15s ease;
  }
  .tray-row:hover .tray-trash, .tray-trash:focus-visible { opacity: 1; }
  .tray-trash:hover { background: color-mix(in oklab, var(--color-error-500) 14%, transparent); }
  /* The name ends in «…», whole lines only; the full name is in the title.
     The clamp is on the inner span: a button ignores `-webkit-line-clamp`,
     and the card (fixed height) used to shrink it and cut a line in half.
     One line where the project line shows (two do not fit in the card), two
     in a plain card, which has the room. */
  .name {
    flex: none;
    min-width: 0;
    border: 0;
    background: none;
    padding: 0;
    color: var(--text);
    font-size: 0.95rem;
    font-weight: 700;
    text-align: left;
    line-height: 1.25;
    cursor: pointer;
  }
  .name-text { display: block; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .name.two .name-text {
    display: -webkit-box; -webkit-line-clamp: 2; line-clamp: 2; -webkit-box-orient: vertical;
    white-space: normal; overflow-wrap: anywhere;
  }
  .name:hover { color: var(--accent); }
  .foot { display: flex; align-items: center; gap: 0.4rem; min-height: 1.4rem; margin-top: auto; }
  .where { display: flex; align-items: center; min-width: 0; font-size: 0.72rem; color: var(--muted); white-space: nowrap; overflow: hidden; }
  /* Project and module share the line; either one is cut with «…». */
  .where .proj { flex: 0 1 auto; min-width: 2.5rem; overflow: hidden; text-overflow: ellipsis; }
  .where .mod { flex: 1 1 auto; }
  .where .sep { margin: 0 0.3rem; }
  .mod { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .foot .faces { margin-right: auto; }
  .top-proj { margin-left: auto; max-width: 62%; min-width: 0; overflow: hidden; text-overflow: ellipsis; }
  .foot-mod { flex: 1 1 auto; font-size: 0.74rem; color: var(--muted); }
  .foot-mod + .faces { margin-right: 0; }
  .swatch { flex: none; display: inline-block; width: 0.55rem; height: 0.55rem; border-radius: 999px; margin-right: 0.3rem; vertical-align: middle; }
  .proj { padding: 0 0.45rem; border-radius: 999px; background: var(--hover); color: var(--muted); font-size: 0.7rem; white-space: nowrap; }
  .faces { display: flex; }
  .faces img, .faces span {
    width: 20px; height: 20px; margin-left: -4px; border-radius: 999px; border: 2px solid var(--surface-solid);
    background: var(--hover); font-size: 0.62rem; display: grid; place-items: center; object-fit: cover;
  }
  .done { margin-left: auto; border: 0; background: none; color: var(--muted); font-size: 0.76rem; cursor: pointer; }
  .done:hover { color: var(--text); }
  /* The «+», hanging below the node. */
  .plus {
    position: absolute;
    left: 50%;
    bottom: -14px;
    width: 26px;
    height: 26px;
    margin-left: -13px;
    display: grid;
    place-items: center;
    border: 1px solid color-mix(in oklab, var(--accent) 55%, var(--line));
    border-radius: 999px;
    background: var(--surface-solid);
    color: var(--accent);
    font-weight: 800;
    cursor: crosshair;
    box-shadow: 0 3px 8px rgb(0 0 0 / 0.2);
    transition: transform 0.12s ease;
  }
  .plus:hover { transform: scale(1.18); background: var(--accent); color: white; }

  .origin { position: absolute; left: 0; top: 0; width: 22rem; transform: translate(-50%, -50%); display: grid; justify-items: center;
    gap: 0.7rem; color: var(--muted); text-align: center; pointer-events: none; }

  .ctrl {
    display: flex;
    align-items: center;
    gap: 0.2rem;
    padding: 0.2rem;
    border: 1px solid var(--line);
    border-radius: 999px;
    background: var(--surface-solid);
    font-size: 0.78rem;
    box-shadow: 0 4px 14px rgb(0 0 0 / 0.15);
  }
  .ctrl button { width: 26px; height: 26px; border: 0; border-radius: 999px; background: none; color: var(--text); cursor: pointer; }
  .ctrl button:hover { background: var(--hover); }
  .ctrl span { min-width: 2.8rem; text-align: center; color: var(--muted); }

  .stage { flex: 1; min-height: 0; display: flex; }
  .loose-label {
    position: absolute; font-size: 0.78rem; font-weight: 700; color: var(--muted);
    letter-spacing: 0.04em; text-transform: uppercase; white-space: nowrap;
  }
  .stage > .canvas { min-width: 0; }
  /* The column, with the main sidebar's rules (Shell.svelte): no background, a
     line on the right, the content as a flex column, the LIST is what scrolls
     and the footer stays fixed at the bottom. */
  .wrap :global(.seq-nav) { flex: none; display: flex; flex-direction: column; overflow: hidden; height: auto; border-right: 1px solid var(--line); background: transparent; cursor: default; }
  .wrap :global(.seq-nav [data-part='content'][data-layout='sidebar']) { flex: 1 1 auto; min-height: 0; display: flex; flex-direction: column; align-items: stretch; gap: 0.75rem; }
  .wrap :global(.seq-nav .tb-list) {
    flex: 1 1 auto; min-height: 0; overflow-y: auto; overflow-x: hidden; width: auto;
    margin-inline: -1rem; padding-inline: 1rem 1.5rem;
    scrollbar-width: thin; scrollbar-color: color-mix(in oklab, var(--muted) 35%, transparent) transparent;
  }
  .wrap :global(.seq-nav[data-layout='rail'] .tb-list) { display: flex; flex-direction: column; gap: 1rem; margin-inline: 0; padding-inline: 0; scrollbar-width: none; }
  .wrap :global(.seq-nav[data-layout='rail'] .tb-list::-webkit-scrollbar) { display: none; }
  /* Skeleton centres the rail menu vertically; a list starts at the top. */
  .wrap :global(.seq-nav[data-layout='rail'] [data-part='menu']) { flex: none; justify-content: flex-start; }
  .wrap :global(.seq-nav [data-part='footer']) { margin-top: auto; align-self: stretch; width: 100%; padding-top: 0.4rem; border-top: 1px solid var(--line); display: flex; flex-direction: column; gap: 0.4rem; }
  .brand { display: flex; align-items: center; gap: 0.4rem; min-width: 0; }
  .brand.railed { flex-direction: column; gap: 0.2rem; }
  .brand > :global(button:first-child) { flex: 0 1 auto; width: auto; min-width: 0; }
  .n { flex: none; padding: 0.05rem 0.45rem; border-radius: 999px; background: var(--hover); color: var(--muted); font-size: 0.72rem; font-weight: 700; }
  .tb-modes { flex: none; }
  .help { flex: none; margin: 0; color: var(--faint); font-size: 0.72rem; line-height: 1.45; }
  .new { flex: none; padding: 0.45rem; border-radius: 8px; }
  .new:hover { background: var(--hover); }
  @media (max-width: 650px) {
    /* On a phone the row does not fit: each piece goes back to its corner. */
    .topbar { display: contents; }
    .head { position: absolute; z-index: 4; top: 1rem; right: 1rem; max-width: calc(100% - 2rem); }
    .ctrl-wrap { position: absolute; z-index: 4; bottom: 6rem; right: 1rem; }
    /* In that corner, the filters go to its left. */
    .tools { left: auto; right: calc(100% + 0.5rem); }
    .edge-to-edge .head { top: 4rem; }
    .edge-to-edge .read-modes { top: 8rem; }
    .edge-to-edge .ctrl-wrap { bottom: 13rem; }
  }
  /* A phone: the tray as a drawer from the left, over a scrim, opened from
     the HUD; the canvas has the whole width. Of the zoom pill only fit (and
     tidy) stay: two fingers zoom. */
  @media (max-width: 720px) {
    .wrap :global(.seq-nav.drawer) {
      position: fixed; inset: 0 auto 0 0; z-index: var(--z-drawer); width: min(85vw, 20rem);
      padding: var(--safe-t) 0.75rem var(--safe-b); background: var(--surface-solid); border-right: 0;
      box-shadow: 0 0 40px rgb(0 0 0 / 0.35); transform: translateX(-105%); transition: transform 0.2s ease;
    }
    .wrap :global(.seq-nav.drawer.open) { transform: none; }
    .ctrl > :is(button:first-child, span, button:nth-child(3)) { display: none; }
    .ctrl { padding: 3px; }
    .ctrl button { width: 34px; height: 34px; display: grid; place-items: center; font-size: 1rem; }
    /* One row, as My Space: the title on the left at My Space's size, fit,
       tidy and the filters on the right at its height. */
    .topbar { display: flex; flex-direction: row; align-items: center; gap: 0.5rem; }
    .head, .edge-to-edge .head { position: relative; inset: auto; order: 1; flex: 0 1 auto; min-width: 0; max-width: none; flex-wrap: nowrap; justify-content: flex-start; }
    .pane-name { font-size: 1.15rem; overflow: hidden; text-overflow: ellipsis; }
    .title-pick { min-width: 0; }
    .ctrl-wrap, .edge-to-edge .ctrl-wrap { position: relative; inset: auto; order: 2; margin-left: auto; display: flex; align-items: center; gap: 0.5rem; }
    .tools { position: static; transform: none; }
    .read-modes, .edge-to-edge .read-modes { top: calc(var(--under-top, 0px) + 1rem + 42px + 0.6rem); }
    /* Under a screen's floating header (the Planner's), below it. */
    .topbar { top: calc(var(--under-top, 0px) + 1rem); }
  }
  .tray-scrim { position: fixed; inset: 0; z-index: var(--z-drawer-scrim); border: 0; background: rgb(0 0 0 / 0.45); }
  .hud-pool {
    position: relative; display: grid; place-content: center; width: var(--hud-size); height: var(--hud-size);
    border: 1px solid var(--line); border-radius: 999px; background: var(--surface-solid);
    box-shadow: 0 6px 20px rgb(0 0 0 / 0.18);
  }
  .hud-pool.on { border-color: var(--accent); }
  .pool-n {
    position: absolute; top: -0.3rem; right: -0.35rem; min-width: 1.15rem; height: 1.15rem; padding: 0 0.3rem;
    display: grid; place-content: center; border-radius: 999px; background: var(--accent);
    color: var(--color-primary-contrast-500, white); font-size: 0.66rem; font-weight: 800;
  }
  .tray-send {
    position: absolute; top: 50%; right: 0.25rem; translate: 0 -50%; display: grid; place-items: center;
    width: 2.25rem; height: 2.25rem; border: 0; border-radius: 999px; background: var(--hover); color: var(--accent);
  }
  @media (prefers-reduced-motion: reduce) { .node, .wrap :global(.toolbox) { transition: none; } }
  .find { font-size: 0.82rem; }
  /* A row like the main sidebar's: Skeleton's trigger taking all the remaining
     width, a 26 px icon and the name in base text. Never horizontal scroll: the
     name uses two lines and breaks even without spaces; the rest, one line with
     «…». The full text stays in the title. */
  .wrap :global(.seq-nav[data-layout='sidebar'] .item) { flex: none; width: 100%; min-width: 0; gap: 0.6rem; text-align: left; white-space: normal; }
  .txt { display: flex; flex-direction: column; min-width: 0; flex: 1; }
  .wrap :global(.seq-nav[data-layout='sidebar'] .iname) {
    display: -webkit-box; -webkit-line-clamp: 2; line-clamp: 2; -webkit-box-orient: vertical; overflow: hidden; overflow-wrap: anywhere; line-height: 1.25;
  }
  .wrap :global(.seq-nav[data-layout='rail'] .txt) { align-items: center; max-width: 100%; }
  .wrap :global(.seq-nav[data-layout='rail'] .iname) { display: block; max-width: 100%; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .iproj { display: block; max-width: 100%; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; color: var(--muted); font-size: 0.78rem; font-weight: 400; }
  .none { color: var(--faint); font-size: 0.8rem; padding: 0.4rem; }
  .more, .new { border: 0; background: none; color: var(--accent); font-size: 0.8rem; cursor: pointer; }
</style>
