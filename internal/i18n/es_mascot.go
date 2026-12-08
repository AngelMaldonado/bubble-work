package i18n

// Spanish for project mascots: drawing them through the instance's image
// model and choosing one. Keys are the English source exactly as written in
// the code.

func init() {
	Add(ES, map[string]string{
		"a project's mascot is drawn by whoever may rename it: a lead of the project or of its team": "la mascota de un proyecto la dibuja quien puede renombrarlo: un lead del proyecto o de su equipo",
		"the instance has no image model: a global lead sets one in Settings → AI":                   "la instancia no tiene modelo de imágenes: un lead global lo pone en Ajustes → IA",
		"that mascot is not one of this project's":                                                   "esa mascota no es de este proyecto",
		"say the change in fewer words (up to 2000 characters)":                                      "di el cambio en menos palabras (hasta 2000 caracteres)",
		"say what to change":                               "di qué cambiar",
		"that mascot has no drawing to change":             "esa mascota no tiene dibujo que cambiar",
		"that mascot has no drawing to make variants of":   "esa mascota no tiene dibujo del que hacer variantes",
		"it is still being drawn: its variants come after": "aún se está dibujando: sus variantes vienen después",
		"make its four variants before choosing it":        "haz sus cuatro variantes antes de elegirla",
		"the proxy answered with no image":                 "el proxy contestó sin imagen",
		"the proxy's image is not valid base64: %v":        "la imagen del proxy no es base64 válido: %v",
		"the proxy's image could not be read: %v":          "no se pudo leer la imagen del proxy: %v",
		"the URL, the key or the image model is missing":   "falta la URL, la clave o el modelo de imágenes",
	})
}
