package i18n

// Spanish for the core operations of package bubble (ops, agent ops,
// documents, artifacts, attachments, board, queue, sequence, flow, templates).
// Keys are the English source exactly as written in the code.
func init() {
	Add(ES, map[string]string{
		// queue.go
		"kind is `threads` or `bubbles`": "kind es `threads` o `bubbles`",
		"state is `open` or `done`":      "state es `open` o `done`",
		"that page is too far away":      "esa página está demasiado lejos",
		// flow.go
		"an iteration lasts 1 to 8 weeks (0 is none)":      "una iteración dura de 1 a 8 semanas (0 es ninguna)",
		"the start is a day: 2026-11-02, not %q":           "el inicio es un día: 2026-11-02, no %q",
		"an iteration needs the day the first one started": "una iteración necesita el día en que empezó la primera",
		// ops_*.go (people, threads)
		"(no name)": "(sin nombre)",
		"%s is not in this project, and only a lead of the project or of its team can invite them: ask them to invite them": "%s no está en este proyecto, y sólo un lead del proyecto o de su equipo puede invitarlo: pídele que lo invite",
		"there is no active person with id %q (people_list lists them)":                                                     "no hay ninguna persona activa con id %q (people_list las dice)",
		"an idea needs a text (`note`)": "una idea necesita un texto (`note`)",
		"that idea belongs to another team: it becomes work in a project of its own team": "esa idea es de otro equipo: se vuelve trabajo en un proyecto de su propio equipo",
		"color %q: use a palette name (%s) or a #rrggbb":                                  "color %q: usa un nombre de la paleta (%s) o un #rrggbb",
		"a note needs a title":                          "una nota necesita un título",
		"the title is over 150 characters":              "el título pasa de 150 caracteres",
		"`notes` is empty: there is nothing to arrange": "`notes` está vacío: no hay nada que acomodar",
		"note %q: %v":                                   "nota %q: %v",
		"only a lead of the project (or the global lead) links repositories":                    "sólo un lead del proyecto (o el lead global) enlaza repositorios",
		"%q is not a repository URL":                                                            "%q no es la URL de un repositorio",
		"only a lead of the project (or the global lead) removes repositories":                  "sólo un lead del proyecto (o el lead global) quita repositorios",
		"only the global lead writes the inventory":                                             "sólo el lead global escribe el inventario",
		"`%s` must be an http(s) link, not %q":                                                  "`%s` tiene que ser un enlace http(s), no %q",
		"it needs a name":                                                                       "necesita un nombre",
		"there is no group %q (inventory_list lists them)":                                      "no hay ningún grupo %q (inventory_list los dice)",
		"a date is a day: 2026-09-15, not %q":                                                   "una fecha es un día: 2026-09-15, no %q",
		"a group needs a name":                                                                  "un grupo necesita un nombre",
		"the group has %d things: move or delete them first":                                    "el grupo tiene %d cosas: muévelas o bórralas primero",
		"an inventory thing needs `name` and `group`":                                           "una cosa del inventario necesita `name` y `group`",
		"the project has no state %q; it has: %s":                                               "el proyecto no tiene el estado %q; tiene: %s",
		"a relation is relates_to, duplicate, blocking or blocked_by, not %q":                   "una relación es relates_to, duplicate, blocking o blocked_by, no %q",
		"a thread is not related to itself":                                                     "un hilo no se relaciona consigo mismo",
		"those two threads are already related (%s, id %s); remove it first to change it":       "esos dos hilos ya están relacionados (%s, id %s); quítala primero para cambiarla",
		"the sequence is 0 (out) or a positive step":                                            "la secuencia es 0 (fuera) o un paso positivo",
		"the order is 0 (unranked) or a positive place in the step":                             "el orden es 0 (sin orden) o un lugar positivo en el paso",
		"a WhatsApp number has its country code and 8 to 15 digits, like +52 55 1234 5678":      "un número de WhatsApp lleva su código de país y de 8 a 15 dígitos, como +52 55 1234 5678",
		"somebody else already linked that number":                                              "alguien más ya vinculó ese número",
		"give a `thread` or a `bubble`":                                                         "da un `thread` o un `bubble`",
		"only a lead of the team orders its sequence":                                           "sólo un lead del equipo ordena su secuencia",
		"`since` is a day (2026-10-12), an RFC 3339 date or «window» (the heat window), not %q": "`since` es un día (2026-10-12), una fecha RFC 3339 o «window» (la ventana de calor), no %q",
		"only a team lead reads their team's artifacts":                                         "sólo un lead de equipo lee los artefactos de su equipo",
		// artifacts.go (the watch protocol: a script stops on a line starting
		// with `fin`/`end`, and the live suite greps `^respondidas` and `^fin:`)
		"end: the artifact is no longer available":      "fin: el artefacto ya no está disponible",
		"end: the artifact was closed seq=%d\n":         "fin: el artefacto se cerró seq=%d\n",
		"answered %s — call artifact_read(%q) seq=%d\n": "respondidas %s — llama artifact_read(%q) seq=%d\n",
		// artifacts.go: a grill addressed to someone
		"only whoever opened this grill does that; you answer it":                                        "eso sólo lo hace quien abrió este interrogatorio; tú lo contestas",
		"only a grill is addressed to someone (`for`)":                                                   "sólo un interrogatorio se dirige a alguien (`for`)",
		"a grill for yourself takes no `for`: leave it empty":                                            "un interrogatorio para ti no lleva `for`: déjalo vacío",
		"%d people are called %q: say which with their id or email (people_list)":                        "%d personas se llaman %q: di cuál con su id o su email (people_list)",
		"there is nobody called %q among the people you see: give their id, email or name (people_list)": "no hay nadie llamado %q entre las personas que ves: da su id, email o nombre (people_list)",
		// grill_drafts.go
		"a draft belongs to one grill artifact or to one Grill Me chat":                      "un borrador es de un artefacto grill o de un chat de Grill Me",
		"only a grill's questions are answered":                                              "sólo se responden las preguntas de un grill",
		"a grill artifact's draft holds answers (`drafts`, `reopened`), not a round's picks": "el borrador de un artefacto grill guarda respuestas (`drafts`, `reopened`), no lo elegido en una ronda",
		"a Grill Me chat's draft holds a round's picks (`round`, `picks`), not answers":      "el borrador de un chat de Grill Me guarda lo elegido en una ronda (`round`, `picks`), no respuestas",
		"a draft holds at most %d questions":                                                 "un borrador guarda como mucho %d preguntas",
		"an answer's verdict is accepted or override":                                        "el veredicto de una respuesta es accepted u override",
		"an answer is over %d characters":                                                    "una respuesta pasa de %d caracteres",
		"say which round the picks are for (`round`)":                                        "di de qué ronda es lo elegido (`round`)",
		"that round does not exist":                                                          "esa ronda no existe",
		"a question's id is 1 to %d characters":                                              "el id de una pregunta tiene de 1 a %d caracteres",
		// attachments.go
		"say which attachment: `project`+`path` (assets/…), `idea`+`file`, `space` or `inventory`": "di cuál adjunto: `project`+`path` (assets/…), `idea`+`file`, `space` o `inventory`",
		"a project attachment lives in assets/ (images, pdf, txt, csv, json)":                      "un adjunto de proyecto vive en assets/ (imágenes, pdf, txt, csv, json)",
		"there is no %s in %s":                                 "no hay %s en %s",
		"the idea has no file %q: dump_read says which it has": "la idea no tiene un archivo %q: dump_read dice cuáles tiene",
		"My space":          "Mi espacio",
		"«%s» has no image": "«%s» no tiene imagen",
		"inventory «%s»":    "inventario «%s»",
		"`where` is project, idea, space or inventory":                                              "`where` es project, idea, space o inventory",
		"the file %s is no longer there":                                                            "el archivo %s ya no está",
		"say where it is uploaded: `project`, `idea` or `space`":                                    "di a dónde se sube: `project`, `idea` o `space`",
		"this link was already used or expired: ask for another with attachment_read":               "este enlace ya se usó o venció: pide otro con attachment_read",
		"this link was already used or expired: ask for another with attachment_upload":             "este enlace ya se usó o venció: pide otro con attachment_upload",
		"could not read the file (at most %d bytes)":                                                "no se pudo leer el archivo (máximo %d bytes)",
		"send the file as `file`: curl -F file=@path":                                               "manda el archivo como `file`: curl -F file=@ruta",
		"the file is over %d bytes":                                                                 "el archivo pasa de %d bytes",
		"assets/ holds images (png, jpg, gif, webp, svg, avif) and documents (pdf, txt, csv, json)": "assets/ guarda imágenes (png, jpg, gif, webp, svg, avif) y documentos (pdf, txt, csv, json)",
		"cite it in the thread's document with document_edit: %s":                                   "cítalo en el documento del hilo con document_edit: %s",
		"the idea did not accept the file (png, jpg, webp, gif or avif, up to 10 MB): %v":           "la idea no aceptó el archivo (png, jpg, webp, gif o avif, hasta 10 MB): %v",
		// board.go
		"scope is empty or shared": "scope es vacío o shared",
		// documents.go
		"could not read": "no se pudo leer",
		"the README is the project's front page: it is not renamed":       "el README es la portada del proyecto: no se renombra",
		"a thread's document is named like the thread: rename the thread": "el documento de un hilo se llama como el hilo: renombra el hilo",
		"only wiki pages and a thread's files are renamed":                "sólo se renombran páginas de la wiki y archivos de un hilo",
		"the file keeps its extension (%s)":                               "el archivo conserva su extensión (%s)",
		"a thread's file stays in its folder (%s)":                        "un archivo de un hilo se queda en su carpeta (%s)",
		"%q is not a place for this file":                                 "%q no es un lugar para este archivo",
		"that file does not exist":                                        "ese archivo no existe",
		"there is already a file at %s":                                   "ya hay un archivo en %s",
		// ops.go
		"a module hangs from an objective of its project's team": "un módulo cuelga de un objetivo del equipo de su proyecto",
		"an idea goes to the Dump of a team you are part of":     "una idea va al Dump de un equipo del que eres parte",
		"a project is born in a team you are part of":            "un proyecto nace en un equipo del que eres parte",
		// sequence.go
		// templates.go
		"a template needs a name (and cannot be called «%s»)": "una plantilla necesita un nombre (y no puede llamarse «%s»)",
		"the team has no template %q; it has: %s (or %s)":     "el equipo no tiene la plantilla %q; tiene: %s (o %s)",
		// migrations/1788573500_comments_to_notes.go
		"Comments on %s, kept as a note when comments were retired.": "Comentarios en %s, guardados como nota cuando se retiraron los comentarios.",
	})
}
