package grammar

import (
	"errors"
	"maps"
	"testing"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/failure"
)

func strPtr(s string) *string {
	return &s
}

func TestColorFlags(t *testing.T) {
	inv, err := Parse([]string{"--colorfull", "--help"})
	if err != nil || !inv.Global.Colorfull || !inv.Global.Help {
		t.Errorf("--colorfull = %+v, %v", inv.Global, err)
	}

	inv, err = Parse([]string{"--offcolor", "project", ":new", "x"})
	if err != nil || !inv.Global.Offcolor || inv.Subject != "project" {
		t.Errorf("--offcolor = %+v, %v", inv.Global, err)
	}

	_, err = Parse([]string{"--colorfull", "--offcolor", "project", ":new", "x"})
	var ferr *failure.Error
	if !errors.As(err, &ferr) {
		t.Fatalf("conflict error = %v", err)
	}
	if ferr.Code != failure.CodeCLIFlagConflict || ferr.Key != "error.cli.flag_conflict" {
		t.Errorf("conflict = %q, %q", ferr.Code, ferr.Key)
	}
}

func TestBooleanModifier(t *testing.T) {
	inv, err := Parse([]string{"project", ":migrate", "--dry-run"})
	if err != nil {
		t.Fatalf("--dry-run: %v", err)
	}
	if got := inv.Actions[0].Mod("dry-run"); got != "true" {
		t.Errorf("--dry-run = %q, want true", got)
	}

	inv, err = Parse([]string{"project", ":migrate", "--dry-run=false"})
	if err != nil {
		t.Fatalf("--dry-run=false: %v", err)
	}
	if got := inv.Actions[0].Mod("dry-run"); got != "false" {
		t.Errorf("--dry-run=false = %q, want false", got)
	}

	inv, err = Parse([]string{"project", ":migrate"})
	if err != nil {
		t.Fatalf("default: %v", err)
	}
	if got := inv.Actions[0].Mod("dry-run"); got != "false" {
		t.Errorf("default = %q, want false", got)
	}

	_, err = Parse([]string{"project", ":migrate", "--dry-run=maybe"})
	requireFailure(t, err, failure.CodeCLIInvalidValue, "error.cli.invalid_value")
}

func TestHelpAfterSubject(t *testing.T) {
	inv, err := Parse([]string{"project", "--help"})
	if err != nil || !inv.Global.Help || inv.Subject != "project" || len(inv.Actions) != 0 {
		t.Errorf("project --help = %+v, %v", inv, err)
	}

	inv, err = Parse([]string{"project", ":new", "--help"})
	if err != nil || !inv.Global.Help || len(inv.Actions) != 1 || inv.Actions[0].Name != "new" {
		t.Errorf("project :new --help = %+v, %v", inv, err)
	}
}

func argEqual(a, b *string) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

func requireFailure(t *testing.T, err error, code, key string) {
	t.Helper()

	if err == nil {
		t.Fatalf("expected %s, got no error", code)
	}
	var ferr *failure.Error
	if !errors.As(err, &ferr) {
		t.Fatalf("error type = %T, want *failure.Error", err)
	}
	if ferr.Code != code {
		t.Errorf("code = %q, want %q", ferr.Code, code)
	}
	if ferr.Key != key {
		t.Errorf("key = %q, want %q", ferr.Key, key)
	}
}

func TestParse(t *testing.T) {
	type wantAction struct {
		name string
		mods map[string]string
		arg  *string
	}

	cases := []struct {
		name    string
		args    []string
		help    bool
		version bool
		lang    string
		subject string
		actions []wantAction
		code    string
		key     string
	}{
		{
			name: "no arguments",
		},
		{
			name: "help",
			args: []string{"--help"},
			help: true,
		},
		{
			name:    "version",
			args:    []string{"--version"},
			version: true,
		},
		{
			name: "lang separated",
			args: []string{"--lang", "es"},
			lang: "es",
		},
		{
			name: "lang equals",
			args: []string{"--lang=es"},
			lang: "es",
		},
		{
			name:    "globals before subject",
			args:    []string{"--lang", "es", "project", ":new", "x"},
			lang:    "es",
			subject: "project",
			actions: []wantAction{{name: "new", arg: strPtr("x")}},
		},
		{
			name:    "new with remote",
			args:    []string{"project", ":new", "--loom-remote", "u", "x"},
			subject: "project",
			actions: []wantAction{{name: "new", mods: map[string]string{"loom-remote": "u"}, arg: strPtr("x")}},
		},
		{
			name:    "new with remote equals",
			args:    []string{"project", ":new", "--loom-remote=u", "x"},
			subject: "project",
			actions: []wantAction{{name: "new", mods: map[string]string{"loom-remote": "u"}, arg: strPtr("x")}},
		},
		{
			name:    "new with equals value that looks like a flag",
			args:    []string{"project", ":new", "--loom-remote=--weird", "x"},
			subject: "project",
			actions: []wantAction{{name: "new", mods: map[string]string{"loom-remote": "--weird"}, arg: strPtr("x")}},
		},
		{
			name:    "join with defaults",
			args:    []string{"project", ":join", "u"},
			subject: "project",
			actions: []wantAction{{name: "join", arg: strPtr("u")}},
		},
		{
			name:    "join explicit from",
			args:    []string{"project", ":join", "--from", "repo", "u"},
			subject: "project",
			actions: []wantAction{{name: "join", mods: map[string]string{"from": "repo"}, arg: strPtr("u")}},
		},
		{
			name:    "join literal colon argument",
			args:    []string{"project", ":join", "--", ":raro"},
			subject: "project",
			actions: []wantAction{{name: "join", arg: strPtr(":raro")}},
		},
		{
			name:    "join literal dash argument",
			args:    []string{"project", ":join", "--", "-x"},
			subject: "project",
			actions: []wantAction{{name: "join", arg: strPtr("-x")}},
		},
		{
			name:    "link takes no argument",
			args:    []string{"project", ":link"},
			subject: "project",
			actions: []wantAction{{name: "link"}},
		},
		{
			name:    "config lang without argument",
			args:    []string{"config", ":lang"},
			subject: "config",
			actions: []wantAction{{name: "lang"}},
		},
		{
			name:    "config lang with argument",
			args:    []string{"config", ":lang", "es"},
			subject: "config",
			actions: []wantAction{{name: "lang", arg: strPtr("es")}},
		},
		{
			name:    "push with message",
			args:    []string{"loom", ":push", "--message", "m"},
			subject: "loom",
			actions: []wantAction{{name: "push", mods: map[string]string{"message": "m"}}},
		},
		{
			name:    "push with equals value that looks like an action",
			args:    []string{"loom", ":push", "--message=:raro"},
			subject: "loom",
			actions: []wantAction{{name: "push", mods: map[string]string{"message": ":raro"}}},
		},
		{
			name:    "agent add with mode",
			args:    []string{"agent", ":add", "--mode", "project", "claude"},
			subject: "agent",
			actions: []wantAction{{name: "add", mods: map[string]string{"mode": "project"}, arg: strPtr("claude")}},
		},
		{
			name:    "agent add with repos",
			args:    []string{"agent", ":add", "--repos", "main,dev", "claude"},
			subject: "agent",
			actions: []wantAction{{name: "add", mods: map[string]string{"repos": "main,dev"}, arg: strPtr("claude")}},
		},
		{
			name:    "agent add with missing",
			args:    []string{"agent", ":add", "--missing", "fetch", "claude"},
			subject: "agent",
			actions: []wantAction{{name: "add", mods: map[string]string{"missing": "fetch"}, arg: strPtr("claude")}},
		},
		{
			name:    "project link with missing",
			args:    []string{"project", ":link", "--missing", "abort"},
			subject: "project",
			actions: []wantAction{{name: "link", mods: map[string]string{"missing": "abort"}}},
		},
		{
			name:    "repo add with name",
			args:    []string{"repo", ":add", "--name", "n", "u"},
			subject: "repo",
			actions: []wantAction{{name: "add", mods: map[string]string{"name": "n"}, arg: strPtr("u")}},
		},
		{
			name:    "skill add from path",
			args:    []string{"skill", ":add", "--from", "path", "x"},
			subject: "skill",
			actions: []wantAction{{name: "add", mods: map[string]string{"from": "path"}, arg: strPtr("x")}},
		},
		{
			name:    "knowledge import from path",
			args:    []string{"knowledge", ":import", "--from", "path", "x"},
			subject: "knowledge",
			actions: []wantAction{{name: "import", mods: map[string]string{"from": "path"}, arg: strPtr("x")}},
		},
		{
			name:    "missing action",
			args:    []string{"project"},
			subject: "project",
			code:    failure.CodeCLIMissingAction,
			key:     "error.cli.missing_action",
		},
		{
			name: "unknown subject",
			args: []string{"nope"},
			code: failure.CodeCLIUnknownSubject,
			key:  "error.cli.unknown_subject",
		},
		{
			name: "unknown subject with action",
			args: []string{"nope", ":new", "x"},
			code: failure.CodeCLIUnknownSubject,
			key:  "error.cli.unknown_subject",
		},
		{
			name: "unknown action",
			args: []string{"project", ":bogus"},
			code: failure.CodeCLIUnknownAction,
			key:  "error.cli.unknown_action",
		},
		{
			name: "empty action",
			args: []string{"project", ":"},
			code: failure.CodeCLIUnknownAction,
			key:  "error.cli.unknown_action",
		},
		{
			name:    "missing argument",
			args:    []string{"project", ":new"},
			subject: "project",
			code:    failure.CodeCLIMissingArg,
			key:     "error.cli.missing_arg",
		},
		{
			name:    "empty argument",
			args:    []string{"project", ":new", ""},
			subject: "project",
			code:    failure.CodeCLIMissingArg,
			key:     "error.cli.missing_arg",
		},
		{
			name:    "empty optional argument",
			args:    []string{"config", ":lang", ""},
			subject: "config",
			code:    failure.CodeCLIMissingArg,
			key:     "error.cli.missing_arg",
		},
		{
			name:    "missing argument after marker",
			args:    []string{"project", ":new", "--"},
			subject: "project",
			code:    failure.CodeCLIMissingArg,
			key:     "error.cli.missing_arg",
		},
		{
			name:    "too many arguments",
			args:    []string{"project", ":new", "x", "y"},
			subject: "project",
			code:    failure.CodeCLITooManyArgs,
			key:     "error.cli.too_many_args",
		},
		{
			name:    "argument for an action that takes none",
			args:    []string{"repo", ":list", "x"},
			subject: "repo",
			code:    failure.CodeCLITooManyArgs,
			key:     "error.cli.too_many_args",
		},
		{
			name:    "multiple actions",
			args:    []string{"project", ":new", ":join", "x"},
			subject: "project",
			code:    failure.CodeCLIMultipleActions,
			key:     "error.cli.multiple_actions",
		},
		{
			name:    "multiple actions with arguments",
			args:    []string{"repo", ":add", "a", ":add", "b"},
			subject: "repo",
			code:    failure.CodeCLIMultipleActions,
			key:     "error.cli.multiple_actions",
		},
		{
			name:    "missing modifier value",
			args:    []string{"project", ":new", "--loom-remote"},
			subject: "project",
			code:    failure.CodeCLIMissingValue,
			key:     "error.cli.missing_value",
		},
		{
			name:    "missing modifier value with equals",
			args:    []string{"project", ":new", "--loom-remote="},
			subject: "project",
			code:    failure.CodeCLIMissingValue,
			key:     "error.cli.missing_value",
		},
		{
			name:    "missing modifier value as empty token",
			args:    []string{"project", ":new", "--loom-remote", "", "x"},
			subject: "project",
			code:    failure.CodeCLIMissingValue,
			key:     "error.cli.missing_value",
		},
		{
			name:    "modifier value that looks like a flag",
			args:    []string{"project", ":new", "--loom-remote", "--other", "x"},
			subject: "project",
			code:    failure.CodeCLIMissingValue,
			key:     "error.cli.missing_value",
		},
		{
			name:    "modifier value that looks like an action",
			args:    []string{"project", ":new", "--loom-remote", ":other", "x"},
			subject: "project",
			code:    failure.CodeCLIMissingValue,
			key:     "error.cli.missing_value",
		},
		{
			name:    "unknown modifier",
			args:    []string{"project", ":new", "--bogus", "x"},
			subject: "project",
			code:    failure.CodeCLIUnknownFlag,
			key:     "error.cli.unknown_flag",
		},
		{
			name:    "duplicate modifier",
			args:    []string{"project", ":new", "--loom-remote", "u", "--loom-remote", "v", "x"},
			subject: "project",
			code:    failure.CodeCLIDuplicateFlag,
			key:     "error.cli.duplicate_flag",
		},
		{
			name:    "invalid enumerated value",
			args:    []string{"project", ":join", "--from", "svn", "u"},
			subject: "project",
			code:    failure.CodeCLIInvalidValue,
			key:     "error.cli.invalid_value",
		},
		{
			name:    "invalid enumerated mode",
			args:    []string{"agent", ":add", "--mode", "bogus", "a"},
			subject: "agent",
			code:    failure.CodeCLIInvalidValue,
			key:     "error.cli.invalid_value",
		},
		{
			name:    "invalid enumerated missing",
			args:    []string{"agent", ":add", "--missing", "bogus", "a"},
			subject: "agent",
			code:    failure.CodeCLIInvalidValue,
			key:     "error.cli.invalid_value",
		},
		{
			name:    "modifier after argument",
			args:    []string{"project", ":new", "x", "--loom-remote", "u"},
			subject: "project",
			code:    failure.CodeCLIArgPosition,
			key:     "error.cli.arg_position",
		},
		{
			name: "global lang missing value",
			args: []string{"--lang"},
			code: failure.CodeCLIMissingValue,
			key:  "error.cli.missing_value",
		},
		{
			name: "global lang empty value",
			args: []string{"--lang="},
			code: failure.CodeCLIMissingValue,
			key:  "error.cli.missing_value",
		},
		{
			name: "global lang before a subject",
			args: []string{"--lang", "project", ":new", "x"},
			code: failure.CodeCLIMissingValue,
			key:  "error.cli.missing_value",
		},
		{
			name: "global lang before a flag",
			args: []string{"--lang", "--help"},
			code: failure.CodeCLIMissingValue,
			key:  "error.cli.missing_value",
		},
		{
			name: "global lang before an action token",
			args: []string{"--lang", ":x"},
			code: failure.CodeCLIMissingValue,
			key:  "error.cli.missing_value",
		},
		{
			name: "lang equals a known subject is a value",
			args: []string{"--lang=project"},
			lang: "project",
		},
		{
			name: "global unknown flag",
			args: []string{"--bogus"},
			code: failure.CodeCLIUnknownFlag,
			key:  "error.cli.unknown_flag",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			inv, err := Parse(tc.args)

			if tc.code != "" {
				requireFailure(t, err, tc.code, tc.key)
				return
			}
			if err != nil {
				t.Fatalf("Parse(%v) = %v", tc.args, err)
			}

			if inv.Global.Help != tc.help {
				t.Errorf("Help = %t, want %t", inv.Global.Help, tc.help)
			}
			if inv.Global.Version != tc.version {
				t.Errorf("Version = %t, want %t", inv.Global.Version, tc.version)
			}
			if inv.Global.Lang != tc.lang {
				t.Errorf("Lang = %q, want %q", inv.Global.Lang, tc.lang)
			}
			if inv.Subject != tc.subject {
				t.Errorf("Subject = %q, want %q", inv.Subject, tc.subject)
			}
			if len(inv.Actions) != len(tc.actions) {
				t.Fatalf("actions = %d, want %d", len(inv.Actions), len(tc.actions))
			}
			for i, want := range tc.actions {
				got := inv.Actions[i]
				if got.Name != want.name {
					t.Errorf("action[%d].Name = %q, want %q", i, got.Name, want.name)
				}
				if !maps.Equal(got.Modifiers, want.mods) {
					t.Errorf("action[%d].Modifiers = %v, want %v", i, got.Modifiers, want.mods)
				}
				if !argEqual(got.Arg, want.arg) {
					t.Errorf("action[%d].Arg = %v, want %v", i, got.Arg, want.arg)
				}
			}
		})
	}
}

func TestActionModDefaults(t *testing.T) {
	cases := []struct {
		name string
		args []string
		mod  string
		want string
	}{
		{"project join from default", []string{"project", ":join", "u"}, "from", "loom"},
		{"project join dir default", []string{"project", ":join", "u"}, "dir", "."},
		{"project join explicit from", []string{"project", ":join", "--from", "repo", "u"}, "from", "repo"},
		{"agent mode default", []string{"agent", ":add", "a"}, "mode", "repo"},
		{"agent repos default", []string{"agent", ":add", "a"}, "repos", "all"},
		{"agent repos explicit", []string{"agent", ":add", "--repos", "dev", "a"}, "repos", "dev"},
		{"skill from default", []string{"skill", ":add", "x"}, "from", "git"},
		{"knowledge from default", []string{"knowledge", ":import", "x"}, "from", "repo"},
		{"no default", []string{"project", ":new", "x"}, "loom-remote", ""},
		{"no default message", []string{"loom", ":push"}, "message", ""},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			inv, err := Parse(tc.args)
			if err != nil {
				t.Fatalf("Parse(%v) = %v", tc.args, err)
			}
			if len(inv.Actions) != 1 {
				t.Fatalf("actions = %d, want 1", len(inv.Actions))
			}
			if got := inv.Actions[0].Mod(tc.mod); got != tc.want {
				t.Errorf("Mod(%q) = %q, want %q", tc.mod, got, tc.want)
			}
		})
	}
}

func TestCommandsCoverSpec(t *testing.T) {
	want := map[string][]string{
		"project":   {"new", "join", "link", "unlink", "status", "doctor", "migrate", "builtins"},
		"loom":      {"pull", "push", "relocate"},
		"repo":      {"add", "fetch", "remove", "list", "check", "relocate"},
		"agent":     {"add", "remove", "list"},
		"skill":     {"add", "update", "list", "remove"},
		"knowledge": {"import", "imports", "settle"},
		"mcp":       {"list", "disable", "enable"},
		"config":    {"lang"},
	}

	if len(Commands) != len(want) {
		t.Errorf("subjects = %d, want %d", len(Commands), len(want))
	}

	for subject, actions := range want {
		specs, ok := Commands[subject]
		if !ok {
			t.Errorf("missing subject %q", subject)
			continue
		}
		if len(specs) != len(actions) {
			t.Errorf("%s has %d actions, want %d", subject, len(specs), len(actions))
		}

		expected := map[string]bool{}
		for _, action := range actions {
			expected[action] = true
			if _, ok := specs[action]; !ok {
				t.Errorf("missing action %s :%s", subject, action)
			}
		}
		for action := range specs {
			if !expected[action] {
				t.Errorf("unexpected action %s :%s", subject, action)
			}
		}
	}

	for subject := range Commands {
		if _, ok := want[subject]; !ok {
			t.Errorf("unexpected subject %q", subject)
		}
	}
}
