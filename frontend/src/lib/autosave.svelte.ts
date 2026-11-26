// Saving on its own, a moment after typing stops: what thread documents do
// (DocEditor), for any other edit. `touch()` after a change; `flush()` when the
// edit ends (Done, closing) so nothing waits on a timer. One save at a time:
// a change during a save goes in the next one. `state` is what the indicator
// (SaveState) says, and it only says "saved" when the save said yes.

export type SaveStatus = 'saved' | 'dirty' | 'saving' | 'failed';

export class Autosave {
  state = $state<SaveStatus>('saved');
  private timer: ReturnType<typeof setTimeout> | undefined;
  private inflight: Promise<boolean> | null = null;
  private again = false;

  /** `run` saves what is there now; it throws (or returns false) when it could not. */
  constructor(private run: () => unknown | Promise<unknown>, private ms = 1200) {}

  /** Something changed: save it once typing stops. */
  touch() {
    this.state = 'dirty';
    clearTimeout(this.timer);
    this.timer = setTimeout(() => void this.flush(), this.ms);
  }

  /** Save now what is pending. Resolves to whether it was saved. */
  flush(): Promise<boolean> {
    clearTimeout(this.timer);
    if (this.inflight) {
      this.again = true;
      return this.inflight;
    }
    if (this.state === 'saved') return Promise.resolve(true);
    this.state = 'saving';
    this.inflight = (async () => {
      let ok = false;
      try {
        ok = (await this.run()) !== false;
      } catch {
        ok = false;
      }
      this.inflight = null;
      if (this.again) {
        this.again = false;
        this.state = 'dirty';
        return this.flush();
      }
      this.state = ok ? 'saved' : 'failed';
      return ok;
    })();
    return this.inflight;
  }

  /** Forget what was pending (the edit was thrown away). */
  cancel() {
    clearTimeout(this.timer);
    this.again = false;
    if (!this.inflight) this.state = 'saved';
  }
}
