// A draft kept on the server a moment after it last changed: grill picks not
// sent yet. One write at a time, and the latest value wins. A failed write is
// tried again later, and nothing here ever touches what is on screen: the
// screen is the truth until the server has it.

export type DraftSaver<T> = {
  /** The value changed: write it a moment from now. */
  set(v: T): void;
  /** The server already has this (it was just read): no need to write it. */
  known(v: T): void;
  /** Write what is pending now, and wait until every write has ended. */
  flush(): Promise<void>;
  /** Forget what is pending (not what is already being written). */
  cancel(): void;
};

export type SaverOptions = {
  /** how long after the last change to write (ms) */
  delay?: number;
  /** the first wait before trying a failed write again (ms); it doubles, up to a minute */
  retry?: number;
  /** a failure not worth trying again (the server refused that value) */
  giveUp?: (e: unknown) => boolean;
};

/** A failure the server meant (a 4xx: refused, or gone): trying the same value
 *  again changes nothing. A timeout or too many requests is worth another try. */
export function refused(e: unknown): boolean {
  const s = (e as { status?: number } | null)?.status ?? 0;
  return s >= 400 && s < 500 && s !== 408 && s !== 429;
}

export function draftSaver<T>(write: (v: T) => Promise<unknown>, opts: SaverOptions = {}): DraftSaver<T> {
  const delay = opts.delay ?? 500;
  const retry = opts.retry ?? 5000;
  let pending: { v: T } | null = null;
  /** what the server has, as far as this knows (JSON) */
  let last: string | null = null;
  let timer: ReturnType<typeof setTimeout> | undefined;
  let running: Promise<void> | null = null;
  let failures = 0;

  const schedule = (ms: number) => {
    clearTimeout(timer);
    timer = setTimeout(() => void run(), ms);
  };

  async function drain() {
    while (pending) {
      const { v } = pending;
      pending = null;
      const json = JSON.stringify(v);
      if (json === last) continue;
      try {
        await write(v);
        last = json;
        failures = 0;
      } catch (e) {
        // A newer value waits already: that one goes next time, not this one.
        if (!pending) {
          if (opts.giveUp?.(e)) return;
          pending = { v };
        }
        failures++;
        schedule(Math.min(retry * 2 ** (failures - 1), 60_000));
        return;
      }
    }
  }

  function run(): Promise<void> {
    clearTimeout(timer);
    timer = undefined;
    if (!running) running = drain().finally(() => { running = null; });
    return running;
  }

  return {
    set(v) {
      pending = { v };
      // While a write is out, the loop picks it up when that one ends.
      schedule(delay);
    },
    known(v) {
      last = JSON.stringify(v);
    },
    async flush() {
      // A write that is out may leave the newest value pending: run again.
      while (running || pending) {
        if (running) await running;
        else await run();
        if (timer && pending && failures) return; // failing: the retry is scheduled
      }
    },
    cancel() {
      clearTimeout(timer);
      timer = undefined;
      pending = null;
    },
  };
}
