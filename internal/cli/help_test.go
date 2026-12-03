package cli

import (
	"bytes"
	"strings"
	"testing"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/grammar"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/i18n"
)

func TestHelpCoverage(t *testing.T) {
	for lang := range map[string]bool{"en": true, "es": true} {
		for subject, actions := range grammar.Commands {
			key := "help.subject." + subject
			if got := i18n.T(lang, key, nil); got == key || got == "" {
				t.Errorf("%s is missing %s", lang, key)
			}
			for action := range actions {
				key := "help.action." + subject + "." + action
				if got := i18n.T(lang, key, nil); got == key || got == "" {
					t.Errorf("%s is missing %s", lang, key)
				}
			}
		}
	}
}

func TestHelpOutput(t *testing.T) {
	env := envFrom(map[string]string{})
	run := func(args ...string) string {
		var stdout, stderr bytes.Buffer
		if code := Run(args, env, &stdout, &stderr); code != 0 {
			t.Fatalf("%v exit = %d (%s)", args, code, stderr.String())
		}
		return stdout.String()
	}

	global := run("--help")
	for subject := range grammar.Commands {
		if !strings.Contains(global, subject) {
			t.Errorf("global help does not mention %s", subject)
		}
	}

	subject := run("project", "--help")
	for action := range grammar.Commands["project"] {
		if !strings.Contains(subject, ":"+action) {
			t.Errorf("project help does not mention :%s", action)
		}
	}

	action := run("project", ":new", "--help")
	if !strings.Contains(action, "trama project :new <arg>") || !strings.Contains(action, "--loom-remote") {
		t.Errorf("action help = %q", action)
	}
}
