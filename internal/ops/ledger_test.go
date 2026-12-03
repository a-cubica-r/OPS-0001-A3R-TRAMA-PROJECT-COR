package ops_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/ledger"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/ops"
)

func TestImportLedgerRecordsEveryKind(t *testing.T) {
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root, _ := newAgentProject(t, r)
	repo := filepath.Join(root, "repos", "api")
	write(t, repo, "AGENTS.md", "# imported\n")
	write(t, repo, ".claude/skills/ghost/SKILL.md", "---\nname: ghost\ndescription: Ghost\n---\n")
	write(t, repo, ".mcp.json", `{"mcpServers":{"remote":{"type":"http","url":"https://example.com/mcp"}}}`)

	if _, err := ops.ApplyImport(r, ops.ImportOptions{
		Root: root, Source: "api", From: "repo", Clean: "no", URLPolicy: allowFile, Now: 1765000000,
	}); err != nil {
		t.Fatalf("ApplyImport: %v", err)
	}
	loom := filepath.Join(root, "loom")
	value, err := ledger.Load(loom)
	if err != nil {
		t.Fatalf("ledger: %v", err)
	}
	if len(value.Entries) == 0 {
		t.Fatal("the ledger is empty")
	}
	kinds := map[string]bool{}
	paths := map[string]bool{}
	for _, entry := range value.Entries {
		kinds[entry.Kind] = true
		paths[entry.Path] = true
		if entry.Status != ledger.Pending || entry.SHA256 == "" || entry.ImportedAt == "" || entry.Trama == "" {
			t.Errorf("entry = %+v", entry)
		}
	}
	for _, kind := range []string{ledger.KindImported, ledger.KindSkill, ledger.KindMCP} {
		if !kinds[kind] {
			t.Errorf("missing kind %s in %+v", kind, value.Entries)
		}
	}
	if !paths["knowledge/main/context/imported/api/AGENTS.md"] {
		t.Errorf("missing structural import path: %+v", paths)
	}

	entries, err := ops.ListImports(root, false)
	if err != nil {
		t.Fatalf("ListImports: %v", err)
	}
	if len(entries) != len(value.Entries) {
		t.Errorf("pending = %d, want %d", len(entries), len(value.Entries))
	}
	for _, entry := range entries {
		if entry.File != ops.ImportFileOK {
			t.Errorf("%s file = %s", entry.Path, entry.File)
		}
	}

	if err := os.WriteFile(filepath.Join(loom, "knowledge", "main", "context", "imported", "api", "AGENTS.md"), []byte("changed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	entries, err = ops.ListImports(root, false)
	if err != nil {
		t.Fatal(err)
	}
	changed := false
	for _, entry := range entries {
		if entry.Path == "knowledge/main/context/imported/api/AGENTS.md" && entry.File == ops.ImportFileChanged {
			changed = true
		}
	}
	if !changed {
		t.Errorf("entries = %+v, want a changed file", entries)
	}

	settledPath, count, err := ops.SettleImport(root, "knowledge/main/context/imported/api/AGENTS.md", false)
	if err != nil || count != 1 || settledPath == "" {
		t.Fatalf("settle one = %q/%d/%v", settledPath, count, err)
	}
	entries, err = ops.ListImports(root, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if entry.Path == settledPath {
			t.Error("a settled entry is still pending")
		}
	}
	all, err := ops.ListImports(root, true)
	if err != nil {
		t.Fatal(err)
	}
	foundSettled := false
	for _, entry := range all {
		if entry.Path == settledPath && entry.Status == ledger.Settled {
			foundSettled = true
		}
	}
	if !foundSettled {
		t.Error("--all does not include the settled entry")
	}

	_, count, err = ops.SettleImport(root, "", true)
	if err != nil || count == 0 {
		t.Errorf("settle all = %d/%v", count, err)
	}
	if _, _, err := ops.SettleImport(root, "knowledge/main/nope.md", false); err == nil {
		t.Error("settling an unknown path did not fail")
	}
}

func TestImportDryRunDoesNotWriteLedger(t *testing.T) {
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root, _ := newAgentProject(t, r)
	repo := filepath.Join(root, "repos", "api")
	write(t, repo, "AGENTS.md", "# imported\n")

	if _, err := ops.ApplyImport(r, ops.ImportOptions{
		Root: root, Source: "api", From: "repo", Clean: "no", DryRun: true, URLPolicy: allowFile,
	}); err != nil {
		t.Fatalf("ApplyImport: %v", err)
	}
	if ledger.Exists(filepath.Join(root, "loom")) {
		t.Error("--dry-run wrote the ledger")
	}
}

func TestLedgerUpsertReplacesPath(t *testing.T) {
	t.Parallel()
	var value ledger.Ledger
	value.Format = ledger.SupportedFormat
	first := ledger.Entry{Path: "context/one.md", Source: "a", From: "repo", Kind: ledger.KindImported,
		SHA256: "sha256:1", ImportedAt: "2026-12-02T00:00:00Z", Trama: "dev", Status: ledger.Pending}
	second := first
	second.Source = "b"
	second.SHA256 = "sha256:2"
	value.Upsert(first)
	value.Upsert(second)
	if len(value.Entries) != 1 || value.Entries[0].Source != "b" {
		t.Fatalf("entries = %+v", value.Entries)
	}
}
