import { expect, test } from 'bun:test';
import { ANY_TOKEN, genericNote, harnessCommands, placeholderNote, skillInstallCommand, tokenPlaceholder } from '../src/lib/connect';

const url = 'https://bubble.example/mcp';
const tok = 'bw_abc';

test('all three harnesses carry the URL and the token', () => {
  const hs = harnessCommands(url, tok);
  expect(hs.map((h) => h.id)).toEqual(['claude', 'codex', 'antigravity']);
  for (const h of hs) {
    expect(h.code).toContain(url);
    expect(h.code).toContain(tok);
  }
});

test('Claude Code: http command with the header', () => {
  const c = harnessCommands(url, tok)[0].code;
  expect(c).toContain('claude mcp add --scope user --transport http bubble-work https://bubble.example/mcp');
  expect(c).toContain('--header "Authorization: Bearer bw_abc"');
});

test('Codex: the token via an environment variable', () => {
  const c = harnessCommands(url, tok)[1].code;
  expect(c).toContain('export BUBBLE_WORK_TOKEN="bw_abc"');
  expect(c).toContain('codex mcp add bubble-work --url https://bubble.example/mcp --bearer-token-env-var BUBBLE_WORK_TOKEN');
});

test('Antigravity: valid JSON with serverUrl and headers', () => {
  const j = JSON.parse(harnessCommands(url, tok)[2].code);
  expect(j.mcpServers['bubble-work']).toEqual({ serverUrl: url, headers: { Authorization: 'Bearer bw_abc' } });
});

test('the token placeholder says which one to paste', () => {
  expect(tokenPlaceholder('bw_WzQ6PU')).toBe('<YOUR_TOKEN bw_WzQ6PU…>');
  expect(placeholderNote('Local', 'bw_WzQ6PU')).toContain('«Local»');
});

test('with a version, the X-Bubble-Connect header goes in every harness', () => {
  const [claude, codex, anti] = harnessCommands(url, tok, 'a3f1c2d4e5f60718');
  expect(claude.code).toContain('--header "X-Bubble-Connect: a3f1c2d4e5f60718"');
  // Codex does not accept it in `mcp add`: it goes in its config.toml, with an explanation.
  expect(codex.code).not.toContain('X-Bubble-Connect');
  expect(codex.how).toContain('http_headers = { "X-Bubble-Connect" = "a3f1c2d4e5f60718" }');
  expect(JSON.parse(anti.code).mcpServers['bubble-work'].headers).toEqual({
    Authorization: 'Bearer bw_abc',
    'X-Bubble-Connect': 'a3f1c2d4e5f60718',
  });
});

test('without a version (old server) the commands stay as before', () => {
  for (const h of harnessCommands(url, tok)) expect(h.code + h.how).not.toContain('X-Bubble-Connect');
});

test('the generic note says what to paste in the placeholder', () => {
  expect(ANY_TOKEN).toBe('<YOUR_TOKEN>');
  expect(genericNote()).toContain('Replace <YOUR_TOKEN>');
  expect(genericNote()).toContain('bw_');
});

test('the skill install command fetches the instance installer, quoted', () => {
  expect(skillInstallCommand('https://bubble.example.com')).toBe("curl -fsSL 'https://bubble.example.com/skill/install.sh' | bash");
  // A quote in the address cannot break out of the shell string.
  expect(skillInstallCommand("https://a'b.example")).toBe("curl -fsSL 'https://a'\\''b.example/skill/install.sh' | bash");
});
