<script lang="ts" generics="N extends GraphNode">
  // The 3D view of the blobs, for reading the connections. A <canvas> with a
  // hand-made perspective projection (lib/graph3d), no dependencies: each blob
  // is a sphere of points and their centres, another larger sphere.
  //
  // Dragging rotates, the wheel zooms, "Fit all" frames. It turns slowly on its
  // own until you touch it (not if the system asks for reduced motion). With the
  // cursor over a bubble its edges and neighbours light up; over a blob, the
  // edges that enter and leave it. A click opens, as in Blobs.
  //
  // A canvas cannot be navigated with the keyboard: the Blobs view is for that,
  // and the canvas label says so.
  import { onMount, untrack, type Snippet } from 'svelte';
  import Icon from './Icon.svelte';
  import { layout3d, project, fitOrbit, rotate, AXIS_VIEWS, nearestYaw, type Orbit, type Projected } from '../lib/graph3d';
  import type { GraphGroup, GraphLink, GraphNode, MapKind } from '../lib/graph';
  import { STATE_SPHERE, type Look, type Sphere } from '../lib/encoding';
  import { api } from '../lib/api';
  import { t } from '../lib/i18n';
  import FitIcon from '@lucide/svelte/icons/maximize-2';

  let { nodes, universe, groups, links, kind, title = '', empty = '', resetKey, looks, onopen, tools }: {
    nodes: N[]; universe: N[]; groups: GraphGroup[]; links: GraphLink[]; kind: MapKind;
    title?: string; empty?: string; resetKey: string; looks?: Map<string, Look>; onopen: (node: N) => void;
    /** beside the controls pill, on its right: the board's filters */
    tools?: Snippet;
  } = $props();

  let wrap: HTMLDivElement;
  let cv: HTMLCanvasElement;
  let size = $state({ w: 1000, h: 600 });
  const layout = $derived(layout3d(universe, groups));
  const focal = $derived(Math.min(size.w, size.h) * 1.1);
  let orbit = $state<Orbit>({ yaw: 0.6, pitch: -0.32, dist: 1200 });
  // 3D view preferences, per person in this browser: invert the drag and
  // whether it turns on its own. Read without trusting what was stored.
  const prefKey = () => `bubble.board.3d.${api.me?.id ?? 'local'}`;
  // `spin`: 'auto' turns on its own from when the view opens and pauses PAUSE_MS
  // after each interaction; 'off', never.
  // What was stored before as a boolean is read: true meant "turns on its own".
  const saved = (() => {
    try {
      const v = JSON.parse(localStorage.getItem(prefKey()) ?? '{}');
      return { invert: v.invert === true, spin: (v.spin === 'off' || v.spin === false ? 'off' : 'auto') as 'auto' | 'off' };
    } catch { return { invert: false, spin: 'auto' as const }; }
  })();
  let invert = $state(saved.invert);
  let spinMode = $state<'auto' | 'off'>(saved.spin);
  let spinning = $state(false);
  $effect(() => { const v = JSON.stringify({ invert, spin: spinMode }); try { localStorage.setItem(prefKey(), v); } catch { /* lasts the tab */ } });
  // Automatic: turns from when the view opens (on load, on coming back from
  // another layout or level, which mount it again, and on returning to the
  // browser tab). Dragging pauses it PAUSE_MS; hover, while it lasts and
  // HOVER_RESUME_MS after.
  const PAUSE_MS = 10_000;
  let idle: ReturnType<typeof setTimeout> | undefined;
  function spin() {
    clearTimeout(idle);
    spinning = spinMode === 'auto' && !reduced;
    if (spinning) kick();
  }
  function touch() {
    spinning = false;
    clearTimeout(idle);
    if (spinMode === 'auto' && !reduced) idle = setTimeout(spin, PAUSE_MS);
  }
  function toggleSpin() {
    spinMode = spinMode === 'auto' ? 'off' : 'auto';
    spin();
  }
  let hover = $state('');
  let hoverBlob = $state<string | null>(null);
  let grabbing = $state(false);
  const reduced = typeof matchMedia === 'function' && matchMedia('(prefers-reduced-motion: reduce)').matches;
  const groupName = (id: string) => groups.find((g) => g.id === id)?.name ?? (id || t('No tags'));
  const lookOf = (n: N): Look => looks?.get(n.id) ?? { size: 1, sphere: STATE_SPHERE[n.life] ?? STATE_SPHERE.hot, match: true };

  function fit() {
    orbit = { ...orbit, dist: fitOrbit(layout.extent, Math.min(size.w, size.h - 160), focal) };
  }
  // Frames on a change of scope or size; `fit` reads and writes `orbit`.
  $effect(() => { void resetKey; void size.w; void size.h; untrack(fit); });

  // One pre-drawn sphere per colour (the gradients of Orb.svelte), so each
  // frame only copies images.
  const sprites = new Map<string, HTMLCanvasElement>();
  function sprite(s: Sphere) {
    let c = sprites.get(s.key);
    if (c) return c;
    c = document.createElement('canvas');
    c.width = c.height = 96;
    const g = c.getContext('2d')!, R = 46, m = 48;
    const lin = g.createLinearGradient(m - R * 0.5, m - R, m + R * 0.5, m + R);
    lin.addColorStop(0.08, s.g1); lin.addColorStop(0.52, s.g2); lin.addColorStop(0.96, s.g3);
    g.fillStyle = lin; g.beginPath(); g.arc(m, m, R, 0, Math.PI * 2); g.fill();
    const low = g.createRadialGradient(m + R * 0.4, m + R * 0.56, 0, m + R * 0.4, m + R * 0.56, R * 1.2);
    low.addColorStop(0, s.g3); low.addColorStop(1, 'transparent');
    g.fillStyle = low; g.beginPath(); g.arc(m, m, R, 0, Math.PI * 2); g.fill();
    const shade = g.createRadialGradient(m - R * 0.2, m - R * 0.28, R * 0.6, m - R * 0.2, m - R * 0.28, R * 1.4);
    shade.addColorStop(0, 'rgba(0,0,0,0)'); shade.addColorStop(1, 'rgba(0,0,0,0.34)');
    g.fillStyle = shade; g.beginPath(); g.arc(m, m, R, 0, Math.PI * 2); g.fill();
    const sheen = g.createRadialGradient(m - R * 0.28, m - R * 0.36, 0, m - R * 0.28, m - R * 0.36, R * 0.5);
    sheen.addColorStop(0, 'rgba(255,255,255,0.95)'); sheen.addColorStop(1, 'rgba(255,255,255,0)');
    g.fillStyle = sheen; g.beginPath(); g.ellipse(m - R * 0.26, m - R * 0.34, R * 0.44, R * 0.32, 0, 0, Math.PI * 2); g.fill();
    sprites.set(s.key, c);
    return c;
  }

  // One frame's data: projected positions, for drawing and for hover.
  let shot: { id: string; p: Projected; r: number }[] = [];
  const shown = $derived(new Set(nodes.map((n) => n.id)));
  const byId = $derived(new Map(nodes.map((n) => [n.id, n])));
  const neighbors = $derived.by(() => {
    const m = new Map<string, Set<string>>();
    for (const l of links) {
      if (!m.has(l.source)) m.set(l.source, new Set());
      if (!m.has(l.target)) m.set(l.target, new Set());
      m.get(l.source)!.add(l.target); m.get(l.target)!.add(l.source);
    }
    return m;
  });

  // The theme colours, read once and again only if the theme changes: reading
  // styles on every frame of the spin forced recomputing them 60 times a second.
  let palette: { text: string; faint: string; bg: string; accent: string } | null = null;
  function readPalette() {
    const st = getComputedStyle(wrap), v = (n: string, f: string) => st.getPropertyValue(n).trim() || f;
    palette = { text: v('--text', '#e5e7eb'), faint: v('--faint', '#94a3b8'), bg: v('--bg', '#0b0f17'), accent: v('--accent', '#22d3ee') };
  }

  const FLOOR_LINES = 8; // per side, from the centre
  const FLOOR_STEPS = 16; // segments per line: the perspective curves and clips
  function floor(g: CanvasRenderingContext2D, cx: number, cy: number, faint: string, accent: string) {
    const E = layout.extent, y = E * 1.08, L = E * 1.6, step = L / FLOOR_LINES;
    const seg = (ax: number, az: number, bx: number, bz: number, axis: boolean) => {
      for (let i = 0; i < FLOOR_STEPS; i++) {
        const t0 = i / FLOOR_STEPS, t1 = (i + 1) / FLOOR_STEPS;
        const x0 = ax + (bx - ax) * t0, z0 = az + (bz - az) * t0, x1 = ax + (bx - ax) * t1, z1 = az + (bz - az) * t1;
        const a = project({ x: x0, y, z: z0 }, orbit, focal, cx, cy), b = project({ x: x1, y, z: z1 }, orbit, focal, cx, cy);
        if (!a || !b) continue;
        // A disc, not a square: it fades with the distance from the centre.
        const r = Math.hypot((x0 + x1) / 2, (z0 + z1) / 2) / L;
        if (r >= 1) continue;
        g.globalAlpha = (axis ? 0.5 : 0.22) * (1 - r) * (1 - r);
        g.beginPath(); g.moveTo(a.x, a.y); g.lineTo(b.x, b.y); g.stroke();
      }
    };
    g.setLineDash([]);
    g.lineWidth = 1;
    for (let k = -FLOOR_LINES; k <= FLOOR_LINES; k++) {
      const axis = k === 0;
      g.strokeStyle = axis ? accent : faint;
      seg(k * step, -L, k * step, L, axis);
      seg(-L, k * step, L, k * step, axis);
    }
    g.globalAlpha = 1;
  }

  function draw() {
    if (!cv) return;
    const dpr = devicePixelRatio || 1;
    const g = cv.getContext('2d')!;
    g.setTransform(dpr, 0, 0, dpr, 0, 0);
    g.clearRect(0, 0, size.w, size.h);
    const cx = size.w / 2, cy = size.h / 2 + 10;
    if (!palette) readPalette();
    const { text, faint, bg, accent } = palette!;
    // Sphere size relative to the figure: reads the same with 20 points as with 400.
    const base = layout.extent * (kind === 'bubbles' ? 0.026 : 0.014);
    // The floor: a grid on a horizontal plane under the figure, which turns with
    // it and fades towards the edge, with the two central axes marked.
    // It goes first, so it stays under everything.
    floor(g, cx, cy, faint, accent);
    shot = [];
    const at = new Map<string, Projected>();
    for (const n of nodes) {
      const q = layout.positions.get(n.id);
      if (!q) continue;
      const p = project(q, orbit, focal, cx, cy);
      if (!p) continue;
      at.set(n.id, p);
      shot.push({ id: n.id, p, r: Math.max(3, base * lookOf(n).size * p.scale) });
    }
    const near = hover ? neighbors.get(hover) ?? new Set<string>() : null;
    const touches = (id: string) => (hover ? id === hover || near!.has(id) : hoverBlob !== null ? byId.get(id)?.group === hoverBlob : true);
    // Edges: what is behind is fainter; with a focus, what touches it lights up.
    const depths = shot.map((s) => s.p.depth);
    const dMin = Math.min(...depths), dMax = Math.max(...depths);
    const fade = (d: number) => (dMax === dMin ? 1 : 0.35 + 0.65 * (d - dMin) / (dMax - dMin));
    for (const l of links) {
      const a = at.get(l.source), b = at.get(l.target);
      if (!a || !b) continue;
      const lit = hover ? l.source === hover || l.target === hover : hoverBlob !== null ? byId.get(l.source)?.group === hoverBlob || byId.get(l.target)?.group === hoverBlob : false;
      const focusOn = hover || hoverBlob !== null;
      const okLook = lookOf(byId.get(l.source)!).match && lookOf(byId.get(l.target)!).match;
      g.globalAlpha = (lit ? 0.95 : focusOn ? 0.05 : 0.28) * fade((a.depth + b.depth) / 2) * (okLook ? 1 : 0.25);
      g.strokeStyle = lit ? accent : faint;
      g.lineWidth = lit ? 1.6 : 1;
      if (l.kind === 'related') g.setLineDash([3, 5]); else g.setLineDash([]);
      g.beginPath(); g.moveTo(a.x, a.y); g.lineTo(b.x, b.y); g.stroke();
      if (l.kind === 'dependency') {
        const ang = Math.atan2(b.y - a.y, b.x - a.x), tip = 7 + 4 * b.scale;
        const ex = b.x - Math.cos(ang) * (base * b.scale + 2), ey = b.y - Math.sin(ang) * (base * b.scale + 2);
        g.setLineDash([]);
        g.beginPath(); g.moveTo(ex, ey);
        g.lineTo(ex - Math.cos(ang - 0.4) * tip, ey - Math.sin(ang - 0.4) * tip);
        g.moveTo(ex, ey);
        g.lineTo(ex - Math.cos(ang + 0.4) * tip, ey - Math.sin(ang + 0.4) * tip);
        g.stroke();
      }
    }
    g.setLineDash([]);
    // Spheres, back to front.
    for (const s of [...shot].sort((a, b) => a.p.depth - b.p.depth)) {
      const n = byId.get(s.id)!, look = lookOf(n);
      const dim = (hover || hoverBlob !== null) && !touches(s.id);
      g.globalAlpha = (look.match ? 1 : 0.16) * (dim ? 0.18 : 1) * fade(s.p.depth);
      const r = s.id === hover ? s.r * 1.7 : s.r;
      g.drawImage(sprite(look.sphere), s.p.x - r, s.p.y - r, r * 2, r * 2);
    }
    // Blob titles, at their projected centre, larger the closer they are.
    g.globalAlpha = 1;
    g.textAlign = 'center';
    g.lineJoin = 'round';
    for (const [id, b] of layout.blobs) {
      if (!nodes.some((n) => n.group === id)) continue;
      const p = project({ x: b.x, y: b.y - b.radius - 18, z: b.z }, orbit, focal, cx, cy);
      if (!p) continue;
      const px = Math.max(13, Math.min(26, 30 * p.scale));
      g.font = `600 ${px}px var(--font-display), system-ui, sans-serif`;
      g.globalAlpha = (hoverBlob === null && !hover) || hoverBlob === id ? fade(p.depth) : 0.3;
      g.strokeStyle = bg; g.lineWidth = 5; g.strokeText(groupName(id), p.x, p.y);
      g.fillStyle = text; g.fillText(groupName(id), p.x, p.y);
    }
    // The name of the bubble under the cursor, and nothing else.
    const h = hover ? shot.find((s) => s.id === hover) : undefined;
    if (h) {
      g.globalAlpha = 1;
      g.font = `700 16px system-ui, sans-serif`;
      const label = byId.get(h.id)!.name;
      g.strokeStyle = bg; g.lineWidth = 5; g.strokeText(label, h.p.x, h.p.y + h.r * 1.7 + 20);
      g.fillStyle = text; g.fillText(label, h.p.x, h.p.y + h.r * 1.7 + 20);
    }
    g.globalAlpha = 1;
  }

  // One frame when something changed; continuous only while it turns on its own.
  let frame = 0;
  function kick() { if (!frame) frame = requestAnimationFrame(tick); }
  // Hover pauses the spin; when it ends, it resumes HOVER_RESUME_MS later.
  const HOVER_RESUME_MS = 300;
  let hoverRelease = 0, releaseTimer: ReturnType<typeof setTimeout> | undefined, wasHovering = false;
  $effect(() => {
    const now = !!hover || hoverBlob !== null;
    if (wasHovering && !now) {
      hoverRelease = performance.now() + HOVER_RESUME_MS;
      clearTimeout(releaseTimer);
      releaseTimer = setTimeout(kick, HOVER_RESUME_MS + 16);
    }
    wasHovering = now;
  });
  function tick() {
    frame = 0;
    const hovering = !!hover || hoverBlob !== null;
    // A gesture only stops the spin once it is a drag (`moved`, from 4 px on):
    // a click without moving does not stop it, not even while the button is down.
    const turning = spinning && !reduced && !gesture?.moved && !hovering && performance.now() >= hoverRelease;
    if (turning) orbit = { ...orbit, yaw: orbit.yaw + 0.0016 };
    draw();
    // What turns may pass under a still cursor: it is looked up again, and if
    // it is a bubble, the spin pauses as with a hover.
    if (turning && pointerAt) {
      const h = pick(pointerAt);
      if (h.node !== hover || (h.node ? null : h.blob) !== hoverBlob) { hover = h.node; hoverBlob = h.node ? null : h.blob; }
    }
    // Stopped (hover, wait or drag), it does not redraw in vain: a state change
    // or the timer wakes it.
    if (turning) kick();
  }
  $effect(() => { void orbit; void nodes; void links; void looks; void hover; void hoverBlob; void size.w; kick(); });

  onMount(() => {
    const ro = new ResizeObserver(([e]) => {
      size = { w: e.contentRect.width, h: e.contentRect.height };
      const dpr = devicePixelRatio || 1;
      cv.width = Math.round(size.w * dpr); cv.height = Math.round(size.h * dpr);
      kick();
    });
    ro.observe(wrap);
    // Wheel: not passive, so the gesture does not scroll the page.
    const wheel = (e: WheelEvent) => {
      e.preventDefault();
      orbit = { ...orbit, dist: Math.max(layout.extent * 0.4, Math.min(layout.extent * 12, orbit.dist * Math.exp(e.deltaY * 0.0015))) };
    };
    cv.addEventListener('wheel', wheel, { passive: false });
    const theme = new MutationObserver(() => { readPalette(); kick(); });
    theme.observe(document.documentElement, { attributes: true, attributeFilter: ['class', 'data-mode', 'data-theme', 'style'] });
    spin();
    const visible = () => { if (document.visibilityState === 'visible') spin(); };
    document.addEventListener('visibilitychange', visible);
    return () => { theme.disconnect(); ro.disconnect(); cv.removeEventListener('wheel', wheel); document.removeEventListener('visibilitychange', visible); cancelAnimationFrame(frame); cancelAnimationFrame(tween); clearTimeout(idle); clearTimeout(releaseTimer); frame = 0; };
  });

  // Dragging rotates; a click without moving opens what is under the cursor.
  let gesture: { x: number; y: number; yaw: number; pitch: number; moved: boolean; id: string } | null = null;
  let pointerAt: { clientX: number; clientY: number } | null = null;
  function pick(ev: { clientX: number; clientY: number }): { node: string; blob: string | null } {
    const r = cv.getBoundingClientRect(), x = ev.clientX - r.left, y = ev.clientY - r.top;
    let best = '', bestD = Infinity, bestDepth = -Infinity;
    for (const s of shot) {
      const d = Math.hypot(s.p.x - x, s.p.y - y);
      // The front one wins if two touch under the cursor.
      if (d <= Math.max(s.r, 10) + 6 && (d < bestD - 4 || (Math.abs(d - bestD) <= 4 && s.p.depth > bestDepth))) { best = s.id; bestD = d; bestDepth = s.p.depth; }
    }
    if (best) return { node: best, blob: byId.get(best)?.group ?? null };
    // No point: inside the silhouette of some blob?
    const cx = size.w / 2, cy = size.h / 2 + 10;
    let blob: string | null = null, blobDepth = -Infinity;
    for (const [id, b] of layout.blobs) {
      if (!nodes.some((n) => n.group === id)) continue;
      const p = project(b, orbit, focal, cx, cy);
      if (!p) continue;
      if (Math.hypot(p.x - x, p.y - y) <= Math.max(18, b.radius * p.scale + 14) && p.depth > blobDepth) { blob = id; blobDepth = p.depth; }
    }
    return { node: '', blob };
  }
  // Two fingers zoom; one turns it, as the mouse does.
  const fingers = new Map<number, { x: number; y: number }>();
  let pinchGap = 0;
  const gapNow = () => { const [a, b] = [...fingers.values()]; return Math.max(1, Math.hypot(a.x - b.x, a.y - b.y)); };
  function down(ev: PointerEvent) {
    if (ev.pointerType === 'touch') {
      fingers.set(ev.pointerId, { x: ev.clientX, y: ev.clientY });
      if (fingers.size === 2) { gesture = null; grabbing = false; pinchGap = gapNow(); cv.setPointerCapture(ev.pointerId); touch(); return; }
    }
    if (ev.button !== 0 || pinchGap) return;
    gesture = { x: ev.clientX, y: ev.clientY, yaw: orbit.yaw, pitch: orbit.pitch, moved: false, id: pick(ev).node };
    cv.setPointerCapture(ev.pointerId);
  }
  function move(ev: PointerEvent) {
    if (fingers.has(ev.pointerId)) fingers.set(ev.pointerId, { x: ev.clientX, y: ev.clientY });
    if (pinchGap) {
      if (fingers.size >= 2) { const g = gapNow(); zoom(g / pinchGap); pinchGap = g; }
      return;
    }
    if (!gesture) {
      pointerAt = { clientX: ev.clientX, clientY: ev.clientY };
      const h = pick(ev);
      hover = h.node; hoverBlob = h.node ? null : h.blob;
      return;
    }
    const dx = ev.clientX - gesture.x, dy = ev.clientY - gesture.y;
    // Only dragging pauses the spin (10 s from release).
    if (!gesture.moved && Math.hypot(dx, dy) > 4) { gesture.moved = true; grabbing = true; hover = ''; hoverBlob = null; touch(); }
    if (!gesture.moved) return;
    const sign = invert ? -1 : 1;
    orbit = { ...orbit, yaw: gesture.yaw + sign * dx * 0.006, pitch: Math.max(-1.35, Math.min(1.35, gesture.pitch + sign * dy * 0.006)) };
  }
  function up(ev: PointerEvent) {
    fingers.delete(ev.pointerId);
    if (pinchGap) {
      if (cv.hasPointerCapture(ev.pointerId)) cv.releasePointerCapture(ev.pointerId);
      if (!fingers.size) pinchGap = 0;
      return;
    }
    const g = gesture;
    gesture = null; grabbing = false;
    if (g?.moved) touch();
    if (cv.hasPointerCapture(ev.pointerId)) cv.releasePointerCapture(ev.pointerId);
    if (g && !g.moved && g.id) { const n = byId.get(g.id); if (n) onopen(n); }
  }
  // The gizmo: the three axes, rotated like the camera (no perspective). The
  // front one is drawn on top; the negative end, as a faint dot. Pressing an
  // axis turns the view to look along it.
  const GIZMO = 112; // side in px
  const GIZMO_R = 37; // length of an axis in px
  const AXES = [
    { key: 'x', label: 'X', color: 'oklch(0.68 0.19 25)', v: { x: 1, y: 0, z: 0 }, view: 'from the side' },
    { key: 'y', label: 'Y', color: 'oklch(0.74 0.17 145)', v: { x: 0, y: -1, z: 0 }, view: 'from above' },
    { key: 'z', label: 'Z', color: 'oklch(0.68 0.16 250)', v: { x: 0, y: 0, z: 1 }, view: 'from the front' },
  ] as const;
  const gizmo = $derived(AXES.map((a) => {
    const r = rotate(a.v, orbit);
    return { ...a, x: r.x * GIZMO_R, y: r.y * GIZMO_R, depth: r.depth };
  }).sort((a, b) => a.depth - b.depth));
  let tween = 0;
  function look(axis: keyof typeof AXIS_VIEWS) {
    cancelAnimationFrame(tween);
    const target = AXIS_VIEWS[axis];
    const from = { yaw: orbit.yaw, pitch: orbit.pitch };
    const to = { yaw: nearestYaw(from.yaw, target.yaw), pitch: target.pitch };
    if (reduced) { orbit = { ...orbit, ...to }; return; }
    const t0 = performance.now(), ms = 320;
    const step = (now: number) => {
      const t = Math.min(1, (now - t0) / ms), e = 1 - (1 - t) ** 3;
      orbit = { ...orbit, yaw: from.yaw + (to.yaw - from.yaw) * e, pitch: from.pitch + (to.pitch - from.pitch) * e };
      if (t < 1) tween = requestAnimationFrame(step);
    };
    tween = requestAnimationFrame(step);
  }
  function zoom(f: number) { orbit = { ...orbit, dist: Math.max(layout.extent * 0.4, Math.min(layout.extent * 12, orbit.dist / f)) }; }
  const label = $derived(t(kind === 'bubbles'
    ? '3D view of {n} bubbles in {blobs} blobs and {links} connections. To go through it with the keyboard, use the Blobs view.'
    : '3D view of {n} threads in {blobs} blobs and {links} connections. To go through it with the keyboard, use the Blobs view.',
    { n: nodes.length, blobs: groups.length, links: links.length }));
</script>

<div class="g3d" bind:this={wrap} data-hover={hover} data-hover-blob={hoverBlob ?? ''}>
  <div class="topbar">
    <div class="ctrl-wrap">
    <div class="ctrl" aria-label={t('3D view controls')}>
      <button aria-label={t('Zoom out 3D')} title={t('Zoom out')} onclick={() => zoom(1 / 1.25)}>−</button>
      <button aria-label={t('Zoom in 3D')} title={t('Zoom in')} onclick={() => zoom(1.25)}>+</button>
      <button aria-label={t('Fit 3D')} title={t('Fit all')} onclick={fit}><span class="fit-g">⤢</span><FitIcon class="fit-i" aria-hidden="true" /></button>
      <button class:auto={spinMode === 'auto'} aria-label={spinMode === 'auto' ? t('Auto-rotate: on') : t('Auto-rotate: off')} aria-pressed={spinMode === 'auto'}
        title={spinMode === 'auto' ? t('Turns on its own; pauses with the cursor over it and 10 s after dragging it · press to turn off') : t('No auto-rotate · press to turn it on')} onclick={toggleSpin}>⟳</button>
      <button aria-label={invert ? t('Drag inverted: back to normal') : t('Invert the drag')} aria-pressed={invert} title={invert ? t('Drag inverted') : t('Invert the drag')} onclick={() => (invert = !invert)}>⇄</button>
    </div>
    {#if tools}<div class="tools">{@render tools()}</div>{/if}
    </div>
    {#if title}<header class="head"><span class="pane-name display">{title}</span><span class="count">3D</span></header>{/if}
  </div>
  <div class="gizmo" role="group" aria-label={t('Orientation: press an axis to look along it')}>
    <svg viewBox={`${-GIZMO / 2} ${-GIZMO / 2} ${GIZMO} ${GIZMO}`} width={GIZMO} height={GIZMO} aria-hidden="true">
      <circle r={GIZMO / 2 - 5} class="ring" />
      {#each gizmo as a (a.key)}
        <circle cx={-a.x} cy={-a.y} r="4" fill={a.color} opacity={0.35 + 0.25 * (-a.depth + 1) / 2} />
      {/each}
      {#each gizmo as a (a.key)}
        <line x1="0" y1="0" x2={a.x} y2={a.y} stroke={a.color} stroke-width="3" stroke-linecap="round" opacity={0.55 + 0.45 * (a.depth + 1) / 2} />
        <circle cx={a.x} cy={a.y} r="11" fill={a.color} />
        <text x={a.x} y={a.y} dy="4.4" text-anchor="middle" class="axis-label">{a.label}</text>
      {/each}
    </svg>
    {#each gizmo as a (a.key)}
      <button class="axis-hit" style:left={`${GIZMO / 2 + a.x - 14}px`} style:top={`${GIZMO / 2 + a.y - 14}px`}
        aria-label={t('View {view} (axis {axis})', { view: t(a.view), axis: a.label })} title={t('View {view}', { view: t(a.view) })} onclick={() => look(a.key)}></button>
    {/each}
  </div>
  <p class="sr-only">{label}</p>
  <canvas bind:this={cv} aria-hidden="true" data-cursor={grabbing ? 'grabbing' : hover ? 'pointer' : 'grab'}
    onpointerdown={down} onpointermove={move} onpointerup={up} onpointercancel={up}
    onpointerleave={() => { pointerAt = null; if (!gesture) { hover = ''; hoverBlob = null; } }}></canvas>
  {#if empty && !nodes.length}
    <div class="empty"><Icon of="bubble" size="3.5rem" tint /><p>{empty}</p></div>
  {/if}
  <div class="legend3d">{t('Drag to turn · wheel to zoom · cursor over a bubble: its connections')}</div>
</div>

<style>
  .g3d { position: relative; width: 100%; height: 100%; overflow: hidden; overscroll-behavior: contain;
    background: radial-gradient(ellipse at 50% 45%, color-mix(in oklab, var(--surface-solid) 70%, transparent), transparent 75%); }
  .sr-only { position: absolute; width: 1px; height: 1px; overflow: hidden; clip: rect(0 0 0 0); white-space: nowrap; }
  canvas { width: 100%; height: 100%; display: block; touch-action: none; }
  canvas[data-cursor='pointer'] { cursor: var(--cur-pointer) !important; }
  .topbar { position: absolute; z-index: 2; top: 1rem; left: 1rem; right: 1rem; display: grid; grid-template-columns: minmax(0, 1fr) auto minmax(0, 1fr); align-items: center; gap: 0.6rem; pointer-events: none; }
  .topbar > * { pointer-events: auto; }
  .ctrl-wrap { grid-column: 1; justify-self: start; position: relative; }
  .tools { position: absolute; top: 50%; left: calc(100% + 0.5rem); transform: translateY(-50%); z-index: 3; }
  .ctrl { display: flex; align-items: center; gap: 0.2rem; padding: 0.25rem; border: 1px solid var(--line); border-radius: 999px; background: var(--surface-solid); box-shadow: 0 4px 16px rgb(0 0 0 / 0.16); }
  .ctrl button { width: 28px; height: 28px; border-radius: 999px; color: var(--text); }
  .ctrl button:hover, .ctrl button[aria-pressed='true'] { background: var(--hover); }
  .ctrl button.auto { color: var(--accent); }
  /* Under the zoom pill, on the left. */

  .gizmo { position: absolute; z-index: 2; top: calc(1rem + 36px + 1.5rem); left: 1rem; width: 112px; height: 112px; border-radius: 999px; background: color-mix(in oklab, var(--surface-solid) 85%, transparent); border: 1px solid var(--line); box-shadow: 0 4px 16px rgb(0 0 0 / 0.16); }
  .gizmo svg { display: block; }
  .gizmo .ring { fill: none; stroke: var(--line); stroke-dasharray: 2 4; }
  .axis-label { fill: white; font-size: 12px; font-weight: 800; pointer-events: none; }
  .axis-hit { position: absolute; width: 28px; height: 28px; border-radius: 999px; }
  .axis-hit:hover { box-shadow: 0 0 0 2px var(--text); }
  .axis-hit:focus-visible { outline: 2px solid var(--accent); outline-offset: 1px; }
  .head { grid-column: 2; display: flex; align-items: center; gap: 0.5rem; min-height: 42px; padding: 0.5rem 0.9rem; border: 1px solid var(--line); border-radius: 26px; background: var(--surface-solid); box-shadow: 0 4px 16px rgb(0 0 0 / 0.16); }
  .pane-name { font-size: 1.5rem; white-space: nowrap; }
  .count { padding: 0 0.45rem; border-radius: 999px; background: var(--hover); font-size: 0.75rem; }
  .empty { position: absolute; inset: 0; display: grid; place-content: center; justify-items: center; gap: 0.7rem; color: var(--muted); text-align: center; pointer-events: none; }
  .legend3d { position: absolute; left: 1rem; right: 1rem; bottom: calc(1rem + 56px + 0.5rem); text-align: right; color: var(--faint); font-size: 0.68rem; pointer-events: none; }
  @media (max-width: 1320px) { .legend3d { bottom: calc(4.75rem + 42px + 0.6rem); } }
  /* A phone zooms with two fingers: fit and auto-rotate stay. */
  @media (max-width: 720px) { .ctrl > button:is(:nth-child(1), :nth-child(2)), .legend3d { display: none; } }
  @media (max-width: 650px) { .gizmo { top: 8rem; } .topbar { display: flex; flex-direction: column; align-items: center; } .topbar > .ctrl-wrap { align-self: flex-start; } .pane-name { font-size: 1.15rem; } }
  /* One row on a phone, as My Space: the title on the left; fit, rotate,
     invert and the filters on the right, at the title's height. */
  @media (max-width: 720px) {
    .topbar { display: flex; flex-direction: row; align-items: center; gap: 0.5rem; }
    .head { order: 1; flex: 0 1 auto; min-width: 0; }
    .pane-name { overflow: hidden; text-overflow: ellipsis; }
    .topbar > .ctrl-wrap { order: 2; align-self: center; margin-left: auto; display: flex; align-items: center; gap: 0.5rem; }
    .tools { position: static; transform: none; }
    .ctrl { padding: 3px; }
    .ctrl button { width: 34px; height: 34px; display: grid; place-items: center; }
    .gizmo { top: calc(1rem + 42px + 0.75rem); }
  }
</style>
