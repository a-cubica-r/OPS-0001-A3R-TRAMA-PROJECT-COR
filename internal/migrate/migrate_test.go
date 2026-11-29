package migrate_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/a-cubica-r/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/failure"
	"github.com/a-cubica-r/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/migrate"
)

type testDoc struct {
	Format int      `json:"format"`
	Trace  []string `json:"trace,omitempty"`
}

func step(from int, marker string) migrate.Migration {
	return migrate.Migration{
		From: from,
		Apply: func(data []byte) ([]byte, error) {
			var doc testDoc
			if err := json.Unmarshal(data, &doc); err != nil {
				return nil, err
			}
			doc.Format = from + 1
			doc.Trace = append(doc.Trace, marker)
			return json.Marshal(doc)
		},
	}
}

func testRegistry(t *testing.T) *migrate.Registry {
	t.Helper()

	r := migrate.NewRegistry()
	r.SetSupported("test", 3)
	if err := r.Add("test", step(1, "one")); err != nil {
		t.Fatal(err)
	}
	if err := r.Add("test", step(2, "two")); err != nil {
		t.Fatal(err)
	}
	return r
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

func TestRunAppliesInOrder(t *testing.T) {
	r := testRegistry(t)

	out, changed, err := r.Run("test", []byte(`{"format":1}`))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !changed {
		t.Fatal("changed = false, want true")
	}

	var doc testDoc
	if err := json.Unmarshal(out, &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Format != 3 {
		t.Errorf("format = %d, want 3", doc.Format)
	}
	if !slices.Equal(doc.Trace, []string{"one", "two"}) {
		t.Errorf("trace = %v, want [one two]", doc.Trace)
	}

	again, changed, err := r.Run("test", out)
	if err != nil {
		t.Fatalf("Run again: %v", err)
	}
	if changed {
		t.Error("changed = true on a current document, want false")
	}
	if !bytes.Equal(again, out) {
		t.Error("a current document changed")
	}
}

func TestCheck(t *testing.T) {
	r := testRegistry(t)

	status, err := r.Check("test", 1)
	if err != nil || status != migrate.NeedsMigration {
		t.Errorf("Check(1) = %v, %v; want NeedsMigration", status, err)
	}

	status, err = r.Check("test", 3)
	if err != nil || status != migrate.UpToDate {
		t.Errorf("Check(3) = %v, %v; want UpToDate", status, err)
	}

	_, err = r.Check("test", 4)
	requireFailure(t, err, failure.CodeFormatNewer, "error.format.newer")

	_, err = r.Check("test", 0)
	requireFailure(t, err, failure.CodeFormatInvalid, "error.format.invalid")
}

func TestDefaultRegistry(t *testing.T) {
	status, err := migrate.Check(migrate.KindManifest, 1)
	if err != nil || status != migrate.UpToDate {
		t.Errorf("Check(loom, 1) = %v, %v; want UpToDate", status, err)
	}

	_, err = migrate.Check(migrate.KindManifest, 2)
	requireFailure(t, err, failure.CodeFormatNewer, "error.format.newer")

	in := []byte(`{"format":1}`)
	out, changed, err := migrate.Run(migrate.KindManifest, in)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if changed || !bytes.Equal(out, in) {
		t.Error("a current document changed with the empty registry")
	}

	_, _, err = migrate.Run(migrate.KindManifest, []byte(`{"format":2}`))
	requireFailure(t, err, failure.CodeFormatNewer, "error.format.newer")
}

func TestMissingMigration(t *testing.T) {
	r := migrate.NewRegistry()
	r.SetSupported("test", 3)
	if err := r.Add("test", step(1, "one")); err != nil {
		t.Fatal(err)
	}

	_, _, err := r.Run("test", []byte(`{"format":1}`))
	requireFailure(t, err, failure.CodeMigrateMissing, "error.migrate.missing")

	var ferr *failure.Error
	if !errors.As(err, &ferr) {
		t.Fatal("not a failure error")
	}
	if ferr.Params["kind"] != "test" || ferr.Params["from"] != "2" {
		t.Errorf("params = %v", ferr.Params)
	}
}

func TestMigrationMustAdvance(t *testing.T) {
	cases := []struct {
		name  string
		apply func([]byte) ([]byte, error)
	}{
		{
			name: "does not advance",
			apply: func(data []byte) ([]byte, error) {
				return data, nil
			},
		},
		{
			name: "skips a version",
			apply: func([]byte) ([]byte, error) {
				return []byte(`{"format":3}`), nil
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := migrate.NewRegistry()
			r.SetSupported("test", 2)
			if err := r.Add("test", migrate.Migration{From: 1, Apply: tc.apply}); err != nil {
				t.Fatal(err)
			}

			_, _, err := r.Run("test", []byte(`{"format":1}`))
			requireFailure(t, err, failure.CodeMigrateBroken, "error.migrate.broken")

			var ferr *failure.Error
			if !errors.As(err, &ferr) {
				t.Fatal("not a failure error")
			}
			if ferr.Params["kind"] != "test" || ferr.Params["from"] != "1" {
				t.Errorf("params = %v", ferr.Params)
			}
		})
	}
}

func TestRunFile(t *testing.T) {
	r := testRegistry(t)
	dir := t.TempDir()
	path := filepath.Join(dir, "doc.json")

	if err := os.WriteFile(path, []byte(`{"format":1}`), 0o644); err != nil {
		t.Fatal(err)
	}

	changed, err := r.RunFile("test", path)
	if err != nil {
		t.Fatalf("RunFile: %v", err)
	}
	if !changed {
		t.Fatal("changed = false, want true")
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var doc testDoc
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Format != 3 || !slices.Equal(doc.Trace, []string{"one", "two"}) {
		t.Errorf("document = %#v", doc)
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "doc.json" {
		t.Errorf("directory = %v, want only doc.json", entries)
	}

	changed, err = r.RunFile("test", path)
	if err != nil {
		t.Fatalf("RunFile again: %v", err)
	}
	if changed {
		t.Error("changed = true on a current file, want false")
	}

	again, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(again, raw) {
		t.Error("a current file was rewritten")
	}
}

func TestRunFileNotFound(t *testing.T) {
	r := testRegistry(t)
	path := filepath.Join(t.TempDir(), "missing.json")

	_, err := r.RunFile("test", path)
	requireFailure(t, err, failure.CodeStoreNotFound, "error.store.not_found")
}

func TestRunFileNewer(t *testing.T) {
	r := testRegistry(t)
	dir := t.TempDir()
	path := filepath.Join(dir, "doc.json")
	content := []byte(`{"format":4}`)

	if err := os.WriteFile(path, content, 0o644); err != nil {
		t.Fatal(err)
	}

	_, err := r.RunFile("test", path)
	requireFailure(t, err, failure.CodeFormatNewer, "error.format.newer")

	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(after, content) {
		t.Error("a newer file was modified")
	}
}
