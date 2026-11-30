# Self-hosting

An instance is one process and two directories: the PocketBase database
(`pb_data`) and one git repository per workspace (`repos`). Back them up and
restore them **together**.

Three ways to run it: Docker (recommended), the bare binary under systemd, or
Coolify.

## Docker

```sh
mkdir bubble && cd bubble
curl -fLO https://raw.githubusercontent.com/AngelMaldonado/bubble-work/main/docker/compose.yml
docker compose up -d
```

Optional `.env` beside `compose.yml`:

| Variable | Default | Meaning |
|---|---|---|
| `BUBBLE_CHANNEL` | `stable` | Image tag to follow. A version (`v1.6.3`) pins the instance. |
| `BUBBLE_PORT` | `8090` | Port on `127.0.0.1` for your proxy to forward to |

Images are published to `ghcr.io/angelmaldonado/bubble-work` (`:stable` and
`:vX.Y.Z`, amd64 and arm64). State is the `bubble-data` volume, mounted at
`/data`.

## Binary and systemd

```sh
sudo useradd --system --home /var/lib/bubble --create-home bubble
curl -fLO https://github.com/AngelMaldonado/bubble-work/releases/latest/download/bubble-linux-amd64
curl -fLO https://github.com/AngelMaldonado/bubble-work/releases/latest/download/SHA256SUMS
sha256sum --check --ignore-missing SHA256SUMS     # before you run it
sudo install -m 755 bubble-linux-amd64 /usr/local/bin/bubble
```

`git` must be installed: the server writes each workspace with the real `git`.

`/etc/systemd/system/bubble.service`:

```ini
[Unit]
Description=Bubble Work
After=network-online.target
Wants=network-online.target

[Service]
User=bubble
Group=bubble
WorkingDirectory=/var/lib/bubble
Environment=BUBBLE_REPOS=/var/lib/bubble/repos
ExecStart=/usr/local/bin/bubble boot --http 127.0.0.1:8090 --dir /var/lib/bubble/pb_data
Restart=on-failure
RestartSec=5
ProtectSystem=strict
ProtectHome=true
PrivateTmp=true
NoNewPrivileges=true
ReadWritePaths=/var/lib/bubble

[Install]
WantedBy=multi-user.target
```

```sh
sudo systemctl enable --now bubble
```

Both paths are explicit on purpose: without them the binary creates `pb_data/`
and `repos/` in its working directory, and a start from somewhere else looks
like an empty instance.

## Coolify

1. **New resource → Docker Compose Empty**, and paste
   [`docker/compose.coolify.yaml`](../docker/compose.coolify.yaml). Rename the
   project, container and volume for your instance.
2. **Domain** on the `bubble` service: `https://<host>:8090`. The `:8090` tells
   Coolify which container port to route to; the public port stays 443.
3. **Storage:** check that the volume mounted at `/data` is a named volume, not
   an ephemeral directory.
4. **Deploy.** The health check (`/api/version`) has a 90 s grace period.
5. Create the accounts from the service's **Terminal** (below, without
   `docker compose exec bubble`).

## After installing

**Two accounts.** A superuser operates the box (dashboard, collections, rules);
a person signs in to the app. With only the first, the app's login rejects you.

```sh
docker compose exec bubble bubble superuser upsert you@example.com '<password>' --dir /data/pb_data
docker compose exec bubble bubble person you@example.com '<password>' lead --dir /data/pb_data
# binary: sudo -u bubble bubble … --dir /var/lib/bubble/pb_data
```

`lead` is a **global lead** (people, tokens, prompts, settings, inventory);
`member` is the default for everyone else. The same email can exist as both.

**A TLS proxy.** The server listens on loopback. Agent tokens travel in a
header, so without TLS they travel in clear. MCP and realtime use long-lived
connections; the proxy must not cut them.

**PocketBase settings** at `https://<host>/_/` → Settings:

- *Application URL*: `https://<host>`.
- *User IP proxy headers*: `X-Forwarded-For`. Without it, rate limits see the
  proxy's IP and one person's wrong password locks out everyone.

**The dashboard at `/_/`** is full read/write access to the database, on the
same origin as the app. Prefer blocking it at the proxy and reaching it through
a tunnel:

```sh
ssh -L 8090:127.0.0.1:8090 you@server     # then open http://127.0.0.1:8090/_/
```

**Check:** `/api/version` answers with `"boot": true`; you can sign in as the
person; an agent can list tools on `/mcp`.

## Updates

Updates are opt-in; nothing pulls on a timer.

- **In-app button** (global lead, on the version label). Downloads the release
  binary, checks its SHA256, copies the database to
  `pb_data/backups/antes-de-<tag>.zip` and restarts the server process without
  recreating the container.
- **Pull a newer image** (`docker compose pull && docker compose up -d`, or
  Coolify's redeploy). `boot` sees an image carrying a newer version than the
  volume's, copies the database and adopts it.

The newer version wins either way. If a version never answers, `boot` goes back
to the last good one and records the failure in `bin/failed`, so a restart does
not retry it.

Migrations run on start and are one-way. A rollback restores the binary, not
the schema; the pre-update copy is the way back.

## Backups

No backup is scheduled by the binary. Copy the whole volume (or `pb_data` and
`repos` together) with the server stopped. The pre-update `antes-de-<tag>.zip`
copies cover `pb_data` only, not the repositories or the WhatsApp session.

## Devices (the ESP collector)

A person's collector beeps when their Report waits for answers. It talks to a
broker inside the server (MQTT over TLS, never plain), which is off until you
set:

| Variable | What |
|---|---|
| `BUBBLE_MQTT_ADDR` | where it listens, e.g. `:8883`; publish that port to the network the devices are on |
| `BUBBLE_MQTT_HOST` | the address devices dial (a name the certificate covers); default: the first LAN address |
| `BUBBLE_MQTT_CERT`, `BUBBLE_MQTT_KEY` | the certificate it serves (PEM), e.g. the instance's own |
| `BUBBLE_MQTT_CA` | a CA file to hand devices when the certificate is not a public one |
| `BUBBLE_MQTT_SELFSIGNED=1` | instead of a certificate: a CA of its own, made once in `pb_data/mqtt/` (a LAN instance) |

With Docker, add the devices file, which turns the broker on and publishes
the port (`BUBBLE_MQTT_PORT`, 8883 by default):

```sh
docker compose -f docker/compose.yml -f docker/compose.devices.yml up -d
```

Each device logs in with its own id and secret (only the hash is kept) and
reads and writes only its own topics (`bw/<id>/…`). People claim theirs in
**Settings → Devices**, over USB from Chrome or Edge.

## Instance settings

Everything else is configured in the app by a global lead under **Ajustes**:
the instance language (English or Spanish; each person may pick their own),
teams and people, tokens, AI provider (an OpenAI-compatible proxy for Grill Me),
WhatsApp channels per team, webhooks, buoyancy (`cycle_hours`), fury rules and
feature switches.
