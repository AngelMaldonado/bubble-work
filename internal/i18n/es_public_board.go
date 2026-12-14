package i18n

// Spanish for per-team public boards: configuration, token rotation and
// standalone view access. Keys are the English source exactly as written.

func init() {
	Add(ES, map[string]string{
		"only a lead of the team configures its public board":    "solo un lead del equipo configura su tablero público",
		"a personal team cannot have a public board":             "un equipo personal no puede tener tablero público",
		"unknown band %q: use hot, dormant, rip or closed":       "banda desconocida %q: usa hot, dormant, rip o closed",
		"project %q does not belong to this team":                "el proyecto %q no pertenece a este equipo",
		"invalid or disabled public board token":                 "token de tablero público inválido o desactivado",
		"the standalone public view is turned off for this team": "la vista pública independiente está desactivada para este equipo",
	})
}
