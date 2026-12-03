package ops_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/failure"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/format"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/gitx"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/ops"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/store"
)

// newLoomRemote creates a bare loom with a manifest and a knowledge descriptor.
func newLoomRemote(t *testing.T, r gitx.Runner, name string, repos []format.Repo, manifestFormat int) string {
	t.Helper()

	base := t.TempDir()
	seed := filepath.Join(base, "loom-seed")
	run(t, r, "", "init", "-b", "main", seed)
	for _, dir := range []string{"knowledge/main", "skills"} {
		if err := os.MkdirAll(filepath.Join(seed, filepath.FromSlash(dir)), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	manifest := format.Manifest{
		Format: manifestFormat,
		Name:   name,
		Repos:  repos,
		Skills: map[string]format.Skill{},
	}
	if err := store.WriteJSON(filepath.Join(seed, "loom.json"), manifest); err != nil {
		t.Fatal(err)
	}
	knowledge := format.Knowledge{
		Format: 1,
		Skills: []string{"*"},
		Agents: []string{"claude"},
		Expose: format.Expose{Documents: []string{}, Tools: []string{}},
	}
	if err := store.WriteJSON(filepath.Join(seed, "knowledge", "main", "knowledge.json"), knowledge); err != nil {
		t.Fatal(err)
	}
	write(t, seed, "knowledge/main/AGENTS.md", "# shared\n")

	run(t, r, seed, "add", "-A")
	run(t, r, seed, "commit", "-m", "loom")
	bare := filepath.Join(base, "loom.git")
	run(t, r, "", "init", "--bare", "-b", "main", bare)
	run(t, r, seed, "remote", "add", "origin", "--", bare)
	run(t, r, seed, "push", "-u", "origin", "main")
	return bare
}

// addPointer commits a pointer in a bare code repo, as repo :add would.
func addPointer(t *testing.T, r gitx.Runner, bare, loomRef string) {
	t.Helper()

	clone := filepath.Join(t.TempDir(), "clone")
	run(t, r, "", "clone", "--", bare, clone)
	pointer := format.Pointer{Format: 1, Loom: loomRef}
	if err := store.WriteJSON(filepath.Join(clone, ".trama-loomref.json"), pointer); err != nil {
		t.Fatal(err)
	}
	run(t, r, clone, "add", "--", ".trama-loomref.json")
	run(t, r, clone, "commit", "-m", "add pointer")
	run(t, r, clone, "push", "origin", "HEAD:main")
}

func TestJoinFromLoom(t *testing.T) {
	t.Parallel()
	r := newRunnerWithHome(t, true)
	api := newBare(t, r, "api")
	bot := newBare(t, r, "bot")
	apiURL, botURL := fileURL(api), fileURL(bot)
	loom := newLoomRemote(t, r, "demo", []format.Repo{
		{Name: "api", URL: apiURL, Branch: "main", Knowledge: "main"},
		{Name: "bot", URL: botURL, Branch: "main", Knowledge: "main"},
	}, 1)
	dir := t.TempDir()
	announced := ""
	result, err := ops.JoinProject(r, ops.JoinProjectOptions{
		URL:       fileURL(loom),
		Dir:       dir,
		Version:   "0.0.0-test",
		URLPolicy: allowFile,
		OnDestination: func(path string) {
			announced = path
		},
	})
	if err != nil {
		t.Fatalf("JoinProject: %v", err)
	}

	root := filepath.Join(dir, "demo")
	if announced != root {
		t.Errorf("announced destination = %q, want %q", announced, root)
	}
	if result.Root != root || result.Loom != filepath.Join(root, "loom") {
		t.Errorf("result = %+v", result)
	}
	for _, rel := range []string{
		".trama/state.json",
		".trama/backup",
		"loom/loom.json",
		"loom/knowledge/main/knowledge.json",
		"repos/api",
		"repos/bot",
	} {
		if _, err := os.Stat(filepath.Join(root, rel)); err != nil {
			t.Errorf("missing %s: %v", rel, err)
		}
	}

	if got := run(t, r, filepath.Join(root, "repos", "api"), "symbolic-ref", "--short", "HEAD"); got != "main" {
		t.Errorf("api branch = %q", got)
	}
	if got := run(t, r, filepath.Join(root, "repos", "bot"), "remote", "get-url", "origin"); got != botURL {
		t.Errorf("bot origin = %q, want %q", got, botURL)
	}

	var state format.State
	if err := store.ReadJSON(filepath.Join(root, ".trama", "state.json"), &state); err != nil {
		t.Fatalf("state: %v", err)
	}
	if err := state.Validate(); err != nil {
		t.Errorf("state does not validate: %v", err)
	}
	if state.CreatedWith != "0.0.0-test" {
		t.Errorf("createdWith = %q", state.CreatedWith)
	}

	if len(result.Repos) != 2 {
		t.Fatalf("repos = %d, want 2", len(result.Repos))
	}
	for _, fetched := range result.Repos {
		if fetched.Err != nil || !fetched.Cloned {
			t.Errorf("fetch result = %+v", fetched)
		}
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "demo" {
		t.Errorf("leftovers in %s: %v", dir, entries)
	}
}

func TestJoinRepoUnreachable(t *testing.T) {
	t.Parallel()
	r := newRunnerWithHome(t, true)
	api := newBare(t, r, "api")
	missing := fileURL(filepath.Join(t.TempDir(), "missing.git"))
	loom := newLoomRemote(t, r, "demo", []format.Repo{
		{Name: "api", URL: fileURL(api), Branch: "main", Knowledge: "main"},
		{Name: "gone", URL: missing, Branch: "main", Knowledge: "main"},
	}, 1)
	dir := t.TempDir()

	result, err := ops.JoinProject(r, ops.JoinProjectOptions{
		URL:       fileURL(loom),
		Dir:       dir,
		Version:   "0.0.0-test",
		URLPolicy: allowFile,
	})
	if err != nil {
		t.Fatalf("JoinProject: %v", err)
	}
	if len(result.Repos) != 2 {
		t.Fatalf("repos = %d, want 2", len(result.Repos))
	}
	if result.Repos[0].Err != nil || !result.Repos[0].Cloned {
		t.Errorf("api = %+v", result.Repos[0])
	}
	if result.Repos[1].Err == nil || result.Repos[1].Cloned {
		t.Errorf("gone = %+v", result.Repos[1])
	}
	if !failure.Is(result.Repos[1].Err, failure.CodeGitFailed) {
		t.Errorf("gone error = %v, want E_GIT_FAILED", result.Repos[1].Err)
	}

	root := filepath.Join(dir, "demo")
	if _, err := os.Stat(filepath.Join(root, "repos", "api")); err != nil {
		t.Errorf("api clone missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "repos", "gone")); !os.IsNotExist(err) {
		t.Error("a partial clone of the unreachable repo was kept")
	}
}

func TestJoinLoomNewer(t *testing.T) {
	t.Parallel()
	r := newRunnerWithHome(t, true)
	loom := newLoomRemote(t, r, "demo", nil, 2)
	dir := t.TempDir()

	_, err := ops.JoinProject(r, ops.JoinProjectOptions{
		URL:       fileURL(loom),
		Dir:       dir,
		URLPolicy: allowFile,
	})
	requireFailure(t, err, failure.CodeFormatNewer, "error.format.newer")

	entries, readErr := os.ReadDir(dir)
	if readErr != nil {
		t.Fatal(readErr)
	}
	if len(entries) != 0 {
		t.Errorf("leftovers in %s: %v", dir, entries)
	}
}

func TestJoinDestNotEmpty(t *testing.T) {
	t.Parallel()
	r := newRunnerWithHome(t, true)
	loom := newLoomRemote(t, r, "demo", nil, 1)
	dir := t.TempDir()
	dest := filepath.Join(dir, "demo")
	if err := os.MkdirAll(dest, 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, dest, "keep.txt", "keep\n")

	_, err := ops.JoinProject(r, ops.JoinProjectOptions{
		URL:       fileURL(loom),
		Dir:       dir,
		URLPolicy: allowFile,
	})
	requireFailure(t, err, failure.CodeProjectDirNotEmpty, "error.project.dir_not_empty")

	if _, err := os.Stat(filepath.Join(dest, "keep.txt")); err != nil {
		t.Errorf("user file was touched: %v", err)
	}
	entries, readErr := os.ReadDir(dir)
	if readErr != nil {
		t.Fatal(readErr)
	}
	if len(entries) != 1 || entries[0].Name() != "demo" {
		t.Errorf("leftovers in %s: %v", dir, entries)
	}
}

func TestJoinUnsafeLoomName(t *testing.T) {
	t.Parallel()
	r := newRunnerWithHome(t, true)
	loom := newLoomRemote(t, r, "..", nil, 1)
	dir := t.TempDir()

	_, err := ops.JoinProject(r, ops.JoinProjectOptions{
		URL:       fileURL(loom),
		Dir:       dir,
		URLPolicy: allowFile,
	})
	requireFailure(t, err, failure.CodeProjectInvalidName, "error.project.invalid_name")

	entries, readErr := os.ReadDir(dir)
	if readErr != nil {
		t.Fatal(readErr)
	}
	if len(entries) != 0 {
		t.Errorf("leftovers in %s: %v", dir, entries)
	}
}

func TestJoinFromRepo(t *testing.T) {
	skipShort(t)
	t.Parallel()
	r := newRunnerWithHome(t, true)
	api := newBare(t, r, "api")
	bot := newBare(t, r, "bot")
	apiURL, botURL := fileURL(api), fileURL(bot)
	loom := newLoomRemote(t, r, "demo", []format.Repo{
		{Name: "api", URL: apiURL, Branch: "main", Knowledge: "main"},
		{Name: "bot", URL: botURL, Branch: "main", Knowledge: "main"},
	}, 1)
	addPointer(t, r, api, fileURL(loom))
	dir := t.TempDir()

	result, err := ops.JoinProject(r, ops.JoinProjectOptions{
		URL:       apiURL,
		Dir:       dir,
		From:      ops.FromRepo,
		Version:   "0.0.0-test",
		URLPolicy: allowFile,
	})
	if err != nil {
		t.Fatalf("JoinProject: %v", err)
	}

	root := filepath.Join(dir, "demo")
	if result.Root != root {
		t.Errorf("Root = %q, want %q", result.Root, root)
	}
	if len(result.Repos) != 2 {
		t.Fatalf("repos = %d, want 2", len(result.Repos))
	}
	for _, fetched := range result.Repos {
		if fetched.Err != nil || !fetched.Cloned {
			t.Errorf("fetch result = %+v", fetched)
		}
	}
	var pointer format.Pointer
	if err := store.ReadJSON(filepath.Join(root, "repos", "api", ".trama-loomref.json"), &pointer); err != nil {
		t.Fatalf("api pointer: %v", err)
	}
	if pointer.Loom != fileURL(loom) {
		t.Errorf("api pointer loom = %q", pointer.Loom)
	}
}

func TestJoinFromRepoMissingPointer(t *testing.T) {
	t.Parallel()
	r := newRunnerWithHome(t, true)
	code := newBare(t, r, "api")
	dir := t.TempDir()

	_, err := ops.JoinProject(r, ops.JoinProjectOptions{
		URL:       fileURL(code),
		Dir:       dir,
		From:      ops.FromRepo,
		URLPolicy: allowFile,
	})
	requireFailure(t, err, failure.CodePointerMissing, "error.pointer.missing")

	entries, readErr := os.ReadDir(dir)
	if readErr != nil {
		t.Fatal(readErr)
	}
	if len(entries) != 0 {
		t.Errorf("leftovers in %s: %v", dir, entries)
	}
}

func TestFetchRepos(t *testing.T) {
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root := newProject(t, r, loomURL)
	api := newBare(t, r, "api")
	bot := newBare(t, r, "bot")
	apiURL, botURL := fileURL(api), fileURL(bot)
	missing := fileURL(filepath.Join(t.TempDir(), "missing.git"))

	manifest := readManifest(t, root)
	manifest.Repos = []format.Repo{
		{Name: "api", URL: apiURL, Branch: "main", Knowledge: "main"},
		{Name: "bot", URL: botURL, Branch: "main", Knowledge: "main"},
		{Name: "gone", URL: missing, Branch: "main", Knowledge: "main"},
	}
	writeManifest(t, root, manifest)

	run(t, r, root, "clone", "--", apiURL, filepath.Join(root, "repos", "api"))

	results, err := ops.FetchRepos(r, ops.RepoOptions{Root: root, URLPolicy: allowFile})
	if err != nil {
		t.Fatalf("FetchRepos: %v", err)
	}
	if len(results) != 2 {
		t.Fatalf("results = %d, want 2 (bot and gone)", len(results))
	}
	if results[0].Name != "bot" || results[0].Err != nil || !results[0].Cloned {
		t.Errorf("bot = %+v", results[0])
	}
	if results[1].Name != "gone" || results[1].Err == nil {
		t.Errorf("gone = %+v", results[1])
	}
	if got := run(t, r, filepath.Join(root, "repos", "bot"), "remote", "get-url", "origin"); got != botURL {
		t.Errorf("bot origin = %q, want %q", got, botURL)
	}

	results, err = ops.FetchRepos(r, ops.RepoOptions{Root: root, URLPolicy: allowFile})
	if err != nil {
		t.Fatalf("second FetchRepos: %v", err)
	}
	if len(results) != 1 || results[0].Name != "gone" {
		t.Errorf("second results = %+v, want only gone", results)
	}
}

func TestFetchReposAllPresent(t *testing.T) {
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root := newProject(t, r, loomURL)
	api := newBare(t, r, "api")
	apiURL := fileURL(api)

	manifest := readManifest(t, root)
	manifest.Repos = []format.Repo{{Name: "api", URL: apiURL, Branch: "main", Knowledge: "main"}}
	writeManifest(t, root, manifest)
	run(t, r, root, "clone", "--", apiURL, filepath.Join(root, "repos", "api"))

	results, err := ops.FetchRepos(r, ops.RepoOptions{Root: root, URLPolicy: allowFile})
	if err != nil {
		t.Fatalf("FetchRepos: %v", err)
	}
	if len(results) != 0 {
		t.Errorf("results = %+v, want none", results)
	}
}

func TestFetchReposBadManifestURL(t *testing.T) {
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root := newProject(t, r, loomURL)
	manifest := readManifest(t, root)
	manifest.Repos = []format.Repo{{Name: "api", URL: "file:///tmp/api", Branch: "main", Knowledge: "main"}}
	writeManifest(t, root, manifest)

	if _, err := ops.FetchRepos(r, ops.RepoOptions{Root: root}); !failure.Is(err, failure.CodeURLScheme) {
		t.Errorf("FetchRepos without policy = %v, want E_URL_SCHEME", err)
	}
}

func TestJoinFromRepoPointerNotOurs(t *testing.T) {
	t.Parallel()
	r := newRunnerWithHome(t, true)
	code := newBare(t, r, "api")
	clone := filepath.Join(t.TempDir(), "clone")
	run(t, r, "", "clone", "--", fileURL(code), clone)
	if err := os.WriteFile(filepath.Join(clone, ".trama-loomref.json"), []byte("not json\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run(t, r, clone, "add", "--", ".trama-loomref.json")
	run(t, r, clone, "commit", "-m", "bad pointer")
	run(t, r, clone, "push", "origin", "HEAD:main")

	_, err := ops.JoinProject(r, ops.JoinProjectOptions{
		URL:       fileURL(code),
		Dir:       t.TempDir(),
		From:      ops.FromRepo,
		URLPolicy: allowFile,
	})
	requireFailure(t, err, failure.CodeFormatInvalid, "error.format.invalid")
}

func TestJoinLoomMissingKnowledge(t *testing.T) {
	t.Parallel()
	r := newRunnerWithHome(t, true)
	base := t.TempDir()
	seed := filepath.Join(base, "loom-seed")
	run(t, r, "", "init", "-b", "main", seed)
	manifest := format.Manifest{Format: 1, Name: "demo", Repos: []format.Repo{}, Skills: map[string]format.Skill{}}
	if err := store.WriteJSON(filepath.Join(seed, "loom.json"), manifest); err != nil {
		t.Fatal(err)
	}
	run(t, r, seed, "add", "-A")
	run(t, r, seed, "commit", "-m", "loom")
	bare := filepath.Join(base, "loom.git")
	run(t, r, "", "init", "--bare", "-b", "main", bare)
	run(t, r, seed, "remote", "add", "origin", "--", bare)
	run(t, r, seed, "push", "-u", "origin", "main")

	dir := t.TempDir()
	_, err := ops.JoinProject(r, ops.JoinProjectOptions{
		URL:       fileURL(bare),
		Dir:       dir,
		URLPolicy: allowFile,
	})
	if !failure.Is(err, failure.CodeStoreNotFound) {
		t.Errorf("JoinProject without knowledge = %v, want E_STORE_NOT_FOUND", err)
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 0 {
		t.Errorf("leftovers in %s: %v", dir, entries)
	}
}

func TestJoinInvalidURL(t *testing.T) {
	t.Parallel()
	r := newRunnerWithHome(t, true)
	dir := t.TempDir()

	_, err := ops.JoinProject(r, ops.JoinProjectOptions{
		URL: "http://github.com/x/loom",
		Dir: dir,
	})
	requireFailure(t, err, failure.CodeURLScheme, "error.url.scheme")

	entries, _ := os.ReadDir(dir)
	if len(entries) != 0 {
		t.Errorf("leftovers in %s: %v", dir, entries)
	}
}

func TestJoinEmptyDirAccepted(t *testing.T) {
	t.Parallel()
	r := newRunnerWithHome(t, true)
	loom := newLoomRemote(t, r, "demo", nil, 1)
	dir := t.TempDir()
	dest := filepath.Join(dir, "demo")
	if err := os.MkdirAll(dest, 0o755); err != nil {
		t.Fatal(err)
	}

	result, err := ops.JoinProject(r, ops.JoinProjectOptions{
		URL:       fileURL(loom),
		Dir:       dir,
		Version:   "0.0.0-test",
		URLPolicy: allowFile,
	})
	if err != nil {
		t.Fatalf("JoinProject: %v", err)
	}
	if result.Root != dest {
		t.Errorf("Root = %q, want %q", result.Root, dest)
	}
	if _, err := os.Stat(filepath.Join(dest, "loom", "loom.json")); err != nil {
		t.Errorf("loom.json missing: %v", err)
	}
}
