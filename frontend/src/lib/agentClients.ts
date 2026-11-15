// Which agents each person works with, and which AGENTS.md reached them.
//
// Comes from their tokens: the `clientInfo` each agent sent on connecting and
// the `agents_md` release the server delivered to it (release.go). It is the
// CLIENT — Claude Code, Codex, Cursor… —, not the model: MCP does not say which
// model is behind, and guessing would be inventing.
import type { AgentReleases, AgentToken } from './api';
import { t as tr } from './i18n';

/** A brand: a simple-icons logo (`/logos/<slug>.svg`) or, without one, an
 *  initial. `hex` only for coloured ones; black ones take the text colour, so
 *  they show in the dark theme. */
export type ClientBrand = { key: string; name: string; slug?: string; hex?: string; mono?: string };

// In order: the first match wins ("claude-code" before "code").
// Codex (OpenAI) and Antigravity have no simple-icons logo: theirs come from
// LobeHub's icons (`@lobehub/icons-static-svg`, MIT), kept in
// scripts/logos-extra and copied into /logos with the rest (scripts/logos.mjs).
const BRANDS: [RegExp, ClientBrand][] = [
  // Claude's logo and not Claude Code's (`claudecode`, the pixel mascot): it is
  // recognised at a glance, and Claude Code is always Claude.
  [/claude/i, { key: 'claude', name: 'Claude Code', slug: 'claude', hex: 'D97757' }],
  [/codex|openai/i, { key: 'codex', name: 'Codex', slug: 'codex' }],
  [/antigravity/i, { key: 'antigravity', name: 'Antigravity', slug: 'antigravity', hex: '3186FF' }],
  [/gemini/i, { key: 'gemini', name: 'Gemini CLI', slug: 'googlegemini', hex: '8E75B2' }],
  [/cursor/i, { key: 'cursor', name: 'Cursor', slug: 'cursor' }],
  [/copilot|visual studio code|vscode/i, { key: 'copilot', name: 'GitHub Copilot', slug: 'githubcopilot' }],
  [/windsurf|codeium/i, { key: 'windsurf', name: 'Windsurf', slug: 'windsurf' }],
  [/cline/i, { key: 'cline', name: 'Cline', slug: 'cline' }],
  [/\bzed\b/i, { key: 'zed', name: 'Zed', slug: 'zedindustries', hex: '084CCF' }],
  [/^pi\b|pi-coding-agent/i, { key: 'pi', name: 'pi', mono: 'π' }],
];

/** `client` is "name version", as the server stores it. */
export function brandOf(client: string): ClientBrand & { version: string } {
  const c = client.trim();
  const sp = c.lastIndexOf(' ');
  const version = sp > 0 && /\d/.test(c.slice(sp + 1)) ? c.slice(sp + 1) : '';
  const name = version ? c.slice(0, sp) : c;
  for (const [re, b] of BRANDS) if (re.test(name)) return { ...b, version };
  return { key: `other:${name.toLowerCase()}`, name: name || tr('unknown'), mono: (name[0] ?? '?').toUpperCase(), version };
}

export type ClientUse = ClientBrand & { version: string; last: string; tokens: number };
export type PersonAgents = {
  /** their clients, most recently used first */
  clients: ClientUse[];
  /** the most recent `agents_md` release that reached any of their agents */
  release: { id: string; role: string; at: string; current: boolean } | null;
  /** has agents using the MCP and none has read `agents_md` */
  neverRead: boolean;
};

const newer = (a?: string, b?: string) => (a ?? '') > (b ?? '');

/** Per person (`owner`), only live tokens that have been used. Without `cur`
 *  (an older server), `current` is false: what is not known is not claimed. */
export function agentsByPerson(tokens: AgentToken[], cur: AgentReleases | null): Record<string, PersonAgents> {
  const out: Record<string, PersonAgents> = {};
  for (const t of tokens) {
    if (t.revoked_at || !t.last_used_at) continue;
    const p = (out[t.owner] ??= { clients: [], release: null, neverRead: false });
    if (t.client) {
      const b = brandOf(t.client);
      const seen = p.clients.find((c) => c.key === b.key);
      if (!seen) p.clients.push({ ...b, last: t.last_used_at, tokens: 1 });
      else {
        seen.tokens++;
        if (newer(t.last_used_at, seen.last)) Object.assign(seen, { version: b.version, last: t.last_used_at });
      }
    }
    if (t.release_read && (!p.release || newer(t.release_read_at, p.release.at))) {
      const role = t.release_role || 'operators';
      const want = role === 'planner' ? cur?.planner : cur?.operators;
      p.release = { id: t.release_read, role, at: t.release_read_at ?? '', current: !!want && want === t.release_read };
    }
  }
  for (const p of Object.values(out)) {
    p.clients.sort((a, b) => (b.last > a.last ? 1 : b.last < a.last ? -1 : 0));
    p.neverRead = !p.release;
  }
  return out;
}
