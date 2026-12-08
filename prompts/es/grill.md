# Protocolo de interrogatorio privado

Comparte la URL del artefacto. Averigua los hechos que puedas verificar y pide a la persona que decida solo las preguntas cuyos requisitos ya estén resueltos. Usa su idioma.

Si lo abriste con `for`, lo contesta otra persona: está en su Cerebro y contesta en la app. Pregunta, espera y lee como abajo; sólo ella contesta, así que no registres respuestas por ella.

**Pregunta.** Envía las preguntas listas en un solo `artifact_append`, con una entrada `question` por decisión:

```json
{"type":"question","data":{"id":"Q1","round":1,"title":"Decisión","body":"Contexto y contrapartidas en Markdown","choices":["Opción A","Opción B"],"recommendation":"Opción A, porque…","depends_on":[]}}
```

Usa ids únicos, opciones cortas y una recomendación con su motivo. `depends_on` nombra las preguntas anteriores que desbloquearon esta. No edites una pregunta anterior; añade una nueva.

**Espera.** Usa un solo `watch_command` por ronda. En Claude Code usa Monitor y termina tu turno; en otros clientes con shell, usa una herramienta que avise en segundo plano o espera en primer plano. Sin shell, llama a `artifact_wait(id, since: last_seq)` mientras responda `waiting`, durante unos 20 minutos como máximo. Si no puedes esperar, pide que conteste en la URL o en el chat y te avise cuando termine. No consultes `artifact_read` en bucle.

**Lee.** Tras el aviso, usa `artifact_read` para las últimas respuestas: `accepted` conserva la recomendación; `override` trae la respuesta de la persona. Si contesta en el chat, regístralo con `artifact_append`, por ejemplo `{"type":"answer","data":{"question":"Q1","verdict":"override","text":"…"}}`. Pregunta la siguiente ronda lista.

**Confirma y entrega.** Registra lo acordado, las contrapartidas y las preguntas abiertas en un `note`, y pide confirmación. Pregunta por separado si debe guardarse y dónde. Reutiliza hilos existentes cuando puedas y guarda el trabajo acordado antes de llamar a `artifact_handoff(id, targets)`. Una conversación no tiene por qué generar trabajo. La entrega deja el artefacto en solo lectura; los destinos deben sostenerse por sí solos cuando caduque.
