package i18n

// en holds the English messages.
var en = map[string]string{
	"cli.version": "trama {version}",
	"cli.help": "Usage: trama <command> [options]\n\n" +
		"Options:\n" +
		"  --help          Show this help\n" +
		"  --version       Show the version\n" +
		"  --lang <code>   Set the language (en, es)",
	"error.cli.unknown_action":  "unknown action: {action}",
	"error.cli.unknown_subject": "unknown subject: {subject}",
	"error.cli.unknown_flag":    "unknown flag: {flag}",
	"error.cli.missing_action":  "missing action for subject: {subject}",
	"error.cli.missing_value":   "missing value for flag: {flag}",
}
