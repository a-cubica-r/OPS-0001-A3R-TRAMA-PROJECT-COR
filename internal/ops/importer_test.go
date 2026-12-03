package ops_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/format"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/gitx"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/ops"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/store"
)

// v0Source creates a knowledge v0.0.0-like folder.
func v0Source(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "knowledge-core")
	write(t, dir, "AGENTS.md", "# old shared\n")
	write(t, dir, "context/one.md", "one\n")
	write(t, dir, "commands/review.md", "---\nname: review\ndescription: Review\n---\nBody\n")
	write(t, dir, "commands/plain.md", "no frontmatter\n")
	write(t, dir, "agents/audit.md", "---\nname: audit\ndescription: Audit\n---\n")
	write(t, dir, "templates/t.md", "template\n")
	write(t, dir, "adapters/claude/role.md", "# claude role\n")
	write(t, dir, "adapters/claude/CLAUDE.md", "# legacy claude\n")
	write(t, dir, "adapters/opencode/opencode.json", "{}\n")
	write(t, dir, "skills/alpha/SKILL.md", skillDoc)
	write(t, dir, "skills/bad/SKILL.md", "not frontmatter\n")
	write(t, dir, "README.md", "readme\n")
	return dir
}

func planImport(t *testing.T, r gitx.Runner, root string, opts ops.ImportOptions) ops.ImportPlan {
	t.Helper()
	opts.Root, opts.URLPolicy = root, allowFile
	plan, err := ops.PlanImport(r, opts)
	if err != nil {
		t.Fatalf("PlanImport: %v", err)
	}
	return plan
}

func applyImport(t *testing.T, r gitx.Runner, root string, opts ops.ImportOptions) ops.ImportResult {
	t.Helper()
	opts.Root, opts.URLPolicy = root, allowFile
	result, err := ops.ApplyImport(r, opts)
	if err != nil {
		t.Fatalf("ApplyImport: %v", err)
	}
	return result
}

func entryAction(plan ops.ImportPlan, source string) string {
	for _, entry := range plan.Entries {
		if entry.Source == source {
			return entry.Action
		}
	}
	return ""
}

func TestImportPathV0Mapping(t *testing.T) {
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root := newProject(t, r, "")
	source := v0Source(t)

	plan := planImport(t, r, root, ops.ImportOptions{Source: source, From: "path"})
	for sourcePath, want := range map[string]string{
		"AGENTS.md":                       ops.ImportCopy,
		"context/one.md":                  ops.ImportCopy,
		"commands/review.md":              ops.ImportCopy,
		"commands/plain.md":               ops.ImportCopy,
		"agents/audit.md":                 ops.ImportCopy,
		"templates/t.md":                  ops.ImportCopy,
		"adapters/claude/role.md":         ops.ImportCopy,
		"adapters/claude/CLAUDE.md":       ops.ImportConflict,
		"adapters/opencode/opencode.json": ops.ImportConflict,
		"README.md":                       ops.ImportCopy,
	} {
		if got := entryAction(plan, sourcePath); got != want {
			t.Errorf("%s action = %q, want %q", sourcePath, got, want)
		}
	}
	var invalid, legacy bool
	for _, warning := range plan.Warnings {
		switch warning.Code {
		case ops.WImportSkillInvalid:
			invalid = true
		case ops.WImportLegacyAdapter:
			legacy = true
		}
	}
	if !invalid || !legacy {
		t.Errorf("warnings = %+v, want skill-invalid and legacy-adapter", plan.Warnings)
	}

	result := applyImport(t, r, root, ops.ImportOptions{Source: source, From: "path"})
	if result.SkillsAdded != 1 {
		t.Errorf("skills = %d, want 1", result.SkillsAdded)
	}
	loom := filepath.Join(root, "loom")
	for _, rel := range []string{
		"knowledge/main/AGENTS.md",
		"knowledge/main/context/one.md",
		"knowledge/main/commands/review.md",
		"knowledge/main/agents/audit.md",
		"knowledge/main/templates/t.md",
		"knowledge/main/adapters/claude/role.md",
		"skills/alpha/SKILL.md",
	} {
		if _, err := os.Stat(filepath.Join(loom, filepath.FromSlash(rel))); err != nil {
			t.Errorf("missing %s: %v", rel, err)
		}
	}
	if _, err := os.Stat(filepath.Join(loom, "knowledge", "main", "adapters", "claude", "CLAUDE.md")); !os.IsNotExist(err) {
		t.Error("the legacy adapter was mapped into adapters")
	}
	if _, err := os.Stat(filepath.Join(loom, "knowledge", "main", "context", "imported", "knowledge-core", "adapters", "claude", "CLAUDE.md")); err != nil {
		t.Errorf("the legacy adapter was not imported as context: %v", err)
	}
	if _, err := os.Stat(filepath.Join(loom, "knowledge", "main", "context", "imported", "knowledge-core", "README.md")); err != nil {
		t.Errorf("README was not imported: %v", err)
	}
	entry := readManifest(t, root).Skills["alpha"]
	if entry.Source != "import" || entry.Path == "" {
		t.Errorf("skill entry = %+v", entry)
	}
}

func TestImportPathTemplateAgentsReplaced(t *testing.T) {
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root := newProject(t, r, "")
	source := t.TempDir()
	write(t, source, "AGENTS.md", "# replacement\n")
	write(t, source, "context/a.md", "a\n")
	result := applyImport(t, r, root, ops.ImportOptions{Source: source, From: "path"})
	if result.Copied == 0 {
		t.Fatal("nothing copied")
	}
	data := readFile(t, filepath.Join(root, "loom", "knowledge", "main", "AGENTS.md"))
	if string(data) != "# replacement\n" {
		t.Errorf("AGENTS.md = %q, want the replacement", data)
	}
}

func TestImportPathNotV0(t *testing.T) {
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root := newProject(t, r, "")
	source := filepath.Join(t.TempDir(), "loose")
	write(t, source, "README.md", "x\n")
	write(t, source, "notes/a.txt", "a\n")
	plan := planImport(t, r, root, ops.ImportOptions{Source: source, From: "path"})
	if got := entryAction(plan, "README.md"); got != ops.ImportCopy {
		t.Errorf("README action = %q", got)
	}
	applyImport(t, r, root, ops.ImportOptions{Source: source, From: "path"})
	if _, err := os.Stat(filepath.Join(root, "loom", "knowledge", "main", "context", "imported", "loose", "notes", "a.txt")); err != nil {
		t.Errorf("loose file not imported: %v", err)
	}
}

func TestImportAsDocuments(t *testing.T) {
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root := newProject(t, r, "")
	source := filepath.Join(t.TempDir(), "DOC")
	write(t, source, "spec/one.md", "one\n")
	applyImport(t, r, root, ops.ImportOptions{Source: source, From: "path", As: "documents"})
	if _, err := os.Stat(filepath.Join(root, "loom", "documents", "DOC", "spec", "one.md")); err != nil {
		t.Errorf("document not imported: %v", err)
	}
	_, err := ops.ApplyImport(r, ops.ImportOptions{Root: root, Source: source, From: "path", As: "documents", URLPolicy: allowFile})
	requireFailure(t, err, "E_IMPORT_EXISTS", "error.import.exists")
}

func TestImportPathSkipsSecretsAndLarge(t *testing.T) {
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root := newProject(t, r, "")
	source := filepath.Join(t.TempDir(), "data")
	write(t, source, "AGENTS.md", "# x\n")
	write(t, source, "context/.env", "SECRET=1\n")
	write(t, source, "context/big.bin", strings.Repeat("x", (1<<20)+1))
	plan := planImport(t, r, root, ops.ImportOptions{Source: source, From: "path"})
	actions := map[string]string{}
	for _, entry := range plan.Entries {
		actions[entry.Source] = entry.Action
	}
	if _, ok := actions["context/.env"]; ok {
		t.Error("the secret appears in the plan")
	}
	if _, ok := actions["context/big.bin"]; ok {
		t.Error("the large file appears in the plan")
	}
	applyImport(t, r, root, ops.ImportOptions{Source: source, From: "path"})
	for _, rel := range []string{".env", "big.bin"} {
		if _, err := os.Stat(filepath.Join(root, "loom", "knowledge", "main", "context", filepath.FromSlash(rel))); !os.IsNotExist(err) {
			t.Errorf("%s was imported", rel)
		}
	}
}

func TestImportIdenticalAndConflict(t *testing.T) {
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root := newProject(t, r, "")
	loom := filepath.Join(root, "loom")
	write(t, loom, "knowledge/main/context/one.md", "one\n")
	write(t, loom, "knowledge/main/context/two.md", "old two\n")
	source := filepath.Join(t.TempDir(), "knowledge")
	write(t, source, "AGENTS.md", "# x\n")
	write(t, source, "context/one.md", "one\n")
	write(t, source, "context/two.md", "new two\n")

	plan := planImport(t, r, root, ops.ImportOptions{Source: source, From: "path"})
	if got := entryAction(plan, "context/one.md"); got != ops.ImportSkipIdentical {
		t.Errorf("one.md = %q, want skip-identical", got)
	}
	if got := entryAction(plan, "context/two.md"); got != ops.ImportConflict {
		t.Errorf("two.md = %q, want conflict", got)
	}
	applyImport(t, r, root, ops.ImportOptions{Source: source, From: "path"})
	if data := readFile(t, filepath.Join(loom, "knowledge", "main", "context", "two.md")); string(data) != "old two\n" {
		t.Errorf("the existing file was overwritten: %q", data)
	}
	imported := filepath.Join(loom, "knowledge", "main", "context", "imported", "knowledge", "context", "two.md")
	if data := readFile(t, imported); string(data) != "new two\n" {
		t.Errorf("conflict copy = %q", data)
	}
}

func TestImportSourceRejected(t *testing.T) {
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root := newProject(t, r, "")
	for _, source := range []string{"relative/path", filepath.Join(root, "loom")} {
		_, err := ops.PlanImport(r, ops.ImportOptions{Root: root, Source: source, From: "path", URLPolicy: allowFile})
		requireFailure(t, err, "E_IMPORT_SOURCE", "error.import.source")
	}
	_, err := ops.PlanImport(r, ops.ImportOptions{Root: root, Source: filepath.Join(t.TempDir(), "gone"), From: "path", URLPolicy: allowFile})
	requireFailure(t, err, "E_IMPORT_SOURCE", "error.import.source")
}

func TestImportDryRunWritesNothing(t *testing.T) {
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root := newProject(t, r, "")
	source := v0Source(t)
	result := applyImport(t, r, root, ops.ImportOptions{Source: source, From: "path", DryRun: true})
	if len(result.Plan.Entries) == 0 {
		t.Fatal("empty plan")
	}
	if _, err := os.Stat(filepath.Join(root, "loom", "skills", "alpha")); !os.IsNotExist(err) {
		t.Error("dry run wrote a skill")
	}
	if _, err := os.Stat(filepath.Join(root, "loom", "knowledge", "main", "context", "one.md")); !os.IsNotExist(err) {
		t.Error("dry run wrote context")
	}
}

func TestImportRepoBasic(t *testing.T) {
	skipShort(t)
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root := newLoomProject(t, r, newEmptyBare(t, r))
	api := newRepoWithFiles(t, r, map[string]string{
		"AGENTS.md":                     "# repo\n",
		"CLAUDE.md":                     "# claude\n",
		".claude/commands/x.md":         "---\nname: x\ndescription: X\n---\n",
		".claude/skills/s/SKILL.md":     skillDoc,
		".env":                          "SECRET=1\n",
		"ignored-by-candidates/nope.md": "no\n",
	})
	if _, err := ops.AddRepo(r, ops.AddRepoOptions{Root: root, Name: "api", URL: fileURL(api), URLPolicy: allowFile}); err != nil {
		t.Fatalf("AddRepo: %v", err)
	}
	clone := filepath.Join(root, "repos", "api")

	before := treeHashOf(t, clone)

	plan := planImport(t, r, root, ops.ImportOptions{Source: "api", From: "repo", Clean: "no"})
	actions := map[string]string{}
	for _, entry := range plan.Entries {
		actions[entry.Source] = entry.Action
	}
	for _, source := range []string{"AGENTS.md", "CLAUDE.md", ".claude/commands/x.md"} {
		if actions[source] != ops.ImportCopy {
			t.Errorf("%s = %q, want copy", source, actions[source])
		}
	}
	if _, ok := actions[".env"]; ok {
		t.Error("the secret is in the plan")
	}
	if _, ok := actions[".claude/commands/x.md"]; !ok {
		t.Error("the command is missing")
	}

	result := applyImport(t, r, root, ops.ImportOptions{Source: "api", From: "repo", Clean: "no"})
	if result.SkillsAdded != 1 {
		t.Errorf("skills = %d, want 1", result.SkillsAdded)
	}
	imported := filepath.Join(root, "loom", "knowledge", "main", "context", "imported", "api")
	for _, rel := range []string{"AGENTS.md", "CLAUDE.md", ".claude/commands/x.md"} {
		if _, err := os.Stat(filepath.Join(imported, filepath.FromSlash(rel))); err != nil {
			t.Errorf("missing imported %s: %v", rel, err)
		}
	}
	if _, err := os.Stat(filepath.Join(root, "loom", "skills", "alpha", "SKILL.md")); err != nil {
		t.Errorf("skill not imported: %v", err)
	}
	if got := treeHashOf(t, clone); got != before {
		t.Error("the repo tree changed with --clean no")
	}
	entry := readManifest(t, root).Skills["alpha"]
	if entry.Source != "import" || entry.Repo != "api" {
		t.Errorf("skill entry = %+v", entry)
	}

	_, err := ops.PlanImport(r, ops.ImportOptions{Root: root, Source: "api", From: "repo", URLPolicy: allowFile})
	requireFailure(t, err, "E_IMPORT_EXISTS", "error.import.exists")
}

func TestImportRepoMissing(t *testing.T) {
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root := newProject(t, r, "")
	_, err := ops.PlanImport(r, ops.ImportOptions{Root: root, Source: "api", From: "repo", URLPolicy: allowFile})
	requireFailure(t, err, "E_REPO_NOT_FOUND", "error.repo.not_found")
}

func TestImportRepoExcludesMaterializations(t *testing.T) {
	skipShort(t)
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root := newLoomProject(t, r, newEmptyBare(t, r))
	api := newRepoWithFiles(t, r, map[string]string{
		"AGENTS.md":             "# repo\n",
		".claude/commands/x.md": "trama materialized\n",
	})
	if _, err := ops.AddRepo(r, ops.AddRepoOptions{Root: root, Name: "api", URL: fileURL(api), URLPolicy: allowFile}); err != nil {
		t.Fatal(err)
	}
	st := format.State{}
	if err := store.ReadJSON(filepath.Join(root, ".trama", "state.json"), &st); err != nil {
		t.Fatal(err)
	}
	st.Materialized = append(st.Materialized, format.Materialized{
		Target: "repos/api/.claude/commands/x.md", Kind: "file", Strategy: "copy", Agent: "claude", Hash: "x",
	})
	if err := store.WriteJSON(filepath.Join(root, ".trama", "state.json"), st); err != nil {
		t.Fatal(err)
	}
	plan := planImport(t, r, root, ops.ImportOptions{Source: "api", From: "repo", Clean: "no"})
	if got := entryAction(plan, ".claude/commands/x.md"); got != "" {
		t.Errorf("materialization action = %q, want excluded", got)
	}
}

func TestImportPathSkipsLinks(t *testing.T) {
	r := newRunnerWithHome(t, true)
	root := newProject(t, r, "")
	source := filepath.Join(t.TempDir(), "linked")
	write(t, source, "AGENTS.md", "# x\n")
	write(t, source, "context/one.md", "one\n")
	if err := os.Symlink("one.md", filepath.Join(source, "context", "link.md")); err != nil {
		t.Skip("symlinks are not available")
	}
	plan := planImport(t, r, root, ops.ImportOptions{Source: source, From: "path"})
	if got := entryAction(plan, "context/link.md"); got != "" {
		t.Errorf("link action = %q, want excluded", got)
	}
	var warned bool
	for _, warning := range plan.Warnings {
		if warning.Code == ops.WImportLinkSkipped {
			warned = true
		}
	}
	if !warned {
		t.Errorf("warnings = %+v, want W_IMPORT_LINK_SKIPPED", plan.Warnings)
	}
}

func TestImportSkillIdenticalAndConflict(t *testing.T) {
	skipShort(t)
	r := newRunnerWithHome(t, true)
	root := newLoomProject(t, r, newEmptyBare(t, r))
	source := t.TempDir()
	write(t, source, "AGENTS.md", "# x\n")
	write(t, source, "context/x.md", "x\n")
	write(t, source, "skills/alpha/SKILL.md", skillDoc)
	applyImport(t, r, root, ops.ImportOptions{Source: source, From: "path"})

	// Same content in a repo: the pool id is kept.
	api := newRepoWithFiles(t, r, map[string]string{
		".claude/skills/alpha/SKILL.md": skillDoc,
	})
	if _, err := ops.AddRepo(r, ops.AddRepoOptions{Root: root, Name: "api", URL: fileURL(api), URLPolicy: allowFile}); err != nil {
		t.Fatal(err)
	}
	result := applyImport(t, r, root, ops.ImportOptions{Source: "api", From: "repo", Clean: "no"})
	if result.SkillsAdded != 0 || result.Identical == 0 {
		t.Errorf("identical result = %+v, want a skip", result)
	}

	// Different content: the repo copy stays as context and warns.
	write(t, filepath.Join(root, "repos", "api"), ".claude/skills/alpha/SKILL.md",
		"---\nname: alpha\ndescription: other\n---\n")
	// Use a fresh imported destination by removing the previous one.
	if err := os.RemoveAll(filepath.Join(root, "loom", "knowledge", "main", "context", "imported", "api")); err != nil {
		t.Fatal(err)
	}
	result = applyImport(t, r, root, ops.ImportOptions{Source: "api", From: "repo", Clean: "no"})
	if result.SkillsAdded != 0 || result.Conflicts == 0 {
		t.Errorf("conflict result = %+v, want a conflict", result)
	}
	if _, err := os.Stat(filepath.Join(root, "loom", "knowledge", "main", "context", "imported", "api", ".claude", "skills", "alpha", "SKILL.md")); err != nil {
		t.Errorf("the conflicting skill was not imported as context: %v", err)
	}
}

func TestImportOpenCodeJSONC(t *testing.T) {
	r := newRunnerWithHome(t, true)
	root, _ := newAgentProject(t, r)
	write(t, filepath.Join(root, "repos", "api"), "opencode.jsonc", `{
  // MCP servers
  "mcp": {"servers": {"db": {"type": "local", "command": "npx", "environment": {"DB": "secret"}}}},
  "theme": "x",
}`)

	result, err := ops.ApplyImport(r, ops.ImportOptions{
		Root: root, Source: "api", From: "repo", Clean: "no", DryRun: true, URLPolicy: allowFile,
	})
	if err != nil {
		t.Fatalf("ApplyImport: %v", err)
	}
	if len(result.MCP) != 1 || result.MCP[0] != "db" {
		t.Errorf("MCP = %v, want db", result.MCP)
	}
	if len(result.MCPVars) != 1 || result.MCPVars[0] != "DB_DB" {
		t.Errorf("MCP vars = %v", result.MCPVars)
	}
	var copied bool
	for _, entry := range result.Plan.Entries {
		if entry.Source == "opencode.jsonc" && strings.HasSuffix(entry.Target, "opencode.jsonc") {
			copied = true
		}
	}
	if !copied {
		t.Errorf("opencode.jsonc was not planned for import: %+v", result.Plan.Entries)
	}
	for _, warning := range result.Warnings {
		if warning.Code == ops.WImportJSONCInvalid {
			t.Errorf("valid JSONC produced %+v", warning)
		}
	}

	write(t, filepath.Join(root, "repos", "api"), "opencode.jsonc", `{ "mcp": `)
	broken, err := ops.ApplyImport(r, ops.ImportOptions{
		Root: root, Source: "api", From: "repo", Clean: "no", DryRun: true, URLPolicy: allowFile,
	})
	if err != nil {
		t.Fatalf("ApplyImport broken: %v", err)
	}
	if len(broken.MCP) != 0 {
		t.Errorf("broken JSONC imported servers: %v", broken.MCP)
	}
	found := false
	for _, warning := range broken.Warnings {
		if warning.Code == ops.WImportJSONCInvalid && warning.Params["path"] == "opencode.jsonc" {
			found = true
		}
	}
	if !found {
		t.Errorf("warnings = %+v, want W_IMPORT_JSONC_INVALID", broken.Warnings)
	}
	for _, entry := range broken.Plan.Entries {
		if entry.Source == "opencode.jsonc" {
			t.Errorf("broken opencode.jsonc was planned: %+v", entry)
		}
	}
}

// newRepoWithFiles creates a bare repo with a base commit and extra files.
func newRepoWithFiles(t *testing.T, r gitx.Runner, files map[string]string) string {
	t.Helper()
	base := t.TempDir()
	seed := filepath.Join(base, "seed")
	run(t, r, "", "init", "-b", "main", seed)
	write(t, seed, "README.md", "base\n")
	for name, content := range files {
		write(t, seed, name, content)
	}
	run(t, r, seed, "add", "-A")
	run(t, r, seed, "commit", "-m", "base")
	bare := filepath.Join(base, "repo.git")
	run(t, r, "", "init", "--bare", "-b", "main", bare)
	run(t, r, seed, "remote", "add", "origin", "--", bare)
	run(t, r, seed, "push", "-u", "origin", "main")
	return bare
}
