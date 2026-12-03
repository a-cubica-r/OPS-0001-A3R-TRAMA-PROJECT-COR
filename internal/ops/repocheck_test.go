package ops_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/format"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/gitx"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/guard"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/ops"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/store"
)

// joinWithRepo builds a project from a loom whose only repo is api.
func joinWithRepo(t *testing.T, r gitx.Runner) (root, api, loom string) {
	t.Helper()
	api = newBare(t, r, "api")
	loom = newLoomRemote(t, r, "demo", []format.Repo{
		{Name: "api", URL: fileURL(api), Branch: "main", Knowledge: "main"},
	}, 1)
	result, err := ops.JoinProject(r, ops.JoinProjectOptions{
		URL:       fileURL(loom),
		Dir:       t.TempDir(),
		Version:   "0.0.0-test",
		URLPolicy: allowFile,
	})
	if err != nil {
		t.Fatalf("JoinProject: %v", err)
	}
	return result.Root, api, loom
}

func checkRepos(t *testing.T, r gitx.Runner, root string) (ops.RepoCheckResult, error) {
	t.Helper()
	return ops.CheckRepos(r, ops.RepoCheckOptions{Root: root, URLPolicy: allowFile})
}

// pushPointerRaw commits raw pointer content to a bare repo.
func pushPointerRaw(t *testing.T, r gitx.Runner, bare, content string) {
	t.Helper()
	clone := filepath.Join(t.TempDir(), "clone")
	run(t, r, "", "clone", "--", bare, clone)
	if err := os.WriteFile(filepath.Join(clone, ".trama-loomref.json"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	run(t, r, clone, "add", "-A")
	run(t, r, clone, "commit", "-m", "pointer")
	run(t, r, clone, "push", "origin", "HEAD:main")
}

func TestCheckReposOKReadsRemoteAndKeepsTree(t *testing.T) {
	skipShort(t)
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root, api, loom := joinWithRepo(t, r)
	addPointer(t, r, api, fileURL(loom))

	clone := filepath.Join(root, "repos", "api")
	write(t, clone, "local.txt", "user work\n")
	before, err := guard.TreeHash(clone)
	if err != nil {
		t.Fatal(err)
	}
	// A dirty local pointer must not matter: the check reads the remote one.
	write(t, clone, ".trama-loomref.json", `{"format":1,"loom":"https://github.com/other/x"}`)

	result, err := checkRepos(t, r, root)
	if err != nil {
		t.Fatalf("CheckRepos: %v", err)
	}
	if !result.OK || len(result.Repos) != 1 || result.Repos[0].State != ops.CheckOK {
		t.Fatalf("result = %+v", result)
	}
	after, err := guard.TreeHash(clone)
	if err != nil {
		t.Fatal(err)
	}
	if after != before {
		t.Error("repo :check modified the working tree")
	}
}

func TestCheckReposMissing(t *testing.T) {
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root, _, _ := joinWithRepo(t, r)

	result, err := checkRepos(t, r, root)
	if err != nil {
		t.Fatalf("CheckRepos: %v", err)
	}
	if result.OK || result.Repos[0].State != ops.CheckMissing {
		t.Fatalf("result = %+v", result)
	}
}

func TestCheckReposForeign(t *testing.T) {
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root, api, _ := joinWithRepo(t, r)
	addPointer(t, r, api, "https://github.com/other/loom")

	result, err := checkRepos(t, r, root)
	if err != nil {
		t.Fatalf("CheckRepos: %v", err)
	}
	if result.OK || result.Repos[0].State != ops.CheckForeign {
		t.Fatalf("result = %+v", result)
	}
	if result.Repos[0].Loom != "https://github.com/other/loom" {
		t.Errorf("foreign loom = %q", result.Repos[0].Loom)
	}
}

func TestCheckReposInvalid(t *testing.T) {
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root, api, _ := joinWithRepo(t, r)
	pushPointerRaw(t, r, api, `{"format":`)

	result, err := checkRepos(t, r, root)
	if err != nil {
		t.Fatalf("CheckRepos: %v", err)
	}
	if result.OK || result.Repos[0].State != ops.CheckInvalid {
		t.Fatalf("result = %+v", result)
	}
}

func TestCheckReposNewerFormatIsInvalid(t *testing.T) {
	skipShort(t)
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root, api, _ := joinWithRepo(t, r)
	pushPointerRaw(t, r, api, `{"format":2,"loom":"https://github.com/x/loom"}`)

	result, err := checkRepos(t, r, root)
	if err != nil {
		t.Fatalf("CheckRepos: %v", err)
	}
	if result.OK || result.Repos[0].State != ops.CheckInvalid {
		t.Fatalf("result = %+v", result)
	}
}

func TestCheckReposUnreachable(t *testing.T) {
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root, _, _ := joinWithRepo(t, r)

	manifestPath := filepath.Join(root, "loom", "loom.json")
	var manifest format.Manifest
	if err := store.ReadJSON(manifestPath, &manifest); err != nil {
		t.Fatal(err)
	}
	manifest.Repos[0].URL = fileURL(filepath.Join(t.TempDir(), "gone.git"))
	if err := store.WriteJSON(manifestPath, manifest); err != nil {
		t.Fatal(err)
	}

	result, err := checkRepos(t, r, root)
	if err != nil {
		t.Fatalf("CheckRepos: %v", err)
	}
	if result.OK || result.Repos[0].State != ops.CheckUnreachable {
		t.Fatalf("result = %+v", result)
	}
}

func TestCheckReposNoClone(t *testing.T) {
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root, _, _ := joinWithRepo(t, r)
	if err := os.RemoveAll(filepath.Join(root, "repos", "api")); err != nil {
		t.Fatal(err)
	}

	result, err := checkRepos(t, r, root)
	if err != nil {
		t.Fatalf("CheckRepos: %v", err)
	}
	if !result.OK || result.Repos[0].State != ops.CheckNoClone {
		t.Fatalf("result = %+v", result)
	}
}
