package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/driver"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/failure"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/format"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/gitx"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/guard"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/i18n"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/migrate"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/urlnorm"
)

// TestEndToEndM1B walks the whole M1-B flow with local bare remotes, through
// runWithPolicy so file:// is accepted, and checks the tree hash of every
// repository around each command.
func TestEndToEndM1B(t *testing.T) {
	skipShort(t)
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
	want = line(i18n.T("en", "cli.project.join.destination", map[string]string{"path": joined})) +
		line(i18n.T("en", "cli.project.join.done", map[string]string{"path": joined})) +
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
	want = tableText([][]string{
		{
			i18n.T("en", "cli.repo.list.name", nil),
			i18n.T("en", "cli.repo.list.url", nil),
			i18n.T("en", "cli.repo.list.branch", nil),
			i18n.T("en", "cli.repo.list.clone", nil),
		},
		{"api", apiURL, "main", i18n.T("en", "cli.repo.list.clone.present", nil)},
	})
	requireOK("repo :list", stdout, stderr, code, want)
}

func TestEndToEndM3(t *testing.T) {
	skipShort(t)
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
	loomBare := filepath.Join(t.TempDir(), "loom.git")
	runGit(t, r, "", "init", "--bare", "-b", "main", loomBare)
	apiURL, loomURL := fileURLOf(apiBare), fileURLOf(loomBare)

	run := func(args ...string) (string, string, int) {
		t.Helper()
		var stdout, stderr bytes.Buffer
		code := runWithPolicy(args, env, &stdout, &stderr, urlnorm.Policy{AllowFile: true})
		return stdout.String(), stderr.String(), code
	}

	// A creates the project, adds the repo and publishes the loom.
	workA := t.TempDir()
	t.Chdir(workA)
	rootA := filepath.Join(workA, "demo")
	stdout, stderr, code := run("project", ":new", "--loom-remote", loomURL, "demo")
	if code != 0 || stderr != "" {
		t.Fatalf("A project :new = %q/%d", stderr, code)
	}
	t.Chdir(rootA)
	stdout, stderr, code = run("repo", ":add", apiURL)
	if code != 0 || stderr != "" {
		t.Fatalf("A repo :add = %q/%q/%d", stdout, stderr, code)
	}
	stdout, stderr, code = run("agent", ":add", "--mode", "project", "claude")
	if code != 0 || stderr != "" {
		t.Fatalf("A agent :add = %q/%q/%d", stdout, stderr, code)
	}

	stdout, stderr, code = run("loom", ":push")
	if code != 0 || stderr != "" {
		t.Fatalf("A loom :push = %q/%q/%d", stdout, stderr, code)
	}
	wantPushed := i18n.T("en", "cli.loom.push.pushed", map[string]string{"branch": "main", "remote": "origin"})
	if !strings.Contains(stdout, wantPushed) {
		t.Errorf("A loom :push output %q does not contain %q", stdout, wantPushed)
	}
	if got := runGit(t, r, loomBare, "log", "-1", "--format=%s", "main"); got != "chore(loom): update via trama" {
		t.Errorf("loom remote head = %q", got)
	}

	// B joins from the loom, edits the shared instructions, adds a skill and
	// publishes.
	joinDir := t.TempDir()
	t.Chdir(workA)
	stdout, stderr, code = run("project", ":join", "--dir", joinDir, loomURL)
	if code != 0 || stderr != "" {
		t.Fatalf("B project :join = %q/%q/%d", stdout, stderr, code)
	}
	rootB := filepath.Join(joinDir, "demo")
	t.Chdir(rootB)
	writeRepoFile(t, filepath.Join(rootB, "loom"), "knowledge/main/AGENTS.md", "# shared v2\n")
	if err := os.MkdirAll(filepath.Join(rootB, "loom", "skills", "beta"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeRepoFile(t, filepath.Join(rootB, "loom"), "skills/beta/SKILL.md", "# beta\n")

	stdout, stderr, code = run("loom", ":push")
	if code != 0 || stderr != "" {
		t.Fatalf("B loom :push = %q/%q/%d", stdout, stderr, code)
	}

	// A pulls and sees the new skill materialized.
	t.Chdir(rootA)
	stdout, stderr, code = run("loom", ":pull")
	if code != 0 || stderr != "" {
		t.Fatalf("A loom :pull = %q/%q/%d", stdout, stderr, code)
	}
	wantPulled := i18n.T("en", "cli.loom.pull.done", map[string]string{"branch": "main"})
	if !strings.Contains(stdout, wantPulled) {
		t.Errorf("A loom :pull output %q does not contain %q", stdout, wantPulled)
	}
	if _, err := os.Stat(filepath.Join(rootA, ".claude", "skills", "beta", "SKILL.md")); err != nil {
		t.Errorf("the new skill was not re-materialized in A: %v", err)
	}

	// Both projects see the remote pointer as their own.
	wantCheck := tableText([][]string{
		{i18n.T("en", "cli.repo.check.repo", nil), i18n.T("en", "cli.repo.check.state", nil)},
		{"api", i18n.T("en", "cli.repo.check.ok", nil)},
	})
	for name, dir := range map[string]string{"A": rootA, "B": rootB} {
		t.Chdir(dir)
		stdout, stderr, code = run("repo", ":check")
		if stdout != wantCheck || stderr != "" || code != 0 {
			t.Errorf("%s repo :check = %q/%q/%d, want %q//0", name, stdout, stderr, code, wantCheck)
		}
	}
}

func TestEndToEndM4(t *testing.T) {
	skipShort(t)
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
	loomBare := filepath.Join(t.TempDir(), "loom.git")
	runGit(t, r, "", "init", "--bare", "-b", "main", loomBare)
	apiURL, loomURL := fileURLOf(apiBare), fileURLOf(loomBare)

	run := func(args ...string) (string, string, int) {
		t.Helper()
		var stdout, stderr bytes.Buffer
		code := runWithPolicy(args, env, &stdout, &stderr, urlnorm.Policy{AllowFile: true})
		return stdout.String(), stderr.String(), code
	}

	// A creates the project and publishes the format-1 loom.
	workA := t.TempDir()
	t.Chdir(workA)
	rootA := filepath.Join(workA, "demo")
	if stdout, stderr, code := run("project", ":new", "--loom-remote", loomURL, "demo"); code != 0 || stderr != "" {
		t.Fatalf("A project :new = %q/%q/%d", stdout, stderr, code)
	}
	t.Chdir(rootA)
	if stdout, stderr, code := run("repo", ":add", apiURL); code != 0 || stderr != "" {
		t.Fatalf("A repo :add = %q/%q/%d", stdout, stderr, code)
	}
	if stdout, stderr, code := run("loom", ":push"); code != 0 || stderr != "" {
		t.Fatalf("A first loom :push = %q/%q/%d", stdout, stderr, code)
	}

	// B joins while the loom is still format 1.
	joinDir := t.TempDir()
	t.Chdir(workA)
	if stdout, stderr, code := run("project", ":join", "--dir", joinDir, loomURL); code != 0 || stderr != "" {
		t.Fatalf("B project :join = %q/%q/%d", stdout, stderr, code)
	}
	rootB := filepath.Join(joinDir, "demo")

	// The "new" binary understands format 2 for the shared files.
	oldManifest, oldKnowledge := format.SupportedManifestFormat, format.SupportedKnowledgeFormat
	setSupport := func(value int) {
		format.SupportedManifestFormat = value
		format.SupportedKnowledgeFormat = value
	}
	defer func() {
		format.SupportedManifestFormat = oldManifest
		format.SupportedKnowledgeFormat = oldKnowledge
	}()
	newRegistry := func() *migrate.Registry {
		registry := migrate.NewRegistry()
		step := migrate.Migration{
			From: 1,
			Apply: func(data []byte) ([]byte, error) {
				var doc map[string]any
				if err := json.Unmarshal(data, &doc); err != nil {
					return nil, err
				}
				doc["format"] = 2
				return json.Marshal(doc)
			},
		}
		for _, kind := range []string{migrate.KindManifest, migrate.KindKnowledge} {
			registry.SetSupported(kind, 2)
			if err := registry.Add(kind, step); err != nil {
				t.Fatal(err)
			}
		}
		return registry
	}

	setSupport(2)
	restoreRegistry := migrate.SetDefault(newRegistry())
	defer restoreRegistry()

	// A migrates and publishes the format-2 loom.
	t.Chdir(rootA)
	stdout, stderr, code := run("project", ":migrate")
	if code != 0 || stderr != "" {
		t.Fatalf("A project :migrate = %q/%q/%d", stdout, stderr, code)
	}
	if got := fileFormatOf(t, filepath.Join(rootA, "loom", "loom.json")); got != 2 {
		t.Fatalf("A loom.json format = %d, want 2", got)
	}
	if stdout, stderr, code = run("loom", ":push"); code != 0 || stderr != "" {
		t.Fatalf("A migrated loom :push = %q/%q/%d", stdout, stderr, code)
	}

	// The old binary refuses the migrated loom without touching HEAD.
	setSupport(1)
	oldRegistry := migrate.NewRegistry()
	restoreOld := migrate.SetDefault(oldRegistry)
	t.Chdir(rootB)
	headBefore := runGit(t, r, filepath.Join(rootB, "loom"), "rev-parse", "HEAD")
	stdout, stderr, code = run("loom", ":pull")
	if code != 1 || stdout != "" {
		t.Fatalf("B old loom :pull = %q/%q/%d, want E_FORMAT_NEWER", stdout, stderr, code)
	}
	wantNewer := errLine(i18n.T("en", "error.format.newer", map[string]string{
		"file": "loom.json", "found": "2", "supported": "1",
	}))
	if stderr != wantNewer {
		t.Errorf("B old pull stderr = %q, want %q", stderr, wantNewer)
	}
	if got := runGit(t, r, filepath.Join(rootB, "loom"), "rev-parse", "HEAD"); got != headBefore {
		t.Errorf("B HEAD moved from %s to %s", headBefore, got)
	}
	restoreOld()

	// The new binary pulls cleanly and has nothing to migrate.
	setSupport(2)
	restoreNew := migrate.SetDefault(newRegistry())
	defer restoreNew()
	stdout, stderr, code = run("loom", ":pull")
	if code != 0 || stderr != "" {
		t.Fatalf("B new loom :pull = %q/%q/%d", stdout, stderr, code)
	}
	if got := fileFormatOf(t, filepath.Join(rootB, "loom", "loom.json")); got != 2 {
		t.Fatalf("B loom.json format = %d, want 2", got)
	}
	stdout, stderr, code = run("project", ":migrate")
	wantUpToDate := "[ok] " + i18n.T("en", "cli.project.migrate.up_to_date", nil) + "\n"
	if stdout != wantUpToDate || stderr != "" || code != 0 {
		t.Errorf("B project :migrate = %q/%q/%d, want up to date", stdout, stderr, code)
	}

	// B publishes another change; A refuses to migrate while behind.
	t.Chdir(rootB)
	writeRepoFile(t, filepath.Join(rootB, "loom"), "documents/note.md", "note\n")
	if stdout, stderr, code := run("loom", ":push"); code != 0 || stderr != "" {
		t.Fatalf("B loom :push = %q/%q/%d", stdout, stderr, code)
	}
	t.Chdir(rootA)
	_, stderr, code = run("project", ":migrate")
	wantErr := errLine(i18n.T("en", "error.loom.behind", nil))
	if stderr != wantErr || code != 1 {
		t.Errorf("A behind migrate = %q/%d, want %q/1", stderr, code, wantErr)
	}
}

func fileFormatOf(t *testing.T, path string) int {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var header struct {
		Format int `json:"format"`
	}
	if err := json.Unmarshal(raw, &header); err != nil {
		t.Fatal(err)
	}
	return header.Format
}

func TestEndToEndM5(t *testing.T) {
	skipShort(t)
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
	loomBare := filepath.Join(t.TempDir(), "loom.git")
	runGit(t, r, "", "init", "--bare", "-b", "main", loomBare)
	skillBare := newSkillBare(t, r)
	loomURL, skillURL := fileURLOf(loomBare), fileURLOf(skillBare)

	run := func(args ...string) (string, string, int) {
		t.Helper()
		var stdout, stderr bytes.Buffer
		code := runWithPolicy(args, env, &stdout, &stderr, urlnorm.Policy{AllowFile: true})
		return stdout.String(), stderr.String(), code
	}

	workA := t.TempDir()
	t.Chdir(workA)
	rootA := filepath.Join(workA, "demo")
	if stdout, stderr, code := run("project", ":new", "--loom-remote", loomURL, "demo"); code != 0 || stderr != "" {
		t.Fatalf("A project :new = %q/%q/%d", stdout, stderr, code)
	}
	t.Chdir(rootA)
	stdout, stderr, code := run("skill", ":add", skillURL)
	if code != 0 || !strings.Contains(stdout, i18n.T("en", "cli.skill.add.done", map[string]string{"skill": "alpha"})) {
		t.Fatalf("A skill :add = %q/%q/%d", stdout, stderr, code)
	}
	if !strings.Contains(stderr, i18n.T("en", "warn.skill.scripts", map[string]string{"files": "run.sh"})) {
		t.Errorf("A skill :add warnings = %q, want the script notice", stderr)
	}

	loom := filepath.Join(rootA, "loom")
	for _, dir := range []string{
		"knowledge/main/commands",
		"knowledge/main/agents",
		"knowledge/main/adapters/opencode/commands",
	} {
		if err := os.MkdirAll(filepath.Join(loom, filepath.FromSlash(dir)), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	writeRepoFile(t, loom, "knowledge/main/commands/review.md",
		"---\nname: review\ndescription: Review code\nclaude:\n  allowed-tools: Read\nopencode:\n  agent: build\n---\nReview body\n")
	writeRepoFile(t, loom, "knowledge/main/agents/audit.md",
		"---\nname: audit\ndescription: Audit code\n---\nAudit body\n")
	writeRepoFile(t, loom, "knowledge/main/adapters/opencode/commands/review.md", "OVERRIDE\n")

	for _, agent := range []string{"claude", "opencode"} {
		if stdout, stderr, code := run("agent", ":add", "--mode", "project", agent); code != 0 || stderr != "" {
			t.Fatalf("A agent :add %s = %q/%q/%d", agent, stdout, stderr, code)
		}
	}
	if stdout, stderr, code := run("loom", ":push"); code != 0 || stderr != "" {
		t.Fatalf("A loom :push = %q/%q/%d", stdout, stderr, code)
	}

	joinDir := t.TempDir()
	t.Chdir(workA)
	if stdout, stderr, code := run("project", ":join", "--dir", joinDir, loomURL); code != 0 || stderr != "" {
		t.Fatalf("B project :join = %q/%q/%d", stdout, stderr, code)
	}
	rootB := filepath.Join(joinDir, "demo")
	t.Chdir(rootB)
	for _, agent := range []string{"claude", "opencode"} {
		if stdout, stderr, code := run("agent", ":add", "--mode", "project", agent); code != 0 || stderr != "" {
			t.Fatalf("B agent :add %s = %q/%q/%d", agent, stdout, stderr, code)
		}
	}

	for _, rel := range []string{
		".claude/skills/alpha/SKILL.md",
		".claude/commands/review.md",
		".claude/agents/audit.md",
		".opencode/commands/review.md",
		".opencode/agents/audit.md",
	} {
		if _, err := os.Stat(filepath.Join(rootB, filepath.FromSlash(rel))); err != nil {
			t.Errorf("B is missing %s: %v", rel, err)
		}
	}
	override, err := os.ReadFile(filepath.Join(rootB, ".opencode", "commands", "review.md"))
	if err != nil || string(override) != "OVERRIDE\n" {
		t.Errorf("B override = %q, %v", override, err)
	}

	stdout, stderr, code = run("skill", ":list")
	if code != 0 || stderr != "" || !strings.Contains(stdout, "alpha") {
		t.Fatalf("B skill :list = %q/%q/%d", stdout, stderr, code)
	}

	stdout, stderr, code = run("skill", ":remove", "alpha")
	if code != 0 || stderr != "" {
		t.Fatalf("B skill :remove = %q/%q/%d", stdout, stderr, code)
	}
	for _, rel := range []string{".claude/skills/alpha", ".opencode/skills/alpha"} {
		if _, err := os.Stat(filepath.Join(rootB, filepath.FromSlash(rel))); !os.IsNotExist(err) {
			t.Errorf("B still has %s after removal", rel)
		}
	}
}

// newSkillBare creates a bare repo with a valid SKILL.md and one script.
func newSkillBare(t *testing.T, r gitx.Runner) string {
	t.Helper()
	base := t.TempDir()
	seed := filepath.Join(base, "seed")
	runGit(t, r, "", "init", "-b", "main", seed)
	writeRepoFile(t, seed, "SKILL.md", "---\nname: alpha\ndescription: Alpha skill\n---\n# Alpha\n")
	writeRepoFile(t, seed, "run.sh", "#!/bin/sh\n")
	runGit(t, r, seed, "add", "-A")
	runGit(t, r, seed, "commit", "-m", "skill")
	bare := filepath.Join(base, "skill.git")
	runGit(t, r, "", "init", "--bare", "-b", "main", bare)
	runGit(t, r, seed, "remote", "add", "origin", "--", bare)
	runGit(t, r, seed, "push", "-u", "origin", "main")
	return bare
}

func TestEndToEndM6(t *testing.T) {
	skipShort(t)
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

	apiBare := newRepoWithFilesCLI(t, r, map[string]string{
		"AGENTS.md":                 "# repo agents\n",
		"CLAUDE.md":                 "# repo claude\n",
		".claude/commands/x.md":     "---\nname: x\ndescription: X\n---\nRun x\n",
		".claude/skills/s/SKILL.md": "---\nname: s\ndescription: S\n---\n# S\n",
		".claude/.env":              "SECRET=1\n",
	})
	botBare := newBareRepo(t, r, "bot")
	loomBare := filepath.Join(t.TempDir(), "loom.git")
	runGit(t, r, "", "init", "--bare", "-b", "main", loomBare)
	apiURL, botURL, loomURL := fileURLOf(apiBare), fileURLOf(botBare), fileURLOf(loomBare)

	run := func(args ...string) (string, string, int) {
		t.Helper()
		var stdout, stderr bytes.Buffer
		code := runWithPolicy(args, env, &stdout, &stderr, urlnorm.Policy{AllowFile: true})
		return stdout.String(), stderr.String(), code
	}

	work := t.TempDir()
	t.Chdir(work)
	root := filepath.Join(work, "demo")
	if stdout, stderr, code := run("project", ":new", "--loom-remote", loomURL, "demo"); code != 0 || stderr != "" {
		t.Fatalf("project :new = %q/%q/%d", stdout, stderr, code)
	}
	t.Chdir(root)
	for _, url := range []string{apiURL, botURL} {
		if stdout, stderr, code := run("repo", ":add", url); code != 0 || stderr != "" {
			t.Fatalf("repo :add %s = %q/%q/%d", url, stdout, stderr, code)
		}
	}

	// A v0.0.0 knowledge folder with a command, an agent and a skill.
	v0 := filepath.Join(t.TempDir(), "knowledge-core")
	for rel, content := range map[string]string{
		"AGENTS.md":               "# v0 shared\n",
		"context/one.md":          "one\n",
		"commands/house.md":       "---\nname: house\ndescription: House rules\n---\nHouse\n",
		"agents/audit.md":         "---\nname: audit\ndescription: Audit\n---\n",
		"templates/t.md":          "template\n",
		"skills/v0/SKILL.md":      "---\nname: v0\ndescription: V0 skill\n---\n",
		"adapters/claude/role.md": "# role\n",
	} {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(v0, filepath.FromSlash(rel))), 0o755); err != nil {
			t.Fatal(err)
		}
		writeRepoFile(t, v0, rel, content)
	}

	if stdout, stderr, code := run("knowledge", ":import", "--from", "repo", "--clean", "yes", "api"); code != 0 {
		t.Fatalf("repo import = %q/%q/%d", stdout, stderr, code)
	} else if !strings.Contains(stderr, i18n.T("en", "warn.import.secret_skipped", map[string]string{"path": ".claude/.env"})) {
		t.Errorf("repo import warnings = %q, want the secret notice", stderr)
	}
	imported := filepath.Join(root, "loom", "knowledge", "main", "context", "imported", "api")
	for _, rel := range []string{"AGENTS.md", "CLAUDE.md", ".claude/commands/x.md"} {
		if _, err := os.Stat(filepath.Join(imported, filepath.FromSlash(rel))); err != nil {
			t.Errorf("missing imported %s: %v", rel, err)
		}
	}
	if _, err := os.Stat(filepath.Join(root, "loom", "skills", "s", "SKILL.md")); err != nil {
		t.Errorf("imported skill missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "repos", "api", ".claude", ".env")); err != nil {
		t.Errorf("the secret was removed from the repo: %v", err)
	}

	if stdout, stderr, code := run("knowledge", ":import", "--from", "path", v0); code != 0 || stderr != "" {
		t.Fatalf("path import = %q/%q/%d", stdout, stderr, code)
	}
	for _, rel := range []string{"knowledge/main/commands/house.md", "knowledge/main/agents/audit.md", "skills/v0/SKILL.md"} {
		if _, err := os.Stat(filepath.Join(root, "loom", filepath.FromSlash(rel))); err != nil {
			t.Errorf("missing %s: %v", rel, err)
		}
	}

	doc := filepath.Join(t.TempDir(), "DOC")
	if err := os.MkdirAll(filepath.Join(doc, "spec"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeRepoFile(t, doc, "spec/one.md", "one\n")
	if stdout, stderr, code := run("knowledge", ":import", "--from", "path", "--as", "documents", doc); code != 0 || stderr != "" {
		t.Fatalf("documents import = %q/%q/%d", stdout, stderr, code)
	}
	if _, err := os.Stat(filepath.Join(root, "loom", "documents", "DOC", "spec", "one.md")); err != nil {
		t.Errorf("document missing: %v", err)
	}

	if stdout, stderr, code := run("knowledge", ":import", "--from", "path", "--dry-run", v0); code != 0 ||
		!strings.Contains(stdout, i18n.T("en", "cli.import.dry_run", nil)) {
		t.Fatalf("dry run = %q/%q/%d", stdout, stderr, code)
	}

	for _, agent := range []string{"claude", "opencode"} {
		if stdout, stderr, code := run("agent", ":add", "--mode", "project", agent); code != 0 || stderr != "" {
			t.Fatalf("agent :add %s = %q/%q/%d", agent, stdout, stderr, code)
		}
	}
	if _, err := os.Stat(filepath.Join(root, ".claude", "commands", "house.md")); err != nil {
		t.Errorf("the imported command was not materialized: %v", err)
	}
	if stdout, stderr, code := run("loom", ":push"); code != 0 || stderr != "" {
		t.Fatalf("loom :push = %q/%q/%d", stdout, stderr, code)
	}

	joinDir := t.TempDir()
	t.Chdir(work)
	if stdout, stderr, code := run("project", ":join", "--dir", joinDir, loomURL); code != 0 || stderr != "" {
		t.Fatalf("B project :join = %q/%q/%d", stdout, stderr, code)
	}
	rootB := filepath.Join(joinDir, "demo")
	t.Chdir(rootB)
	if stdout, stderr, code := run("agent", ":add", "--mode", "project", "claude"); code != 0 || stderr != "" {
		t.Fatalf("B agent :add = %q/%q/%d", stdout, stderr, code)
	}
	if _, err := os.Stat(filepath.Join(rootB, ".claude", "commands", "house.md")); err != nil {
		t.Errorf("B did not materialize the imported command: %v", err)
	}
	if _, err := os.Stat(filepath.Join(rootB, ".claude", "skills", "v0", "SKILL.md")); err != nil {
		t.Errorf("B did not materialize the imported skill: %v", err)
	}
}

func newRepoWithFilesCLI(t *testing.T, r gitx.Runner, files map[string]string) string {
	t.Helper()
	base := t.TempDir()
	seed := filepath.Join(base, "seed")
	runGit(t, r, "", "init", "-b", "main", seed)
	writeRepoFile(t, seed, "README.md", "base\n")
	for name, content := range files {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(seed, filepath.FromSlash(name))), 0o755); err != nil {
			t.Fatal(err)
		}
		writeRepoFile(t, seed, name, content)
	}
	runGit(t, r, seed, "add", "-A")
	runGit(t, r, seed, "commit", "-m", "base")
	bare := filepath.Join(base, "api.git")
	runGit(t, r, "", "init", "--bare", "-b", "main", bare)
	runGit(t, r, seed, "remote", "add", "origin", "--", bare)
	runGit(t, r, seed, "push", "-u", "origin", "main")
	return bare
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
	if cliBareTemplate != "" {
		if err := copyDirTree(cliBareTemplate, bare); err == nil {
			return bare
		}
	}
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

// copyDirTree copies a directory tree; it is only used for bare fixtures.
func copyDirTree(src, dst string) error {
	info, err := os.Stat(src)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return copyFanoutFile(src, dst)
	}
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return err
	}
	entries, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if err := copyDirTree(filepath.Join(src, entry.Name()), filepath.Join(dst, entry.Name())); err != nil {
			return err
		}
	}
	return nil
}

func copyFanoutFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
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
		line(i18n.T("en", "cli.project.link.done", map[string]string{"agents": "2", "entries": "9"})))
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
