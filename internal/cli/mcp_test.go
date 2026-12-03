package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/driver"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/gitx"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/urlnorm"
)

// cliBareTemplate is a bare repo built once and copied per test; copying is
// much cheaper than rebuilding the same git history.
var (
	cliBareTemplate string
	cliFixtureRoot  string
)

func setupCLIBareTemplate() {
	root, err := os.MkdirTemp("", "trama-cli-bare-")
	if err != nil {
		return
	}
	r, err := gitx.New(os.Environ)
	if err != nil {
		_ = os.RemoveAll(root)
		return
	}
	bare := filepath.Join(root, "base.git")
	seed := filepath.Join(root, "seed")
	steps := [][]string{
		{"init", "--bare", "-b", "main", bare},
		{"init", "-b", "main", seed},
	}
	for _, step := range steps {
		if _, err := r.Run(context.Background(), root, gitx.Opts{}, step...); err != nil {
			_ = os.RemoveAll(root)
			return
		}
	}
	if err := os.WriteFile(filepath.Join(seed, "README.md"), []byte("base\n"), 0o644); err != nil {
		_ = os.RemoveAll(root)
		return
	}
	push := [][]string{
		{"add", "README.md"},
		{"-c", "user.name=Trama Fixture", "-c", "user.email=fixture@example.com", "commit", "-m", "base"},
		{"remote", "add", "origin", "--", bare},
		{"push", "-u", "origin", "main"},
	}
	for _, args := range push {
		if _, err := r.Run(context.Background(), seed, gitx.Opts{}, args...); err != nil {
			_ = os.RemoveAll(root)
			return
		}
	}
	cliBareTemplate, cliFixtureRoot = bare, root
}

func TestMain(m *testing.M) {
	mcpOpenCodeMajor = func() int { return 0 }
	setupCLIBareTemplate()
	code := m.Run()
	if cliFixtureRoot != "" {
		_ = os.RemoveAll(cliFixtureRoot)
	}
	os.Exit(code)
}

func newCLIMCPProject(t *testing.T, env func(string) string) (gitx.Runner, string, func(...string) (string, string, int)) {
	t.Helper()
	r, err := gitx.New(os.Environ)
	if err != nil {
		t.Skip("git is not available")
	}
	loomBare := filepath.Join(t.TempDir(), "loom.git")
	runGit(t, r, "", "init", "--bare", "-b", "main", loomBare)
	apiBare := newBareRepo(t, r, "api")
	work := t.TempDir()
	t.Chdir(work)
	run := func(args ...string) (string, string, int) {
		t.Helper()
		var stdout, stderr bytes.Buffer
		code := runWithPolicy(args, env, &stdout, &stderr, urlnorm.Policy{AllowFile: true})
		return stdout.String(), stderr.String(), code
	}
	stdout, stderr, code := run("project", ":new", "--loom-remote", fileURLOf(loomBare), "demo")
	if code != 0 {
		t.Fatalf("project :new = %q/%q/%d", stdout, stderr, code)
	}
	root := filepath.Join(work, "demo")
	t.Chdir(root)
	if stdout, stderr, code := run("repo", ":add", fileURLOf(apiBare)); code != 0 {
		t.Fatalf("repo :add = %q/%q/%d", stdout, stderr, code)
	}
	return r, root, run
}

func TestMCPHelpAndGrammar(t *testing.T) {
	cfg := t.TempDir()
	env := envFrom(map[string]string{"APPDATA": cfg, "XDG_CONFIG_HOME": cfg, "HOME": cfg})
	var stdout, stderr bytes.Buffer
	code := runWithPolicy([]string{"mcp", "--help"}, env, &stdout, &stderr, urlnorm.Policy{})
	if code != 0 || !strings.Contains(stdout.String(), ":list") ||
		!strings.Contains(stdout.String(), ":disable") || !strings.Contains(stdout.String(), ":enable") {
		t.Fatalf("mcp help = %q/%q/%d", stdout.String(), stderr.String(), code)
	}
	stdout.Reset()
	stderr.Reset()
	code = runWithPolicy([]string{"mcp", ":disable", "--help"}, env, &stdout, &stderr, urlnorm.Policy{})
	if code != 0 || !strings.Contains(stdout.String(), "mcp :disable <arg>") {
		t.Fatalf("mcp :disable --help = %q/%q/%d", stdout.String(), stderr.String(), code)
	}
}

func TestMCPJSONListAndToggle(t *testing.T) {
	home := t.TempDir()
	if err := os.WriteFile(filepath.Join(home, ".gitconfig"), []byte("[user]\n\tname = Trama E2E\n\temail = trama@example.com\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	oldTerminal := stdinIsTerminal
	stdinIsTerminal = func() bool { return false }
	t.Cleanup(func() { stdinIsTerminal = oldTerminal })

	cfg := t.TempDir()
	env := envFrom(map[string]string{"APPDATA": cfg, "XDG_CONFIG_HOME": cfg, "HOME": cfg})
	_, root, run := newCLIMCPProject(t, env)
	writeCLIFile(t, filepath.Join(root, "loom"), "knowledge/main/mcp/remote.json",
		`{"format":1,"type":"remote","url":"https://example.com/mcp","repos":["api"]}`)

	stdout, stderr, code := run("--json", "mcp", ":list")
	if code != 0 || stderr != "" {
		t.Fatalf("mcp :list = %q/%q/%d", stdout, stderr, code)
	}
	var envelope struct {
		OK      bool           `json:"ok"`
		Command string         `json:"command"`
		Data    []mcpData      `json:"data"`
		Warn    []jsonWarning  `json:"warnings"`
		Error   *jsonErrorData `json:"error"`
	}
	if err := json.Unmarshal([]byte(stdout), &envelope); err != nil {
		t.Fatalf("json: %v\n%s", err, stdout)
	}
	if !envelope.OK || len(envelope.Data) != 1 || envelope.Data[0].Name != "remote" {
		t.Fatalf("envelope = %+v", envelope)
	}

	stdout, stderr, code = run("--json", "mcp", ":disable", "remote")
	if code != 0 || stderr != "" {
		t.Fatalf("disable = %q/%q/%d", stdout, stderr, code)
	}
	if _, err := os.Stat(filepath.Join(root, "repos", "api", ".mcp.json")); !os.IsNotExist(err) {
		t.Fatal(".mcp.json survived disable")
	}
}

type jsonErrorData struct {
	Code    string            `json:"code"`
	Params  map[string]string `json:"params"`
	Message string            `json:"message"`
}

func writeCLIFile(t *testing.T, dir, name, content string) {
	t.Helper()
	path := filepath.Join(dir, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestMCPTrustPromptOnTerminal(t *testing.T) {
	home := t.TempDir()
	if err := os.WriteFile(filepath.Join(home, ".gitconfig"), []byte("[user]\n\tname = Trama E2E\n\temail = trama@example.com\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	oldTerminal, oldReader := stdinIsTerminal, stdinReader
	stdinIsTerminal = func() bool { return true }
	stdinReader = strings.NewReader("y\n")
	t.Cleanup(func() { stdinIsTerminal, stdinReader = oldTerminal, oldReader })

	cfg := t.TempDir()
	env := envFrom(map[string]string{"APPDATA": cfg, "XDG_CONFIG_HOME": cfg, "HOME": cfg})
	_, root, run := newCLIMCPProject(t, env)
	writeCLIFile(t, filepath.Join(root, "loom"), "knowledge/main/mcp/db.json",
		`{"format":1,"type":"local","command":"npx","env":{"DB_HOST":"${DB_HOST}"},"repos":["api"]}`)

	stdout, stderr, code := run("agent", ":add", "claude")
	if code != 0 {
		t.Fatalf("agent :add = %q/%q/%d", stdout, stderr, code)
	}
	if !strings.Contains(stderr, "Trust MCP server db?") || !strings.Contains(stderr, "every environment variable") {
		t.Errorf("trust prompt = %q", stderr)
	}
	if _, err := os.Stat(filepath.Join(root, "repos", "api", ".mcp.json")); err != nil {
		t.Fatalf(".mcp.json: %v", err)
	}
}

func TestDoctorMCPVarCharsNeverLeaksValue(t *testing.T) {
	home := t.TempDir()
	if err := os.WriteFile(filepath.Join(home, ".gitconfig"), []byte("[user]\n\tname = Trama E2E\n\temail = trama@example.com\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	oldTerminal := stdinIsTerminal
	stdinIsTerminal = func() bool { return false }
	oldProbe := doctorProbe
	doctorProbe = func(driver.Probe) (string, error) { return "", os.ErrNotExist }
	t.Cleanup(func() { stdinIsTerminal = oldTerminal; doctorProbe = oldProbe })

	cfg := t.TempDir()
	env := envFrom(map[string]string{"APPDATA": cfg, "XDG_CONFIG_HOME": cfg, "HOME": cfg})
	_, root, run := newCLIMCPProject(t, env)
	secret := "p@$${x}%"
	t.Setenv("TRAMA_TEST_MCP_SECRET", secret)
	writeCLIFile(t, filepath.Join(root, "loom"), "knowledge/main/mcp/remote.json",
		`{"format":1,"type":"remote","url":"https://example.com/mcp","headers":{"Authorization":"${TRAMA_TEST_MCP_SECRET}"},"repos":["api"]}`)
	if stdout, stderr, code := run("agent", ":add", "opencode"); code != 0 {
		t.Fatalf("agent :add = %q/%q/%d", stdout, stderr, code)
	}

	for _, args := range [][]string{
		{"project", ":doctor"},
		{"--json", "project", ":doctor"},
	} {
		stdout, stderr, code := run(args...)
		if code != 0 {
			t.Fatalf("%v = %q/%q/%d", args, stdout, stderr, code)
		}
		if !strings.Contains(stdout, "W_MCP_VAR_CHARS") {
			t.Errorf("%v did not report W_MCP_VAR_CHARS: %q", args, stdout)
		}
		if strings.Contains(stdout, secret) || strings.Contains(stderr, secret) {
			t.Errorf("%v leaked the variable value", args)
		}
	}

	err := filepath.WalkDir(root, func(p string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if entry.Name() == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		info, err := entry.Info()
		if err != nil || info.Size() > 1<<20 {
			return err
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		if strings.Contains(string(data), secret) {
			t.Errorf("%s contains the variable value", p)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestSkillUpdateJSON(t *testing.T) {
	home := t.TempDir()
	if err := os.WriteFile(filepath.Join(home, ".gitconfig"), []byte("[user]\n\tname = Trama E2E\n\temail = trama@example.com\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	oldTerminal := stdinIsTerminal
	stdinIsTerminal = func() bool { return false }
	t.Cleanup(func() { stdinIsTerminal = oldTerminal })

	cfg := t.TempDir()
	env := envFrom(map[string]string{"APPDATA": cfg, "XDG_CONFIG_HOME": cfg, "HOME": cfg})
	_, _, run := newCLIMCPProject(t, env)
	source := t.TempDir()
	writeCLIFile(t, source, "SKILL.md", "---\nname: alpha\ndescription: v1\n---\n")
	if stdout, stderr, code := run("skill", ":add", "--from", "path", source); code != 0 {
		t.Fatalf("skill :add = %q/%q/%d", stdout, stderr, code)
	}
	writeCLIFile(t, source, "SKILL.md", "---\nname: alpha\ndescription: v2\n---\n")

	stdout, stderr, code := run("--json", "skill", ":update", "alpha")
	if code != 0 || stderr != "" {
		t.Fatalf("skill :update = %q/%q/%d", stdout, stderr, code)
	}
	var envelope struct {
		OK   bool            `json:"ok"`
		Data skillUpdateData `json:"data"`
	}
	if err := json.Unmarshal([]byte(stdout), &envelope); err != nil {
		t.Fatalf("json: %v\n%s", err, stdout)
	}
	if !envelope.OK || !envelope.Data.Changed || envelope.Data.ID != "alpha" {
		t.Errorf("envelope = %+v", envelope)
	}
	stdout, _, code = run("--json", "skill", ":update", "alpha")
	if code != 0 {
		t.Fatalf("second update = %q/%d", stdout, code)
	}
	if err := json.Unmarshal([]byte(stdout), &envelope); err != nil {
		t.Fatal(err)
	}
	if !envelope.Data.UpToDate {
		t.Errorf("second envelope = %+v", envelope)
	}
}

func TestProjectLinkRemovesDeletedCommand(t *testing.T) {
	home := t.TempDir()
	if err := os.WriteFile(filepath.Join(home, ".gitconfig"), []byte("[user]\n\tname = Trama E2E\n\temail = trama@example.com\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	oldTerminal := stdinIsTerminal
	stdinIsTerminal = func() bool { return false }
	t.Cleanup(func() { stdinIsTerminal = oldTerminal })

	cfg := t.TempDir()
	env := envFrom(map[string]string{"APPDATA": cfg, "XDG_CONFIG_HOME": cfg, "HOME": cfg})
	_, root, run := newCLIMCPProject(t, env)
	command := filepath.Join(root, "loom", "knowledge", "main", "commands", "cmd-extra.md")
	writeCLIFile(t, filepath.Dir(command), "cmd-extra.md", "---\nname: cmd-extra\ndescription: Extra\n---\nbody\n")
	for _, name := range []string{"claude", "opencode"} {
		if stdout, stderr, code := run("agent", ":add", name); code != 0 {
			t.Fatalf("agent :add %s = %q/%q/%d", name, stdout, stderr, code)
		}
	}
	if stdout, stderr, code := run("project", ":link"); code != 0 {
		t.Fatalf("project :link = %q/%q/%d", stdout, stderr, code)
	}
	for _, rel := range []string{".claude/commands/cmd-extra.md", ".opencode/commands/cmd-extra.md"} {
		if _, err := os.Stat(filepath.Join(root, "repos", "api", rel)); err != nil {
			t.Fatalf("%s was not materialized: %v", rel, err)
		}
	}

	if err := os.Remove(command); err != nil {
		t.Fatal(err)
	}
	if stdout, stderr, code := run("project", ":link"); code != 0 {
		t.Fatalf("second project :link = %q/%q/%d", stdout, stderr, code)
	}
	for _, rel := range []string{".claude/commands/cmd-extra.md", ".opencode/commands/cmd-extra.md"} {
		if _, err := os.Stat(filepath.Join(root, "repos", "api", rel)); !os.IsNotExist(err) {
			t.Errorf("%s survived the prune", rel)
		}
	}
}

func TestLoomPushShowsChangesBeforePushing(t *testing.T) {
	home := t.TempDir()
	if err := os.WriteFile(filepath.Join(home, ".gitconfig"), []byte("[user]\n\tname = Trama E2E\n\temail = trama@example.com\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	oldTerminal := stdinIsTerminal
	stdinIsTerminal = func() bool { return false }
	t.Cleanup(func() { stdinIsTerminal = oldTerminal })

	cfg := t.TempDir()
	env := envFrom(map[string]string{"APPDATA": cfg, "XDG_CONFIG_HOME": cfg, "HOME": cfg})
	_, root, run := newCLIMCPProject(t, env)
	writeRepoFile(t, filepath.Join(root, "loom"), "documents/note.md", "note\n")

	stdout, stderr, code := run("loom", ":push")
	if code != 0 {
		t.Fatalf("loom :push = %q/%q/%d", stdout, stderr, code)
	}
	if !strings.Contains(stdout, "documents/note.md") {
		t.Errorf("output does not list the change: %q", stdout)
	}
	if strings.Contains(stdout, "create mode") || strings.Contains(stderr, "create mode") {
		t.Errorf("git summary leaked: %q/%q", stdout, stderr)
	}
	changes := strings.Index(stdout, "changes to commit:")
	committed := strings.Index(stdout, "committed the loom")
	if changes < 0 || committed < 0 || changes > committed {
		t.Errorf("changes are not shown before the commit: %q", stdout)
	}
}
