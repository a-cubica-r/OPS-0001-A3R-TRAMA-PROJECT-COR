package ops_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/failure"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/gitx"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/ops"
)

func sameDirectory(t *testing.T, a, b string) bool {
	t.Helper()
	infoA, err := os.Stat(a)
	if err != nil {
		t.Fatalf("os.Stat(%q): %v", a, err)
	}
	infoB, err := os.Stat(b)
	if err != nil {
		t.Fatalf("os.Stat(%q): %v", b, err)
	}
	return os.SameFile(infoA, infoB)
}

func newGitRepo(t *testing.T, r gitx.Runner) string {
	t.Helper()
	dir := t.TempDir()
	run(t, r, dir, "init", "-b", "main")
	return dir
}

func TestNewProjectInsideRepo(t *testing.T) {
	t.Parallel()
	r := newRunner(t)
	base := newGitRepo(t, r)

	_, err := ops.NewProject(r, ops.ProjectNewOptions{Name: "demo", Dir: base})
	requireFailure(t, err, failure.CodeProjectInsideRepo, "error.project.inside_repo")

	if _, err := os.Stat(filepath.Join(base, "demo")); !os.IsNotExist(err) {
		t.Error("the project was created inside a repository")
	}
}

func TestNewProjectInsideRepoSubdir(t *testing.T) {
	t.Parallel()
	r := newRunner(t)
	base := newGitRepo(t, r)
	sub := filepath.Join(base, "sub")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}

	_, err := ops.NewProject(r, ops.ProjectNewOptions{Name: "demo", Dir: sub})
	requireFailure(t, err, failure.CodeProjectInsideRepo, "error.project.inside_repo")

	if _, err := os.Stat(filepath.Join(sub, "demo")); !os.IsNotExist(err) {
		t.Error("the project was created inside a repository subdirectory")
	}
}

func TestNewProjectNested(t *testing.T) {
	t.Parallel()
	r := newRunner(t)
	base := t.TempDir()
	first, err := ops.NewProject(r, ops.ProjectNewOptions{Name: "demo", Dir: base})
	if err != nil {
		t.Fatalf("first NewProject: %v", err)
	}

	_, err = ops.NewProject(r, ops.ProjectNewOptions{Name: "other", Dir: first.Root})
	requireFailure(t, err, failure.CodeProjectNested, "error.project.nested")
	var ferr *failure.Error
	if !errors.As(err, &ferr) {
		t.Fatal("not a failure error")
	}
	if !sameDirectory(t, ferr.Params["project"], first.Root) {
		t.Errorf("project param = %q, want %q", ferr.Params["project"], first.Root)
	}
	if _, err := os.Stat(filepath.Join(first.Root, "other")); !os.IsNotExist(err) {
		t.Error("a nested project was created")
	}
}

func TestNewProjectOutsideRepoAndProject(t *testing.T) {
	t.Parallel()
	r := newRunner(t)
	base := t.TempDir()

	result, err := ops.NewProject(r, ops.ProjectNewOptions{Name: "demo", Dir: base})
	if err != nil {
		t.Fatalf("NewProject: %v", err)
	}
	if _, err := os.Stat(filepath.Join(result.Root, ".trama", "state.json")); err != nil {
		t.Errorf("state.json missing: %v", err)
	}
}

func TestJoinInsideRepo(t *testing.T) {
	t.Parallel()
	r := newRunner(t)
	base := newGitRepo(t, r)
	missing := fileURL(filepath.Join(t.TempDir(), "missing.git"))

	_, err := ops.JoinProject(r, ops.JoinProjectOptions{URL: missing, Dir: base, URLPolicy: allowFile})
	requireFailure(t, err, failure.CodeProjectInsideRepo, "error.project.inside_repo")

	entries, err := os.ReadDir(base)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != ".git" {
		t.Errorf("join created files inside the repository: %v", entries)
	}
}

func TestJoinInsideRepoSubdir(t *testing.T) {
	t.Parallel()
	r := newRunner(t)
	base := newGitRepo(t, r)
	sub := filepath.Join(base, "sub")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	missing := fileURL(filepath.Join(t.TempDir(), "missing.git"))

	_, err := ops.JoinProject(r, ops.JoinProjectOptions{URL: missing, Dir: sub, URLPolicy: allowFile})
	requireFailure(t, err, failure.CodeProjectInsideRepo, "error.project.inside_repo")

	entries, err := os.ReadDir(sub)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Errorf("join created files in the subdirectory: %v", entries)
	}
}

func TestJoinNested(t *testing.T) {
	t.Parallel()
	r := newRunner(t)
	base := t.TempDir()
	first, err := ops.NewProject(r, ops.ProjectNewOptions{Name: "demo", Dir: base})
	if err != nil {
		t.Fatalf("first NewProject: %v", err)
	}
	missing := fileURL(filepath.Join(t.TempDir(), "missing.git"))

	_, err = ops.JoinProject(r, ops.JoinProjectOptions{URL: missing, Dir: first.Root, URLPolicy: allowFile})
	requireFailure(t, err, failure.CodeProjectNested, "error.project.nested")

	entries, err := os.ReadDir(first.Root)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if entry.Name() != ".trama" && entry.Name() != "loom" && entry.Name() != "repos" {
			t.Errorf("join created %q inside the project", entry.Name())
		}
	}
}
