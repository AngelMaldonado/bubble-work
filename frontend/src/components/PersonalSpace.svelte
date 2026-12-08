<script lang="ts">
  // My space: a personal infinite canvas with post-its.
  //
  // Each note keeps where it is (x, y) and its width on the SERVER, so the
  // board you arranged follows you to another computer. The view (pan/zoom)
  // belongs to this browser. Nobody else reads it —not even a lead—: the
  // server's rules say so; this screen only draws it.
  //
  // Gestures copy the sequencer: dragging the background moves the canvas,
  // dragging a note moves it, a click without moving opens it for writing; the
  // wheel scrolls and ⌘/Ctrl+wheel zooms around the pointer.
  import { onDestroy, tick } from 'svelte';
  import { api, type PersonalAsset, type PersonalNote, type Workspace } from '../lib/api';
  import { NOTE_COLORS, NOTE_COLOR_NAMES, projectColors, safeColor } from '../lib/projectColors.svelte';
  import { toggleMarkdownTodo } from '../lib/markdownTodo';
  import { vimPref } from '../lib/vim.svelte';
  import Loading from './Loading.svelte';
  import Prose from './Prose.svelte';
  import MarkdownField from './MarkdownField.svelte';
  import Icon from './Icon.svelte';
  import Confirm, { type Doom } from './Confirm.svelte';
  import { t } from '../lib/i18n';
  import FitIcon from '@lucide/svelte/icons/maximize-2';
  import SaveState from './SaveState.svelte';
  import { tick as haptic } from '../lib/haptics';
  import { untrack } from 'svelte';
  import { Autosave } from '../lib/autosave.svelte';
  import { alignBoxes, bounds, fitView, healthyView, num, pinchView, pushBelow as pushedBelow, saneView, toWorld as worldAt, zoomAround, type Align, type View } from '../lib/canvas';

  let { workspaces = [] }: { workspaces?: Workspace[] } = $props();

  // h = 0: as tall as its text. If it was given a height, the text scrolls inside.
  const W0 = 240, WMIN = 180, WMAX = 1200, HMIN = 140, HMAX = 1600, EDIT_W = 560;
  const owner = api.me?.id ?? '';
  const key = (k: string) => `bubble.space.${owner || 'local'}.${k}`;
  function readLS<T>(k: string, fallback: T): T {
    try { const v = localStorage.getItem(key(k)); return v ? (JSON.parse(v) as T) : fallback; } catch { return fallback; }
  }
  function writeLS(k: string, v: unknown) { try { localStorage.setItem(key(k), JSON.stringify(v)); } catch { /* no storage */ } }

  // A number that is not one must not reach a transform (`num`, lib/canvas).
  const Z_MIN = 0.3, Z_MAX = 2;
  const sane = (v: Partial<View> | null | undefined): View => saneView(v, Z_MIN, Z_MAX);
  const healthy = (v: Partial<View> | null) => healthyView(v, Z_MIN, Z_MAX);
  const norm = (n: PersonalNote, i = 0): PersonalNote => ({
    ...n,
    x: num(n.x, (i % 4) * 280), y: num(n.y, Math.floor(i / 4) * 300),
    w: Math.min(WMAX, Math.max(WMIN, num(n.w, W0) || W0)),
    h: num(n.h, 0) > 0 ? Math.min(HMAX, Math.max(HMIN, num(n.h, 0))) : 0,
  });

  let notes = $state<PersonalNote[]>([]);
  let assets = $state<PersonalAsset[]>([]);
  let html = $state<Record<string, string>>({});
  let token = $state('');
  let loaded = $state(false);
  let error = $state('');
  let saving = $state(0);
  let busy = $state('');
  let doom = $state<Doom>(null);
  let stopped = false;
  let generation = 0;
  const current = (turn: number) => !stopped && turn === generation && api.me?.id === owner;

  /** Which note dropdown is open: `c:<id>` colour, `p:<id>` project. */
  let menuFor = $state('');
  // Leftovers of the toolbox that no longer exists: a saved filter hid notes
  // with nowhere to remove it.
  try { localStorage.removeItem(key('only')); localStorage.removeItem(key('toolbox')); } catch { /* no storage */ }

  const projectName = (id: string) => workspaces.find((w) => w.id === id)?.name ?? '';
  const filesOf = (note: string) => assets.filter((a) => a.note === note);
  const shown = $derived(notes);

  async function render(n: PersonalNote) {
    try {
      const out = n.body.trim() ? await api.renderMarkdown(n.body) : '';
      if (!stopped && api.me?.id === owner) html = { ...html, [n.id]: out };
    } catch { /* the text is still in the editor */ }
  }

  async function load() {
    const turn = ++generation;
    try {
      const [n, a, t] = await Promise.all([api.personalNotes(), api.personalAssets(), api.fileToken(), projectColors.load()]);
      if (!current(turn)) return;
      notes = n.items.map(norm); assets = a.items; token = t.token; error = '';
      order = notes.map((x) => x.id).reverse();
      for (const x of notes) void render(x);
    } catch (e) {
      if (current(turn)) error = (e as Error).message || t('Could not read your space');
    } finally {
      if (current(turn)) loaded = true;
    }
  }
  load();
  const renew = setInterval(async () => { try { const t = await api.fileToken(); if (!stopped) token = t.token; } catch { /* next round */ } }, 100_000);
  onDestroy(() => { stopped = true; ++generation; clearInterval(renew); clearTimeout(nudgeTimer); });

  async function patch(n: PersonalNote, fields: Partial<PersonalNote>) {
    const before = notes.find((x) => x.id === n.id) ?? n;
    notes = notes.map((x) => (x.id === n.id ? { ...x, ...fields } : x));
    saving++;
    try {
      const saved = await api.update<PersonalNote>('personal_notes', n.id, fields);
      if (stopped) return;
      // A server without the migration returns 200 and drops the field: keep it
      // on screen and say so, instead of the change undoing itself for no reason.
      const lost = Object.keys(fields).filter((k) => !(k in saved));
      const kept = Object.keys(fields).filter((k) => k in saved);
      notes = notes.map((x) => (x.id === n.id ? norm({ ...x, ...pick(saved, kept) }) : x));
      if (lost.length) error = t('The server did not save {fields}: restart the server so it applies the migrations.', { fields: lost.join(', ') });
      if ('body' in fields) void render(saved);
    } catch (e) {
      if (stopped) return;
      notes = notes.map((x) => (x.id === n.id ? { ...x, ...pick(before, Object.keys(fields)) } : x));
      error = (e as Error).message;
    } finally { saving--; }
  }
  /** Only what this save wrote: another save in flight is not overwritten. */
  function pick(n: PersonalNote, keys: string[]) {
    return Object.fromEntries(keys.map((k) => [k, (n as unknown as Record<string, unknown>)[k]])) as Partial<PersonalNote>;
  }

  // ---- the canvas ----
  let canvas = $state<HTMLElement | null>(null);
  const stored = readLS<Partial<View> | null>('view', null);
  let view = $state<View>(sane(stored));
  function setView(v: Partial<View>) { view = sane(v); }
  $effect(() => writeLS('view', sane(view)));
  // A broken saved view is discarded and the canvas is framed again.
  let centered = healthy(stored);
  $effect(() => {
    if (centered || !canvas || !loaded) return;
    centered = true;
    void tick().then(fit);
  });

  /** Stacking order: the last note touched stays on top. */
  let order = $state<string[]>([]);
  const zOf = (id: string) => order.indexOf(id) + 1;
  function raise(id: string) { order = [...order.filter((x) => x !== id), id]; }

  const els: Record<string, HTMLElement> = {};
  function placed(el: HTMLElement, id: string) {
    els[id] = el;
    lastH[id] = el.offsetHeight;
    // Growing after being touched pushes what is below (see `pushBelow`). Not
    // while writing or dragging: while writing the note widens and grows
    // provisionally, and what matters is how it ends up.
    const ro = new ResizeObserver(() => {
      if (editing === id || gesture) return;
      const h = el.offsetHeight, grew = h > (lastH[id] ?? h) + 1;
      lastH[id] = h;
      if (grew && Date.now() - (touched[id] ?? 0) < 4000) pushBelow(id);
    });
    ro.observe(el);
    return { destroy() { ro.disconnect(); if (els[id] === el) delete els[id]; } };
  }

  // ---- a growing note must not cover the one below ----
  //
  // Only when it grows from something just done to it —finishing writing,
  // ticking a box, resizing—: on load a note also "grows" when its text
  // arrives, and moving notes on opening the page would change somebody's
  // board without them doing anything.
  const lastH: Record<string, number> = {};
  const touched: Record<string, number> = {};
  const touch = (id: string) => (touched[id] = Date.now());
  const PUSH_GAP = 16;
  /** Pushes down, in cascade, the notes that start below the top edge of
   *  `id`, overlap it horizontally and ended up covered. */
  function pushBelow(id: string) {
    const boxes = notes.map((n) => ({ id: n.id, x: n.x, y: n.y, w: widthOf(n), h: els[n.id]?.offsetHeight || n.h || 200 }));
    const ys = pushedBelow(boxes, id, PUSH_GAP, editing ?? undefined);
    for (const [nid, y] of ys) {
      const n = notes.find((x) => x.id === nid);
      if (n && n.y !== y) void patch(n, { y });
    }
  }

  function toWorld(cx: number, cy: number) {
    const r = canvas!.getBoundingClientRect();
    return worldAt(view, cx, cy, r.left, r.top);
  }
  function scrollable(el: Element | null) {
    for (let n = el as HTMLElement | null; n && n !== canvas; n = n.parentElement) {
      if (n.scrollHeight > n.clientHeight + 1 && /(auto|scroll)/.test(getComputedStyle(n).overflowY)) return true;
    }
    return false;
  }
  function wheel(e: WheelEvent) {
    const t = e.target as HTMLElement;
    if (t.closest('.ctrl, .head, .pop') || (!e.ctrlKey && !e.metaKey && scrollable(t))) return;
    e.preventDefault();
    if (e.ctrlKey || e.metaKey) {
      const r = canvas!.getBoundingClientRect();
      const px = e.clientX - r.left, py = e.clientY - r.top;
      const z = Math.min(Z_MAX, Math.max(Z_MIN, view.z * Math.exp(-e.deltaY * 0.01)));
      setView(zoomAround(view, px, py, z));
    } else {
      setView({ ...view, x: view.x - e.deltaX, y: view.y - e.deltaY });
    }
  }
  function zoomBy(f: number) {
    const r = canvas!.getBoundingClientRect();
    const px = r.width / 2, py = r.height / 2;
    const z = Math.min(Z_MAX, Math.max(Z_MIN, view.z * f));
    setView(zoomAround(view, px, py, z));
  }
  function fit() {
    if (!canvas) return;
    const r = canvas.getBoundingClientRect();
    const left = 24;
    // With no notes, the origin (where the welcome message lives) goes to the centre.
    if (!shown.length) { setView({ x: r.width / 2, y: r.height / 2, z: 1 }); return; }
    const boxes = shown.map((n) => ({ x: n.x, y: n.y, w: n.w || W0, h: els[n.id]?.offsetHeight || 220 }));
    setView(fitView(bounds(boxes), { width: r.width - left - 40, height: r.height - 200, left, top: 120 }, Z_MIN, 1.2));
  }

  // ---- gestures: one gesture at a time ----
  type Axis = 'x' | 'y' | 'xy';
  const AXIS_CURSOR: Record<Axis, string> = { x: 'ew-resize', y: 'ns-resize', xy: 'nwse-resize' };
  type Origin = { id: string; ox: number; oy: number };
  type Gesture =
    | { kind: 'pan'; sx: number; sy: number; vx: number; vy: number; moved: boolean; close: boolean; tap?: { id: string; open: boolean } }
    | { kind: 'marquee'; sx: number; sy: number; base: string[]; moved: boolean }
    | { kind: 'note'; id: string; sx: number; sy: number; moved: boolean; open: boolean; toggle: boolean; group: Origin[] }
    | { kind: 'size'; id: string; axis: Axis; sx: number; sy: number; ow: number; oh: number };
  let gesture = $state<Gesture | null>(null);
  let drag = $state<{ id: string; x: number; y: number; w?: number; h?: number } | null>(null);
  /** Where the note or the whole selection is drawn while dragged. */
  let moving = $state<Record<string, { x: number; y: number }>>({});
  let marquee = $state<{ x: number; y: number; w: number; h: number } | null>(null);
  const at = (n: PersonalNote) => moving[n.id] ?? (drag?.id === n.id ? { x: drag.x, y: drag.y } : { x: n.x, y: n.y });
  const widthOf = (n: PersonalNote) => (editing === n.id ? Math.max(n.w || W0, EDIT_W) : drag?.id === n.id && drag.w ? drag.w : n.w || W0);
  /** While writing, the note grows with the editor; otherwise the chosen height or its text's. */
  const heightOf = (n: PersonalNote) => (editing === n.id ? 0 : drag?.id === n.id && drag.h !== undefined ? drag.h : n.h || 0);
  /** With no words (empty, or just an empty box) it reads as empty. */
  const blank = (n: PersonalNote) => !n.body.replace(/^\s*[-*+]\s*(\[[ xX]?\])?\s*$/gm, '').trim();

  // ---- selection: to move and align several at once ----
  // Shift/⌘/Ctrl + click adds or removes a note; Shift + drag on the background
  // draws a frame. Dragging a selected one moves them all. It belongs to this
  // session: it is not saved.
  let selected = $state<string[]>([]);
  const isSel = (id: string) => selected.includes(id);
  const picked = $derived(notes.filter((n) => selected.includes(n.id)));
  const boxOf = (n: PersonalNote) => ({ n, x: n.x, y: n.y, w: widthOf(n), h: els[n.id]?.offsetHeight || n.h || 200 });

  const ALIGN: { k: Align; label: string; min: number }[] = [
    { k: 'left', label: t('Align left'), min: 2 },
    { k: 'hcenter', label: t('Center horizontally'), min: 2 },
    { k: 'right', label: t('Align right'), min: 2 },
    { k: 'top', label: t('Align top'), min: 2 },
    { k: 'vmiddle', label: t('Center vertically'), min: 2 },
    { k: 'bottom', label: t('Align bottom'), min: 2 },
    { k: 'hdist', label: t('Distribute horizontally'), min: 3 },
    { k: 'vdist', label: t('Distribute vertically'), min: 3 },
  ];
  /** Aligns against the box around the selection; distributing leaves equal
   *  gaps between the outermost ones, which do not move. */
  function align(kind: Align) {
    const bs = picked.map(boxOf);
    const to = alignBoxes(bs.map((b) => ({ id: b.n.id, x: b.x, y: b.y, w: b.w, h: b.h })), kind);
    for (const b of bs) {
      const t = to.get(b.n.id);
      if (t && (t.x !== b.x || t.y !== b.y)) void patch(b.n, t);
    }
  }
  function spaceKey(e: KeyboardEvent) {
    if (doom || menuFor || editing) return;
    // Autofill and other extensions send `keydown` without `key`, or with
    // `window` as target: neither `.closest` nor `.toLowerCase` is assumed.
    const t = e.target;
    if (t instanceof Element && t.closest('input, textarea, [contenteditable], .cm-editor')) return;
    if (e.key === 'Escape' && selected.length) { selected = []; return; }
    if ((e.metaKey || e.ctrlKey) && e.key?.toLowerCase() === 'a' && notes.length) { e.preventDefault(); selected = notes.map((n) => n.id); }
  }

  /** Marks the box when its text does not fit: there it is cut with "…". */
  function clips(el: HTMLElement) {
    const check = () => el.classList.toggle('clipped', el.scrollHeight > el.clientHeight + 2);
    const ro = new ResizeObserver(check);
    ro.observe(el);
    const mo = new MutationObserver(check);
    mo.observe(el, { childList: true, subtree: true, characterData: true });
    check();
    return { destroy() { ro.disconnect(); mo.disconnect(); } };
  }

  // Two fingers zoom (lib/canvas: pinchView); one pans or moves, as before.
  const fingers = new Map<number, { x: number; y: number }>();
  let pinch: { view: View; from: [{ x: number; y: number }, { x: number; y: number }] } | null = null;
  const local = (e: PointerEvent) => { const r = canvas!.getBoundingClientRect(); return { x: e.clientX - r.left, y: e.clientY - r.top }; };
  const pair = () => [...fingers.values()].slice(0, 2) as [{ x: number; y: number }, { x: number; y: number }];
  /** Whether the last press was a finger: a long press then is not a right click. */
  let fingerLast = false;
  function down(e: PointerEvent) {
    fingerLast = e.pointerType === 'touch';
    if (e.pointerType === 'touch' && canvas && ((e.target as HTMLElement).closest('.grip') || !(e.target as HTMLElement).closest('button, a, input, select, textarea, label, .ctrl, .head, .pop, .editor'))) {
      fingers.set(e.pointerId, local(e));
      if (fingers.size === 2) {
        cancel();
        pinch = { view, from: pair() };
        canvas.setPointerCapture(e.pointerId);
        return;
      }
    }
    if (e.button !== 0 || pinch) return;
    const el = e.target as HTMLElement;
    if (menuFor && !el.closest('.pop, .tool')) menuFor = '';
    const outside = !!editing && !el.closest(`[data-note="${editing}"]`);
    // The editor, fields and buttons belong to whoever touches them; everything
    // else —including the frame of the note being edited— drags.
    if (!el.closest('.grip') && el.closest('button, a, input, select, textarea, label, .ctrl, .head, .pop, .editor, .edge')) {
      if (outside && !el.closest('.ctrl, .head')) void finishEdit();
      return;
    }
    const noteEl = el.closest<HTMLElement>('[data-note]');
    e.preventDefault();
    window.getSelection()?.removeAllRanges();
    canvas!.setPointerCapture(e.pointerId);
    // A finger moves a note only by its grip; anywhere else on it the finger
    // pans the canvas, and a tap still opens it.
    if (noteEl && e.pointerType === 'touch' && !el.closest('.grip')) {
      gesture = { kind: 'pan', sx: e.clientX, sy: e.clientY, vx: view.x, vy: view.y, moved: false, close: !!editing,
        tap: { id: noteEl.dataset.note!, open: !!el.closest('.body') } };
      return;
    }
    if (noteEl) {
      const n = notes.find((x) => x.id === noteEl.dataset.note)!;
      raise(n.id);
      if (e.pointerType === 'touch') haptic();
      const toggle = e.shiftKey || e.metaKey || e.ctrlKey;
      const ids = isSel(n.id) ? selected : toggle ? [...selected, n.id] : [n.id];
      const group = notes.filter((x) => ids.includes(x.id)).map((x) => ({ id: x.id, ox: x.x, oy: x.y }));
      gesture = { kind: 'note', id: n.id, sx: e.clientX, sy: e.clientY, moved: false, open: !toggle && !!el.closest('.body'), toggle, group };
    } else if (e.shiftKey) {
      gesture = { kind: 'marquee', sx: e.clientX, sy: e.clientY, base: [...selected], moved: false };
    } else {
      // Moving the canvas does not close the editor; a still click on the background does.
      gesture = { kind: 'pan', sx: e.clientX, sy: e.clientY, vx: view.x, vy: view.y, moved: false, close: !!editing };
    }
  }
  // Double tap on the handle: the height goes back to its text's. Detected here
  // and not with `dblclick`: pointer capture takes that event to the canvas.
  let lastSize = { id: '', t: 0 };
  function startSize(e: PointerEvent, n: PersonalNote, axis: Axis) {
    if (e.button !== 0) return;
    e.stopPropagation(); e.preventDefault();
    const now = performance.now();
    if (lastSize.id === n.id && now - lastSize.t < 400) {
      lastSize = { id: '', t: 0 };
      if (n.h && axis !== 'x') void patch(n, { h: 0 });
      return;
    }
    lastSize = { id: n.id, t: now };
    canvas!.setPointerCapture(e.pointerId);
    raise(n.id);
    gesture = { kind: 'size', id: n.id, axis, sx: e.clientX, sy: e.clientY, ow: n.w || W0, oh: n.h || els[n.id]?.offsetHeight || 220 };
  }
  function move(e: PointerEvent) {
    if (fingers.has(e.pointerId)) fingers.set(e.pointerId, local(e));
    if (pinch) {
      if (fingers.size >= 2) setView(pinchView(pinch.view, pinch.from, pair(), Z_MIN, Z_MAX));
      return;
    }
    const g = gesture;
    if (!g) return;
    if (g.kind === 'size') {
      const n = notes.find((x) => x.id === g.id)!;
      const w = g.axis === 'y' ? n.w || W0 : Math.round(Math.min(WMAX, Math.max(WMIN, g.ow + (e.clientX - g.sx) / view.z)));
      const h = g.axis === 'x' ? n.h : Math.round(Math.min(HMAX, Math.max(HMIN, g.oh + (e.clientY - g.sy) / view.z)));
      drag = { id: g.id, x: n.x, y: n.y, w, h };
      return;
    }
    if (!g.moved && Math.hypot(e.clientX - g.sx, e.clientY - g.sy) < 4) return;
    g.moved = true;
    if (g.kind === 'pan') setView({ ...view, x: g.vx + e.clientX - g.sx, y: g.vy + e.clientY - g.sy });
    else if (g.kind === 'marquee') {
      const c = canvas!.getBoundingClientRect();
      const r = { x: Math.min(g.sx, e.clientX) - c.left, y: Math.min(g.sy, e.clientY) - c.top, w: Math.abs(e.clientX - g.sx), h: Math.abs(e.clientY - g.sy) };
      marquee = r;
      // The frame, in world coordinates: it touches a note if they overlap.
      const wx0 = (r.x - view.x) / view.z, wy0 = (r.y - view.y) / view.z, wx1 = wx0 + r.w / view.z, wy1 = wy0 + r.h / view.z;
      const hits = notes.map(boxOf).filter((b) => b.x < wx1 && b.x + b.w > wx0 && b.y < wy1 && b.y + b.h > wy0).map((b) => b.n.id);
      selected = [...new Set([...g.base, ...hits])];
    } else {
      const dx = (e.clientX - g.sx) / view.z, dy = (e.clientY - g.sy) / view.z;
      moving = Object.fromEntries(g.group.map((o) => [o.id, { x: Math.round(o.ox + dx), y: Math.round(o.oy + dy) }]));
    }
  }
  function up(e?: PointerEvent) {
    if (e) fingers.delete(e.pointerId);
    if (pinch) {
      if (!fingers.size) pinch = null;
      return;
    }
    const g = gesture, d = drag, mv = moving;
    gesture = null;
    drag = null;
    moving = {};
    marquee = null;
    if (!g) return;
    if (g.kind === 'pan') {
      if (!g.moved && g.tap) {
        // A tap on a note (not its grip): what a click on it does.
        const n = notes.find((x) => x.id === g.tap!.id);
        selected = [];
        if (!n || editing === n.id) return;
        raise(n.id);
        if (g.tap.open) startEdit(n);
        else if (editing) void finishEdit();
        return;
      }
      // A still click on the background closes the editor and drops the selection.
      if (!g.moved) { if (g.close) void finishEdit(); selected = []; }
      return;
    }
    if (g.kind === 'marquee') return;
    const n = notes.find((x) => x.id === g.id);
    if (!n) return;
    if (g.kind === 'size') {
      if (!d) return;
      const out: Partial<PersonalNote> = {};
      if (d.w && d.w !== n.w) out.w = d.w;
      if (d.h !== undefined && d.h !== n.h) out.h = d.h;
      if (Object.keys(out).length) {
        touch(n.id);
        void patch(n, out);
        void tick().then(() => { lastH[n.id] = els[n.id]?.offsetHeight ?? 0; pushBelow(n.id); });
      }
      return;
    }
    if (g.moved) {
      for (const o of g.group) {
        const to = mv[o.id], m = notes.find((x) => x.id === o.id);
        if (to && m && (to.x !== m.x || to.y !== m.y)) void patch(m, to);
      }
      selected = g.group.length > 1 ? g.group.map((o) => o.id) : g.toggle ? [g.id] : isSel(g.id) ? selected : [];
      return;
    }
    if (g.toggle) { selected = isSel(n.id) ? selected.filter((x) => x !== n.id) : [...selected, n.id]; return; }
    selected = [];
    if (editing === n.id) { /* a click on the frame of the note being edited: keep editing */ }
    else if (g.open) startEdit(n);
    else if (editing) void finishEdit();
  }
  function cancel(e?: PointerEvent) {
    if (e) { fingers.delete(e.pointerId); if (!fingers.size) pinch = null; }
    gesture = null; drag = null; moving = {}; marquee = null;
  }

  /** Moving it with the arrows: the same result as dragging, without a mouse. */
  let nudgeTimer: ReturnType<typeof setTimeout> | undefined;
  function noteKey(e: KeyboardEvent, n: PersonalNote) {
    if (e.target !== e.currentTarget) return;
    if (e.key === 'Enter') { e.preventDefault(); startEdit(n); return; }
    const step = e.shiftKey ? 80 : 16;
    if (e.altKey && e.key.startsWith('Arrow')) {
      e.preventDefault();
      const cur = { w: n.w || W0, h: n.h || els[n.id]?.offsetHeight || 220 };
      const dw = e.key === 'ArrowRight' ? step : e.key === 'ArrowLeft' ? -step : 0;
      const dh = e.key === 'ArrowDown' ? step : e.key === 'ArrowUp' ? -step : 0;
      const w = Math.min(WMAX, Math.max(WMIN, cur.w + dw)), h = Math.min(HMAX, Math.max(HMIN, cur.h + dh));
      touch(n.id);
      notes = notes.map((x) => (x.id === n.id ? { ...x, w, h } : x));
      clearTimeout(nudgeTimer);
      nudgeTimer = setTimeout(() => { const now = notes.find((x) => x.id === n.id); if (now) void patch(now, { w: now.w, h: now.h }); }, 400);
      return;
    }
    const d = ({ ArrowLeft: [-step, 0], ArrowRight: [step, 0], ArrowUp: [0, -step], ArrowDown: [0, step] } as Record<string, number[]>)[e.key];
    if (!d) return;
    e.preventDefault();
    raise(n.id);
    const ids = isSel(n.id) ? [...selected] : [n.id];
    notes = notes.map((x) => (ids.includes(x.id) ? { ...x, x: x.x + d[0], y: x.y + d[1] } : x));
    clearTimeout(nudgeTimer);
    nudgeTimer = setTimeout(() => {
      for (const now of notes.filter((x) => ids.includes(x.id))) void patch(now, { x: now.x, y: now.y });
    }, 400);
  }

  // ---- notes ----
  let editing = $state('');
  let mdEditing = $state(false);
  let draft = $state('');
  async function add() {
    if (busy || !canvas) return;
    busy = 'new';
    const r = canvas.getBoundingClientRect();
    const c = toWorld(r.left + r.width / 2, r.top + r.height / 2);
    const k = notes.length % 5;
    try {
      const n = await api.create<PersonalNote>('personal_notes', {
        owner, title: t('New note'), body: '- [ ] ', color: NEW_COLORS[notes.length % NEW_COLORS.length],
        workspace: '', x: Math.round(c.x - W0 / 2 + k * 24), y: Math.round(c.y - 110 + k * 24), w: W0,
      });
      if (stopped) return;
      const made = norm(n); notes = [made, ...notes]; raise(made.id); startEdit(made);
    } catch (e) { error = (e as Error).message; } finally { busy = ''; }
  }
  function startEdit(n: PersonalNote) {
    if (editing === n.id) return;
    if (editing) void finishEdit();
    raise(n.id); editing = n.id; draft = n.body; mdEditing = true;
  }
  // A note saves on its own a moment after typing stops; «Done» and clicking
  // away save what is still pending.
  const noteAuto = new Autosave(() => {
    const n = notes.find((x) => x.id === editing);
    if (n && draft !== n.body) return patch(n, { body: draft });
  });
  $effect(() => {
    void draft;
    if (untrack(() => !!editing && mdEditing && draft !== notes.find((x) => x.id === editing)?.body)) noteAuto.touch();
  });
  async function finishEdit() {
    noteAuto.cancel();
    const id = editing, body = draft;
    if (!id) return;
    touch(id);
    editing = ''; mdEditing = false;
    const n = notes.find((x) => x.id === id);
    if (n && body !== n.body) await patch(n, { body });
  }
  $effect(() => { if (editing && !mdEditing) void finishEdit(); });
  function tickTodo(n: PersonalNote, index: number, done: boolean) {
    const body = toggleMarkdownTodo(n.body, index, done);
    touch(n.id);
    if (body !== n.body) return patch(n, { body });
  }
  /** Colour: a dropdown, from its button or with a right-click on the note. */
  async function openMenu(kind: 'c' | 'p', n: PersonalNote) {
    const id = `${kind}:${n.id}`;
    menuFor = menuFor === id ? '' : id;
    if (!menuFor) return;
    raise(n.id);
    // Drawn invisible downwards, measured on screen (with the zoom applied) and
    // opened where it fits: below if it fits, otherwise towards the roomier side.
    menuUp = false; menuEnd = false; measuring = true;
    await tick();
    const m = els[n.id]?.querySelector<HTMLElement>('.pop');
    const note = els[n.id], c = canvas?.getBoundingClientRect();
    if (m && note && c) {
      const r = m.getBoundingClientRect(), nr = note.getBoundingClientRect();
      const foot = note.querySelector<HTMLElement>('.tools')?.getBoundingClientRect().top ?? nr.bottom;
      const below = c.bottom - nr.bottom, above = foot - c.top;
      menuUp = r.height + 12 > below && above > below;
      menuEnd = r.right > c.right - 8 && nr.right - r.width > c.left;
    }
    measuring = false;
    await tick();
    (m?.querySelector<HTMLElement>('[aria-checked="true"]') ?? m?.querySelector<HTMLElement>('button'))?.focus();
  }
  let menuUp = $state(false), menuEnd = $state(false), measuring = $state(false);
  // A new note rotates through the usual six, not all 24.
  const NEW_COLORS = ['#fff0b3', '#bcecf5', '#fbd1df', '#bcebd9', '#dfd3ff', '#ffdfc4'];
  function closeMenu(n: PersonalNote) {
    const kind = menuFor.slice(0, 1);
    menuFor = '';
    els[n.id]?.querySelector<HTMLElement>(kind === 'c' ? '.tool.color' : '.tool.project')?.focus();
  }
  function menuKey(e: KeyboardEvent, n: PersonalNote) {
    const items = [...(e.currentTarget as HTMLElement).querySelectorAll<HTMLElement>('button')];
    const i = items.indexOf(document.activeElement as HTMLElement);
    if (e.key === 'Escape') { e.preventDefault(); e.stopPropagation(); closeMenu(n); }
    else if (e.key.startsWith('Arrow')) {
      // The palette is a grid: ←→ one at a time, ↑↓ by row.
      e.preventDefault();
      const cols = (e.currentTarget as HTMLElement).classList.contains('colors') ? 4 : 1;
      const step = { ArrowRight: 1, ArrowLeft: -1, ArrowDown: cols, ArrowUp: -cols }[e.key] ?? 0;
      items[(Math.max(0, i) + step + items.length) % items.length]?.focus();
    } else if (e.key === 'Home' || e.key === 'End') { e.preventDefault(); items[e.key === 'Home' ? 0 : items.length - 1]?.focus(); }
    else if (e.key === 'Tab') closeMenu(n);
  }
  function pickColor(n: PersonalNote, c: string) {
    closeMenu(n);
    if (c !== safeColor(n.color)) void patch(n, { color: c });
  }
  function pickProject(n: PersonalNote, w: string) {
    closeMenu(n);
    if (w !== n.workspace) void patch(n, { workspace: w });
  }
  function noteMenu(e: MouseEvent, n: PersonalNote) {
    // A long press is how a finger holds the grip to drag: no menu for it.
    if (fingerLast) { e.preventDefault(); return; }
    // Where text is written, the native menu (spelling, copy, links) wins.
    if ((e.target as HTMLElement).closest('input, textarea, a, .cm-editor, .note.editing, .pop')) return;
    e.preventDefault();
    if (menuFor !== `c:${n.id}`) void openMenu('c', n);
  }
  function retitle(n: PersonalNote, el: HTMLInputElement) {
    const t = el.value.trim().slice(0, 150);
    if (t && t !== n.title) void patch(n, { title: t });
    else el.value = n.title;
  }

  function remove(n: PersonalNote) {
    doom = {
      title: t('Delete “{name}”?', { name: n.title }), crumbs: [t('My space')],
      body: filesOf(n.id).length
        ? t('The note and its files are deleted, with no recovery.')
        : t('The note is deleted, with no recovery.'),
      go: async () => {
        try {
          await api.remove('personal_notes', n.id);
          if (stopped) return;
          if (editing === n.id) { editing = ''; mdEditing = false; }
          notes = notes.filter((x) => x.id !== n.id); assets = assets.filter((a) => a.note !== n.id); selected = selected.filter((x) => x !== n.id);
        } catch (e) { error = (e as Error).message; }
      },
    };
  }
  function removeAsset(a: PersonalAsset) {
    doom = {
      title: t('Delete “{name}”?', { name: a.name }), crumbs: [t('My space')], body: t('The file is deleted, with no recovery.'),
      go: async () => {
        try { await api.remove('personal_assets', a.id); if (!stopped) assets = assets.filter((x) => x.id !== a.id); }
        catch (e) { error = (e as Error).message; }
      },
    };
  }

  async function upload(files: FileList | File[] | null | undefined, note = '', workspace = '') {
    if (!files?.length) return;
    busy = note || 'files';
    try {
      for (const f of Array.from(files)) {
        const a = await api.uploadPersonal(f, workspace, note);
        if (stopped) return;
        assets = [a, ...assets];
      }
    } catch (e) { if (!stopped) error = (e as Error).message || t('Could not upload'); }
    finally { if (!stopped) busy = ''; }
  }
  let dropping = $state(false);
  const hasFiles = (e: DragEvent) => !!e.dataTransfer?.types.includes('Files');
  function dropOnCanvas(e: DragEvent) {
    if (!hasFiles(e)) return;
    e.preventDefault();
    dropping = false;
    const noteEl = (e.target as HTMLElement).closest<HTMLElement>('[data-note]');
    const n = noteEl ? notes.find((x) => x.id === noteEl.dataset.note) : undefined;
    // Only onto a note: a loose file would have nowhere to be seen.
    if (!n) { error = t('Drop the file on a note to attach it.'); return; }
    void upload(e.dataTransfer?.files, n.id, n.workspace);
  }
  const isImage = (a: PersonalAsset) => /\.(png|jpe?g|gif|webp|avif|svg)$/i.test(a.file);
</script>

<div class="space">
  <!-- svelte-ignore a11y_no_static_element_interactions -->
  <div
    class="canvas"
    class:panning={gesture?.kind === 'pan'}
    class:dropping
    data-cursor={gesture && (gesture.kind === 'pan' || gesture.kind === 'note') ? 'grabbing' : gesture?.kind === 'marquee' ? null : 'grab'}
    data-cursor-lock={gesture?.kind === 'size' ? AXIS_CURSOR[gesture.axis] : null}
    bind:this={canvas}
    onpointerdown={down}
    onpointermove={move}
    onpointerup={up}
    onpointercancel={cancel}
    onwheel={wheel}
    ondragover={(e) => { if (hasFiles(e)) { e.preventDefault(); dropping = true; } }}
    ondragleave={(e) => { if (e.target === canvas) dropping = false; }}
    ondrop={dropOnCanvas}>

    <!-- Top: the controls on the left edge and the badge in the centre; the
         align row, below the controls. -->
    <div class="topbar">
      <div class="ctrl">
        <button onclick={add} class="add" disabled={!loaded || !!busy} title={t('New note')} aria-label={t('New note')}>
          {#if busy === 'new'}<Loading compact label={t('Creating note')} />{:else}{t('+ Note')}{/if}
        </button>
        <span class="sep" aria-hidden="true"></span>
        <button onclick={() => zoomBy(1 / 1.2)} title={t('Zoom out')} aria-label={t('Zoom out')}>−</button>
        <span class="zoom">{Math.round(view.z * 100)}%</span>
        <button onclick={() => zoomBy(1.2)} title={t('Zoom in')} aria-label={t('Zoom in')}>+</button>
        <button onclick={fit} title={t('Show all')} aria-label={t('Show all')}><span class="fit-g">⤢</span><FitIcon class="fit-i" aria-hidden="true" /></button>
      </div>
      <header class="head">
        <span class="pane-name display"><Icon of="pin" tint /> {t('My space')}</span>
        <span class="count" title={t('notes')}>{notes.length}</span>
        {#if saving}<Loading compact label={t('Saving')} />{/if}
      </header>
      {#if selected.length >= 2}
        <!-- Second HUD row, below the controls: only with two or more. -->
        <div class="ctrl align" role="toolbar" aria-label={t('Align selected notes')}>
          <span class="zoom" title={t('Selected notes')}>{t('{n} sel.', { n: selected.length })}</span>
          <span class="sep" aria-hidden="true"></span>
          {#each ALIGN as a, i (a.k)}
            {#if i === 3 || i === 6}<span class="sep" aria-hidden="true"></span>{/if}
            <button onclick={() => align(a.k)} title={a.min > 2 ? t('{label} (3 or more)', { label: a.label }) : a.label} aria-label={a.label} disabled={selected.length < a.min}>
              {@render glyph(a.k)}
            </button>
          {/each}
          <span class="sep" aria-hidden="true"></span>
          <button onclick={() => (selected = [])} title={t('Clear selection (Esc)')} aria-label={t('Clear selection')}>×</button>
        </div>
      {/if}
    </div>

    {#if !loaded}
      <Loading label={t('Loading your space')} />
    {:else}
      <div class="world" style:transform="translate({view.x}px, {view.y}px) scale({view.z})">
        {#each shown as n (n.id)}
          {@const p = at(n)}
          {@const tint = safeColor(n.color) || '#fff0b3'}
          {@const pc = n.workspace ? projectColors.get(n.workspace) : ''}
          {@const files = filesOf(n.id)}
          <!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_noninteractive_element_interactions -->
          <article
            class="note"
            class:editing={editing === n.id}
            class:moving={!!moving[n.id]}
            class:selected={isSel(n.id)}
            data-note={n.id}
            use:placed={n.id}
            tabindex="0"
            aria-label={(isSel(n.id) ? t('Selected. ') : '') + t('Note {title}. Arrows to move, Alt+arrows to resize, Enter to write, Shift+click to select.', { title: n.title })}
            onkeydown={(e) => noteKey(e, n)}
            oncontextmenu={(e) => noteMenu(e, n)}
            style:left="{p.x}px"
            style:top="{p.y}px"
            style:width="{widthOf(n)}px"
            style:height={heightOf(n) ? `${heightOf(n)}px` : null}
            class:sized={!!heightOf(n)}
            style:z-index={editing === n.id ? 9999 : zOf(n.id)}
            style:--paper={tint}
            style:--band={pc || 'transparent'}>
            <div class="bar">
              <!-- A button only so a finger finds it: touch targeting snaps to
                   what responds to a tap, and a bare span lost to the title. -->
              <button type="button" class="grip" tabindex="-1" aria-hidden="true">⠿</button>
              <input class="title" value={n.title} maxlength="150" aria-label={t('Note title')}
                onchange={(e) => retitle(n, e.currentTarget)}
                onkeydown={(e) => { if (e.key === 'Enter') e.currentTarget.blur(); }} />
            </div>
            {#if n.workspace}
              <span class="ptag" title={t('Project')}><span class="dot" style:background={pc || 'var(--muted)'}></span>{projectName(n.workspace) || t('Project')}</span>
            {/if}

            {#if editing === n.id}
              <div class="editor">
                <div class="editor-surface">
                  <MarkdownField aiWhat="a personal sticky note" bind:value={draft} bind:editing={mdEditing} chrome={false} minHeight="18rem" render={(md) => api.renderMarkdown(md)} />
                </div>
                <div class="editor-actions">
                  <button class="vim" class:on={vimPref.on} aria-pressed={vimPref.on} title={t('Vim keys (:w saves, :q closes)')}
                    onclick={() => vimPref.toggle()}>vim</button>
                  <SaveState state={noteAuto.state} />
                  <button class="done" onclick={() => finishEdit()}>{t('Done')}</button>
                </div>
              </div>
            {:else}
              <div class="body" data-cursor="text" title={t('Click to write')} use:clips>
                {#if html[n.id] && !blank(n)}<Prose compact html={html[n.id]} ontodo={(i, d) => tickTodo(n, i, d)} />{:else}<p class="empty-note">{t('Click to write…')}</p>{/if}
              </div>
            {/if}

            {#if files.length}
              <ul class="files">
                {#each files as a (a.id)}
                  <li>
                    <a href={api.personalFile(a, token)} target="_blank" rel="noopener" title={a.name}>
                      {#if isImage(a) && token}<img src={api.personalFile(a, token)} alt={a.name} />{:else}<Icon of="document" />{/if}
                      <span>{a.name}</span>
                    </a>
                    <button class="x" aria-label={t('Delete {name}', { name: a.name })} onclick={() => removeAsset(a)}>×</button>
                  </li>
                {/each}
              </ul>
            {/if}

            <footer class="tools">
              <button class="tool color" aria-label={t('Note color')} title={t('Color · also with a right-click on the note')}
                aria-haspopup="menu" aria-expanded={menuFor === 'c:' + n.id}
                onclick={() => openMenu('c', n)}><span class="swatch-icon" style:background={tint} aria-hidden="true"></span></button>
              <button class="tool project" aria-label={t('Note project')} title={t('Project')} aria-haspopup="menu" aria-expanded={menuFor === 'p:' + n.id}
                onclick={() => openMenu('p', n)}><Icon of="board" /></button>
              <label class="tool" title={t('Attach file')}>
                {#if busy === n.id}<Loading compact label={t('Uploading')} />{:else}<Icon of="paperclip" />{/if}
                <input type="file" multiple hidden aria-label={t('Attach to {title}', { title: n.title })} onchange={(e) => upload(e.currentTarget.files, n.id, n.workspace)} />
              </label>
              <button class="tool trash" aria-label={t('Delete note {title}', { title: n.title })} title={t('Delete note')} onclick={() => remove(n)}><Icon of="trash" danger /></button>
            </footer>
            <!-- svelte-ignore a11y_no_static_element_interactions -->
            <!-- The edges: right (width), bottom (height) and the corner (both).
                 Double tap on the bottom or the corner: height fits the text. -->
            <span class="edge e" data-cursor="ew-resize" title={t('Change width')} aria-hidden="true" onpointerdown={(e) => startSize(e, n, 'x')}></span>
            <span class="edge s" data-cursor="ns-resize" title={t('Change height · double-click: fit the text')} aria-hidden="true" onpointerdown={(e) => startSize(e, n, 'y')}></span>
            <span class="edge se resize" data-cursor="nwse-resize" title={t('Change size · double-click: height fits the text')} aria-hidden="true" onpointerdown={(e) => startSize(e, n, 'xy')}></span>

            {#if menuFor === 'c:' + n.id}
              <!-- svelte-ignore a11y_interactive_supports_focus -->
              <div class="pop menu colors" class:up={menuUp} class:end={menuEnd} class:measuring role="menu" aria-label={t('Note color')} onkeydown={(e) => menuKey(e, n)}>
                <!-- Four per row, each swatch with its name in the display type. -->
                <div class="grid">
                  {#each NOTE_COLORS as c, i}
                    <button role="menuitemradio" aria-checked={tint === c} aria-label={NOTE_COLOR_NAMES[i]} onclick={() => pickColor(n, c)}>
                      <span class="sw" style:background={c} aria-hidden="true">{#if tint === c}<span class="check">✓</span>{/if}</span>
                      <span class="cname display" aria-hidden="true">{NOTE_COLOR_NAMES[i]}</span>
                    </button>
                  {/each}
     {#if marquee}
      <div class="marquee" aria-hidden="true" style:left="{marquee.x}px" style:top="{marquee.y}px" style:width="{marquee.w}px" style:height="{marquee.h}px"></div>
    {/if}
               </div>
              </div>
            {:else if menuFor === 'p:' + n.id}
              <!-- svelte-ignore a11y_interactive_supports_focus -->
              <div class="pop menu" class:up={menuUp} class:end={menuEnd} class:measuring role="menu" aria-label={t('Note project')} onkeydown={(e) => menuKey(e, n)}>
                <button role="menuitemradio" aria-checked={!n.workspace} onclick={() => pickProject(n, '')}>
                  <span class="dot none" aria-hidden="true"></span><span class="label">{t('No project')}</span>
                  {#if !n.workspace}<span class="check" aria-hidden="true">✓</span>{/if}
                </button>
                {#each workspaces as w (w.id)}
                  <button role="menuitemradio" aria-checked={n.workspace === w.id} title={w.name} onclick={() => pickProject(n, w.id)}>
                    <span class="dot" style:background={projectColors.get(w.id) || 'var(--line)'} aria-hidden="true"></span>
                    <span class="label">{w.name}</span>
                    {#if n.workspace === w.id}<span class="check" aria-hidden="true">✓</span>{/if}
                  </button>
                {/each}
              </div>
            {/if}
          </article>
        {/each}
        {#if !notes.length}
          <!-- At the canvas origin, not stuck to the screen: it moves with it. -->
          <div class="origin">
            <Icon of="pin" size="3.5rem" tint />
            <p>{t('Your space starts here.')}<br />{t('Press “+ Note” to stick a post-it and drag it wherever you like.')}</p>
          </div>
        {/if}
      </div>

    {/if}

    {#if error}<p class="oops" role="alert">{error} <button onclick={() => (error = '')}>{t('close')}</button></p>{/if}


  </div>
</div>

<svelte:window onkeydown={spaceKey} />
<Confirm bind:ask={doom} />

{#snippet glyph(k: Align)}
  <svg class="glyph" viewBox="0 0 16 16" aria-hidden="true">
    {#if k === 'left'}<path d="M2 1.5v13" /><rect x="4" y="3.5" width="9" height="3" rx="1" /><rect x="4" y="9.5" width="5.5" height="3" rx="1" />
    {:else if k === 'hcenter'}<path d="M8 1.5v13" /><rect x="3" y="3.5" width="10" height="3" rx="1" /><rect x="5" y="9.5" width="6" height="3" rx="1" />
    {:else if k === 'right'}<path d="M14 1.5v13" /><rect x="3" y="3.5" width="9" height="3" rx="1" /><rect x="6.5" y="9.5" width="5.5" height="3" rx="1" />
    {:else if k === 'top'}<path d="M1.5 2h13" /><rect x="3.5" y="4" width="3" height="9" rx="1" /><rect x="9.5" y="4" width="3" height="5.5" rx="1" />
    {:else if k === 'vmiddle'}<path d="M1.5 8h13" /><rect x="3.5" y="3" width="3" height="10" rx="1" /><rect x="9.5" y="5" width="3" height="6" rx="1" />
    {:else if k === 'bottom'}<path d="M1.5 14h13" /><rect x="3.5" y="3" width="3" height="9" rx="1" /><rect x="9.5" y="6.5" width="3" height="5.5" rx="1" />
    {:else if k === 'hdist'}<path d="M1.5 2v12M14.5 2v12" /><rect x="6.5" y="4" width="3" height="8" rx="1" />
    {:else}<path d="M2 1.5h12M2 14.5h12" /><rect x="4" y="6.5" width="8" height="3" rx="1" />{/if}
  </svg>
{/snippet}

<style>
  .space { height: 100%; min-height: 0; display: flex; flex-direction: column; }
  .canvas {
    position: relative; flex: 1; min-height: 0; overflow: hidden;
    cursor: grab; touch-action: none; user-select: none; -webkit-user-select: none;
  }
  .canvas :is(input, :global(.cm-editor)) { user-select: text; -webkit-user-select: text; }
  .canvas.panning { cursor: grabbing; }
  .canvas.dropping { box-shadow: inset 0 0 0 3px color-mix(in oklab, var(--accent) 55%, transparent); }
  .world { position: absolute; left: 0; top: 0; transform-origin: 0 0; }

  .topbar {
    position: absolute; top: 1rem; left: 1rem; right: 1rem; z-index: 10001;
    display: grid; grid-template-columns: minmax(0, 1fr) auto minmax(0, 1fr); align-items: center; gap: 0.6rem;
    pointer-events: none;
  }
  .topbar > * { pointer-events: auto; }
  .topbar > .ctrl { grid-column: 1; justify-self: start; }
  .topbar > .head { grid-column: 2; grid-row: 1; }
  .topbar > .ctrl.align { grid-row: 2; }
  .head {
    position: relative;
    display: flex; align-items: center; gap: 0.5rem; min-height: 42px; padding: 0.5rem 0.9rem;
    border: 1px solid var(--line); border-radius: 999px; background: var(--surface-solid);
    box-shadow: 0 4px 16px rgb(0 0 0 / 0.16); cursor: default; white-space: nowrap;
  }
  .pane-name { font-size: 1.5rem; display: inline-flex; align-items: center; gap: 0.35rem; }
  .count { padding: 0 0.45rem; border-radius: 999px; background: var(--hover); font-size: 0.75rem; }

  .ctrl {
    display: flex; align-items: center; gap: 0.2rem; padding: 0.2rem;
    border: 1px solid var(--line); border-radius: 999px; background: var(--surface-solid); font-size: 0.78rem;
    box-shadow: 0 4px 14px rgb(0 0 0 / 0.15); cursor: default;
  }
  .ctrl button { min-width: 26px; height: 26px; border: 0; border-radius: 999px; background: none; color: var(--text); cursor: pointer; }
  .ctrl button:hover { background: var(--hover); }
  .ctrl .add { padding: 0 0.75rem; background: var(--accent); color: white; font-weight: 700; white-space: nowrap; }
  .ctrl .add:hover { background: color-mix(in oklab, var(--accent) 85%, black); }
  .ctrl .sep { width: 1px; height: 18px; background: var(--line); margin: 0 0.2rem; }
  .zoom { min-width: 2.8rem; text-align: center; color: var(--muted); }
  .ctrl button:disabled { opacity: 0.35; }
  .glyph { width: 16px; height: 16px; fill: none; stroke: currentColor; stroke-width: 1.4; stroke-linecap: round; vertical-align: middle; }
  .glyph rect { fill: currentColor; fill-opacity: 0.28; }
  .marquee { position: absolute; z-index: 10000; pointer-events: none; border: 1.5px dashed var(--accent); border-radius: 6px;
    background: color-mix(in oklab, var(--accent) 12%, transparent); }

  .dot { flex: none; display: inline-block; width: 0.75rem; height: 0.75rem; border-radius: 999px; border: 1px solid rgb(0 0 0 / 0.15); }
  .dot.none { border: 1.5px dashed var(--muted); }
  .sw { flex: none; width: 1.1rem; height: 1.1rem; border-radius: 999px; border: 1px solid rgb(0 0 0 / 0.18); }
  .x { border: 0; color: var(--color-error-500); font-weight: 800; line-height: 1; }

  /* The post-it. */
  .note {
    position: absolute; display: flex; flex-direction: column; gap: 0.35rem; padding: 0.55rem 0.75rem 0.45rem;
    border-radius: 4px 4px 14px 4px; border-top: 7px solid var(--band); background: var(--paper); color: #1f2430;
    box-shadow: 0 1px 2px rgb(0 0 0 / 0.12), 0 10px 24px rgb(0 0 0 / 0.16); cursor: grab; outline: none;
    transition: box-shadow 0.15s ease;
  }
  .note:focus-visible { box-shadow: 0 0 0 3px var(--accent), 0 10px 24px rgb(0 0 0 / 0.16); }
  .note:hover { box-shadow: 0 1px 2px rgb(0 0 0 / 0.12), 0 16px 32px rgb(0 0 0 / 0.22); }
  .note.moving { cursor: grabbing; box-shadow: 0 22px 44px rgb(0 0 0 / 0.3); transform: rotate(-1deg); }
  .note.selected { box-shadow: 0 0 0 2.5px var(--accent), 0 10px 24px rgb(0 0 0 / 0.18); }
  .note.editing { cursor: default; box-shadow: 0 0 0 2px var(--accent), 0 22px 44px rgb(0 0 0 / 0.28); }
  .bar { display: flex; align-items: center; gap: 0.35rem; }
  .grip { padding: 0; border: 0; background: none; color: rgb(31 36 48 / 0.35); font-size: 0.9rem; line-height: 1; cursor: grab; }
  /* A finger's handle: a bigger target around the same dots. */
  @media (pointer: coarse) {
    .grip { display: inline-grid; place-items: center; min-width: 2rem; min-height: 2rem; margin: -0.45rem -0.2rem -0.45rem -0.45rem; font-size: 1.15rem; touch-action: none; }
  }
  .title { flex: 1; min-width: 0; text-overflow: ellipsis; border: 0; border-radius: 4px; padding: 0.1rem 0.2rem; background: transparent; color: inherit; font-weight: 800; text-transform: uppercase; letter-spacing: 0.02em; font-size: 0.9rem; cursor: text; }
  .title:focus { background: rgb(255 255 255 / 0.55); outline: none; }
  .ptag { align-self: flex-start; display: inline-flex; align-items: center; gap: 0.3rem; max-width: 100%; padding: 0.05rem 0.45rem; border-radius: 999px; background: rgb(255 255 255 / 0.55); font-size: 0.7rem; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  /* Room to spare for the text cursor: it should show that you write there.
     What does not fit is cut with "…"; while writing, it shows whole. */
  .body { position: relative; min-height: 5rem; max-height: 22rem; overflow: hidden; border-radius: 6px; transition: background 0.15s ease; }
  .body:hover { background: rgb(255 255 255 / 0.28); }
  .body:global(.clipped)::after {
    content: '…'; position: absolute; left: 0; right: 0; bottom: 0; height: 2rem; display: flex; align-items: flex-end; justify-content: flex-end;
    padding: 0 0.35rem 0.1rem; background: linear-gradient(to bottom, transparent, var(--paper) 75%);
    color: rgb(31 36 48 / 0.75); font-weight: 800; font-size: 1.1rem; line-height: 1; pointer-events: none;
  }
  .body :global(.prose) { color: #1f2430; font-size: 14.5px; }
  .body :global(.prose > :first-child) { margin-top: 0; }
  .body :global(.prose > :last-child) { margin-bottom: 0; }
  .empty-note { color: rgb(31 36 48 / 0.5); font-size: 0.85rem; font-style: italic; }
  .editor { display: flex; flex-direction: column; gap: 0.35rem; cursor: auto; }
  /* The editor uses the theme's surface, not the paper: in dark mode,
     CodeMirror's light text on a pastel would not be readable. */
  .editor :global(.cm-editor) { border-radius: 8px; }
  .editor :global(.cm-content) { font-size: 15px; }
  .editor-surface { padding: 0.3rem; border-radius: 10px; background: var(--surface-solid); color: var(--text); box-shadow: inset 0 0 0 1px var(--line); }
  .editor-actions { display: flex; align-items: center; justify-content: flex-end; gap: 0.4rem; }
  .vim { padding: 0.15rem 0.5rem; border: 1px solid rgb(31 36 48 / 0.25); border-radius: 7px; color: rgb(31 36 48 / 0.65);
    font-family: ui-monospace, SFMono-Regular, Menlo, monospace; font-size: 0.72rem; }
  .vim:hover { background: rgb(0 0 0 / 0.06); }
  .vim.on { color: #0b6f86; border-color: #0b6f86; background: rgb(255 255 255 / 0.55); font-weight: 700; }
  .done { padding: 0.2rem 0.75rem; border-radius: 8px; background: #1f2430; color: white; font-size: 0.8rem; font-weight: 700; }
  .files { display: flex; flex-direction: column; gap: 0.2rem; font-size: 0.75rem; }
  .files li { display: flex; align-items: center; gap: 0.25rem; }
  .files a { flex: 1; min-width: 0; display: flex; align-items: center; gap: 0.35rem; text-decoration: underline; }
  .files a span { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .files img { width: 2rem; height: 2rem; object-fit: cover; border-radius: 4px; }
  .tools { display: flex; align-items: center; gap: 0.15rem; padding-top: 0.3rem; border-top: 1px solid rgb(0 0 0 / 0.08); opacity: 0; transition: opacity 0.15s ease; }
  .note:is(:hover, :focus-within, .editing) .tools { opacity: 1; }
  .tool { display: inline-grid; place-items: center; width: 1.8rem; height: 1.8rem; border-radius: 8px; cursor: pointer; }
  .swatch-icon { width: 1rem; height: 1rem; border-radius: 999px; border: 2px solid rgb(31 36 48 / 0.45); box-shadow: inset 0 0 0 2px rgb(255 255 255 / 0.6); }
  .tool:hover { background: rgb(0 0 0 / 0.07); }
  .tool.trash { margin-left: auto; }
  .edge { position: absolute; z-index: 1; touch-action: none; }
  .edge.e { top: 10px; right: -4px; bottom: 18px; width: 9px; }
  .edge.s { left: 10px; right: 18px; bottom: -4px; height: 9px; }
  .edge.se { right: -2px; bottom: -2px; width: 22px; height: 22px; border-radius: 0 0 14px 0;
    background: linear-gradient(135deg, transparent 58%, rgb(31 36 48 / 0.3) 58%); opacity: 0; transition: opacity 0.15s ease; }
  .note:is(:hover, :focus-within) .edge.se { opacity: 1; }
  /* While writing, the editor sets the height: only the width changes. */
  .note.editing .edge:is(.s, .se) { display: none; }
  /* With a chosen height, the text takes what is left and the footer stays at the bottom. */
  .note.sized .body { flex: 1; min-height: 1.5rem; max-height: none; }
  .note.sized .files { flex: none; max-height: 30%; overflow: hidden; }
  .note.sized .tools { margin-top: auto; }
  /* Note dropdown: theme surface and borders, like any menu. Attached to the
     footer (where its buttons are): below the note, or above the footer if it
     does not fit below. */
  .note > .pop {
    position: absolute; left: 0.4rem; top: calc(100% + 6px); z-index: 2; width: 14rem; max-height: 18rem; overflow-y: auto;
    display: flex; flex-direction: column; gap: 1px; padding: 0.3rem;
    border: 1px solid var(--line); border-radius: 12px; background: var(--surface-solid); color: var(--text);
    box-shadow: 0 14px 34px rgb(0 0 0 / 0.28); cursor: default; animation: drop 120ms ease-out;
  }
  .note > .pop.up { top: auto; bottom: 2.9rem; animation-name: rise; }
  .note > .pop.end { left: auto; right: 0.4rem; }
  .note > .pop.measuring { visibility: hidden; animation: none; }
  @keyframes drop { from { opacity: 0; transform: translateY(-4px); } }
  @keyframes rise { from { opacity: 0; transform: translateY(4px); } }
  .menu button { display: flex; align-items: center; gap: 0.55rem; width: 100%; padding: 0.38rem 0.5rem; border-radius: 8px;
    color: var(--text); font-size: 0.84rem; text-align: left; }
  .menu button:hover, .menu button:focus-visible { background: var(--hover); outline: none; }
  .menu button[aria-checked='true'] { background: color-mix(in oklab, var(--accent) 14%, transparent); font-weight: 700; }
  .menu .label { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .menu .check { color: var(--accent); font-weight: 800; }
  /* Its own width: fitted to the note, on a narrow one it shrank to a
     scrolling column. Six rows of four fit without scrolling. */
  .note > .pop.menu.colors { width: 21rem; max-height: none; overflow: visible; padding: 0.5rem; }
  .menu.colors .grid { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 0.2rem; }
  .menu.colors button { flex-direction: column; align-items: center !important; gap: 0.25rem; padding: 0.45rem 0.2rem 0.35rem; border-radius: 10px; text-align: center; }
  .menu.colors .sw { width: 1.9rem; height: 1.9rem; display: grid; place-items: center; }
  .menu.colors .cname { max-width: 100%; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-size: 1.05rem; line-height: 1.1; color: var(--text); }
  .menu.colors button[aria-checked='true'] { font-weight: 400; }
  .menu.colors .check { color: #1f2430; font-size: 0.9rem; }
  .menu.colors button[aria-checked='true'] .sw { outline: 2px solid var(--accent); outline-offset: 2px; }

  .origin { position: absolute; left: 0; top: 0; width: 22rem; transform: translate(-50%, -50%); display: grid; justify-items: center;
    gap: 0.75rem; text-align: center; color: var(--muted); pointer-events: none; }
  .origin p { line-height: 1.5; }
  .oops { position: absolute; bottom: 6rem; left: 50%; transform: translateX(-50%); z-index: 10002; padding: 0.5rem 0.8rem; border-radius: 10px; background: var(--surface-solid); color: var(--color-error-500); box-shadow: 0 6px 18px rgb(0 0 0 / 0.2); font-size: 0.85rem; }
  .oops button { margin-left: 0.5rem; text-decoration: underline; }

  /* A tablet: no room to centre the badge between the controls and Presence
     (the top-right corner): it follows the controls, clear of the corner. */
  @media (min-width: 651px) and (max-width: 1100px) {
    .topbar { grid-template-columns: auto minmax(0, 1fr); right: 9rem; }
    .topbar > .head { justify-self: start; }
  }
  @media (max-width: 650px) {
    /* Presence owns the top-right corner: the title goes to its left. */
    .topbar { display: contents; }
    .head { position: absolute; z-index: 10001; top: 1rem; left: 1rem; max-width: calc(100% - 6.5rem); }
    .pane-name { font-size: 1.15rem; }
    .ctrl { position: absolute; z-index: 10001; right: 1rem; bottom: 10.5rem; }
    .ctrl.align { bottom: 13.1rem; max-width: calc(100% - 2rem); overflow-x: auto; }
  }
  /* A phone zooms with two fingers: of the zoom, only "show all" stays. */
  @media (max-width: 720px) {
    .topbar > .ctrl:not(.align) > :is(button:nth-of-type(2), .zoom, button:nth-of-type(3), .sep) { display: none; }
    /* "+ Note" and fit across from the title, at its height. */
    .topbar > .ctrl:not(.align) { top: 1rem; bottom: auto; height: 42px; padding: 3px; gap: 0.3rem; }
    .topbar > .ctrl:not(.align) button { height: 34px; min-width: 34px; display: grid; place-items: center; font-size: 0.9rem; }
    .topbar > .ctrl:not(.align) .add { display: inline-flex; align-items: center; padding: 0 0.9rem; }
    .head { max-width: calc(100% - 2rem - 9rem); }
  }
  @media (prefers-reduced-motion: reduce) { .tools, .note { transition: none; } .note > .pop { animation: none; } .note.moving { transform: none; } }
</style>
