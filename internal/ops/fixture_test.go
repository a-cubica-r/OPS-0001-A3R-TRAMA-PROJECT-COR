package ops_test

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/gitx"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/ops"
)

// skipShort skips the heaviest integration tests when -short is used. Windows
// CI runs -short and keeps the fast representative cases; the Linux job runs
// the full suite.
func skipShort(t *testing.T) {
	t.Helper()
	if testing.Short() {
		t.Skip("heavy integration test (run without -short)")
	}
}

// Fixtures are built once per package and copied per test; copying a folder is
// much cheaper than rebuilding the same git history on every case.
var (
	fixtureRoot       string
	templateBare      string
	templateEmptyBare string
	templateProject   string
)

func TestMain(m *testing.M) {
	if err := setupFixtures(); err != nil {
		os.Stderr.WriteString("fixtures: " + err.Error() + "\n")
		os.Exit(1)
	}
	code := m.Run()
	_ = os.RemoveAll(fixtureRoot)
	os.Exit(code)
}

func setupFixtures() error {
	root, err := os.MkdirTemp("", "trama-test-fixtures-")
	if err != nil {
		return err
	}
	fixtureRoot = root

	r, err := gitx.New(func() []string {
		return append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1")
	})
	if err != nil {
		return err
	}

	templateEmptyBare = filepath.Join(root, "empty.git")
	if err := fixtureGit(r, "", "init", "--bare", "-b", "main", templateEmptyBare); err != nil {
		return err
	}

	base := filepath.Join(root, "base")
	seed := filepath.Join(base, "seed")
	templateBare = filepath.Join(base, "base.git")
	if err := fixtureGit(r, "", "init", "--bare", "-b", "main", templateBare); err != nil {
		return err
	}
	if err := fixtureGit(r, "", "init", "-b", "main", seed); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(seed, "README.md"), []byte("base\n"), 0o644); err != nil {
		return err
	}
	if err := fixtureGit(r, seed, "add", "README.md"); err != nil {
		return err
	}
	if err := fixtureGit(r, seed,
		"-c", "user.name=Trama Fixture", "-c", "user.email=fixture@example.com",
		"commit", "-m", "base"); err != nil {
		return err
	}
	if err := fixtureGit(r, seed, "remote", "add", "origin", "--", templateBare); err != nil {
		return err
	}
	if err := fixtureGit(r, seed, "push", "-u", "origin", "main"); err != nil {
		return err
	}

	project, err := ops.NewProject(r, ops.ProjectNewOptions{
		Name: "demo", Dir: filepath.Join(root, "projects"), Version: "test",
	})
	if err != nil {
		return err
	}
	templateProject = project.Root
	return nil
}

func fixtureGit(r gitx.Runner, dir string, args ...string) error {
	_, err := r.Run(context.Background(), dir, gitx.Opts{}, args...)
	return err
}

// copyTree copies a fixture folder, creating missing parents.
func copyTree(t *testing.T, src, dst string) {
	t.Helper()
	if err := copyDir(src, dst); err != nil {
		t.Fatalf("copy %s to %s: %v", src, dst, err)
	}
}

func copyDir(src, dst string) error {
	info, err := os.Stat(src)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return copyFile(src, dst, info.Mode())
	}
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return err
	}
	entries, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if err := copyDir(filepath.Join(src, entry.Name()), filepath.Join(dst, entry.Name())); err != nil {
			return err
		}
	}
	return nil
}

func copyFile(src, dst string, mode os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}
