// Package grammar parses the trama command line into an invocation.
//
// The command table is data (Commands), not a switch: adding an action from the
// specification is a table change. Parse is pure: it neither reads the
// environment, nor writes output, nor exits.
package grammar

import (
	"strings"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/failure"
)

// Globals are the global flags, accepted only before the subject.
type Globals struct {
	Help      bool
	Version   bool
	Colorfull bool
	Offcolor  bool
	JSON      bool
	Lang      string
}

// Invocation is a parsed command line.
type Invocation struct {
	Global  Globals
	Subject string
	Actions []Action
}

// Action is one parsed :action with its explicit modifiers and optional argument.
type Action struct {
	Name      string
	Modifiers map[string]string
	Arg       *string

	spec *ActionSpec
}

// ArgMode says whether an action takes an argument.
type ArgMode int

const (
	ArgNone ArgMode = iota
	ArgOptional
	ArgRequired
)

// ModifierSpec describes one --modifier of an action.
type ModifierSpec struct {
	Values     []string
	Default    string
	HasDefault bool
	Bool       bool
}

// ActionSpec describes one action in the command table.
type ActionSpec struct {
	Arg       ArgMode
	Modifiers map[string]ModifierSpec
}

// Commands is the command table: subject -> action -> specification.
//
// Modifiers are the only source of defaults; the actions are exactly the ones
// in SPEC §6. --dir defaults to "." and the caller resolves it against the
// process working directory.
var Commands = map[string]map[string]ActionSpec{
	"project": {
		"new":      {Arg: ArgRequired, Modifiers: map[string]ModifierSpec{"loom-remote": free()}},
		"join":     {Arg: ArgRequired, Modifiers: map[string]ModifierSpec{"from": choice("loom", "loom", "repo"), "dir": def(".")}},
		"link":     {Arg: ArgNone, Modifiers: map[string]ModifierSpec{"missing": choice("ask", "ask", "fetch", "abort")}},
		"unlink":   {Arg: ArgNone},
		"status":   {Arg: ArgNone},
		"doctor":   {Arg: ArgNone},
		"migrate":  {Arg: ArgNone, Modifiers: map[string]ModifierSpec{"dry-run": boolean()}},
		"builtins": {Arg: ArgNone, Modifiers: map[string]ModifierSpec{"disable": free(), "enable": free()}},
	},
	"loom": {
		"pull":     {Arg: ArgNone},
		"push":     {Arg: ArgNone, Modifiers: map[string]ModifierSpec{"message": free()}},
		"relocate": {Arg: ArgRequired, Modifiers: map[string]ModifierSpec{"dry-run": boolean(), "from": free()}},
	},
	"repo": {
		"add":      {Arg: ArgRequired, Modifiers: map[string]ModifierSpec{"name": free()}},
		"fetch":    {Arg: ArgNone},
		"remove":   {Arg: ArgRequired},
		"list":     {Arg: ArgNone},
		"check":    {Arg: ArgNone},
		"relocate": {Arg: ArgRequired, Modifiers: map[string]ModifierSpec{"name": free()}},
	},
	"agent": {
		"add":    {Arg: ArgRequired, Modifiers: map[string]ModifierSpec{"mode": choice("repo", "repo", "project"), "repos": def("all"), "missing": choice("ask", "ask", "fetch", "abort")}},
		"remove": {Arg: ArgRequired},
		"list":   {Arg: ArgNone},
	},
	"skill": {
		"add":    {Arg: ArgRequired, Modifiers: map[string]ModifierSpec{"from": choice("git", "git", "path"), "path": free(), "ref": free()}},
		"update": {Arg: ArgRequired, Modifiers: map[string]ModifierSpec{"ref": free()}},
		"list":   {Arg: ArgNone},
		"remove": {Arg: ArgRequired},
	},
	"knowledge": {
		"import": {Arg: ArgRequired, Modifiers: map[string]ModifierSpec{
			"from":    choice("repo", "repo", "path"),
			"as":      choice("knowledge", "knowledge", "documents", "tools"),
			"clean":   choice("ask", "ask", "yes", "no"),
			"dry-run": boolean(),
		}},
		"imports": {Arg: ArgNone, Modifiers: map[string]ModifierSpec{"all": boolean()}},
		"settle":  {Arg: ArgOptional, Modifiers: map[string]ModifierSpec{"all": boolean()}},
	},
	"mcp": {
		"list":    {Arg: ArgNone},
		"disable": {Arg: ArgRequired},
		"enable":  {Arg: ArgRequired},
	},
	"config": {
		"lang": {Arg: ArgOptional},
	},
}

// free returns a modifier without a default and without enumerated values.
func free() ModifierSpec {
	return ModifierSpec{}
}

// def returns a free modifier with a default value.
func def(value string) ModifierSpec {
	return ModifierSpec{Default: value, HasDefault: true}
}

// choice returns an enumerated modifier with a default value.
func choice(value string, values ...string) ModifierSpec {
	return ModifierSpec{Default: value, HasDefault: true, Values: values}
}

// boolean returns a --flag modifier that defaults to false and may be written
// bare or as --flag=true|false.
func boolean() ModifierSpec {
	return ModifierSpec{Default: "false", HasDefault: true, Bool: true}
}

// Mod returns the explicit value of name, or its default from the table.
func (a Action) Mod(name string) string {
	if value, ok := a.Modifiers[name]; ok {
		return value
	}
	if a.spec != nil {
		if mod, ok := a.spec.Modifiers[name]; ok && mod.HasDefault {
			return mod.Default
		}
	}
	return ""
}

// Parse parses args into an Invocation.
//
// On a usage error it returns the partial invocation together with a
// *failure.Error, so the caller can still honor --help or --version.
//
// A modifier value or a --lang value given as a separate token cannot start
// with "--" or ":"; for those values use the --mod=value / --lang=value form.
func Parse(args []string) (Invocation, error) {
	var inv Invocation

	i := 0
	for i < len(args) && strings.HasPrefix(args[i], "-") {
		switch arg := args[i]; {
		case arg == "--help":
			inv.Global.Help = true
			i++
		case arg == "--version":
			inv.Global.Version = true
			i++
		case arg == "--colorfull":
			inv.Global.Colorfull = true
			i++
		case arg == "--offcolor":
			inv.Global.Offcolor = true
			i++
		case arg == "--json":
			inv.Global.JSON = true
			i++
		case arg == "--lang":
			if i+1 >= len(args) || !separateValue(args[i+1]) || isSubject(args[i+1]) {
				return inv, missingValue("--lang")
			}
			inv.Global.Lang = args[i+1]
			i += 2
		case strings.HasPrefix(arg, "--lang="):
			value := strings.TrimPrefix(arg, "--lang=")
			if value == "" {
				return inv, missingValue("--lang")
			}
			inv.Global.Lang = value
			i++
		default:
			return inv, unknownFlag(arg)
		}
	}

	if inv.Global.Colorfull && inv.Global.Offcolor {
		return inv, flagConflict()
	}

	if i >= len(args) {
		return inv, nil
	}

	inv.Subject = args[i]
	i++

	if i < len(args) && args[i] == "--help" {
		inv.Global.Help = true
		return inv, nil
	}

	actions, ok := Commands[inv.Subject]
	if !ok {
		return inv, unknownSubject(inv.Subject)
	}

	if i >= len(args) || !strings.HasPrefix(args[i], ":") {
		return inv, missingAction(inv.Subject)
	}

	for i < len(args) {
		token := args[i]
		if !strings.HasPrefix(token, ":") {
			return inv, missingAction(inv.Subject)
		}

		name := token[1:]
		spec, ok := actions[name]
		if !ok {
			return inv, unknownAction(token)
		}

		action := Action{
			Name:      name,
			Modifiers: map[string]string{},
			spec:      &spec,
		}
		i++

		for i < len(args) {
			token = args[i]

			if strings.HasPrefix(token, ":") {
				break
			}

			if token == "--help" {
				inv.Global.Help = true
				inv.Actions = append(inv.Actions, action)
				return inv, nil
			}

			if token == "--" {
				if action.Arg != nil || spec.Arg == ArgNone {
					return inv, tooManyArgs()
				}
				if i+1 >= len(args) || args[i+1] == "" {
					return inv, missingArg(inv.Subject, name)
				}
				value := args[i+1]
				action.Arg = &value
				i += 2
				continue
			}

			if strings.HasPrefix(token, "--") {
				if action.Arg != nil {
					flag, _, _ := splitFlag(token)
					return inv, argPosition("--" + flag)
				}

				flag, value, hasValue := splitFlag(token)
				mod, known := spec.Modifiers[flag]
				if !known {
					return inv, unknownFlag("--" + flag)
				}
				if _, duplicate := action.Modifiers[flag]; duplicate {
					return inv, duplicateFlag("--" + flag)
				}
				if mod.Bool {
					if !hasValue {
						value = "true"
					}
					if !allowed([]string{"true", "false"}, value) {
						return inv, invalidValue("--"+flag, value)
					}
					action.Modifiers[flag] = value
					i++
					continue
				}
				if !hasValue {
					if i+1 >= len(args) || !separateValue(args[i+1]) {
						return inv, missingValue("--" + flag)
					}
					value = args[i+1]
					i++
				}
				if value == "" {
					return inv, missingValue("--" + flag)
				}
				if len(mod.Values) > 0 && !allowed(mod.Values, value) {
					return inv, invalidValue("--"+flag, value)
				}
				action.Modifiers[flag] = value
				i++
				continue
			}

			if action.Arg != nil || spec.Arg == ArgNone {
				return inv, tooManyArgs()
			}
			if token == "" {
				return inv, missingArg(inv.Subject, name)
			}
			value := token
			action.Arg = &value
			i++
		}

		inv.Actions = append(inv.Actions, action)
	}

	if len(inv.Actions) > 1 {
		return inv, multipleActions()
	}
	if len(inv.Actions) == 1 && inv.Actions[0].spec.Arg == ArgRequired && inv.Actions[0].Arg == nil {
		return inv, missingArg(inv.Subject, inv.Actions[0].Name)
	}

	return inv, nil
}

// splitFlag splits "--name=value" into its name and value. The boolean reports
// whether the "=" form was used.
func splitFlag(token string) (name, value string, hasValue bool) {
	trimmed := strings.TrimPrefix(token, "--")
	if idx := strings.IndexByte(trimmed, '='); idx >= 0 {
		return trimmed[:idx], trimmed[idx+1:], true
	}
	return trimmed, "", false
}

// separateValue reports whether token can be a value given as a separate token.
func separateValue(token string) bool {
	return token != "" && !strings.HasPrefix(token, "--") && !strings.HasPrefix(token, ":")
}

// isSubject reports whether token is a known subject in the command table.
func isSubject(token string) bool {
	_, ok := Commands[token]
	return ok
}

func allowed(values []string, value string) bool {
	for _, candidate := range values {
		if candidate == value {
			return true
		}
	}
	return false
}

func unknownSubject(subject string) *failure.Error {
	return failure.New(failure.CodeCLIUnknownSubject, "error.cli.unknown_subject",
		map[string]string{"subject": subject})
}

func missingAction(subject string) *failure.Error {
	return failure.New(failure.CodeCLIMissingAction, "error.cli.missing_action",
		map[string]string{"subject": subject})
}

func unknownAction(token string) *failure.Error {
	return failure.New(failure.CodeCLIUnknownAction, "error.cli.unknown_action",
		map[string]string{"action": token})
}

func unknownFlag(flag string) *failure.Error {
	return failure.New(failure.CodeCLIUnknownFlag, "error.cli.unknown_flag",
		map[string]string{"flag": flag})
}

func missingValue(flag string) *failure.Error {
	return failure.New(failure.CodeCLIMissingValue, "error.cli.missing_value",
		map[string]string{"flag": flag})
}

func flagConflict() *failure.Error {
	return failure.New(failure.CodeCLIFlagConflict, "error.cli.flag_conflict", nil)
}

func duplicateFlag(flag string) *failure.Error {
	return failure.New(failure.CodeCLIDuplicateFlag, "error.cli.duplicate_flag",
		map[string]string{"flag": flag})
}

func invalidValue(flag, value string) *failure.Error {
	return failure.New(failure.CodeCLIInvalidValue, "error.cli.invalid_value",
		map[string]string{"flag": flag, "value": value})
}

func argPosition(flag string) *failure.Error {
	return failure.New(failure.CodeCLIArgPosition, "error.cli.arg_position",
		map[string]string{"flag": flag})
}

func missingArg(subject, action string) *failure.Error {
	return failure.New(failure.CodeCLIMissingArg, "error.cli.missing_arg",
		map[string]string{"subject": subject, "action": ":" + action})
}

func tooManyArgs() *failure.Error {
	return failure.New(failure.CodeCLITooManyArgs, "error.cli.too_many_args", nil)
}

func multipleActions() *failure.Error {
	return failure.New(failure.CodeCLIMultipleActions, "error.cli.multiple_actions", nil)
}
