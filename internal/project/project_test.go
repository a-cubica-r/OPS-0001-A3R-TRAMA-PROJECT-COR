package project_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/failure"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/project"
)

func writeState(t *testing.T, root string) {
	t.Helper()

	dir := filepath.Join(root, ".trama")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "state.json"), []byte("{}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func requireFailure(t *testing.T, err error, code, key string) {
	t.Helper()

	if err == nil {
		t.Fatalf("expected %s, got no error", code)
	}
	var ferr *failure.Error
	if !errors.As(err, &ferr) {
		t.Fatalf("error type = %T, want *failure.Error", err)
	}
	if ferr.Code != code {
		t.Errorf("code = %q, want %q", ferr.Code, code)
	}
	if ferr.Key != key {
		t.Errorf("key = %q, want %q", ferr.Key, key)
	}
}

func TestLocateRoot(t *testing.T) {
	root := t.TempDir()
	writeState(t, root)

	got, err := project.Locate(root)
	if err != nil {
		t.Fatalf("Locate: %v", err)
	}
	if got != root {
		t.Errorf("root = %q, want %q", got, root)
	}
}

func TestLocateNested(t *testing.T) {
	root := t.TempDir()
	writeState(t, root)

	nested := filepath.Join(root, "a", "b", "c")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatal(err)
	}

	got, err := project.Locate(nested)
	if err != nil {
		t.Fatalf("Locate: %v", err)
	}
	if got != root {
		t.Errorf("root = %q, want %q", got, root)
	}
}

func TestLocateNearest(t *testing.T) {
	root := t.TempDir()
	writeState(t, root)

	inner := filepath.Join(root, "inner")
	writeState(t, inner)

	deep := filepath.Join(inner, "a", "b")
	if err := os.MkdirAll(deep, 0o755); err != nil {
		t.Fatal(err)
	}

	got, err := project.Locate(deep)
	if err != nil {
		t.Fatalf("Locate(deep): %v", err)
	}
	if got != inner {
		t.Errorf("root = %q, want nearest %q", got, inner)
	}

	got, err = project.Locate(root)
	if err != nil {
		t.Fatalf("Locate(root): %v", err)
	}
	if got != root {
		t.Errorf("root = %q, want %q", got, root)
	}
}

func TestLocateNotFound(t *testing.T) {
	dir := t.TempDir()

	_, err := project.Locate(dir)
	requireFailure(t, err, failure.CodeProjectNotFound, "error.project.not_found")
}
