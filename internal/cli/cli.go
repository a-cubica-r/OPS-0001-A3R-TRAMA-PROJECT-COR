// Package cli implements the command-line dispatch. It is the only package
// that writes to the output and fixes the process exit code.
package cli

import (
	"errors"
	"fmt"
	"io"
	"runtime"

	"github.com/a-cubica-r/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/config"
	"github.com/a-cubica-r/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/failure"
	"github.com/a-cubica-r/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/grammar"
	"github.com/a-cubica-r/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/i18n"
	"github.com/a-cubica-r/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/version"
)

// Run executes the command line in args and returns the process exit code.
//
// env is the environment reader (os.Getenv in production); it is injected so
// that tests never mutate the process environment. Normal output goes to
// stdout; errors always go to stderr, translated with i18n.
//
// A configuration that cannot be read never aborts the command: it is ignored
// with one warning, Default is used for the language, and the command keeps its
// own exit code. Writing with config :lang refuses to overwrite it.
func Run(args []string, env func(string) string, stdout, stderr io.Writer) int {
	inv, parseErr := grammar.Parse(args)
	flagLang := inv.Global.Lang
	envLang := env("TRAMA_LANG")

	dir, dirErr := config.Dir(runtime.GOOS, env)
	cfg := config.Default()
	var loadErr error
	configPath := ""
	if dirErr == nil {
		configPath = config.Path(dir)
		loaded, err := config.Load(dir)
		if err != nil {
			loadErr = err
		} else {
			cfg = loaded
		}
	}

	lang, origin := config.ResolveLang(flagLang, envLang, cfg.Lang)
	if loadErr != nil {
		warnConfigIgnored(stderr, lang, configPath, loadErr)
	}

	switch {
	case inv.Global.Help:
		writeHelp(stdout, lang)
		return 0
	case inv.Global.Version:
		writeVersion(stdout, lang)
		return 0
	case parseErr != nil:
		return fail(stderr, lang, parseErr)
	case inv.Subject == "" || len(inv.Actions) == 0:
		writeHelp(stdout, lang)
		return 0
	}

	if inv.Subject == "config" && inv.Actions[0].Name == "lang" {
		return runConfigLang(inv.Actions[0], dir, dirErr, loadErr, configPath, cfg, lang, origin, stdout, stderr)
	}

	action := inv.Actions[0]
	return fail(stderr, lang, failure.New(failure.CodeCLINotImplemented, "error.cli.not_implemented",
		map[string]string{"subject": inv.Subject, "action": ":" + action.Name}))
}

// runConfigLang shows the effective language or saves a new one.
func runConfigLang(action grammar.Action, dir string, dirErr, loadErr error, configPath string, cfg config.Config, lang string, origin config.Origin, stdout, stderr io.Writer) int {
	if action.Arg == nil {
		originText := i18n.T(lang, "cli.lang.origin."+string(origin), nil)
		fmt.Fprintln(stdout, i18n.T(lang, "cli.lang.show", map[string]string{
			"lang":   lang,
			"origin": originText,
		}))
		return 0
	}

	value := *action.Arg
	if !i18n.Supported(value) {
		return fail(stderr, lang, failure.New(failure.CodeConfigInvalidLang, "error.config.invalid_lang",
			map[string]string{"lang": value}))
	}
	if dirErr != nil {
		return fail(stderr, lang, dirErr)
	}
	if loadErr != nil {
		if failure.Is(loadErr, failure.CodeFormatNewer) {
			return fail(stderr, lang, loadErr)
		}
		return fail(stderr, lang, failure.New(failure.CodeConfigUnreadable, "error.config.unreadable",
			map[string]string{"file": configPath}))
	}

	if cfg.Format == 0 {
		cfg.Format = config.SupportedFormat
	}
	cfg.Lang = value
	if err := config.Save(dir, cfg); err != nil {
		return fail(stderr, lang, err)
	}

	fmt.Fprintln(stdout, i18n.T(value, "cli.lang.set", map[string]string{"lang": value}))
	return 0
}

// warnConfigIgnored writes one translated warning; the error is data, not an
// instruction, and the reason is the original error translated.
func warnConfigIgnored(stderr io.Writer, lang, path string, err error) {
	fmt.Fprintln(stderr, i18n.T(lang, "cli.config.ignored", map[string]string{
		"file":   path,
		"reason": errorText(lang, err),
	}))
}

// errorText translates a failure error; a non-failure error is returned as-is
// (it is a programming error, not a user message).
func errorText(lang string, err error) string {
	var ferr *failure.Error
	if errors.As(err, &ferr) {
		return i18n.T(lang, ferr.Key, ferr.Params)
	}
	return err.Error()
}

// writeHelp prints the help text in lang.
func writeHelp(w io.Writer, lang string) {
	fmt.Fprintln(w, i18n.T(lang, "cli.help", nil))
}

// writeVersion prints the version in lang.
func writeVersion(w io.Writer, lang string) {
	fmt.Fprintln(w, i18n.T(lang, "cli.version", map[string]string{"version": version.Version}))
}

// fail prints a translated failure to stderr and returns its exit code.
func fail(stderr io.Writer, lang string, err error) int {
	var ferr *failure.Error
	if !errors.As(err, &ferr) {
		fmt.Fprintln(stderr, err)
		return 1
	}

	fmt.Fprintln(stderr, i18n.T(lang, ferr.Key, ferr.Params))
	return exitCode(ferr)
}

// exitCode maps a failure to the process exit code: usage errors return 2;
// any other error returns 1. E_CONFIG_INVALID_LANG is a bad argument value and
// returns 2; E_CONFIG_NO_DIR, E_CONFIG_UNREADABLE and the format/store/migrate
// errors return 1.
func exitCode(err *failure.Error) int {
	switch err.Code {
	case failure.CodeCLIUnknownSubject,
		failure.CodeCLIUnknownAction,
		failure.CodeCLIUnknownFlag,
		failure.CodeCLIMissingAction,
		failure.CodeCLIMissingValue,
		failure.CodeCLIArgPosition,
		failure.CodeCLITooManyArgs,
		failure.CodeCLIMissingArg,
		failure.CodeCLIMultipleActions,
		failure.CodeCLIDuplicateFlag,
		failure.CodeCLIInvalidValue,
		failure.CodeConfigInvalidLang:
		return 2
	default:
		return 1
	}
}
