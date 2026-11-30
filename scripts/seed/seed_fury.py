#!/usr/bin/env python3
"""Threads and bubbles at every AI fury level, to see how it looks.

    just dev seed fury

A project «Demo Furia» in the team «Demo Producto», and it TURNS ON fury in
dev (`features.fury`). With the default rules it leaves:

  🔥 Unleashed  «Pago a proveedores»      P1, overdue by 14 days
  😡 Furious    «Conciliación bancaria»   P2, overdue by 2 days
  😤 Irritated  «Alta de clientes»        P1 with no assignees
  😌 Zen        «Reporte mensual»         P3 overdue: not high priority
  bubble «Lanzamiento» (high impact and urgency, overdue by 3 days): 😡
      and it also takes the 🔥 of its thread
  bubble «Sin responsable» (high impact and urgency, nobody in charge, no
      threads): 😡 — empty and ownerless, heat puts it in the grave, so it
      triggers both "no owners" and "forgotten"

Only the rules that depend on data (priority, due date, assignees):
"forgotten" and "inflated bubble" need time to pass, and like the other seeds
this one does not fake dates, so as not to lie to the board.

Due dates are set relative to TODAY on every run: it is idempotent and leaves
the levels as described above. Writes through the dev API as the lead person
from .env; refuses to run against anything but localhost.
"""
import json
import os
import sys
import urllib.error
import urllib.parse
import urllib.request
from datetime import datetime, timedelta, timezone

HTTP = os.environ.get("BUBBLE_HTTP", "127.0.0.1:8090")
API = "http://" + HTTP.replace("0.0.0.0", "127.0.0.1")
EMAIL = os.environ.get("BUBBLE_DEV_SUPERUSER_EMAIL", "")
PASSWORD = os.environ.get("BUBBLE_DEV_SUPERUSER_PASSWORD", "")
if urllib.parse.urlparse(API).hostname not in ("127.0.0.1", "localhost", "::1"):
    sys.exit(f"seed: local server only, not {API}")
if not EMAIL or not PASSWORD:
    sys.exit("seed: BUBBLE_DEV_SUPERUSER_EMAIL / _PASSWORD missing from .env")

TOKEN = ""


def call(method, path, body=None):
    data = json.dumps(body).encode() if body is not None else None
    req = urllib.request.Request(API + path, data=data, method=method)
    req.add_header("Content-Type", "application/json")
    if TOKEN:
        req.add_header("Authorization", TOKEN)
    try:
        with urllib.request.urlopen(req) as res:
            raw = res.read()
            return json.loads(raw) if raw else {}
    except urllib.error.HTTPError as e:
        raise RuntimeError(f"{method} {path} -> {e.code}: {e.read().decode(errors='replace')[:300]}") from None
    except urllib.error.URLError as e:
        sys.exit(f"seed: {API} does not answer ({e.reason}). Is `just dev` running?")


def find(collection, filt):
    q = urllib.parse.urlencode({"filter": filt, "perPage": 1})
    items = call("GET", f"/api/collections/{collection}/records?{q}").get("items", [])
    return items[0] if items else None


def esc(s):
    return s.replace("\\", "\\\\").replace('"', '\\"')


def day(offset):
    d = datetime.now(timezone.utc).date() + timedelta(days=offset)
    return f"{d.isoformat()} 00:00:00.000Z"


def upsert(collection, filt, create, update):
    """Create if missing; if it exists, bring `update` to what it should be."""
    got = find(collection, filt)
    if not got:
        return call("POST", f"/api/collections/{collection}/records", {**create, **update}), True
    if any(str(got.get(k) or "") != str(v or "") for k, v in update.items() if not isinstance(v, list)) or \
            any(sorted(got.get(k) or []) != sorted(v) for k, v in update.items() if isinstance(v, list)):
        got = call("PATCH", f"/api/collections/{collection}/records/{got['id']}", update)
    return got, False


def main():
    global TOKEN
    auth = call("POST", "/api/collections/users/auth-with-password", {"identity": EMAIL, "password": PASSWORD})
    TOKEN = auth["token"]
    me = auth["record"]
    if me.get("role") != "lead":
        sys.exit("seed: the person in .env must be a global lead")

    teams = {t["name"]: t["id"] for t in call("GET", "/api/teams")["teams"]}
    team = teams.get("Demo Producto") or call("POST", "/api/teams", {"name": "Demo Producto"})["id"]
    ws, _ = upsert("workspaces", 'slug = "demo-furia"', {"slug": "demo-furia", "team": team}, {"name": "Demo Furia"})

    def bubble(name, update):
        b, _ = upsert("bubbles", f'workspace = "{ws["id"]}" && name = "{esc(name)}"',
                      {"workspace": ws["id"], "name": name}, update)
        return b["id"]

    launch = bubble("Lanzamiento", {"outcome": "El producto está en manos de los primeros clientes.",
                                    "impact": "high", "urgency": "high", "owners": [me["id"]], "due_date": day(-3)})
    bubble("Sin responsable", {"outcome": "Alguien responde por esto.",
                               "impact": "high", "urgency": "high", "owners": [], "due_date": ""})

    def thread(name, update):
        t, _ = upsert("threads", f'workspace = "{ws["id"]}" && name = "{esc(name)}"',
                      {"workspace": ws["id"], "name": name}, update)
        return t["id"]

    thread("Pago a proveedores", {"bubble": launch, "priority": "P1", "due_date": day(-14), "assignees": [me["id"]]})
    thread("Conciliación bancaria", {"bubble": launch, "priority": "P2", "due_date": day(-2), "assignees": [me["id"]]})
    thread("Alta de clientes", {"bubble": launch, "priority": "P1", "due_date": "", "assignees": []})
    thread("Reporte mensual", {"bubble": launch, "priority": "P3", "due_date": day(-5), "assignees": [me["id"]]})

    feats = call("GET", "/api/collections/features/records?perPage=1")["items"][0]
    if not feats.get("fury"):
        call("PATCH", f"/api/collections/features/records/{feats['id']}", {"fury": True})

    board = call("GET", f"/api/workspaces/{ws['id']}/board")
    names = {0: "😌", 1: "😤", 2: "😡", 3: "🔥"}
    rows = [(x.get("fury") or {}).get("level", 0) for x in board["bubbles"] + board["threads"]]
    print("seed fury: «Demo Furia» con", ", ".join(f"{rows.count(n)} {names[n]}" for n in (3, 2, 1, 0)),
          "· fury turned on in dev")


main()
