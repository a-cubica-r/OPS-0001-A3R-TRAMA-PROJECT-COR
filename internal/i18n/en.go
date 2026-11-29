package i18n

// en holds the English messages.
var en = map[string]string{
	"cli.version": "trama {version}",
	"cli.help": "Usage: trama <command> [options]\n\n" +
		"Options:\n" +
		"  --help          Show this help\n" +
		"  --version       Show the version\n" +
		"  --lang <code>   Set the language (en, es)",
	"error.cli.unknown_action":   "unknown action: {action}",
	"error.cli.unknown_subject":  "unknown subject: {subject}",
	"error.cli.unknown_flag":     "unknown flag: {flag}",
	"error.cli.missing_action":   "missing action for subject: {subject}",
	"error.cli.missing_value":    "missing value for flag: {flag}",
	"error.cli.arg_position":     "modifier after the argument: {flag}",
	"error.cli.too_many_args":    "too many arguments",
	"error.cli.missing_arg":      "missing argument for {subject} {action}",
	"error.cli.multiple_actions": "multiple actions are not supported yet",
	"error.cli.duplicate_flag":   "duplicate flag: {flag}",
	"error.cli.invalid_value":    "invalid value for {flag}: {value}",
	"error.cli.not_implemented":  "command not implemented yet: {subject} {action}",
	"error.url.invalid":          "invalid repository URL",
	"error.url.scheme":           "unsupported repository URL scheme: {scheme}",
	"error.format.invalid":       "invalid file format: {file}",
	"error.format.newer":         "file {file} uses format {found}, newer than supported {supported}",
	"error.store.read":           "could not read {file}",
	"error.store.write":          "could not write {file}",
	"error.store.not_found":      "file not found: {file}",
	"error.project.not_found":    "no project found from {path}",
	"error.migrate.missing":      "missing migration for {kind} from format {from}",
	"error.migrate.broken":       "broken migration for {kind} from format {from}",
	"error.config.invalid_lang":  "invalid language: {lang}",
	"error.config.no_dir":        "cannot determine the configuration directory",
	"error.config.unreadable":    "cannot read configuration {file}: fix or delete it before changing the language",
	"cli.config.ignored":         "ignoring configuration {file}: {reason}",
	"cli.lang.show":              "language: {lang} (from {origin})",
	"cli.lang.set":               "interface language set to {lang}",
	"cli.lang.origin.flag":       "flag",
	"cli.lang.origin.env":        "environment",
	"cli.lang.origin.config":     "config",
	"cli.lang.origin.default":    "default",
}
