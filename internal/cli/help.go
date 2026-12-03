package cli

import (
	"sort"
	"strings"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/grammar"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/i18n"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/ui"
)

// writeHelp prints the global, subject or action help.
func writeHelp(p *ui.Printer, lang string, inv grammar.Invocation) {
	if inv.Subject == "" {
		p.Info(i18n.T(lang, "cli.help", nil))
		p.Info(i18n.T(lang, "help.subjects", nil))
		subjects := make([]string, 0, len(grammar.Commands))
		for subject := range grammar.Commands {
			subjects = append(subjects, subject)
		}
		sort.Strings(subjects)
		for _, subject := range subjects {
			p.Info("  " + subject + "  " + i18n.T(lang, "help.subject."+subject, nil))
		}
		return
	}

	actions := grammar.Commands[inv.Subject]
	if len(inv.Actions) == 0 {
		p.Info(i18n.T(lang, "help.subject.usage", map[string]string{"subject": inv.Subject}))
		names := make([]string, 0, len(actions))
		for name := range actions {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			p.Info("  :" + name + "  " + i18n.T(lang, "help.action."+inv.Subject+"."+name, nil))
		}
		return
	}

	action := inv.Actions[0]
	key := "help.action." + inv.Subject + "." + action.Name
	p.Info(i18n.T(lang, key, nil))
	p.Info(i18n.T(lang, "help.usage", map[string]string{
		"usage": usageLine(inv.Subject, action.Name, actions[action.Name]),
	}))
	if len(actions[action.Name].Modifiers) > 0 {
		p.Info(i18n.T(lang, "help.modifiers", nil))
		mods := make([]string, 0, len(actions[action.Name].Modifiers))
		for name := range actions[action.Name].Modifiers {
			mods = append(mods, name)
		}
		sort.Strings(mods)
		for _, name := range mods {
			spec := actions[action.Name].Modifiers[name]
			p.Info("  " + modifierLine(name, spec))
		}
	}
	p.Info(i18n.T(lang, "help.example", map[string]string{
		"example": exampleLine(inv.Subject, action.Name, actions[action.Name]),
	}))
}

func usageLine(subject, action string, spec grammar.ActionSpec) string {
	var b strings.Builder
	b.WriteString("trama " + subject + " :" + action)
	switch spec.Arg {
	case grammar.ArgRequired:
		b.WriteString(" <arg>")
	case grammar.ArgOptional:
		b.WriteString(" [<arg>]")
	}
	b.WriteString(" [options]")
	return b.String()
}

func modifierLine(name string, spec grammar.ModifierSpec) string {
	if spec.Bool {
		return "--" + name
	}
	value := "<value>"
	if len(spec.Values) > 0 {
		value = "<" + strings.Join(spec.Values, "|") + ">"
	}
	line := "--" + name + " " + value
	if spec.HasDefault {
		line += "  (default: " + spec.Default + ")"
	}
	return line
}

func exampleLine(subject, action string, spec grammar.ActionSpec) string {
	example := "trama " + subject + " :" + action
	if spec.Arg == grammar.ArgRequired {
		example += " <arg>"
	}
	return example
}
