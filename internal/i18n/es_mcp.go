package i18n

// Spanish for the MCP server (internal/mcpapi): tool titles, descriptions and
// parameter descriptions, the tool catalogue in agents_md, and what the tools
// answer. Keys are the English source exactly as written in the code.

func init() {
	Add(ES, map[string]string{
		// tool agents_md
		"Guide and way of working": "Guía y forma de trabajar",
		"Read it at the start of every session: the Bubble Work guide and the department's way of working. It brings the entities, the work cycle, how to write, every tool by category and, at the end, what the global lead maintains, which prevails. The lead gets the planner's; everyone else, the operator's; `role` reads the other one. It is read live: it prevails over what you remember.": "Léela al empezar cada sesión: la guía de Bubble Work y la forma de trabajar del departamento. Trae las entidades, el ciclo de trabajo, cómo se escribe, todas las tools por categoría y, al final, lo que mantiene el lead global, que manda. Al lead le llega la de quien planea; a los demás, la de quien opera; `role` lee la otra. Se lee en vivo: manda sobre lo que recuerdes.",
		"planner or operators; empty is your role's": "planner u operators; vacío es el de tu rol",
		// tool artifact_append
		"Append to artifact": "Agregar al artefacto",
		"Appends entries to an open artifact, in order. A grilling accepts `question` (a whole round at once), `answer` (one the person gave in the terminal: record it so there are no gaps) and `note`. Nothing is edited: a question is not rewritten, and a later answer replaces the earlier verdict. A markdown accepts `document` with {filename, markdown, base}; each one is an immutable revision. It returns `watch_command` to wait for answers.": "Agrega entradas a un artefacto abierto, en orden. Un interrogatorio acepta `question` (una ronda completa de una vez), `answer` (una que la persona dio en la terminal: regístrala para que no haya huecos) y `note`. Nada se edita: una pregunta no se reescribe, y una respuesta posterior reemplaza el veredicto anterior. Un markdown acepta `document` con {filename, markdown, base}; cada uno es una revisión inmutable. Devuelve `watch_command` para esperar respuestas.",
		"in order": "en orden",
		// tool artifact_create
		"Create artifact": "Crear artefacto",
		"grill (a grilling) or markdown (an ephemeral document)":                "grill (interrogatorio) o markdown (documento efímero)",
		"the team (id or name, team_list says them); empty = your default team": "el equipo (id o nombre, team_list los dice); vacío = tu equipo por defecto",
		// tool artifact_delete
		"Delete artifact": "Borrar artefacto",
		// tool artifact_handoff
		"Hand off artifact": "Entregar artefacto",
		"where the work went: [{kind: thread|bubble, id}]": "a dónde fue el trabajo: [{kind: thread|bubble, id}]",
		// tool artifact_list
		"My artifacts": "Mis artefactos",
		"Your artifacts (grillings and ephemeral markdown), open ones first, with their status and when they expire. To pick up in another session one you left open.": "Tus artefactos (interrogatorios y markdown efímeros), los abiertos primero, con su estado y cuándo caducan. Para retomar en otra sesión uno que dejaste abierto.",
		"the department's; only the global lead": "los del departamento; sólo el lead global",
		// tool artifact_pin
		"Pin artifact": "Fijar artefacto",
		"Pins an artifact so it does not expire, or releases it. Only if the person asks.": "Fija un artefacto para que no caduque, o lo suelta. Sólo si la persona lo pide.",
		"true pins it (it does not expire), false releases it (its term runs again)":       "true lo fija (no caduca), false lo suelta (vuelve a correr su plazo)",
		// tool artifact_read
		"Read artifact": "Leer artefacto",
		"Reads an artifact: its questions with their answers, or its current document. From a grilling: each question with its latest answer (`accepted` = the recommendation stands, `override` = the person's text) and its state (`answered`, `frontier` = it can be asked now, `blocked`). From a markdown: the current document {filename, markdown, seq}, even if `since` excludes its entry.": "Lee un artefacto: sus preguntas con respuesta, o su documento vigente. De un interrogatorio: cada pregunta con su última respuesta (`accepted` = se queda la recomendación, `override` = el texto de la persona) y su estado (`answered`, `frontier` = se puede preguntar ya, `blocked`). De un markdown: el documento vigente {filename, markdown, seq}, aunque `since` excluya su entrada.",
		"only the entries after this seq; questions always arrive whole": "sólo las entradas después de este seq; las preguntas llegan siempre completas",
		// tool artifact_wait
		"Wait for answers": "Esperar respuestas",
		"Waits for the person to answer in Bubble (press «Send»), up to 45 s. For clients WITHOUT a shell (desktop apps): call it again while it says `waiting`. With a shell, better run `watch_command` (in Claude Code, with the Monitor tool) and end your turn.": "Espera a que la persona conteste en Bubble (pulse «Enviar»), hasta 45 s. Para clientes SIN shell (apps de escritorio): llámala otra vez mientras diga `waiting`. Con shell, mejor corre `watch_command` (en Claude Code, con la tool Monitor) y termina tu turno.",
		"the last seq you saw (last_seq from your append)": "el último seq que viste (last_seq de tu append)",
		"seconds to wait, at most 45 (45 if you omit it)":  "segundos de espera, máximo 45 (45 si lo omites)",
		// tool attachment_list
		"List attachments": "Listar adjuntos",
		"The attachments of a place: a project's `assets/`, the files of a Dump idea, those of your My space or the inventory's images. Each one carries its `ref`, which is what `attachment_read` takes.": "Los adjuntos de un lugar: `assets/` de un proyecto, los archivos de una idea del Dump, los de tu Mi espacio o las imágenes del inventario. Cada uno trae su `ref`, que es lo que `attachment_read` recibe.",
		"the project (id or slug) or the idea; space and inventory do not need it": "el proyecto (id o slug) o la idea; space e inventory no lo piden",
		"project, idea, space (your My space) or inventory":                        "project, idea, space (tu Mi espacio) o inventory",
		// tool attachment_read
		"View attachment": "Ver adjunto",
		"Lets you SEE an attachment: an image arrives as an image (reduced to 2000 px per side if it is larger), a text (txt, csv, json, svg) as text. It always also brings a single-use download command (10 minutes): if your harness does not show you the image, or it is a PDF, download it and open it with your file tool. Say which: project+path, idea+file, space or inventory.": "Te deja VER un adjunto: una imagen llega como imagen (reducida a 2000 px de lado si es más grande), un texto (txt, csv, json, svg) como texto. Siempre trae además un comando de descarga de un solo uso (10 minutos): si tu harness no te muestra la imagen, o es un PDF, descárgalo y ábrelo con tu herramienta de archivos. Di cuál: project+path, idea+file, space o inventory.",
		"with idea: the name dump_read gives":                   "con idea: el nombre que da dump_read",
		"with file: the Dump idea":                              "con file: la idea del Dump",
		"an inventory item or group with an image":              "una cosa o un grupo del inventario con imagen",
		"with project: assets/…, as the document cites it":      "con project: assets/…, como lo cita el documento",
		"with path: the project (id or slug)":                   "con path: el proyecto (id o slug)",
		"a file of your My space (attachment_list where=space)": "un archivo de tu Mi espacio (attachment_list where=space)",
		// tool attachment_upload
		"Upload attachment": "Subir adjunto",
		"Gives a command to UPLOAD a file of yours with curl, without passing it through the conversation: to a project's assets/, to a Dump idea or to your My space. The link works once and for 10 minutes. Uploading to a project warms nothing: cite it afterwards in the thread's document with document_edit (the curl response brings the markdown to cite it).": "Da un comando para SUBIR un archivo tuyo con curl, sin pasarlo por la conversación: a assets/ de un proyecto, a una idea del Dump o a tu Mi espacio. El enlace vale una vez y 10 minutos. Subir a un proyecto no calienta nada: cítalo después en el documento del hilo con document_edit (la respuesta del curl trae el markdown para citarlo).",
		"upload to the files of this Dump idea (images only)":                                  "subir a los archivos de esta idea del Dump (sólo imágenes)",
		"the name it is saved under; empty = the file's":                                       "el nombre con el que se guarda; vacío = el del archivo",
		"with space: attach it to this My space note":                                          "con space: pegarlo a esta nota de Mi espacio",
		"upload to this project's assets/ (id or slug), to cite it in a thread or in the wiki": "subir a assets/ de este proyecto (id o slug), para citarlo en un hilo o en la wiki",
		"upload to your My space":                                                              "subir a tu Mi espacio",
		// tool bubble_close
		"Close module": "Cerrar módulo",
		"Closes a module with a sentence saying how it ended. Closing is a dated decision, not a deletion: it says this work no longer competes for attention, and `bubble_reopen` undoes it. Recommend it when its outcome no longer justifies the work.": "Cierra un módulo con una frase que diga cómo terminó. Cerrar es una decisión con fecha, no un borrado: dice que este trabajo ya no compite por atención, y `bubble_reopen` lo deshace. Recomiéndalo cuando su resultado ya no justifica el trabajo.",
		"the module's id":               "el id del módulo",
		"how it ended, in one sentence": "cómo terminó, en una frase",
		// tool bubble_create
		"Create module": "Crear módulo",
		"Creates a module (a bubble): it groups related work and is the unit of attention. Give it an expected outcome (`outcome`): a module without one is a folder with a pretty name. Before creating one about something that has not been talked through, offer a grilling.": "Crea un módulo (una burbuja): agrupa trabajo relacionado y es la unidad de atención. Dale un resultado esperado (`outcome`): un módulo sin él es una carpeta con nombre bonito. Antes de crear uno sobre algo que no se ha hablado, ofrece un interrogatorio.",
		"what is TRUE when this is done": "qué es CIERTO cuando esto termine",
		"the project's id or slug":       "el id o el slug del proyecto",
		// tool bubble_reopen
		"Reopen module": "Reabrir módulo",
		"Reopens a closed module. Its closure stays in the history.": "Reabre un módulo cerrado. Su cierre queda en la historia.",
		// tool bubble_update
		"Update module": "Actualizar módulo",
		"Changes what is said about a module: name, expected outcome, who is accountable, which objective it serves, when it is due, impact and urgency. Nobody being accountable is a valid answer and has a cost: a silent module with nobody accountable is a grave, not a nap. Priority does NOT go here: the server derives it from impact × urgency. To close it, `bubble_close`.": "Cambia lo que se dice de un módulo: nombre, resultado esperado, quién responde, a qué objetivo sirve, cuándo vence, impacto y urgencia. Que nadie responda es una respuesta válida y tiene costo: un módulo callado sin responsable es una tumba, no una siesta. La prioridad NO va aquí: el servidor la deriva de impacto × urgencia. Para cerrarlo, `bubble_close`.",
		"a day, 2026-09-15: when this body of work has to be done; empty clears it": "un día, 2026-09-15: cuándo tiene que estar este cuerpo de trabajo; vacío la quita",
		"high, mid or low": "high, mid o low",
		"the id of the objective it serves; empty unfiles it": "el id del objetivo al que sirve; vacío lo desarchiva",
		"people ids (people_list); whoever cannot see the project JOINS it if you can invite (project or team lead); empty means nobody is accountable": "ids de personas (people_list); quien no ve el proyecto se SUMA a él si puedes invitar (lead del proyecto o del equipo); vacío es que nadie responde",
		// tool change_list
		"What changed": "Qué cambió",
		"What happened in the projects you see since a date: threads created and completed, documents written, evidence and comments, with who and when. `warms` says whether it warmed. It serves for summaries and reviews: whatever is not here did not happen in Bubble.": "Lo que pasó en los proyectos que ves desde una fecha: hilos creados y completados, documentos escritos, evidencia y comentarios, con quién y cuándo. `warms` dice si calentó. Sirve para resúmenes y revisiones: lo que no está aquí no pasó en Bubble.",
		"how many, newest to oldest (200 if you omit it, at most 500)":                                    "cuántos, del más nuevo al más viejo (200 si lo omites, máximo 500)",
		"only this project (id or slug); empty = every one you see":                                       "sólo este proyecto (id o slug); vacío = todos los que ves",
		"since when: a day (2026-10-12), an RFC 3339 date or window (the heat window); empty = last 24 h": "desde cuándo: un día (2026-10-12), una fecha RFC 3339 o window (la ventana de calor); vacío = últimas 24 h",
		// tool checkbox_toggle
		"Tick checkbox": "Marcar casilla",
		"Ticks or unticks a `- [ ]` checkbox in a document, by its index. It is the smallest evidence a thread can give: tick it when the step was really done.": "Marca o desmarca una casilla `- [ ]` de un documento, por su índice. Es la evidencia más pequeña que puede dar un hilo: márcala cuando el paso se cumplió de verdad.",
		"the hash document_read gave you; required":                    "el hash que te dio document_read; obligatorio",
		"true ticks it, false unticks it":                              "true la marca, false la desmarca",
		"which checkbox: 0 is the document's first":                    "qué casilla: 0 es la primera del documento",
		"the commit message":                                           "el mensaje del commit",
		"required with path":                                           "obligatorio con path",
		"the checkbox's text, as a guard in case the document changed": "el texto de la casilla, como protección por si el documento cambió",
		"a thread's id, instead of project+path":                       "el id de un hilo, en vez de project+path",
		// tool comment_create
		"Comment on a thread": "Comentar",
		"Comments on a thread: it is pulse, not evidence. A comment is PULSE, never heat: it keeps the thread out of the grave and does NOT wake it. That is why it serves to say what you found, or that you found nothing, without pretending you produced evidence.": "Comenta en un hilo: es pulso, no evidencia. Un comentario es PULSO, nunca calor: mantiene el hilo fuera de la tumba y NO lo despierta. Por eso sirve para decir qué encontraste, o que no encontraste nada, sin fingir que produjiste evidencia.",
		"the thread's id": "el id del hilo",
		// tool comment_list
		"Read comments": "Leer comentarios",
		"What has been said about a thread, oldest to newest. Read it before answering something that was already answered.": "Lo que se ha dicho sobre un hilo, del más viejo al más nuevo. Léelo antes de contestar algo que ya se contestó.",
		// tool document_delete
		"Delete document": "Eliminar documento",
		"Deletes a document: a wiki page or another file in a thread's folder. A thread's OWN document is not deleted this way: it goes when the thread goes.": "Elimina un documento: una página de la wiki u otro archivo de la carpeta de un hilo. El documento PROPIO de un hilo no se elimina así: se va cuando se va el hilo.",
		"a page of docs/, or another file of a thread": "una página de docs/, u otro archivo de un hilo",
		// tool document_edit
		"Edit document": "Editar documento",
		"Changes a document by quoting the text: `edits: [{old, new}]` plus the `base` you read. It is the preferred way to write. On a conflict, re-read and apply again: never retry with the same base.": "Cambia un documento citando el texto: `edits: [{old, new}]` más el `base` que leíste. Es la forma preferida de escribir. Si hay conflicto, relee y vuelve a aplicar: nunca reintentes con la misma base.",
		"surgical changes: quote old and give new; all replaces every occurrence": "cambios quirúrgicos: cita old y da new; all reemplaza todas las apariciones",
		// tool document_list
		"List documents": "Listar documentos",
		"A project's files: `README.md`, `threads/`, `docs/` (the wiki) and `assets/`.": "Los archivos de un proyecto: `README.md`, `threads/`, `docs/` (la wiki) y `assets/`.",
		// tool document_read
		"Read document": "Leer documento",
		"Reads a document, by thread id or by project and path. It arrives as the markdown itself, with a header line before it: KEEP THE HASH from that line, because every write sends it back as `base`. `from` and `lines` read a slice; without them a long document arrives cut and the header says so.": "Lee un documento, por id de hilo o por proyecto y ruta. Llega como el markdown mismo, con una línea de cabecera antes: GUARDA EL HASH de esa línea, porque toda escritura lo manda de vuelta como `base`. `from` y `lines` leen un trozo; sin ellos un documento largo llega cortado y la cabecera lo dice.",
		"first line to read, counting from 1": "primera línea a leer, contando desde 1",
		"how many lines from there":           "cuántas líneas desde ahí",
		"a path like docs/onboarding.md":      "una ruta como docs/onboarding.md",
		// tool document_replace
		"Replace document": "Reemplazar documento",
		"Replaces a whole document, or creates a new one. For writing a new one or a deliberate rewrite; to change a part use `document_edit`, because replacing everything to touch one line destroys paragraphs you did not read.": "Reemplaza un documento completo, o crea uno nuevo. Para escribir uno nuevo o una reescritura deliberada; para cambiar una parte usa `document_edit`, porque reemplazar todo para tocar una línea destruye párrafos que no leíste.",
		"the hash document_read gave you (an empty document's, if it is new); required": "el hash que te dio document_read (el de un documento vacío, si es nuevo); obligatorio",
		"the whole file":              "el archivo completo",
		"a new path creates the file": "una ruta nueva crea el archivo",
		// tool document_search
		"Search documents": "Buscar en documentos",
		"Searches text in a project's documents; threads come first. Each hit carries its line number, which `document_read` accepts as `from`. `around` adds a few lines of context: they are usually enough to quote in a `document_edit` without reading the document.": "Busca texto en los documentos de un proyecto; los hilos salen primero. Cada resultado trae su número de línea, que `document_read` acepta como `from`. `around` agrega unas líneas de contexto: suelen bastar para citar en un `document_edit` sin leer el documento.",
		"lines of context on each side of a hit":   "líneas de contexto a cada lado de un resultado",
		"the text to search for, case-insensitive": "el texto a buscar, sin distinguir mayúsculas",
		// tool evidence_add
		"Add evidence": "Agregar evidencia",
		"Attaches external evidence to a thread: a commit, a PR, something published. It is the proof that reality changed outside this tool, and it warms the thread.": "Pega a un hilo evidencia externa: un commit, un PR, algo publicado. Es la prueba de que la realidad cambió fuera de esta herramienta, y calienta el hilo.",
		// tool inbox_capture
		"Capture idea":            "Capturar idea",
		"the detail, in markdown": "el detalle, en markdown",
		"the idea, in one line":   "la idea, en una línea",
		// tool inbox_delete
		"Discard idea": "Descartar idea",
		"Discards a Dump idea. Only if the person asks: an old idea bothers nobody.": "Descarta una idea del Dump. Sólo si la persona lo pide: una idea vieja no estorba a nadie.",
		"the idea's id": "el id de la idea",
		// tool inbox_list
		"List ideas": "Listar ideas",
		"true includes those that already became work": "true incluye las que ya se volvieron trabajo",
		"whatsapp, app or empty for all":               "whatsapp, app o vacío para todas",
		// tool inbox_read
		"Read idea": "Leer idea",
		"A whole idea: its text, its body (the entire message, if it came through WhatsApp) and its files (look at them with attachment_read, idea+file). It is still an idea: reading it does not make it work.": "Una idea completa: su texto, su cuerpo (el mensaje entero, si vino por WhatsApp) y sus archivos (míralos con attachment_read, idea+file). Sigue siendo una idea: leerla no la vuelve trabajo.",
		// tool inbox_triage
		"Record where an idea went": "Anotar a dónde fue una idea",
		"Records that an idea became work: the thread or module it went to. Only after the PERSON decided so and that work exists (search for it first; if needed, create it with their confirmation). The note is not deleted: it stays pointing at the work. Without thread or bubble it becomes an undecided idea again.": "Anota que una idea se volvió trabajo: el hilo o módulo al que fue. Sólo después de que la PERSONA lo decidió y de que ese trabajo existe (búscalo primero; si hace falta, créalo con su confirmación). La nota no se borra: queda apuntando al trabajo. Sin thread ni bubble vuelve a ser una idea sin decidir.",
		"the module it went to": "el módulo al que fue",
		"the thread it went to": "el hilo al que fue",
		// tool inbox_update
		"Correct idea": "Corregir idea",
		// tool inventory_group_create
		"Create inventory group": "Crear grupo de inventario",
		"Creates an inventory group (VPS, domains, services…). Only the global lead.": "Crea un grupo del inventario (VPS, dominios, servicios…). Sólo el lead global.",
		"the group's id (to change it)": "el id del grupo (para cambiarlo)",
		// tool inventory_group_delete
		"Delete inventory group": "Borrar grupo de inventario",
		"Deletes an EMPTY inventory group; with items inside it is refused. Only the global lead.": "Borra un grupo VACÍO del inventario; con cosas dentro se rechaza. Sólo el lead global.",
		"the group's id": "el id del grupo",
		// tool inventory_group_update
		"Change inventory group": "Cambiar grupo de inventario",
		"Changes an inventory group's name or note. Only the global lead.": "Cambia el nombre o la nota de un grupo del inventario. Sólo el lead global.",
		// tool inventory_item_create
		"Create inventory item": "Crear cosa del inventario",
		"Registers something in the inventory: a server, a domain, a service or a licence, with provider, cost and renewal. Only the global lead. NEVER write a credential: `vault` is a link to where it is kept. Who sees the inventory is assigned by hand in the app.": "Da de alta algo del inventario: un servidor, un dominio, un servicio o una licencia, con proveedor, costo y renovación. Sólo el lead global. NUNCA escribas una credencial: `vault` es un enlace a donde se guarda. Quién ve el inventario se asigna a mano en la aplicación.",
		"as it is said: 12 USD/month":                                "como se dice: 12 USD/mes",
		"its group's id":                                             "el id de su grupo",
		"the item's id (to change it)":                               "el id de la cosa (para cambiarla)",
		"no secrets":                                                 "sin secretos",
		"a day: 2026-12-31; empty clears it":                         "un día: 2026-12-31; vacío la quita",
		"its dashboard or its site, http(s)":                         "su panel o su sitio, http(s)",
		"LINK to where its credential is kept; NEVER the credential": "ENLACE a donde se guarda su credencial; NUNCA la credencial",
		// tool inventory_item_delete
		"Delete inventory item": "Borrar cosa del inventario",
		"Removes something from the inventory. Only the global lead, and only if the person asks.": "Da de baja algo del inventario. Sólo el lead global, y sólo si la persona lo pide.",
		"the item's id": "el id de la cosa",
		// tool inventory_item_update
		"Change inventory item": "Cambiar cosa del inventario",
		"Changes something in the inventory; whatever you omit stays the same. Only the global lead. NEVER write a credential.": "Cambia algo del inventario; lo que omitas queda igual. Sólo el lead global. NUNCA escribas una credencial.",
		// tool inventory_list
		"Inventory": "Inventario",
		"Where what keeps all this running lives: servers, domains, contracted services and licences, with their provider, cost and renewal date. Only if you were given access. `vault` is a LINK to where a credential is kept, never the credential: this server keeps no secrets and cannot give you one.": "Dónde vive lo que mantiene todo esto corriendo: servidores, dominios, servicios contratados y licencias, con su proveedor, costo y fecha de renovación. Sólo si te dieron acceso. `vault` es un ENLACE a donde se guarda una credencial, nunca la credencial: este servidor no guarda secretos y no puede darte uno.",
		// tool objective_create
		"Create objective": "Crear objetivo",
		"Creates a team's objective: what the work is for. It belongs to the TEAM, not to a project: modules of any of its projects hang from the same one. Only a team lead.": "Crea un objetivo de un equipo: para qué es el trabajo. Es del EQUIPO, no de un proyecto: los módulos de cualquiera de sus proyectos cuelgan del mismo. Sólo un lead del equipo.",
		"a day: 2026-12-31":           "un día: 2026-12-31",
		"what is TRUE when it is met": "qué es CIERTO cuando se cumpla",
		// tool objective_list
		"List objectives": "Listar objetivos",
		"The objectives of the teams you lead: what the work is for, each one with its team. An objective is served by MODULES of that team's projects.": "Los objetivos de los equipos que lideras: para qué es el trabajo, cada uno con su equipo. Un objetivo se sirve con MÓDULOS de los proyectos de ese equipo.",
		// tool objective_update
		"Update objective": "Actualizar objetivo",
		"Changes an objective's name, expected outcome or date; whatever you omit stays the same. Only a lead of its team.": "Cambia el nombre, el resultado esperado o la fecha de un objetivo; lo que omitas queda igual. Sólo un lead de su equipo.",
		"the objective's id": "el id del objetivo",
		// tool people_list
		"People": "Personas",
		"The active people: id, name and role, and which one is you (`me`). With `project`, only those who already SEE that project; with `team`, those in that team. Assigning someone who does not see the project ADDS them to it (only if you can invite): do it only if the person asks. Managing people, roles and tokens is done by hand in the app.": "Las personas activas: id, nombre y rol, y cuál eres tú (`me`). Con `project`, sólo quienes ya VEN ese proyecto; con `team`, quienes están en ese equipo. Asignar a alguien que no ve el proyecto lo SUMA a él (sólo si puedes invitar): hazlo sólo si la persona lo pide. Administrar personas, roles y tokens se hace a mano en la aplicación.",
		"only those who see this project (id or slug)": "sólo quienes ven este proyecto (id o slug)",
		"only those in this team (id or name)":         "sólo quienes están en este equipo (id o nombre)",
		// tool pin_add
		"Pin thread": "Fijar hilo",
		"Pins a thread in your person's sidebar (at the end). Pinning it twice does not duplicate it.": "Fija un hilo en la barra de tu persona (al final). Fijarlo dos veces no lo duplica.",
		// tool pin_list
		"Pinned threads": "Hilos fijados",
		"The threads your person pinned: their personal shortcuts in the sidebar, in order. They are private; they are neither priority nor heat.": "Los hilos que tu persona fijó: sus atajos personales en la barra, en orden. Son privados; no son prioridad ni calor.",
		// tool pin_remove
		"Unpin thread": "Soltar hilo",
		"Removes a thread from your person's pinned ones. The thread does not change.": "Quita un hilo de los fijados de tu persona. El hilo no cambia.",
		// tool project_board
		"Project board": "Tablero del proyecto",
		"What floats in a project and why: its modules (`bubbles`) with their band, and their threads with heat, buoyancy and priority. None of this is stored: it is computed now. With AI fury switched on, whatever is in trouble carries `fury`: its level and the reasons.": "Qué flota en un proyecto y por qué: sus módulos (`bubbles`) con su banda, y sus hilos con calor, flotabilidad y prioridad. Nada de esto se guarda: se calcula ahora. Con la furia de IA encendida, lo que está en problemas trae `fury`: su nivel y las razones.",
		// tool project_create
		"Create project": "Crear proyecto",
		"Founds a project: the boundary of a body of work, with its own git repository. You become its lead, and it starts with a workflow of states so a thread has somewhere to be. It is born in a TEAM (`team`): ask the person which one if they have more than one. The slug is its address on disk and in every link, and never changes. Before creating one about something that has not been talked through, offer a grilling.": "Funda un proyecto: la frontera de un cuerpo de trabajo, con su propio repositorio git. Quedas como su lead, y empieza con un flujo de estados para que un hilo tenga dónde estar. Nace en un EQUIPO (`team`): pregúntale a la persona en cuál si tiene más de uno. El slug es su dirección en disco y en cada enlace, y no cambia nunca. Antes de crear uno sobre algo que no se ha hablado, ofrece un interrogatorio.",
		"its address: letters, digits and hyphens. If you omit it, it comes from the name": "su dirección: letras, dígitos y guiones. Si lo omites sale del nombre",
		// tool project_list
		"List projects": "Listar proyectos",
		"Lists the projects you can see, with their id, slug, name and team (the context: id, name and whether it is personal).": "Lista los proyectos que puedes ver, con su id, su slug, su nombre y su equipo (el contexto: id, nombre y si es personal).",
		// tool repo_link
		"Link repository": "Enlazar repositorio",
		"Links a code repository to a project. Only a project lead or the global lead. A wrong URL sends people to the wrong code without anything failing: confirm it with the person.": "Enlaza un repositorio de código a un proyecto. Sólo un lead del proyecto o el lead global. Una URL equivocada manda a la gente al código equivocado sin que nada falle: confírmala con la persona.",
		"the repository's URL, for example https://github.com/org/repo": "la URL del repositorio, por ejemplo https://github.com/org/repo",
		// tool repo_list
		"Project repositories": "Repositorios del proyecto",
		"Where the project's CODE lives: the GitHub repositories linked to it. It is not the project's markdown tree (that is `document_list`). Each one carries its `id`; linking or removing one is `repo_link` / `repo_unlink`, for a lead.": "Dónde vive el CÓDIGO del proyecto: los repositorios de GitHub enlazados a él. No es el árbol de markdown del proyecto (eso es `document_list`). Cada uno trae su `id`; enlazar o quitar uno es `repo_link` / `repo_unlink`, de un lead.",
		// tool repo_unlink
		"Unlink repository": "Quitar repositorio",
		"Removes a repository linked to a project (the repository itself is not touched). Only a project lead or the global lead.": "Quita un repositorio enlazado a un proyecto (el repositorio no se toca). Sólo un lead del proyecto o el lead global.",
		"the link's id (repo_list says it)": "el id del enlace (repo_list lo dice)",
		// tool sequence_next
		"What's next": "Qué sigue",
		"What is up now in a team's sequence, and which is your first thread. Each team has ONE execution sequence, set by the team's lead: `now` is the first step with open threads (several = they run in parallel), `then` the next step, and `mine` the first open thread in the sequence that is yours: assigned to you, or unassigned in a module you are accountable for. Finishing a thread moves the sequence forward by itself. A thread in trouble carries `fury` (AI fury): its level and the reasons.": "Qué toca ahora en la secuencia de un equipo, y cuál es el primer hilo tuyo. Cada equipo tiene UNA secuencia de ejecución, puesta por el lead del equipo: `now` es el primer paso con hilos abiertos (varios = van en paralelo), `then` el paso siguiente, y `mine` el primer hilo abierto de la secuencia que es tuyo: asignado a ti, o sin asignar en un módulo del que respondes. Terminar un hilo hace avanzar la secuencia sola. Un hilo en problemas trae `fury` (furia de IA): su nivel y las razones.",
		// tool sequence_set
		"Order the sequence": "Ordenar la secuencia",
		"Puts a thread (or a module) on a step of its team's sequence. Only a team lead. Each team has its own line. Steps of 10; the same number runs in parallel; 0 takes it out. The sequence is the ORDER, not a dependency: dependencies are relations (`thread_relate`).": "Pone un hilo (o un módulo) en un paso de la secuencia de su equipo. Sólo un lead del equipo. Cada equipo tiene su propia línea. Pasos de 10 en 10; el mismo número va en paralelo; 0 lo saca. La secuencia es el ORDEN, no una dependencia: las dependencias son relaciones (`thread_relate`).",
		"the module's id (or thread)":                                          "el id del módulo (o thread)",
		"its step: 10, 20, 30…; the same number = in parallel; 0 takes it out": "su paso: 10, 20, 30…; el mismo número = en paralelo; 0 lo saca",
		"the thread's id (or bubble)":                                          "el id del hilo (o bubble)",
		// tool space_note_arrange
		"Arrange My space": "Acomodar Mi espacio",
		"Arranges several My space notes at once (all or none): in columns by project, in a grid, aligned… You compute the positions; a note is 240 px wide by default and about 220 tall, and 40 px of spacing reads well.": "Acomoda varias notas de Mi espacio de una vez (todas o ninguna): en columnas por proyecto, en rejilla, alineadas… Tú calculas las posiciones; una nota mide 240 px de ancho por omisión y unos 220 de alto, y 40 px de separación se leen bien.",
		"[{note, x, y, w?, h?}]: where each one goes": "[{note, x, y, w?, h?}]: dónde queda cada una",
		// tool space_note_create
		"Create My space note":               "Crear nota en Mi espacio",
		"height, 140 to 1600; 0 = automatic": "alto, 140 a 1600; 0 = automático",
		"a project you see (id or slug) for the colour stripe; empty clears it": "un proyecto que ves (id o slug) para la franja de color; vacío lo quita",
		"up to 150 characters":                                "hasta 150 caracteres",
		"width, 180 to 1200 (240 by default)":                 "ancho, 180 a 1200 (240 por omisión)",
		"position on the canvas, in px; the origin is at 0,0": "posición en el lienzo, en px; el origen está en 0,0",
		// tool space_note_delete
		"Delete My space note": "Borrar nota de Mi espacio",
		"Deletes a My space note, with whatever is attached to it. Only if the person asks.": "Borra una nota de Mi espacio, con lo que tenga adjunto. Sólo si la persona lo pide.",
		"the note's id": "el id de la nota",
		// tool space_note_list
		"List My space notes": "Listar notas de Mi espacio",
		"Your person's My space notes: their PRIVATE canvas of sticky notes (title, text, color, project, position and size). Nobody else sees them, not even the global lead. It is not work: it does not warm, has no threads and does not enter the board.": "Las notas de Mi espacio de tu persona: su lienzo PRIVADO de post-its (título, texto, color, proyecto, posición y tamaño). Nadie más las ve, ni el lead global. No es trabajo: no calienta, no tiene hilos y no entra al tablero.",
		// tool space_note_update
		"Change My space note": "Cambiar nota de Mi espacio",
		// tool team_list
		"My teams": "Mis equipos",
		"The teams you see and your role in each (lead or member), with who is in them. A team is a CONTEXT: its projects, objectives, sequence, calendar, Dump and WhatsApp channel are its own and do not mix with another's. A personal team is seen only by whoever is in it. `default` is where whatever names no team goes. Creating teams and changing who is in them is done by hand in the app.": "Los equipos que ves y tu papel en cada uno (lead o member), con quién está en ellos. Un equipo es un CONTEXTO: sus proyectos, objetivos, secuencia, calendario, Dump y canal de WhatsApp son suyos y no se mezclan con los de otro. Un equipo personal sólo lo ve quien está en él. `default` es a dónde va lo que no dice equipo. Crear equipos y cambiar quién está en ellos se hace a mano en la aplicación.",
		// tool thread_complete
		"Complete thread": "Completar hilo",
		"Moves a thread to its project's completed state. Finishing is a stance somebody takes, not a checklist the server grades: first, write down the outcome and add the evidence. If it was left half-done, say so in the document and leave it open.": "Pasa un hilo al estado completado de su proyecto. Terminar es una postura que alguien toma, no una lista que el servidor califica: antes, deja escrito el resultado y agrega la evidencia. Si quedó a medias, dilo en el documento y déjalo abierto.",
		// tool thread_create
		"Create thread": "Crear hilo",
		"Creates a thread: an executable unit of work. First, search (`document_search`, `project_board`): an existing thread beats a new one, and opening another next to the one left half-done is how context gets lost. It needs a name. Its document starts with the team's default template if there is one (`template` picks another or `none`); the answer says which was used and which there are. Nothing forces you to follow it: write the document in whatever shape the work has.": "Crea un hilo: una unidad ejecutable de trabajo. Antes, busca (`document_search`, `project_board`): un hilo existente gana a uno nuevo, y abrir otro al lado del que estaba a medias es cómo se pierde el contexto. Necesita un nombre. Su documento empieza con la plantilla del equipo por defecto si la hay (`template` elige otra o `none`); la respuesta dice cuál se usó y cuáles hay. Nada obliga a seguirla: escribe el documento con la forma que tenga el trabajo.",
		"the id of the module that carries it; without one it stays loose":                                    "el id del módulo que lo lleva; sin él queda suelto",
		"a team template by its name; empty uses the team's default (if it has one) and none leaves it blank": "una plantilla del equipo por su nombre; vacío usa la del equipo por defecto (si tiene) y none lo deja en blanco",
		// tool thread_get
		"Thread card": "Ficha del hilo",
		"A thread's card, everything that is not its document: project, module, state (and the possible states), assignees, labels, date, priority, place in the sequence, relations, evidence and whether you have it pinned; and `fury` if AI fury says it is in trouble. Its document is read with `document_read`.": "La ficha de un hilo, todo lo que no es su documento: proyecto, módulo, estado (y los estados posibles), asignados, etiquetas, fecha, prioridad, lugar en la secuencia, relaciones, evidencia y si lo tienes fijado; y `fury` si la furia de IA dice que está en problemas. Su documento se lee con `document_read`.",
		// tool thread_history
		"Thread history": "Historial del hilo",
		"What has already happened to a thread, newest to oldest. Heat says it is hot; this says WHAT warmed it and when. Read it before starting, or you will do something that was finished on Tuesday.": "Lo que ya le pasó a un hilo, de lo más nuevo a lo más viejo. El calor dice que está caliente; esto dice QUÉ lo calentó y cuándo. Léelo antes de empezar, o harás algo que se terminó el martes.",
		"how many, newest to oldest (50 if you omit it)": "cuántos, del más nuevo al más viejo (50 si lo omites)",
		// tool thread_relate
		"Relate threads": "Relacionar hilos",
		"Relates two threads: `relates_to`, `duplicate`, `blocking` or `blocked_by`. A dependency is stated this way, not with the sequence (the sequence is the order, not the dependency). Changing a relation is removing it (`thread_unrelate`) and adding it again.": "Relaciona dos hilos: `relates_to`, `duplicate`, `blocking` o `blocked_by`. Una dependencia se dice así, no con la secuencia (la secuencia es el orden, no la dependencia). Cambiar una relación es quitarla (`thread_unrelate`) y volverla a poner.",
		"the other thread's id": "el id del otro hilo",
		"relates_to, duplicate, blocking (thread blocks related) or blocked_by (thread waits for related)": "relates_to, duplicate, blocking (thread bloquea a related) o blocked_by (thread espera a related)",
		// tool thread_unrelate
		"Remove relation": "Quitar relación",
		"Removes a relation between two threads. The id comes from `thread_get`.": "Quita una relación entre dos hilos. El id sale de `thread_get`.",
		"the relation's id (thread_get says it)":                                  "el id de la relación (thread_get lo dice)",
		// tool thread_update
		"Update thread": "Actualizar hilo",
		"Changes what about a thread is not its document: name, module, assignees, deadline, state, labels and priority. Its own priority (P1…P4) is separate from its module's and only a lead of the project's team sets it; if you are not one, propose it in a comment. What it is for and when it is due belong to the MODULE (`bubble_update`). Its place in the sequence is set by a team lead (`sequence_set`).": "Cambia lo de un hilo que no es su documento: nombre, módulo, asignados, plazo, estado, etiquetas y prioridad. La prioridad propia (P1…P4) va aparte de la de su módulo y sólo la pone un lead del equipo del proyecto; si no lo eres, proponla en un comentario. Para qué es y cuándo vence son del MÓDULO (`bubble_update`). Su lugar en la secuencia lo pone un lead del equipo (`sequence_set`).",
		"people ids (people_list); whoever cannot see the project JOINS it if you can invite (project or team lead); empty leaves it unassigned": "ids de personas (people_list); quien no ve el proyecto se SUMA a él si puedes invitar (lead del proyecto o del equipo); vacío lo deja sin asignar",
		"the id of a module in the same project; empty leaves it loose":                                                                          "el id de un módulo del mismo proyecto; vacío lo deja suelto",
		"a day, 2026-09-15: this piece's own deadline; empty clears it":                                                                          "un día, 2026-09-15: el plazo propio de esta pieza; vacío lo quita",
		"label names; those that do not exist in the project are created; empty clears them":                                                     "nombres de etiquetas; las que no existen en el proyecto se crean; vacío las quita",
		"renaming moves its file, and git follows":                                                                                               "renombrar mueve su archivo, y git lo sigue",
		"P1, P2, P3 or P4: this piece's own priority, separate from its module's; empty clears it. Only a team lead":                             "P1, P2, P3 o P4: la prioridad propia de esta pieza, aparte de la de su módulo; vacío la quita. Sólo un lead del equipo",
		"the name of a project state (thread_get lists them) or a group: committed, started, review (ask for review), completed (finish it)":     "el nombre de un estado del proyecto (thread_get los dice) o un grupo: committed, started, review (pedir revisión), completed (terminarlo)",
		// prompt bubble-work
		"How Bubble Work works: entities, what warms, how to write.": "Cómo funciona Bubble Work: entidades, qué calienta, cómo se escribe.",
		// tool groups (the catalogue in agents_md)
		"Guide":               "Guía",
		"Teams":               "Equipos",
		"People and changes":  "Personas y cambios",
		"Projects":            "Proyectos",
		"Modules (bubbles)":   "Módulos (burbujas)",
		"Threads":             "Hilos",
		"Documents":           "Documentos",
		"Attachments":         "Adjuntos",
		"Comments":            "Comentarios",
		"Temporary artifacts": "Artefactos temporales",
		// pitches and bets
		"that team works without the betting table: a lead turns it on in Settings → Teams": "ese equipo trabaja sin la mesa de apuestas: un lead la enciende en Ajustes → Equipos",
		"(said %d more times)": "(dicho %d veces más)",
		"Problem":              "Problema",
		"Appetite":             "Apetito",
		"Solution":             "Solución",
		"Rabbit holes":         "Madrigueras",
		"No-gos":               "Fuera de alcance",
		"Pitches":              "Pitches",
		"List pitches":         "Listar pitches",
		"Read pitch":           "Leer pitch",
		"Shape a pitch":        "Dar forma a un pitch",
		"Craft the hand":       "Armar la mano",
		"create it from this Dump theme (its notes open the problem)": "créalo desde este tema del Dump (sus notas abren el problema)",
		"only the team's leads do that":                               "eso sólo lo hacen los leads del equipo",
		"that is switched off for this team":                          "eso está apagado para este equipo",
		"Crafts a team's hand of drafts from its Dump, for a lead, like a draw in video poker: the crafted drafts not held are thrown to the bottom of the deck (their notes stay in the Dump) and the hand is filled up to 10 from the top of the deck, the strongest Dump signals first. Drafts a person wrote or edited are always kept. Deterministic: the same Dump and the same holds give the same hand. Ask before throwing cards away.": "Arma la mano de borradores de un equipo a partir de su Dump, para un lead, como un descarte en el video póker: los borradores armados que no se guardan van al fondo de la baraja (sus notas siguen en el Dump) y la mano se completa hasta 10 desde arriba de la baraja, primero las señales más fuertes del Dump. Los borradores que una persona escribió o editó siempre se quedan. Determinista: el mismo Dump y las mismas cartas guardadas dan la misma mano. Pregunta antes de tirar cartas.",
		"ids of the crafted drafts to keep; the other crafted ones are thrown away":                                           "ids de los borradores armados que se guardan; los demás armados se tiran",
		"the hand is full (%d drafts): bring one to the table, pass or delete one first":                                      "la mano está llena (%d borradores): lleva uno a la mesa, pásalo o borra uno primero",
		"the team (id or name); empty = your default team":                                                                    "el equipo (id o nombre); vacío = tu equipo por defecto",
		"A whole pitch: its document (the five ingredients), its appetite, its status and the Dump ideas it was shaped from.": "Un pitch completo: su documento (los cinco ingredientes), su apetito, su estado y las ideas del Dump de las que se formó.",
		"Creates or changes a pitch, for a lead of its team. Shaping is the person's work: write what they decided, and ask before marking it ready. A new one starts as a draft with the five ingredients. Bets are placed by people at the betting table, never by a tool.":                                   "Crea o cambia un pitch, para un lead de su equipo. Darle forma es trabajo de la persona: escribe lo que decidió, y pregunta antes de marcarlo listo. Uno nuevo empieza como borrador con los cinco ingredientes. Las apuestas las hacen personas en la mesa de apuestas, nunca una tool.",
		"The pitches you can read: shaped ideas (problem, appetite, solution, rabbit holes, no-gos) that a team's leads bet on for a cycle. A draft is read by the team's leads; a ready or bet one by the whole team. A bet one carries its bubble: that is the work, broken down into threads by its owners.": "Los pitches que puedes leer: ideas con forma (problema, apetito, solución, madrigueras, fuera de alcance) por las que los leads de un equipo apuestan para un ciclo. Un borrador lo leen los leads del equipo; uno listo o apostado, todo el equipo. Uno apostado trae su módulo: ése es el trabajo, que sus responsables desglosan en hilos.",
		"a bet goes on the next cycle, or the one under way":                                 "una apuesta va al siguiente ciclo, o al que está en curso",
		"a bet is owned by people of its team":                                               "una apuesta es de personas de su equipo",
		"a bet lives in a project of the pitch's team":                                       "una apuesta vive en un proyecto del equipo del pitch",
		"a bet needs at least one owner":                                                     "una apuesta necesita al menos un responsable",
		"a bubble's bet is placed at the betting table":                                      "la apuesta de un módulo se hace en la mesa de apuestas",
		"a pitch is a draft or ready; it is bet on at the betting table":                     "un pitch es borrador o está listo; se apuesta en la mesa de apuestas",
		"a pitch is shaped from ideas of its own team's Dump":                                "un pitch se forma con ideas del Dump de su propio equipo",
		"a pitch needs a title":                                                              "un pitch necesita un título",
		"an idea in the global bucket finds its team before it is pitched":                   "una idea de la bolsa global encuentra su equipo antes de volverse pitch",
		"create it from this Dump idea (its text becomes the title and opens the problem)":   "crearlo desde esta idea del Dump (su texto se vuelve el título y abre el problema)",
		"draft or ready (ready takes it to the betting table)":                               "draft o ready (ready lo lleva a la mesa de apuestas)",
		"draft, ready or bet; empty = all you can read":                                      "draft, ready o bet; vacío = todos los que puedes leer",
		"only a ready pitch goes to the betting table":                                       "sólo un pitch listo va a la mesa de apuestas",
		"only this team's (id or name); empty = every team you are in":                       "sólo los de este equipo (id o nombre); vacío = todos tus equipos",
		"pitches are shaped and bet on by the team's leads":                                  "a los pitches les dan forma y apuestan por ellos los leads del equipo",
		"small (up to two weeks) or big (the whole cycle)":                                   "small (hasta dos semanas) o big (el ciclo entero)",
		"that pitch was bet on: its bubble carries it now":                                   "ya se apostó por ese pitch: ahora lo lleva su módulo",
		"that team has no cycle yet":                                                         "ese equipo todavía no tiene ciclo",
		"the Dump ideas (ids) it is shaped from, of its own team":                            "las ideas del Dump (ids) con las que se forma, de su propio equipo",
		"the appetite is small (up to two weeks) or big (the whole cycle)":                   "el apetito es small (hasta dos semanas) o big (el ciclo entero)",
		"the pitch to change; empty creates one":                                             "el pitch a cambiar; vacío crea uno",
		"the pitch's id":                                                                     "el id del pitch",
		"the whole document, in markdown: Problem, Appetite, Solution, Rabbit holes, No-gos": "el documento entero, en markdown: Problema, Apetito, Solución, Madrigueras, Fuera de alcance",
		"when creating: the team (id or name); empty = your default team":                    "al crear: el equipo (id o nombre); vacío = tu equipo por defecto",
		// the Dump and the Brain
		"Opens a temporary artifact: `grill` to grill with structured questions, `markdown` to publish a `.md` the person reads in Bubble. It lives in the person's Brain: private, and it puts nothing in the Dump. It warms nothing. It returns its id, the url you give the person and the full protocol for that kind: follow it.": "Abre un artefacto temporal: `grill` para interrogar con preguntas estructuradas, `markdown` para publicar un `.md` que la persona lee en Bubble. Vive en el Cerebro de la persona: privado, y no pone nada en el Dump. No calienta nada. Devuelve su id, la url que le das a la persona y el protocolo completo de ese tipo: síguelo.",
		"what it is about": "de qué trata",
		"a Dump idea it is about, instead of topic (its text becomes the title)": "una idea del Dump de la que trata, en vez de topic (su texto se vuelve el título)",
		"old name of idea": "nombre viejo de idea",
		"ignored: an artifact lives in your Brain, not in a team":                                       "se ignora: un artefacto vive en tu Cerebro, no en un equipo",
		"Deletes one of your artifacts now, without waiting for it to expire. Only if the person asks.": "Borra uno de tus artefactos ya, sin esperar a que caduque. Sólo si la persona lo pide.",
		"Closes an artifact when its work already lives in threads or modules you wrote. Write them FIRST so they stand on their own (decisions with what they ruled out, open questions, first steps), because nothing points back and the artifact will expire. Afterwards it is read-only.":                                                                                                                                                                                                                                                                                        "Cierra un artefacto cuando su trabajo ya vive en hilos o módulos que escribiste. Escríbelos ANTES para que se sostengan solos (decisiones con lo que descartaron, preguntas abiertas, primeros pasos), porque nada apunta de vuelta y el artefacto caducará. Después queda de sólo lectura.",
		"Notes down an idea, in your name, in the Dump of a TEAM you are part of: the context it belongs to (`team`; if it is not obvious, ask). It is something that came up, belongs to no thread and nobody has decided to do: what is NOT work yet. Do not open a thread or a module to keep an idea. Whatever does belong to the thread at hand goes in its document. Something only for the person (a scratch, a thought to grill later) goes to their Brain instead: brain_capture.":                                                                                           "Anota una idea, a tu nombre, en el Dump de un EQUIPO del que eres parte: el contexto al que pertenece (`team`; si no es obvio, pregunta). Es algo que surgió, no pertenece a ningún hilo y nadie ha decidido hacer: lo que NO es trabajo todavía. No abras un hilo ni un módulo para guardar una idea. Lo que sí es del hilo en curso va en su documento. Lo que es sólo de la persona (un borrador, algo para interrogar después) va a su Cerebro: brain_capture.",
		"The Dump ideas you can see: those you captured, the whole Dump of the teams you lead and, for the global lead, the global bucket (`team: global`), each one with its TEAM (its context), including what arrives through each team's WhatsApp (`source: whatsapp`; `from` says who sent it, to the team's leads). They are IDEAS, not work: neither threads nor modules, nor anybody's to-dos. Do not execute them nor count them as progress; turn them into work only if the person decides so, and in a project of THEIR team. By default, only those nobody has decided.": "Las ideas del Dump que puedes ver: las que capturaste, todo el Dump de los equipos que lideras y, para el lead global, la bolsa global (`team: global`), cada una con su EQUIPO (su contexto), incluido lo que llega por el WhatsApp de cada equipo (`source: whatsapp`; `from` dice quién lo mandó, a los leads del equipo). Son IDEAS, no trabajo: ni hilos ni módulos, ni pendientes de nadie. No las ejecutes ni las cuentes como avance; vuélvelas trabajo sólo si la persona lo decide, y en un proyecto de SU equipo. Por defecto, sólo las que nadie ha decidido.",
		"only this team's (id or name, or global for the bucket); empty = every one you see":                                   "sólo las de este equipo (id o nombre, o global para la bolsa); vacío = todas las que ves",
		"the team (id or name, team_list says them); empty = your default team; global = the global bucket (global lead only)": "el equipo (id o nombre, team_list los dice); vacío = tu equipo por defecto; global = la bolsa global (sólo el lead global)",
		"move it to this team (id or name; global = the bucket)":                                                               "moverla a este equipo (id o nombre; global = la bolsa)",
		"Corrects an idea's text or detail, or moves it to another team. It is still an idea.":                                 "Corrige el texto o el detalle de una idea, o la mueve a otro equipo. Sigue siendo una idea.",
		"Dump into my Brain": "Volcar en mi Cerebro",
		"Keeps something in the person's Brain: their private scratchpad, which nobody else sees and no planning reads. For a thought to grill later, a scratch, a half idea that is only theirs. What the team should see goes to the Dump instead (dump_capture).": "Guarda algo en el Cerebro de la persona: su borrador privado, que nadie más ve y que ninguna planeación lee. Para algo que interrogar después, un borrador, media idea que es sólo suya. Lo que el equipo debe ver va al Dump (dump_capture).",
		"what to keep; the first line becomes its title": "lo que se guarda; la primera línea se vuelve su título",
		"Old name of %s, kept for one release: call %s.": "Nombre viejo de %s, se conserva una versión: llama a %s.",
		"Dump (ideas)": "Dump (ideas)",
		"only a global lead dumps into the global bucket":       "sólo un lead global vuelca en la bolsa global",
		"only its author or a lead of its team changes an idea": "sólo su autor o un lead de su equipo cambia una idea",
		"a dump needs something in it":                          "un volcado necesita algo dentro",
		"Plan and sequence":                                     "Plan y secuencia",
		"My space":                                              "Mi espacio",
		"Pins":                                                  "Pines",
		"Infrastructure":                                        "Infraestructura",
		// catalogue text
		"## Tools by category": "## Tools por categoría",
		"Names and parameters in English; what they return, in English or JSON.":                                                                      "Nombres y parámetros en inglés; lo que devuelven, en español o JSON.",
		"**R** only reads · **A** adds without overwriting anything · **S** sets a value (repeating it changes nothing) · **D** deletes or replaces.": "**L** sólo lee · **E** escribe sin pisar nada · **C** cambia un valor (repetirla da lo mismo) · **B** borra o reemplaza.",
		"what for":            "para qué",
		"| `%s` | %s | R |\n": "| `%s` | %s | L |\n",
		"| `%s` | %s | A |\n": "| `%s` | %s | E |\n",
		"| `%s` | %s | S |\n": "| `%s` | %s | C |\n",
		"| `%s` | %s | D |\n": "| `%s` | %s | B |\n",
		// My space descriptions (the palette names are an argument)
		"color: a palette name (%s) or #rrggbb": "color: un nombre de la paleta (%s) o #rrggbb",
		"Pins a new note on My space. It needs `title`; without a position it lands to the right of the ones already there. %s.": "Pega una nota nueva en Mi espacio. Necesita `title`; sin posición queda a la derecha de las que ya hay. %s.",
		"Changes a My space note: title, text, color, project, position or size; whatever you omit stays the same. %s.":          "Cambia una nota de Mi espacio: título, texto, color, proyecto, posición o tamaño; lo que omitas queda igual. %s.",
		// errors
		"no session: send your token in Authorization":                                 "sin sesión: manda tu token en Authorization",
		"say how it ended in `closure`: closing is a decision, and it is written down": "di cómo terminó en `closure`: cerrar es una decisión, y se escribe",
		"`edits` is empty: there is nothing to change":                                 "`edits` está vacío: no hay nada que cambiar",
		"`objective` is missing; to create one, `objective_create`":                    "falta `objective`; para crear uno, `objective_create`",
		"`group` is missing":                           "falta `group`",
		"`item` is missing":                            "falta `item`",
		"give a `thread`, or a `project` and a `path`": "da un `thread`, o un `project` y un `path`",
		"could not build the answer: %v":               "no se pudo armar la respuesta: %v",
		"the MCP server is not mounted":                "el servidor MCP no está montado",
		"no person":                                    "sin persona",
		"the inside AI only reads: %s writes":          "la IA de dentro sólo lee: %s escribe",
		// tool results
		"%s · %s · %s · %d bytes\nDownload (single use, 10 min): curl -fsSL -o %q %q\n":                                            "%s · %s · %s · %d bytes\nDescarga (un solo uso, 10 min): curl -fsSL -o %q %q\n",
		"…(cut: download it to read it whole)":                                                                                     "…(cortado: descárgalo para leerlo entero)",
		"The image is below. If you cannot see it, download it and open it.":                                                       "Va la imagen abajo. Si no la ves, descárgala y ábrela.",
		"The image is below (reduced for the model; the download is the original). If you cannot see it, download it and open it.": "Va la imagen abajo (reducida para el modelo; la descarga es la original). Si no la ves, descárgala y ábrela.",
		"Not sent inline (%s): download it and open it with your file tool.":                                                       "No se manda en línea (%s): descárgalo y ábrelo con tu herramienta de archivos.",
		"Upload the file with (single use, 10 min; replace PATH with the local path):\ncurl -fsS -F \"file=@PATH\" %q\n\nIt answers with a JSON: where it landed and, in a project, the markdown to cite it (`markdown`).": "Sube el archivo con (un solo uso, 10 min; cambia RUTA por la ruta local):\ncurl -fsS -F \"file=@RUTA\" %q\n\nResponde con un JSON: dónde quedó y, en un proyecto, el markdown para citarlo (`markdown`).",
		"call artifact_wait again with the same since":            "vuelve a llamar artifact_wait con el mismo since",
		"artifact_read to read the answers; then, the next round": "artifact_read para leer las respuestas; después, la siguiente ronda",
		"there is no tool %s":                                     "no existe la tool %s",
		"the arguments are not JSON: %s":                          "los argumentos no son JSON: %s",
		// document header (document_read and every write)
		" · %d done": " · %d hechas",
		" · attachments: %s (look at them with attachment_read)": " · adjuntos: %s (míralos con attachment_read)",
		"(send that hash as `base` when writing)":                "(manda ese hash como `base` al escribir)",
		"(empty — nothing has been written here yet)":            "(vacío — todavía no se ha escrito nada aquí)",
		" · lines %d–%d of %d":                                   " · líneas %d–%d de %d",
		" · %d lines":                                            " · %d líneas",
		"(send that hash as `base` when writing":                 "(manda ese hash como `base` al escribir",
		"; the rest, with from: %d":                              "; el resto, con from: %d",
		" — or ask for `lines` if you want another size":         " — o pide `lines` si quieres otro tamaño",
		// agents_md release
		"The lead has not written this role's way of working yet. Follow the guide and each project's `README.md`.": "El lead todavía no ha escrito la forma de trabajar de este rol. Sigue la guía y el `README.md` de cada proyecto.",
		"# The department's way of working (%s)": "# Forma de trabajar del departamento (%s)",
		"## Your «Bubble Work» section (current: `%s`)\n\nIf your project instructions (`CLAUDE.md`, `AGENTS.md`, `.cursorrules`…) have a «Bubble Work» section that does not mark `bubble-work connect %s`, replace it WHOLE with this one, keeping the project it already had in place of `<SLUG>`. If they have none, do not add it on your own. If your MCP configuration carries the header `%s`, set it to `%s` (it takes effect on reconnecting).\n\n": "## Tu sección «Bubble Work» (vigente: `%s`)\n\nSi tus instrucciones del proyecto (`CLAUDE.md`, `AGENTS.md`, `.cursorrules`…) tienen una sección «Bubble Work» que no marca `bubble-work connect %s`, reemplázala COMPLETA por esta, conservando el proyecto que ya tenía en lugar de `<SLUG>`. Si no tienen ninguna, no la agregues por tu cuenta. Si tu configuración del MCP lleva la cabecera `%s`, ponle `%s` (surte efecto al reconectar).\n\n",
		"AGENTS.md (%s) · release %s · the department has not written any version yet": "AGENTS.md (%s) · release %s · el departamento todavía no ha escrito ninguna versión",
		"AGENTS.md (%s) · release %s · version %s · %s · by %s":                        "AGENTS.md (%s) · release %s · versión %s · %s · por %s",
	})
}
