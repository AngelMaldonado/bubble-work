// L10n: BubbleBar's text follows the system language.
//
// The code says everything in English; `L("English")` returns the Spanish
// below when macOS prefers Spanish, and the English otherwise (or when a
// translation is missing). Text with values is a format string, with the same
// placeholders in both languages: `String(format: L("%ld question(s)"), n)`.

import Foundation

let appLanguage: String = (Locale.preferredLanguages.first ?? "en").lowercased().hasPrefix("es") ? "es" : "en"

func L(_ en: String) -> String {
    appLanguage == "es" ? (spanish[en] ?? en) : en
}

private let spanish: [String: String] = [
    // main.swift: client and devices
    "connected": "conectado",
    "seen %@": "visto %@",
    "never connected": "nunca se conectó",
    "token rejected (%ld)": "token rechazado (%ld)",
    "empty response": "respuesta vacía",
    "unreadable JSON-RPC from %@": "JSON-RPC ilegible en %@",
    "unexpected payload from %@": "payload inesperado en %@",
    "unexpected project_list": "project_list inesperado",
    "no data": "sin datos",

    // main.swift: logins
    "Not signed in": "Sin sesión",
    "Looking for a session…": "Buscando sesión…",
    "Not signed in: use “Detect sessions”": "Sin sesión: usa «Detectar sesiones»",
    "Connected to %@": "Conectado a %@",
    "%ld sessions added": "%ld sesiones añadidas",
    "I found no Bubble Work session in Claude Code, Codex, Claude Desktop, Antigravity, Gemini CLI, Cursor, VS Code, Windsurf, opencode, pi or Zed.":
        "No encontré una sesión de Bubble Work en Claude Code, Codex, Claude Desktop, Antigravity, Gemini CLI, Cursor, VS Code, Windsurf, opencode, pi ni Zed.",
    "Nothing new": "Nada nuevo",
    "You already follow every session found:\n": "Ya sigues todas las sesiones encontradas:\n",
    "Found %ld new Bubble Work session(s), but none answered:\n": "Encontré %ld sesión(es) nuevas de Bubble Work, pero ninguna respondió:\n",
    "Add a Bubble Work instance. The ones you already follow stay.": "Añade una instancia de Bubble Work. Las que ya sigues se quedan.",
    "The address “%@” is not valid.": "La dirección «%@» no es válida.",
    "The token must start with bw_.": "El token debe empezar con bw_.",
    "typed in by hand": "introducida a mano",
    "%@ did not accept the connection: %@": "%@ no aceptó la conexión: %@",

    // main.swift: Reports
    " · publishes on its own at %@": " · se publica solo a las %@",
    "📝 Your Report for %@ is waiting": "📝 Tu Reporte del %@ espera",
    "Ready to publish": "Listo para publicar",
    "%ld question(s), %ld required": "%ld pregunta(s), %ld obligatoria(s)",
    "📝 Report for %@: ": "📝 Reporte del %@: ",
    "ready to publish": "listo para publicar",
    "%ld question(s)": "%ld pregunta(s)",
    "Publish…": "Publicar…",
    "Answer here…": "Responder aquí…",
    "Open on the web": "Abrir en la web",
    "Required.": "Obligatoria.",
    "Optional: if you don't answer, the recommended choice is taken.": "Opcional: si no respondes, se toma la recomendada.",
    "%@ (recommended)": "%@ (recomendada)",
    "Later": "Después",
    "Could not answer": "No se pudo responder",
    "Publish your Report for %@?": "¿Publicar tu Reporte del %@?",
    "Each item is written to its thread (its logbook, its checkboxes, its state). Optional questions left unanswered take their recommendation.":
        "Cada elemento se escribe en su hilo (su bitácora, sus casillas, su estado). Las preguntas opcionales sin respuesta toman su recomendación.",
    "Publish": "Publicar",
    "Report published": "Reporte publicado",
    "It was written to your threads.": "Se escribió en tus hilos.",
    "Could not publish": "No se pudo publicar",

    // main.swift: waiting for you (grills, Grill Me)
    "%ld question(s) waiting": "%ld pregunta(s) esperando",
    "🔥 %@ is grilling you": "🔥 %@ te está haciendo grill",
    "%@'s agent is waiting": "El agente de %@ está esperando",
    "🔥 A grill waits for your answers": "🔥 Un grill espera tus respuestas",
    "Your agent is waiting": "Tu agente está esperando",
    "…and %ld more": "…y %ld más",
    " · %ld grill(s) waiting": " · %ld grill(s) esperando",

    // main.swift: notifications and the icon's tooltip
    "🫧 New bubble": "🫧 Nueva burbuja",
    "🧵 New thread": "🧵 Nuevo hilo",
    " · %ld offline": " · %ld sin conexión",
    "Bubble Work — offline (%@)": "Bubble Work — sin conexión (%@)",
    "Bubble Work — %ld without an owner, needs a decision": "Bubble Work — %ld sin dueño pide decisión",
    "Bubble Work — %ld producing 🔥": "Bubble Work — %ld produciendo 🔥",
    "Bubble Work — all calm": "Bubble Work — todo en calma",
    "Bubble Work — no open bubbles": "Bubble Work — sin burbujas abiertas",
    "Bubble Work — offline": "Bubble Work — sin conexión",

    // main.swift: the menu
    "Offline": "Sin conexión",
    "Notifications paused · updated %@": "Avisos en pausa · actualizado %@",
    "Connected · updated %@": "Conectado · actualizado %@",
    "Detect sessions": "Detectar sesiones",
    "Add session with token…": "Añadir sesión con token…",
    "Try the questions": "Probar las preguntas",
    "today": "hoy",
    "Is the checkout redesign done, or still in progress?": "¿El rediseño del checkout está terminado o sigue en curso?",
    "The commit says done, but the thread still has two open boxes.": "El commit dice que está hecho, pero el hilo aún tiene dos casillas abiertas.",
    "Done": "Terminado",
    "Ticks the two boxes and moves the thread to review": "Marca las dos casillas y pasa el hilo a revisión",
    "In progress": "En curso",
    "Only the logbook line": "Solo la línea de bitácora",
    "Keep the idea about dark mode in the Dump?": "¿Guardar la idea del modo oscuro en el Dump?",
    "Keep it": "Guardarla",
    "It goes to the Dump": "Va al Dump",
    "Drop it": "Descartarla",
    "Nothing is written": "No se escribe nada",
    "Test: answered later": "Prueba: respondida después",
    "A real Report would keep waiting. Nothing was sent.": "Un Reporte real seguiría esperando. No se envió nada.",
    "Test: published": "Prueba: publicado",
    "Test: not published yet": "Prueba: aún sin publicar",
    "This was a test: nothing was sent.": "Esto fue una prueba: no se envió nada.",
    "Other…": "Otra…",
    "In your own words. The question's items keep their draft, with your words on their Logbook line.": "Con tus palabras. Los elementos de la pregunta conservan su borrador, con tus palabras en su línea de bitácora.",
    "In your own words…": "Con tus palabras…",
    "Save": "Guardar",
    "Back": "Volver",
    "Collectors": "Recolectores",
    "Health": "Salud",
    "Send a test": "Enviar una prueba",
    "Open Settings → Agent": "Abrir Ajustes → Agente",
    "macOS has not asked yet.": "macOS todavía no ha preguntado.",
    "Allow notifications…": "Permitir avisos…",
    "Open Notification Settings": "Abrir Ajustes de Notificaciones",
    "BubbleBar test": "Prueba de BubbleBar",
    "Notifications reach you. A waiting Report will look like this.": "Los avisos te llegan. Un Reporte que espera se verá así.",
    "Check": "Revisar",
    "Not signed in to any instance": "Sin sesión en ninguna instancia",
    "%@ does not answer": "%@ no responde",
    "%@ answers": "%@ responde",
    "Its token reads your Reports": "Su token lee tus Reportes",
    "Its token cannot read Reports": "Su token no puede leer Reportes",
    "It is a lean token: log in with bw login, or make it full in Settings → Agent.": "Es un token ligero: inicia sesión con bw login, o hazlo completo en Ajustes → Agente.",
    "Collectors: %ld of %ld online": "Recolectores: %ld de %ld conectados",
    "Notifications are allowed": "Los avisos están permitidos",
    "Notifications are not allowed": "Los avisos no están permitidos",
    "Allow them in System Settings → Notifications → BubbleBar.": "Permítelos en Ajustes del Sistema → Notificaciones → BubbleBar.",
    "bw is not installed": "bw no está instalado",
    "See Terminal → Show me how.": "Mira Terminal → Mostrarme cómo.",
    "bw doctor passes": "bw doctor pasa",
    "bw doctor finds problems": "bw doctor encuentra problemas",
    "bw doctor did not run": "bw doctor no se pudo correr",
    "The checkout collect runs at %@": "La recolección de salida corre a las %@",
    "The checkout collect is not scheduled": "La recolección de salida no tiene horario",
    "bw collect schedule 18:30": "bw collect schedule 18:30",
    "Collectors (%ld/%ld online)": "Recolectores (%ld/%ld conectados)",
    "No collectors": "Ningún recolector",
    "Manage on the web…": "Gestionar en la web…",
    "Settings…": "Ajustes…",
    "Refresh now": "Actualizar ahora",
    "Quit": "Salir",
    "Account settings…": "Ajustes de la cuenta…",
    "Log out": "Cerrar sesión",
    "Session: %@": "Sesión: %@",
    "No open bubbles": "Sin burbujas abiertas",
    "No projects": "Sin proyectos",

    // main.swift: Settings' how-to dialogs
    "The checkout collect": "La recolección de salida",
    "Every day, at your checkout time, bw reads what happened on this Mac (git, your AI sessions, the terminal) and an AI drafts your Report.\n\nIn the terminal:\n    bw collect schedule 18:30\n\nTo try it without sending anything:\n    bw collect now --dry":
        "Cada día, a tu hora de salida, bw lee lo que pasó en esta Mac (git, tus sesiones de IA, la terminal) y una IA redacta tu Reporte.\n\nEn la terminal:\n    bw collect schedule 18:30\n\nPara probarla sin enviar nada:\n    bw collect now --dry",
    "https://<your instance>": "https://<tu instancia>",
    "bw in the terminal": "bw en la terminal",
    "Install it from your instance:\n    curl -fsSL %@/bw/install | sh\n\nThen:\n    bw login %@\n    bw doctor\n\nWith bw, your agents write threads without spending context (/bubble).":
        "Instálalo desde tu instancia:\n    curl -fsSL %@/bw/install | sh\n\nLuego:\n    bw login %@\n    bw doctor\n\nCon bw, tus agentes escriben los hilos sin gastar contexto (/bubble).",

    // Login.swift
    "saved": "guardada",
    "Sign in to Bubble Work": "Iniciar sesión en Bubble Work",
    "\n\nPaste your instance's address and one of your tokens (it starts with bw_; you create it in Settings → Agent).":
        "\n\nPega la dirección de tu instancia y un token tuyo (empieza con bw_; se genera en Ajustes → Agente).",
    "Connect": "Conectar",
    "Cancel": "Cancelar",
    "https://bubble.example.com": "https://bubble.ejemplo.com",

    // Instance.swift
    "Loading…": "Cargando…",

    // BarViews.swift: menu header
    "Notifications on": "Avisos activos",
    "Notifications paused": "Avisos en pausa",

    // BarViews.swift: Settings page
    "General": "General",
    "New bubbles and threads": "Burbujas e hilos nuevos",
    "Reports waiting for answers": "Reportes que esperan respuesta",
    "At checkout, your Report waits for your answers before publishing on its own.":
        "Al hacer checkout, tu Reporte espera tus respuestas antes de publicarse solo.",
    "Grills waiting for your answers": "Grills que esperan tus respuestas",
    "Open BubbleBar at login":"Abrir BubbleBar al iniciar sesión",
    "Color icon": "Icono a color",
    "Refresh": "Actualizar",
    "Every 30 seconds": "Cada 30 segundos",
    "Every minute": "Cada minuto",
    "Every 5 minutes": "Cada 5 minutos",
    "Number on the icon": "Número en el icono",
    "Bubbles that need a decision": "Burbujas que necesitan una decisión",
    "Bubbles producing": "Burbujas produciendo",
    "None": "Ninguno",
    "%ld of %ld online": "%ld de %ld conectados",
    "Manage…": "Gestionar…",
    "Checkout": "Checkout",
    "Your Report is collected at %@": "Tu Reporte se recolecta a las %@",
    "Not scheduled": "Sin horario",
    "How…": "Cómo…",
    "Terminal": "Terminal",
    "bw: Bubble Work from the terminal.": "bw: Bubble Work desde la terminal.",
    "bw is not installed.": "bw no está instalado.",
    "Show me how": "Mostrarme cómo",

    // BarViews.swift: Accounts and About pages, the window
    "Not signed in. Sign in with `bw login`, or add one with its token.": "Sin sesión. Inicia sesión con `bw login`, o añade una con su token.",
    "Online": "Conectada",
    "Add session…": "Añadir sesión…",
    "Version %@": "Versión %@",
    "Your work in Bubble Work, from the menu bar.": "Tu trabajo en Bubble Work, desde la barra de menús.",
    "Accounts": "Cuentas",
    "Settings": "Ajustes",
    "About": "Acerca de",

    // Updater.swift and the update in the menu
    "%@ does not serve BubbleBar.": "%@ no ofrece BubbleBar.",
    "The download does not match its checksum: nothing was replaced.": "La descarga no coincide con su checksum: no se reemplazó nada.",
    "The download's signature does not verify: nothing was replaced.": "La firma de la descarga no se verifica: no se reemplazó nada.",
    "BubbleBar cannot replace itself in %@.": "BubbleBar no puede reemplazarse en %@.",
    "The download has no BubbleBar.app inside.": "La descarga no trae BubbleBar.app.",
    "%@ answered %ld": "%@ respondió %ld",
    "%@ failed (%d)": "%@ falló (%d)",
    "BubbleBar %@ is available": "BubbleBar %@ está disponible",
    "%@ runs it. Click to update; BubbleBar restarts.": "%@ ya la tiene. Haz clic para actualizar; BubbleBar se reinicia.",
    "Update BubbleBar to %@?": "¿Actualizar BubbleBar a %@?",
    "It downloads from %@, checks it against the instance's checksums and its signature, and restarts BubbleBar.": "Se descarga de %@, se verifica con los checksums de la instancia y con su firma, y BubbleBar se reinicia.",
    "Update": "Actualizar",
    "BubbleBar could not update": "BubbleBar no pudo actualizarse",
    "You can download it, quit BubbleBar and put the new one in its place.": "Puedes descargarla, salir de BubbleBar y poner la nueva en su lugar.",
    "Download it": "Descargarla",
    "Close": "Cerrar",
    "Update BubbleBar to %@…": "Actualizar BubbleBar a %@…",
    "Updating BubbleBar to %@…": "Actualizando BubbleBar a %@…",
    "You have %@": "Tienes %@",
    "BubbleBar's version": "Versión de BubbleBar",
]
