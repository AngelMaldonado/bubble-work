#!/usr/bin/env python3
"""Un proxy compatible con OpenAI, de mentiras, para la suite live de Grill Me.

Hace de CLI Proxy API: `GET /v1/models` y `POST /v1/chat/completions` con la
clave `test-key`. Su «modelo» es un guion fijo, para probar el bucle del
servidor sin una IA de verdad:

  1. a un mensaje de la persona contesta pidiendo `project_list`;
     si el mensaje dice «pregunta», pide `ask_user` (y el turno termina);
     si dice «diagrama», contesta con un mermaid y una pregunta que trae otro;
     si dice «proyecto nuevo», propone un proyecto con su README y una caja en él;
     si empieza con «especificacion <proyecto>», propone una página de la wiki en ese proyecto;
  2. con la lista de proyectos, propone una caja en el primero (`plan_propose`);
  3. con la propuesta guardada, contesta «Vi: <slugs>» — los proyectos que la
     tool le dejó ver, que es lo que prueba que la IA lee COMO la persona.

Cada petición deja una línea JSONL en `--log`: las tools que se le ofrecieron.
"""
import argparse
import json
from http.server import BaseHTTPRequestHandler, HTTPServer

LOG = ""


# Un plan con varias áreas y pasos, para ver el mapa (carriles × pasos).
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
    """El texto de un mensaje: un string, o las partes de texto de una lista."""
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
        if self.path.rstrip("/") != "/v1/chat/completions":
            return self.send(404, {"error": {"message": "not found"}})
        if LOG:
            with open(LOG, "a") as log:
                users = [m for m in body["messages"] if m["role"] == "user"]
                log.write(json.dumps({"model": body.get("model"),
                                      "tools": [t["function"]["name"] for t in body.get("tools", [])],
                                      "system": body["messages"][0]["content"][:40000],
                                      "user_text": text_of(users[-1]) if users else "",
                                      "user_image": has_image(users[-1]) if users else False}) + "\n")
        msg = reply(body["messages"])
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
