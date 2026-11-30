package linkfs

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func writeFile(t *testing.T, dir, name, content string) {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestCapabilities(t *testing.T) {
	dirLink, _ := Capabilities(t.TempDir())
	if !dirLink {
		t.Error("directory links are not available")
	}
}

func TestLinkDirAndRemove(t *testing.T) {
	base := t.TempDir()
	target := filepath.Join(base, "target")
	if err := os.MkdirAll(filepath.Join(target, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, target, "sub/file.txt", "keep\n")

	link := filepath.Join(base, "link")
	if err := LinkDir(target, link); err != nil {
		t.Fatalf("LinkDir: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(link, "sub", "file.txt"))
	if err != nil {
		t.Fatalf("read through the link: %v", err)
	}
	if string(data) != "keep\n" {
		t.Errorf("content through the link = %q", data)
	}

	if err := RemoveLink(link); err != nil {
		t.Fatalf("RemoveLink: %v", err)
	}
	if _, err := os.Lstat(link); !os.IsNotExist(err) {
		t.Error("the link still exists")
	}
	if _, err := os.Stat(filepath.Join(target, "sub", "file.txt")); err != nil {
		t.Fatalf("the target was touched: %v", err)
	}
}

func TestRemoveLinkRefusesRealPaths(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "file.txt")
	writeFile(t, dir, "file.txt", "real\n")

	if err := RemoveLink(file); !errors.Is(err, ErrNotLink) {
		t.Errorf("RemoveLink(file) = %v, want ErrNotLink", err)
	}
	if _, err := os.Stat(file); err != nil {
		t.Errorf("the file was removed: %v", err)
	}
	if err := RemoveLink(dir); !errors.Is(err, ErrNotLink) {
		t.Errorf("RemoveLink(dir) = %v, want ErrNotLink", err)
	}
	if _, err := os.Stat(dir); err != nil {
		t.Errorf("the directory was removed: %v", err)
	}
	if err := RemoveLink(filepath.Join(dir, "missing")); err != nil {
		t.Errorf("RemoveLink(missing) = %v", err)
	}
}

func TestCopyTreeAndHash(t *testing.T) {
	base := t.TempDir()
	src := filepath.Join(base, "src")
	writeFile(t, src, "a.txt", "line one\nline two\n")
	writeFile(t, src, "sub/b.txt", "b\n")
	if err := os.MkdirAll(filepath.Join(src, "empty"), 0o755); err != nil {
		t.Fatal(err)
	}

	before, err := HashTree(src)
	if err != nil {
		t.Fatalf("HashTree: %v", err)
	}
	dst := filepath.Join(base, "dst")
	after, err := CopyTree(src, dst)
	if err != nil {
		t.Fatalf("CopyTree: %v", err)
	}
	if before != after {
		t.Errorf("hash of the copy = %q, want %q", after, before)
	}
	if again, err := HashTree(dst); err != nil || again != before {
		t.Errorf("HashTree(copy) = %q, %v", again, err)
	}
	data, err := os.ReadFile(filepath.Join(dst, "a.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "line one\nline two\n" {
		t.Errorf("LF content changed: %q", data)
	}

	if _, err := CopyTree(src, dst); err == nil {
		t.Error("CopyTree over an existing destination did not fail")
	}

	writeFile(t, dst, "a.txt", "edited\n")
	edited, err := HashTree(dst)
	if err != nil {
		t.Fatal(err)
	}
	if edited == before {
		t.Error("editing the copy did not change the hash")
	}
	if current, err := HashTree(src); err != nil || current != before {
		t.Errorf("the source changed: %q, %v", current, err)
	}
}

func TestHashTreeFileAndEmpty(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "file.txt")
	writeFile(t, dir, "file.txt", "content\n")
	hash, err := HashTree(file)
	if err != nil {
		t.Fatalf("HashTree(file): %v", err)
	}
	if len(hash) < len("sha256:") || hash[:len("sha256:")] != "sha256:" {
		t.Errorf("hash = %q, want the sha256: prefix", hash)
	}

	empty := filepath.Join(dir, "empty")
	if err := os.Mkdir(empty, 0o755); err != nil {
		t.Fatal(err)
	}
	first, err := HashTree(empty)
	if err != nil {
		t.Fatal(err)
	}
	second, err := HashTree(empty)
	if err != nil || first != second {
		t.Errorf("empty tree hashes differ: %q, %q", first, second)
	}
	if first == hash {
		t.Error("a file and an empty directory share a hash")
	}
}

func TestRemoveTreeDoesNotFollowLinks(t *testing.T) {
	base := t.TempDir()
	target := filepath.Join(base, "target")
	writeFile(t, target, "keep.txt", "keep\n")

	container := filepath.Join(base, "container")
	if err := os.MkdirAll(container, 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, container, "plain.txt", "plain\n")
	link := filepath.Join(container, "link")
	if err := LinkDir(target, link); err != nil {
		t.Fatalf("LinkDir: %v", err)
	}

	if err := RemoveTree(container); err != nil {
		t.Fatalf("RemoveTree: %v", err)
	}
	if _, err := os.Stat(container); !os.IsNotExist(err) {
		t.Error("the container still exists")
	}
	if _, err := os.Stat(filepath.Join(target, "keep.txt")); err != nil {
		t.Errorf("RemoveTree followed the link and touched the target: %v", err)
	}

	link2 := filepath.Join(base, "link2")
	if err := LinkDir(target, link2); err != nil {
		t.Fatal(err)
	}
	if err := RemoveTree(link2); err != nil {
		t.Fatalf("RemoveTree(link): %v", err)
	}
	if _, err := os.Stat(filepath.Join(target, "keep.txt")); err != nil {
		t.Errorf("RemoveTree(link) touched the target: %v", err)
	}

	file := filepath.Join(base, "file.txt")
	writeFile(t, base, "file.txt", "x\n")
	if err := RemoveTree(file); err != nil {
		t.Fatalf("RemoveTree(file): %v", err)
	}
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Error("RemoveTree(file) left the file")
	}
	if err := RemoveTree(filepath.Join(base, "missing")); err != nil {
		t.Errorf("RemoveTree(missing) = %v", err)
	}
}

func TestLinkTarget(t *testing.T) {
	base := t.TempDir()
	target := filepath.Join(base, "target")
	if err := os.Mkdir(target, 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(base, "link")
	if err := LinkDir(target, link); err != nil {
		t.Fatalf("LinkDir: %v", err)
	}
	defer RemoveLink(link)

	got, err := LinkTarget(link)
	if err != nil {
		t.Fatalf("LinkTarget: %v", err)
	}
	want, err := filepath.EvalSymlinks(target)
	if err != nil {
		t.Fatal(err)
	}
	gotResolved, err := filepath.EvalSymlinks(got)
	if err != nil {
		t.Fatalf("EvalSymlinks(%q): %v", got, err)
	}
	if gotResolved != want {
		t.Errorf("LinkTarget = %q, want %q", gotResolved, want)
	}
}
