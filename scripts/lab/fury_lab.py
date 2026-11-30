#!/usr/bin/env python3
"""Test DEV → reko-3 HTTPS/Traefik → SIMULATED gateway, without hardware.

just dev fury lab up      build, configure ONLY the dev server's webhook, send a heartbeat
just dev fury lab relay   optional bridge when the Mac stops the dev server reaching the LAN
just dev fury lab test    send a heartbeat from the dev server to the container
just dev fury lab state   show the lights received (authenticated GET, tokens not printed)
just dev fury lab logs    follow the receiver's events
just dev fury lab status  container status
just dev fury lab stop    tear down only this lab and disconnect the dev server's webhook

Never accepts a Bubble origin other than loopback. Uses the existing DEV
credentials from .env and stores only lab secrets in docker/fury-lab/.env
(gitignored, mode 600). Changes no DNS, certificates or other routers.
"""
import json
import os
from pathlib import Path
import secrets
import shlex
import subprocess
import sys
import time
import urllib.error
import urllib.parse
import urllib.request

ROOT = Path(__file__).resolve().parents[2]
LAB = ROOT / "docker/fury-lab"
ENV = LAB / ".env"
URL = "https://fury-gateway.cubytest.space"
HOOK = URL + "/fury"
RELAY = "http://127.0.0.1:18787/fury"
SESSION = "bubble-work-fury-lab"
DOCKER = ["docker", "--context", "reko-3", "compose", "-f", str(LAB / "compose.yaml")]
TOKEN = ""
API = "http://" + os.environ.get("BUBBLE_HTTP", "127.0.0.1:8090").replace("0.0.0.0", "127.0.0.1")


def request(url, method="GET", body=None, token=""):
    data = json.dumps(body).encode() if body is not None else None
    req = urllib.request.Request(url, data=data, method=method, headers={"Content-Type": "application/json"})
    if token:
        req.add_header("Authorization", token)
    with urllib.request.urlopen(req, timeout=30) as response:
        data = response.read()
        return json.loads(data) if data else {}


def api(path, method="GET", body=None):
    return request(API + path, method, body, TOKEN)


def login():
    global TOKEN
    if urllib.parse.urlparse(API).hostname not in ("localhost", "127.0.0.1", "::1"):
        sys.exit("fury lab: it can only connect to the local development Bubble")
    email = os.environ.get("BUBBLE_DEV_SUPERUSER_EMAIL", "")
    password = os.environ.get("BUBBLE_DEV_SUPERUSER_PASSWORD", "")
    if not email or not password:
        sys.exit("fury lab: the DEV credentials are missing from .env")
    auth = api("/api/collections/users/auth-with-password", "POST", {"identity": email, "password": password})
    if auth["record"].get("role") != "lead":
        sys.exit("fury lab: the DEV person in .env must be a global lead")
    TOKEN = auth["token"]


def compose(*args):
    subprocess.run(DOCKER + list(args), cwd=ROOT, check=True)


def env():
    if not ENV.exists():
        sys.exit("fury lab: run `just dev fury lab up` first")
    return dict(line.split("=", 1) for line in ENV.read_text().splitlines() if "=" in line)


def gateway(path, token=""):
    # The system curl can reach the LAN on this Mac; Python may lack local
    # network permission. No -k: certificate and hostname are checked.
    # The secret header goes through stdin, never argv or the console.
    config = "url = " + json.dumps(URL + path) + "\n"
    if token:
        config += "header = " + json.dumps("Authorization: Bearer " + token) + "\n"
    result = subprocess.run(
        ["curl", "--silent", "--show-error", "--fail", "--connect-timeout", "5",
         "--max-time", "15", "--config", "-"],
        input=config, text=True, stdout=subprocess.PIPE, check=True)
    return json.loads(result.stdout)


def state():
    result = gateway("/state", token=env()["BUBBLE_FURY_VIEW_TOKEN"])
    print("SIMULATED gateway · " + URL)
    print("No radio or watchdog; these are the last lights received, not connected hardware.")
    for light in result["lights"]:
        lamp = {"green": "🟢", "yellow": "🟡", "red": "🔴"}[light["color"]]
        blink = " (blink)" if light["blink"] else ""
        print(f"{lamp} {light['mood']:<9} {light['name']}{blink} · {light['type']} · {light['at']}")
    print(f"{len(result['lights'])} people")


def heartbeat():
    login()
    if api("/api/fury/hook")["url"] not in (HOOK, RELAY):
        sys.exit("fury lab: the dev webhook does not point at the lab; use `just dev fury lab up`")
    result = api("/api/fury/hook/test", "POST", {})
    print(result["status"])
    if result["failed"] or not result["sent"]:
        sys.exit("fury lab: the heartbeat failed or sent no people")


def main():
    action = sys.argv[1] if len(sys.argv) == 2 else ""
    if action == "up":
        login()
        previous = api("/api/fury/hook")
        if previous["url"] not in ("", HOOK, RELAY):
            sys.exit("fury lab: dev already has another receiver; not overwriting it")
        if not ENV.exists():
            fresh = api("/api/fury/hook", "POST", {"rotate": True})["secret"]
            content = f"BUBBLE_FURY_SECRET={fresh}\nBUBBLE_FURY_VIEW_TOKEN={secrets.token_hex(24)}\n"
            fd = os.open(ENV, os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600)
            with os.fdopen(fd, "w") as file:
                file.write(content)
        compose("up", "-d", "--build", "--wait", "--wait-timeout", "60")
        for attempt in range(30):
            try:
                health = gateway("/health")
                if health.get("mode") == "simulated-gateway":
                    break
            except (OSError, ValueError, subprocess.CalledProcessError):
                pass
            time.sleep(1)
        else:
            sys.exit("fury lab: no answer over HTTPS; check `just dev fury lab logs`")
        # Keep the optional bridge if it was already chosen for this Mac.
        api("/api/fury/hook", "POST", {"url": previous["url"] or HOOK})
        heartbeat()
        state()
    elif action == "relay":
        login()
        if api("/api/fury/hook")["url"] not in ("", HOOK, RELAY):
            sys.exit("fury lab: dev has another receiver; not overwriting it")
        env()  # requires a deployed lab
        exists = subprocess.run(["tmux", "has-session", "-t", SESSION], stderr=subprocess.DEVNULL).returncode == 0
        if not exists:
            command = shlex.join([sys.executable, "-u", str(ROOT / "scripts/lab/fury_lab_relay.py")])
            subprocess.run(["tmux", "new-session", "-d", "-s", SESSION, "-n", "relay", "-c", str(ROOT), command], check=True)
            subprocess.run(["tmux", "set-option", "-t", SESSION, "@owner", "agent"], check=True)
            subprocess.run(["tmux", "set-option", "-t", SESSION, "@purpose", "Temporary bridge from dev to the reko-3 HTTPS gateway"], check=True)
            time.sleep(0.5)
        api("/api/fury/hook", "POST", {"url": RELAY})
        print("Temporary bridge: Bubble DEV → localhost → curl → HTTPS gateway; body and signature intact.")
        heartbeat()
        state()
    elif action == "test":
        heartbeat()
        state()
    elif action == "state":
        state()
    elif action == "status":
        compose("ps")
    elif action == "logs":
        compose("logs", "--tail", "30", "-f")
    elif action == "stop":
        # Disconnect the sender before removing the receiver; never another target.
        try:
            login()
            if api("/api/fury/hook")["url"] in (HOOK, RELAY):
                api("/api/fury/hook", "POST", {"url": ""})
        except urllib.error.URLError:
            print("Dev unavailable; when it is back, disconnect its webhook if it still points at the lab.")
        compose("down")
        pane = subprocess.run(["tmux", "display-message", "-p", "-t", SESSION,
                               "#{session_attached} #{@owner}"], capture_output=True, text=True)
        if pane.returncode == 0 and pane.stdout.strip() == "0 agent":
            subprocess.run(["tmux", "kill-session", "-t", SESSION], check=True)
        elif pane.returncode == 0:
            print("Bridge attached or not ours: session not closed: " + SESSION)
    else:
        sys.exit("usage: just dev fury lab up|relay|test|state|logs|status|stop")


if __name__ == "__main__":
    try:
        main()
    except (urllib.error.URLError, ValueError, subprocess.CalledProcessError) as error:
        sys.exit(f"fury lab: {error}")
