package cli

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/a-cubica-r/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/config"
	"github.com/a-cubica-r/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/failure"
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
			args:       []string{"project", ":bogus"},
			wantStderr: line(i18n.T("en", "error.cli.unknown_action", map[string]string{"action": ":bogus"})),
			wantCode:   2,
		},
		{
			name:       "known action is not implemented yet",
			args:       []string{"project", ":new", "x"},
			wantStderr: line(i18n.T("en", "error.cli.not_implemented", map[string]string{"subject": "project", "action": ":new"})),
			wantCode:   1,
		},
		{
			name:       "known action without argument",
			args:       []string{"project", ":new"},
			wantStderr: line(i18n.T("en", "error.cli.missing_arg", map[string]string{"subject": "project", "action": ":new"})),
			wantCode:   2,
		},
		{
			name:       "empty argument",
			args:       []string{"project", ":new", ""},
			wantStderr: line(i18n.T("en", "error.cli.missing_arg", map[string]string{"subject": "project", "action": ":new"})),
			wantCode:   2,
		},
		{
			name:       "invalid enumerated value",
			args:       []string{"skill", ":add", "--from", "svn", "x"},
			wantStderr: line(i18n.T("en", "error.cli.invalid_value", map[string]string{"flag": "--from", "value": "svn"})),
			wantCode:   2,
		},
		{
			name:       "multiple actions",
			args:       []string{"repo", ":add", "a", ":add", "b"},
			wantStderr: line(i18n.T("en", "error.cli.multiple_actions", nil)),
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
			args:       []string{"--lang", "es", "project", ":bogus"},
			wantStderr: line(i18n.T("es", "error.cli.unknown_action", map[string]string{"action": ":bogus"})),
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

func TestConfigLang(t *testing.T) {
	dir := t.TempDir()
	env := envFrom(map[string]string{
		"APPDATA":         dir,
		"XDG_CONFIG_HOME": dir,
		"HOME":            dir,
	})

	run := func(args ...string) (string, string, int) {
		t.Helper()

		var stdout, stderr bytes.Buffer
		code := Run(args, env, &stdout, &stderr)
		return stdout.String(), stderr.String(), code
	}

	out, errOut, code := run("config", ":lang")
	want := line(i18n.T("en", "cli.lang.show", map[string]string{
		"lang":   "en",
		"origin": i18n.T("en", "cli.lang.origin.default", nil),
	}))
	if out != want || errOut != "" || code != 0 {
		t.Errorf("default = %q/%q/%d, want %q//0", out, errOut, code, want)
	}

	out, errOut, code = run("config", ":lang", "es")
	want = line(i18n.T("es", "cli.lang.set", map[string]string{"lang": "es"}))
	if out != want || errOut != "" || code != 0 {
		t.Errorf("set es = %q/%q/%d, want %q//0", out, errOut, code, want)
	}

	out, errOut, code = run("config", ":lang")
	want = line(i18n.T("es", "cli.lang.show", map[string]string{
		"lang":   "es",
		"origin": i18n.T("es", "cli.lang.origin.config", nil),
	}))
	if out != want || errOut != "" || code != 0 {
		t.Errorf("show es = %q/%q/%d, want %q//0", out, errOut, code, want)
	}

	out, errOut, code = run("--lang", "en", "config", ":lang")
	want = line(i18n.T("en", "cli.lang.show", map[string]string{
		"lang":   "en",
		"origin": i18n.T("en", "cli.lang.origin.flag", nil),
	}))
	if out != want || errOut != "" || code != 0 {
		t.Errorf("flag wins = %q/%q/%d, want %q//0", out, errOut, code, want)
	}

	out, errOut, code = run("config", ":lang", "fr")
	wantErr := line(i18n.T("es", "error.config.invalid_lang", map[string]string{"lang": "fr"}))
	if out != "" || errOut != wantErr || code != 2 {
		t.Errorf("invalid = %q/%q/%d, want /%q/2", out, errOut, code, wantErr)
	}

	cfgDir, err := config.Dir(runtime.GOOS, env)
	if err != nil {
		t.Fatalf("config.Dir: %v", err)
	}
	cfg, err := config.Load(cfgDir)
	if err != nil {
		t.Fatalf("config.Load: %v", err)
	}
	if cfg.Lang != "es" {
		t.Errorf("saved Lang = %q, want es", cfg.Lang)
	}
}

func TestConfigLoadIgnored(t *testing.T) {
	cases := []struct {
		name         string
		content      string
		reasonKey    string
		writeErrCode string
		writeErrKey  string
	}{
		{
			name:         "truncated",
			content:      `{"format":1,"lang":"es"`,
			reasonKey:    "error.format.invalid",
			writeErrCode: failure.CodeConfigUnreadable,
			writeErrKey:  "error.config.unreadable",
		},
		{
			name:         "newer format",
			content:      `{"format":2,"lang":"es"}`,
			reasonKey:    "error.format.newer",
			writeErrCode: failure.CodeFormatNewer,
			writeErrKey:  "error.format.newer",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			env := envFrom(map[string]string{
				"APPDATA":         dir,
				"XDG_CONFIG_HOME": dir,
				"HOME":            dir,
			})

			cfgDir, err := config.Dir(runtime.GOOS, env)
			if err != nil {
				t.Fatalf("config.Dir: %v", err)
			}
			if err := os.MkdirAll(cfgDir, 0o755); err != nil {
				t.Fatal(err)
			}
			path := config.Path(cfgDir)
			if err := os.WriteFile(path, []byte(tc.content), 0o644); err != nil {
				t.Fatal(err)
			}

			reasonParams := map[string]string{"file": path}
			if tc.reasonKey == "error.format.newer" {
				reasonParams["found"] = "2"
				reasonParams["supported"] = "1"
			}
			reason := i18n.T("en", tc.reasonKey, reasonParams)
			warning := line(i18n.T("en", "cli.config.ignored", map[string]string{
				"file":   path,
				"reason": reason,
			}))

			run := func(args ...string) (string, string, int) {
				t.Helper()

				var stdout, stderr bytes.Buffer
				code := Run(args, env, &stdout, &stderr)
				return stdout.String(), stderr.String(), code
			}

			out, errOut, code := run("--help")
			wantHelp := line(i18n.T("en", "cli.help", nil))
			if out != wantHelp || errOut != warning || code != 0 {
				t.Errorf("--help = %q/%q/%d, want %q/%q/0", out, errOut, code, wantHelp, warning)
			}

			out, errOut, code = run("--version")
			wantVersion := line(i18n.T("en", "cli.version", map[string]string{"version": version.Version}))
			if out != wantVersion || errOut != warning || code != 0 {
				t.Errorf("--version = %q/%q/%d, want %q/%q/0", out, errOut, code, wantVersion, warning)
			}

			out, errOut, code = run("config", ":lang")
			wantShow := line(i18n.T("en", "cli.lang.show", map[string]string{
				"lang":   "en",
				"origin": i18n.T("en", "cli.lang.origin.default", nil),
			}))
			if out != wantShow || errOut != warning || code != 0 {
				t.Errorf("config :lang = %q/%q/%d, want %q/%q/0", out, errOut, code, wantShow, warning)
			}

			out, errOut, code = run("config", ":lang", "en")
			writeParams := map[string]string{"file": path}
			if tc.writeErrKey == "error.format.newer" {
				writeParams["found"] = "2"
				writeParams["supported"] = "1"
			}
			wantErr := line(i18n.T("en", tc.writeErrKey, writeParams))
			if out != "" || errOut != warning+wantErr || code != 1 {
				t.Errorf("config :lang en = %q/%q/%d, want /%q/1", out, errOut, code, warning+wantErr)
			}
		})
	}
}

const modulePath = "github.com/a-cubica-r/OPS-0001-A3R-TRAMA-PROJECT-COR"

func TestRunBinary(t *testing.T) {
	t.Setenv("TRAMA_LANG", "")
	t.Setenv("APPDATA", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("HOME", t.TempDir())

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
		stdout, stderr, code := run(t, "project", ":bogus")
		want := line(i18n.T("en", "error.cli.unknown_action", map[string]string{"action": ":bogus"}))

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
