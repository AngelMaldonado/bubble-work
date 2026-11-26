// A screen's server data, read and kept current: `resource()`.
//
//   const r = resource(() => api.pitches(team.id), { key: () => team.id, watch: ['pitches'] });
//   r.data · r.error · r.loading · r.loaded · r.reload() · r.set(v) · r.cancel()
//
// What it does, so a component does not hand-roll it again:
//
//   · It reads once when the component mounts, and again whenever what `key()`
//     reads changes (`team.id` above). The dependencies are explicit on
//     purpose: the fetcher always runs untracked, because an API call reaches
//     code that reads reactive state of its own (the dev demo's hook reads
//     `demo.o` on every request), and tracking the fetcher would quietly make
//     each of those a reason to read again. Without `key` it reads once.
//   · Only the newest answer lands. Every read takes a turn; an answer whose
//     turn is not the latest is dropped (a slow old read never overwrites a
//     fast new one). `set()`, `cancel()` and unmounting drop the reads in flight.
//   · It never throws: a failure becomes `error` (its message) and `data`
//     stays as it was. A success clears `error`.
//   · `watch` re-reads on the realtime stream (`live.watch`): a topic, or
//     `{ topic, when }` to re-read only for the events `when` accepts.
//     `debounce` (ms) coalesces a burst of events into one read; `every` (ms)
//     also re-reads on a timer. Both stop when the component goes away, by the
//     effect's teardown: the caller needs no `onDestroy`.
//   · When the dependencies change, `data` and `error` go back to `initial`
//     and `''` while the new read is under way, so another team's data is
//     never shown under this one. `keep: true` keeps them until the new
//     answer lands. A re-read from `watch`, `every` or `reload()` always keeps
//     what is on screen. `lazy: true` skips the read on mount, for data that
//     another read must come first for (the caller then calls `reload()`).
//
// It must be created while a component initialises (it owns two effects).
import { untrack } from 'svelte';
import { live } from './live.svelte';

export type Outcome<T> = { ok: true; value: T } | { ok: false; error: string };

/** A failure as the text a screen shows. */
export function errorText(e: unknown): string {
  if (e instanceof Error) return e.message || e.name;
  if (typeof e === 'string') return e;
  return String(e);
}

/**
 * The pure heart of `resource()`: a turn counter. `run` starts a read as the
 * newest one and hands `apply` its outcome only if no newer read (nor a
 * `drop`) came meanwhile. It never throws; a failure is an outcome.
 */
export class Sequence {
  private turn = 0;

  /** Starts `work` as the newest read. Resolves to whether its outcome was applied. */
  async run<T>(work: () => Promise<T>, apply: (out: Outcome<T>) => void): Promise<boolean> {
    const turn = ++this.turn;
    let out: Outcome<T>;
    try {
      out = { ok: true, value: await work() };
    } catch (e) {
      out = { ok: false, error: errorText(e) };
    }
    if (turn !== this.turn) return false;
    apply(out);
    return true;
  }

  /** Every read in flight is dropped: none of them will be applied. */
  drop() {
    this.turn++;
  }
}

export type Watch = string | { topic: string; when: (data: unknown) => boolean };

export type ResourceOptions<T> = {
  /** `data` before the first answer, and after the dependencies change (unless `keep`) */
  initial?: T;
  /** realtime topics that make it re-read */
  watch?: Watch[];
  /** ms to wait after a realtime event, so a burst is one read */
  debounce?: number;
  /** ms between re-reads on a timer */
  every?: number;
  /** keep `data` and `error` while the dependencies change and the new read is under way */
  keep?: boolean;
  /** what it depends on: when a reactive value `key()` reads changes, it reads again */
  key?: () => unknown;
  /** do not read on mount: only on `reload()`, `watch`, `every` or a `key` change */
  lazy?: boolean;
  /** called with each answer that lands and the data it replaced, after `data` is set
   *  (side effects such as notices) */
  onload?: (value: T, previous: T) => void;
  /** called with each failure that lands, after `error` is set (to report it where the
   *  screen's other failures go) */
  onerror?: (message: string) => void;
};

export class Resource<T> {
  data = $state<T>(undefined as T);
  error = $state('');
  loading = $state(false);
  /** true once the first read settled, well or badly */
  loaded = $state(false);

  private seq = new Sequence();
  private latest: Promise<boolean> = Promise.resolve(true);
  private stopped = false;
  private readonly fetcher: () => Promise<T>;
  private readonly opts: ResourceOptions<T>;

  constructor(fetcher: () => Promise<T>, opts: ResourceOptions<T> = {}) {
    this.fetcher = fetcher;
    this.opts = opts;
    this.data = opts.initial as T;

    let first = true;
    $effect(() => {
      const fresh = !first;
      first = false;
      opts.key?.();
      if (!fresh && opts.lazy) return;
      untrack(() => this.start(fresh));
    });

    $effect(() =>
      untrack(() => {
        let timer: ReturnType<typeof setTimeout> | undefined;
        const nudge = () => {
          if (opts.debounce === undefined) return void this.reload();
          clearTimeout(timer);
          timer = setTimeout(() => this.reload(), opts.debounce);
        };
        const offs = (opts.watch ?? []).map((w) =>
          typeof w === 'string'
            ? live.watch(w, nudge)
            : live.watch(w.topic, (data) => { if (w.when(data)) nudge(); }),
        );
        const tick = opts.every ? setInterval(() => this.reload(), opts.every) : undefined;
        return () => {
          this.stopped = true;
          this.seq.drop();
          clearTimeout(timer);
          clearInterval(tick);
          offs.forEach((off) => off());
        };
      }),
    );
  }

  /** Reads again now, keeping what is on screen meanwhile. Resolves once an
   *  answer at least as new as this read has landed (or the read was dropped). */
  reload(): Promise<void> {
    return untrack(() => this.start(false));
  }

  /** Replaces `data` by hand (an optimistic or local change); drops the reads in flight. */
  set(value: T) {
    this.seq.drop();
    this.data = value;
    this.loading = false;
  }

  /** Drops the reads in flight without touching `data`. */
  cancel() {
    this.seq.drop();
    this.loading = false;
  }

  private async start(reset: boolean): Promise<void> {
    if (this.stopped) return;
    if (reset && !this.opts.keep) {
      this.data = this.opts.initial as T;
      this.error = '';
    }
    this.loading = true;
    let mine = this.seq.run(this.fetcher, (out) => {
      if (this.stopped) return;
      this.loading = false;
      this.loaded = true;
      if (out.ok) {
        const previous = untrack(() => this.data);
        this.data = out.value;
        this.error = '';
        this.opts.onload?.(out.value, previous);
      } else {
        this.error = out.error;
        this.opts.onerror?.(out.error);
      }
    });
    this.latest = mine;
    // Dropped for a newer read: wait for that one, so whoever awaits a reload
    // sees data at least as new as what it asked for. Dropped by `set`,
    // `cancel` or unmounting, there is nothing newer to wait for.
    while (!(await mine) && this.latest !== mine) mine = this.latest;
  }
}

/** See the top of this file. */
export function resource<T>(fetcher: () => Promise<T>, opts: ResourceOptions<T> & { initial: T }): Resource<T>;
export function resource<T>(fetcher: () => Promise<T>, opts?: ResourceOptions<T>): Resource<T | undefined>;
export function resource<T>(fetcher: () => Promise<T>, opts: ResourceOptions<T> = {}): Resource<T> {
  return new Resource(fetcher, opts);
}
