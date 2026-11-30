Configure Bubble Work in **this assistant only**. Use your client's actual configuration format; ask if you cannot identify it. Do not configure another client.

Transport: Streamable HTTP
URL: {{url}}
Authorization: Bearer {{token}}
X-Bubble-Connect: {{version}}

The second header lets **Settings → Tokens** track setup versions. If the client only supports one header, send Authorization. Keep the token in the client's credential store or configuration; never echo it or add it to project instructions. List tools to confirm the connection: `agents_md` should be present on every profile. Report the exact error if setup fails.

Ask before adding or replacing the following section in the project's instructions. Keep the rest of the file. Replace `<SLUG>` with the project slug; use `project_list` or ask if unsure.

```markdown
## Bubble Work

Version of this section: `bubble-work connect {{version}}`.

This repository tracks its work in Bubble Work over MCP. Project: `<SLUG>`.
```

To refresh an outdated setup, use the current prompt from **Settings → Tokens** with the existing token.
