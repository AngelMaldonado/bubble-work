import { api } from './api';

// Which optional places a person shows in the left column (`prefs.sidebar`).
//
// Everything, Inbox and Focus view are always there. The rest —Dump, Planner,
// My space, Sequence, Roadmap, Flow, Inventory— are opt-in for everyone: hidden
// until the person turns them on in Settings → Me. Hiding one closes nothing:
// its address and the search still reach it.

/** The opt-in places, in the order the column shows them. */
export const OPTIONAL = ['dump', 'planner', 'space', 'sequence', 'roadmap', 'flow', 'inventory'] as const;
export type OptionalPlace = (typeof OPTIONAL)[number];

/** One the person can turn on: it exists for them (feature, permission). */
export type SidebarEntry = { id: OptionalPlace; name: string; face: string };

class Sidebar {
  owner = '';
  on = $state<string[]>([]);
  /** what this person could show, set by the app from features and
   *  permissions; Settings → Me lists these */
  available = $state<SidebarEntry[]>([]);

  /** From preferences already read (the app reads them once at start). */
  take(owner: string, value?: string[]) {
    this.owner = owner;
    this.on = (value ?? []).filter((id) => (OPTIONAL as readonly string[]).includes(id));
  }

  shows(id: string) {
    return this.on.includes(id);
  }

  async set(id: OptionalPlace, show: boolean) {
    const owner = api.me?.id;
    if (!owner) return;
    const next = OPTIONAL.filter((k) => (k === id ? show : this.on.includes(k)));
    this.on = next;
    await api.setPrefs({ sidebar: next });
  }
}
export const sidebar = new Sidebar();
