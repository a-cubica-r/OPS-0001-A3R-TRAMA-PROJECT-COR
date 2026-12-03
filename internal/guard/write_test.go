package guard

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/failure"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/linkfs"
)

func TestGuardWriteAllowList(t *testing.T) {
	r := newRunner(t)
	dir := newRepo(t, r)
	g := New(r, dir)

	if err := g.WriteFile("notes.txt", []byte("x\n")); !failure.Is(err, failure.CodeGuardPath) {
		t.Fatalf("WriteFile without permission = %v, want E_GUARD_PATH", err)
	}
	if err := g.AllowPaths("notes.txt"); err != nil {
		t.Fatalf("AllowPaths: %v", err)
	}
	if err := g.WriteFile("notes.txt", []byte("x\n")); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "notes.txt"))
	if err != nil || string(data) != "x\n" {
		t.Errorf("notes.txt = %q, %v", data, err)
	}

	for _, rel := range []string{"../escape", "/abs", `a\b`, "", "."} {
		if err := g.AllowPaths(rel); err == nil {
			t.Errorf("AllowPaths(%q) accepted an unsafe path", rel)
		}
	}
}

func TestGuardWriteRefusesLinkParent(t *testing.T) {
	r := newRunner(t)
	dir := newRepo(t, r)
	g := New(r, dir)

	outside := t.TempDir()
	link := filepath.Join(dir, "linked")
	if err := linkfs.LinkDir(outside, link); err != nil {
		t.Fatalf("LinkDir: %v", err)
	}
	defer linkfs.RemoveLink(link)

	if err := g.AllowPaths("linked/evil.txt"); err != nil {
		t.Fatalf("AllowPaths: %v", err)
	}
	if err := g.WriteFile("linked/evil.txt", []byte("x\n")); !failure.Is(err, failure.CodeGuardPath) {
		t.Fatalf("WriteFile through a junction = %v, want E_GUARD_PATH", err)
	}
	if _, err := os.Stat(filepath.Join(outside, "evil.txt")); !os.IsNotExist(err) {
		t.Error("a file was written outside the repository")
	}
}

func TestGuardExclude(t *testing.T) {
	r := newRunner(t)
	dir := newRepo(t, r)
	g := New(r, dir)

	path, err := g.ExcludePath()
	if err != nil {
		t.Fatalf("ExcludePath: %v", err)
	}
	want := filepath.Join(dir, ".git", "info", "exclude")
	if filepath.Clean(path) != filepath.Clean(want) {
		t.Errorf("ExcludePath = %q, want %q", path, want)
	}

	block := []byte("# >>> trama (managed, do not edit)\n/CLAUDE.md\n# <<< trama\n")
	if err := g.WriteExclude(block); err != nil {
		t.Fatalf("WriteExclude: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != string(block) {
		t.Errorf("exclude = %q, %v", data, err)
	}
}

func TestGuardCopyRemoveAndDirs(t *testing.T) {
	r := newRunner(t)
	dir := newRepo(t, r)
	g := New(r, dir)

	if err := g.AllowPaths("nested", "nested/dir", "nested/dir/file.txt", "copied", "real"); err != nil {
		t.Fatalf("AllowPaths: %v", err)
	}
	if err := g.WriteFile("nested/dir/file.txt", []byte("x\n")); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	if err := g.RemovePath("nested/dir/file.txt"); err != nil {
		t.Fatalf("RemovePath: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "nested", "dir")); err != nil {
		t.Fatalf("the parent folder was removed without being asked: %v", err)
	}
	for _, rel := range []string{"nested/dir", "nested"} {
		gone, err := g.RemoveEmptyDir(rel)
		if err != nil || !gone {
			t.Errorf("RemoveEmptyDir(%q) = %t, %v", rel, gone, err)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "nested")); !os.IsNotExist(err) {
		t.Error("RemoveEmptyDir left the folder")
	}

	if err := os.MkdirAll(filepath.Join(dir, "real", "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := g.RemovePath("real"); err != ErrDirectory {
		t.Errorf("RemovePath(directory) = %v, want ErrDirectory", err)
	}
	if gone, err := g.RemoveEmptyDir("real"); err != nil || gone {
		t.Errorf("RemoveEmptyDir(non-empty) = %t, %v; want false", gone, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "real", "sub")); err != nil {
		t.Errorf("RemoveEmptyDir removed a non-empty folder: %v", err)
	}

	src := filepath.Join(t.TempDir(), "src")
	if err := os.MkdirAll(src, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "SKILL.md"), []byte("# skill\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := g.CopyTree("copied", src); err != nil {
		t.Fatalf("CopyTree: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "copied", "SKILL.md")); err != nil {
		t.Errorf("copy missing: %v", err)
	}
	if err := g.RemoveTree("copied"); err != nil {
		t.Fatalf("RemoveTree: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "copied")); !os.IsNotExist(err) {
		t.Error("RemoveTree left the copy")
	}
	if _, err := os.Stat(filepath.Join(src, "SKILL.md")); err != nil {
		t.Errorf("RemoveTree touched the source: %v", err)
	}

	if err := g.LinkDir("not-allowed", src); !failure.Is(err, failure.CodeGuardPath) {
		t.Errorf("LinkDir without permission = %v, want E_GUARD_PATH", err)
	}
	if _, err := g.CopyTree("not-allowed", src); !failure.Is(err, failure.CodeGuardPath) {
		t.Errorf("CopyTree without permission = %v, want E_GUARD_PATH", err)
	}
	if err := g.RemovePath("missing.txt"); !failure.Is(err, failure.CodeGuardPath) {
		t.Errorf("RemovePath without permission = %v, want E_GUARD_PATH", err)
	}
}
