package cli

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"testing"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/config"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/driver"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/failure"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/format"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/gitx"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/grammar"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/guard"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/i18n"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/linkfs"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/migrate"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/ops"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/store"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/ui"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/urlnorm"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/version"
)

// skipShort skips the heaviest end-to-end tests when -short is used. Windows
// CI runs -short with the representative subset; the Linux job runs everything.
func skipShort(t *testing.T) {
	t.Helper()
	if testing.Short() {
		t.Skip("heavy end-to-end test (run without -short)")
	}
}

// line is the text printed by fmt.Fprintln: the translated text plus a newline.
func line(text string) string {
	return text + "\n"
}

// errLine is a translated error line with the UI's no-color error marker.
func errLine(text string) string {
	return line("[error] " + text)
}

// warnLine is a translated warning line with the UI's no-color warning marker.
func warnLine(text string) string {
	return line("[warn] " + text)
}

// tableText renders rows through the output layer, as the CLI does.
func tableText(rows [][]string) string {
	var b bytes.Buffer
	p := ui.New(&b, &b, false, false)
	p.Table(rows)
	return b.String()
}

// globalHelp is the full --help output: options plus subjects.
func globalHelp(lang string) string {
	out := line(i18n.T(lang, "cli.help", nil)) + line(i18n.T(lang, "help.subjects", nil))
	subjects := make([]string, 0, len(grammar.Commands))
	for subject := range grammar.Commands {
		subjects = append(subjects, subject)
	}
	sort.Strings(subjects)
	for _, subject := range subjects {
		out += line("  " + subject + "  " + i18n.T(lang, "help.subject."+subject, nil))
	}
	return out
}

// envFrom returns an environment reader backed by values.
func envFrom(values map[string]string) func(string) string {
	return func(key string) string { return values[key] }
}

func TestRun(t *testing.T) {
	t.Parallel()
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
			wantStdout: globalHelp("en"),
		},
		{
			name:       "version",
			args:       []string{"--version"},
			wantStdout: line(i18n.T("en", "cli.version.full", map[string]string{"version": version.Version, "commit": version.Commit, "date": version.Date, "os": runtime.GOOS, "arch": runtime.GOARCH})),
		},
		{
			name:       "help",
			args:       []string{"--help"},
			wantStdout: globalHelp("en"),
		},
		{
			name:       "lang flag with separate value",
			args:       []string{"--lang", "es"},
			wantStdout: globalHelp("es"),
		},
		{
			name:       "lang flag with equals sign",
			args:       []string{"--lang=es"},
			wantStdout: globalHelp("es"),
		},
		{
			name:       "lang from injected environment",
			env:        map[string]string{"TRAMA_LANG": "es"},
			wantStdout: globalHelp("es"),
		},
		{
			name:       "flag wins over environment",
			args:       []string{"--lang", "en"},
			env:        map[string]string{"TRAMA_LANG": "es"},
			wantStdout: globalHelp("en"),
		},
		{
			name:       "lang before help",
			args:       []string{"--lang", "es", "--help"},
			wantStdout: globalHelp("es"),
		},
		{
			name:       "lang flag without value",
			args:       []string{"--lang"},
			wantStderr: errLine(i18n.T("en", "error.cli.missing_value", map[string]string{"flag": "--lang"})),
			wantCode:   2,
		},
		{
			name:       "lang flag with empty value",
			args:       []string{"--lang="},
			wantStderr: errLine(i18n.T("en", "error.cli.missing_value", map[string]string{"flag": "--lang"})),
			wantCode:   2,
		},
		{
			name:       "lang flag with explicit empty argument",
			args:       []string{"--lang", ""},
			wantStderr: errLine(i18n.T("en", "error.cli.missing_value", map[string]string{"flag": "--lang"})),
			wantCode:   2,
		},
		{
			name:       "unknown subject",
			args:       []string{"nope"},
			wantStderr: errLine(i18n.T("en", "error.cli.unknown_subject", map[string]string{"subject": "nope"})),
			wantCode:   2,
		},
		{
			name:       "known subject and unknown action",
			args:       []string{"project", ":bogus"},
			wantStderr: errLine(i18n.T("en", "error.cli.unknown_action", map[string]string{"action": ":bogus"})),
			wantCode:   2,
		},
		{
			name:       "known action without argument",
			args:       []string{"project", ":new"},
			wantStderr: errLine(i18n.T("en", "error.cli.missing_arg", map[string]string{"subject": "project", "action": ":new"})),
			wantCode:   2,
		},
		{
			name:       "empty argument",
			args:       []string{"project", ":new", ""},
			wantStderr: errLine(i18n.T("en", "error.cli.missing_arg", map[string]string{"subject": "project", "action": ":new"})),
			wantCode:   2,
		},
		{
			name:       "invalid enumerated value",
			args:       []string{"skill", ":add", "--from", "svn", "x"},
			wantStderr: errLine(i18n.T("en", "error.cli.invalid_value", map[string]string{"flag": "--from", "value": "svn"})),
			wantCode:   2,
		},
		{
			name:       "multiple actions",
			args:       []string{"repo", ":add", "a", ":add", "b"},
			wantStderr: errLine(i18n.T("en", "error.cli.multiple_actions", nil)),
			wantCode:   2,
		},
		{
			name:       "known subject without action",
			args:       []string{"project"},
			wantStderr: errLine(i18n.T("en", "error.cli.missing_action", map[string]string{"subject": "project"})),
			wantCode:   2,
		},
		{
			name:       "known subject with explicit empty action",
			args:       []string{"project", ""},
			wantStderr: errLine(i18n.T("en", "error.cli.missing_action", map[string]string{"subject": "project"})),
			wantCode:   2,
		},
		{
			name:       "unknown flag",
			args:       []string{"--bogus"},
			wantStderr: errLine(i18n.T("en", "error.cli.unknown_flag", map[string]string{"flag": "--bogus"})),
			wantCode:   2,
		},
		{
			name:       "invalid language falls back to English",
			args:       []string{"--lang", "fr", "--help"},
			wantStdout: globalHelp("en"),
		},
		{
			name:       "error uses the selected language",
			args:       []string{"--lang", "es", "project", ":bogus"},
			wantStderr: errLine(i18n.T("es", "error.cli.unknown_action", map[string]string{"action": ":bogus"})),
			wantCode:   2,
		},
		{
			name:       "color flags conflict",
			args:       []string{"--colorfull", "--offcolor", "project", ":new", "x"},
			wantStderr: errLine(i18n.T("en", "error.cli.flag_conflict", nil)),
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

func TestProjectNew(t *testing.T) {
	base := t.TempDir()
	cfg := t.TempDir()
	env := envFrom(map[string]string{
		"APPDATA":         cfg,
		"XDG_CONFIG_HOME": cfg,
		"HOME":            cfg,
	})

	t.Chdir(base)

	var stdout, stderr bytes.Buffer
	code := Run([]string{"project", ":new", "--loom-remote", "https://github.com/x/loom", "demo"}, env, &stdout, &stderr)
	want := line(i18n.T("en", "cli.project.new.done", map[string]string{"path": filepath.Join(base, "demo")})) +
		line(i18n.T("en", "cli.project.new.remote", map[string]string{"url": "https://github.com/x/loom"}))
	if stdout.String() != want || stderr.String() != "" || code != 0 {
		t.Fatalf("project :new = %q/%q/%d, want %q//0", stdout.String(), stderr.String(), code, want)
	}

	stdout.Reset()
	stderr.Reset()
	code = Run([]string{"project", ":new", "demo"}, env, &stdout, &stderr)
	wantErr := errLine(i18n.T("en", "error.project.dir_not_empty", map[string]string{"path": filepath.Join(base, "demo")}))
	if stdout.String() != "" || stderr.String() != wantErr || code != 1 {
		t.Errorf("second project :new = %q/%q/%d, want /%q/1", stdout.String(), stderr.String(), code, wantErr)
	}
}

func TestLoomPushWithoutRemote(t *testing.T) {
	base := t.TempDir()
	cfg := t.TempDir()
	env := envFrom(map[string]string{
		"APPDATA":         cfg,
		"XDG_CONFIG_HOME": cfg,
		"HOME":            cfg,
	})

	runner, err := gitx.New(os.Environ)
	if err != nil {
		if failure.Is(err, failure.CodeGitMissing) {
			t.Skip("git is not available")
		}
		t.Fatalf("gitx.New: %v", err)
	}
	project, err := ops.NewProject(runner, ops.ProjectNewOptions{Name: "demo", Dir: base})
	if err != nil {
		t.Fatalf("NewProject: %v", err)
	}
	t.Chdir(project.Root)

	var stdout, stderr bytes.Buffer
	code := Run([]string{"loom", ":push"}, env, &stdout, &stderr)
	wantErr := errLine(i18n.T("en", "error.loom.no_remote", nil))
	if stdout.String() != "" || stderr.String() != wantErr || code != 1 {
		t.Errorf("loom :push = %q/%q/%d, want /%q/1", stdout.String(), stderr.String(), code, wantErr)
	}
}

func TestLoomPullWithoutRemote(t *testing.T) {
	base := t.TempDir()
	cfg := t.TempDir()
	env := envFrom(map[string]string{
		"APPDATA":         cfg,
		"XDG_CONFIG_HOME": cfg,
		"HOME":            cfg,
	})

	runner, err := gitx.New(os.Environ)
	if err != nil {
		if failure.Is(err, failure.CodeGitMissing) {
			t.Skip("git is not available")
		}
		t.Fatalf("gitx.New: %v", err)
	}
	project, err := ops.NewProject(runner, ops.ProjectNewOptions{Name: "demo", Dir: base})
	if err != nil {
		t.Fatalf("NewProject: %v", err)
	}
	t.Chdir(project.Root)

	var stdout, stderr bytes.Buffer
	code := Run([]string{"loom", ":pull"}, env, &stdout, &stderr)
	wantErr := errLine(i18n.T("en", "error.loom.no_remote", nil))
	if stdout.String() != "" || stderr.String() != wantErr || code != 1 {
		t.Errorf("loom :pull = %q/%q/%d, want /%q/1", stdout.String(), stderr.String(), code, wantErr)
	}
}

func TestRepoCheckCLI(t *testing.T) {
	env, project := missingProject(t)
	t.Chdir(project.Root)

	header := i18n.T("en", "cli.repo.check.repo", nil) + "  " + i18n.T("en", "cli.repo.check.state", nil) + "\n"
	runCheck := func() (string, string, int) {
		var stdout, stderr bytes.Buffer
		code := runWithPolicy([]string{"repo", ":check"}, env, &stdout, &stderr, urlnorm.Policy{AllowFile: true})
		return stdout.String(), stderr.String(), code
	}

	out, errOut, code := runCheck()
	want := header + "api" + strings.Repeat(" ", 9) + i18n.T("en", "cli.repo.check.no_clone", nil) + "\n"
	if out != want || errOut != "" || code != 0 {
		t.Fatalf("no-clone = %q/%q/%d, want %q//0", out, errOut, code, want)
	}

	if err := os.MkdirAll(filepath.Join(project.Root, "repos", "api"), 0o755); err != nil {
		t.Fatal(err)
	}
	out, errOut, code = runCheck()
	want = header + "api" + strings.Repeat(" ", 9) + i18n.T("en", "cli.repo.check.unreachable", nil) + "\n"
	if out != want || errOut != "" || code != 1 {
		t.Errorf("unreachable = %q/%q/%d, want %q//1", out, errOut, code, want)
	}
}

func TestPendingMigrationsBlockWrites(t *testing.T) {
	base := t.TempDir()
	cfg := t.TempDir()
	env := envFrom(map[string]string{
		"APPDATA":         cfg,
		"XDG_CONFIG_HOME": cfg,
		"HOME":            cfg,
	})
	runner, err := gitx.New(os.Environ)
	if err != nil {
		if failure.Is(err, failure.CodeGitMissing) {
			t.Skip("git is not available")
		}
		t.Fatalf("gitx.New: %v", err)
	}
	project, err := ops.NewProject(runner, ops.ProjectNewOptions{Name: "demo", Dir: base})
	if err != nil {
		t.Fatalf("NewProject: %v", err)
	}
	t.Chdir(project.Root)

	registry := migrate.NewRegistry()
	for _, kind := range []string{
		migrate.KindState, migrate.KindManifest, migrate.KindKnowledge, migrate.KindPointer,
	} {
		registry.SetSupported(kind, 2)
	}
	restore := migrate.SetDefault(registry)
	defer restore()

	run := func(args ...string) (string, string, int) {
		var stdout, stderr bytes.Buffer
		code := Run(args, env, &stdout, &stderr)
		return stdout.String(), stderr.String(), code
	}

	stdout, stderr, code := run("project", ":status")
	if code != 0 || stdout == "" {
		t.Fatalf("project :status = %q/%q/%d", stdout, stderr, code)
	}
	if got := strings.Count(stderr, "[warn] "); got != 3 {
		t.Errorf("status warnings = %q, want 3 pending notices", stderr)
	}

	stdout, stderr, code = run("project", ":doctor")
	if code != 0 || stderr != "" || !strings.Contains(stdout, filepath.Join(project.Root, ".trama", "state.json")) {
		t.Errorf("project :doctor = %q/%q/%d, want pending findings", stdout, stderr, code)
	}

	stdout, stderr, code = run("repo", ":list")
	if code != 0 || stderr != "" || stdout != line(i18n.T("en", "cli.repo.list.empty", nil)) {
		t.Errorf("repo :list = %q/%q/%d, want no block", stdout, stderr, code)
	}

	statePath := filepath.Join(project.Root, ".trama", "state.json")
	manifestPath := filepath.Join(project.Root, "loom", "loom.json")
	knowledgePath := filepath.Join(project.Root, "loom", "knowledge", "main", "knowledge.json")
	files := strings.Join([]string{
		statePath + " (1->2)",
		manifestPath + " (1->2)",
		knowledgePath + " (1->2)",
	}, ", ")
	stdout, stderr, code = run("repo", ":fetch")
	wantErr := errLine(i18n.T("en", "error.migrate.pending", map[string]string{"files": files}))
	if stdout != "" || stderr != wantErr || code != 1 {
		t.Errorf("repo :fetch = %q/%q/%d, want /%q/1", stdout, stderr, code, wantErr)
	}
}

func TestRepoCommands(t *testing.T) {
	base := t.TempDir()
	cfg := t.TempDir()
	env := envFrom(map[string]string{
		"APPDATA":         cfg,
		"XDG_CONFIG_HOME": cfg,
		"HOME":            cfg,
	})

	runner, err := gitx.New(os.Environ)
	if err != nil {
		if failure.Is(err, failure.CodeGitMissing) {
			t.Skip("git is not available")
		}
		t.Fatalf("gitx.New: %v", err)
	}
	project, err := ops.NewProject(runner, ops.ProjectNewOptions{
		Name:       "demo",
		Dir:        base,
		LoomRemote: "https://github.com/x/loom",
	})
	if err != nil {
		t.Fatalf("NewProject: %v", err)
	}
	t.Chdir(project.Root)

	run := func(args ...string) (string, string, int) {
		t.Helper()

		var stdout, stderr bytes.Buffer
		code := Run(args, env, &stdout, &stderr)
		return stdout.String(), stderr.String(), code
	}

	out, errOut, code := run("repo", ":list")
	want := line(i18n.T("en", "cli.repo.list.empty", nil))
	if out != want || errOut != "" || code != 0 {
		t.Errorf("empty list = %q/%q/%d, want %q//0", out, errOut, code, want)
	}

	_, errOut, code = run("repo", ":add", "http://github.com/x/api")
	want = errLine(i18n.T("en", "error.url.scheme", map[string]string{"scheme": "http"}))
	if errOut != want || code != 1 {
		t.Errorf("bad scheme = %q/%d, want %q/1", errOut, code, want)
	}

	_, errOut, code = run("repo", ":add", "--name", "..", "https://github.com/x/api")
	want = errLine(i18n.T("en", "error.repo.invalid_name", map[string]string{"name": ".."}))
	if errOut != want || code != 2 {
		t.Errorf("unsafe name = %q/%d, want %q/2", errOut, code, want)
	}

	_, errOut, code = run("repo", ":remove", "missing")
	want = errLine(i18n.T("en", "error.repo.not_found", map[string]string{"name": "missing"}))
	if errOut != want || code != 1 {
		t.Errorf("missing remove = %q/%d, want %q/1", errOut, code, want)
	}

	manifestPath := filepath.Join(project.Loom, "loom.json")
	var manifest format.Manifest
	if err := store.ReadJSON(manifestPath, &manifest); err != nil {
		t.Fatal(err)
	}
	manifest.Repos = append(manifest.Repos, format.Repo{
		Name:      "api",
		URL:       "https://github.com/x/api",
		Branch:    "main",
		Knowledge: "main",
	})
	if err := store.WriteJSON(manifestPath, manifest); err != nil {
		t.Fatal(err)
	}

	out, errOut, code = run("repo", ":list")
	want = tableText([][]string{
		{
			i18n.T("en", "cli.repo.list.name", nil),
			i18n.T("en", "cli.repo.list.url", nil),
			i18n.T("en", "cli.repo.list.branch", nil),
			i18n.T("en", "cli.repo.list.clone", nil),
		},
		{"api", "https://github.com/x/api", "main", i18n.T("en", "cli.repo.list.clone.missing", nil)},
	})
	if out != want || errOut != "" || code != 0 {
		t.Errorf("list missing clone = %q/%q/%d, want %q//0", out, errOut, code, want)
	}

	if err := os.MkdirAll(filepath.Join(project.Root, "repos", "api"), 0o755); err != nil {
		t.Fatal(err)
	}
	out, _, _ = run("repo", ":list")
	want = tableText([][]string{
		{
			i18n.T("en", "cli.repo.list.name", nil),
			i18n.T("en", "cli.repo.list.url", nil),
			i18n.T("en", "cli.repo.list.branch", nil),
			i18n.T("en", "cli.repo.list.clone", nil),
		},
		{"api", "https://github.com/x/api", "main", i18n.T("en", "cli.repo.list.clone.present", nil)},
	})
	if out != want {
		t.Errorf("list present clone = %q, want %q", out, want)
	}
}

func TestRepoAddOutsideProject(t *testing.T) {
	cfg := t.TempDir()
	env := envFrom(map[string]string{
		"APPDATA":         cfg,
		"XDG_CONFIG_HOME": cfg,
		"HOME":            cfg,
	})
	t.Chdir(t.TempDir())

	var stdout, stderr bytes.Buffer
	code := Run([]string{"repo", ":add", "https://github.com/x/api"}, env, &stdout, &stderr)
	want := errLine(i18n.T("en", "error.project.not_found", map[string]string{"path": mustGetwd(t)}))
	if stdout.String() != "" || stderr.String() != want || code != 1 {
		t.Errorf("outside project = %q/%q/%d, want /%q/1", stdout.String(), stderr.String(), code, want)
	}
}

// mustGetwd returns the current directory for a message that embeds it.
func mustGetwd(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestRepoAddWithoutLoomRemote(t *testing.T) {
	base := t.TempDir()
	cfg := t.TempDir()
	env := envFrom(map[string]string{
		"APPDATA":         cfg,
		"XDG_CONFIG_HOME": cfg,
		"HOME":            cfg,
	})

	runner, err := gitx.New(os.Environ)
	if err != nil {
		if failure.Is(err, failure.CodeGitMissing) {
			t.Skip("git is not available")
		}
		t.Fatalf("gitx.New: %v", err)
	}
	project, err := ops.NewProject(runner, ops.ProjectNewOptions{Name: "demo", Dir: base})
	if err != nil {
		t.Fatalf("NewProject: %v", err)
	}
	t.Chdir(project.Root)

	var stdout, stderr bytes.Buffer
	code := Run([]string{"repo", ":add", "https://github.com/x/api"}, env, &stdout, &stderr)
	want := errLine(i18n.T("en", "error.loom.no_remote", nil))
	if stdout.String() != "" || stderr.String() != want || code != 1 {
		t.Errorf("no loom remote = %q/%q/%d, want /%q/1", stdout.String(), stderr.String(), code, want)
	}
}

func TestRepoRemoveWithoutClone(t *testing.T) {
	base := t.TempDir()
	cfg := t.TempDir()
	env := envFrom(map[string]string{
		"APPDATA":         cfg,
		"XDG_CONFIG_HOME": cfg,
		"HOME":            cfg,
	})

	runner, err := gitx.New(os.Environ)
	if err != nil {
		if failure.Is(err, failure.CodeGitMissing) {
			t.Skip("git is not available")
		}
		t.Fatalf("gitx.New: %v", err)
	}
	project, err := ops.NewProject(runner, ops.ProjectNewOptions{
		Name:       "demo",
		Dir:        base,
		LoomRemote: "https://github.com/x/loom",
	})
	if err != nil {
		t.Fatalf("NewProject: %v", err)
	}
	t.Chdir(project.Root)

	manifestPath := filepath.Join(project.Loom, "loom.json")
	var manifest format.Manifest
	if err := store.ReadJSON(manifestPath, &manifest); err != nil {
		t.Fatal(err)
	}
	manifest.Repos = append(manifest.Repos, format.Repo{
		Name:      "api",
		URL:       "https://github.com/x/api",
		Branch:    "main",
		Knowledge: "main",
	})
	if err := store.WriteJSON(manifestPath, manifest); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	code := Run([]string{"repo", ":remove", "api"}, env, &stdout, &stderr)
	want := line(i18n.T("en", "cli.repo.remove.done", map[string]string{"name": "api"})) +
		line(i18n.T("en", "cli.repo.remove.no_clone", nil)) +
		line(i18n.T("en", "cli.repo.manifest.local", nil))
	if stdout.String() != want || stderr.String() != "" || code != 0 {
		t.Fatalf("remove = %q/%q/%d, want %q//0", stdout.String(), stderr.String(), code, want)
	}

	var after format.Manifest
	if err := store.ReadJSON(manifestPath, &after); err != nil {
		t.Fatal(err)
	}
	if len(after.Repos) != 0 {
		t.Errorf("manifest still has %+v", after.Repos)
	}
}

func TestWriteWarnings(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name    string
		warning ops.Warning
		want    string
	}{
		{
			name:    "push skipped without upstream",
			warning: ops.Warning{Code: guard.WarningPushSkipped, Reason: guard.ReasonNoUpstream},
			want: line(i18n.T("en", "warn.push_skipped", map[string]string{
				"reason": i18n.T("en", "warn.push.reason.no_upstream", nil),
			})),
		},
		{
			name:    "push skipped with foreign commits",
			warning: ops.Warning{Code: guard.WarningPushSkipped, Reason: guard.ReasonForeignCommits},
			want: line(i18n.T("en", "warn.push_skipped", map[string]string{
				"reason": i18n.T("en", "warn.push.reason.foreign_commits", nil),
			})),
		},
		{
			name:    "public repo private loom",
			warning: ops.Warning{Code: ops.WarningPublicRepoPrivateLoom},
			want:    line(i18n.T("en", "warn.public_repo_private_loom", nil)),
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			p := ui.New(&stdout, &stderr, false, false)
			writeWarnings(p, "en", []ops.Warning{tc.warning})
			want := "[warn] " + tc.want
			if stderr.String() != want {
				t.Errorf("warning = %q, want %q", stderr.String(), want)
			}
		})
	}

	if got := pushReason("en", "other"); got != "other" {
		t.Errorf("pushReason(other) = %q, want the raw reason", got)
	}
}

func TestProjectJoinInvalidURL(t *testing.T) {
	cfg := t.TempDir()
	env := envFrom(map[string]string{
		"APPDATA":         cfg,
		"XDG_CONFIG_HOME": cfg,
		"HOME":            cfg,
	})
	if _, err := gitx.New(os.Environ); err != nil {
		if failure.Is(err, failure.CodeGitMissing) {
			t.Skip("git is not available")
		}
		t.Fatalf("gitx.New: %v", err)
	}

	work := t.TempDir()
	t.Chdir(work)

	var stdout, stderr bytes.Buffer
	code := Run([]string{"project", ":join", "http://github.com/x/loom"}, env, &stdout, &stderr)
	want := errLine(i18n.T("en", "error.url.scheme", map[string]string{"scheme": "http"}))
	if stdout.String() != "" || stderr.String() != want || code != 1 {
		t.Errorf("join = %q/%q/%d, want /%q/1", stdout.String(), stderr.String(), code, want)
	}
	entries, err := os.ReadDir(work)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Errorf("leftovers in %s: %v", work, entries)
	}
}

func TestRepoFetchEmpty(t *testing.T) {
	base := t.TempDir()
	cfg := t.TempDir()
	env := envFrom(map[string]string{
		"APPDATA":         cfg,
		"XDG_CONFIG_HOME": cfg,
		"HOME":            cfg,
	})

	runner, err := gitx.New(os.Environ)
	if err != nil {
		if failure.Is(err, failure.CodeGitMissing) {
			t.Skip("git is not available")
		}
		t.Fatalf("gitx.New: %v", err)
	}
	project, err := ops.NewProject(runner, ops.ProjectNewOptions{Name: "demo", Dir: base})
	if err != nil {
		t.Fatalf("NewProject: %v", err)
	}
	t.Chdir(project.Root)

	var stdout, stderr bytes.Buffer
	code := Run([]string{"repo", ":fetch"}, env, &stdout, &stderr)
	want := line(i18n.T("en", "cli.repo.fetch.none", nil))
	if stdout.String() != want || stderr.String() != "" || code != 0 {
		t.Errorf("fetch = %q/%q/%d, want %q//0", stdout.String(), stderr.String(), code, want)
	}
}

func TestReportFetched(t *testing.T) {
	t.Parallel()
	boom := failure.New(failure.CodeGitFailed, "error.git.failed", map[string]string{"stderr": "boom"})
	repos := []ops.FetchResult{
		{Name: "api", Path: "/p/api", Cloned: true},
		{Name: "bot", Path: "/p/bot", Err: boom},
	}

	var stdout, stderr bytes.Buffer
	p := ui.New(&stdout, &stderr, false, false)
	code := reportFetched("en", repos, p)
	wantOut := line(i18n.T("en", "cli.repo.fetch.done", map[string]string{"name": "api", "path": "/p/api"}))
	wantErr := errLine(i18n.T("en", "error.git.failed", map[string]string{"stderr": "boom"})) +
		errLine(i18n.T("en", "cli.repo.fetch.failed", map[string]string{"count": "1"}))
	if stdout.String() != wantOut || stderr.String() != wantErr || code != 1 {
		t.Errorf("report = %q/%q/%d, want %q/%q/1", stdout.String(), stderr.String(), code, wantOut, wantErr)
	}
}

func TestAgentCommands(t *testing.T) {
	base := t.TempDir()
	cfg := t.TempDir()
	env := envFrom(map[string]string{
		"APPDATA":         cfg,
		"XDG_CONFIG_HOME": cfg,
		"HOME":            cfg,
	})

	runner, err := gitx.New(os.Environ)
	if err != nil {
		if failure.Is(err, failure.CodeGitMissing) {
			t.Skip("git is not available")
		}
		t.Fatalf("gitx.New: %v", err)
	}
	project, err := ops.NewProject(runner, ops.ProjectNewOptions{
		Name:       "demo",
		Dir:        base,
		LoomRemote: "https://github.com/x/loom",
	})
	if err != nil {
		t.Fatalf("NewProject: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(project.Loom, "skills", "alpha"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(project.Loom, "skills", "alpha", "SKILL.md"), []byte("# alpha\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Chdir(project.Root)

	run := func(args ...string) (string, string, int) {
		t.Helper()

		var stdout, stderr bytes.Buffer
		code := Run(args, env, &stdout, &stderr)
		return stdout.String(), stderr.String(), code
	}

	out, errOut, code := run("agent", ":add", "--mode", "project", "claude")
	want := line(i18n.T("en", "cli.agent.add.done", map[string]string{
		"agent": "claude",
		"mode":  i18n.T("en", "cli.mode.project", nil),
	})) + line(i18n.T("en", "cli.agent.add.claude_imports", nil))
	if out != want || errOut != "" || code != 0 {
		t.Errorf("agent :add = %q/%q/%d, want %q//0", out, errOut, code, want)
	}
	if _, err := os.Stat(filepath.Join(project.Root, "CLAUDE.md")); err != nil {
		t.Errorf("CLAUDE.md missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(project.Root, ".claude", "skills", "alpha", "SKILL.md")); err != nil {
		t.Errorf("skill missing: %v", err)
	}

	out, errOut, code = run("agent", ":list")
	want = tableText([][]string{
		{
			i18n.T("en", "cli.agent.list.agent", nil),
			i18n.T("en", "cli.agent.list.state", nil),
			i18n.T("en", "cli.agent.list.mode", nil),
			i18n.T("en", "cli.agent.list.repos", nil),
		},
		{"claude", i18n.T("en", "cli.agent.list.active", nil), i18n.T("en", "cli.mode.project", nil), "-"},
		{"opencode", i18n.T("en", "cli.agent.list.inactive", nil), "-", "-"},
	})
	if out != want || errOut != "" || code != 0 {
		t.Errorf("agent :list = %q/%q/%d, want %q//0", out, errOut, code, want)
	}

	out, errOut, code = run("agent", ":remove", "claude")
	want = line(i18n.T("en", "cli.agent.remove.done", map[string]string{"agent": "claude"}))
	if out != want || errOut != "" || code != 0 {
		t.Errorf("agent :remove = %q/%q/%d, want %q//0", out, errOut, code, want)
	}

	_, errOut, code = run("agent", ":remove", "claude")
	want = errLine(i18n.T("en", "error.agent.not_active", map[string]string{"agent": "claude"}))
	if errOut != want || code != 1 {
		t.Errorf("second remove = %q/%d, want %q/1", errOut, code, want)
	}

	_, errOut, code = run("agent", ":add", "bogus")
	want = errLine(i18n.T("en", "error.agent.unknown", map[string]string{"agent": "bogus"}))
	if errOut != want || code != 1 {
		t.Errorf("unknown agent = %q/%d, want %q/1", errOut, code, want)
	}

	_, errOut, code = run("agent", ":add", "--mode", "project", "--repos", "all", "opencode")
	want = errLine(i18n.T("en", "error.cli.invalid_value", map[string]string{"flag": "--repos", "value": "all"}))
	if errOut != want || code != 2 {
		t.Errorf("project repos = %q/%d, want %q/2", errOut, code, want)
	}
}

func TestAgentListEmpty(t *testing.T) {
	base := t.TempDir()
	cfg := t.TempDir()
	env := envFrom(map[string]string{
		"APPDATA":         cfg,
		"XDG_CONFIG_HOME": cfg,
		"HOME":            cfg,
	})
	runner, err := gitx.New(os.Environ)
	if err != nil {
		if failure.Is(err, failure.CodeGitMissing) {
			t.Skip("git is not available")
		}
		t.Fatalf("gitx.New: %v", err)
	}
	project, err := ops.NewProject(runner, ops.ProjectNewOptions{Name: "demo", Dir: base})
	if err != nil {
		t.Fatalf("NewProject: %v", err)
	}

	knowledgePath := filepath.Join(project.Loom, "knowledge", "main", "knowledge.json")
	var knowledge format.Knowledge
	if err := store.ReadJSON(knowledgePath, &knowledge); err != nil {
		t.Fatal(err)
	}
	knowledge.Agents = []string{}
	if err := store.WriteJSON(knowledgePath, knowledge); err != nil {
		t.Fatal(err)
	}
	t.Chdir(project.Root)

	var stdout, stderr bytes.Buffer
	code := Run([]string{"agent", ":list"}, env, &stdout, &stderr)
	want := line(i18n.T("en", "cli.agent.list.empty", nil))
	if stdout.String() != want || stderr.String() != "" || code != 0 {
		t.Errorf("list = %q/%q/%d, want %q//0", stdout.String(), stderr.String(), code, want)
	}
}

func TestProjectAgentFlow(t *testing.T) {
	base := t.TempDir()
	cfg := t.TempDir()
	env := envFrom(map[string]string{
		"APPDATA":         cfg,
		"XDG_CONFIG_HOME": cfg,
		"HOME":            cfg,
	})

	runner, err := gitx.New(os.Environ)
	if err != nil {
		if failure.Is(err, failure.CodeGitMissing) {
			t.Skip("git is not available")
		}
		t.Fatalf("gitx.New: %v", err)
	}
	project, err := ops.NewProject(runner, ops.ProjectNewOptions{
		Name:       "demo",
		Dir:        base,
		LoomRemote: "https://github.com/x/loom",
	})
	if err != nil {
		t.Fatalf("NewProject: %v", err)
	}
	git := func(dir string, args ...string) {
		t.Helper()
		res, err := runner.Run(context.Background(), dir, gitx.Opts{}, args...)
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, res.Stderr)
		}
	}
	repo := filepath.Join(project.Root, "repos", "api")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	git(repo, "init", "-b", "main")
	git(repo, "config", "user.name", "Trama Test")
	git(repo, "config", "user.email", "trama@example.com")
	if err := os.WriteFile(filepath.Join(repo, "user.txt"), []byte("keep\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(repo, "add", "user.txt")
	git(repo, "commit", "-m", "user")

	if err := os.MkdirAll(filepath.Join(project.Loom, "skills", "alpha"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(project.Loom, "skills", "alpha", "SKILL.md"), []byte("# alpha\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	manifestPath := filepath.Join(project.Loom, "loom.json")
	var manifest format.Manifest
	if err := store.ReadJSON(manifestPath, &manifest); err != nil {
		t.Fatal(err)
	}
	manifest.Repos = append(manifest.Repos, format.Repo{
		Name: "api", URL: "https://github.com/x/api", Branch: "main", Knowledge: "main",
	})
	if err := store.WriteJSON(manifestPath, manifest); err != nil {
		t.Fatal(err)
	}
	git(project.Loom, "config", "user.name", "Trama Test")
	git(project.Loom, "config", "user.email", "trama@example.com")
	git(project.Loom, "add", "-A")
	git(project.Loom, "commit", "-m", "loom")
	t.Chdir(project.Root)

	run := func(args ...string) (string, string, int) {
		t.Helper()
		var stdout, stderr bytes.Buffer
		code := Run(args, env, &stdout, &stderr)
		return stdout.String(), stderr.String(), code
	}

	out, errOut, code := run("project", ":link")
	want := line(i18n.T("en", "cli.project.link.none", nil))
	if out != want || errOut != "" || code != 0 {
		t.Errorf("link without agents = %q/%q/%d, want %q//0", out, errOut, code, want)
	}

	out, errOut, code = run("agent", ":add", "claude")
	want = line(i18n.T("en", "cli.agent.add.done", map[string]string{
		"agent": "claude", "mode": i18n.T("en", "cli.mode.repo", nil),
	})) + line(i18n.T("en", "cli.agent.add.repos", map[string]string{"repos": "api"})) +
		line(i18n.T("en", "cli.agent.add.claude_imports", nil))
	if out != want || errOut != "" || code != 0 {
		t.Errorf("agent :add = %q/%q/%d, want %q//0", out, errOut, code, want)
	}

	out, errOut, code = run("project", ":status")
	want = line(i18n.T("en", "cli.project.status.loom", map[string]string{
		"branch": "main", "state": i18n.T("en", "cli.project.status.clean", nil),
	})) + tableText([][]string{
		{
			i18n.T("en", "cli.project.status.repo_name", nil),
			i18n.T("en", "cli.project.status.repo_state", nil),
		},
		{"api", i18n.T("en", "cli.project.status.present", nil)},
	}) + tableText([][]string{
		{
			i18n.T("en", "cli.project.status.agent_name", nil),
			i18n.T("en", "cli.project.status.ok", nil),
			i18n.T("en", "cli.project.status.missing_count", nil),
			i18n.T("en", "cli.project.status.edited", nil),
			i18n.T("en", "cli.project.status.broken", nil),
		},
		{"claude", "3", "0", "0", "0"},
	})
	if out != want || errOut != "" || code != 0 {
		t.Errorf("status = %q/%q/%d, want %q//0", out, errOut, code, want)
	}

	out, errOut, code = run("project", ":unlink")
	want = line(i18n.T("en", "cli.project.unlink.done", map[string]string{"agents": "1"}))
	if out != want || errOut != "" || code != 0 {
		t.Errorf("unlink = %q/%q/%d, want %q//0", out, errOut, code, want)
	}
	if _, err := os.Stat(filepath.Join(repo, "CLAUDE.md")); !os.IsNotExist(err) {
		t.Error("unlink left CLAUDE.md")
	}

	out, errOut, code = run("agent", ":remove", "claude")
	want = line(i18n.T("en", "cli.agent.remove.done", map[string]string{"agent": "claude"}))
	if out != want || errOut != "" || code != 0 {
		t.Errorf("agent :remove = %q/%q/%d, want %q//0", out, errOut, code, want)
	}

	out, errOut, code = run("project", ":link")
	want = line(i18n.T("en", "cli.project.link.none", nil))
	if out != want || errOut != "" || code != 0 {
		t.Errorf("link after remove = %q/%q/%d, want %q//0", out, errOut, code, want)
	}
}

func TestProjectDoctor(t *testing.T) {
	base := t.TempDir()
	cfg := t.TempDir()
	env := envFrom(map[string]string{
		"APPDATA":         cfg,
		"XDG_CONFIG_HOME": cfg,
		"HOME":            cfg,
	})

	runner, err := gitx.New(os.Environ)
	if err != nil {
		if failure.Is(err, failure.CodeGitMissing) {
			t.Skip("git is not available")
		}
		t.Fatalf("gitx.New: %v", err)
	}
	project, err := ops.NewProject(runner, ops.ProjectNewOptions{
		Name:       "demo",
		Dir:        base,
		LoomRemote: "https://github.com/x/loom",
	})
	if err != nil {
		t.Fatalf("NewProject: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(project.Loom, "skills", "alpha"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(project.Loom, "skills", "alpha", "SKILL.md"), []byte("# alpha\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Chdir(project.Root)

	run := func(args ...string) (string, string, int) {
		t.Helper()
		var stdout, stderr bytes.Buffer
		code := Run(args, env, &stdout, &stderr)
		return stdout.String(), stderr.String(), code
	}
	if _, _, code := run("agent", ":add", "--mode", "project", "claude"); code != 0 {
		t.Fatalf("agent :add exited with %d", code)
	}

	oldProbe := doctorProbe
	doctorProbe = func(probe driver.Probe) (string, error) {
		if probe.Exe == "claude" {
			return "2.1.268", nil
		}
		return "", os.ErrNotExist
	}
	t.Cleanup(func() { doctorProbe = oldProbe })

	dirLink, fileLink := linkfs.Capabilities(filepath.Join(project.Root, ".trama"))
	yes, no := i18n.T("en", "cli.yes", nil), i18n.T("en", "cli.no", nil)
	dirText, fileText := no, no
	if dirLink {
		dirText = yes
	}
	if fileLink {
		fileText = yes
	}
	want := line(i18n.T("en", "cli.project.doctor.links", map[string]string{"dir": dirText, "file": fileText})) +
		tableText([][]string{
			{
				i18n.T("en", "cli.project.doctor.agents", nil),
				i18n.T("en", "cli.project.doctor.version_header", nil),
				i18n.T("en", "cli.project.doctor.status", nil),
			},
			{"claude", "2.1.268", i18n.T("en", "cli.version.ok", nil)},
		}) +
		tableText([][]string{
			{
				i18n.T("en", "cli.project.doctor.builtin", nil),
				i18n.T("en", "cli.project.doctor.builtin_version", nil),
				i18n.T("en", "cli.project.doctor.builtin_state", nil),
			},
			{"cmd-trama-normalize", "1.2.1", i18n.T("en", "cli.project.doctor.builtin_active", nil)},
		}) +
		line(i18n.T("en", "cli.project.doctor.ok", nil))

	out, errOut, code := run("project", ":doctor")
	if out != want || errOut != "" || code != 0 {
		t.Errorf("doctor = %q/%q/%d, want %q//0", out, errOut, code, want)
	}
}

func TestAgentMissingAskCLI(t *testing.T) {
	env, project := missingProject(t)

	oldTerminal := stdinIsTerminal
	oldReader := stdinReader
	stdinIsTerminal = func() bool { return true }
	stdinReader = strings.NewReader("y\n")
	t.Cleanup(func() {
		stdinIsTerminal = oldTerminal
		stdinReader = oldReader
	})
	t.Chdir(project.Root)

	var stdout, stderr bytes.Buffer
	code := runWithPolicy([]string{"agent", ":add", "claude"}, env, &stdout, &stderr, urlnorm.Policy{AllowFile: true})
	wantOut := line(i18n.T("en", "cli.agent.add.done", map[string]string{
		"agent": "claude", "mode": i18n.T("en", "cli.mode.repo", nil),
	})) + line(i18n.T("en", "cli.agent.add.repos", map[string]string{"repos": "api"})) +
		line(i18n.T("en", "cli.agent.add.claude_imports", nil))
	wantErr := line(i18n.T("en", "cli.repo.missing.list", map[string]string{"repos": "api"})) +
		line(i18n.T("en", "cli.repo.missing.ask", nil))
	if stdout.String() != wantOut || stderr.String() != wantErr || code != 0 {
		t.Fatalf("agent :add = %q/%q/%d, want %q/%q/0", stdout.String(), stderr.String(), code, wantOut, wantErr)
	}
	if _, err := os.Stat(filepath.Join(project.Root, "repos", "api", "CLAUDE.md")); err != nil {
		t.Errorf("api was not materialized: %v", err)
	}
}

func TestAgentMissingAskNoCLI(t *testing.T) {
	env, project := missingProject(t)

	oldTerminal := stdinIsTerminal
	oldReader := stdinReader
	stdinIsTerminal = func() bool { return true }
	stdinReader = strings.NewReader("n\n")
	t.Cleanup(func() {
		stdinIsTerminal = oldTerminal
		stdinReader = oldReader
	})
	t.Chdir(project.Root)

	var stdout, stderr bytes.Buffer
	code := runWithPolicy([]string{"agent", ":add", "claude"}, env, &stdout, &stderr, urlnorm.Policy{AllowFile: true})
	wantErr := line(i18n.T("en", "cli.repo.missing.list", map[string]string{"repos": "api"})) +
		line(i18n.T("en", "cli.repo.missing.ask", nil)) +
		errLine(i18n.T("en", "error.repo.missing_clones", map[string]string{"repos": "api"}))
	if stdout.String() != "" || stderr.String() != wantErr || code != 1 {
		t.Errorf("ask no = %q/%q/%d, want /%q/1", stdout.String(), stderr.String(), code, wantErr)
	}
	if _, err := os.Stat(filepath.Join(project.Root, "repos", "api")); !os.IsNotExist(err) {
		t.Error("the repo was cloned after a no")
	}
}

func TestAgentMissingNoTerminalCLI(t *testing.T) {
	env, project := missingProject(t)

	oldTerminal := stdinIsTerminal
	oldReader := stdinReader
	stdinIsTerminal = func() bool { return false }
	stdinReader = strings.NewReader("y\n")
	t.Cleanup(func() {
		stdinIsTerminal = oldTerminal
		stdinReader = oldReader
	})
	t.Chdir(project.Root)

	var stdout, stderr bytes.Buffer
	code := runWithPolicy([]string{"agent", ":add", "claude"}, env, &stdout, &stderr, urlnorm.Policy{AllowFile: true})
	wantErr := errLine(i18n.T("en", "error.repo.missing_clones", map[string]string{"repos": "api"}))
	if stdout.String() != "" || stderr.String() != wantErr || code != 1 {
		t.Errorf("no terminal = %q/%q/%d, want /%q/1", stdout.String(), stderr.String(), code, wantErr)
	}
}

func TestAgentMissingFetchCLI(t *testing.T) {
	env, project := missingProject(t)

	oldTerminal := stdinIsTerminal
	stdinIsTerminal = func() bool { return false }
	t.Cleanup(func() { stdinIsTerminal = oldTerminal })
	t.Chdir(project.Root)

	var stdout, stderr bytes.Buffer
	code := runWithPolicy([]string{"agent", ":add", "--missing", "fetch", "claude"}, env, &stdout, &stderr, urlnorm.Policy{AllowFile: true})
	if stderr.String() != "" || code != 0 {
		t.Fatalf("fetch = %q/%d, want empty/0", stderr.String(), code)
	}
	if _, err := os.Stat(filepath.Join(project.Root, "repos", "api", "CLAUDE.md")); err != nil {
		t.Errorf("api was not materialized: %v", err)
	}
}

// missingProject creates a project whose only manifest repo has no clone.
func missingProject(t *testing.T) (env func(string) string, project ops.ProjectNewResult) {
	t.Helper()

	home := t.TempDir()
	if err := os.WriteFile(filepath.Join(home, ".gitconfig"),
		[]byte("[user]\n\tname = Trama Test\n\temail = trama@example.com\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")

	base := t.TempDir()
	cfg := t.TempDir()
	env = envFrom(map[string]string{
		"APPDATA":         cfg,
		"XDG_CONFIG_HOME": cfg,
		"HOME":            cfg,
	})
	runner, err := gitx.New(os.Environ)
	if err != nil {
		if failure.Is(err, failure.CodeGitMissing) {
			t.Skip("git is not available")
		}
		t.Fatalf("gitx.New: %v", err)
	}
	project, err = ops.NewProject(runner, ops.ProjectNewOptions{
		Name:       "demo",
		Dir:        base,
		LoomRemote: "https://github.com/x/loom",
	})
	if err != nil {
		t.Fatalf("NewProject: %v", err)
	}
	bare := newBareRepo(t, runner, "api")

	manifestPath := filepath.Join(project.Loom, "loom.json")
	var manifest format.Manifest
	if err := store.ReadJSON(manifestPath, &manifest); err != nil {
		t.Fatal(err)
	}
	manifest.Repos = append(manifest.Repos, format.Repo{
		Name: "api", URL: fileURLOf(bare), Branch: "main", Knowledge: "main",
	})
	if err := store.WriteJSON(manifestPath, manifest); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(project.Loom, "skills", "alpha"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(project.Loom, "skills", "alpha", "SKILL.md"), []byte("# alpha\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return env, project
}

func TestProjectDestinationCLI(t *testing.T) {
	cfg := t.TempDir()
	env := envFrom(map[string]string{
		"APPDATA":         cfg,
		"XDG_CONFIG_HOME": cfg,
		"HOME":            cfg,
	})
	runner, err := gitx.New(os.Environ)
	if err != nil {
		if failure.Is(err, failure.CodeGitMissing) {
			t.Skip("git is not available")
		}
		t.Fatalf("gitx.New: %v", err)
	}

	repo := t.TempDir()
	runGit(t, runner, "", "init", "-b", "main", repo)
	t.Chdir(repo)

	var stdout, stderr bytes.Buffer
	code := Run([]string{"project", ":new", "demo"}, env, &stdout, &stderr)
	toplevel := runGit(t, runner, repo, "rev-parse", "--show-toplevel")
	want := errLine(i18n.T("en", "error.project.inside_repo", map[string]string{"repo": toplevel}))
	if stdout.String() != "" || stderr.String() != want || code != 1 {
		t.Errorf("inside repo = %q/%q/%d, want /%q/1", stdout.String(), stderr.String(), code, want)
	}

	base := t.TempDir()
	project, err := ops.NewProject(runner, ops.ProjectNewOptions{Name: "demo", Dir: base})
	if err != nil {
		t.Fatalf("NewProject: %v", err)
	}
	t.Chdir(project.Root)
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{"project", ":new", "other"}, env, &stdout, &stderr)
	want = errLine(i18n.T("en", "error.project.nested", map[string]string{"project": project.Root}))
	if stdout.String() != "" || stderr.String() != want || code != 1 {
		t.Errorf("nested = %q/%q/%d, want /%q/1", stdout.String(), stderr.String(), code, want)
	}
}

func TestConfigLang(t *testing.T) {
	t.Parallel()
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
	wantErr := errLine(i18n.T("es", "error.config.invalid_lang", map[string]string{"lang": "fr"}))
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

func TestConfigReason(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		err  error
		want string
	}{
		{
			name: "invalid format",
			err:  failure.New(failure.CodeFormatInvalid, "error.format.invalid", nil),
			want: i18n.T("en", "cli.config.reason.format_invalid", nil),
		},
		{
			name: "newer format",
			err:  failure.New(failure.CodeFormatNewer, "error.format.newer", map[string]string{"found": "2", "supported": "1"}),
			want: i18n.T("en", "cli.config.reason.format_newer", map[string]string{"found": "2", "supported": "1"}),
		},
		{
			name: "store read",
			err:  failure.New(failure.CodeStoreRead, "error.store.read", nil),
			want: i18n.T("en", "cli.config.reason.read", nil),
		},
		{
			name: "other",
			err:  errors.New("boom"),
			want: i18n.T("en", "cli.config.reason.other", nil),
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := configReason("en", tc.err); got != tc.want {
				t.Errorf("configReason = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestConfigLoadIgnored(t *testing.T) {
	t.Parallel()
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

			reasonKey := "cli.config.reason.format_invalid"
			var reasonParams map[string]string
			if tc.reasonKey == "error.format.newer" {
				reasonKey = "cli.config.reason.format_newer"
				reasonParams = map[string]string{"found": "2", "supported": "1"}
			}
			reason := i18n.T("en", reasonKey, reasonParams)
			warning := warnLine(i18n.T("en", "cli.config.ignored", map[string]string{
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
			wantHelp := globalHelp("en")
			if !strings.HasPrefix(out, wantHelp) || !strings.Contains(out, i18n.T("en", "help.subjects", nil)) || errOut != warning || code != 0 {
				t.Errorf("--help = %q/%q/%d, want help with subjects and %q/0", out, errOut, code, warning)
			}

			out, errOut, code = run("--version")
			wantVersion := line(i18n.T("en", "cli.version.full", map[string]string{"version": version.Version, "commit": version.Commit, "date": version.Date, "os": runtime.GOOS, "arch": runtime.GOARCH}))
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
			wantErr := errLine(i18n.T("en", tc.writeErrKey, writeParams))
			if out != "" || errOut != warning+wantErr || code != 1 {
				t.Errorf("config :lang en = %q/%q/%d, want /%q/1", out, errOut, code, warning+wantErr)
			}
		})
	}
}

const modulePath = "github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR"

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

	runIn := func(t *testing.T, dir string, args ...string) (string, string, int) {
		t.Helper()

		cmd := exec.Command(binPath, args...)
		cmd.Dir = dir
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
	run := func(t *testing.T, args ...string) (string, string, int) {
		t.Helper()
		return runIn(t, "", args...)
	}

	t.Run("version", func(t *testing.T) {
		stdout, stderr, code := run(t, "--version")
		want := line(i18n.T("en", "cli.version.full", map[string]string{"version": testVersion, "commit": version.Commit, "date": version.Date, "os": runtime.GOOS, "arch": runtime.GOARCH}))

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
		want := errLine(i18n.T("en", "error.cli.unknown_action", map[string]string{"action": ":bogus"}))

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

	t.Run("project new twice", func(t *testing.T) {
		work := t.TempDir()
		want := line(i18n.T("en", "cli.project.new.done", map[string]string{"path": filepath.Join(work, "demo")}))

		stdout, stderr, code := runIn(t, work, "project", ":new", "demo")
		if stdout != want || stderr != "" || code != 0 {
			t.Errorf("first = %q/%q/%d, want %q//0", stdout, stderr, code, want)
		}

		wantErr := errLine(i18n.T("en", "error.project.dir_not_empty", map[string]string{"path": filepath.Join(work, "demo")}))
		stdout, stderr, code = runIn(t, work, "project", ":new", "demo")
		if stdout != "" || stderr != wantErr || code != 1 {
			t.Errorf("second = %q/%q/%d, want /%q/1", stdout, stderr, code, wantErr)
		}
	})
}
