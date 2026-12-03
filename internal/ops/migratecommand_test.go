package ops_test

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/failure"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/format"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/gitx"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/guard"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/migrate"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/ops"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/store"
)

// migrationRegistry supports final for every project kind and registers each
// step from 1 up. The steps only bump "format".
func migrationRegistry(t *testing.T, final int) *migrate.Registry {
	t.Helper()
	oldManifest, oldKnowledge := format.SupportedManifestFormat, format.SupportedKnowledgeFormat
	oldPointer, oldState := format.SupportedPointerFormat, format.SupportedStateFormat
	format.SupportedManifestFormat = final
	format.SupportedKnowledgeFormat = final
	format.SupportedPointerFormat = final
	format.SupportedStateFormat = final
	t.Cleanup(func() {
		format.SupportedManifestFormat = oldManifest
		format.SupportedKnowledgeFormat = oldKnowledge
		format.SupportedPointerFormat = oldPointer
		format.SupportedStateFormat = oldState
	})

	registry := migrate.NewRegistry()
	kinds := []string{
		migrate.KindState, migrate.KindManifest, migrate.KindKnowledge, migrate.KindPointer,
	}
	for _, kind := range kinds {
		registry.SetSupported(kind, final)
		for from := 1; from < final; from++ {
			step := bumpFormat(from)
			if err := registry.Add(kind, step); err != nil {
				t.Fatal(err)
			}
		}
	}
	return registry
}

func bumpFormat(from int) migrate.Migration {
	return migrate.Migration{
		From: from,
		Apply: func(data []byte) ([]byte, error) {
			var doc map[string]any
			if err := json.Unmarshal(data, &doc); err != nil {
				return nil, err
			}
			doc["format"] = from + 1
			return json.Marshal(doc)
		},
	}
}

// cleanProject creates a project with one repo, a pushed loom and an active
// project-mode agent. It returns the root and the api clone.
func cleanProject(t *testing.T, r gitx.Runner) (root, clone string) {
	t.Helper()
	bare := newEmptyBare(t, r)
	root = newLoomProject(t, r, bare)
	api := newBare(t, r, "api")
	if _, err := ops.AddRepo(r, ops.AddRepoOptions{
		Root: root, URL: fileURL(api), URLPolicy: allowFile,
	}); err != nil {
		t.Fatalf("AddRepo: %v", err)
	}
	if _, err := ops.AddAgent(r, ops.AgentAddOptions{
		Root: root, Name: "claude", Mode: "project", URLPolicy: allowFile,
	}); err != nil {
		t.Fatalf("AddAgent: %v", err)
	}
	if _, err := pushLoom(t, r, root, ops.LoomPushOptions{}); err != nil {
		t.Fatalf("PushLoom: %v", err)
	}
	return root, filepath.Join(root, "repos", "api")
}

func migrateProject(t *testing.T, r gitx.Runner, opts ops.MigrateOptions) (ops.MigrateResult, error) {
	t.Helper()
	opts.URLPolicy = allowFile
	if opts.Now.IsZero() {
		opts.Now = time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	}
	return ops.MigrateProject(r, opts)
}

func fileFormat(t *testing.T, path string) int {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var header struct {
		Format int `json:"format"`
	}
	if err := json.Unmarshal(data, &header); err != nil {
		t.Fatal(err)
	}
	return header.Format
}

func projectFiles(root string) []string {
	return []string{
		filepath.Join(root, ".trama", "state.json"),
		filepath.Join(root, "loom", "loom.json"),
		filepath.Join(root, "loom", "knowledge", "main", "knowledge.json"),
		filepath.Join(root, "repos", "api", ".trama-loomref.json"),
	}
}

func treeHashOf(t *testing.T, dir string) string {
	t.Helper()
	hash, err := guard.TreeHash(dir)
	if err != nil {
		t.Fatal(err)
	}
	return hash
}

func TestMigrateProjectFull(t *testing.T) {
	skipShort(t)
	r := newRunnerWithHome(t, true)
	root, clone := cleanProject(t, r)
	write(t, clone, "user.txt", "keep\n")
	before := treeHashOf(t, clone)

	restore := migrate.SetDefault(migrationRegistry(t, 2))
	defer restore()

	result, err := migrateProject(t, r, ops.MigrateOptions{Root: root})
	if err != nil {
		t.Fatalf("MigrateProject: %v", err)
	}
	if result.UpToDate || result.Migrated != 4 || len(result.Files) != 4 {
		t.Fatalf("result = %+v", result)
	}
	if result.Backup == "" {
		t.Error("no backup was created")
	}
	if result.Agents != 1 {
		t.Errorf("agents = %d, want 1", result.Agents)
	}
	for _, path := range projectFiles(root) {
		if got := fileFormat(t, path); got != 2 {
			t.Errorf("%s format = %d, want 2", path, got)
		}
	}
	for _, original := range []string{"state.json", "loom.json", "knowledge.json", "pointers/api.json"} {
		if got := fileFormat(t, filepath.Join(result.Backup, filepath.FromSlash(original))); got != 1 {
			t.Errorf("backup %s format = %d, want 1", original, got)
		}
	}
	if got := treeHashOf(t, clone); got != before {
		t.Error("the migration changed the user tree of the repo")
	}
	if got := run(t, r, clone, "log", "-1", "--format=%s"); got != guard.SubjectMigrate {
		t.Errorf("pointer commit subject = %q, want %q", got, guard.SubjectMigrate)
	}
	if got := run(t, r, clone, "status", "--porcelain", "--", ".trama-loomref.json"); got != "" {
		t.Errorf("the pointer is dirty after the migration: %q", got)
	}
}

func TestMigrateProjectChain(t *testing.T) {
	r := newRunnerWithHome(t, true)
	root, _ := cleanProject(t, r)

	restore := migrate.SetDefault(migrationRegistry(t, 3))
	defer restore()

	result, err := migrateProject(t, r, ops.MigrateOptions{Root: root})
	if err != nil {
		t.Fatalf("MigrateProject: %v", err)
	}
	if result.Migrated != 4 {
		t.Fatalf("migrated = %d, want 4", result.Migrated)
	}
	for _, path := range projectFiles(root) {
		if got := fileFormat(t, path); got != 3 {
			t.Errorf("%s format = %d, want 3", path, got)
		}
	}
}

func TestMigrateProjectMissingMigration(t *testing.T) {
	r := newRunnerWithHome(t, true)
	root, _ := cleanProject(t, r)
	before := map[string][]byte{}
	for _, path := range projectFiles(root) {
		before[path] = readFile(t, path)
	}

	registry := migrate.NewRegistry()
	for _, kind := range []string{migrate.KindState, migrate.KindManifest, migrate.KindKnowledge, migrate.KindPointer} {
		registry.SetSupported(kind, 3)
		if err := registry.Add(kind, bumpFormat(1)); err != nil {
			t.Fatal(err)
		}
	}
	restore := migrate.SetDefault(registry)
	defer restore()

	_, err := migrateProject(t, r, ops.MigrateOptions{Root: root})
	requireFailure(t, err, failure.CodeMigrateMissing, "error.migrate.missing")
	for _, path := range projectFiles(root) {
		if string(readFile(t, path)) != string(before[path]) {
			t.Errorf("%s changed after a missing migration", path)
		}
	}
}

func TestMigrateProjectBrokenMigration(t *testing.T) {
	r := newRunnerWithHome(t, true)
	root, _ := cleanProject(t, r)

	registry := migrate.NewRegistry()
	for _, kind := range []string{migrate.KindState, migrate.KindManifest, migrate.KindKnowledge, migrate.KindPointer} {
		registry.SetSupported(kind, 2)
		if err := registry.Add(kind, migrate.Migration{
			From: 1,
			Apply: func(data []byte) ([]byte, error) {
				return []byte(`{"format":3}`), nil
			},
		}); err != nil {
			t.Fatal(err)
		}
	}
	restore := migrate.SetDefault(registry)
	defer restore()

	_, err := migrateProject(t, r, ops.MigrateOptions{Root: root})
	requireFailure(t, err, failure.CodeMigrateBroken, "error.migrate.broken")
}

func TestMigrateProjectDirtyLoom(t *testing.T) {
	r := newRunnerWithHome(t, true)
	root, _ := cleanProject(t, r)
	write(t, filepath.Join(root, "loom"), "documents/dirty.md", "dirty\n")

	restore := migrate.SetDefault(migrationRegistry(t, 2))
	defer restore()

	_, err := migrateProject(t, r, ops.MigrateOptions{Root: root})
	requireFailure(t, err, failure.CodeLoomDirty, "error.loom.dirty")
}

func TestMigrateProjectBehind(t *testing.T) {
	r := newRunnerWithHome(t, true)
	root, _ := cleanProject(t, r)

	other := filepath.Join(t.TempDir(), "other")
	loomURL := run(t, r, filepath.Join(root, "loom"), "remote", "get-url", "origin")
	run(t, r, "", "clone", "--", loomURL, other)
	write(t, other, "documents/remote.md", "remote\n")
	run(t, r, other, "add", "-A")
	run(t, r, other, "commit", "-m", "docs: remote", "-m", ops.LoomGeneratedTrailer)
	run(t, r, other, "push", "origin", "main")

	restore := migrate.SetDefault(migrationRegistry(t, 2))
	defer restore()

	_, err := migrateProject(t, r, ops.MigrateOptions{Root: root})
	requireFailure(t, err, failure.CodeLoomBehind, "error.loom.behind")
}

// fileURLFromRoot returns the file URL of the project's loom origin.
func fileURLFromRoot(t *testing.T, root string) string {
	t.Helper()
	out := run(t, gitxRunner(t), filepath.Join(root, "loom"), "remote", "get-url", "origin")
	return out
}

func gitxRunner(t *testing.T) gitx.Runner {
	t.Helper()
	r, err := gitx.New(os.Environ)
	if err != nil {
		t.Skip("git is not available")
	}
	return r
}

func TestMigrateProjectDryRun(t *testing.T) {
	r := newRunnerWithHome(t, true)
	root, _ := cleanProject(t, r)
	before := map[string][]byte{}
	for _, path := range projectFiles(root) {
		before[path] = readFile(t, path)
	}

	restore := migrate.SetDefault(migrationRegistry(t, 2))
	defer restore()

	result, err := migrateProject(t, r, ops.MigrateOptions{Root: root, DryRun: true})
	if err != nil {
		t.Fatalf("MigrateProject: %v", err)
	}
	if result.Backup != "" || result.Migrated != 4 || len(result.Files) != 4 {
		t.Fatalf("result = %+v", result)
	}
	for _, path := range projectFiles(root) {
		if string(readFile(t, path)) != string(before[path]) {
			t.Errorf("%s changed during a dry run", path)
		}
	}
	if entries, err := os.ReadDir(filepath.Join(root, ".trama", "backup")); err != nil || len(entries) != 0 {
		t.Errorf("dry run created a backup: %v, %d entries", err, len(entries))
	}
}

func TestMigrateProjectPointerFailureRestores(t *testing.T) {
	r := newRunnerWithHome(t, true)
	root, clone := cleanProject(t, r)

	// A foreign pointer makes the guarded pointer write fail before any commit.
	pointerPath := filepath.Join(clone, ".trama-loomref.json")
	if err := store.WriteJSON(pointerPath, format.Pointer{Format: 1, Loom: "https://github.com/other/loom"}); err != nil {
		t.Fatal(err)
	}
	before := map[string][]byte{}
	for _, path := range projectFiles(root) {
		before[path] = readFile(t, path)
	}

	restore := migrate.SetDefault(migrationRegistry(t, 2))
	defer restore()

	result, err := migrateProject(t, r, ops.MigrateOptions{Root: root})
	var ferr *failure.Error
	if !errors.As(err, &ferr) || ferr.Code != failure.CodeMigrateFailed {
		t.Fatalf("error = %v, want E_MIGRATE_FAILED", err)
	}
	if ferr.Params["backup"] != result.Backup {
		t.Errorf("backup param = %q, result %q", ferr.Params["backup"], result.Backup)
	}
	for _, path := range projectFiles(root) {
		if string(readFile(t, path)) != string(before[path]) {
			t.Errorf("%s was not restored", path)
		}
	}
}
func TestMigrateProjectUpToDate(t *testing.T) {
	r := newRunnerWithHome(t, true)
	root, _ := cleanProject(t, r)

	result, err := migrateProject(t, r, ops.MigrateOptions{Root: root})
	if err != nil {
		t.Fatalf("MigrateProject: %v", err)
	}
	if !result.UpToDate || result.Migrated != 0 || result.Backup != "" {
		t.Fatalf("result = %+v", result)
	}
}

func TestMigrateProjectPreservesPointerOwnershipFields(t *testing.T) {
	r := newRunnerWithHome(t, true)
	root, _ := cleanProject(t, r)

	restore := migrate.SetDefault(migrationRegistry(t, 2))
	defer restore()

	if _, err := migrateProject(t, r, ops.MigrateOptions{Root: root}); err != nil {
		t.Fatalf("MigrateProject: %v", err)
	}
	var pointer format.Pointer
	path := filepath.Join(root, "repos", "api", ".trama-loomref.json")
	if err := store.ReadJSON(path, &pointer); err != nil {
		t.Fatal(err)
	}
	if pointer.Format != 2 || pointer.Loom == "" {
		t.Errorf("pointer = %+v", pointer)
	}
}

func TestMigrateProjectDryRunSkipsNetwork(t *testing.T) {
	r := newRunnerWithHome(t, true)
	root, _ := cleanProject(t, r)
	loom := filepath.Join(root, "loom")
	run(t, r, loom, "remote", "set-url", "origin", fileURL(filepath.Join(t.TempDir(), "missing.git")))

	restore := migrate.SetDefault(migrationRegistry(t, 2))
	defer restore()

	result, err := ops.MigrateProject(r, ops.MigrateOptions{Root: root, DryRun: true, URLPolicy: allowFile})
	if err != nil {
		t.Fatalf("MigrateProject dry-run: %v", err)
	}
	if !result.NetworkPending {
		t.Error("NetworkPending = false")
	}
	if len(result.Files) == 0 {
		t.Error("the plan is empty")
	}
	if result.Backup != "" {
		t.Errorf("dry-run made a backup: %s", result.Backup)
	}
}
