import { api } from './api';
import { brainFeed } from './brain';
import { resource } from './resource.svelte';

/** The dock counts and the Brain dialog read the same personal lists. Reports
 *  are only fetched while the dialog is open; the dock doesn't count them. */
export function createBrain(owner: () => string, hostedOn: () => boolean, opened: () => boolean) {
  const artifacts = resource(() => owner() ? api.artifacts() : Promise.resolve(undefined), {
    key: owner, watch: ['artifacts', 'artifact_entries'], debounce: 250, every: 30_000,
  });
  const notes = resource(() => owner() ? Promise.all([api.brainDumps(), api.personalNotes()]) : Promise.resolve(undefined), {
    key: owner, watch: ['personal_notes'], debounce: 250,
  });
  const sessions = resource(() => owner() && hostedOn() ? api.grillSessions().then((o) => o.sessions) : Promise.resolve([]), {
    key: () => [owner(), hostedOn()], watch: ['grillme_sessions'], debounce: 400,
  });
  const reports = resource(() => owner() && opened() ? api.reports('', 90) : Promise.resolve([]), {
    key: () => [owner(), opened()], every: 30_000,
  });
  const feed = $derived(brainFeed({
    artifacts: artifacts.data?.artifacts ?? [], notes: notes.data?.[1].items ?? [], thoughts: notes.data?.[0] ?? [],
    sessions: sessions.data ?? [], reports: reports.data ?? [],
  }));
  const waiting = $derived((artifacts.data?.artifacts ?? []).some((a) => a.status === 'open' && a.kind === 'grill' && a.waiting > 0));
  return {
    get feed() { return feed; },
    get waiting() { return waiting; },
    get agentLive() { return !!artifacts.data?.agent.live; },
    get loading() { return artifacts.loading || notes.loading || sessions.loading || reports.loading; },
    get error() { return artifacts.error || notes.error || sessions.error || reports.error; },
    reloadNotes: () => notes.reload(),
  };
}
