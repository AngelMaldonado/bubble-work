package i18n

// Spanish for the GitHub connection and the wiki synced from GitHub
// (internal/bubble/wiki_github.go). Keys are the English source exactly as
// written in the code.
func init() {
	Add(ES, map[string]string{
		"only a lead of the project (or the global lead) connects GitHub":            "sólo un lead del proyecto (o el lead global) conecta GitHub",
		"this project has no GitHub token: a lead pastes one first":                  "este proyecto no tiene token de GitHub: primero un lead pega uno",
		"GitHub refused that token":                                                  "GitHub rechazó ese token",
		"could not reach GitHub: %v":                                                 "no se pudo hablar con GitHub: %v",
		"only a repository on github.com connects with the token":                    "sólo un repositorio de github.com se conecta con el token",
		"say the repository as owner/name":                                           "di el repositorio como dueño/nombre",
		"GitHub does not show %s to this token":                                      "GitHub no le muestra %s a este token",
		"GitHub did not accept the webhook on %s: %v":                                "GitHub no aceptó el webhook en %s: %v",
		"This page comes from GitHub (%s); change it there.":                         "Esta página viene de GitHub (%s); cámbiala allá.",
		"This project's wiki comes from GitHub (%s); change it with a commit there.": "La wiki de este proyecto viene de GitHub (%s); cámbiala con un commit allá.",
		"unlinked, but %s/ could not be deleted: %v":                                 "se quitó, pero %s/ no se pudo borrar: %v",
	})
}
