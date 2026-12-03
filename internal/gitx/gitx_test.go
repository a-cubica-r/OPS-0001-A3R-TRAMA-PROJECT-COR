package gitx

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/failure"
)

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

func newRunner(t *testing.T) Runner {
	t.Helper()

	r, err := New(os.Environ)
	if err != nil {
		if failure.Is(err, failure.CodeGitMissing) {
			t.Skip("git is not available")
		}
		t.Fatalf("New: %v", err)
	}
	return r
}

func TestFullArgs(t *testing.T) {
	r := &runner{}
	got := r.fullArgs([]string{"status"})
	want := []string{
		"-c", "protocol.ext.allow=never",
		"-c", "gc.auto=0",
		"-c", "maintenance.auto=false",
		"status",
	}
	if !slices.Equal(got, want) {
		t.Errorf("fullArgs = %v, want %v", got, want)
	}
}

func TestEnvironment(t *testing.T) {
	base := []string{
		"PATH=/usr/bin",
		"HOME=/home/user",
		"HTTPS_PROXY=http://proxy:8080",
		"https_proxy=http://proxy:8080",
		"NO_PROXY=localhost",
		"SSL_CERT_FILE=/etc/ssl/cert.pem",
		"GIT_SSL_CAINFO=/etc/ssl/git.pem",
		"XDG_RUNTIME_DIR=/run/user/1000",
		"DBUS_SESSION_BUS_ADDRESS=unix:path=/run/user/1000/bus",
		"GCM_CREDENTIAL_STORE=secretservice",
		"GIT_DIR=/fake/dir",
		"git_dir=/fake/dir-lower",
		"GIT_WORK_TREE=/fake/wt",
		"git_work_tree=/fake/wt-lower",
		"GIT_INDEX_FILE=/fake/index",
		"git_index_file=/fake/index-lower",
		"GIT_OBJECT_DIRECTORY=/fake/objects",
		"git_object_directory=/fake/objects-lower",
		"GIT_ALTERNATE_OBJECT_DIRECTORIES=/fake/alt",
		"git_alternate_object_directories=/fake/alt-lower",
		"GIT_CEILING_DIRECTORIES=/fake/ceiling",
		"git_ceiling_directories=/fake/ceiling-lower",
		"GIT_NAMESPACE=ns",
		"git_namespace=ns-lower",
		"GIT_CONFIG_PARAMETERS=x",
		"git_config_parameters=x-lower",
		"GIT_CONFIG_COUNT=1",
		"git_config_count=1",
		"GIT_CONFIG_KEY_0=x",
		"git_config_key_0=x",
		"GIT_CONFIG_VALUE_0=y",
		"git_config_value_0=y",
		"LC_ALL=fr",
		"lc_all=de",
		"GIT_TERMINAL_PROMPT=1",
		"git_terminal_prompt=1",
	}

	r := &runner{environ: func() []string { return base }, goos: "linux"}
	env := r.environment(Opts{Env: []string{
		"FOO=bar",
		"GIT_DIR=/other",
		"lc_all=es",
	}})
	joined := "\n" + strings.Join(env, "\n") + "\n"

	for _, want := range []string{
		"PATH=/usr/bin",
		"HOME=/home/user",
		"HTTPS_PROXY=http://proxy:8080",
		"https_proxy=http://proxy:8080",
		"NO_PROXY=localhost",
		"SSL_CERT_FILE=/etc/ssl/cert.pem",
		"GIT_SSL_CAINFO=/etc/ssl/git.pem",
		"XDG_RUNTIME_DIR=/run/user/1000",
		"DBUS_SESSION_BUS_ADDRESS=unix:path=/run/user/1000/bus",
		"GCM_CREDENTIAL_STORE=secretservice",
		"FOO=bar",
	} {
		if !strings.Contains(joined, "\n"+want+"\n") {
			t.Errorf("environment is missing %q", want)
		}
	}

	for _, forbidden := range []string{
		"GIT_DIR", "git_dir",
		"GIT_WORK_TREE", "git_work_tree",
		"GIT_INDEX_FILE", "git_index_file",
		"GIT_OBJECT_DIRECTORY", "git_object_directory",
		"GIT_ALTERNATE_OBJECT_DIRECTORIES", "git_alternate_object_directories",
		"GIT_CEILING_DIRECTORIES", "git_ceiling_directories",
		"GIT_NAMESPACE", "git_namespace",
		"GIT_CONFIG_PARAMETERS", "git_config_parameters",
		"GIT_CONFIG_COUNT", "git_config_count",
		"GIT_CONFIG_KEY_0", "git_config_key_0",
		"GIT_CONFIG_VALUE_0", "git_config_value_0",
	} {
		if strings.Contains(joined, "\n"+forbidden+"=") {
			t.Errorf("environment kept %q", forbidden)
		}
	}

	if strings.Contains(joined, "\nLC_ALL=fr\n") || strings.Contains(joined, "\nlc_all=de\n") {
		t.Error("environment kept a user LC_ALL")
	}
	if strings.Contains(joined, "\nGIT_TERMINAL_PROMPT=1\n") || strings.Contains(joined, "\ngit_terminal_prompt=1\n") {
		t.Error("environment kept a user GIT_TERMINAL_PROMPT")
	}

	counts := map[string]int{}
	for _, kv := range env {
		key, _, _ := strings.Cut(kv, "=")
		counts[key]++
	}
	if counts["LC_ALL"] != 1 {
		t.Errorf("LC_ALL count = %d, want 1", counts["LC_ALL"])
	}
	if counts["GIT_TERMINAL_PROMPT"] != 1 {
		t.Errorf("GIT_TERMINAL_PROMPT count = %d, want 1", counts["GIT_TERMINAL_PROMPT"])
	}
	for key, count := range counts {
		if count > 1 {
			t.Errorf("duplicate environment key %q", key)
		}
	}
}

func TestEnvironmentInteractive(t *testing.T) {
	base := []string{"HOME=/home/user", "LC_ALL=fr", "GIT_TERMINAL_PROMPT=1"}
	r := &runner{environ: func() []string { return base }, goos: "linux"}

	env := r.environment(Opts{Interactive: true})
	joined := strings.Join(env, "\n")
	if strings.Contains(joined, "GIT_TERMINAL_PROMPT") {
		t.Error("interactive environment kept GIT_TERMINAL_PROMPT")
	}
	if !strings.Contains(joined, "LC_ALL=C") {
		t.Error("interactive environment does not force LC_ALL=C")
	}
}

func TestEnvironmentWindowsDedup(t *testing.T) {
	base := []string{
		"PATH=C:\\bin",
		"Path=C:\\bin",
		"HTTPS_PROXY=http://proxy",
		"https_proxy=http://proxy",
		"HOME=C:\\Users\\x",
	}
	r := &runner{environ: func() []string { return base }, goos: "windows"}

	env := r.environment(Opts{})
	counts := map[string]int{}
	for _, kv := range env {
		key, _, _ := strings.Cut(kv, "=")
		counts[key]++
	}

	if counts["PATH"]+counts["Path"] != 1 {
		t.Errorf("PATH variants = %d, want 1", counts["PATH"]+counts["Path"])
	}
	if counts["PATH"] != 1 {
		t.Errorf("PATH = %d, want the first spelling", counts["PATH"])
	}
	if counts["HTTPS_PROXY"]+counts["https_proxy"] != 1 {
		t.Errorf("proxy variants = %d, want 1", counts["HTTPS_PROXY"]+counts["https_proxy"])
	}
	if counts["HTTPS_PROXY"] != 1 {
		t.Errorf("HTTPS_PROXY = %d, want the first spelling", counts["HTTPS_PROXY"])
	}
}

func TestParseVersion(t *testing.T) {
	cases := []struct {
		name         string
		output       string
		found        string
		major, minor int
		patch        int
		ok           bool
	}{
		{"plain", "git version 2.30.0\n", "2.30.0", 2, 30, 0, true},
		{"windows", "git version 2.45.1.windows.1\n", "2.45.1", 2, 45, 1, true},
		{"apple", "git version 2.39.3 (Apple Git-145)\n", "2.39.3", 2, 39, 3, true},
		{"no patch", "git version 2.30", "2.30", 2, 30, 0, true},
		{"garbage", "whatever", "", 0, 0, 0, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			major, minor, patch, found, ok := parseVersion(tc.output)
			if major != tc.major || minor != tc.minor || patch != tc.patch || found != tc.found || ok != tc.ok {
				t.Errorf("parseVersion(%q) = %d.%d.%d/%q/%t, want %d.%d.%d/%q/%t",
					tc.output, major, minor, patch, found, ok,
					tc.major, tc.minor, tc.patch, tc.found, tc.ok)
			}
		})
	}
}

func TestCheckVersion(t *testing.T) {
	if err := checkVersion("git version 2.30.0"); err != nil {
		t.Errorf("2.30.0 rejected: %v", err)
	}
	if err := checkVersion("git version 2.45.1.windows.1"); err != nil {
		t.Errorf("windows version rejected: %v", err)
	}

	err := checkVersion("git version 2.29.4")
	requireFailure(t, err, failure.CodeGitTooOld, "error.git.too_old")

	var ferr *failure.Error
	if !errors.As(err, &ferr) {
		t.Fatal("not a failure error")
	}
	if ferr.Params["found"] != "2.29.4" || ferr.Params["min"] != "2.30" {
		t.Errorf("params = %v", ferr.Params)
	}

	requireFailure(t, checkVersion("garbage"), failure.CodeGitFailed, "error.git.failed")
}

func TestSummarize(t *testing.T) {
	input := "fatal: Authentication failed for 'https://user:pass@example.com/x'\n" +
		"line2\nline3\nline4\nline5\nline6"

	got := summarize(input)
	if strings.Contains(got, "user:pass") {
		t.Errorf("summary kept credentials: %q", got)
	}
	if !strings.Contains(got, "https://***@") {
		t.Errorf("summary did not redact the URL: %q", got)
	}
	if lines := strings.Split(got, "\n"); len(lines) > 5 {
		t.Errorf("summary has %d lines, want at most 5", len(lines))
	}
	if summarize("") != "" {
		t.Error("empty stderr did not summarize to empty")
	}
}

func TestIsAuth(t *testing.T) {
	cases := []struct {
		stderr string
		want   bool
	}{
		{"fatal: Authentication failed for 'https://host'", true},
		{"fatal: could not read Username for 'https://host': terminal prompts disabled", true},
		{"Permission denied (publickey).", true},
		{"fatal: not a git repository", false},
	}

	for _, tc := range cases {
		if got := isAuth(tc.stderr); got != tc.want {
			t.Errorf("isAuth(%q) = %t, want %t", tc.stderr, got, tc.want)
		}
	}
}

func TestNew(t *testing.T) {
	r, err := New(os.Environ)
	if err != nil {
		if failure.Is(err, failure.CodeGitMissing) {
			t.Skip("git is not available")
		}
		t.Fatalf("New: %v", err)
	}
	if r == nil {
		t.Fatal("New returned a nil runner")
	}
}

func TestGitMissing(t *testing.T) {
	t.Setenv("PATH", t.TempDir())

	_, err := New(os.Environ)
	requireFailure(t, err, failure.CodeGitMissing, "error.git.missing")
}

func TestRunCanceled(t *testing.T) {
	r := newRunner(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := r.Run(ctx, "", Opts{}, "rev-parse", "--git-dir")
	requireFailure(t, err, failure.CodeGitTimeout, "error.git.timeout")
}

func TestNewWithMinimalTimeout(t *testing.T) {
	_, err := NewWithTimeouts(os.Environ, Timeouts{Local: time.Nanosecond})
	requireFailure(t, err, failure.CodeGitTimeout, "error.git.timeout")
}

func TestSanitizedEnvDoesNotRedirect(t *testing.T) {
	fake := t.TempDir()
	environ := func() []string {
		return append(os.Environ(), "GIT_DIR="+fake)
	}

	r, err := New(environ)
	if err != nil {
		if failure.Is(err, failure.CodeGitMissing) {
			t.Skip("git is not available")
		}
		t.Fatalf("New: %v", err)
	}

	dir := newRepo(t, r)
	res, err := r.Run(context.Background(), dir, Opts{}, "rev-parse", "--show-toplevel")
	if err != nil {
		t.Fatalf("rev-parse: %v\n%s", err, res.Stderr)
	}

	toplevel := strings.TrimSpace(res.Stdout)
	if !sameDir(t, toplevel, dir) {
		t.Errorf("toplevel = %q, want the same folder as %q (GIT_DIR redirected)", toplevel, dir)
	}
	if sameDir(t, toplevel, fake) {
		t.Errorf("toplevel = %q points at the fake GIT_DIR %q", toplevel, fake)
	}
}

// sameDir reports whether two paths name the same directory. It compares file
// identity instead of strings, so an 8.3 short path and its long form (Windows
// TEMP) count as equal.
func sameDir(t *testing.T, a, b string) bool {
	t.Helper()

	infoA, err := os.Stat(a)
	if err != nil {
		t.Fatalf("os.Stat(%q): %v", a, err)
	}
	infoB, err := os.Stat(b)
	if err != nil {
		t.Fatalf("os.Stat(%q): %v", b, err)
	}
	if !infoA.IsDir() || !infoB.IsDir() {
		t.Fatalf("%q or %q is not a directory", a, b)
	}
	return os.SameFile(infoA, infoB)
}

func TestRunURLAfterDashDash(t *testing.T) {
	r := newRunner(t)
	src := newRepo(t, r)
	dst := filepath.Join(t.TempDir(), "clone")

	res, err := r.Run(context.Background(), "", Opts{}, "clone", "--", src, dst)
	if err != nil {
		t.Fatalf("clone: %v\n%s", err, res.Stderr)
	}
	if _, err := os.Stat(filepath.Join(dst, ".git")); err != nil {
		t.Errorf("clone has no .git: %v", err)
	}
}

func newRepo(t *testing.T, r Runner) string {
	t.Helper()

	dir := t.TempDir()
	runGit(t, r, dir, "init", "-b", "main")
	runGit(t, r, dir, "config", "user.name", "Trama Test")
	runGit(t, r, dir, "config", "user.email", "trama@example.com")
	runGit(t, r, dir, "config", "commit.gpgsign", "false")
	writeFile(t, dir, "a.txt", "base\n")
	runGit(t, r, dir, "add", "a.txt")
	runGit(t, r, dir, "commit", "-m", "base")
	return dir
}

func runGit(t *testing.T, r Runner, dir string, args ...string) string {
	t.Helper()

	res, err := r.Run(context.Background(), dir, Opts{}, args...)
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, res.Stderr)
	}
	return strings.TrimSpace(res.Stdout)
}

func runGitFail(t *testing.T, r Runner, dir string, args ...string) {
	t.Helper()
	_, _ = r.Run(context.Background(), dir, Opts{}, args...)
}

func writeFile(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func assertState(t *testing.T, r Runner, dir string, want RepoState) {
	t.Helper()

	got, err := State(r, dir)
	if err != nil {
		t.Fatalf("State: %v", err)
	}
	if got != want {
		t.Errorf("State = %q, want %q", got, want)
	}
}

func TestState(t *testing.T) {
	r := newRunner(t)

	t.Run("clean", func(t *testing.T) {
		dir := newRepo(t, r)
		assertState(t, r, dir, Clean)
	})

	t.Run("merge", func(t *testing.T) {
		dir := newRepo(t, r)
		runGit(t, r, dir, "checkout", "-b", "other")
		writeFile(t, dir, "a.txt", "other\n")
		runGit(t, r, dir, "commit", "-am", "other")
		runGit(t, r, dir, "checkout", "main")
		writeFile(t, dir, "a.txt", "main\n")
		runGit(t, r, dir, "commit", "-am", "main")
		runGitFail(t, r, dir, "merge", "other")
		assertState(t, r, dir, Merge)
	})

	t.Run("rebase", func(t *testing.T) {
		dir := newRepo(t, r)
		runGit(t, r, dir, "checkout", "-b", "topic")
		writeFile(t, dir, "a.txt", "topic\n")
		runGit(t, r, dir, "commit", "-am", "topic")
		runGit(t, r, dir, "checkout", "main")
		writeFile(t, dir, "a.txt", "main\n")
		runGit(t, r, dir, "commit", "-am", "main")
		runGit(t, r, dir, "checkout", "topic")
		runGitFail(t, r, dir, "rebase", "main")
		assertState(t, r, dir, Rebase)
	})

	t.Run("cherry-pick", func(t *testing.T) {
		dir := newRepo(t, r)
		runGit(t, r, dir, "checkout", "-b", "other")
		writeFile(t, dir, "a.txt", "other\n")
		runGit(t, r, dir, "commit", "-am", "other")
		sha := runGit(t, r, dir, "rev-parse", "HEAD")
		runGit(t, r, dir, "checkout", "main")
		writeFile(t, dir, "a.txt", "main\n")
		runGit(t, r, dir, "commit", "-am", "main")
		runGitFail(t, r, dir, "cherry-pick", sha)
		assertState(t, r, dir, CherryPick)
	})

	t.Run("revert", func(t *testing.T) {
		dir := newRepo(t, r)
		writeFile(t, dir, "a.txt", "one\n")
		runGit(t, r, dir, "commit", "-am", "one")
		sha := runGit(t, r, dir, "rev-parse", "HEAD")
		writeFile(t, dir, "a.txt", "two\n")
		runGit(t, r, dir, "commit", "-am", "two")
		runGitFail(t, r, dir, "revert", "--no-edit", sha)
		assertState(t, r, dir, Revert)
	})

	t.Run("bisect", func(t *testing.T) {
		dir := newRepo(t, r)
		writeFile(t, dir, "a.txt", "two\n")
		runGit(t, r, dir, "commit", "-am", "two")
		good := runGit(t, r, dir, "rev-parse", "HEAD~1")
		runGit(t, r, dir, "bisect", "start")
		runGit(t, r, dir, "bisect", "bad", "HEAD")
		runGit(t, r, dir, "bisect", "good", good)
		assertState(t, r, dir, Bisect)
	})

	t.Run("detached", func(t *testing.T) {
		dir := newRepo(t, r)
		head := runGit(t, r, dir, "rev-parse", "HEAD")
		runGit(t, r, dir, "checkout", "--detach", head)
		assertState(t, r, dir, Detached)
	})
}
