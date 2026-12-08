<script lang="ts" generics="N extends GraphNode">
  import { narrow, touch } from '../lib/viewport.svelte';
  import { onMount, untrack, type Snippet } from 'svelte';
  // The Blobs view: one blob per tag, one point per bubble or thread, and only
  // the declared relations as edges. The position is fixed (`graphLayout`);
  // dragging moves the reading, it classifies nothing.
  import { fitLabels, graphLayout, readableLayout, fitCamera, zoomCamera, pinchCamera, groupFontSize, NODE_SPACING, levels, rank, type Point, type Camera, type GraphGroup, type GraphLink, type MapKind, type GraphNode, type Level } from '../lib/graph';
  import { bandName } from '../lib/bands';
  import Icon from './Icon.svelte';
  import { STATE_SPHERE, type Look, type Sphere } from '../lib/encoding';
  import { t } from '../lib/i18n';
  import FitIcon from '@lucide/svelte/icons/maximize-2';

  let { nodes, universe, groups: blobs, links, kind, resetKey, onopen, onfury, fury: showFury = true, height = 'clamp(30rem, 62dvh, 48rem)', canvas = false, title = '', empty = '', looks, ongroup, groupMeta, legend, padTop = 0, tools }: {
    nodes: N[]; universe: N[]; groups: GraphGroup[]; links: GraphLink[];
    /** beside the zoom pill, on its right (canvas only): the board's filters */
    tools?: Snippet;
    kind: MapKind; resetKey: string; onopen: (node: N) => void;
    /** the fury ring; without it, opens the node */
    onfury?: (node: N) => void;
    /** is there fury to show? Without an evaluator, no: the legend does not promise it */
    fury?: boolean;
    height?: string;
    /** Full-screen canvas: fills its container over the backdrop's grain,
     *  zoom in a pill at the top left and
     *  the title in a badge at the top centre. */
    canvas?: boolean;
    /** the badge title (only in `canvas`) */
    title?: string;
    /** what to say when there are no points: fixed at the centre, does not move with the map */
    empty?: string;
    /** size, colour and filter of each point (lib/encoding); without it, the state */
    looks?: Map<string, Look>;
    /** a click on a blob's name or its empty inside (the Dump: its theme's panel) */
    ongroup?: (id: string) => void;
    /** what a blob says under its name; without it, how many are open */
    groupMeta?: (group: { id: string; members: N[]; open: number }) => string;
    /** the legend, which places itself; without it, the board's bar */
    legend?: Snippet;
    /** room at the top taken by what floats over the canvas (a header, a
     *  toolbar), in px: framing and the zoom pill keep clear of it */
    padTop?: number;
  } = $props();
  const fury = (node: N) => (onfury ?? onopen)(node);
  // The spheres in use: by default the Buoyancy colours (Orb.svelte) per band;
  // with an encoding, those of its colour. One gradient per colour, with an
  // index as id (the keys carry free-form names).
  const lookOf = (n: N): Look => looks?.get(n.id) ?? { size: 1, sphere: STATE_SPHERE[n.life] ?? STATE_SPHERE.hot, match: true };
  const spheres = $derived.by(() => {
    const out = new Map<string, { i: number; s: Sphere }>();
    for (const s of Object.values(STATE_SPHERE)) out.set(s.key, { i: out.size, s });
    for (const l of looks?.values() ?? []) if (!out.has(l.sphere.key)) out.set(l.sphere.key, { i: out.size, s: l.sphere });
    return out;
  });
  const sphereId = (n: N) => spheres.get(lookOf(n).sphere.key)?.i ?? 0;
  const groups = $derived(blobs.map((blob) => {
    const members = nodes.filter((p) => p.group === blob.id);
    const open = members.filter((p) => p.life !== 'closed');
    const max = open.reduce((level, p) => rank[p.level] > rank[level] ? p.level : level, 'calm' as Level);
    return { ...blob, members, open: open.length, max, anchor: layout.groups.get(blob.id)! };
  }).filter((g) => g.members.length));
  let wrapper: HTMLDivElement;
  let svg: SVGSVGElement;
  let size = $state({ width: 1000, height: 550 });
  // On the canvas the title floats on top and the legend and HUD below: what
  // is framed is the free band between them, not the whole height.
  // On a phone the title and the controls are one row (or none, in the
  // Dump), and below sit only the legend and the HUD.
  const bandTop = () => (narrow.on ? (title ? 70 : 20) : size.width < 650 ? 130 : 80) + padTop;
  const bandBottom = () => (narrow.on ? 150 : size.width < 1320 ? 170 : 115);
  const band = () => Math.max(120, size.height - bandTop() - bandBottom());
  // A phone held upright lays the blobs out in portrait, so they stay big
  // enough for their names to read once fitted (a desktop keeps landscape).
  const portrait = $derived(narrow.on && canvas ? Math.max(0.55, Math.min(1.2, size.width / Math.max(240, size.height - 260))) : undefined);
  // There the names get the room they take at the zoom that shows it all
  // (lib/graph: readableLayout); the rest of the time, the plain layout.
  const layout = $derived(portrait
    ? readableLayout(universe, blobs, portrait, size.width, band())
    : graphLayout(universe, blobs, portrait));
  let camera = $state<Camera>({ x: 0, y: 0, scale: 1 });
  // On a phone, zoomed out, the names that would land on a bigger blob's
  // wait until there is room for them (lib/graph: fitLabels). Null: all.
  const named = $derived.by(() => {
    if (!narrow.on || !canvas) return null;
    const s = camera.scale, fs = groupFontSize(s);
    return fitLabels(groups.map((g) => ({
      id: g.id, x: g.anchor.x, weight: g.members.length,
      top: g.anchor.y - g.anchor.radius - 38 / s - fs, bottom: g.anchor.y - g.anchor.radius - 14 / s,
      width: Math.max(g.name.length * fs * 0.55, (22 * 12 * 0.55) / s),
    })), 10 / s);
  });
  let hover = $state('');
  const prefix = `model-graph-${Math.random().toString(36).slice(2)}`;
  let gesture: { pointer: number; id?: string; fury: boolean; x: number; y: number; origin: Point; moved: boolean } | undefined;
  let clickCandidate: { id: string; fury: boolean } | undefined;
  let groupCandidate = '';
  // The closed hand (the canvases' cursor family, app.css) only once the
  // gesture is a drag: a click to open does not make it flicker.
  let grabbing = $state(false);
  // The point with keyboard focus: its name shows even if it does not fit.
  let focused = $state('');
  // The position is the layout's: points are not dragged. Dragging moves the
  // camera, wherever the gesture starts.
  const point = (id: string) => layout.positions.get(id) ?? { x: 0, y: 0 };
  function fit() {
    const points = [...nodes.map((n) => point(n.id)), ...groups.map((g) => ({ x: g.anchor.x, y: g.anchor.y - g.anchor.radius - 45 }))];
    if (!canvas) { camera = fitCamera(points, size.width, size.height); return; }
    // On the canvas, the title floats on top and the legend and HUD below: it
    // frames in the free band between them, not the whole height.
    const top = bandTop(), bottom = bandBottom();
    let c = fitCamera(points, size.width, band());
    // On a phone the names are what overflow: frame them too. Their size on
    // screen depends on the zoom, so twice is enough to settle.
    if (narrow.on) {
      for (let i = 0; i < 2; i++) {
        const half = (name: string) => (name.length * groupFontSize(c.scale) * 0.55) / 2 + 12 / c.scale;
        const names = groups.flatMap((g) => {
          // Where the name is drawn: 38 px over the blob on screen, plus its height.
          const y = g.anchor.y - g.anchor.radius - 44 / c.scale - groupFontSize(c.scale);
          return [{ x: g.anchor.x - half(g.name), y }, { x: g.anchor.x + half(g.name), y }];
        });
        c = fitCamera([...points, ...names], size.width, band());
      }
    }
    camera = { ...c, y: c.y - (top - bottom) / 2 / c.scale };
  }
  onMount(() => {
    const observer = new ResizeObserver(([entry]) => { size = { width: entry.contentRect.width, height: entry.contentRect.height }; });
    observer.observe(wrapper);
    // Capture retargets the click to the SVG. Delegating it lets us tell it
    // from a drag and open the detail only when the gesture has ended.
    svg.addEventListener('click', click);
    return () => { observer.disconnect(); svg.removeEventListener('click', click); cancelAnimationFrame(lensFrame); lensFrame = 0; };
  });
  $effect(() => {
    void resetKey; void size;
    untrack(fit);
  });
  // On a phone, again when what is drawn takes its shape: the first nodes,
  // and the blobs and their names (the Dump's themes arrive after its notes).
  // Fitted before them, the camera framed nothing and stayed at zoom 1 over a
  // map larger than the screen. A refresh that changes neither keeps the view.
  const shape = $derived(narrow.on && nodes.length ? blobs.map((b) => `${b.id}:${b.name}`).join('|') : '');
  $effect(() => {
    if (shape) untrack(fit);
  });
  const openCount = $derived(nodes.filter((n) => n.life !== 'closed').length);
  // The lens: where the cursor passes, the map grows like the macOS dock.
  // Nearby bubbles grow progressively (more the closer they are) and spread
  // outwards with a fisheye (Sarkar–Brown): a bubble at relative distance x
  // from the cursor moves to g(x) = (k+1)·x / (k·x+1). What is close spreads a
  // lot and at the lens edge nothing moves, so there are no jumps. Their titles
  // grow with them. It is reading only: no position changes.
  const LENS_PX = 150; // lens radius on screen
  const LENS_K = 2.2; // how much it spreads what is close
  let lens = $state<Point | null>(null); // the cursor, in the world
  // A finger has no hover: every name shows, cut to the room between
  // neighbours at this zoom (11 px type, ~6 px a letter). Pinching in shows
  // more of each, and below five letters none.
  const tapRoom = $derived(Math.floor((NODE_SPACING[kind] * camera.scale * 0.95) / 6.2));
  const cut = (name: string, room: number) => (name.length <= room ? name : `${name.slice(0, Math.max(1, room - 1)).trimEnd()}…`);
  function nodeRadius() {
    return kind === 'bubbles' ? Math.max(15, 9 / camera.scale) : Math.max(7, 4.5 / camera.scale);
  }
  // Under the cursor: at least 2.2×, and whatever it takes for ~34 px of diameter.
  const peak = $derived(Math.max(2.2, 17 / (nodeRadius() * camera.scale)));
  // The lens only exists inside a blob (its circle plus a margin): on the
  // empty background nothing grows. And it grows only that blob.
  const BLOB_MARGIN_PX = 30;
  const lensBlob = $derived.by(() => {
    if (!lens) return null;
    let best: string | null = null, bestD = Infinity;
    for (const [id, g] of layout.groups) {
      const d = Math.hypot(g.x - lens.x, g.y - lens.y);
      if (d <= g.radius + BLOB_MARGIN_PX / camera.scale && d < bestD) { best = id; bestD = d; }
    }
    return best;
  });
  const fish = $derived.by(() => {
    const out = new Map<string, { x: number; y: number; s: number }>();
    if (!lens || lensBlob === null) return out;
    for (const n of nodes) {
      if (n.group !== lensBlob) continue;
      const q = layout.positions.get(n.id);
      if (!q) continue;
      const dx = (q.x - lens.x) * camera.scale, dy = (q.y - lens.y) * camera.scale;
      const d = Math.hypot(dx, dy);
      const x = d / LENS_PX;
      if (x >= 1) continue;
      const moved = d === 0 ? 0 : LENS_PX * ((LENS_K + 1) * x) / (LENS_K * x + 1) - d;
      const near = (1 - x) * (1 - x);
      out.set(n.id, {
        x: d === 0 ? 0 : (dx / d) * moved / camera.scale,
        y: d === 0 ? 0 : (dy / d) * moved / camera.scale,
        s: 1 + (peak - 1) * near,
      });
    }
    return out;
  });
  const shifted = (id: string) => {
    const p = point(id), f = fish.get(id);
    return f ? { x: p.x + f.x, y: p.y + f.y } : p;
  };
  // The cursor is read once per frame, not on every event.
  let lensFrame = 0, lensAt: { x: number; y: number } | null = null;
  function aim(event: PointerEvent) {
    lensAt = { x: event.clientX, y: event.clientY };
    if (lensFrame) return;
    lensFrame = requestAnimationFrame(() => {
      lensFrame = 0;
      if (!lensAt || gesture || !svg) return;
      const rect = svg.getBoundingClientRect();
      lens = {
        x: camera.x + (lensAt.x - rect.left - rect.width / 2) / camera.scale,
        y: camera.y + (lensAt.y - rect.top - rect.height / 2) / camera.scale,
      };
    });
  }
  function release() {
    lensAt = null;
    lens = null;
    if (!gesture) hover = '';
  }
  // The DOM order does not change with hover: reordering moved the node
  // between pointerdown and pointerup and the browser lost the click. No need
  // to raise it: the push moves the neighbours beyond the grown sphere.
  function zoom(factor: number, dx = 0, dy = 0) { camera = zoomCamera(camera, factor, dx, dy); }
  function wheel(event: WheelEvent) {
    event.preventDefault();
    const rect = svg.getBoundingClientRect();
    const delta = event.deltaY * (event.deltaMode === 1 ? 16 : event.deltaMode === 2 ? rect.height : 1);
    zoom(Math.exp(-Math.max(-200, Math.min(200, delta)) * 0.002), event.clientX - rect.left - rect.width / 2, event.clientY - rect.top - rect.height / 2);
  }
  // Hover is decided by proximity, not the exact circle: the point closest to
  // the cursor within HOVER_PX on screen, at any zoom. The one already hovered
  // keeps it up to HOLD_PX, so it does not jump between neighbours. Measured
  // against the layout, not the pushed positions: otherwise pushing the
  // neighbours aside would change who is closest.
  const HOVER_PX = 24;
  const HOLD_PX = 36;
  function nearest(event: PointerEvent | MouseEvent) {
    const rect = svg.getBoundingClientRect();
    const wx = camera.x + (event.clientX - rect.left - rect.width / 2) / camera.scale;
    const wy = camera.y + (event.clientY - rect.top - rect.height / 2) / camera.scale;
    let best = '', bestD = Infinity, current = Infinity;
    for (const n of nodes) {
      const p = layout.positions.get(n.id);
      if (!p) continue;
      const d = Math.hypot(p.x - wx, p.y - wy) * camera.scale;
      if (d < bestD) { bestD = d; best = n.id; }
      if (n.id === hover) current = d;
    }
    if (hover && current <= HOLD_PX) return hover;
    return bestD <= HOVER_PX ? best : '';
  }
  // Two fingers zoom (lib/graph: pinchCamera); one drags, as the mouse does.
  const fingers = new Map<number, Point>();
  let pinch: { camera: Camera; from: [Point, Point] } | undefined;
  function fromCentre(event: PointerEvent): Point {
    const rect = svg.getBoundingClientRect();
    return { x: event.clientX - rect.left - rect.width / 2, y: event.clientY - rect.top - rect.height / 2 };
  }
  const pair = () => [...fingers.values()].slice(0, 2) as [Point, Point];
  function down(event: PointerEvent) {
    if (event.pointerType === 'touch') {
      fingers.set(event.pointerId, fromCentre(event));
      if (fingers.size === 2) {
        // A second finger turns the drag into a pinch; nothing opens after it.
        gesture = undefined;
        grabbing = false;
        clickCandidate = undefined;
        pinch = { camera, from: pair() };
        svg.setPointerCapture(event.pointerId);
        return;
      }
    }
    if (event.button !== 0 || gesture || pinch) return;
    clickCandidate = undefined;
    const target = (event.target as Element).closest('[data-piece]');
    // The highlighted one (the closest) opens, even if a pushed neighbour ended
    // up under the cursor; pressing near a point is pressing it.
    const id = nearest(event) || target?.getAttribute('data-piece') || undefined;
    const onRing = !!(event.target as Element).closest('[data-fury]');
    gesture = { pointer: event.pointerId, id, fury: onRing, x: event.clientX, y: event.clientY, origin: { x: camera.x, y: camera.y }, moved: false };
    svg.setPointerCapture(event.pointerId);
  }
  function move(event: PointerEvent) {
    if (fingers.has(event.pointerId)) fingers.set(event.pointerId, fromCentre(event));
    if (pinch) {
      if (fingers.size >= 2) camera = pinchCamera(pinch.camera, pinch.from, pair());
      return;
    }
    if (!gesture) {
      if (event.pointerType !== 'touch') { hover = nearest(event); aim(event); }
      return;
    }
    if (gesture.pointer !== event.pointerId) return;
    const dx = event.clientX - gesture.x, dy = event.clientY - gesture.y;
    if (Math.hypot(dx, dy) > 4) { gesture.moved = true; grabbing = true; lens = null; }
    if (!gesture.moved) return;
    camera = { ...camera, x: gesture.origin.x - dx / camera.scale, y: gesture.origin.y - dy / camera.scale };
  }
  function up(event: PointerEvent) {
    fingers.delete(event.pointerId);
    if (pinch) {
      if (svg.hasPointerCapture(event.pointerId)) svg.releasePointerCapture(event.pointerId);
      if (fingers.size === 0) pinch = undefined;
      return;
    }
    if (!gesture || gesture.pointer !== event.pointerId) return;
    const current = gesture;
    gesture = undefined;
    grabbing = false;
    // During the gesture the SVG has the pointer captured and the node gets
    // `pointerleave`: if that cleared the hover, the node would change order in
    // the DOM between pointerdown and pointerup and the browser would not fire
    // the click. So hover freezes while the gesture lasts, and a drag releases it.
    if (current.moved) hover = '';
    if (svg.hasPointerCapture(event.pointerId)) svg.releasePointerCapture(event.pointerId);
    clickCandidate = event.type === 'pointerup' && !current.moved && current.id ? { id: current.id, fury: current.fury } : undefined;
    // A click on a blob, not on a point: its name or its empty inside.
    groupCandidate = '';
    if (ongroup && event.type === 'pointerup' && !current.moved && !current.id) {
      const rect = svg.getBoundingClientRect();
      const wx = camera.x + (event.clientX - rect.left - rect.width / 2) / camera.scale;
      const wy = camera.y + (event.clientY - rect.top - rect.height / 2) / camera.scale;
      for (const [id, g] of layout.groups) {
        if (Math.hypot(g.x - wx, g.y - wy) <= g.radius + BLOB_MARGIN_PX / camera.scale
          || (Math.abs(wx - g.x) < 140 / camera.scale && wy < g.y - g.radius && wy > g.y - g.radius - 60 / camera.scale)) {
          groupCandidate = id;
          break;
        }
      }
    }
  }
  function click() {
    const hit = clickCandidate;
    clickCandidate = undefined;
    if (!hit && groupCandidate) { const id = groupCandidate; groupCandidate = ''; ongroup?.(id); return; }
    const node = nodes.find((n) => n.id === hit?.id);
    if (node) (hit!.fury ? fury : onopen)(node);
  }
  function keyboard(event: KeyboardEvent, node: N) {
    if (event.key === 'Enter' || event.key === ' ') { event.preventDefault(); onopen(node); }
  }
  function path(edge: GraphLink) {
    const a = shifted(edge.source), b = shifted(edge.target);
    const distance = Math.hypot(b.x - a.x, b.y - a.y) || 1;
    const end = edge.kind === 'dependency' ? { x: b.x - (b.x - a.x) / distance * 17, y: b.y - (b.y - a.y) / distance * 17 } : b;
    const curve = edge.kind === 'related' ? 18 : -10;
    return `M ${a.x} ${a.y} Q ${(a.x + b.x) / 2 - (b.y - a.y) / distance * curve} ${(a.y + b.y) / 2 + (b.x - a.x) / distance * curve} ${end.x} ${end.y}`;
  }
</script>

<div class="graph" class:canvas bind:this={wrapper} data-map-kind={kind} style:--graph-height={height} style:--pad-top={`${padTop}px`}>
  {#if canvas}
    <!-- On top, as in the sequence: the zoom on the left edge and the title in
         the centre. -->
    <div class="topbar">
      <div class="ctrl-wrap">
        <div class="ctrl" aria-label={t('Map controls')}>
          <button aria-label={t('Zoom out map')} title={t('Zoom out')} onclick={() => zoom(1 / 1.25)}>−</button>
          <span aria-live="polite">{Math.round(camera.scale * 100)}%</span>
          <button aria-label={t('Zoom in map')} title={t('Zoom in')} onclick={() => zoom(1.25)}>+</button>
          <button aria-label={t('Fit')} title={t('Fit all')} onclick={fit}><span class="fit-g">⤢</span><FitIcon class="fit-i" aria-hidden="true" /></button>
        </div>
        <!-- To the right of the zoom, without moving the title's row. -->
        {#if tools}<div class="tools">{@render tools()}</div>{/if}
      </div>
      {#if title}
        <header class="head">
          <span class="pane-name display">{title}</span>
          <span class="count" title={kind === 'bubbles' ? t('open bubbles') : t('open threads')}>{openCount}</span>
        </header>
      {/if}
    </div>
  {:else}
    <div class="graph-tools" aria-label={t('Map controls')}>
      <button class="btn btn-sm preset-tonal-surface" aria-label={t('Zoom out map')} onclick={() => zoom(1 / 1.25)}>−</button>
      <span aria-live="polite">{Math.round(camera.scale * 100)}%</span>
      <button class="btn btn-sm preset-tonal-surface" aria-label={t('Zoom in map')} onclick={() => zoom(1.25)}>+</button>
      <button class="btn btn-sm preset-tonal-surface" onclick={fit}>{t('Fit')}</button>
    </div>
  {/if}
  <svg bind:this={svg} role="group" aria-label={t('Map by tags')} viewBox={`${camera.x - size.width / camera.scale / 2} ${camera.y - size.height / camera.scale / 2} ${size.width / camera.scale} ${size.height / camera.scale}`}
    onwheel={wheel} onpointerdown={down} onpointermove={move} onpointerleave={release} onpointerup={up} onpointercancel={up} onlostpointercapture={() => { gesture = undefined; grabbing = false; }}
    data-cursor={grabbing ? 'grabbing' : 'grab'}>
    <defs>
      <radialGradient id={`${prefix}-halo`}><stop offset="0" stop-color="var(--color-primary-500)" stop-opacity="0.055" /><stop offset="1" stop-color="var(--color-primary-500)" stop-opacity="0" /></radialGradient>
      <!-- The Buoyancy spheres (Orb.svelte), in SVG: the same 150° gradient, the
           darkening at the bottom right, the edge volume and the highlight on
           top, with each band's colours. -->
      {#each [...spheres.values()] as { i, s: sp } (sp.key)}
        <linearGradient id={`${prefix}-lin-${i}`} x1="0.25" y1="0.07" x2="0.75" y2="0.93">
          <stop offset="0.08" style={`stop-color:${sp.g1}`} /><stop offset="0.52" style={`stop-color:${sp.g2}`} /><stop offset="0.96" style={`stop-color:${sp.g3}`} />
        </linearGradient>
        <radialGradient id={`${prefix}-low-${i}`} cx="0.7" cy="0.78" r="0.6">
          <stop offset="0" style={`stop-color:${sp.g3}`} /><stop offset="1" style={`stop-color:${sp.g3};stop-opacity:0`} />
        </radialGradient>
      {/each}
      <radialGradient id={`${prefix}-shade`} cx="0.4" cy="0.36" r="0.68">
        <stop offset="0.6" stop-color="black" stop-opacity="0" /><stop offset="1" stop-color="black" stop-opacity="0.32" />
      </radialGradient>
      <radialGradient id={`${prefix}-sheen`} cx="0.4" cy="0.36" r="0.6">
        <stop offset="0" stop-color="white" stop-opacity="0.95" /><stop offset="1" stop-color="white" stop-opacity="0" />
      </radialGradient>
      <marker id={`${prefix}-arrow`} viewBox="0 0 10 10" refX="8" refY="5" markerWidth="7" markerHeight="7" orient="auto-start-reverse"><path d="M 1 1 L 9 5 L 1 9" fill="none" stroke="var(--faint)" /></marker>
    </defs>
    <g class="edges" aria-hidden="true">
      {#each links as edge (`${edge.source}/${edge.target}/${edge.kind}`)}
        <path class:related={edge.kind === 'related'} class:faded={!!looks && !(looks.get(edge.source)?.match && looks.get(edge.target)?.match)} d={path(edge)} marker-end={edge.kind === 'dependency' ? `url(#${prefix}-arrow)` : undefined} data-link={`${edge.source}/${edge.target}`}><title>{edge.kind === 'dependency' ? t('Dependency') : t('Relation')} · {edge.count === 1 ? t('1 link between them') : t('{n} links between them', { n: edge.count })}</title></path>
      {/each}
    </g>
    {#each groups as group (group.id)}
      <g data-group={group.id || 'none'} role="group" aria-label={group.name}>
        <circle cx={group.anchor.x} cy={group.anchor.y} r={group.anchor.radius + 80} fill={`url(#${prefix}-halo)`} pointer-events="none" />
        {#each group.members as node (node.id)}
          {@const p = point(node.id)}
          {@const look = lookOf(node)}
          {@const radius = nodeRadius() * look.size}
          {@const f = fish.get(node.id)}
          {@const k = f?.s ?? 1}
          {@const isHover = hover === node.id}
          <g role="group" aria-label={node.name} class="node band-{node.life}" class:emphasized={hover === node.id} class:faded={!look.match} data-piece={node.id} transform={`translate(${p.x} ${p.y})`}
            style:opacity={look.match && look.fade !== undefined && look.fade < 1 && hover !== node.id ? look.fade : undefined}>
            <g class="shift" style:transform={f ? `translate(${f.x}px, ${f.y}px)` : undefined}>
            <circle class="hit" r={radius + 8} role="button" tabindex="0" aria-label={t('Open {name}', { name: node.name })} onfocus={() => focused = node.id} onblur={() => { if (focused === node.id) focused = ''; }} onkeydown={(e) => keyboard(e, node)} onclick={(e) => { if (!e.detail) onopen(node); }}>
              <title>{node.name} · {node.bubbleName ? `${node.bubbleName} · ` : ''}{node.project} · {bandName(node.life)}{showFury ? ` · ${levels[node.level]}` : ''}</title>
            </circle>
            <!-- The lens enlarges it; its place in the layout does not change. -->
            <g class="ball" pointer-events="none" style:transform={k > 1.001 ? `scale(${k})` : undefined}>
              <circle class="base" r={radius} fill={`url(#${prefix}-lin-${sphereId(node)})`} />
              <circle r={radius} fill={`url(#${prefix}-low-${sphereId(node)})`} />
              <circle r={radius} fill={`url(#${prefix}-shade)`} />
              <ellipse cx={-radius * 0.26} cy={-radius * 0.34} rx={radius * 0.44} ry={radius * 0.32} fill={`url(#${prefix}-sheen)`} />
            </g>
            {#if showFury && node.level !== 'calm'}
              <g data-fury role="button" tabindex="0" aria-label={t('Fury of {name}: {level}', { name: node.name, level: levels[node.level] })} onkeydown={(e) => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); fury(node); } }} onclick={(e) => { if (!e.detail) fury(node); }}>
                <title>{t('{level}: see commitment and stagnation', { level: levels[node.level] })}</title>
                <circle class="fury {node.level}" r={radius + 5} />
              </g>
            {/if}
            </g>
          </g>
        {/each}
      </g>
    {/each}
    <!-- The names, in their own layer, above all the spheres: only that of the
         bubble under the cursor (16 px, fixed) or with keyboard focus. -->
    <g class="labels" aria-hidden="true">
      <!-- Blob titles go on top too: a blob that swells with the lens does not
           cover its own name. -->
      {#each groups.filter((g) => !named || named.has(g.id)) as group (group.id)}
        <text class="group-name" style={`font-size:${groupFontSize(camera.scale)}px`} x={group.anchor.x} y={group.anchor.y - group.anchor.radius - 38 / camera.scale} text-anchor="middle">{group.name}</text>
        <text class="group-meta" style={`font-size:${12 / camera.scale}px`} x={group.anchor.x} y={group.anchor.y - group.anchor.radius - 18 / camera.scale} text-anchor="middle">{groupMeta ? groupMeta(group) : kind === 'bubbles' ? (group.open === 1 ? t('1 bubble open') : t('{n} bubbles open', { n: group.open })) : (group.open === 1 ? t('1 thread open') : t('{n} threads open', { n: group.open }))}{showFury ? t(' · max. {level}', { level: levels[group.max] }) : ''}</text>
      {/each}
      {#each groups as group (group.id)}
        {#each group.members as node (node.id)}
          {@const p = point(node.id)}
          {@const f = fish.get(node.id)}
          {@const k = f?.s ?? 1}
          {@const isHover = hover === node.id}
          <!-- Only the name of the bubble under the cursor (or focused): the
               others are not drawn. -->
          {#if focused === node.id || isHover || (touch.on && tapRoom >= 5)}
          <g class="label-slot" transform={`translate(${p.x} ${p.y})`}>
            <text class="node-label shown" class:hovered={isHover}
              style:transform={f ? `translate(${f.x}px, ${f.y}px)` : undefined}
              style={`font-size:${(isHover ? 16 : 11) / camera.scale}px`}
              y={nodeRadius() * lookOf(node).size * k + (isHover ? 22 : 17) / camera.scale} text-anchor="middle">{focused === node.id || isHover ? node.name : cut(node.name, tapRoom)}</text>
          </g>
          {/if}
        {/each}
      {/each}
    </g>
  </svg>
  {#if empty && !nodes.length}
    <!-- At the map's origin, not stuck to the screen: it moves and scales with
         it, as in My space and in the sequence. -->
    <div class="empty" style:transform={`translate(${size.width / 2 - camera.x * camera.scale}px, ${size.height / 2 - camera.y * camera.scale}px) translate(-50%, -50%) scale(${camera.scale})`}>
      <Icon of="bubble" size="3.5rem" tint />
      <p>{empty}</p>
    </div>
  {/if}
  {#if legend}{@render legend()}
  {:else}<div class="graph-legend"><span>● {t('Colour: heat')}{showFury ? t(' · ring: fury') : ''}</span><span>→ {t('Dependency')} <i aria-hidden="true">┄</i> {t('Relation')}</span><span>{t('Drag to move · wheel to zoom')}</span></div>{/if}
</div>

<style>
  .graph { position: relative; width: 100%; height: var(--graph-height); overflow: hidden; isolation: isolate; overscroll-behavior: contain; }
  /* The cursor is set by `data-cursor` with the app.css family, as in the sequence. */
  svg { width: 100%; height: 100%; display: block; touch-action: none; }
  .graph-tools { position: absolute; top: 0.5rem; right: 0; display: flex; align-items: center; gap: 0.45rem; z-index: 2; }
  .graph-tools span { color: var(--faint); font-size: 0.7rem; min-width: 2.4rem; text-align: center; }
  .edges path { stroke: var(--faint); stroke-width: 1; opacity: 0.3; fill: none; vector-effect: non-scaling-stroke; }
  .edges path.faded, .edges path.related.faded { opacity: 0.06; }
  .node.faded { opacity: 0.16; }
  .edges path.related { stroke-dasharray: 3 5; opacity: 0.22; }
  .group-name { fill: var(--text); font-family: var(--font-display); font-size: 21px; pointer-events: none; paint-order: stroke; stroke: var(--bg); stroke-width: 5px; stroke-linejoin: round; }
  .group-meta { fill: var(--faint); font-size: 9px; pointer-events: none; paint-order: stroke; stroke: var(--bg); stroke-width: 4px; stroke-linejoin: round; }
  .hit { fill: transparent; }
  .fury { fill: none; stroke-width: 1.8; stroke: var(--color-warning-500); }
  .fury.angry { stroke: light-dark(#c35c28, #fca073); }
  .fury.furious { stroke: light-dark(#bf3556, #fc849f); stroke-width: 2.4; }
  .node-label { fill: var(--text); font-size: 10px; opacity: 0; pointer-events: none; paint-order: stroke; stroke: var(--bg); stroke-width: 4px; stroke-linejoin: round; }
  .node-label.shown { opacity: 1; }
  .labels { pointer-events: none; }
  .ball {
    transform-box: fill-box; transform-origin: center;
    transition: transform 0.32s cubic-bezier(0.34, 1.56, 0.4, 1), filter 0.32s ease;
  }
  /* The lens follows the cursor: a short transition smooths it without dragging it. */
  .shift, .ball { transition: transform 0.16s ease-out; }
  .node-label { transition: transform 0.16s ease-out; }
  .node.emphasized .ball { filter: brightness(1.1) saturate(1.06); }
  /* With the keyboard there is no cursor: focus enlarges its own. */
  .node:has(.hit:focus-visible) .ball { transform: scale(2); }
  .node-label.hovered { font-weight: 700; }
  @media (prefers-reduced-motion: reduce) { .ball, .shift, .node-label { transition: none; } }
  .node [role='button']:focus-visible { outline: none; }
  .node .hit:focus-visible ~ .ball .base { stroke: var(--text); stroke-width: 2; }
  .node [role='button']:focus-visible .fury { stroke: var(--text); stroke-width: 3; }
  .graph-legend { position: absolute; bottom: 0.3rem; left: 0; right: 0; display: flex; justify-content: space-between; flex-wrap: wrap; gap: 0.3rem 1rem; color: var(--faint); font-size: 0.68rem; pointer-events: none; }
  .graph-legend i { margin: 0 0.4rem; font-style: normal; }

  /* The canvas: fills its container. No grid of its own: the bubbles lie on
     the backdrop's grain, under a soft light, like the 3D and Buoyancy views. */
  .graph.canvas {
    height: 100%;
    background: radial-gradient(ellipse at 50% 45%, color-mix(in oklab, var(--surface-solid) 70%, transparent), transparent 75%);
  }
  .topbar {
    position: absolute; z-index: 2; top: var(--controls-top, calc(1rem + var(--pad-top, 0px))); left: 1rem; right: 1rem;
    display: grid; grid-template-columns: minmax(0, 1fr) auto minmax(0, 1fr); align-items: center; gap: 0.6rem;
    pointer-events: none;
  }
  .topbar > * { pointer-events: auto; }
  .ctrl-wrap { grid-column: 1; justify-self: start; position: relative; }
  .tools { position: absolute; top: 50%; left: calc(100% + 0.5rem); transform: translateY(-50%); }
  .ctrl {
    display: flex; align-items: center; gap: 0.2rem; padding: 0.25rem;
    border: 1px solid var(--line); border-radius: 999px; background: var(--surface-solid);
    box-shadow: 0 4px 16px rgb(0 0 0 / 0.16); font-size: 0.8rem;
  }
  .ctrl button { width: 26px; height: 26px; border: 0; border-radius: 999px; background: none; color: var(--text); cursor: pointer; }
  .ctrl button:hover { background: var(--hover); }
  .ctrl button:focus-visible { outline: 2px solid var(--accent); outline-offset: 1px; }
  .ctrl span { min-width: 2.8rem; text-align: center; color: var(--muted); }
  .head {
    grid-column: 2; display: flex; align-items: center; gap: 0.5rem; min-height: 42px; max-width: 100%;
    padding: 0.5rem 0.9rem; border: 1px solid var(--line); border-radius: 26px;
    background: var(--surface-solid); box-shadow: 0 4px 16px rgb(0 0 0 / 0.16);
  }
  .pane-name { font-size: 1.5rem; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .count { padding: 0 0.45rem; border-radius: 999px; background: var(--hover); font-size: 0.75rem; }
  /* The empty state, as in the sequence: fixed at the canvas centre, not in the way of dragging. */
  .empty { position: absolute; left: 0; top: 0; z-index: 1; width: 22rem; transform-origin: 50% 50%; display: grid; justify-items: center; gap: 0.7rem; color: var(--muted); text-align: center; pointer-events: none; }
  .empty p { max-width: 22rem; }
  /* The legend, just above the HUD band (brain, controls, magnifier). */
  /* Above the brain, which with its badge is the tallest thing in the band. */
  .graph.canvas .graph-legend { left: 1rem; right: 1rem; bottom: calc(1rem + 56px + 0.5rem); }
  @media (max-width: 1320px) { .graph.canvas .graph-legend { bottom: calc(4.75rem + 42px + 0.6rem); } }
  @media (max-width: 650px) {
    .graph:not(.canvas) { height: 34rem; }
    .pane-name { font-size: 1.15rem; }
    /* No width for three columns: the zoom on its row and the title below. */

    .topbar { display: flex; flex-direction: column; align-items: center; }
    .topbar > .ctrl-wrap { align-self: flex-start; }
    .head { max-width: 100%; min-width: 0; }
    .graph-tools { gap: 0.3rem; }
    .graph-legend { font-size: 0.61rem; }
    .graph-legend span:last-child { display: none; }
  }
  /* A phone zooms with two fingers: of the controls, only fit stays. One
     row, as My Space: the title on the left, fit and the filters on the
     right, all at the title's height. */
  @media (max-width: 720px) {
    .topbar { display: flex; flex-direction: row; align-items: center; gap: 0.5rem; }
    .head { order: 1; flex: 0 1 auto; min-width: 0; }
    .topbar > .ctrl-wrap { order: 2; align-self: center; margin-left: auto; display: flex; align-items: center; gap: 0.5rem; }
    .tools { position: static; transform: none; }
    .ctrl > :not(:last-child) { display: none; }
    .ctrl { padding: 0; }
    .ctrl button { width: 40px; height: 40px; display: grid; place-items: center; }
  }
</style>
