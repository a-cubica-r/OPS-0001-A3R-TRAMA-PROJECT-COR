package ops_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/failure"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/format"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/gitx"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/ops"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/store"
)

// pushedLoom creates a project, pushes its first commit and returns a second
// clone that stands for another team member.
func pushedLoom(t *testing.T, r gitx.Runner) (root, bare, other string) {
	t.Helper()
	bare = newEmptyBare(t, r)
	root = newLoomProject(t, r, bare)
	if _, err := pushLoom(t, r, root, ops.LoomPushOptions{}); err != nil {
		t.Fatalf("first PushLoom: %v", err)
	}
	other = filepath.Join(t.TempDir(), "other")
	run(t, r, "", "clone", "--", bare, other)
	return root, bare, other
}

func commitAndPush(t *testing.T, r gitx.Runner, dir, message string) {
	t.Helper()
	run(t, r, dir, "add", "-A")
	run(t, r, dir, "commit", "-m", message, "-m", ops.LoomGeneratedTrailer)
	run(t, r, dir, "push", "origin", "main")
}

func pullLoom(t *testing.T, r gitx.Runner, root string) (ops.LoomPullResult, error) {
	t.Helper()
	return ops.PullLoom(r, ops.LoomPullOptions{Root: root, URLPolicy: allowFile})
}

func TestPullLoomFastForwardRematerializes(t *testing.T) {
	skipShort(t)
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root, _, other := pushedLoom(t, r)

	if _, err := ops.AddAgent(r, ops.AgentAddOptions{
		Root: root, Name: "claude", Mode: "project", URLPolicy: allowFile,
	}); err != nil {
		t.Fatalf("AddAgent: %v", err)
	}

	write(t, other, "knowledge/main/AGENTS.md", "shared v2\n")
	write(t, other, "skills/foo/SKILL.md", "# foo v1\n")
	commitAndPush(t, r, other, "docs: v2")

	result, err := pullLoom(t, r, root)
	if err != nil {
		t.Fatalf("PullLoom: %v", err)
	}
	if !result.Updated || result.UpToDate || result.Agents != 1 {
		t.Fatalf("result = %+v", result)
	}
	content, err := os.ReadFile(filepath.Join(root, ".claude", "skills", "foo", "SKILL.md"))
	if err != nil {
		t.Fatalf("new skill was not re-materialized: %v", err)
	}
	if !strings.Contains(string(content), "foo v1") {
		t.Errorf("SKILL.md = %q", content)
	}
}

func TestPullLoomUpToDate(t *testing.T) {
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root, _, _ := pushedLoom(t, r)

	result, err := pullLoom(t, r, root)
	if err != nil {
		t.Fatalf("PullLoom: %v", err)
	}
	if !result.UpToDate || result.Updated {
		t.Fatalf("result = %+v", result)
	}
}

func TestPullLoomDirty(t *testing.T) {
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root, _, _ := pushedLoom(t, r)
	write(t, filepath.Join(root, "loom"), "documents/dirty.md", "dirty\n")

	_, err := pullLoom(t, r, root)
	requireFailure(t, err, failure.CodeLoomDirty, "error.loom.dirty")
}

func TestPullLoomDiverged(t *testing.T) {
	skipShort(t)
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root, _, other := pushedLoom(t, r)

	loom := filepath.Join(root, "loom")
	write(t, loom, "documents/local.md", "local\n")
	run(t, r, loom, "add", "-A")
	run(t, r, loom, "commit", "-m", "docs: local", "-m", ops.LoomGeneratedTrailer)
	head := run(t, r, loom, "rev-parse", "HEAD")

	write(t, other, "documents/remote.md", "remote\n")
	commitAndPush(t, r, other, "docs: remote")

	_, err := pullLoom(t, r, root)
	requireFailure(t, err, failure.CodeLoomDiverged, "error.loom.diverged")
	if got := run(t, r, loom, "rev-parse", "HEAD"); got != head {
		t.Errorf("HEAD moved from %s to %s", head, got)
	}
}

func TestPullLoomNewerFormatLeavesTreeUntouched(t *testing.T) {
	skipShort(t)
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root, _, other := pushedLoom(t, r)

	path := filepath.Join(other, "knowledge/main/knowledge.json")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	data = []byte(strings.Replace(string(data), `"format": 1`, `"format": 2`, 1))
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	commitAndPush(t, r, other, "chore: newer format")

	loom := filepath.Join(root, "loom")
	before := run(t, r, loom, "rev-parse", "HEAD")
	beforeFile, err := os.ReadFile(filepath.Join(loom, "knowledge/main/knowledge.json"))
	if err != nil {
		t.Fatal(err)
	}

	_, err = pullLoom(t, r, root)
	requireFailure(t, err, failure.CodeFormatNewer, "error.format.newer")
	if got := run(t, r, loom, "rev-parse", "HEAD"); got != before {
		t.Errorf("HEAD moved from %s to %s", before, got)
	}
	afterFile, err := os.ReadFile(filepath.Join(loom, "knowledge/main/knowledge.json"))
	if err != nil {
		t.Fatal(err)
	}
	if string(afterFile) != string(beforeFile) {
		t.Error("the local knowledge.json changed before the format check")
	}
}

func TestPullLoomNewRepoWithoutClone(t *testing.T) {
	skipShort(t)
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root, _, other := pushedLoom(t, r)

	api := newBare(t, r, "api")
	manifestPath := filepath.Join(other, "loom.json")
	var manifest format.Manifest
	if err := store.ReadJSON(manifestPath, &manifest); err != nil {
		t.Fatal(err)
	}
	manifest.Repos = append(manifest.Repos, format.Repo{
		Name: "api", URL: fileURL(api), Branch: "main", Knowledge: "main",
	})
	if err := store.WriteJSON(manifestPath, manifest); err != nil {
		t.Fatal(err)
	}
	commitAndPush(t, r, other, "feat: add api")

	result, err := pullLoom(t, r, root)
	if err != nil {
		t.Fatalf("PullLoom: %v", err)
	}
	if len(result.NewRepos) != 1 || result.NewRepos[0] != "api" {
		t.Fatalf("NewRepos = %v", result.NewRepos)
	}
	if _, err := os.Stat(filepath.Join(root, "repos", "api")); !os.IsNotExist(err) {
		t.Error("the new repo was cloned by the pull")
	}
}

func TestPullLoomRemovedRepoUndoesMaterializations(t *testing.T) {
	skipShort(t)
	t.Parallel()
	r := newRunnerWithHome(t, true)
	bare := newEmptyBare(t, r)
	root := newLoomProject(t, r, bare)

	api := newBare(t, r, "api")
	manifestPath := filepath.Join(root, "loom", "loom.json")
	var manifest format.Manifest
	if err := store.ReadJSON(manifestPath, &manifest); err != nil {
		t.Fatal(err)
	}
	manifest.Repos = append(manifest.Repos, format.Repo{
		Name: "api", URL: fileURL(api), Branch: "main", Knowledge: "main",
	})
	if err := store.WriteJSON(manifestPath, manifest); err != nil {
		t.Fatal(err)
	}
	clone := filepath.Join(root, "repos", "api")
	run(t, r, "", "clone", "--", api, clone)
	if _, err := ops.AddAgent(r, ops.AgentAddOptions{
		Root: root, Name: "claude", Mode: "repo", Missing: ops.MissingAbort, URLPolicy: allowFile,
	}); err != nil {
		t.Fatalf("AddAgent: %v", err)
	}
	materialized := filepath.Join(clone, "CLAUDE.md")
	if _, err := os.Stat(materialized); err != nil {
		t.Fatalf("CLAUDE.md was not materialized: %v", err)
	}
	if _, err := pushLoom(t, r, root, ops.LoomPushOptions{}); err != nil {
		t.Fatalf("PushLoom: %v", err)
	}

	other := filepath.Join(t.TempDir(), "other")
	run(t, r, "", "clone", "--", bare, other)
	otherManifestPath := filepath.Join(other, "loom.json")
	var otherManifest format.Manifest
	if err := store.ReadJSON(otherManifestPath, &otherManifest); err != nil {
		t.Fatal(err)
	}
	otherManifest.Repos = nil
	if err := store.WriteJSON(otherManifestPath, otherManifest); err != nil {
		t.Fatal(err)
	}
	commitAndPush(t, r, other, "feat: remove api")

	result, err := pullLoom(t, r, root)
	if err != nil {
		t.Fatalf("PullLoom: %v", err)
	}
	if len(result.RemovedRepos) != 1 || result.RemovedRepos[0] != "api" {
		t.Fatalf("RemovedRepos = %v", result.RemovedRepos)
	}
	if _, err := os.Stat(materialized); !os.IsNotExist(err) {
		t.Error("the materialization of the removed repo was kept")
	}
	if info, err := os.Stat(clone); err != nil || !info.IsDir() {
		t.Errorf("the clone was removed: %v", err)
	}
}
