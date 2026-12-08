---
name: bubble-work-grill
description: Pon a prueba un plan, pitch, spec de tarea o decisión en Bubble Work. Úsala cuando la persona te pida que la interrogues o quiera aclarar decisiones importantes antes de comprometer trabajo.
---

# Bubble Work · Grill Me

## Guía del interrogatorio

- **Traza el árbol de decisiones.** Cada decisión desbloquea o descarta otras. La frontera es lo que se puede decidir ahora, sin adivinar respuestas a preguntas que siguen abiertas.
- **Averigua los hechos; deja que la persona decida.** Lee el código, los documentos y el trabajo existente que sean relevantes. No preguntes lo que puedes verificar. Confirma los hallazgos ambiguos sin detener otras decisiones por un dato que todavía no tienes.
- **Pregunta por rondas.** Pregunta toda la frontera que esté lista. Para cada decisión, da contexto, opciones concretas con sus contrapartidas y una recomendación con su porqué. Deja las preguntas dependientes para otra ronda. Espera las respuestas antes de recalcular la frontera.
- **Cubre lo importante, sin imponer un número de preguntas.** Revisa el resultado, el alcance y lo que queda fuera, las dependencias, los riesgos y cómo se comprobaría el éxito. No repitas decisiones resueltas. Usa un diagrama pequeño cuando aclare un flujo o una dependencia.
- **Cierra con un entendimiento compartido.** Resume lo decidido, qué se descartó y qué sigue abierto. Pide a la persona que lo confirme. Si pide parar antes, di qué decisiones no se revisaron. El interrogatorio no autoriza publicar, comprometer trabajo ni actuar sobre las respuestas.

<!-- external-grill -->

## Abre un interrogatorio privado por MCP

1. Usa la conexión MCP de Bubble que corresponde y lee `agents_md` si no has leído las reglas vigentes del departamento. Llama a `artifact_create` con `kind: "grill"` y un `topic` corto; comparte la URL con la persona. Este artefacto privado no depende del interruptor del chat de Grill Me en la app. Para interrogar a otra persona, agrega `for` (su id, email o nombre): ella contesta en la app y tú esperas como siempre.
2. Sigue el protocolo que devuelve `artifact_create` para formular preguntas, usar `artifact_append`, esperar respuestas y mantener el registro completo. Si no hay tools de artefactos, ofrece continuar en el chat; no cambies de cuenta ni de instancia.
3. Una vez confirmado el resumen, pregunta por separado dónde registrar lo acordado, si hace falta. Busca primero el trabajo existente. Solo después de guardar los cambios duraderos acordados, llama a `artifact_handoff`. Si la persona solo quería conversar, no conviertas el interrogatorio en trabajo para cerrarlo.

Usa `bubble-work-lead` para dar forma a un pitch o `bubble-work` para planear y entregar trabajo aprobado después del interrogatorio. Solo una persona puede apostar en el Planeador.

<sub>Método adaptado de `grilling` en mattpocock/skills (Licencia MIT, Copyright (c) Matt Pocock).</sub>
