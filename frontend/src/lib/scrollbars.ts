// Our own scrollbar thumbs, everywhere.
//
// The browser draws native scrollbars itself and ignores CSS cursors over them,
// so hovering a thumb dropped the app's cursor for the system arrow. Native
// scrollbars are hidden (app.css) and this draws ONE pair of thumbs —vertical
// and horizontal— over whichever box is being scrolled or is under the
// pointer. They are plain elements, so they carry the app's cursors: the hand
// to grab, the closed hand while dragging.
//
// One overlay for the whole app rather than one per box: nothing has to opt
// in, a box created later is covered the moment it scrolls, and there is no
// per-box state to leak.

const MIN = 28; // px: a thumb shorter than this is hard to hit
const EDGE = 2; // px between the thumb and the box's edge
const IDLE = 1200; // ms before an untouched thumb fades
// The thumb's thickness, as app.css draws it. A constant, not `offsetWidth`:
// a hidden thumb measures 0, which placed it half over the box's border on
// the first hover.
const THICK = 6;

type Axis = 'y' | 'x';

function scrolls(el: Element, axis: Axis): boolean {
  // No thumb inside a collapsed rail (a second line next to its border would be
  // noise), nor where a box asks for none. Both still scroll.
  if (el.hasAttribute('data-no-thumb') || el.closest("[data-layout='rail']")) return false;
  const s = getComputedStyle(el);
  const o = axis === 'y' ? s.overflowY : s.overflowX;
  const can = o === 'auto' || o === 'scroll' || (el === document.scrollingElement && o !== 'hidden');
  if (!can) return false;
  return axis === 'y' ? el.scrollHeight > el.clientHeight + 1 : el.scrollWidth > el.clientWidth + 1;
}

/** The nearest box at or above `el` that scrolls on that axis. */
function scroller(el: Element | null, axis: Axis): Element | null {
  for (let n = el; n && n !== document.documentElement; n = n.parentElement) {
    if (scrolls(n, axis)) return n;
  }
  const root = document.scrollingElement;
  return root && scrolls(root, axis) ? root : null;
}

/** The box's visible rectangle, in the viewport. The page's own scroller is
 *  the viewport itself. */
function frame(el: Element): DOMRect {
  if (el === document.scrollingElement) return new DOMRect(0, 0, window.innerWidth, window.innerHeight);
  const r = el.getBoundingClientRect();
  const h = el as HTMLElement;
  return new DOMRect(r.left + h.clientLeft, r.top + h.clientTop, h.clientWidth, h.clientHeight);
}

export function installScrollbars() {
  if (typeof document === 'undefined' || document.getElementById('bw-thumbs')) return;
  const host = document.createElement('div');
  host.id = 'bw-thumbs';
  host.setAttribute('aria-hidden', 'true');
  const thumbs: Record<Axis, HTMLDivElement> = { y: document.createElement('div'), x: document.createElement('div') };
  for (const axis of ['y', 'x'] as Axis[]) {
    thumbs[axis].className = `bw-thumb bw-thumb-${axis}`;
    host.appendChild(thumbs[axis]);
  }
  document.body.appendChild(host);

  const target: Record<Axis, Element | null> = { y: null, x: null };
  let idle = 0;
  let over = false; // the pointer is on a thumb
  let drag: { axis: Axis; el: Element; start: number; from: number; ratio: number } | null = null;

  function place(axis: Axis) {
    const el = target[axis];
    const t = thumbs[axis];
    if (!el || !el.isConnected || !scrolls(el, axis)) {
      t.classList.remove('on');
      return;
    }
    const f = frame(el);
    if (axis === 'y') {
      const track = f.height - EDGE * 2;
      const size = Math.max(MIN, (track * el.clientHeight) / el.scrollHeight);
      const span = el.scrollHeight - el.clientHeight;
      const pos = span > 0 ? ((track - size) * el.scrollTop) / span : 0;
      t.style.transform = `translate(${f.right - EDGE - THICK}px, ${f.top + EDGE + pos}px)`;
      t.style.height = `${size}px`;
    } else {
      const track = f.width - EDGE * 2;
      const size = Math.max(MIN, (track * el.clientWidth) / el.scrollWidth);
      const span = el.scrollWidth - el.clientWidth;
      const pos = span > 0 ? ((track - size) * el.scrollLeft) / span : 0;
      t.style.transform = `translate(${f.left + EDGE + pos}px, ${f.bottom - EDGE - THICK}px)`;
      t.style.width = `${size}px`;
    }
    t.classList.add('on');
  }

  function wake() {
    place('y');
    place('x');
    host.classList.add('awake');
    clearTimeout(idle);
    idle = window.setTimeout(() => {
      if (!over && !drag) host.classList.remove('awake');
    }, IDLE);
  }

  // Whatever scrolls takes the thumbs: wheel, keys, a script, a drag.
  document.addEventListener(
    'scroll',
    (e) => {
      const el = e.target === document ? document.scrollingElement : (e.target as Element);
      if (!el) return;
      if (scrolls(el, 'y')) target.y = el;
      if (scrolls(el, 'x')) target.x = el;
      wake();
    },
    { capture: true, passive: true },
  );

  // Hovering a box that scrolls shows where you are in it.
  let hovered: Element | null = null;
  document.addEventListener(
    'pointermove',
    (e) => {
      if (drag) return;
      const under = e.target instanceof Element ? e.target : null;
      if (!under || under.closest('#bw-thumbs')) return;
      if (under === hovered) return;
      hovered = under;
      const y = scroller(under, 'y');
      const x = scroller(under, 'x');
      if (y !== target.y || x !== target.x) {
        target.y = y;
        target.x = x;
        if (y || x) wake();
        else {
          place('y');
          place('x');
        }
      }
    },
    { passive: true },
  );

  for (const axis of ['y', 'x'] as Axis[]) {
    const t = thumbs[axis];
    t.addEventListener('pointerenter', () => {
      over = true;
      wake();
    });
    t.addEventListener('pointerleave', () => {
      over = false;
      wake();
    });
    t.addEventListener('pointerdown', (e) => {
      const el = target[axis];
      if (!el || e.button !== 0) return;
      e.preventDefault();
      t.setPointerCapture(e.pointerId);
      const f = frame(el);
      const track = (axis === 'y' ? f.height : f.width) - EDGE * 2;
      const size = axis === 'y' ? t.offsetHeight : t.offsetWidth;
      const span = axis === 'y' ? el.scrollHeight - el.clientHeight : el.scrollWidth - el.clientWidth;
      drag = {
        axis,
        el,
        start: axis === 'y' ? e.clientY : e.clientX,
        from: axis === 'y' ? el.scrollTop : el.scrollLeft,
        ratio: track > size ? span / (track - size) : 0,
      };
      host.classList.add('dragging');
      // The app's grabbing hand everywhere while the drag lasts (app.css).
      host.dataset.cursor = 'grabbing';
    });
    t.addEventListener('pointermove', (e) => {
      if (!drag || drag.axis !== axis) return;
      const d = ((axis === 'y' ? e.clientY : e.clientX) - drag.start) * drag.ratio;
      if (axis === 'y') drag.el.scrollTop = drag.from + d;
      else drag.el.scrollLeft = drag.from + d;
    });
    const end = (e: PointerEvent) => {
      if (!drag) return;
      drag = null;
      if (t.hasPointerCapture(e.pointerId)) t.releasePointerCapture(e.pointerId);
      host.classList.remove('dragging');
      delete host.dataset.cursor;
      wake();
    };
    t.addEventListener('pointerup', end);
    t.addEventListener('pointercancel', end);
  }

  // A box that moves or resizes takes its thumb with it.
  window.addEventListener('resize', () => wake(), { passive: true });
}
