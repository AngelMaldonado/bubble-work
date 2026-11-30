// The prompt that configures the agent of whoever pastes it.
//
// The TEXT no longer lives here: it lives in `prompts/connect.md`, embedded in
// the binary and served at `/api/connect`. As a template string in this file it
// stopped being edited — escaped inside code, invisible in a diff of the
// prompts, impossible to tune without touching the client. Same argument the
// `prompts` package already made for the guide.
//
// What stays here are the two blanks. The browser knows the URL for certain —
// it came through it —; the server would have to infer it from `Host` and
// whatever the proxy in front sets, and a prompt with the wrong URL configures
// a server that does not exist. And the token is the viewer's session: it has
// no reason to travel again inside a response.
//
// The version (`{{version}}`) is filled by the server: it is the fingerprint of
// the section being installed, also sent in `X-Bubble-Connect-Version` for the
// per-harness commands.
import { t } from './i18n';

/** The placeholder for a token, in the UI's language (fixed per page load). */
import { i18n } from './i18n';
const TOKEN_WORD = i18n.lang === 'es' ? 'TU_TOKEN' : 'YOUR_TOKEN';

let template = '';
let version = '';

async function load() {
  if (template) return;
  const r = await fetch('/api/connect');
  if (!r.ok) throw new Error(t('could not read the connection prompt'));
  template = await r.text();
  version = r.headers.get('X-Bubble-Connect-Version') ?? '';
}

/** The prompt ready to paste. It carries the token, so the document says
 *  explicitly how to treat it and asks the assistant to configure ONLY itself:
 *  an eager agent editing three others' configuration is the fastest way to
 *  leave credentials lying around the disk. */
export async function setupPrompt(url: string, token: string): Promise<string> {
  await load();
  return template.replaceAll('{{url}}', url).replaceAll('{{token}}', token);
}

/** The current version of the section; empty with a server older than this. */
export async function connectVersion(): Promise<string> {
  await load();
  return version;
}

export const CONNECT_HEADER = 'X-Bubble-Connect';

/** How to add the server by hand in each harness, per its documentation
 *  (checked 2026-10): Claude Code and Codex have a command; Antigravity does
 *  not, its `mcp_config.json` is edited. The server's name is `bubble-work`. */
export type Harness = { id: string; name: string; how: string; code: string; lang: 'sh' | 'json' };
export const SERVER_NAME = 'bubble-work';
/** `version` adds the X-Bubble-Connect header, by which Settings → Tokens
 *  knows which section each agent was installed with. Codex does not accept it
 *  in `mcp add` (only in its config.toml, `http_headers`), so it goes in its
 *  explanation. */
export function harnessCommands(url: string, token: string, version = ''): Harness[] {
  const extra = version ? ` \\\n  --header "${CONNECT_HEADER}: ${version}"` : '';
  const headers: Record<string, string> = { Authorization: `Bearer ${token}` };
  if (version) headers[CONNECT_HEADER] = version;
  return [
    {
      id: 'claude',
      name: 'Claude Code',
      how: t('In the terminal. --scope user leaves it in all your projects; without it, only in the current one.'),
      lang: 'sh',
      code: `claude mcp add --scope user --transport http ${SERVER_NAME} ${url} \\\n  --header "Authorization: Bearer ${token}"${extra}`,
    },
    {
      id: 'codex',
      name: 'Codex',
      how:
        t('In the terminal. Codex reads the token from an environment variable: leave the export in your ~/.zshrc (or ~/.bashrc) so it exists in every session.') +
        (version
          ? t(' So Bubble knows which version you installed it with, add in ~/.codex/config.toml, under [mcp_servers.{server}]: http_headers = { "{header}" = "{version}" }', {
              server: SERVER_NAME,
              header: CONNECT_HEADER,
              version,
            })
          : ''),
      lang: 'sh',
      code: `export BUBBLE_WORK_TOKEN="${token}"\ncodex mcp add ${SERVER_NAME} --url ${url} --bearer-token-env-var BUBBLE_WORK_TOKEN`,
    },
    {
      id: 'antigravity',
      name: 'Antigravity',
      how: t('It has no command: add this entry to mcpServers in ~/.gemini/config/mcp_config.json (in the IDE: Manage MCP Servers → View raw config), or in .agents/mcp_config.json for a single project.'),
      lang: 'json',
      code: JSON.stringify({ mcpServers: { [SERVER_NAME]: { serverUrl: url, headers } } }, null, 2),
    },
  ];
}

/** For an existing token the server keeps only its fingerprint: the prompt
 *  carries a blank saying which one to paste, instead of pretending it can be
 *  recovered. The placeholders are identifiers matched in the prompt; they are
 *  not translated. */
export function tokenPlaceholder(prefix: string) {
  return `<${TOKEN_WORD} ${prefix}…>`;
}
/** The prompt without a concrete token: what is copied from the fixed card in
 *  Settings → Agent, which is always there even with no token at all. */
export const ANY_TOKEN = `<${TOKEN_WORD}>`;
export function genericNote() {
  return (
    t(
      'Before going on: this prompt does not carry the token. Replace {placeholder} with a Bubble Work token of yours (it starts with bw_; it is generated in Settings → Agent and shown only once). If you do not have one, ask me to generate a new one and wait for me to give it to you.',
      { placeholder: ANY_TOKEN },
    ) + '\n\n'
  );
}

export function placeholderNote(name: string, prefix: string) {
  return (
    t(
      'Before going on: this prompt does not carry the token, because Bubble Work does not show it again. Replace {placeholder} with the token «{name}» you saved when you generated it (it starts with {prefix}). If you do not have it, ask me to generate a new one.',
      { placeholder: tokenPlaceholder(prefix), name, prefix },
    ) + '\n\n'
  );
}

/** The one command that installs the skills (and offers bw and BubbleBar)
 *  from an instance: Settings → Tokens and the 2.0 welcome copy the same. */
export function skillInstallCommand(origin: string): string {
  const url = `${origin}/skill/install.sh`;
  return `curl -fsSL '${url.replaceAll("'", "'\\''")}' | bash`;
}
