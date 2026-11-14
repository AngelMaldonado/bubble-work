// Was an element's text clipped? Measured IN A BATCH.
//
// Reading `scrollHeight` forces the browser to compute layout. If every bubble
// reads it as it mounts, right after another one changed the DOM, that is as
// many whole-page layouts as bubbles: with 410 threads in Buoyancy, ~13 s
// frozen (measured). Here every request in a frame is gathered: read
// everything first (a single layout), then notify, which is when writing
// happens.
type Job = { el: HTMLElement; done: (clipped: boolean) => void };
let queue: Job[] = [];
let scheduled = false;

function flush() {
  scheduled = false;
  const jobs = queue;
  queue = [];
  const results = jobs.map((j) => (j.el.isConnected ? j.el.scrollHeight - j.el.clientHeight > 1 : null));
  jobs.forEach((j, i) => { if (results[i] !== null) j.done(results[i]!); });
}

export function measureClip(el: HTMLElement, done: (clipped: boolean) => void) {
  queue.push({ el, done });
  if (!scheduled) {
    scheduled = true;
    requestAnimationFrame(flush);
  }
}
