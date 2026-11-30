#!/usr/bin/env python3
"""LAB-ONLY bridge: localhost → system curl → HTTPS on reko-3.

Python/Go on this Mac cannot reach the LAN (errno 65), though curl can. It
touches no permissions, changes no contract and never signs on Bubble's behalf:
it passes the same bytes and the same signature to the gateway, which verifies
it. It is not a generic proxy. The real office gateway does not need it.
"""
from http.server import BaseHTTPRequestHandler, HTTPServer
import subprocess

URL = "https://fury-gateway.cubytest.space/fury"


class Relay(BaseHTTPRequestHandler):
    def do_POST(self):
        if self.path != "/fury":
            self.send_error(404)
            return
        try:
            length = int(self.headers.get("Content-Length", "0"))
        except ValueError:
            self.send_error(400)
            return
        if not 0 < length <= 65536:
            self.send_error(413)
            return
        self.connection.settimeout(5)
        body = self.rfile.read(length)
        # No secrets in argv: the signature is the notification's, not the HMAC key.
        command = ["curl", "--silent", "--show-error", "--connect-timeout", "2", "--max-time", "4",
                   "--output", "/dev/null", "--write-out", "%{http_code}", "--request", "POST",
                   "--header", "Content-Type: application/json", "--header",
                   "X-Bubble-Signature: " + self.headers.get("X-Bubble-Signature", ""),
                   "--header", "X-Bubble-Event: " + self.headers.get("X-Bubble-Event", ""),
                   "--data-binary", "@-", URL]
        try:
            result = subprocess.run(command, input=body, stdout=subprocess.PIPE, timeout=5)
            status = int(result.stdout) if result.returncode == 0 else 502
        except (subprocess.TimeoutExpired, ValueError):
            status = 502
        self.send_response(status)
        self.send_header("Content-Length", "0")
        self.end_headers()
        print(f"relay → gateway HTTPS: {status}", flush=True)

    def log_message(self, *args):
        pass


if __name__ == "__main__":
    print("Temporary lab bridge: 127.0.0.1:18787 → HTTPS gateway (same signature)", flush=True)
    HTTPServer(("127.0.0.1", 18787), Relay).serve_forever()
