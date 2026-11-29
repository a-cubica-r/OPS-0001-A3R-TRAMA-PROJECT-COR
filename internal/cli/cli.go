// Package cli implements the command-line dispatch. It is the only package
// that writes to the output and fixes the process exit code.
package cli

import (
	"fmt"
	"io"
	"strings"

	"github.com/a-cubica-r/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/failure"
	"github.com/a-cubica-r/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/i18n"
	"github.com/a-cubica-r/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/version"
)

// request is a terminal global request: help or version.
type request int

const (
	requestNone request = iota
	requestHelp
	requestVersion
)

// subjects are the subjects defined by the specification. Their actions are
// not implemented yet in M0.
var subjects = map[string]struct{}{
	"project":   {},
	"repo":      {},
	"agent":     {},
	"loom":      {},
	"skill":     {},
	"knowledge": {},
	"config":    {},
}

// Run executes the command line in args and returns the process exit code.
//
// env is the environment reader (os.Getenv in production); it is injected so
// that tests never mutate the process environment. Normal output goes to
// stdout; errors always go to stderr, translated with i18n.
func Run(args []string, env func(string) string, stdout, stderr io.Writer) int {
	p := parseArgs(args)
	lang := i18n.ResolveLang(p.langFlag, env("TRAMA_LANG"))

	switch {
	case p.request == requestHelp:
		writeHelp(stdout, lang)
		return 0
	case p.request == requestVersion:
		fmt.Fprintln(stdout, i18n.T(lang, "cli.version", map[string]string{"version": version.Version}))
		return 0
	case p.missingValue != "":
		return fail(stderr, lang, failure.New(failure.CodeCLIMissingValue, "error.cli.missing_value",
			map[string]string{"flag": p.missingValue}))
	case p.unknownFlag != "":
		return fail(stderr, lang, failure.New(failure.CodeCLIUnknownFlag, "error.cli.unknown_flag",
			map[string]string{"flag": p.unknownFlag}))
	case len(p.positionals) == 0:
		writeHelp(stdout, lang)
		return 0
	}

	subject := p.positionals[0]
	if _, ok := subjects[subject]; !ok {
		return fail(stderr, lang, failure.New(failure.CodeCLIUnknownSubject, "error.cli.unknown_subject",
			map[string]string{"subject": subject}))
	}

	// M0 has no actions: a known subject needs one, and every action is unknown.
	if len(p.positionals) < 2 || p.positionals[1] == "" {
		return fail(stderr, lang, failure.New(failure.CodeCLIMissingAction, "error.cli.missing_action",
			map[string]string{"subject": subject}))
	}
	return fail(stderr, lang, failure.New(failure.CodeCLIUnknownAction, "error.cli.unknown_action",
		map[string]string{"action": p.positionals[1]}))
}

// parsedArgs is the result of extracting the global flags from args.
type parsedArgs struct {
	langFlag     string
	request      request
	positionals  []string
	unknownFlag  string
	missingValue string
}

// parseArgs extracts the global flags. The first --help or --version wins; a
// --lang without a value, or with an explicit empty one, records a missing
// value (an unsupported language is still ignored).
func parseArgs(args []string) parsedArgs {
	var p parsedArgs

	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--help":
			if p.request == requestNone {
				p.request = requestHelp
			}
		case arg == "--version":
			if p.request == requestNone {
				p.request = requestVersion
			}
		case arg == "--lang":
			if i+1 >= len(args) || args[i+1] == "" {
				if p.missingValue == "" {
					p.missingValue = arg
				}
				if i+1 < len(args) {
					i++
				}
			} else {
				p.langFlag = args[i+1]
				i++
			}
		case strings.HasPrefix(arg, "--lang="):
			value := strings.TrimPrefix(arg, "--lang=")
			if value == "" {
				if p.missingValue == "" {
					p.missingValue = "--lang"
				}
			} else {
				p.langFlag = value
			}
		case strings.HasPrefix(arg, "-"):
			if p.unknownFlag == "" {
				p.unknownFlag = arg
			}
		default:
			p.positionals = append(p.positionals, arg)
		}
	}

	return p
}

// writeHelp prints the help text in lang.
func writeHelp(w io.Writer, lang string) {
	fmt.Fprintln(w, i18n.T(lang, "cli.help", nil))
}

// fail prints a translated failure to stderr and returns its exit code.
func fail(stderr io.Writer, lang string, err *failure.Error) int {
	fmt.Fprintln(stderr, i18n.T(lang, err.Key, err.Params))
	return exitCode(err)
}

// exitCode maps a failure to the process exit code: usage errors return 2;
// any other error returns 1.
func exitCode(err *failure.Error) int {
	switch err.Code {
	case failure.CodeCLIUnknownSubject, failure.CodeCLIUnknownAction, failure.CodeCLIUnknownFlag,
		failure.CodeCLIMissingAction, failure.CodeCLIMissingValue:
		return 2
	default:
		return 1
	}
}
