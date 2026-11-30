#!/usr/bin/env python3
"""A fake OpenAI-compatible proxy for the Grill Me live suite.

Stands in for CLI Proxy API: `GET /v1/models` and `POST /v1/chat/completions`
with the key `test-key`. Its "model" is a fixed script, to test the server's
loop without a real AI:

  1. to a message from the person it replies by calling `project_list`;
     if the message says «pregunta», it calls `ask_user` (and the turn ends);
     if it says «diagrama», it replies with a mermaid and a question carrying another;
     if it says «proyecto nuevo», it proposes a project with its README and a box in it;
     if it starts with «especificacion <project>», it proposes a wiki page in that project;
  2. given the project list, it proposes a box in the first one (`plan_propose`);
  3. once the proposal is saved, it replies «Vi: <slugs>» — the projects the
     tool let it see, which proves the AI reads AS the person.

Each request appends a JSONL line to `--log`: the tools it was offered.
"""
import argparse
import json
from http.server import BaseHTTPRequestHandler, HTTPServer

LOG = ""


# A plan with several areas and steps, to exercise the map (lanes × steps).
MAP = {"summary": "**Acordado:** un piloto en un restaurante; fuera: cobros e inventario.", "boxes": [
    {"key": "flujo", "title": "Flujo y validación", "project": {"name": "Comandas"}, "impact": "high", "urgency": "high",
     "why": "Sin validar el recorrido no sabemos qué construir.",
     "items": [{"key": "flujo-1", "title": "Validar el recorrido del pedido con mesero y cocina",
                "next": "Recorrer un servicio con un mesero", "steps": ["a", "b", "c"], "step": 1}]},
    {"key": "captura", "title": "Captura y cocina", "project": {"name": "Comandas"}, "impact": "high", "urgency": "mid",
     "items": [{"key": "cap-1", "title": "Construir la captura de comandas", "next": "Definir los datos del pedido", "step": 2},
               {"key": "cap-2", "title": "Pantalla de cocina", "next": "Conectar a las comandas guardadas", "step": 3, "priority": "P1"}]},
    {"key": "piloto", "title": "Piloto en restaurante", "project": {"name": "Comandas"}, "impact": "mid", "urgency": "mid",
     "items": [{"key": "pil-1", "title": "Preparar el piloto", "next": "Elegir el turno", "step": 2},
               {"key": "pil-2", "title": "Ejecutar el piloto y medir errores", "step": 4},
               {"key": "pil-3", "title": "Ideas para después"}]}]}


def call(name, args, n):
    return {"id": f"{name}-{n}", "type": "function",
            "function": {"name": name, "arguments": json.dumps(args)}}


def text_of(msg):
    """The text of a message: a string, or the text parts of a list."""
    c = msg.get("content") or ""
    if isinstance(c, list):
        return "\n".join(p.get("text", "") for p in c if p.get("type") == "text")
    return c


def has_image(msg):
    c = msg.get("content")
    return isinstance(c, list) and any(p.get("type") == "image_url" and
                                       p["image_url"]["url"].startswith("data:image/") for p in c)


DIAGRAM_MSG = ("Así entiendo el árbol hasta ahora:\n\n```mermaid\nmindmap\n  root((Comandas))\n"
               "    Captura\n      resuelto\n    Cocina\n      frontera\n```\n")
DIAGRAM_BODY = ("El flujo que propongo:\n\n```mermaid\nsequenceDiagram\n    participant mesa as Mesero\n"
                "    participant caja as Caja\n    participant coc as Cocina\n    mesa->>caja: cobra\n"
                "    caja-->>coc: manda la comanda\n```\n")


PROJ = {"summary": "Un proyecto aparte para comandas.",
        "projects": [{"key": "comandas", "name": "Comandas de prueba", "why": "tomar pedidos sin papel",
                      "readme": "# Comandas de prueba\n\n## Para qué\n\nTomar pedidos sin papel.\n"}],
        "boxes": [{"key": "cap", "title": "Captura", "project": {"key": "comandas"}, "impact": "high", "urgency": "high",
                   "items": [{"key": "cap-1", "title": "Pantalla de captura", "next": "dibujarla"}]}]}

SPEC_DOC = "# Especificación de prueba\n\n## Objetivo\n\nVender sin papel.\n"

SPEC_MD = "## Problema\n\nAlgo pasa.\n\n## Pasos\n\n- [ ] uno\n"


TOPICS = ["export", "login", "factura"]


def topic(text):
    low = (text or "").lower()
    return next((t for t in TOPICS if t in low), "otro")


def dumper(body):
    """The Dumper forces `label_item` (a neighbour of the same topic is a
    repeat; else that topic's theme, or a new one) and `reorganize` (nothing)."""
    forced = (body.get("tool_choice") or {}).get("function", {}).get("name")
    if forced == "reorganize":
        return {"content": "", "tool_calls": [{"id": "r1", "type": "function",
                "function": {"name": "reorganize", "arguments": "{}"}}]}
    if forced != "label_item":
        return None
    given = json.loads(body["messages"][-1]["content"])
    k = topic(given["item"]["text"])
    out = {"title": "Sobre " + k, "kind": "bug", "summary": "Algo de " + k + "."}
    same = next((n["id"] for n in given.get("neighbours") or [] if topic(n["title"]) == k), "")
    theme = next((t["id"] for t in given.get("themes") or [] if t["label"] == k), "")
    if same:
        out["same_as"] = same
    elif theme:
        out["theme"] = theme
    else:
        out["new_theme"] = {"label": k, "summary": "Todo sobre " + k}
    return {"content": "", "tool_calls": [{"id": "l1", "type": "function",
            "function": {"name": "label_item", "arguments": json.dumps(out)}}]}


def embed(body):
    """One direction per topic."""
    vecs = {"export": [1, 0, 0, 0], "login": [0, 1, 0, 0], "factura": [0, 0, 1, 0]}
    return {"data": [{"index": i, "embedding": vecs.get(topic(t), [0, 0, 0, 1])}
                     for i, t in enumerate(body.get("input") or [])]}


def watcher(body):
    """The Watcher forces its tool: a wrap-up naming everyone it was given and
    the busiest thread, plus a made-up thread the server must drop."""
    forced = (body.get("tool_choice") or {}).get("function", {}).get("name")
    system = body["messages"][0]["content"] if body.get("messages") else ""
    if not forced and isinstance(system, str) and system.startswith(("Eres el Vigilante", "You are the Watcher")):
        # A member's message: it says whether their soul reached the prompt.
        pirate = "capitán pirata" in system or "pirate captain" in system
        return {"content": "Tu resumen del Vigilante." + (" ¡Arrr!" if pirate else "")}
    if forced == "team_assessment":
        # +1 for everyone, on the first thread the wrap-up cited for them; and
        # one with no refs, which the server must drop.
        given = json.loads(body["messages"][-1]["content"])
        factors = [{"person": p["id"], "factor": 1, "reason": "El plan se desvía", "refs": p["refs"][:1]}
                   for p in given["people"] if p["refs"]]
        factors.append({"person": "nadie", "factor": 1, "reason": "inventado", "refs": []})
        args = {"factors": factors, "lead_summary": "Resumen para leads."}
        return {"content": "", "tool_calls": [call("team_assessment", args, 0)]}
    if forced != "team_summary":
        return None
    given = json.loads(body["messages"][-1]["content"])
    refs = [t["ref"] for t in given["threads"]][:1]
    people = [{"person": p["id"], "did": "Movió trabajo", "refs": refs + ["nada#999"],
               "findings": [{"text": "inventado", "refs": ["nada#999"]}]} for p in given["people"]]
    args = {"summary": f"Resumen falso: {len(given['threads'])} hilos.", "people": people}
    return {"content": "", "tool_calls": [call("team_summary", args, 0)]}


def reply(msgs):
    last = msgs[-1]
    n = len(msgs)
    if last["role"] == "user":
        text = text_of(last)
        words = text.split()
        if text.startswith("spec nuevo"):
            return {"content": "", "tool_calls": [call("spec_propose", {
                "project": "alpha", "title": "Spec de prueba", "markdown": SPEC_MD, "summary": "Acordado: **algo**."}, n)]}
        if text.startswith("spec editar"):
            return {"content": "", "tool_calls": [call("spec_propose", {
                "thread": words[2], "edits": [{"old": "## Problema", "new": "## Problema\n\nAgregado por la IA."}]}, n)]}
        if text.startswith("spec reemplazar"):
            return {"content": "", "tool_calls": [call("spec_propose", {"thread": words[2], "markdown": "todo nuevo"}, n)]}
        if text.startswith("spec malo"):
            return {"content": "", "tool_calls": [call("spec_propose", {
                "thread": words[2], "edits": [{"old": "esto no está en el documento", "new": "x"}]}, n)]}
        if text.startswith("especificacion"):
            return {"content": "Escribo la especificación.", "tool_calls": [call("plan_propose", {
                "summary": "La especificación primero.",
                "docs": [{"key": "spec", "title": "Especificación de prueba", "project": {"id": words[1]},
                          "path": "docs/especificacion-grill.md", "markdown": SPEC_DOC}], "boxes": []}, n)]}
        if "proyecto nuevo" in text:
            return {"content": "Esto merece su propio proyecto.", "tool_calls": [call("plan_propose", PROJ, n)]}
        if "mapa" in text:
            return {"content": "Armo un plan por pasos.", "tool_calls": [call("plan_propose", MAP, n)]}
        if "diagrama" in text:
            return {"content": DIAGRAM_MSG, "tool_calls": [call("ask_user", {"questions": [
                {"id": "D1", "title": "¿El cobro va antes de cocina?", "choices": ["Sí, antes", "Después"],
                 "suggested": "Sí, antes", "round": 1, "recommendation": "evita platos sin pagar",
                 "body": DIAGRAM_BODY}]}, n)]}
        if "pregunta" in text:
            return {"content": "", "tool_calls": [call("ask_user", {"questions": [
                {"id": "Q1", "title": "¿Qué va primero?", "choices": ["(a) Infra", "(b) Ventas"],
                 "recommendation": "(a): sin infra no hay ventas", "suggested": "(a) Infra", "round": 1,
                 "body": "Infra desbloquea todo lo demás; ventas puede esperar dos semanas."},
                {"id": "Q2", "title": "¿Quién lo lleva?", "choices": ["Sí, Ana", "Beto", "Los dos"], "round": 1,
                 "recommendation": "Ana ya conoce el gateway."}]}, n)]}
        return {"content": "Voy a ver qué hay.", "tool_calls": [call("project_list", {}, n)]}
    if last["role"] == "tool" and last.get("tool_call_id", "").startswith("project_list-"):
        projects = json.loads(last["content"] or "[]")
        pid = next((p["id"] for p in projects if p["slug"] == "alpha"), projects[0]["id"] if projects else "")
        board = {"summary": "Primero **infra**; ventas después.", "boxes": [{
            "key": "infra", "title": "Infra de Grill Me", "why": "sin infra no hay nada",
            "project": {"id": pid}, "impact": "high", "urgency": "mid",
            "items": [{"key": "infra-1", "title": "Montar el proxy de IA", "why": "la IA de dentro",
                       "next": "pedir la clave", "steps": ["paso uno", "paso dos"], "step": 1}]}]}
        return {"content": "", "tool_calls": [call("plan_propose", board, n)]}
    if last["role"] == "tool" and last.get("tool_call_id", "").startswith("spec_propose-"):
        return {"content": "Resultado: " + (last.get("content") or "")}
    if last["role"] == "tool" and last.get("tool_call_id", "").startswith("plan_propose-"):
        seen = []
        for m in msgs:
            if m["role"] == "tool" and m.get("tool_call_id", "").startswith("project_list-"):
                seen = sorted(p["slug"] for p in json.loads(m["content"] or "[]"))
        return {"content": "Vi: " + ",".join(seen)}
    return {"content": "No entendí."}


class Handler(BaseHTTPRequestHandler):
    def send(self, code, body):
        raw = json.dumps(body).encode()
        self.send_response(code)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(raw)))
        self.end_headers()
        self.wfile.write(raw)

    def authed(self):
        if self.headers.get("Authorization", "") != "Bearer test-key":
            self.send(401, {"error": {"message": "invalid api key"}})
            return False
        return True

    def do_GET(self):
        if not self.authed():
            return
        if self.path.rstrip("/") == "/v1/models":
            return self.send(200, {"object": "list", "data": [{"id": "fake-model"}, {"id": "another-model"}]})
        self.send(404, {"error": {"message": "not found"}})

    def do_POST(self):
        if not self.authed():
            return
        length = int(self.headers.get("Content-Length", "0") or 0)
        body = json.loads(self.rfile.read(length) or b"{}")
        if self.path.rstrip("/") == "/v1/embeddings":
            return self.send(200, embed(body))
        if self.path.rstrip("/") != "/v1/chat/completions":
            return self.send(404, {"error": {"message": "not found"}})
        # A chat's name, asked once after its first answer. Answered apart and
        # kept out of the log: the checks read the conversation's requests.
        if (body.get("tool_choice") or {}).get("function", {}).get("name") == "name_chat":
            asked = text_of([m for m in body["messages"] if m["role"] == "user"][-1]).split("\n")[0]
            title = "Plan: " + " ".join(asked.split()[:3])
            msg = {"role": "assistant", "content": None, "tool_calls": [call("name_chat", {"title": title}, 1)]}
            return self.send(200, {"id": "x", "object": "chat.completion", "model": body.get("model"),
                                   "choices": [{"index": 0, "message": msg, "finish_reason": "stop"}]})
        if LOG:
            with open(LOG, "a") as log:
                users = [m for m in body["messages"] if m["role"] == "user"]
                log.write(json.dumps({"model": body.get("model"),
                                      "tools": [t["function"]["name"] for t in body.get("tools", [])],
                                      "system": body["messages"][0]["content"][:40000],
                                      "user_text": text_of(users[-1]) if users else "",
                                      "user_image": has_image(users[-1]) if users else False}) + "\n")
        msg = dumper(body) or watcher(body) or reply(body["messages"])
        msg["role"] = "assistant"
        self.send(200, {"id": "x", "object": "chat.completion", "model": body.get("model"),
                        "choices": [{"index": 0, "message": msg, "finish_reason": "stop"}]})

    def log_message(self, *_):
        pass


if __name__ == "__main__":
    p = argparse.ArgumentParser()
    p.add_argument("port", type=int)
    p.add_argument("--log", default="")
    a = p.parse_args()
    LOG = a.log
    HTTPServer(("127.0.0.1", a.port), Handler).serve_forever()
