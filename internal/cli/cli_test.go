package cli

import (
	"bytes"
	"errors"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/a-cubica-r/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/i18n"
	"github.com/a-cubica-r/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/version"
)

// line is the text printed by fmt.Fprintln: the translated text plus a newline.
func line(text string) string {
	return text + "\n"
}

// envFrom returns an environment reader backed by values.
func envFrom(values map[string]string) func(string) string {
	return func(key string) string { return values[key] }
}

func TestRun(t *testing.T) {
	cases := []struct {
		name       string
		args       []string
		env        map[string]string
		wantStdout string
		wantStderr string
		wantCode   int
	}{
		{
			name:       "no arguments shows help in English",
			wantStdout: line(i18n.T("en", "cli.help", nil)),
		},
		{
			name:       "version",
			args:       []string{"--version"},
			wantStdout: line(i18n.T("en", "cli.version", map[string]string{"version": version.Version})),
		},
		{
			name:       "help",
			args:       []string{"--help"},
			wantStdout: line(i18n.T("en", "cli.help", nil)),
		},
		{
			name:       "lang flag with separate value",
			args:       []string{"--lang", "es"},
			wantStdout: line(i18n.T("es", "cli.help", nil)),
		},
		{
			name:       "lang flag with equals sign",
			args:       []string{"--lang=es"},
			wantStdout: line(i18n.T("es", "cli.help", nil)),
		},
		{
			name:       "lang from injected environment",
			env:        map[string]string{"TRAMA_LANG": "es"},
			wantStdout: line(i18n.T("es", "cli.help", nil)),
		},
		{
			name:       "flag wins over environment",
			args:       []string{"--lang", "en"},
			env:        map[string]string{"TRAMA_LANG": "es"},
			wantStdout: line(i18n.T("en", "cli.help", nil)),
		},
		{
			name:       "lang before help",
			args:       []string{"--lang", "es", "--help"},
			wantStdout: line(i18n.T("es", "cli.help", nil)),
		},
		{
			name:       "lang flag without value",
			args:       []string{"--lang"},
			wantStderr: line(i18n.T("en", "error.cli.missing_value", map[string]string{"flag": "--lang"})),
			wantCode:   2,
		},
		{
			name:       "lang flag with empty value",
			args:       []string{"--lang="},
			wantStderr: line(i18n.T("en", "error.cli.missing_value", map[string]string{"flag": "--lang"})),
			wantCode:   2,
		},
		{
			name:       "lang flag with explicit empty argument",
			args:       []string{"--lang", ""},
			wantStderr: line(i18n.T("en", "error.cli.missing_value", map[string]string{"flag": "--lang"})),
			wantCode:   2,
		},
		{
			name:       "unknown subject",
			args:       []string{"nope"},
			wantStderr: line(i18n.T("en", "error.cli.unknown_subject", map[string]string{"subject": "nope"})),
			wantCode:   2,
		},
		{
			name:       "known subject and unknown action",
			args:       []string{"project", ":new"},
			wantStderr: line(i18n.T("en", "error.cli.unknown_action", map[string]string{"action": ":new"})),
			wantCode:   2,
		},
		{
			name:       "known subject without action",
			args:       []string{"project"},
			wantStderr: line(i18n.T("en", "error.cli.missing_action", map[string]string{"subject": "project"})),
			wantCode:   2,
		},
		{
			name:       "known subject with explicit empty action",
			args:       []string{"project", ""},
			wantStderr: line(i18n.T("en", "error.cli.missing_action", map[string]string{"subject": "project"})),
			wantCode:   2,
		},
		{
			name:       "unknown flag",
			args:       []string{"--bogus"},
			wantStderr: line(i18n.T("en", "error.cli.unknown_flag", map[string]string{"flag": "--bogus"})),
			wantCode:   2,
		},
		{
			name:       "invalid language falls back to English",
			args:       []string{"--lang", "fr", "--help"},
			wantStdout: line(i18n.T("en", "cli.help", nil)),
		},
		{
			name:       "error uses the selected language",
			args:       []string{"--lang", "es", "project", ":new"},
			wantStderr: line(i18n.T("es", "error.cli.unknown_action", map[string]string{"action": ":new"})),
			wantCode:   2,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer

			code := Run(tc.args, envFrom(tc.env), &stdout, &stderr)

			if code != tc.wantCode {
				t.Errorf("exit code = %d, want %d", code, tc.wantCode)
			}
			if got := stdout.String(); got != tc.wantStdout {
				t.Errorf("stdout = %q, want %q", got, tc.wantStdout)
			}
			if got := stderr.String(); got != tc.wantStderr {
				t.Errorf("stderr = %q, want %q", got, tc.wantStderr)
			}
		})
	}
}

const modulePath = "github.com/a-cubica-r/OPS-0001-A3R-TRAMA-PROJECT-COR"

func TestRunBinary(t *testing.T) {
	t.Setenv("TRAMA_LANG", "")

	name := "trama"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	binPath := filepath.Join(t.TempDir(), name)

	const testVersion = "0.0.0-test"
	ldflags := "-X " + modulePath + "/internal/version.Version=" + testVersion
	build := exec.Command("go", "build", "-ldflags", ldflags, "-o", binPath, "../../cmd/trama")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}

	run := func(t *testing.T, args ...string) (string, string, int) {
		t.Helper()

		cmd := exec.Command(binPath, args...)
		var stdout, stderr bytes.Buffer
		cmd.Stdout = &stdout
		cmd.Stderr = &stderr

		err := cmd.Run()
		code := 0
		if err != nil {
			var exitErr *exec.ExitError
			if !errors.As(err, &exitErr) {
				t.Fatalf("run %v: %v", args, err)
			}
			code = exitErr.ExitCode()
		}

		return stdout.String(), stderr.String(), code
	}

	t.Run("version", func(t *testing.T) {
		stdout, stderr, code := run(t, "--version")
		want := line(i18n.T("en", "cli.version", map[string]string{"version": testVersion}))

		if stdout != want {
			t.Errorf("stdout = %q, want %q", stdout, want)
		}
		if stderr != "" {
			t.Errorf("stderr = %q, want empty", stderr)
		}
		if code != 0 {
			t.Errorf("exit code = %d, want 0", code)
		}
	})

	t.Run("unknown action exits with 2", func(t *testing.T) {
		stdout, stderr, code := run(t, "project", ":new")
		want := line(i18n.T("en", "error.cli.unknown_action", map[string]string{"action": ":new"}))

		if stdout != "" {
			t.Errorf("stdout = %q, want empty", stdout)
		}
		if stderr != want {
			t.Errorf("stderr = %q, want %q", stderr, want)
		}
		if code != 2 {
			t.Errorf("exit code = %d, want 2", code)
		}
	})
}
