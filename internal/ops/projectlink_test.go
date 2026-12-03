package ops_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/format"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/guard"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/materialize"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/ops"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/store"
)

func readState(t *testing.T, root string) format.State {
	t.Helper()
	var st format.State
	if err := store.ReadJSON(filepath.Join(root, ".trama", "state.json"), &st); err != nil {
		t.Fatalf("state: %v", err)
	}
	return st
}

func TestLinkProjectRegeneratesChangedSources(t *testing.T) {
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root, loom := newAgentProject(t, r)
	if _, err := ops.AddAgent(r, ops.AgentAddOptions{Root: root, Name: "claude", URLPolicy: allowFile}); err != nil {
		t.Fatalf("AddAgent: %v", err)
	}

	before := readState(t, root)
	result, err := ops.LinkProject(r, ops.ProjectLinkOptions{Root: root, URLPolicy: allowFile})
	if err != nil {
		t.Fatalf("LinkProject: %v", err)
	}
	content := 0
	for _, entry := range before.Materialized {
		if entry.Strategy != materialize.StrategyMkdir {
			content++
		}
	}
	if result.Agents != 1 || result.Entries != content || len(result.Warnings) != 0 {
		t.Errorf("result = %+v, content entries = %d", result, content)
	}
	after := readState(t, root)
	if len(after.Materialized) != len(before.Materialized) {
		t.Errorf("entries = %d, want %d", len(after.Materialized), len(before.Materialized))
	}

	write(t, loom, "skills/alpha/SKILL.md", "# alpha v2\n")
	write(t, loom, "knowledge/main/adapters/claude/extra.md", "# extra\n")
	result, err = ops.LinkProject(r, ops.ProjectLinkOptions{Root: root, URLPolicy: allowFile})
	if err != nil {
		t.Fatalf("LinkProject: %v", err)
	}
	if len(result.Warnings) != 0 {
		t.Errorf("warnings = %v", result.Warnings)
	}
	data, err := os.ReadFile(filepath.Join(root, "repos", "api", ".claude", "skills", "alpha", "SKILL.md"))
	if err != nil || string(data) != "# alpha v2\n" {
		t.Errorf("skill copy = %q, %v", data, err)
	}
	claudeMD, err := os.ReadFile(filepath.Join(root, "repos", "api", "CLAUDE.md"))
	if err != nil || !strings.Contains(string(claudeMD), "adapters/claude/extra.md") {
		t.Errorf("CLAUDE.md = %q, %v", claudeMD, err)
	}
}

func TestLinkProjectKeepsEditedFile(t *testing.T) {
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root, _ := newAgentProject(t, r)
	if _, err := ops.AddAgent(r, ops.AgentAddOptions{Root: root, Name: "claude", URLPolicy: allowFile}); err != nil {
		t.Fatal(err)
	}
	// CLAUDE.md is a generated reference: safe to edit without touching the loom.
	claudeMD := filepath.Join(root, "repos", "api", "CLAUDE.md")
	if err := os.WriteFile(claudeMD, []byte("edited\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	result, err := ops.LinkProject(r, ops.ProjectLinkOptions{Root: root, URLPolicy: allowFile})
	if err != nil {
		t.Fatalf("LinkProject: %v", err)
	}
	found := false
	for _, w := range result.Warnings {
		if w.Code == materialize.WLocalEdit {
			found = true
		}
	}
	if !found {
		t.Errorf("warnings = %v, want W_LOCAL_EDIT", result.Warnings)
	}
	data, err := os.ReadFile(claudeMD)
	if err != nil || string(data) != "edited\n" {
		t.Errorf("edited file was regenerated: %q, %v", data, err)
	}
}

func TestUnlinkProjectRestoresRepos(t *testing.T) {
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root, _ := newAgentProject(t, r)
	repo := filepath.Join(root, "repos", "api")

	before, err := guard.TreeHash(repo)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ops.AddAgent(r, ops.AgentAddOptions{Root: root, Name: "claude", URLPolicy: allowFile}); err != nil {
		t.Fatal(err)
	}
	if _, err := ops.AddAgent(r, ops.AgentAddOptions{Root: root, Name: "opencode", URLPolicy: allowFile}); err != nil {
		t.Fatal(err)
	}

	result, err := ops.UnlinkProject(r, root)
	if err != nil {
		t.Fatalf("UnlinkProject: %v", err)
	}
	if result.Agents != 2 || len(result.Warnings) != 0 {
		t.Errorf("result = %+v", result)
	}
	after, err := guard.TreeHash(repo)
	if err != nil {
		t.Fatal(err)
	}
	if after != before {
		t.Error("unlink did not restore the working tree")
	}
	if status := run(t, r, repo, "status", "--porcelain"); status != "" {
		t.Errorf("git status = %q, want clean", status)
	}
	for _, rel := range []string{".claude", ".opencode"} {
		if _, err := os.Stat(filepath.Join(repo, rel)); !os.IsNotExist(err) {
			t.Errorf("%s still exists", rel)
		}
	}
	st := readState(t, root)
	if len(st.Agents) != 2 {
		t.Errorf("agents = %+v, want both still active", st.Agents)
	}
	if len(st.Materialized) != 0 || len(st.ExcludeBlocks) != 0 {
		t.Errorf("state not clean: %+v %+v", st.Materialized, st.ExcludeBlocks)
	}
}

func TestStatusProject(t *testing.T) {
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root, loom := newAgentProject(t, r)
	if _, err := ops.AddAgent(r, ops.AgentAddOptions{Root: root, Name: "claude", URLPolicy: allowFile}); err != nil {
		t.Fatal(err)
	}

	status, err := ops.StatusProject(r, root, allowFile)
	if err != nil {
		t.Fatalf("StatusProject: %v", err)
	}
	if status.Branch != "main" || status.Dirty {
		t.Errorf("loom = %q dirty=%t", status.Branch, status.Dirty)
	}
	if len(status.Repos) != 2 || !status.Repos[0].Present || !status.Repos[1].Present {
		t.Errorf("repos = %+v", status.Repos)
	}
	if len(status.Agents) != 1 || status.Agents[0].OK != 6 || status.Agents[0].Missing != 0 {
		t.Errorf("agents = %+v", status.Agents)
	}

	if err := os.Remove(filepath.Join(root, "repos", "api", "CLAUDE.md")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "repos", "bot", "CLAUDE.md"), []byte("edited\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	status, err = ops.StatusProject(r, root, allowFile)
	if err != nil {
		t.Fatal(err)
	}
	if status.Agents[0].Missing != 1 || status.Agents[0].Edited != 1 || status.Agents[0].OK != 4 {
		t.Errorf("agents after edits = %+v", status.Agents[0])
	}

	if _, err := ops.AddAgent(r, ops.AgentAddOptions{Root: root, Name: "opencode", URLPolicy: allowFile}); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(loom, "skills", "alpha")); err != nil {
		t.Fatal(err)
	}
	status, err = ops.StatusProject(r, root, allowFile)
	if err != nil {
		t.Fatal(err)
	}
	if len(status.Agents) != 2 || status.Agents[1].Name != "opencode" ||
		status.Agents[1].OK != 4 || status.Agents[1].Broken != 2 {
		t.Errorf("opencode = %+v", status.Agents)
	}

	write(t, loom, "draft.txt", "pending\n")
	status, err = ops.StatusProject(r, root, allowFile)
	if err != nil {
		t.Fatal(err)
	}
	if !status.Dirty {
		t.Error("loom with an untracked file is not dirty")
	}

	if err := os.RemoveAll(filepath.Join(root, "repos", "bot")); err != nil {
		t.Fatal(err)
	}
	status, err = ops.StatusProject(r, root, allowFile)
	if err != nil {
		t.Fatal(err)
	}
	if len(status.Repos) != 2 || !status.Repos[0].Present || status.Repos[1].Present {
		t.Errorf("repos after removal = %+v", status.Repos)
	}
}

func TestLinkProjectWithoutAgents(t *testing.T) {
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root, _ := newAgentProject(t, r)

	result, err := ops.LinkProject(r, ops.ProjectLinkOptions{Root: root, URLPolicy: allowFile})
	if err != nil {
		t.Fatalf("LinkProject: %v", err)
	}
	if result.Agents != 0 || result.Entries != 0 || len(result.Warnings) != 0 {
		t.Errorf("result = %+v", result)
	}
	resultUnlink, err := ops.UnlinkProject(r, root)
	if err != nil {
		t.Fatalf("UnlinkProject: %v", err)
	}
	if resultUnlink.Agents != 0 {
		t.Errorf("unlink = %+v", resultUnlink)
	}
}

func TestLinkProjectPrunesStaleMaterializations(t *testing.T) {
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root, loom := newAgentProject(t, r)
	write(t, loom, "knowledge/main/commands/cmd-extra.md", "---\nname: cmd-extra\ndescription: Extra\n---\nbody\n")
	writeMCP(t, root, "remote", `{"format":1,"type":"remote","url":"https://example.com/mcp","repos":["*"]}`)
	for _, name := range []string{"claude", "opencode"} {
		if _, err := ops.AddAgent(r, ops.AgentAddOptions{Root: root, Name: name, URLPolicy: allowFile}); err != nil {
			t.Fatalf("AddAgent %s: %v", name, err)
		}
	}
	for _, rel := range []string{
		".claude/commands/cmd-extra.md",
		".opencode/commands/cmd-extra.md",
		".claude/skills/alpha/SKILL.md",
		".mcp.json",
	} {
		if _, err := os.Stat(filepath.Join(root, "repos", "api", rel)); err != nil {
			t.Fatalf("%s was not materialized: %v", rel, err)
		}
	}

	if err := os.Remove(filepath.Join(loom, "knowledge", "main", "commands", "cmd-extra.md")); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(loom, "skills", "alpha")); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(loom, "knowledge", "main", "mcp", "remote.json")); err != nil {
		t.Fatal(err)
	}
	if _, err := ops.LinkProject(r, ops.ProjectLinkOptions{Root: root, URLPolicy: allowFile}); err != nil {
		t.Fatalf("LinkProject: %v", err)
	}

	for _, rel := range []string{
		".claude/commands/cmd-extra.md",
		".opencode/commands/cmd-extra.md",
		".claude/skills/alpha",
		".opencode/skills/alpha",
		".mcp.json",
	} {
		if _, err := os.Stat(filepath.Join(root, "repos", "api", rel)); !os.IsNotExist(err) {
			t.Errorf("%s survived the prune", rel)
		}
	}
	for _, entry := range readState(t, root).Materialized {
		if strings.Contains(entry.Target, "cmd-extra") || strings.HasSuffix(entry.Target, "/skills/alpha") ||
			strings.HasSuffix(entry.Target, ".mcp.json") {
			t.Errorf("stale state entry: %+v", entry)
		}
	}
}

func TestLinkProjectKeepsEditedStaleMaterialization(t *testing.T) {
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root, loom := newAgentProject(t, r)
	write(t, loom, "knowledge/main/commands/cmd-extra.md", "---\nname: cmd-extra\ndescription: Extra\n---\nbody\n")
	if _, err := ops.AddAgent(r, ops.AgentAddOptions{Root: root, Name: "claude", URLPolicy: allowFile}); err != nil {
		t.Fatalf("AddAgent: %v", err)
	}
	target := filepath.Join(root, "repos", "api", ".claude", "commands", "cmd-extra.md")
	write(t, filepath.Dir(target), filepath.Base(target), "edited locally\n")

	if err := os.Remove(filepath.Join(loom, "knowledge", "main", "commands", "cmd-extra.md")); err != nil {
		t.Fatal(err)
	}
	result, err := ops.LinkProject(r, ops.ProjectLinkOptions{Root: root, URLPolicy: allowFile})
	if err != nil {
		t.Fatalf("LinkProject: %v", err)
	}
	if data, err := os.ReadFile(target); err != nil || string(data) != "edited locally\n" {
		t.Errorf("edited file was removed or changed: %q %v", data, err)
	}
	found := false
	for _, warning := range result.Warnings {
		if warning.Code == materialize.WLocalEdit {
			found = true
		}
	}
	if !found {
		t.Errorf("warnings = %+v, want W_LOCAL_EDIT", result.Warnings)
	}
	kept := false
	for _, entry := range readState(t, root).Materialized {
		if entry.Target == "repos/api/.claude/commands/cmd-extra.md" {
			kept = true
		}
	}
	if !kept {
		t.Error("the edited materialization lost its state entry")
	}
}
