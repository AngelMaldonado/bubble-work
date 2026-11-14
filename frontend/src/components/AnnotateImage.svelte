<script lang="ts">
  import Icon from './Icon.svelte';
  import { t } from '../lib/i18n';
  // Annotate an image before pasting it: freehand strokes and text, in the
  // chosen colour.
  //
  // What is annotated is FLATTENED into the uploaded image. Keeping the
  // annotations apart (layers, a format of our own) would make the image say
  // one thing in the app and another in a clone of the repository, which is
  // also where it is read. A PNG with the arrows inside says the same everywhere.
  //
  // With no annotations the ORIGINAL file is uploaded, without going through the
  // canvas: same bytes, same format, and pasting the same screenshot twice keeps
  // reusing the same path in `assets/`.
  import { Dialog, Portal } from '@skeletonlabs/skeleton-svelte';
  import { onMount, tick } from 'svelte';
  import LineSquiggleIcon from '@lucide/svelte/icons/line-squiggle';

  let { file, ondone }: { file: File; ondone: (out: File | null) => void } = $props();

  type Point = { x: number; y: number };
  type Op =
    | { kind: 'stroke'; color: string; width: number; points: Point[] }
    | { kind: 'text'; color: string; size: number; at: Point; text: string };

  const colors = ['#ef4444', '#f97316', '#eab308', '#22c55e', '#3b82f6', '#a855f7', '#111827', '#ffffff'];
  const weights = [
    { id: 0, label: 'Thin', stroke: 1.5 },
    { id: 1, label: 'Medium', stroke: 2.5 },
    { id: 2, label: 'Thick', stroke: 4 },
  ];

  let open = $state(true);
  let tool = $state<'pen' | 'text' | 'crop'>('pen');
  let color = $state(colors[0]);
  let weight = $state(1);
  let ops = $state<Op[]>([]);

  let canvas = $state<HTMLCanvasElement | null>(null);
  let stage = $state<HTMLDivElement | null>(null);
  let image: ImageBitmap | null = null;
  // A screenshot of a large screen goes past 5000 px; more than this does not
  // look better in a document and does weigh more in the repository.
  const MAX_SIDE = 4096;

  // Stroke width and font size relative to the image: the same "medium" has to
  // read the same on a screenshot of a button as on one of the whole screen.
  const side = () => Math.max(canvas?.width ?? 0, canvas?.height ?? 0);
  const penWidth = (w: number) => Math.max(2, side() * [0.0025, 0.005, 0.01][w]);
  const fontSize = (w: number) => Math.max(14, side() * [0.025, 0.04, 0.06][w]);

  // ---- crop -------------------------------------------------------------------
  //
  // BEFORE uploading, like the strokes, and for the same reason: the uploader
  // deduplicates by bytes and reuses the path, so cropping an already uploaded
  // asset would force a choice between overwriting the file (and changing the
  // image of another document that cites it) or leaving a `name-2.png` nobody
  // deletes. Cropping here, the extra pixels never reach the repository.
  //
  // The frame is drawn in the DOM and not on the canvas: what is painted on the
  // canvas is what `toBlob` uploads, and a selection rectangle inside the
  // uploaded image would be exactly the mistake this avoids.
  type Box = { x1: number; y1: number; x2: number; y2: number };
  let box = $state<Box | null>(null);
  let boxing = false;
  /** whether a crop was already applied: then the canvas must be exported even
   *  without a single stroke, because the original file is no longer what shows */
  let cropped = $state(false);

  const rect = $derived(
    box && {
      left: Math.min(box.x1, box.x2),
      top: Math.min(box.y1, box.y2),
      width: Math.abs(box.x2 - box.x1),
      height: Math.abs(box.y2 - box.y1),
    },
  );
  /** A frame under a few pixels is a click, not a selection. */
  const boxUsable = $derived(!!rect && rect.width > 8 && rect.height > 8);

  /** From the screen to the canvas, for the frame: the canvas is drawn shrunk. */
  function toCanvas(px: number, py: number): Point {
    const r = canvas!.getBoundingClientRect();
    const s = stage!.getBoundingClientRect();
    return {
      x: ((px + s.left - r.left) * canvas!.width) / r.width,
      y: ((py + s.top - r.top) * canvas!.height) / r.height,
    };
  }

  async function applyCrop() {
    if (!canvas || !rect || !boxUsable) return;
    const a = toCanvas(rect.left, rect.top);
    const b = toCanvas(rect.left + rect.width, rect.top + rect.height);
    const sx = Math.max(0, Math.round(Math.min(a.x, b.x)));
    const sy = Math.max(0, Math.round(Math.min(a.y, b.y)));
    const sw = Math.min(canvas.width - sx, Math.round(Math.abs(b.x - a.x)));
    const sh = Math.min(canvas.height - sy, Math.round(Math.abs(b.y - a.y)));
    if (sw < 1 || sh < 1) return;

    // What is ALREADY painted is cropped (image and annotations), so the
    // annotations stay inside the crop and the list empties: replaying them on
    // the new image would paint them twice and in the wrong place.
    const cut = document.createElement('canvas');
    cut.width = sw;
    cut.height = sh;
    cut.getContext('2d')?.drawImage(canvas, sx, sy, sw, sh, 0, 0, sw, sh);

    image = await createImageBitmap(cut);
    ops = [];
    canvas.width = sw;
    canvas.height = sh;
    box = null;
    cropped = true;
    tool = 'pen';
    redraw();
  }

  let done = false;
  function finish(out: File | null) {
    if (done) return;
    done = true;
    open = false;
    ondone(out);
  }

  onMount(async () => {
    try {
      image = await createImageBitmap(file);
    } catch {
      // A format the browser cannot draw (an SVG, in some) cannot be annotated,
      // but it can be pasted: it is uploaded as is.
      finish(file);
      return;
    }
    const scale = Math.min(1, MAX_SIDE / Math.max(image.width, image.height));
    await tick();
    if (!canvas) return;
    canvas.width = Math.round(image.width * scale);
    canvas.height = Math.round(image.height * scale);
    redraw();
  });

  function ctx() {
    return canvas?.getContext('2d') ?? null;
  }

  function draw(c: CanvasRenderingContext2D, op: Op) {
    if (op.kind === 'stroke') {
      c.strokeStyle = op.color;
      c.lineWidth = op.width;
      c.lineCap = 'round';
      c.lineJoin = 'round';
      c.beginPath();
      const [first, ...rest] = op.points;
      c.moveTo(first.x, first.y);
      // A click without dragging is a dot, and a one-point path draws nothing.
      if (!rest.length) c.lineTo(first.x + 0.01, first.y);
      for (const p of rest) c.lineTo(p.x, p.y);
      c.stroke();
      return;
    }
    c.font = `700 ${op.size}px system-ui, sans-serif`;
    c.textBaseline = 'top';
    // An outline in the opposite colour: red text on a red screenshot has to
    // read too.
    c.lineWidth = Math.max(2, op.size / 7);
    c.lineJoin = 'round';
    c.strokeStyle = isLight(op.color) ? 'rgba(0,0,0,0.55)' : 'rgba(255,255,255,0.8)';
    c.strokeText(op.text, op.at.x, op.at.y);
    c.fillStyle = op.color;
    c.fillText(op.text, op.at.x, op.at.y);
  }

  function isLight(hex: string) {
    const n = parseInt(hex.slice(1), 16);
    const [r, g, b] = [(n >> 16) & 255, (n >> 8) & 255, n & 255];
    return 0.299 * r + 0.587 * g + 0.114 * b > 160;
  }

  function redraw() {
    const c = ctx();
    if (!c || !canvas || !image) return;
    c.clearRect(0, 0, canvas.width, canvas.height);
    c.drawImage(image, 0, 0, canvas.width, canvas.height);
    for (const op of ops) draw(c, op);
  }

  /** From the screen to the canvas: the canvas is at the image's resolution and
   *  is drawn shrunk to fit the modal. */
  function at(e: { clientX: number; clientY: number }): Point {
    const r = canvas!.getBoundingClientRect();
    return {
      x: ((e.clientX - r.left) * canvas!.width) / r.width,
      y: ((e.clientY - r.top) * canvas!.height) / r.height,
    };
  }

  // ---- freehand ---------------------------------------------------------------

  let stroke: Extract<Op, { kind: 'stroke' }> | null = null;

  function down(e: PointerEvent) {
    if (!canvas || e.button !== 0) return;
    if (tool === 'text') {
      place(e);
      return;
    }
    if (tool === 'crop') {
      e.preventDefault();
      canvas.setPointerCapture(e.pointerId);
      const s = stage!.getBoundingClientRect();
      boxing = true;
      box = { x1: e.clientX - s.left, y1: e.clientY - s.top, x2: e.clientX - s.left, y2: e.clientY - s.top };
      return;
    }
    canvas.setPointerCapture(e.pointerId);
    stroke = { kind: 'stroke', color, width: penWidth(weight), points: [at(e)] };
    const c = ctx();
    if (c) draw(c, stroke);
  }

  function move(e: PointerEvent) {
    if (boxing && box) {
      const s = stage!.getBoundingClientRect();
      box = { ...box, x2: e.clientX - s.left, y2: e.clientY - s.top };
      return;
    }
    if (!stroke) return;
    const prev = stroke.points[stroke.points.length - 1];
    const p = at(e);
    stroke.points.push(p);
    // Only the new segment: redrawing the whole image on every mouse move is
    // redrawing a 4K screenshot sixty times a second.
    const c = ctx();
    if (!c) return;
    draw(c, { ...stroke, points: [prev, p] });
  }

  function up() {
    if (boxing) {
      boxing = false;
      // A lone click without dragging removes the frame instead of leaving a
      // one-pixel one waiting for somebody to press "Crop".
      if (!boxUsable) box = null;
      return;
    }
    if (!stroke) return;
    ops.push(stroke);
    stroke = null;
  }

  // ---- text -------------------------------------------------------------------

  let typing = $state<{ at: Point; left: number; top: number; px: number } | null>(null);
  let typed = $state('');
  let field = $state<HTMLInputElement | null>(null);

  async function place(e: PointerEvent) {
    e.preventDefault();
    commitText();
    const r = canvas!.getBoundingClientRect();
    // Measured from the `stage`, which is where the field lives: the canvas is
    // centred inside it and does not start at its edge.
    const s = stage!.getBoundingClientRect();
    typing = {
      at: at(e),
      left: e.clientX - s.left,
      top: e.clientY - s.top,
      px: (fontSize(weight) * r.width) / canvas!.width,
    };
    typed = '';
    await tick();
    field?.focus();
  }

  function commitText() {
    if (typing && typed.trim()) {
      ops.push({ kind: 'text', color, size: fontSize(weight), at: typing.at, text: typed.trim() });
      redraw();
    }
    typing = null;
    typed = '';
  }

  // ---- the rest ---------------------------------------------------------------

  function undo() {
    if (typing) {
      typing = null;
      return;
    }
    if (box) {
      // Undoing a frame not yet applied removes it. An ALREADY applied crop is
      // not undone: the starting image was replaced.
      box = null;
      return;
    }
    ops.pop();
    redraw();
  }

  function clear() {
    typing = null;
    ops = [];
    redraw();
  }

  async function insert() {
    commitText();
    if ((!ops.length && !cropped) || !canvas) {
      finish(file);
      return;
    }
    const blob = await new Promise<Blob | null>((r) => canvas!.toBlob(r, 'image/png'));
    if (!blob) {
      finish(file);
      return;
    }
    const stem = file.name.replace(/\.[^.]+$/, '') || 'imagen';
    finish(new File([blob], `${stem}.png`, { type: 'image/png' }));
  }

  function keys(e: KeyboardEvent) {
    if (e.target === field) return;
    const mod = e.metaKey || e.ctrlKey;
    if (mod && e.key?.toLowerCase() === 'z') {
      e.preventDefault();
      undo();
    } else if (mod && e.key === 'Enter') {
      e.preventDefault();
      insert();
    }
  }
</script>

<Dialog
  {open}
  closeOnInteractOutside={false}
  onOpenChange={(e: { open: boolean }) => {
    if (!e.open) finish(null);
  }}>
  <Portal>
    <Dialog.Backdrop class="scrim" style="z-index: 55" />
    <Dialog.Positioner class="fixed inset-0 flex items-center justify-center p-4" style="z-index: 56">
      <Dialog.Content class="card bg-surface-100-900 annotate shadow-xl" onkeydown={keys}>
        <header class="bar">
          <Dialog.Title class="text-base font-bold">{t('Annotate the image')}</Dialog.Title>

          <div class="tools">
            <div class="group" role="radiogroup" aria-label={t('Tool')}>
              <button class="chip" class:on={tool === 'pen'} onclick={() => ((tool = 'pen'), commitText())}
                title={t('Freehand')}><Icon of="pencil" /> {t('Stroke')}</button>
              <button class="chip" class:on={tool === 'text'} onclick={() => (tool = 'text')}
                title={t('Click on the image to write')}>🔤 {t('Text')}</button>
              <button class="chip" class:on={tool === 'crop'} onclick={() => ((tool = 'crop'), commitText())}
                title={t('Drag a frame and apply it')}>⛶ {t('Crop')}</button>
            </div>

            <div class="group" role="radiogroup" aria-label={t('Colour')}>
              {#each colors as c (c)}
                <button
                  class="swatch"
                  class:on={color === c}
                  style="--c: {c}"
                  aria-label={c}
                  onclick={() => (color = c)}></button>
              {/each}
              <label class="swatch custom" class:on={!colors.includes(color)} title={t('Other colour')}>
                <input type="color" bind:value={color} aria-label={t('Other colour')} />
              </label>
            </div>

            <div class="group" role="radiogroup" aria-label={t('Thickness')}>
              {#each weights as w (w.id)}
                <!-- A sample of the stroke, not a "thickness" icon: the same
                     squiggle drawn thicker each time, as in Excalidraw. It reads
                     without words because it is what will be painted. -->
                <button
                  class="chip stroke"
                  class:on={weight === w.id}
                  onclick={() => (weight = w.id)}
                  title={t(w.label)}
                  aria-label={t(w.label)}>
                  <LineSquiggleIcon size={18} strokeWidth={w.stroke} aria-hidden="true" />
                </button>
              {/each}
            </div>

            {#if tool === 'crop'}
              <div class="group">
                <button class="chip go" onclick={applyCrop} disabled={!boxUsable}>{t('Apply crop')}</button>
                <button class="chip" onclick={() => (box = null)} disabled={!box}>{t('Remove frame')}</button>
              </div>
            {/if}

            <div class="group">
              <button class="chip" onclick={undo} disabled={!ops.length && !typing && !box} title="⌘Z">↶ {t('Undo')}</button>
              <button class="chip" onclick={clear} disabled={!ops.length}>{t('Clear all')}</button>
            </div>
          </div>
        </header>

        <div class="stage" bind:this={stage}>
          <canvas
            bind:this={canvas}
            class:text={tool === 'text'}
            class:cropping={tool === 'crop'}
            onpointerdown={down}
            onpointermove={move}
            onpointerup={up}
            onpointercancel={up}></canvas>
          {#if rect}
            <!-- Over the canvas, never inside: what is painted on the canvas is
                 what is uploaded. -->
            <div
              class="marco"
              class:ready={boxUsable}
              aria-hidden="true"
              style="left: {rect.left}px; top: {rect.top}px; width: {rect.width}px; height: {rect.height}px">
            </div>
          {/if}
          {#if typing}
            <input
              bind:this={field}
              bind:value={typed}
              class="typing"
              style="left: {typing.left}px; top: {typing.top}px; font-size: {typing.px}px; color: {color}"
              placeholder={t('Type…')}
              onkeydown={(e) => {
                if (e.key === 'Enter') {
                  e.preventDefault();
                  commitText();
                } else if (e.key === 'Escape') {
                  // Drops the text, not the modal.
                  e.preventDefault();
                  e.stopPropagation();
                  typing = null;
                  typed = '';
                }
              }}
              onblur={commitText} />
          {/if}
        </div>

        <footer class="bar end">
          <span class="faint text-xs">
            {ops.length ? t('It is pasted with the annotations.') : t('Without annotations the original image is pasted.')}
          </span>
          <button class="btn btn-sm preset-tonal-surface" onclick={() => finish(null)}>{t('Cancel')}</button>
          <button class="btn btn-sm preset-filled-primary-500" onclick={insert} title="⌘↵">{t('Paste')}</button>
        </footer>
      </Dialog.Content>
    </Dialog.Positioner>
  </Portal>
</Dialog>

<style>
  :global(.annotate) {
    display: flex;
    flex-direction: column;
    gap: 0.75rem;
    width: min(96vw, 1100px);
    padding: 1rem;
  }
  .bar { display: flex; flex-wrap: wrap; align-items: center; gap: 0.5rem 1rem; }
  .bar.end { justify-content: flex-end; gap: 0.5rem; }
  .bar.end span { margin-right: auto; }
  .group { display: flex; align-items: center; gap: 0.3rem; }
  /* The tools, to the right of the title. */
  .tools {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: flex-end;
    gap: 0.5rem 1rem;
    margin-left: auto;
  }

  .chip {
    padding: 0.2rem 0.55rem;
    border: 1px solid var(--line);
    border-radius: 8px;
    background: transparent;
    color: var(--text);
    font-size: 0.78rem;
  }
  .chip.on { background: var(--hover); border-color: currentColor; font-weight: 600; }
  .chip:disabled { opacity: 0.4; }
  .chip.stroke { display: grid; place-content: center; padding: 0.15rem 0.4rem; }

  .swatch {
    position: relative;
    width: 20px;
    height: 20px;
    border: 1px solid var(--line);
    border-radius: 999px;
    background: var(--c);
  }
  .swatch.on { outline: 2px solid var(--text); outline-offset: 2px; }
  .swatch.custom {
    overflow: hidden;
    background: conic-gradient(red, yellow, lime, aqua, blue, magenta, red);
    cursor: pointer;
  }
  .swatch.custom input { position: absolute; inset: 0; opacity: 0; cursor: pointer; }

  /* Fixed height and not "whatever is left": in a flexible column the stage
     shrank to fit, and with `overflow: hidden` the image came out cropped
     instead of scaled. With a defined height, the canvas fits whole inside. */
  .stage {
    position: relative;
    display: flex;
    align-items: center;
    justify-content: center;
    height: 80vh;
    overflow: hidden;
  }
  canvas {
    max-width: 100%;
    max-height: 100%;
    border-radius: 8px;
    background: repeating-conic-gradient(var(--hover) 0 25%, transparent 0 50%) 0 0 / 16px 16px;
    cursor: crosshair;
    touch-action: none;
  }
  canvas.text { cursor: text; }
  canvas.cropping { cursor: crosshair; }

  /* The crop frame: what is outside dims, so what shows inside is exactly what
     will remain. */
  .marco {
    position: absolute;
    border: 1px solid #fff;
    outline: 1px dashed rgba(0, 0, 0, 0.7);
    box-shadow: 0 0 0 9999px rgba(0, 0, 0, 0.45);
    pointer-events: none;
  }
  .marco.ready { border-color: var(--accent); }

  /* Over the canvas, where the click was, with the text at the size it will be
     drawn at. */

  .typing {
    position: absolute;
    min-width: 6rem;
    padding: 0;
    border: none;
    outline: 1px dashed currentColor;
    background: transparent;
    font-weight: 700;
    font-family: system-ui, sans-serif;
    line-height: 1;
  }
</style>
