package store

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/failure"
)

type sample struct {
	Format int    `json:"format"`
	Name   string `json:"name"`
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

func TestReadJSON(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "ok.json")
	if err := os.WriteFile(path, []byte(`{"format":1,"name":"x"}`), 0o644); err != nil {
		t.Fatal(err)
	}

	var got sample
	if err := ReadJSON(path, &got); err != nil {
		t.Fatalf("ReadJSON: %v", err)
	}
	if got != (sample{Format: 1, Name: "x"}) {
		t.Errorf("decoded = %#v", got)
	}
}

func TestReadJSONErrors(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		name    string
		content string
		code    string
		key     string
	}{
		{
			name:    "unknown field",
			content: `{"format":1,"name":"x","extra":true}`,
			code:    failure.CodeFormatInvalid,
			key:     "error.format.invalid",
		},
		{
			name:    "truncated",
			content: `{"format":1,"name":"x"`,
			code:    failure.CodeFormatInvalid,
			key:     "error.format.invalid",
		},
		{
			name:    "empty",
			content: "",
			code:    failure.CodeFormatInvalid,
			key:     "error.format.invalid",
		},
		{
			name:    "trailing data",
			content: `{"format":1,"name":"x"}{"format":2}`,
			code:    failure.CodeFormatInvalid,
			key:     "error.format.invalid",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(dir, tc.name+".json")
			if err := os.WriteFile(path, []byte(tc.content), 0o644); err != nil {
				t.Fatal(err)
			}

			var got sample
			requireFailure(t, ReadJSON(path, &got), tc.code, tc.key)
		})
	}

	requireFailure(t, ReadJSON(filepath.Join(dir, "missing.json"), &sample{}),
		failure.CodeStoreNotFound, "error.store.not_found")
}

func TestReadFormatted(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		name    string
		content string
		code    string
		key     string
	}{
		{
			name:    "newer with unknown field",
			content: `{"format":2,"newField":true}`,
			code:    failure.CodeFormatNewer,
			key:     "error.format.newer",
		},
		{
			name:    "supported with unknown field",
			content: `{"format":1,"newField":true}`,
			code:    failure.CodeFormatInvalid,
			key:     "error.format.invalid",
		},
		{
			name:    "newer",
			content: `{"format":2}`,
			code:    failure.CodeFormatNewer,
			key:     "error.format.newer",
		},
		{
			name:    "zero",
			content: `{"format":0}`,
			code:    failure.CodeFormatInvalid,
			key:     "error.format.invalid",
		},
		{
			name:    "absent",
			content: `{}`,
			code:    failure.CodeFormatInvalid,
			key:     "error.format.invalid",
		},
		{
			name:    "truncated",
			content: `{"format":2`,
			code:    failure.CodeFormatInvalid,
			key:     "error.format.invalid",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(dir, strings.ReplaceAll(tc.name, " ", "_")+".json")
			if err := os.WriteFile(path, []byte(tc.content), 0o644); err != nil {
				t.Fatal(err)
			}

			var got sample
			requireFailure(t, ReadFormatted(path, 1, &got), tc.code, tc.key)
		})
	}

	path := filepath.Join(dir, "valid.json")
	if err := os.WriteFile(path, []byte(`{"format":1,"name":"x"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	var got sample
	if err := ReadFormatted(path, 1, &got); err != nil {
		t.Fatalf("ReadFormatted: %v", err)
	}
	if got != (sample{Format: 1, Name: "x"}) {
		t.Errorf("decoded = %#v", got)
	}

	requireFailure(t, ReadFormatted(filepath.Join(dir, "missing.json"), 1, &sample{}),
		failure.CodeStoreNotFound, "error.store.not_found")
}

func TestReadFormattedNewerParams(t *testing.T) {
	path := filepath.Join(t.TempDir(), "newer.json")
	if err := os.WriteFile(path, []byte(`{"format":3,"newField":true}`), 0o644); err != nil {
		t.Fatal(err)
	}

	err := ReadFormatted(path, 1, &sample{})
	var ferr *failure.Error
	if !errors.As(err, &ferr) {
		t.Fatalf("error = %v, want *failure.Error", err)
	}
	if ferr.Params["found"] != "3" || ferr.Params["supported"] != "1" {
		t.Errorf("params = %v", ferr.Params)
	}
}

func TestWriteJSON(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "loom.json")

	first := sample{Format: 1, Name: "first"}
	if err := WriteJSON(path, first); err != nil {
		t.Fatalf("WriteJSON: %v", err)
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	wantJSON := "{\n  \"format\": 1,\n  \"name\": \"first\"\n}\n"
	if string(raw) != wantJSON {
		t.Errorf("file = %q, want %q", raw, wantJSON)
	}

	var got sample
	if err := ReadJSON(path, &got); err != nil {
		t.Fatalf("ReadJSON: %v", err)
	}
	if got != first {
		t.Errorf("decoded = %#v, want %#v", got, first)
	}

	second := sample{Format: 1, Name: "second"}
	if err := WriteJSON(path, second); err != nil {
		t.Fatalf("WriteJSON over existing: %v", err)
	}
	if err := ReadJSON(path, &got); err != nil {
		t.Fatalf("ReadJSON: %v", err)
	}
	if got != second {
		t.Errorf("decoded = %#v, want %#v", got, second)
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "loom.json" {
		t.Errorf("directory = %v, want only loom.json", entries)
	}
}

func TestWriteJSONRenameFailure(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "loom.json")

	if err := WriteJSON(path, sample{Format: 1, Name: "original"}); err != nil {
		t.Fatalf("WriteJSON: %v", err)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	originalRename := renameFile
	renameFile = func(string, string) error { return errors.New("rename failed") }
	defer func() { renameFile = originalRename }()

	requireFailure(t, WriteJSON(path, sample{Format: 1, Name: "new"}),
		failure.CodeStoreWrite, "error.store.write")

	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != string(before) {
		t.Errorf("original changed after a failed rename: %q", after)
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "loom.json" {
		t.Errorf("directory = %v, want only loom.json", entries)
	}
}

func TestWriteJSONMissingDirectory(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing", "loom.json")
	requireFailure(t, WriteJSON(path, sample{Format: 1, Name: "x"}),
		failure.CodeStoreWrite, "error.store.write")
}
