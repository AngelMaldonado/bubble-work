Add the Bubble Work MCP server to your own configuration.

Do it ONLY FOR YOURSELF — the assistant I am talking to right now. Do not configure any other assistant, editor, CLI or tool, and do not edit configuration files that belong to someone else. If you are not sure which client you are, ask me instead of touching several.

Protocol: HTTP (streamable http)
URL: {{url}}
Authentication: send the header  Authorization: Bearer {{token}}
Version of this installation: also send the header  X-Bubble-Connect: {{version}}

Find out which configuration file you yourself read and follow your own schema for an HTTP server with custom headers, instead of guessing the path. The second header is not secret: it tells Bubble Work which version of this prompt you were installed with, so Settings → Tokens can show whether you are due for an update. If your client only accepts one header, prioritize the authentication one and tell me.

Then confirm it worked by listing the tools. You should see, among others, `agents_md`, `sequence_next`, `project_list`, `document_read`, `document_edit` and `thread_create`. If it fails, tell me the exact error instead of retrying blindly.

When the MCP responds, call `agents_md` and read it in full: it is the Bubble Work guide (entities, how to write, every tool by category) plus the department's way of working, which the lead maintains. It is read live, so do not copy it into any file: a change by the lead reaches the next session without reinstalling anything.

Then add this section to your instructions for this project, the file you already read every session (`CLAUDE.md`, `AGENTS.md`, `.cursorrules`, `.github/copilot-instructions.md`, whichever matches what you are). Add it at the end, without rewriting what is already there. If a "Bubble Work" section already exists, replace it ENTIRELY with this one: old versions name tools that no longer exist. Before saving it, replace `<SLUG>` with the project that corresponds to this repository: `project_list` tells you which ones exist, and if none is obvious, ask me which.

```markdown
## Bubble Work

Version of this section: `bubble-work connect {{version}}`.

The work on this project is planned and recorded in Bubble Work, through MCP. The project is `<SLUG>`.

**At the start of every session, before anything else:** if the department's way of working is not already in your context, call `agents_md` and follow it. It is the Bubble Work guide and the department's way of working; it is read live and overrides whatever you remember and this section.

**Search before you create.** Usually there is already a half-done thread for what you are asked: work in that one. Whatever you find, decide or leave half-done goes in the document of ITS thread.
```

That section is short on purpose: without it, every conversation reinvents where the work is recorded and opens a new thread next to the one that was already half-done. The `bubble-work connect` line is its version: when it changes, the server tells you when you connect and `agents_md` brings the new one. If it was already installed, pasting this prompt again updates it.

That token is this agent's key and acts on my behalf: whoever has it works as me, and what you write is signed with my name. Put it in the configuration file, do not repeat it back to me and do not write it anywhere else. If it leaks, I revoke it from Settings → Tokens.
