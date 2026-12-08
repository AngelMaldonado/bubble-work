# Bubble Work

Bubble Work is where a small team turns ideas into a plan, executes it with its
AI agents, and sees from evidence (not status reports) what is moving, what is
stuck, and how fast work really flows.

It is one Go binary (with [PocketBase](https://pocketbase.io) embedded), a
Svelte web app, and an [MCP](https://modelcontextprotocol.io) server that AI
agents connect to. Every thread is a markdown document, and every workspace is
a git repository you can clone.

```
Team ─ Workspace ─ Bubble ─ Thread ─ document (markdown, in git)
                     │         └──── evidence: links, ticked boxes, edits
                     └── rises while its threads produce evidence, sinks when they go quiet
```

- **Threads carry a document, not a form.** Plan, progress and evidence live in
  one markdown file. A name is the only required field.
- **Heat is evidence.** Writing the document, ticking a box, adding a link or
  completing a thread warms it. Renames and labels do not.
- **Buoyancy.** Each bubble sits in one of four bands: Hot 🔥, Dormant 😴, Rip 🪦
  or Closed 🏆. Nobody updates a status by hand.
- **Agents are first-class.** They read and write the same threads over MCP, as
  the person who owns the token.
- **Planning.** Objectives, an execution sequence, a Dump of ideas (also fed
  from WhatsApp), a private Brain per person, and a planning session with an AI that runs on the server.

The model is explained in [docs/concepts.md](docs/concepts.md).

The app speaks English and Spanish: a global lead sets the instance's language,
and each person may choose their own.

## Run it

You need Docker, or a Linux/macOS machine with `git` installed.

```sh
mkdir bubble && cd bubble
curl -fLO https://raw.githubusercontent.com/AngelMaldonado/bubble-work/main/docker/compose.yml
docker compose up -d                       # serves on 127.0.0.1:8090
```

All state lives in one volume (`/data`): the database and one git repository
per workspace. Back them up together.

Create the two accounts. A **superuser** operates the box (the PocketBase
dashboard at `/_/`); a **person** signs in to the app and does the work.

```sh
docker compose exec bubble bubble superuser upsert you@example.com '<password>' --dir /data/pb_data
docker compose exec bubble bubble person you@example.com '<password>' lead --dir /data/pb_data
```

Open <http://127.0.0.1:8090> and sign in as the person. In production, put a
TLS proxy in front: agent tokens travel in a header. The binary-only setup,
Coolify, updates and backups are in [docs/self-hosting.md](docs/self-hosting.md).

## Connect an agent

1. In the app, open **Ajustes → Tokens** (`/settings/tokens`) and create a token.
2. Copy the prompt it offers and paste it into your agent (Claude Code, Codex,
   Cursor…). The agent adds the server to its own config:

   ```
   URL     https://<your-host>/mcp      (streamable HTTP)
   Header  Authorization: Bearer <token>
   ```

3. Before writing, the agent reads the live guidelines with `agents_md`.

A new token is **Work**: agents can plan delivery, write threads, and hand
work to review over MCP. The optional [skills in Settings → Tokens](docs/mcp.md#install-the-skills-and-native-tools)
teach delivery, shaping, and decision-making. `/collect` publishes a Report from
verified local work. Leads who want to draft pitches through MCP can use a
**Full** token. The installer also
offers optional [`bw`](docs/bw.md) for local checkouts and BubbleBar on supported Macs.

Tools and conventions: [docs/mcp.md](docs/mcp.md).

## Develop

Requires Go 1.27, [bun](https://bun.sh), [just](https://just.systems) and tmux.

```sh
just dev install   # frontend toolchain, once
just dev           # builds, then runs Go (:8090) and Vite (:5173) in tmux session `bubble`
just test          # fast checks; `just test all` adds the live suite
just deploy        # publish wip: PR to main, wait for green, fast-forward main
```

Layout, checks and releases: [docs/development.md](docs/development.md).

## Documentation

| Doc | What it covers |
|---|---|
| [concepts.md](docs/concepts.md) | Product, vocabulary, heat and buoyancy, how work flows |
| [architecture.md](docs/architecture.md) | The binary, packages, data on disk, requests |
| [self-hosting.md](docs/self-hosting.md) | Docker, binary, Coolify, updates, backups |
| [mcp.md](docs/mcp.md) | Connecting agents, token profiles, tools, writing rules |
| [bw.md](docs/bw.md) | The CLI agents write threads with, and the `/bubble` skill |
| [development.md](docs/development.md) | Local setup, tests, CI and releases |
| [roadmap.md](docs/roadmap.md) | What is being built next |
| [AGENTS.md](AGENTS.md) | Rules for coding agents working on this repo |

## Licence

[MIT](LICENSE)
