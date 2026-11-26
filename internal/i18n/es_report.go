package i18n

// Spanish for the Report (internal/report): its operations, their parameters
// and errors, and the collect prompt's entry. Keys are the English source
// exactly as written in the code.

func init() {
	Add(ES, map[string]string{
		"there is no such Report":                                    "no existe ese Reporte",
		"only its person answers and publishes a Report":             "solo su persona responde y publica un Reporte",
		"this Report is already published":                           "este Reporte ya está publicado",
		"an item goes to a thread, a new thread or the Dump, not %q": "un elemento va a un hilo, a un hilo nuevo o al Dump, no a %q",
		"there is no bubble %q for the new thread":                   "no hay burbuja %q para el hilo nuevo",
		"a new thread needs its bubble or its project":               "un hilo nuevo necesita su burbuja o su proyecto",
		"that question has no choice %q":                             "esa pregunta no tiene la opción %q",
		"answer the required questions first: %s":                    "primero responde las preguntas obligatorias: %s",
		"only the team's leads read its people's Reports":            "solo los leads del equipo leen los Reportes de su gente",
		"the day is written 2026-11-26":                              "el día se escribe 2026-11-26",
		"a draft has at most 60 items and 10 questions":              "un borrador tiene como mucho 60 elementos y 10 preguntas",
		"checkout_at is an RFC 3339 time":                            "checkout_at es una hora RFC 3339",
		"no open thread %q of yours":                                 "no tienes un hilo abierto %q",
		"the Report of %s is already published":                      "el Reporte de %s ya está publicado",
		"Reports":                                                    "Reportes",
		"Report context":                                             "Contexto del Reporte",
		"Submit a Report draft":                                      "Enviar un borrador de Reporte",
		"Read a Report":                                              "Leer un Reporte",
		"Answer a Report question":                                   "Responder una pregunta del Reporte",
		"Publish a Report":                                           "Publicar un Reporte",
		"List Reports":                                               "Listar Reportes",
		"What the checkout collect needs to draft your Report: the prompt, the shape of the answer and your open threads with their open checkboxes. `bw collect` calls it; an agent does not.":                                                                                       "Lo que la recolección de salida necesita para redactar tu Reporte: el prompt, la forma de la respuesta y tus hilos abiertos con sus casillas abiertas. Lo llama `bw collect`; un agente no.",
		"Adds one machine's draft to your Report of that day (one per person per day; each machine adds a part). It waits for your answers until its expiry, then the recommendations are applied. It warms nothing: publishing it does, through the threads. `bw collect` calls it.": "Agrega el borrador de una máquina a tu Reporte de ese día (uno por persona por día; cada máquina agrega una parte). Espera tus respuestas hasta que caduca; entonces se aplican las recomendaciones. No calienta nada: publicarlo sí, a través de los hilos. Lo llama `bw collect`.",
		"A Report: its summary, items (what changed and what publishing writes), questions and answers. Yours, or of someone in a team you lead.":                                                                                                                                     "Un Reporte: su resumen, sus elementos (qué cambió y qué escribe publicarlo), preguntas y respuestas. El tuyo, o el de alguien de un equipo que diriges.",
		"Answers one of your Report's questions with one of its choices. Only its person answers.":                                                                                                                                                                                    "Responde una de las preguntas de tu Reporte con una de sus opciones. Solo su persona responde.",
		"Publishes your Report once its required questions are answered: each item is written to its thread (a Logbook line, its checkboxes, its state), opens a new thread or goes to the Dump. Unanswered optional questions take their recommendation.":                            "Publica tu Reporte una vez respondidas sus preguntas obligatorias: cada elemento se escribe en su hilo (una línea de bitácora, sus casillas, su estado), abre un hilo nuevo o va al Dump. Las preguntas opcionales sin respuesta toman su recomendación.",
		"Your Reports of the last days, or with `team` (one you lead) those of its people.":                                                                                                                                                                                           "Tus Reportes de los últimos días o, con `team` (uno que diriges), los de su gente.",
		"the person's day, as their machine counts it: 2026-11-26":                              "el día de la persona, como lo cuenta su máquina: 2026-11-26",
		"the machine that collected":                                                            "la máquina que recolectó",
		"what drafted it: the AI CLI and its version":                                           "qué lo redactó: la CLI de IA y su versión",
		"when the collect ran (RFC 3339); empty is now. The Report waits for answers from then": "cuándo corrió la recolección (RFC 3339); vacío es ahora. El Reporte espera respuestas desde entonces",
		"what was read, in a few words each (never the content)":                                "qué se leyó, en pocas palabras cada cosa (nunca el contenido)",
		"the AI's draft, in the shape report_context gives":                                     "el borrador de la IA, con la forma que da report_context",
		"the Report's id": "el id del Reporte",
		"or your own of that day (2026-11-26); neither: your newest":          "o el tuyo de ese día (2026-11-26); ninguno: el más reciente",
		"a team you lead (id or name): its people's Reports; empty: your own": "un equipo que diriges (id o nombre): los Reportes de su gente; vacío: los tuyos",
		"how many days back (14 if you omit it, at most 90)":                  "cuántos días atrás (14 si lo omites, como mucho 90)",
		"this instance does not serve devices: set BUBBLE_MQTT_ADDR":          "esta instancia no atiende dispositivos: configura BUBBLE_MQTT_ADDR",
		"there is no such device":                                             "no existe ese dispositivo",
		"a Report waits %d to %d minutes":                                     "un Reporte espera de %d a %d minutos",
		"Checkout collect":                                                    "Recolección de salida",
		"What the AI on a person's machine reads to draft their Report from git, their AI sessions and their thread copies. The shape of the answer is fixed by the server.": "Lo que lee la IA en la máquina de una persona para redactar su Reporte a partir de git, sus sesiones de IA y sus copias de hilos. La forma de la respuesta la fija el servidor.",
	})
}
