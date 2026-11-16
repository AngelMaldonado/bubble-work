// How the board is looked at: WHAT each point is (Bubbles or Threads) and HOW
// it is arranged (Buoyancy, Blobs, 3D), and whether closed ones come in.
// Shared, so the board's own bar and the HUD's buttons change the same thing.
// Remembered per person in this browser.
import type { MapKind } from './graph';

export type Layout = 'flotation' | 'blobs' | '3d';
/** The order the HUD button cycles through. */
export const LAYOUTS: Layout[] = ['flotation', 'blobs', '3d'];

const key = (owner: string) => `bubble.board.view.${owner || 'local'}`;

class BoardView {
  owner = '';
  level = $state<MapKind>('bubbles');
  layout = $state<Layout>('flotation');
  /** closed ones only when asked for: they do not dominate the start */
  closed = $state(false);

  /** Reads the person's view, once per person. */
  load(owner: string) {
    if (owner === this.owner) return;
    this.owner = owner;
    try {
      const v = JSON.parse(localStorage.getItem(key(owner)) ?? '{}');
      this.level = v.level === 'threads' ? 'threads' : 'bubbles';
      // "contexts" was the old name of Blobs.
      this.layout = v.layout === 'blobs' || v.layout === 'contexts' ? 'blobs' : v.layout === '3d' ? '3d' : 'flotation';
      this.closed = v.closed === true;
    } catch {
      this.level = 'bubbles';
      this.layout = 'flotation';
      this.closed = false;
    }
  }

  private save() {
    try {
      localStorage.setItem(key(this.owner), JSON.stringify({ level: this.level, layout: this.layout, closed: this.closed }));
    } catch { /* no storage: lasts for the tab */ }
  }

  setLevel(level: MapKind) {
    this.level = level;
    this.save();
  }
  setLayout(layout: Layout) {
    this.layout = layout;
    this.save();
  }
  setClosed(closed: boolean) {
    this.closed = closed;
    this.save();
  }
  /** Bubbles ↔ Threads. */
  toggleLevel() {
    this.setLevel(this.level === 'bubbles' ? 'threads' : 'bubbles');
  }
  /** The next layout, round and round. */
  nextLayout() {
    this.setLayout(LAYOUTS[(LAYOUTS.indexOf(this.layout) + 1) % LAYOUTS.length]);
  }
}

export const boardView = new BoardView();
