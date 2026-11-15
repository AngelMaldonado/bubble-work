#!/usr/bin/env python3
"""The 2.0 features with data in them: states, cycles, templates and the rest.

    just dev seed flow

A team «Demo Flow» with two-week cycles (one week of cooldown), Code switched
on and three thread
templates (Feature is the default, Bug, Spike). The person from .env gets
every view in their sidebar, unless they already chose. In it, a project «Demo Flow: Checkout» with:

  - two objectives on the roadmap, and bubbles filed under them (one closed);
  - threads started from the templates in every state group: to do,
    committed, in progress, in review, done and cancelled, so the flow log and
    the /flow view have moves to show; priorities, assignees and due dates;
  - a blocking relation, sequence steps, comments, evidence links, a linked
    repository (no webhook);
  - ideas in the inbox (one already triaged into a thread), an inventory with
    two groups, and notes in My space.

The moves all happen now: earlier cycles stay empty, because faking dates
would lie to the board. Writes like an agent, over MCP and REST, as the lead
person from .env. Localhost only. If the project already exists it stops
there: `just reset dummy` is the way to get it fresh.
"""
import json
import os
import re
import sys
import urllib.error
import urllib.parse
import urllib.request
from datetime import date, timedelta

HTTP = os.environ.get("BUBBLE_HTTP", "127.0.0.1:8090")
API = "http://" + HTTP.replace("0.0.0.0", "127.0.0.1")
EMAIL = os.environ.get("BUBBLE_DEV_SUPERUSER_EMAIL", "")
PASSWORD = os.environ.get("BUBBLE_DEV_SUPERUSER_PASSWORD", "")
if urllib.parse.urlparse(API).hostname not in ("127.0.0.1", "localhost", "::1"):
    sys.exit(f"seed: local server only, not {API}")
if not EMAIL or not PASSWORD:
    sys.exit("seed: BUBBLE_DEV_SUPERUSER_EMAIL / _PASSWORD missing from .env")

TEAM = "Demo Flow"
PROJECT = "Demo Flow: Checkout"
SLUG = "demo-flow"
TOKEN = ""


def call(method, path, body=None, accept="application/json"):
    data = json.dumps(body).encode() if body is not None else None
    req = urllib.request.Request(API + path, data=data, method=method)
    req.add_header("Content-Type", "application/json")
    req.add_header("Accept", accept)
    req.add_header("X-Bubble-Lang", "en")
    if TOKEN:
        req.add_header("Authorization", TOKEN)
    try:
        with urllib.request.urlopen(req) as res:
            return res.read().decode()
    except urllib.error.HTTPError as e:
        raise RuntimeError(f"{method} {path} -> {e.code}: {e.read().decode(errors='replace')[:300]}") from None
    except urllib.error.URLError as e:
        sys.exit(f"seed: {API} does not answer ({e.reason}). Is `just dev` running?")


def rest(method, path, body=None):
    raw = call(method, path, body)
    return json.loads(raw) if raw else {}


def tool(name, args):
    raw = call("POST", "/mcp", {"jsonrpc": "2.0", "id": 1, "method": "tools/call",
                                "params": {"name": name, "arguments": args}},
               accept="application/json, text/event-stream")
    d = json.loads((re.findall(r"^data: (.*)$", raw, re.M) or [raw])[-1])
    if d.get("error"):
        raise RuntimeError(f"{name}: {d['error']}")
    r = d.get("result") or {}
    text = (r.get("content") or [{}])[0].get("text", "")
    if r.get("isError"):
        raise RuntimeError(f"{name}: {text[:300]}")
    try:
        return json.loads(text)
    except json.JSONDecodeError:
        return json.loads(text.split("\n#", 1)[0]) if text.startswith("{") else text


def day(offset):
    return (date.today() + timedelta(days=offset)).isoformat()


TEMPLATES = [
    ("Feature", True, "# {{name}}\n\n## Why\n\n\n## Definition of Done\n\n- [ ] works on mobile and desktop\n- [ ] covered by a test\n- [ ] released behind no flag\n\n## Logbook\n\n"),
    ("Bug", False, "# {{name}}\n\n## What happens\n\n\n## What should happen\n\n\n## Definition of Done\n\n- [ ] reproduced in a test\n- [ ] fixed\n\n## Logbook\n\n"),
    ("Spike", False, "# {{name}}\n\n## Question\n\n\n## Time box\n\nTwo days.\n\n## Findings\n\n"),
]

# name, bubble key, template, state group, priority, due offset (days)
THREADS = [
    ("Address form with autocomplete", "checkout", "Feature", "started", "P2", 5),
    ("Order summary sidebar", "checkout", "Feature", "review", "P2", 3),
    ("Guest checkout", "checkout", "Feature", "committed", "P1", 10),
    ("Totals off by one cent with discounts", "checkout", "Bug", "completed", "P1", None),
    ("Apple Pay button", "checkout", "Feature", "backlog", "P3", None),
    ("Coupon stacking", "checkout", "Feature", "cancelled", "P4", None),
    ("Compare provider fees", "payments", "Spike", "completed", "P2", None),
    ("Retry failed card charges", "payments", "Feature", "committed", "P2", 14),
    ("Check webhook signatures", "payments", "Bug", "started", "P1", 2),
    ("Help center search", "support", "Feature", "backlog", "P3", None),
    ("Canned answers for refunds", "support", "Feature", "started", "P3", 7),
    ("Upgrade the runtime", None, "Spike", "backlog", None, None),
]


def main():
    global TOKEN
    auth = rest("POST", "/api/collections/users/auth-with-password", {"identity": EMAIL, "password": PASSWORD})
    TOKEN, me = auth["token"], auth["record"]["id"]

    teams = {t["name"]: t["id"] for t in rest("GET", "/api/teams")["teams"]}
    team = teams.get(TEAM) or rest("POST", "/api/teams", {"name": TEAM})["id"]
    rest("POST", f"/api/teams/{team}/features", {"key": "code", "value": "on"})
    monday = date.today() - timedelta(days=date.today().weekday())
    rest("PATCH", f"/api/teams/{team}", {"cycle_weeks": 2, "cooldown_weeks": 1, "cycle_start": (monday - timedelta(weeks=6)).isoformat()})
    # Views are opt-in per person: show them all to the demo's person, once.
    prefs = rest("GET", "/api/collections/prefs/records?perPage=1")["items"]
    value = (prefs[0].get("value") or {}) if prefs else {}
    if "sidebar" not in value:
        value["sidebar"] = ["planner", "space", "sequence", "roadmap", "flow", "inventory"]
        if prefs:
            rest("PATCH", f"/api/collections/prefs/records/{prefs[0]['id']}", {"value": value})
        else:
            rest("POST", "/api/collections/prefs/records", {"user": me, "value": value})

    have = {t["name"] for t in rest("GET", f"/api/teams/{team}/templates")["templates"]}
    for name, default, body in TEMPLATES:
        if name not in have:
            rest("POST", f"/api/teams/{team}/templates", {"name": name, "body": body, "is_default": default})

    if any(p.get("slug") == SLUG for p in tool("project_list", {}) or []):
        print(f"seed flow: «{PROJECT}» already exists; `just reset dummy` starts it fresh")
        return
    project = tool("project_create", {"team": TEAM, "name": PROJECT, "slug": SLUG})["id"]

    # A cancelled state: the founding ones stop at done.
    rest("POST", "/api/collections/states/records",
         {"workspace": project, "name": "Cancelled", "group": "cancelled", "position": 6})

    goal = tool("objective_create", {"team": TEAM, "name": "Self-serve checkout", "due_date": day(60),
                                     "outcome": "A first-time buyer pays without talking to anyone."})["id"]
    calm = tool("objective_create", {"team": TEAM, "name": "Fewer support tickets", "due_date": day(90),
                                     "outcome": "Tickets per order halve."})["id"]

    bubbles = {}
    for key, name, outcome, objective, impact, urgency, due in [
        ("checkout", "One-page checkout", "Checkout fits on one page on a phone.", goal, "high", "mid", day(21)),
        ("payments", "Payment providers", "Cards and wallets work through one provider.", goal, "high", "high", day(14)),
        ("support", "Support deflection", "Buyers find answers before they write.", calm, "mid", "low", None),
        ("cart", "Old cart cleanup", "The legacy cart is gone.", None, "low", "low", None),
    ]:
        b = tool("bubble_create", {"project": SLUG, "name": name, "outcome": outcome})["id"]
        upd = {"bubble": b, "owners": [me], "impact": impact, "urgency": urgency}
        if objective:
            upd["objective"] = objective
        if due:
            upd["due"] = due
        tool("bubble_update", upd)
        bubbles[key] = b
    tool("bubble_close", {"bubble": bubbles["cart"], "closure": "Removed with the one-page checkout prototype."})

    threads = {}
    for name, bkey, template, group, prio, due in THREADS:
        args = {"project": SLUG, "name": name, "template": template}
        if bkey:
            args["bubble"] = bubbles[bkey]
        th = tool("thread_create", args)["id"]
        threads[name] = th
        upd = {"thread": th, "assignees": [me]}
        if prio:
            upd["priority"] = prio
        if due is not None:
            upd["due"] = day(due)
        if group == "cancelled":
            upd["state"] = "Cancelled"
        elif group != "backlog":
            upd["state"] = group
        tool("thread_update", upd)

    tool("thread_relate", {"thread": threads["Check webhook signatures"],
                           "related": threads["Retry failed card charges"], "type": "blocking"})
    for name, step in [("Address form with autocomplete", 10), ("Order summary sidebar", 10),
                       ("Guest checkout", 20), ("Apple Pay button", 30)]:
        tool("sequence_set", {"thread": threads[name], "sequence": step})

    tool("evidence_add", {"thread": threads["Order summary sidebar"],
                          "url": "https://github.com/example/checkout-web/pull/42", "title": "PR #42 Order summary sidebar"})
    tool("evidence_add", {"thread": threads["Totals off by one cent with discounts"],
                          "url": "https://github.com/example/checkout-web/commit/9f1c2ab", "title": "9f1c2ab Round once, at the end"})
    tool("comment_create", {"thread": threads["Order summary sidebar"], "body": "Looks good on mobile; can we keep the totals sticky?"})
    tool("comment_create", {"thread": threads["Guest checkout"], "body": "Legal wants the email optional. Checking with them this week."})
    th = threads["Address form with autocomplete"]
    doc = rest("GET", f"/api/threads/{th}/document")
    body = doc["content"].replace("## Why\n\n", "## Why\n\nHalf the abandoned carts stop at the address.\n", 1)
    body = body.replace("## Logbook\n\n", f"## Logbook\n\n- {day(0)}: the provider's API answers in 80 ms; good enough.\n", 1)
    body = body.replace("- [ ] works on mobile and desktop", "- [x] works on mobile and desktop", 1)
    rest("PATCH", f"/api/threads/{th}/document", {"base": doc["hash"], "content": body})

    tool("repo_link", {"project": SLUG, "url": "https://github.com/example/checkout-web", "name": "checkout-web"})

    tool("inbox_capture", {"team": TEAM, "note": "Show delivery dates before payment", "body": "Three buyers asked for it this week."})
    tool("inbox_capture", {"team": TEAM, "note": "Dark mode for the receipt email"})
    idea = tool("inbox_capture", {"team": TEAM, "note": "Saved cards for returning buyers"})["id"]
    tool("inbox_triage", {"idea": idea, "thread": threads["Retry failed card charges"]})

    pay = tool("inventory_group_create", {"name": "Payments", "note": "Providers and their dashboards"})["id"]
    host = tool("inventory_group_create", {"name": "Hosting"})["id"]
    tool("inventory_item_create", {"group": pay, "name": "Card provider (sandbox)", "provider": "Example Pay",
                                   "url": "https://dashboard.example.com", "cost": "0 USD/month"})
    tool("inventory_item_create", {"group": host, "name": "Checkout web", "provider": "Example Cloud",
                                   "url": "https://cloud.example.com", "renews_at": day(45), "cost": "20 USD/month"})

    for i, (title, body) in enumerate([
        ("Today", "- review PR #42\n- call legal about guest emails"),
        ("Checkout ideas", "Sticky totals? One-tap wallets first?"),
        ("Questions for the team", "Who owns the receipt emails?"),
    ]):
        tool("space_note_create", {"title": title, "body": body, "project": SLUG, "x": 40 + i * 280, "y": 40})

    print(f"seed flow: team «{TEAM}», project «{PROJECT}»: {len(bubbles)} bubbles, {len(threads)} threads")


if __name__ == "__main__":
    main()
