package cli

import (
	"bytes"
	"context"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/a-cubica-r/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/driver"
	"github.com/a-cubica-r/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/failure"
	"github.com/a-cubica-r/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/gitx"
	"github.com/a-cubica-r/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/guard"
	"github.com/a-cubica-r/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/i18n"
	"github.com/a-cubica-r/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/urlnorm"
)

// TestEndToEndM1B walks the whole M1-B flow with local bare remotes, through
// runWithPolicy so file:// is accepted, and checks the tree hash of every
// repository around each command.
func TestEndToEndM1B(t *testing.T) {
	home := t.TempDir()
	gitconfig := "[user]\n\tname = Trama E2E\n\temail = trama@example.com\n"
	if err := os.WriteFile(filepath.Join(home, ".gitconfig"), []byte(gitconfig), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")

	stdinIsTerminal = func() bool { return false }
	t.Cleanup(func() { stdinIsTerminal = terminalStdin })

	cfg := t.TempDir()
	env := envFrom(map[string]string{
		"APPDATA":         cfg,
		"XDG_CONFIG_HOME": cfg,
		"HOME":            cfg,
	})

	r, err := gitx.New(os.Environ)
	if err != nil {
		if failure.Is(err, failure.CodeGitMissing) {
			t.Skip("git is not available")
		}
		t.Fatalf("gitx.New: %v", err)
	}

	apiBare := newBareRepo(t, r, "api")
	botBare := newBareRepo(t, r, "bot")
	loomBare := filepath.Join(t.TempDir(), "loom.git")
	runGit(t, r, "", "init", "--bare", "-b", "main", loomBare)
	apiURL, botURL, loomURL := fileURLOf(apiBare), fileURLOf(botBare), fileURLOf(loomBare)

	work := t.TempDir()
	t.Chdir(work)

	run := func(args ...string) (string, string, int) {
		t.Helper()

		var stdout, stderr bytes.Buffer
		code := runWithPolicy(args, env, &stdout, &stderr, urlnorm.Policy{AllowFile: true})
		return stdout.String(), stderr.String(), code
	}
	requireOK := func(name, stdout, stderr string, code int, want string) {
		t.Helper()
		if stdout != want || stderr != "" || code != 0 {
			t.Fatalf("%s = %q/%q/%d, want %q//0", name, stdout, stderr, code, want)
		}
	}

	root := filepath.Join(work, "demo")
	cloneAPI := filepath.Join(root, "repos", "api")
	cloneBot := filepath.Join(root, "repos", "bot")

	stdout, stderr, code := run("project", ":new", "--loom-remote", loomURL, "demo")
	want := line(i18n.T("en", "cli.project.new.done", map[string]string{"path": root})) +
		line(i18n.T("en", "cli.project.new.remote", map[string]string{"url": loomURL}))
	requireOK("project :new", stdout, stderr, code, want)
	for _, rel := range []string{".trama/state.json", "loom/loom.json", "repos"} {
		if _, err := os.Stat(filepath.Join(root, rel)); err != nil {
			t.Fatalf("missing %s: %v", rel, err)
		}
	}
	t.Chdir(root)

	stdout, stderr, code = run("repo", ":add", apiURL)
	want = line(i18n.T("en", "cli.repo.add.done", map[string]string{"name": "api", "path": cloneAPI})) +
		line(i18n.T("en", "cli.repo.manifest.local", nil))
	requireOK("repo :add api", stdout, stderr, code, want)
	if got := runGit(t, r, apiBare, "log", "-1", "--format=%s", "main"); got != guard.SubjectAdd {
		t.Fatalf("api remote head = %q, want %q", got, guard.SubjectAdd)
	}
	writeRepoFile(t, cloneAPI, "user.txt", "keep api\n")
	hashAPI := treeHash(t, cloneAPI)

	stdout, stderr, code = run("repo", ":add", botURL)
	want = line(i18n.T("en", "cli.repo.add.done", map[string]string{"name": "bot", "path": cloneBot})) +
		line(i18n.T("en", "cli.repo.manifest.local", nil))
	requireOK("repo :add bot", stdout, stderr, code, want)
	if got := treeHash(t, cloneAPI); got != hashAPI {
		t.Error("adding bot changed the api clone")
	}
	hashBot := treeHash(t, cloneBot)

	if err := os.RemoveAll(cloneBot); err != nil {
		t.Fatal(err)
	}
	stdout, stderr, code = run("repo", ":fetch")
	want = line(i18n.T("en", "cli.repo.fetch.done", map[string]string{"name": "bot", "path": cloneBot}))
	requireOK("repo :fetch", stdout, stderr, code, want)
	if got := treeHash(t, cloneBot); got != hashBot {
		t.Error("fetched bot differs from the clone before deletion")
	}
	if got := treeHash(t, cloneAPI); got != hashAPI {
		t.Error("repo :fetch changed the api clone")
	}

	pushLoom(t, r, filepath.Join(root, "loom"))
	joinDir := t.TempDir()
	stdout, stderr, code = run("project", ":join", "--dir", joinDir, loomURL)
	joined := filepath.Join(joinDir, "demo")
	want = line(i18n.T("en", "cli.project.join.done", map[string]string{"path": joined})) +
		line(i18n.T("en", "cli.repo.fetch.done", map[string]string{"name": "api", "path": filepath.Join(joined, "repos", "api")})) +
		line(i18n.T("en", "cli.repo.fetch.done", map[string]string{"name": "bot", "path": filepath.Join(joined, "repos", "bot")}))
	requireOK("project :join", stdout, stderr, code, want)
	if got := treeHash(t, cloneAPI); got != hashAPI {
		t.Error("project :join changed the original api clone")
	}
	for _, name := range []string{"api", "bot"} {
		dir := filepath.Join(joined, "repos", name)
		if _, err := r.Run(context.Background(), dir, gitx.Opts{}, "cat-file", "-e", "HEAD:.trama-loomref.json"); err != nil {
			t.Errorf("%s pointer is not committed in the joined project: %v", name, err)
		}
	}

	joinedBot := filepath.Join(joined, "repos", "bot")
	writeRepoFile(t, joinedBot, "user.txt", "keep bot\n")
	hashJoinedBot := treeHash(t, joinedBot)

	t.Chdir(joined)
	stdout, stderr, code = run("repo", ":remove", "bot")
	want = line(i18n.T("en", "cli.repo.remove.done", map[string]string{"name": "bot"})) +
		line(i18n.T("en", "cli.repo.remove.clone_kept", map[string]string{"path": joinedBot})) +
		line(i18n.T("en", "cli.repo.manifest.local", nil))
	requireOK("repo :remove bot", stdout, stderr, code, want)
	if _, err := os.Stat(joinedBot); err != nil {
		t.Fatalf("the bot clone was deleted: %v", err)
	}
	if got := treeHash(t, joinedBot); got != hashJoinedBot {
		t.Error("repo :remove changed the bot clone tree")
	}
	if got := runGit(t, r, botBare, "log", "-1", "--format=%s", "main"); got != guard.SubjectRemove {
		t.Errorf("bot remote head = %q, want %q", got, guard.SubjectRemove)
	}

	stdout, stderr, code = run("repo", ":list")
	want = line(i18n.T("en", "cli.repo.list.entry", map[string]string{
		"name":   "api",
		"url":    apiURL,
		"branch": "main",
		"clone":  i18n.T("en", "cli.repo.list.clone.present", nil),
	}))
	requireOK("repo :list", stdout, stderr, code, want)
}

func runGit(t *testing.T, r gitx.Runner, dir string, args ...string) string {
	t.Helper()

	res, err := r.Run(context.Background(), dir, gitx.Opts{}, args...)
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, res.Stderr)
	}
	return strings.TrimSpace(res.Stdout)
}

// newBareRepo creates a bare repository on main with one base commit.
func newBareRepo(t *testing.T, r gitx.Runner, name string) string {
	t.Helper()

	base := t.TempDir()
	bare := filepath.Join(base, name+".git")
	runGit(t, r, "", "init", "--bare", "-b", "main", bare)

	seed := filepath.Join(base, "seed")
	runGit(t, r, "", "init", "-b", "main", seed)
	writeRepoFile(t, seed, "README.md", "base\n")
	runGit(t, r, seed, "add", "README.md")
	runGit(t, r, seed, "commit", "-m", "base")
	runGit(t, r, seed, "remote", "add", "origin", "--", bare)
	runGit(t, r, seed, "push", "-u", "origin", "main")
	return bare
}

// pushLoom stands in for loom :push (M3): commit the loom and push it.
func pushLoom(t *testing.T, r gitx.Runner, loom string) {
	t.Helper()

	runGit(t, r, loom, "add", "-A")
	if runGit(t, r, loom, "status", "--porcelain") != "" {
		runGit(t, r, loom, "commit", "-m", "loom")
	}
	runGit(t, r, loom, "push", "-u", "origin", "main")
}

func writeRepoFile(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func treeHash(t *testing.T, dir string) string {
	t.Helper()

	hash, err := guard.TreeHash(dir)
	if err != nil {
		t.Fatalf("TreeHash(%s): %v", dir, err)
	}
	return hash
}

func fileURLOf(path string) string {
	path = filepath.ToSlash(path)
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	return (&url.URL{Scheme: "file", Path: path}).String()
}

func TestEndToEndM2(t *testing.T) {
	home := t.TempDir()
	gitconfig := "[user]\n\tname = Trama E2E\n\temail = trama@example.com\n"
	if err := os.WriteFile(filepath.Join(home, ".gitconfig"), []byte(gitconfig), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	stdinIsTerminal = func() bool { return false }
	t.Cleanup(func() { stdinIsTerminal = terminalStdin })

	cfg := t.TempDir()
	env := envFrom(map[string]string{
		"APPDATA":         cfg,
		"XDG_CONFIG_HOME": cfg,
		"HOME":            cfg,
	})

	r, err := gitx.New(os.Environ)
	if err != nil {
		if failure.Is(err, failure.CodeGitMissing) {
			t.Skip("git is not available")
		}
		t.Fatalf("gitx.New: %v", err)
	}
	apiBare := newBareRepo(t, r, "api")
	botBare := newBareRepo(t, r, "bot")
	loomBare := filepath.Join(t.TempDir(), "loom.git")
	runGit(t, r, "", "init", "--bare", "-b", "main", loomBare)
	apiURL, botURL, loomURL := fileURLOf(apiBare), fileURLOf(botBare), fileURLOf(loomBare)

	work := t.TempDir()
	t.Chdir(work)
	run := func(args ...string) (string, string, int) {
		t.Helper()
		var stdout, stderr bytes.Buffer
		code := runWithPolicy(args, env, &stdout, &stderr, urlnorm.Policy{AllowFile: true})
		return stdout.String(), stderr.String(), code
	}
	requireOK := func(name, stdout, stderr string, code int, want string) {
		t.Helper()
		if stdout != want || stderr != "" || code != 0 {
			t.Fatalf("%s = %q/%q/%d, want %q//0", name, stdout, stderr, code, want)
		}
	}

	root := filepath.Join(work, "demo")
	stdout, stderr, code := run("project", ":new", "--loom-remote", loomURL, "demo")
	requireOK("project :new", stdout, stderr, code,
		line(i18n.T("en", "cli.project.new.done", map[string]string{"path": root}))+
			line(i18n.T("en", "cli.project.new.remote", map[string]string{"url": loomURL})))
	t.Chdir(root)
	if err := os.MkdirAll(filepath.Join(root, "loom", "skills", "alpha"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeRepoFile(t, filepath.Join(root, "loom"), "skills/alpha/SKILL.md", "# alpha\n")

	cloneAPI := filepath.Join(root, "repos", "api")
	cloneBot := filepath.Join(root, "repos", "bot")
	stdout, stderr, code = run("repo", ":add", apiURL)
	requireOK("repo :add api", stdout, stderr, code,
		line(i18n.T("en", "cli.repo.add.done", map[string]string{"name": "api", "path": cloneAPI}))+
			line(i18n.T("en", "cli.repo.manifest.local", nil)))
	stdout, stderr, code = run("repo", ":add", botURL)
	requireOK("repo :add bot", stdout, stderr, code,
		line(i18n.T("en", "cli.repo.add.done", map[string]string{"name": "bot", "path": cloneBot}))+
			line(i18n.T("en", "cli.repo.manifest.local", nil)))

	writeRepoFile(t, cloneAPI, "user.txt", "keep api\n")
	writeRepoFile(t, cloneBot, "user.txt", "keep bot\n")
	baseline := map[string]string{
		"api": treeHash(t, cloneAPI),
		"bot": treeHash(t, cloneBot),
	}

	stdout, stderr, code = run("agent", ":add", "--mode", "project", "claude")
	requireOK("agent :add claude", stdout, stderr, code,
		line(i18n.T("en", "cli.agent.add.done", map[string]string{
			"agent": "claude", "mode": i18n.T("en", "cli.mode.project", nil),
		}))+line(i18n.T("en", "cli.agent.add.claude_imports", nil)))
	if _, err := os.Stat(filepath.Join(root, "CLAUDE.md")); err != nil {
		t.Errorf("project CLAUDE.md missing: %v", err)
	}

	stdout, stderr, code = run("agent", ":add", "opencode")
	requireOK("agent :add opencode", stdout, stderr, code,
		line(i18n.T("en", "cli.agent.add.done", map[string]string{
			"agent": "opencode", "mode": i18n.T("en", "cli.mode.repo", nil),
		}))+line(i18n.T("en", "cli.agent.add.repos", map[string]string{"repos": "api, bot"})))

	if _, stderr, code = run("project", ":status"); code != 0 || stderr != "" {
		t.Errorf("project :status = %d/%q, want 0 and no stderr", code, stderr)
	}

	oldProbe := doctorProbe
	doctorProbe = func(probe driver.Probe) (string, error) {
		if probe.Exe == "claude" {
			return "2.1.268", nil
		}
		return "2.4.1", nil
	}
	out, stderr, code := run("project", ":doctor")
	doctorProbe = oldProbe
	if code != 0 || stderr != "" {
		t.Errorf("project :doctor = %d/%q, want 0 and no stderr", code, stderr)
	}
	if !strings.Contains(out, line(i18n.T("en", "cli.project.doctor.duplicate_skills", nil))) {
		t.Errorf("doctor output %q does not mention the duplicate note", out)
	}

	stdout, stderr, code = run("project", ":unlink")
	requireOK("project :unlink", stdout, stderr, code,
		line(i18n.T("en", "cli.project.unlink.done", map[string]string{"agents": "2"})))
	for name, dir := range map[string]string{"api": cloneAPI, "bot": cloneBot} {
		if got := treeHash(t, dir); got != baseline[name] {
			t.Errorf("%s was not restored by unlink", name)
		}
	}

	stdout, stderr, code = run("project", ":link")
	requireOK("project :link", stdout, stderr, code,
		line(i18n.T("en", "cli.project.link.done", map[string]string{"agents": "2", "entries": "6"})))
	for name, dir := range map[string]string{"api": cloneAPI, "bot": cloneBot} {
		if got := treeHash(t, dir); got == baseline[name] {
			t.Errorf("%s was not re-materialized by link", name)
		}
	}

	stdout, stderr, code = run("agent", ":remove", "opencode")
	requireOK("agent :remove opencode", stdout, stderr, code,
		line(i18n.T("en", "cli.agent.remove.done", map[string]string{"agent": "opencode"})))
	for name, dir := range map[string]string{"api": cloneAPI, "bot": cloneBot} {
		if got := treeHash(t, dir); got != baseline[name] {
			t.Errorf("%s was not restored by agent :remove", name)
		}
		if _, err := os.Stat(filepath.Join(dir, ".opencode")); !os.IsNotExist(err) {
			t.Errorf("%s/.opencode still exists", name)
		}
	}
}
