package i18n

// es holds the Spanish messages.
var es = map[string]string{
	"cli.version": "trama {version}",
	"cli.help": "Uso: trama <comando> [opciones]\n\n" +
		"Opciones:\n" +
		"  --help          Muestra esta ayuda\n" +
		"  --version       Muestra la versión\n" +
		"  --lang <code>   Fija el idioma (en, es)",
	"error.cli.unknown_action":  "acción desconocida: {action}",
	"error.cli.unknown_subject": "sujeto desconocido: {subject}",
	"error.cli.unknown_flag":    "opción desconocida: {flag}",
	"error.cli.missing_action":  "falta la acción para el sujeto: {subject}",
	"error.cli.missing_value":   "falta el valor para la opción: {flag}",
}
