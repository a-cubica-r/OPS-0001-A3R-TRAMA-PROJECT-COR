package ops_test

import (
	"context"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/a-cubica-r/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/failure"
	"github.com/a-cubica-r/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/format"
	"github.com/a-cubica-r/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/gitx"
	"github.com/a-cubica-r/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/guard"
	"github.com/a-cubica-r/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/ops"
	"github.com/a-cubica-r/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/store"
	"github.com/a-cubica-r/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/urlnorm"
)

const loomURL = "https://github.com/x/loom"

var allowFile = urlnorm.Policy{AllowFile: true}

// newRunnerWithHome returns a runner whose global git config lives in a fresh
// temporary home. withIdentity=false leaves the user identity missing.
func newRunnerWithHome(t *testing.T, withIdentity bool) gitx.Runner {
	t.Helper()

	home := t.TempDir()
	if withIdentity {
		config := "[user]\n\tname = Trama Test\n\temail = trama@example.com\n"
		if err := os.WriteFile(filepath.Join(home, ".gitconfig"), []byte(config), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	base := os.Environ()
	env := make([]string, 0, len(base)+4)
	for _, kv := range base {
		key, _, _ := strings.Cut(kv, "=")
		if key == "HOME" || key == "USERPROFILE" || key == "XDG_CONFIG_HOME" {
			continue
		}
		env = append(env, kv)
	}
	env = append(env,
		"HOME="+home,
		"USERPROFILE="+home,
		"XDG_CONFIG_HOME="+filepath.Join(home, ".config"),
		"GIT_CONFIG_NOSYSTEM=1",
	)

	r, err := gitx.New(func() []string { return env })
	if err != nil {
		if failure.Is(err, failure.CodeGitMissing) {
			t.Skip("git is not available")
		}
		t.Fatalf("gitx.New: %v", err)
	}
	return r
}

func run(t *testing.T, r gitx.Runner, dir string, args ...string) string {
	t.Helper()

	res, err := r.Run(context.Background(), dir, gitx.Opts{}, args...)
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, res.Stderr)
	}
	return strings.TrimSpace(res.Stdout)
}

func write(t *testing.T, dir, name, content string) {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// fileURL builds a file:// URL from an absolute local path.
func fileURL(path string) string {
	path = filepath.ToSlash(path)
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	return (&url.URL{Scheme: "file", Path: path}).String()
}

// newBare creates a bare repository on main with one base commit.
func newBare(t *testing.T, r gitx.Runner, name string) string {
	t.Helper()

	base := t.TempDir()
	bare := filepath.Join(base, name+".git")
	run(t, r, "", "init", "--bare", "-b", "main", bare)

	seed := filepath.Join(base, "seed")
	run(t, r, "", "init", "-b", "main", seed)
	write(t, seed, "README.md", "base\n")
	run(t, r, seed, "add", "README.md")
	run(t, r, seed, "commit", "-m", "base")
	run(t, r, seed, "remote", "add", "origin", "--", bare)
	run(t, r, seed, "push", "-u", "origin", "main")
	return bare
}

func newProject(t *testing.T, r gitx.Runner, remote string) string {
	t.Helper()

	result, err := ops.NewProject(r, ops.ProjectNewOptions{
		Name:       "demo",
		Dir:        t.TempDir(),
		LoomRemote: remote,
	})
	if err != nil {
		t.Fatalf("NewProject: %v", err)
	}
	return result.Root
}

func readManifest(t *testing.T, root string) format.Manifest {
	t.Helper()

	var manifest format.Manifest
	if err := store.ReadJSON(filepath.Join(root, "loom", "loom.json"), &manifest); err != nil {
		t.Fatalf("loom.json: %v", err)
	}
	if err := manifest.ValidateWith(allowFile); err != nil {
		t.Fatalf("loom.json does not validate: %v", err)
	}
	return manifest
}

func writeManifest(t *testing.T, root string, manifest format.Manifest) {
	t.Helper()

	if err := manifest.ValidateWith(allowFile); err != nil {
		t.Fatalf("manifest to write does not validate: %v", err)
	}
	if err := store.WriteJSON(filepath.Join(root, "loom", "loom.json"), manifest); err != nil {
		t.Fatal(err)
	}
}

func TestAddRepoComplete(t *testing.T) {
	r := newRunnerWithHome(t, true)
	root := newProject(t, r, loomURL)
	bare := newBare(t, r, "api")
	url := fileURL(bare)

	result, err := ops.AddRepo(r, ops.AddRepoOptions{Root: root, URL: url, URLPolicy: allowFile})
	if err != nil {
		t.Fatalf("AddRepo: %v", err)
	}

	clone := filepath.Join(root, "repos", "api")
	if result.Name != "api" || result.Path != clone || result.Branch != "main" {
		t.Errorf("result = %+v", result)
	}
	if result.Adopted {
		t.Error("Adopted = true for a fresh clone")
	}
	if len(result.Warnings) != 0 {
		t.Errorf("warnings = %v, want none", result.Warnings)
	}
	if info, err := os.Stat(clone); err != nil || !info.IsDir() {
		t.Fatalf("clone missing: %v", err)
	}

	manifest := readManifest(t, root)
	if len(manifest.Repos) != 1 {
		t.Fatalf("repos = %d, want 1", len(manifest.Repos))
	}
	repo := manifest.Repos[0]
	if repo.Name != "api" || repo.URL != url || repo.Branch != "main" || repo.Knowledge != "main" {
		t.Errorf("manifest entry = %+v", repo)
	}

	if _, err := r.Run(context.Background(), clone, gitx.Opts{}, "cat-file", "-e", "HEAD:.trama-loomref.json"); err != nil {
		t.Errorf("pointer is not committed: %v", err)
	}
	var pointer format.Pointer
	if err := store.ReadJSON(filepath.Join(clone, ".trama-loomref.json"), &pointer); err != nil {
		t.Fatalf("pointer: %v", err)
	}
	if pointer.Loom != loomURL {
		t.Errorf("pointer loom = %q", pointer.Loom)
	}
	body := run(t, r, clone, "log", "-1", "--format=%B")
	if !strings.Contains(body, guard.SubjectAdd) || !strings.Contains(body, "Trama-Generated: true") {
		t.Errorf("pointer commit body = %q", body)
	}

	if got := run(t, r, bare, "log", "-1", "--format=%s", "main"); got != guard.SubjectAdd {
		t.Errorf("remote main = %q, want %q", got, guard.SubjectAdd)
	}
}

func TestAddRepoAdoptsCloneAndSkipsForeignPush(t *testing.T) {
	r := newRunnerWithHome(t, true)
	root := newProject(t, r, loomURL)
	bare := newBare(t, r, "api")
	url := fileURL(bare)

	clone := filepath.Join(root, "repos", "api")
	run(t, r, root, "clone", "--", url, clone)
	write(t, clone, "work.txt", "user work\n")
	run(t, r, clone, "add", "work.txt")
	run(t, r, clone, "commit", "-m", "user work")

	write(t, clone, "a.txt", "unstaged\n")
	write(t, clone, "b.txt", "staged\n")
	run(t, r, clone, "add", "b.txt")

	before, err := guard.TreeHash(clone)
	if err != nil {
		t.Fatalf("TreeHash: %v", err)
	}

	result, err := ops.AddRepo(r, ops.AddRepoOptions{Root: root, URL: url, URLPolicy: allowFile})
	if err != nil {
		t.Fatalf("AddRepo: %v", err)
	}
	if !result.Adopted {
		t.Error("Adopted = false for an existing clone")
	}
	if len(result.Warnings) != 1 || result.Warnings[0].Code != guard.WarningPushSkipped ||
		result.Warnings[0].Reason != guard.ReasonForeignCommits {
		t.Errorf("warnings = %v, want a foreign-commits push skip", result.Warnings)
	}

	after, err := guard.TreeHash(clone)
	if err != nil {
		t.Fatalf("TreeHash after: %v", err)
	}
	if after != before {
		t.Error("AddRepo changed the working tree")
	}
	status := run(t, r, clone, "status", "--porcelain")
	if !strings.Contains(status, "?? a.txt") || !strings.Contains(status, "A  b.txt") {
		t.Errorf("user changes were touched: %q", status)
	}

	subjects := run(t, r, clone, "log", "-2", "--format=%s")
	if !strings.Contains(subjects, guard.SubjectAdd) || !strings.Contains(subjects, "user work") {
		t.Errorf("local log = %q", subjects)
	}
	if got := run(t, r, bare, "log", "-1", "--format=%s", "main"); got != "base" {
		t.Errorf("remote main = %q, want base (no push)", got)
	}

	manifest := readManifest(t, root)
	if len(manifest.Repos) != 1 || manifest.Repos[0].Name != "api" {
		t.Errorf("manifest = %+v", manifest.Repos)
	}
}

func TestAddRepoPointerForeign(t *testing.T) {
	r := newRunnerWithHome(t, true)
	root := newProject(t, r, loomURL)
	bare := newBare(t, r, "api")
	url := fileURL(bare)

	clone := filepath.Join(root, "repos", "api")
	run(t, r, root, "clone", "--", url, clone)
	other := guard.New(r, clone)
	if _, _, err := other.WritePointer(format.Pointer{Format: 1, Loom: "https://github.com/x/other"}); err != nil {
		t.Fatal(err)
	}
	if err := other.CommitPointer(guard.SubjectAdd); err != nil {
		t.Fatal(err)
	}

	_, err := ops.AddRepo(r, ops.AddRepoOptions{Root: root, URL: url, URLPolicy: allowFile})
	requireFailure(t, err, failure.CodePointerForeign, "error.pointer.foreign")

	if repos := readManifest(t, root).Repos; len(repos) != 0 {
		t.Errorf("manifest was changed: %+v", repos)
	}
	var pointer format.Pointer
	if err := store.ReadJSON(filepath.Join(clone, ".trama-loomref.json"), &pointer); err != nil {
		t.Fatal(err)
	}
	if pointer.Loom != "https://github.com/x/other" {
		t.Errorf("foreign pointer was modified: %q", pointer.Loom)
	}
}

func TestAddRepoDuplicate(t *testing.T) {
	r := newRunnerWithHome(t, true)
	root := newProject(t, r, loomURL)
	api := newBare(t, r, "api")
	apiURL := fileURL(api)

	if _, err := ops.AddRepo(r, ops.AddRepoOptions{Root: root, URL: apiURL, URLPolicy: allowFile}); err != nil {
		t.Fatalf("first AddRepo: %v", err)
	}

	_, err := ops.AddRepo(r, ops.AddRepoOptions{Root: root, URL: apiURL, URLPolicy: allowFile})
	requireFailure(t, err, failure.CodeRepoExists, "error.repo.exists")

	other := newBare(t, r, "other")
	_, err = ops.AddRepo(r, ops.AddRepoOptions{Root: root, Name: "api", URL: fileURL(other), URLPolicy: allowFile})
	requireFailure(t, err, failure.CodeRepoExists, "error.repo.exists")

	if repos := readManifest(t, root).Repos; len(repos) != 1 {
		t.Errorf("manifest has %d repos, want 1", len(repos))
	}
}

func TestAddRepoIdentityMissing(t *testing.T) {
	identity := newRunnerWithHome(t, true)
	root := newProject(t, identity, loomURL)
	bare := newBare(t, identity, "api")

	r := newRunnerWithHome(t, false)
	_, err := ops.AddRepo(r, ops.AddRepoOptions{Root: root, URL: fileURL(bare), URLPolicy: allowFile})
	requireFailure(t, err, failure.CodeGitIdentity, "error.git.identity")

	if _, err := os.Stat(filepath.Join(root, "repos", "api")); !os.IsNotExist(err) {
		t.Error("a clone was created without identity")
	}
}

func TestAddRepoUnsafeName(t *testing.T) {
	r := newRunnerWithHome(t, true)
	root := newProject(t, r, loomURL)
	bare := newBare(t, r, "api")

	for _, name := range []string{"..", "a/b", "CON", "api "} {
		t.Run(name, func(t *testing.T) {
			_, err := ops.AddRepo(r, ops.AddRepoOptions{
				Root:      root,
				Name:      name,
				URL:       fileURL(bare),
				URLPolicy: allowFile,
			})
			requireFailure(t, err, failure.CodeRepoInvalidName, "error.repo.invalid_name")
		})
	}
}

func TestAddRepoInvalidURL(t *testing.T) {
	r := newRunnerWithHome(t, true)
	root := newProject(t, r, loomURL)

	_, err := ops.AddRepo(r, ops.AddRepoOptions{Root: root, URL: "http://github.com/x/api"})
	requireFailure(t, err, failure.CodeURLScheme, "error.url.scheme")

	if _, err := os.Stat(filepath.Join(root, "repos", "api")); !os.IsNotExist(err) {
		t.Error("a clone was created for an invalid URL")
	}
}

func TestAddRepoWithoutLoomRemote(t *testing.T) {
	r := newRunnerWithHome(t, true)
	root := newProject(t, r, "")
	bare := newBare(t, r, "api")

	_, err := ops.AddRepo(r, ops.AddRepoOptions{Root: root, URL: fileURL(bare), URLPolicy: allowFile})
	requireFailure(t, err, failure.CodeLoomNoRemote, "error.loom.no_remote")

	if _, err := os.Stat(filepath.Join(root, "repos", "api")); !os.IsNotExist(err) {
		t.Error("a clone was created without a loom remote")
	}
}

func TestListRepos(t *testing.T) {
	r := newRunnerWithHome(t, true)
	root := newProject(t, r, loomURL)
	api := newBare(t, r, "api")
	bot := newBare(t, r, "bot")
	apiURL := fileURL(api)
	botURL := fileURL(bot)

	for _, url := range []string{apiURL, botURL} {
		if _, err := ops.AddRepo(r, ops.AddRepoOptions{Root: root, URL: url, URLPolicy: allowFile}); err != nil {
			t.Fatalf("AddRepo %s: %v", url, err)
		}
	}

	repos, err := ops.ListRepos(ops.RepoOptions{Root: root, URLPolicy: allowFile})
	if err != nil {
		t.Fatalf("ListRepos: %v", err)
	}
	if len(repos) != 2 {
		t.Fatalf("repos = %d, want 2", len(repos))
	}
	if repos[0].Name != "api" || repos[0].URL != apiURL || repos[0].Branch != "main" || !repos[0].Clone {
		t.Errorf("first = %+v", repos[0])
	}
	if repos[1].Name != "bot" || repos[1].URL != botURL || !repos[1].Clone {
		t.Errorf("second = %+v", repos[1])
	}

	if err := os.RemoveAll(filepath.Join(root, "repos", "bot")); err != nil {
		t.Fatal(err)
	}
	repos, err = ops.ListRepos(ops.RepoOptions{Root: root, URLPolicy: allowFile})
	if err != nil {
		t.Fatalf("ListRepos: %v", err)
	}
	if repos[1].Clone {
		t.Error("missing clone reported as present")
	}
}

func TestRemoveRepo(t *testing.T) {
	r := newRunnerWithHome(t, true)
	root := newProject(t, r, loomURL)
	bare := newBare(t, r, "api")
	url := fileURL(bare)

	if _, err := ops.AddRepo(r, ops.AddRepoOptions{Root: root, URL: url, URLPolicy: allowFile}); err != nil {
		t.Fatalf("AddRepo: %v", err)
	}
	clone := filepath.Join(root, "repos", "api")
	write(t, clone, "user.txt", "keep me\n")

	before, err := guard.TreeHash(clone)
	if err != nil {
		t.Fatalf("TreeHash: %v", err)
	}

	result, err := ops.RemoveRepo(r, ops.RepoOptions{Root: root, Name: "api", URLPolicy: allowFile})
	if err != nil {
		t.Fatalf("RemoveRepo: %v", err)
	}
	if !result.CloneKept || !result.PointerRemoved || result.Path != clone {
		t.Errorf("result = %+v", result)
	}
	if len(result.Warnings) != 0 {
		t.Errorf("warnings = %v, want none", result.Warnings)
	}

	if _, err := os.Stat(filepath.Join(clone, ".trama-loomref.json")); !os.IsNotExist(err) {
		t.Error("pointer still exists")
	}
	if _, err := r.Run(context.Background(), clone, gitx.Opts{}, "cat-file", "-e", "HEAD:.trama-loomref.json"); err == nil {
		t.Error("pointer is still in HEAD")
	}
	if got := run(t, r, bare, "log", "-1", "--format=%s", "main"); got != guard.SubjectRemove {
		t.Errorf("remote main = %q, want %q", got, guard.SubjectRemove)
	}
	if repos := readManifest(t, root).Repos; len(repos) != 0 {
		t.Errorf("manifest still has %+v", repos)
	}

	after, err := guard.TreeHash(clone)
	if err != nil {
		t.Fatalf("TreeHash after: %v", err)
	}
	if after != before {
		t.Error("RemoveRepo changed the working tree")
	}
	if _, err := os.Stat(filepath.Join(clone, "user.txt")); err != nil {
		t.Errorf("user file was touched: %v", err)
	}
}

func TestRemoveRepoNoClone(t *testing.T) {
	r := newRunnerWithHome(t, true)
	root := newProject(t, r, loomURL)
	bare := newBare(t, r, "api")

	if _, err := ops.AddRepo(r, ops.AddRepoOptions{Root: root, URL: fileURL(bare), URLPolicy: allowFile}); err != nil {
		t.Fatalf("AddRepo: %v", err)
	}
	if err := os.RemoveAll(filepath.Join(root, "repos", "api")); err != nil {
		t.Fatal(err)
	}

	result, err := ops.RemoveRepo(r, ops.RepoOptions{Root: root, Name: "api", URLPolicy: allowFile})
	if err != nil {
		t.Fatalf("RemoveRepo: %v", err)
	}
	if result.CloneKept || result.PointerRemoved {
		t.Errorf("result = %+v, want no clone and no pointer", result)
	}
	if repos := readManifest(t, root).Repos; len(repos) != 0 {
		t.Errorf("manifest still has %+v", repos)
	}
}

func TestRemoveRepoNotFound(t *testing.T) {
	r := newRunnerWithHome(t, true)
	root := newProject(t, r, loomURL)

	_, err := ops.RemoveRepo(r, ops.RepoOptions{Root: root, Name: "api", URLPolicy: allowFile})
	requireFailure(t, err, failure.CodeRepoNotFound, "error.repo.not_found")
}

func TestRemoveRepoPointerForeign(t *testing.T) {
	r := newRunnerWithHome(t, true)
	root := newProject(t, r, loomURL)
	bare := newBare(t, r, "api")
	url := fileURL(bare)
	clone := filepath.Join(root, "repos", "api")
	run(t, r, root, "clone", "--", url, clone)

	other := guard.New(r, clone)
	if _, _, err := other.WritePointer(format.Pointer{Format: 1, Loom: "https://github.com/x/other"}); err != nil {
		t.Fatal(err)
	}
	if err := other.CommitPointer(guard.SubjectAdd); err != nil {
		t.Fatal(err)
	}

	manifest := readManifest(t, root)
	manifest.Repos = append(manifest.Repos, format.Repo{Name: "api", URL: url, Branch: "main", Knowledge: "main"})
	writeManifest(t, root, manifest)

	_, err := ops.RemoveRepo(r, ops.RepoOptions{Root: root, Name: "api", URLPolicy: allowFile})
	requireFailure(t, err, failure.CodePointerForeign, "error.pointer.foreign")

	if repos := readManifest(t, root).Repos; len(repos) != 1 {
		t.Errorf("manifest entry was removed: %+v", repos)
	}
	if _, err := os.Stat(filepath.Join(clone, ".trama-loomref.json")); err != nil {
		t.Errorf("foreign pointer was touched: %v", err)
	}
}
