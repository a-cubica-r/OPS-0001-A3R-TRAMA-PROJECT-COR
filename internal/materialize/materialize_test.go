package materialize_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/driver"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/failure"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/format"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/gitx"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/guard"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/linkfs"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/materialize"
)

func runGit(t *testing.T, r gitx.Runner, dir string, args ...string) string {
	t.Helper()
	res, err := r.Run(context.Background(), dir, gitx.Opts{}, args...)
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, res.Stderr)
	}
	return strings.TrimSpace(res.Stdout)
}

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

// fixture creates a project root with .trama, a loom and one git repo.
func fixture(t *testing.T, r gitx.Runner) (root, loom, repo string, st format.State) {
	t.Helper()

	root = t.TempDir()
	loom = filepath.Join(root, "loom")
	repo = filepath.Join(root, "repos", "api")
	if err := os.MkdirAll(filepath.Join(root, ".trama"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	runGit(t, r, repo, "init", "-b", "main")
	runGit(t, r, repo, "config", "user.name", "Trama Test")
	runGit(t, r, repo, "config", "user.email", "trama@example.com")
	writeFile(t, repo, "user/keep.txt", "keep me\n")
	runGit(t, r, repo, "add", "user/keep.txt")
	runGit(t, r, repo, "commit", "-m", "user file")

	writeFile(t, loom, "knowledge/main/AGENTS.md", "# shared\n")
	writeFile(t, loom, "knowledge/main/adapters/claude/role.md", "# claude\n")
	writeFile(t, loom, "knowledge/main/adapters/opencode/role.md", "# opencode\n")
	writeFile(t, loom, "skills/alpha/SKILL.md", "# alpha\n")
	writeFile(t, loom, "skills/beta/SKILL.md", "# beta\n")

	st = format.State{
		Format:        1,
		CreatedWith:   "test",
		Agents:        map[string]format.AgentState{},
		Materialized:  []format.Materialized{},
		ExcludeBlocks: []format.ExcludeBlock{},
	}
	return root, loom, repo, st
}

func knowledge() format.Knowledge {
	return format.Knowledge{
		Format: 1,
		Skills: []string{"*"},
		Agents: []string{"claude", "opencode"},
		Expose: format.Expose{Documents: []string{}, Tools: []string{}},
	}
}

func runner(t *testing.T) gitx.Runner {
	t.Helper()
	r, err := gitx.New(os.Environ)
	if err != nil {
		if failure.Is(err, failure.CodeGitMissing) {
			t.Skip("git is not available")
		}
		t.Fatalf("gitx.New: %v", err)
	}
	return r
}

func planApply(t *testing.T, m *materialize.Manager, agent, mode, dest string, k format.Knowledge, st *format.State) []materialize.Warning {
	t.Helper()

	d, ok := driver.Lookup(agent)
	if !ok {
		t.Fatalf("driver %q not found", agent)
	}
	entries, planWarnings, err := m.Plan(d, mode, dest, k)
	if err != nil {
		t.Fatalf("Plan: %v", err)
	}
	warnings, err := m.Apply(agent, entries, st)
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	warnings = append(planWarnings, warnings...)
	return warnings
}

func findEntry(st *format.State, target string) (format.Materialized, bool) {
	for _, entry := range st.Materialized {
		if entry.Target == target {
			return entry, true
		}
	}
	return format.Materialized{}, false
}

func TestApplyUpdatesGeneratedContent(t *testing.T) {
	r := runner(t)
	root, _, _, st := fixture(t, r)
	m := materialize.New(root, filepath.Join(root, "loom"), r)
	target := "repos/api/.claude/commands/test.md"
	first := []byte("---\nname: test\ndescription: v1\n---\nv1\n")
	entry := materialize.Entry{
		Target: target, Kind: materialize.FileKind, Strategy: linkfs.Reference,
		Prefer: []linkfs.Strategy{linkfs.Reference}, Agent: "claude",
		Hash: linkfs.HashBytes(first), Content: first,
	}
	if _, err := m.Apply("claude", []materialize.Entry{entry}, &st); err != nil {
		t.Fatal(err)
	}
	second := []byte("---\nname: test\ndescription: v2\n---\nv2\n")
	entry.Hash = linkfs.HashBytes(second)
	entry.Content = second
	if _, err := m.Apply("claude", []materialize.Entry{entry}, &st); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(target)))
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != string(second) {
		t.Errorf("content = %q", data)
	}
}

func TestBuiltinCommandMaterialization(t *testing.T) {
	r := runner(t)
	root, loom, _, _ := fixture(t, r)
	m := materialize.New(root, loom, r)
	claude, _ := driver.Lookup("claude")

	entries, _, err := m.Plan(claude, "repo", "repos/api", knowledge())
	if err != nil {
		t.Fatalf("Plan: %v", err)
	}
	builtinTarget := "repos/api/.claude/commands/cmd-trama-normalize.md"
	found := ""
	for _, entry := range entries {
		if entry.Target == builtinTarget {
			found = string(entry.Content)
		}
	}
	if !strings.Contains(found, "trama knowledge :imports") {
		t.Fatalf("builtin content = %q", found)
	}

	m.BuiltinsDisabled = map[string]bool{"cmd-trama-normalize": true}
	entries, _, err = m.Plan(claude, "repo", "repos/api", knowledge())
	if err != nil {
		t.Fatalf("Plan disabled: %v", err)
	}
	for _, entry := range entries {
		if entry.Target == builtinTarget {
			t.Error("a disabled builtin was planned")
		}
	}
	m.BuiltinsDisabled = nil

	writeFile(t, loom, "knowledge/main/commands/cmd-trama-normalize.md",
		"---\nname: cmd-trama-normalize\ndescription: Loom override\n---\nLOOM OVERRIDE\n")
	entries, _, err = m.Plan(claude, "repo", "repos/api", knowledge())
	if err != nil {
		t.Fatalf("Plan override: %v", err)
	}
	overridden := ""
	for _, entry := range entries {
		if entry.Target == builtinTarget {
			overridden = string(entry.Content)
		}
	}
	if !strings.Contains(overridden, "LOOM OVERRIDE") {
		t.Errorf("loom file did not win: %q", overridden)
	}
}

func TestPlanAdapterPermissions(t *testing.T) {
	r := runner(t)
	root, loom, _, _ := fixture(t, r)
	writeFile(t, loom, "knowledge/main/adapters/claude/settings.json",
		`{"permissions":{"allow":["Bash(ls:*)"]},"hooks":{"pre":1}}`)
	writeFile(t, loom, "knowledge/main/adapters/opencode/opencode.json",
		`{"permission":{"bash":"ask"},"model":"x"}`)
	m := materialize.New(root, loom, r)

	claude, _ := driver.Lookup("claude")
	entries, warnings, err := m.Plan(claude, "repo", "repos/api", knowledge())
	if err != nil {
		t.Fatalf("Plan claude: %v", err)
	}
	settings := ""
	for _, entry := range entries {
		if entry.Target == "repos/api/.claude/settings.json" {
			settings = string(entry.Content)
		}
		if entry.Target == "repos/api/.claude/settings.local.json" {
			t.Error("settings.local.json must never be a target")
		}
	}
	if settings == "" {
		t.Fatal("claude settings.json was not planned")
	}
	var claudeJSON map[string]json.RawMessage
	if err := json.Unmarshal([]byte(settings), &claudeJSON); err != nil {
		t.Fatalf("settings json: %v", err)
	}
	if _, ok := claudeJSON["permissions"]; !ok {
		t.Errorf("permissions missing: %s", settings)
	}
	if _, ok := claudeJSON["hooks"]; ok {
		t.Errorf("hooks were merged: %s", settings)
	}
	if !hasAdapterWarning(warnings, "claude", "hooks") {
		t.Errorf("warnings = %+v", warnings)
	}

	openCode, _ := driver.Lookup("opencode")
	entries, warnings, err = m.Plan(openCode, "repo", "repos/api", knowledge())
	if err != nil {
		t.Fatalf("Plan opencode: %v", err)
	}
	generated := ""
	for _, entry := range entries {
		if entry.Target == "repos/api/opencode.json" {
			generated = string(entry.Content)
		}
	}
	if generated == "" {
		t.Fatal("opencode.json was not planned")
	}
	var openJSON map[string]json.RawMessage
	if err := json.Unmarshal([]byte(generated), &openJSON); err != nil {
		t.Fatalf("opencode json: %v", err)
	}
	if _, ok := openJSON["permission"]; !ok {
		t.Errorf("permission missing: %s", generated)
	}
	if _, ok := openJSON["model"]; ok {
		t.Errorf("model was merged: %s", generated)
	}
	if !hasAdapterWarning(warnings, "opencode", "model") {
		t.Errorf("warnings = %+v", warnings)
	}
}

func hasAdapterWarning(warnings []materialize.Warning, agent, key string) bool {
	for _, warning := range warnings {
		if warning.Code == materialize.WAdapterKeyIgnored &&
			warning.Params["agent"] == agent && warning.Params["key"] == key {
			return true
		}
	}
	return false
}

func TestPlanAdapterInvalidJSON(t *testing.T) {
	r := runner(t)
	root, loom, _, _ := fixture(t, r)
	writeFile(t, loom, "knowledge/main/adapters/claude/settings.json", `{"permissions":`)
	writeFile(t, loom, "knowledge/main/adapters/opencode/opencode.json", `[]`)
	m := materialize.New(root, loom, r)

	claude, _ := driver.Lookup("claude")
	_, warnings, err := m.Plan(claude, "repo", "repos/api", knowledge())
	if err != nil {
		t.Fatalf("Plan claude: %v", err)
	}
	if !hasAdapterInvalid(warnings, "claude") {
		t.Errorf("warnings = %+v, want W_ADAPTER_INVALID for claude", warnings)
	}

	openCode, _ := driver.Lookup("opencode")
	_, warnings, err = m.Plan(openCode, "repo", "repos/api", knowledge())
	if err != nil {
		t.Fatalf("Plan opencode: %v", err)
	}
	if !hasAdapterInvalid(warnings, "opencode") {
		t.Errorf("warnings = %+v, want W_ADAPTER_INVALID for opencode", warnings)
	}
}

func hasAdapterInvalid(warnings []materialize.Warning, agent string) bool {
	for _, warning := range warnings {
		if warning.Code == materialize.WAdapterInvalid &&
			warning.Params["agent"] == agent && warning.Params["path"] != "" {
			return true
		}
	}
	return false
}

func TestApplyRepoInstructionsAndSkills(t *testing.T) {
	r := runner(t)
	root, loom, repo, st := fixture(t, r)
	m := materialize.New(root, loom, r)

	userBefore, err := guard.TreeHash(filepath.Join(repo, "user"))
	if err != nil {
		t.Fatal(err)
	}

	warnings := planApply(t, m, "claude", "repo", "repos/api", knowledge(), &st)
	if len(warnings) != 0 {
		t.Errorf("warnings = %v", warnings)
	}

	claudeMD := filepath.Join(repo, "CLAUDE.md")
	data, err := os.ReadFile(claudeMD)
	if err != nil {
		t.Fatalf("CLAUDE.md: %v", err)
	}
	if !strings.Contains(string(data), "@../../loom/knowledge/main/AGENTS.md") {
		t.Errorf("CLAUDE.md = %q", data)
	}
	for _, id := range []string{"alpha", "beta"} {
		if _, err := os.Stat(filepath.Join(repo, ".claude", "skills", id, "SKILL.md")); err != nil {
			t.Errorf("skill %s not materialized: %v", id, err)
		}
	}

	file, ok := findEntry(&st, "repos/api/CLAUDE.md")
	if !ok || file.Kind != "file" || file.Strategy != "reference" || file.Hash == "" {
		t.Errorf("file entry = %+v", file)
	}
	skill, ok := findEntry(&st, "repos/api/.claude/skills/alpha")
	wantStrategy := "copy"
	if m.DirLink {
		wantStrategy = "link"
	}
	if !ok || skill.Kind != "dir" || skill.Strategy != wantStrategy {
		t.Errorf("skill entry = %+v, want strategy %q", skill, wantStrategy)
	}
	if wantStrategy == "copy" && skill.Hash == "" {
		t.Error("a copy entry has no hash")
	}
	if wantStrategy == "link" && skill.Hash != "" {
		t.Errorf("a link entry has a hash: %q", skill.Hash)
	}
	for _, target := range []string{"repos/api/.claude", "repos/api/.claude/skills"} {
		dir, ok := findEntry(&st, target)
		if !ok || dir.Kind != "dir" || dir.Strategy != materialize.StrategyMkdir {
			t.Errorf("mkdir entry %q = %+v", target, dir)
		}
	}
	if len(st.ExcludeBlocks) != 1 || st.ExcludeBlocks[0].Repo != "api" {
		t.Fatalf("exclude blocks = %+v", st.ExcludeBlocks)
	}
	wantLines := []string{"/.claude/", "/CLAUDE.md"}
	if strings.Join(st.ExcludeBlocks[0].Lines, ",") != strings.Join(wantLines, ",") {
		t.Errorf("exclude lines = %v, want %v", st.ExcludeBlocks[0].Lines, wantLines)
	}
	if status := runGit(t, r, repo, "status", "--porcelain"); status != "" {
		t.Errorf("git status = %q, want clean", status)
	}

	userAfter, err := guard.TreeHash(filepath.Join(repo, "user"))
	if err != nil {
		t.Fatal(err)
	}
	if userBefore != userAfter {
		t.Error("materialization changed user files")
	}

	// A second apply is idempotent.
	beforeState := st
	warnings = planApply(t, m, "claude", "repo", "repos/api", knowledge(), &st)
	if len(warnings) != 0 {
		t.Errorf("second apply warnings = %v", warnings)
	}
	afterData, err := os.ReadFile(claudeMD)
	if err != nil || string(afterData) != string(data) {
		t.Errorf("CLAUDE.md changed on a second apply: %v", err)
	}
	if len(st.Materialized) != len(beforeState.Materialized) {
		t.Errorf("materialized = %d, want %d", len(st.Materialized), len(beforeState.Materialized))
	}
}

func TestApplySkipsTrackedFile(t *testing.T) {
	r := runner(t)
	root, loom, repo, st := fixture(t, r)
	m := materialize.New(root, loom, r)

	writeFile(t, repo, "CLAUDE.md", "user tracked\n")
	runGit(t, r, repo, "add", "CLAUDE.md")
	runGit(t, r, repo, "commit", "-m", "user CLAUDE.md")

	warnings := planApply(t, m, "claude", "repo", "repos/api", knowledge(), &st)
	if len(warnings) != 1 || warnings[0].Code != materialize.WTargetTracked {
		t.Fatalf("warnings = %v, want W_TARGET_TRACKED", warnings)
	}
	if warnings[0].Params["repo"] != "api" || warnings[0].Params["path"] != "repos/api/CLAUDE.md" {
		t.Errorf("params = %v", warnings[0].Params)
	}
	data, err := os.ReadFile(filepath.Join(repo, "CLAUDE.md"))
	if err != nil || string(data) != "user tracked\n" {
		t.Errorf("tracked CLAUDE.md was touched: %q, %v", data, err)
	}
	if _, ok := findEntry(&st, "repos/api/CLAUDE.md"); ok {
		t.Error("a skipped file was recorded in the state")
	}
	if _, err := os.Stat(filepath.Join(repo, ".claude", "skills", "alpha", "SKILL.md")); err != nil {
		t.Errorf("skills were not materialized: %v", err)
	}
	if status := runGit(t, r, repo, "status", "--porcelain"); status != "" {
		t.Errorf("git status = %q, want clean", status)
	}
}

func TestApplySkipsExistingUntracked(t *testing.T) {
	r := runner(t)
	root, loom, repo, st := fixture(t, r)
	m := materialize.New(root, loom, r)

	writeFile(t, repo, "CLAUDE.md", "user untracked\n")

	warnings := planApply(t, m, "claude", "repo", "repos/api", knowledge(), &st)
	if len(warnings) != 1 || warnings[0].Code != materialize.WTargetExists {
		t.Fatalf("warnings = %v, want W_TARGET_EXISTS", warnings)
	}
	data, err := os.ReadFile(filepath.Join(repo, "CLAUDE.md"))
	if err != nil || string(data) != "user untracked\n" {
		t.Errorf("existing CLAUDE.md was touched: %q, %v", data, err)
	}
}

func TestApplyKeepsEditedCopy(t *testing.T) {
	r := runner(t)
	root, loom, repo, st := fixture(t, r)
	m := materialize.New(root, loom, r)
	// Force copy so editing the materialized skill cannot change the loom source.
	m.DirLink = false
	m.FileLink = false

	planApply(t, m, "claude", "repo", "repos/api", knowledge(), &st)
	skill := filepath.Join(repo, ".claude", "skills", "alpha", "SKILL.md")
	if err := os.WriteFile(skill, []byte("edited by the user\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	entryBefore, _ := findEntry(&st, "repos/api/.claude/skills/alpha")

	warnings := planApply(t, m, "claude", "repo", "repos/api", knowledge(), &st)
	if len(warnings) != 1 || warnings[0].Code != materialize.WLocalEdit {
		t.Fatalf("warnings = %v, want W_LOCAL_EDIT", warnings)
	}
	data, err := os.ReadFile(skill)
	if err != nil || string(data) != "edited by the user\n" {
		t.Errorf("edited copy was regenerated: %q, %v", data, err)
	}
	entryAfter, _ := findEntry(&st, "repos/api/.claude/skills/alpha")
	if entryAfter.Hash != entryBefore.Hash {
		t.Error("the state hash changed for an edited copy")
	}

	exitWarnings, err := m.Undo("claude", &st)
	if err != nil {
		t.Fatalf("Undo: %v", err)
	}
	found := false
	for _, w := range exitWarnings {
		if w.Code == materialize.WLocalEdit {
			found = true
		}
	}
	if !found {
		t.Errorf("Undo warnings = %v, want W_LOCAL_EDIT", exitWarnings)
	}
	if _, err := os.Stat(skill); err != nil {
		t.Errorf("unlink removed an edited copy: %v", err)
	}
	if _, ok := findEntry(&st, "repos/api/.claude/skills/alpha"); ok {
		t.Error("the edited entry stays in state after Undo")
	}
}

func TestStrategyFallback(t *testing.T) {
	r := runner(t)
	root, loom, _, st := fixture(t, r)
	m := materialize.New(root, loom, r)
	m.DirLink = false
	m.FileLink = false

	warnings := planApply(t, m, "opencode", "repo", "repos/api", knowledge(), &st)
	found := false
	for _, w := range warnings {
		if w.Code == materialize.WStrategyFallback {
			found = true
			if w.Params["from"] != "link" || w.Params["to"] != "copy" {
				t.Errorf("fallback params = %v", w.Params)
			}
		}
	}
	if !found {
		t.Errorf("warnings = %v, want W_STRATEGY_FALLBACK", warnings)
	}
	entry, ok := findEntry(&st, "repos/api/.opencode/skills/alpha")
	if !ok || entry.Strategy != "copy" {
		t.Errorf("entry = %+v, want a copy", entry)
	}
}

func TestExcludeBlockRewrite(t *testing.T) {
	r := runner(t)
	root, loom, repo, st := fixture(t, r)
	m := materialize.New(root, loom, r)

	excludePath := filepath.Join(repo, ".git", "info", "exclude")
	if err := os.WriteFile(excludePath, []byte("# user comment\n/user-line\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	planApply(t, m, "claude", "repo", "repos/api", knowledge(), &st)
	data, err := os.ReadFile(excludePath)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	if !strings.Contains(text, "# user comment\n/user-line\n") {
		t.Errorf("user lines were touched: %q", text)
	}
	if !strings.Contains(text, "# >>> trama (managed, do not edit)\n/.claude/\n/CLAUDE.md\n# <<< trama\n") {
		t.Errorf("managed block = %q", text)
	}

	planApply(t, m, "opencode", "repo", "repos/api", knowledge(), &st)
	data, err = os.ReadFile(excludePath)
	if err != nil {
		t.Fatal(err)
	}
	text = string(data)
	if !strings.Contains(text, "/opencode.json") || !strings.Contains(text, "/.opencode/") {
		t.Errorf("block was not updated: %q", text)
	}
	if !strings.Contains(text, "# user comment\n/user-line\n") {
		t.Errorf("user lines were touched: %q", text)
	}

	if _, err := m.Undo("claude", &st); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Undo("opencode", &st); err != nil {
		t.Fatal(err)
	}
	data, err = os.ReadFile(excludePath)
	if err != nil {
		t.Fatal(err)
	}
	text = string(data)
	if strings.Contains(text, ">>> trama") {
		t.Errorf("block was not removed: %q", text)
	}
	if !strings.Contains(text, "# user comment\n/user-line\n") {
		t.Errorf("user lines were touched: %q", text)
	}
	if len(st.ExcludeBlocks) != 0 {
		t.Errorf("exclude blocks = %+v, want none", st.ExcludeBlocks)
	}
}

func TestProjectMode(t *testing.T) {
	r := runner(t)
	root, loom, _, st := fixture(t, r)
	m := materialize.New(root, loom, r)

	warnings := planApply(t, m, "claude", "project", ".", knowledge(), &st)
	if len(warnings) != 0 {
		t.Errorf("warnings = %v", warnings)
	}
	if _, err := os.Stat(filepath.Join(root, "CLAUDE.md")); err != nil {
		t.Errorf("project CLAUDE.md missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, ".claude", "skills", "alpha", "SKILL.md")); err != nil {
		t.Errorf("project skill missing: %v", err)
	}
	if len(st.ExcludeBlocks) != 0 {
		t.Errorf("project mode wrote exclude blocks: %+v", st.ExcludeBlocks)
	}

	if _, err := m.Undo("claude", &st); err != nil {
		t.Fatalf("Undo: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "CLAUDE.md")); !os.IsNotExist(err) {
		t.Error("project CLAUDE.md was not removed")
	}
	if len(st.Materialized) != 0 {
		t.Errorf("materialized = %+v, want none", st.Materialized)
	}
}

func TestUndoRestoresRepo(t *testing.T) {
	r := runner(t)
	root, loom, repo, st := fixture(t, r)
	m := materialize.New(root, loom, r)

	planApply(t, m, "claude", "repo", "repos/api", knowledge(), &st)
	if _, err := m.Undo("claude", &st); err != nil {
		t.Fatalf("Undo: %v", err)
	}
	for _, rel := range []string{"CLAUDE.md", filepath.Join(".claude", "skills", "alpha")} {
		if _, err := os.Stat(filepath.Join(repo, rel)); !os.IsNotExist(err) {
			t.Errorf("%s still exists", rel)
		}
	}
	if _, err := os.Stat(filepath.Join(loom, "skills", "alpha", "SKILL.md")); err != nil {
		t.Errorf("Undo touched the loom source: %v", err)
	}
	if _, err := os.Stat(filepath.Join(repo, "user", "keep.txt")); err != nil {
		t.Errorf("Undo touched user files: %v", err)
	}
	if len(st.Materialized) != 0 || len(st.ExcludeBlocks) != 0 {
		t.Errorf("state not clean: %+v %+v", st.Materialized, st.ExcludeBlocks)
	}
	if status := runGit(t, r, repo, "status", "--porcelain"); status != "" {
		t.Errorf("git status = %q, want clean", status)
	}
}

func TestCanonicalDefaultNameAndReadme(t *testing.T) {
	r := runner(t)
	root, loom, _, st := fixture(t, r)
	writeFile(t, loom, "knowledge/main/commands/no-name.md", "---\ndescription: No name\n---\nBody\n")
	writeFile(t, loom, "knowledge/main/commands/README.md", "# commands\n")
	writeFile(t, loom, "knowledge/main/agents/README.md", "# agents\n")
	writeFile(t, loom, "knowledge/main/agents/bad.md", "---\nname: ../bad\ndescription: Bad\n---\n")
	writeFile(t, loom, "knowledge/main/adapters/claude/commands/README.md", "override readme\n")

	m := materialize.New(root, loom, r)
	d, _ := driver.Lookup("claude")
	entries, warnings, err := m.Plan(d, "project", ".", knowledge())
	if err != nil {
		t.Fatal(err)
	}
	if len(warnings) != 1 || warnings[0].Code != materialize.WCanonicalInvalid ||
		warnings[0].Params["path"] != "knowledge/main/agents/bad.md" {
		t.Errorf("warnings = %+v, want only the unsafe name", warnings)
	}
	if _, err := m.Apply("claude", entries, &st); err != nil {
		t.Fatal(err)
	}
	command, err := os.ReadFile(filepath.Join(root, ".claude", "commands", "no-name.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(command), "name: no-name") {
		t.Errorf("default name not used: %q", command)
	}
	for _, rel := range []string{
		".claude/commands/README.md", ".claude/agents/README.md", ".claude/agents/bad.md",
	} {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel))); !os.IsNotExist(err) {
			t.Errorf("%s was materialized", rel)
		}
	}
}

func TestCanonicalCommandsAndAgents(t *testing.T) {
	r := runner(t)
	root, loom, _, st := fixture(t, r)
	writeFile(t, loom, "knowledge/main/commands/review.md", "---\nname: review\ndescription: Review code\nclaude:\n  allowed-tools: Read\nopencode:\n  agent: build\n---\nBody\n")
	writeFile(t, loom, "knowledge/main/agents/audit.md", "---\nname: audit\ndescription: Audit code\n---\nAudit body\n")
	writeFile(t, loom, "knowledge/main/adapters/opencode/commands/review.md", "OVERRIDE\n")
	writeFile(t, loom, "knowledge/main/commands/broken.md", "---\nname: broken\n---\n")

	m := materialize.New(root, loom, r)
	d, _ := driver.Lookup("claude")
	entries, warnings, err := m.Plan(d, "project", ".", knowledge())
	if err != nil {
		t.Fatalf("Plan claude: %v", err)
	}
	if len(warnings) != 1 || warnings[0].Code != materialize.WCanonicalInvalid {
		t.Errorf("warnings = %+v, want one W_CANONICAL_INVALID", warnings)
	}
	if _, err := m.Apply("claude", entries, &st); err != nil {
		t.Fatalf("Apply claude: %v", err)
	}
	command, err := os.ReadFile(filepath.Join(root, ".claude", "commands", "review.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(command), "allowed-tools: Read") || !strings.Contains(string(command), "Body\n") {
		t.Errorf("claude command = %q", command)
	}
	agent, err := os.ReadFile(filepath.Join(root, ".claude", "agents", "audit.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(agent), "name: audit") {
		t.Errorf("claude agent = %q", agent)
	}

	open, _ := driver.Lookup("opencode")
	entries, _, err = m.Plan(open, "project", ".", knowledge())
	if err != nil {
		t.Fatalf("Plan opencode: %v", err)
	}
	if _, err := m.Apply("opencode", entries, &st); err != nil {
		t.Fatalf("Apply opencode: %v", err)
	}
	override, err := os.ReadFile(filepath.Join(root, ".opencode", "commands", "review.md"))
	if err != nil {
		t.Fatal(err)
	}
	if string(override) != "OVERRIDE\n" {
		t.Errorf("override = %q", override)
	}
	subagent, err := os.ReadFile(filepath.Join(root, ".opencode", "agents", "audit.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(subagent), "mode: subagent") {
		t.Errorf("opencode subagent = %q", subagent)
	}

	edited := filepath.Join(root, ".claude", "commands", "review.md")
	writeFile(t, root, ".claude/commands/review.md", "LOCAL\n")
	entries, _, err = m.Plan(d, "project", ".", knowledge())
	if err != nil {
		t.Fatal(err)
	}
	warnings, err = m.Apply("claude", entries, &st)
	if err != nil {
		t.Fatalf("Apply edited: %v", err)
	}
	var kept bool
	for _, warning := range warnings {
		if warning.Code == materialize.WLocalEdit {
			kept = true
		}
	}
	if !kept {
		t.Errorf("warnings = %+v, want W_LOCAL_EDIT", warnings)
	}
	if data, _ := os.ReadFile(edited); string(data) != "LOCAL\n" {
		t.Errorf("edited file = %q", data)
	}

	if _, err := m.Undo("claude", &st); err != nil {
		t.Fatalf("Undo: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, ".claude", "agents", "audit.md")); !os.IsNotExist(err) {
		t.Error("an unedited generated file survived unlink")
	}
	if _, err := os.Stat(filepath.Join(root, ".claude", "commands", "review.md")); err != nil {
		t.Error("the locally edited file was removed")
	}
}

func TestCanonicalTrackedTargetSkipped(t *testing.T) {
	r := runner(t)
	root, loom, repo, st := fixture(t, r)
	writeFile(t, loom, "knowledge/main/commands/review.md", "---\nname: review\ndescription: Review\n---\nBody\n")
	writeFile(t, repo, ".claude/commands/review.md", "USER FILE\n")
	runGit(t, r, repo, "add", ".claude/commands/review.md")
	runGit(t, r, repo, "commit", "-m", "user command")

	m := materialize.New(root, loom, r)
	d, _ := driver.Lookup("claude")
	entries, _, err := m.Plan(d, "repo", "repos/api", knowledge())
	if err != nil {
		t.Fatal(err)
	}
	warnings, err := m.Apply("claude", entries, &st)
	if err != nil {
		t.Fatal(err)
	}
	var tracked bool
	for _, warning := range warnings {
		if warning.Code == materialize.WTargetTracked {
			tracked = true
		}
	}
	if !tracked {
		t.Errorf("warnings = %+v, want W_TARGET_TRACKED", warnings)
	}
	if data, _ := os.ReadFile(filepath.Join(repo, ".claude", "commands", "review.md")); string(data) != "USER FILE\n" {
		t.Errorf("tracked file = %q", data)
	}
}

func TestCanonicalInvalidIsSkipped(t *testing.T) {
	r := runner(t)
	root, loom, _, st := fixture(t, r)
	writeFile(t, loom, "knowledge/main/commands/broken.md", "not frontmatter\n")
	m := materialize.New(root, loom, r)
	d, _ := driver.Lookup("claude")
	entries, warnings, err := m.Plan(d, "project", ".", knowledge())
	if err != nil {
		t.Fatal(err)
	}
	if len(warnings) != 1 || warnings[0].Code != materialize.WCanonicalInvalid {
		t.Fatalf("warnings = %+v", warnings)
	}
	if len(entries) != 4 {
		t.Errorf("entries = %d, want instructions, two skills and the builtin", len(entries))
	}
	if _, err := m.Apply("claude", entries, &st); err != nil {
		t.Fatal(err)
	}
}
