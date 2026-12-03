package ops_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/failure"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/format"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/gitx"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/materialize"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/ops"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/store"
)

// newAgentProject creates a project with two git repo clones, a skill and both
// drivers declared.
func newAgentProject(t *testing.T, r gitx.Runner) (root, loom string) {
	t.Helper()

	root = newProject(t, r, "https://github.com/x/loom")
	loom = filepath.Join(root, "loom")
	write(t, loom, "skills/alpha/SKILL.md", "# alpha\n")
	write(t, loom, "knowledge/main/adapters/claude/role.md", "# claude\n")
	write(t, loom, "knowledge/main/adapters/opencode/role.md", "# opencode\n")

	manifest := readManifest(t, root)
	for _, name := range []string{"api", "bot"} {
		dir := filepath.Join(root, "repos", name)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		run(t, r, dir, "init", "-b", "main")
		run(t, r, dir, "config", "user.name", "Trama Test")
		run(t, r, dir, "config", "user.email", "trama@example.com")
		write(t, dir, "user.txt", "keep me\n")
		run(t, r, dir, "add", "user.txt")
		run(t, r, dir, "commit", "-m", "user")
		manifest.Repos = append(manifest.Repos, format.Repo{
			Name:      name,
			URL:       "https://github.com/x/" + name,
			Branch:    "main",
			Knowledge: "main",
		})
	}
	writeManifest(t, root, manifest)
	run(t, r, loom, "add", "-A")
	run(t, r, loom, "commit", "-m", "loom")
	return root, loom
}

func TestAddAgentRepoAll(t *testing.T) {
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root, loom := newAgentProject(t, r)

	result, err := ops.AddAgent(r, ops.AgentAddOptions{Root: root, Name: "claude", URLPolicy: allowFile})
	if err != nil {
		t.Fatalf("AddAgent: %v", err)
	}
	if result.Mode != "repo" || len(result.Repos) != 2 || len(result.Warnings) != 0 {
		t.Errorf("result = %+v", result)
	}

	for _, name := range []string{"api", "bot"} {
		repo := filepath.Join(root, "repos", name)
		if _, err := os.Stat(filepath.Join(repo, "CLAUDE.md")); err != nil {
			t.Errorf("%s CLAUDE.md missing: %v", name, err)
		}
		if _, err := os.Stat(filepath.Join(repo, ".claude", "skills", "alpha", "SKILL.md")); err != nil {
			t.Errorf("%s skill missing: %v", name, err)
		}
		if status := run(t, r, repo, "status", "--porcelain"); status != "" {
			t.Errorf("%s git status = %q, want clean", name, status)
		}
	}

	var st format.State
	if err := store.ReadJSON(filepath.Join(root, ".trama", "state.json"), &st); err != nil {
		t.Fatal(err)
	}
	if agent, ok := st.Agents["claude"]; !ok || agent.Mode != "repo" || agent.Repos != "all" {
		t.Errorf("state agent = %+v", st.Agents)
	}
	content := 0
	for _, entry := range st.Materialized {
		if entry.Strategy != materialize.StrategyMkdir {
			content++
		}
	}
	if content != 6 {
		t.Errorf("content entries = %d, want 6 (plus mkdir bookkeeping)", content)
	}
	if len(st.ExcludeBlocks) != 2 {
		t.Errorf("exclude blocks = %+v", st.ExcludeBlocks)
	}
	if _, err := os.Stat(filepath.Join(loom, "skills", "alpha", "SKILL.md")); err != nil {
		t.Errorf("the loom source was touched: %v", err)
	}
}

func TestAddAgentRepoList(t *testing.T) {
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root, _ := newAgentProject(t, r)

	result, err := ops.AddAgent(r, ops.AgentAddOptions{
		Root: root, Name: "claude", Repos: "api", ReposSet: true, URLPolicy: allowFile,
	})
	if err != nil {
		t.Fatalf("AddAgent: %v", err)
	}
	if len(result.Repos) != 1 || result.Repos[0] != "api" {
		t.Errorf("repos = %v", result.Repos)
	}
	if _, err := os.Stat(filepath.Join(root, "repos", "api", "CLAUDE.md")); err != nil {
		t.Errorf("api CLAUDE.md missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "repos", "bot", "CLAUDE.md")); !os.IsNotExist(err) {
		t.Error("bot was materialized with --repos api")
	}
}

func TestAddAgentProject(t *testing.T) {
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root, _ := newAgentProject(t, r)

	result, err := ops.AddAgent(r, ops.AgentAddOptions{
		Root: root, Name: "claude", Mode: "project", URLPolicy: allowFile,
	})
	if err != nil {
		t.Fatalf("AddAgent: %v", err)
	}
	if result.Mode != "project" || len(result.Repos) != 0 {
		t.Errorf("result = %+v", result)
	}
	if _, err := os.Stat(filepath.Join(root, "CLAUDE.md")); err != nil {
		t.Errorf("project CLAUDE.md missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, ".claude", "skills", "alpha", "SKILL.md")); err != nil {
		t.Errorf("project skill missing: %v", err)
	}

	var st format.State
	if err := store.ReadJSON(filepath.Join(root, ".trama", "state.json"), &st); err != nil {
		t.Fatal(err)
	}
	if agent := st.Agents["claude"]; agent.Mode != "project" || agent.Repos != "" {
		t.Errorf("state agent = %+v", agent)
	}
	if len(st.ExcludeBlocks) != 0 {
		t.Errorf("project mode wrote exclude blocks: %+v", st.ExcludeBlocks)
	}

	_, err = ops.AddAgent(r, ops.AgentAddOptions{
		Root: root, Name: "opencode", Mode: "project", Repos: "all", ReposSet: true, URLPolicy: allowFile,
	})
	requireFailure(t, err, failure.CodeCLIInvalidValue, "error.cli.invalid_value")
}

func TestAddAgentErrors(t *testing.T) {
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root, _ := newAgentProject(t, r)

	_, err := ops.AddAgent(r, ops.AgentAddOptions{Root: root, Name: "bogus", URLPolicy: allowFile})
	requireFailure(t, err, failure.CodeAgentUnknown, "error.agent.unknown")

	_, err = ops.AddAgent(r, ops.AgentAddOptions{Root: root, Name: "claude", Repos: "nope", ReposSet: true, URLPolicy: allowFile})
	requireFailure(t, err, failure.CodeRepoNotFound, "error.repo.not_found")

	if _, err := ops.RemoveAgent(r, root, "opencode"); !failure.Is(err, failure.CodeAgentNotActive) {
		t.Errorf("RemoveAgent(inactive) = %v, want E_AGENT_NOT_ACTIVE", err)
	}

	if _, err := ops.AddAgent(r, ops.AgentAddOptions{Root: root, Name: "claude", URLPolicy: allowFile}); err != nil {
		t.Fatalf("first AddAgent: %v", err)
	}
	_, err = ops.AddAgent(r, ops.AgentAddOptions{Root: root, Name: "claude", URLPolicy: allowFile})
	requireFailure(t, err, failure.CodeAgentActive, "error.agent.active")

	// Undeclared: rewrite knowledge.json without opencode.
	knowledgePath := filepath.Join(root, "loom", "knowledge", "main", "knowledge.json")
	var knowledge format.Knowledge
	if err := store.ReadJSON(knowledgePath, &knowledge); err != nil {
		t.Fatal(err)
	}
	knowledge.Agents = []string{"claude"}
	if err := store.WriteJSON(knowledgePath, knowledge); err != nil {
		t.Fatal(err)
	}
	_, err = ops.AddAgent(r, ops.AgentAddOptions{Root: root, Name: "opencode", URLPolicy: allowFile})
	requireFailure(t, err, failure.CodeAgentNotDeclared, "error.agent.not_declared")
}

func TestAddAgentMissingClone(t *testing.T) {
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root, _ := newAgentProject(t, r)
	if err := os.RemoveAll(filepath.Join(root, "repos", "api")); err != nil {
		t.Fatal(err)
	}

	_, err := ops.AddAgent(r, ops.AgentAddOptions{
		Root: root, Name: "claude", Repos: "api", ReposSet: true, URLPolicy: allowFile,
	})
	requireFailure(t, err, failure.CodeRepoMissingClones, "error.repo.missing_clones")
}

func TestAddAgentSkillMissing(t *testing.T) {
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root, _ := newAgentProject(t, r)

	knowledgePath := filepath.Join(root, "loom", "knowledge", "main", "knowledge.json")
	var knowledge format.Knowledge
	if err := store.ReadJSON(knowledgePath, &knowledge); err != nil {
		t.Fatal(err)
	}
	knowledge.Skills = []string{"ghost"}
	if err := store.WriteJSON(knowledgePath, knowledge); err != nil {
		t.Fatal(err)
	}

	_, err := ops.AddAgent(r, ops.AgentAddOptions{Root: root, Name: "claude", URLPolicy: allowFile})
	requireFailure(t, err, failure.CodeSkillMissing, "error.skill.missing")
}

func TestRemoveAgent(t *testing.T) {
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root, _ := newAgentProject(t, r)

	if _, err := ops.AddAgent(r, ops.AgentAddOptions{Root: root, Name: "claude", URLPolicy: allowFile}); err != nil {
		t.Fatalf("AddAgent: %v", err)
	}
	result, err := ops.RemoveAgent(r, root, "claude")
	if err != nil {
		t.Fatalf("RemoveAgent: %v", err)
	}
	if result.Name != "claude" || len(result.Warnings) != 0 {
		t.Errorf("result = %+v", result)
	}

	for _, name := range []string{"api", "bot"} {
		repo := filepath.Join(root, "repos", name)
		if _, err := os.Stat(filepath.Join(repo, "CLAUDE.md")); !os.IsNotExist(err) {
			t.Errorf("%s CLAUDE.md still exists", name)
		}
		if _, err := os.Stat(filepath.Join(repo, ".claude")); !os.IsNotExist(err) {
			t.Errorf("%s .claude still exists", name)
		}
		if _, err := os.Stat(filepath.Join(repo, "user.txt")); err != nil {
			t.Errorf("%s user file was touched: %v", name, err)
		}
		if status := run(t, r, repo, "status", "--porcelain"); status != "" {
			t.Errorf("%s git status = %q, want clean", name, status)
		}
	}

	var st format.State
	if err := store.ReadJSON(filepath.Join(root, ".trama", "state.json"), &st); err != nil {
		t.Fatal(err)
	}
	if len(st.Agents) != 0 || len(st.Materialized) != 0 || len(st.ExcludeBlocks) != 0 {
		t.Errorf("state not clean: %+v", st)
	}
}

func TestRemoveAgentKeepsPreexistingEmptyDir(t *testing.T) {
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root, _ := newAgentProject(t, r)
	preexisting := filepath.Join(root, "repos", "api", ".claude")
	if err := os.MkdirAll(preexisting, 0o755); err != nil {
		t.Fatal(err)
	}

	if _, err := ops.AddAgent(r, ops.AgentAddOptions{Root: root, Name: "claude", URLPolicy: allowFile}); err != nil {
		t.Fatalf("AddAgent: %v", err)
	}
	st := readState(t, root)
	for _, target := range []string{"repos/api/.claude", "repos/bot/.claude"} {
		found := false
		for _, entry := range st.Materialized {
			if entry.Target == target {
				found = true
			}
		}
		want := target == "repos/bot/.claude"
		if found != want {
			t.Errorf("mkdir entry %q present = %t, want %t", target, found, want)
		}
	}
	for _, entry := range st.Materialized {
		if entry.Target == "repos/api/.claude/skills" && entry.Strategy != materialize.StrategyMkdir {
			t.Errorf("skills entry = %+v", entry)
		}
	}

	if _, err := ops.RemoveAgent(r, root, "claude"); err != nil {
		t.Fatalf("RemoveAgent: %v", err)
	}
	info, err := os.Stat(preexisting)
	if err != nil || !info.IsDir() {
		t.Errorf("a pre-existing empty .claude was deleted: %v", err)
	}
	entries, err := os.ReadDir(preexisting)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Errorf("the pre-existing .claude is not empty: %v", entries)
	}
	if _, err := os.Stat(filepath.Join(preexisting, "skills")); !os.IsNotExist(err) {
		t.Error("the created .claude/skills was not removed")
	}
	if _, err := os.Stat(filepath.Join(root, "repos", "bot", ".claude")); !os.IsNotExist(err) {
		t.Error("a created .claude was not removed")
	}
	for _, entry := range readState(t, root).Materialized {
		if strings.Contains(entry.Target, ".claude") {
			t.Errorf("state still has %+v", entry)
		}
	}
}

func TestListAgents(t *testing.T) {
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root, _ := newAgentProject(t, r)

	agents, err := ops.ListAgents(root)
	if err != nil {
		t.Fatalf("ListAgents: %v", err)
	}
	if len(agents) != 2 || agents[0].Name != "claude" || agents[0].Active || agents[1].Name != "opencode" {
		t.Fatalf("agents = %+v", agents)
	}
	if !agents[0].Declared || agents[0].Mode != "" {
		t.Errorf("claude = %+v", agents[0])
	}

	if _, err := ops.AddAgent(r, ops.AgentAddOptions{Root: root, Name: "claude", URLPolicy: allowFile}); err != nil {
		t.Fatal(err)
	}
	agents, err = ops.ListAgents(root)
	if err != nil {
		t.Fatal(err)
	}
	if !agents[0].Active || agents[0].Mode != "repo" || agents[0].Repos != "all" {
		t.Errorf("claude after add = %+v", agents[0])
	}
	if agents[1].Active {
		t.Errorf("opencode = %+v", agents[1])
	}
}
