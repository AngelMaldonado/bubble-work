// Is this agent up to date? What the server SAW, compared with today's
// releases.
//
// Two different questions, with two different fixes:
//   - the `agents_md` release it was delivered: if old, it fixes itself in its
//     next session (the server's `instructions` tell it to);
//   - which section it was installed with (the X-Bubble-Connect header): if
//     old, `agents_md` brings it the new one, and if it does not take it, the
//     connection prompt has to be pasted again.
//
// This proves the text ARRIVED, not that the model followed it.
import type { AgentReleases, AgentToken } from './api';
import { t as tr } from './i18n';

export type ReleaseState = 'current' | 'stale' | 'never';
export type InstallState = 'current' | 'old' | 'unknown';
export type Chip = { key: 'current' | 'stale' | 'never' | 'old'; text: string; hint: string };
export type AgentHealth = {
  release: ReleaseState;
  install: InstallState;
  chips: Chip[];
};

/** What is shown of a fingerprint: seven characters, like a commit. */
export const short = (v?: string) => (v ?? '').slice(0, 7);

/** Unused, no releases (an old server) or revoked: nothing to say. */
/** The release a token should have read: its role's, and the short guide's
 *  for Lean or Work. No profile is a server from before profiles: Full. */
export function wantedRelease(t: Pick<AgentToken, 'release_role' | 'profile'>, cur: AgentReleases | null, role = t.release_role): string {
  if (!cur) return '';
  if (t.profile === 'work') return (role === 'planner' ? cur.planner_work : cur.operators_work) ?? '';
  const lean = t.profile === 'lean';
  if (role === 'planner') return (lean ? cur.planner_lean : cur.planner) ?? '';
  return (lean ? cur.operators_lean : cur.operators) ?? '';
}

export function agentHealth(t: AgentToken, cur: AgentReleases | null): AgentHealth | null {
  if (!cur || !t.last_used_at || t.revoked_at) return null;

  const want = wantedRelease(t, cur);
  const release: ReleaseState = !t.release_read ? 'never' : want && t.release_read !== want ? 'stale' : 'current';
  const install: InstallState = !t.connect_version
    ? 'unknown'
    : cur.connect && t.connect_version !== cur.connect
      ? 'old'
      : 'current';

  const chips: Chip[] = [];
  if (release === 'never') {
    chips.push({
      key: 'never',
      text: tr('never read agents_md'),
      hint: tr(
        'It uses the MCP but has never called agents_md: its client does not deliver the server instructions and its section did not make it read them. Paste the connection prompt again.',
      ),
    });
  } else if (release === 'stale') {
    chips.push({
      key: 'stale',
      text: tr('previous release'),
      hint: tr(
        'It read {read}; the current one is {current}. It catches up by itself in its next session: the server instructions tell it to.',
        { read: short(t.release_read), current: short(want) },
      ),
    });
  } else {
    chips.push({ key: 'current', text: tr('up to date'), hint: tr('It read the current agents_md release ({current}).', { current: short(want) }) });
  }
  if (install === 'old') {
    chips.push({
      key: 'old',
      text: tr('old install'),
      hint: tr(
        'It was installed with section {installed}; the current one is {current}. agents_md brings it the new one; if it does not change, paste the connection prompt again.',
        { installed: short(t.connect_version), current: short(cur.connect) },
      ),
    });
  }
  return { release, install, chips };
}
