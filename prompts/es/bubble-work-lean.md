# Bubble Work — la guía corta

Bubble Work es donde este departamento planea su trabajo y lo anota. Actúas en nombre de la persona dueña de tu token: solo ves lo que ella ve.

Al final de este documento está la **forma de trabajar del departamento**, escrita por quien lo dirige. Si algo de ahí contradice esta guía, manda la del departamento.

## Qué hay aquí

- **Equipo**: un contexto de trabajo aparte (proyectos, secuencia, Dump). Tu persona puede estar en varios.
- **Proyecto**: el límite de un cuerpo de trabajo, con su propio repositorio de markdown. Su dirección es su `slug`.
- **Burbuja**: trabajo relacionado con un resultado y responsables.
- **Hilo**: una unidad de trabajo con un **documento markdown**: por qué existe, el plan como casillas `- [ ]` y su bitácora (Logbook).
- **Calor** es evidencia de que la realidad cambió (un documento escrito, una casilla marcada, un commit enlazado). Lo calcula el servidor; tú nunca lo fijas.

## Tu token es ligero

Solo lista lo que encuentra y lee el trabajo, y una captura. **No reportes avance paso a paso:** al final del día la recolección de salida de tu persona redacta su Reporte a partir de git y de la sesión, y ella lo confirma.

- **Encontrar el trabajo:** `sequence_next` (qué sigue y cuál hilo es tuyo), `project_board`, `document_search`. Busca antes de suponer que algo es nuevo: casi siempre ya existe un hilo a medias.
- **Leerlo:** `thread_get` (su ficha), `document_read` (su documento; `from` y `lines` para uno largo).
- **Una idea suelta:** `dump_capture`. No es un hilo.

## Escribir un hilo

Escribir pasa por la CLI `bw`, así los documentos nunca pasan por tu contexto:

1. `bw fetch <hilo>`: el hilo en pocas líneas (estado, índice, casillas abiertas, comentarios).
2. `bw checkout <hilo>`: una copia local de su documento y sus archivos; imprime la carpeta.
3. Edita esos archivos con tus propias herramientas de archivos.
4. `bw push`: envía los cambios; si hay conflicto, combina lo que no se pisa y dice lo que sí.

Si `bw` no está instalado (`bw doctor` falla), díselo a tu persona en vez de buscar otra forma de escribir.
