package i18n

// es holds the Spanish messages.
var es = map[string]string{
	"cli.version": "trama {version}",
	"cli.help": "Uso: trama <comando> [opciones]\n\n" +
		"Opciones:\n" +
		"  --help          Muestra esta ayuda\n" +
		"  --version       Muestra la versión\n" +
		"  --lang <code>   Fija el idioma (en, es)",
	"error.cli.unknown_action":   "acción desconocida: {action}",
	"error.cli.unknown_subject":  "sujeto desconocido: {subject}",
	"error.cli.unknown_flag":     "opción desconocida: {flag}",
	"error.cli.missing_action":   "falta la acción para el sujeto: {subject}",
	"error.cli.missing_value":    "falta el valor para la opción: {flag}",
	"error.cli.arg_position":     "modificador después del argumento: {flag}",
	"error.cli.too_many_args":    "demasiados argumentos",
	"error.cli.missing_arg":      "falta el argumento para {subject} {action}",
	"error.cli.multiple_actions": "aún no se admiten varias acciones",
	"error.cli.duplicate_flag":   "opción repetida: {flag}",
	"error.cli.invalid_value":    "valor no válido para {flag}: {value}",
	"error.cli.not_implemented":  "comando aún no implementado: {subject} {action}",
	"error.url.invalid":          "URL de repositorio no válida",
	"error.url.scheme":           "esquema de URL de repositorio no soportado: {scheme}",
	"error.format.invalid":       "formato de archivo no válido: {file}",
	"error.format.newer":         "el archivo {file} usa el formato {found}, más nuevo que el soportado {supported}",
	"error.store.read":           "no se pudo leer {file}",
	"error.store.write":          "no se pudo escribir {file}",
	"error.store.not_found":      "no se encontró el archivo: {file}",
	"error.project.not_found":    "no se encontró un proyecto desde {path}",
	"error.migrate.missing":      "falta la migración para {kind} desde el formato {from}",
	"error.migrate.broken":       "migración rota para {kind} desde el formato {from}",
	"error.config.invalid_lang":  "idioma no válido: {lang}",
	"error.config.no_dir":        "no se pudo determinar el directorio de configuración",
	"error.config.unreadable":    "no se puede leer la configuración {file}: corrígela o bórrala antes de cambiar el idioma",
	"cli.config.ignored":         "se ignora la configuración {file}: {reason}",
	"cli.lang.show":              "idioma: {lang} (desde {origin})",
	"cli.lang.set":               "idioma de la interfaz fijado en {lang}",
	"cli.lang.origin.flag":       "bandera",
	"cli.lang.origin.env":        "entorno",
	"cli.lang.origin.config":     "configuración",
	"cli.lang.origin.default":    "por defecto",
}
