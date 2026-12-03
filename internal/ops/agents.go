package ops

import (
	"path/filepath"
	"sort"
	"strings"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/driver"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/failure"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/format"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/gitx"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/materialize"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/store"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/urlnorm"
)

// AgentAddOptions are the inputs of agent :add.
type AgentAddOptions struct {
	Root        string
	Name        string
	Mode        string
	Repos       string
	ReposSet    bool
	Missing     string
	Interactive bool
	Confirm     func([]string) (bool, error)
	MCP         MCPOptions
	URLPolicy   urlnorm.Policy
}

// AgentAddResult reports the materialization of one agent.
type AgentAddResult struct {
	Name     string
	Mode     string
	Repos    []string
	Warnings []materialize.Warning
}

// AgentRemoveResult reports the removal of one agent.
type AgentRemoveResult struct {
	Name     string
	Warnings []materialize.Warning
}

// AgentStatus is one row of agent :list.
type AgentStatus struct {
	Name     string
	Declared bool
	Active   bool
	Mode     string
	Repos    string
}

// AddAgent activates a declared agent and materializes it.
func AddAgent(r gitx.Runner, opts AgentAddOptions) (AgentAddResult, error) {
	root, err := absoluteRoot(opts.Root)
	if err != nil {
		return AgentAddResult{}, err
	}
	st, err := loadState(root)
	if err != nil {
		return AgentAddResult{}, err
	}
	knowledge, err := loadKnowledge(root)
	if err != nil {
		return AgentAddResult{}, err
	}

	d, ok := driver.Lookup(opts.Name)
	if !ok {
		return AgentAddResult{}, agentUnknown(opts.Name)
	}
	if !containsString(knowledge.Agents, opts.Name) {
		return AgentAddResult{}, agentNotDeclared(opts.Name)
	}
	if _, ok := st.Agents[opts.Name]; ok {
		return AgentAddResult{}, agentActive(opts.Name)
	}

	mode := opts.Mode
	if mode == "" {
		mode = "repo"
	}
	if !containsString(d.Modes, mode) {
		return AgentAddResult{}, invalidValue("--mode", mode)
	}
	repos, names, err := resolveAgentRepos(root, mode, opts.Repos, opts.ReposSet, opts.URLPolicy)
	if err != nil {
		return AgentAddResult{}, err
	}
	if err := ensureClones(r, root, names, opts.Missing, opts.Interactive, opts.Confirm, opts.URLPolicy); err != nil {
		return AgentAddResult{}, err
	}
	manifest, err := readLoom(filepath.Join(root, "loom"), opts.URLPolicy)
	if err != nil {
		return AgentAddResult{}, err
	}
	agents := []mcpAgent{{Name: opts.Name, Mode: mode, Repos: names}}
	mcpPlan, mcpWarnings, err := buildMCPPlan(root, &st, manifest, agents, opts.MCP)
	if err != nil {
		return AgentAddResult{}, err
	}

	m := materialize.New(root, filepath.Join(root, "loom"), r)
	var entries []materialize.Entry
	var planWarnings []materialize.Warning
	if mode == "project" {
		entries, planWarnings, err = m.PlanWithMCP(d, "project", ".", knowledge, mcpPlan.selection(agents[0], "", opts.MCP))
	} else {
		for _, name := range names {
			planned, plannedWarnings, err := m.PlanWithMCP(d, "repo", "repos/"+name, knowledge, mcpPlan.selection(agents[0], name, opts.MCP))
			if err != nil {
				return AgentAddResult{}, err
			}
			entries = append(entries, planned...)
			planWarnings = append(planWarnings, plannedWarnings...)
		}
	}
	if err != nil {
		return AgentAddResult{}, err
	}
	planWarnings = append(mcpWarnings, planWarnings...)

	st.Agents[opts.Name] = format.AgentState{Mode: mode, Repos: repos}
	warnings, applyErr := m.Apply(opts.Name, entries, &st)
	warnings = append(planWarnings, warnings...)
	if applyErr == nil {
		undoWarnings, undoErr := m.UndoMCP(opts.Name, mcpKeepTargets(entries), &st)
		warnings = append(warnings, undoWarnings...)
		applyErr = undoErr
	}
	saveErr := saveState(root, st)
	if applyErr != nil {
		return AgentAddResult{Name: opts.Name, Mode: mode, Repos: names, Warnings: warnings}, applyErr
	}
	if saveErr != nil {
		return AgentAddResult{}, saveErr
	}
	return AgentAddResult{Name: opts.Name, Mode: mode, Repos: names, Warnings: warnings}, nil
}

// RemoveAgent undoes one active agent and drops it from the state.
func RemoveAgent(r gitx.Runner, root, name string) (AgentRemoveResult, error) {
	dir, err := absoluteRoot(root)
	if err != nil {
		return AgentRemoveResult{}, err
	}
	st, err := loadState(dir)
	if err != nil {
		return AgentRemoveResult{}, err
	}
	if _, ok := st.Agents[name]; !ok {
		return AgentRemoveResult{}, agentNotActive(name)
	}

	m := materialize.New(dir, filepath.Join(dir, "loom"), r)
	warnings, undoErr := m.Undo(name, &st)
	delete(st.Agents, name)
	saveErr := saveState(dir, st)
	if undoErr != nil {
		return AgentRemoveResult{Name: name, Warnings: warnings}, undoErr
	}
	if saveErr != nil {
		return AgentRemoveResult{}, saveErr
	}
	return AgentRemoveResult{Name: name, Warnings: warnings}, nil
}

// ListAgents returns declared and active agents in name order.
func ListAgents(root string) ([]AgentStatus, error) {
	dir, err := absoluteRoot(root)
	if err != nil {
		return nil, err
	}
	st, err := loadState(dir)
	if err != nil {
		return nil, err
	}
	knowledge, err := loadKnowledge(dir)
	if err != nil {
		return nil, err
	}

	names := map[string]bool{}
	for _, name := range knowledge.Agents {
		names[name] = true
	}
	for name := range st.Agents {
		names[name] = true
	}
	sorted := make([]string, 0, len(names))
	for name := range names {
		sorted = append(sorted, name)
	}
	sort.Strings(sorted)

	agents := make([]AgentStatus, 0, len(sorted))
	for _, name := range sorted {
		status := AgentStatus{Name: name, Declared: containsString(knowledge.Agents, name)}
		if state, ok := st.Agents[name]; ok {
			status.Active = true
			status.Mode = state.Mode
			status.Repos = state.Repos
			if status.Repos == "" {
				status.Repos = "-"
			}
		}
		agents = append(agents, status)
	}
	return agents, nil
}

func resolveAgentRepos(root, mode, repos string, set bool, policy urlnorm.Policy) (string, []string, error) {
	if mode == "project" {
		if set {
			return "", nil, invalidValue("--repos", repos)
		}
		return "", nil, nil
	}
	if !set || repos == "" {
		repos = "all"
	}

	manifest, err := readLoom(filepath.Join(root, "loom"), policy)
	if err != nil {
		return "", nil, err
	}
	if repos == "all" {
		names := make([]string, 0, len(manifest.Repos))
		for _, repo := range manifest.Repos {
			names = append(names, repo.Name)
		}
		return "all", names, nil
	}

	parts := strings.Split(repos, ",")
	names := make([]string, 0, len(parts))
	seen := map[string]bool{}
	for _, part := range parts {
		name := strings.TrimSpace(part)
		if !format.SafeName(name) || seen[name] {
			return "", nil, invalidValue("--repos", repos)
		}
		seen[name] = true
		names = append(names, name)
	}
	for _, name := range names {
		found := false
		for _, repo := range manifest.Repos {
			if repo.Name == name {
				found = true
				break
			}
		}
		if !found {
			return "", nil, repoNotFound(name)
		}
	}
	return strings.Join(names, ","), names, nil
}

func loadState(root string) (format.State, error) {
	var st format.State
	if err := store.ReadFormatted(filepath.Join(root, ".trama", "state.json"), format.SupportedStateFormat, &st); err != nil {
		return format.State{}, err
	}
	if err := st.Validate(); err != nil {
		return format.State{}, err
	}
	return st, nil
}

func saveState(root string, st format.State) error {
	if err := st.Validate(); err != nil {
		return err
	}
	return store.WriteJSON(filepath.Join(root, ".trama", "state.json"), st)
}

func loadKnowledge(root string) (format.Knowledge, error) {
	var knowledge format.Knowledge
	path := filepath.Join(root, "loom", "knowledge", "main", "knowledge.json")
	if err := store.ReadFormatted(path, format.SupportedKnowledgeFormat, &knowledge); err != nil {
		return format.Knowledge{}, err
	}
	if err := knowledge.Validate(); err != nil {
		return format.Knowledge{}, err
	}
	return knowledge, nil
}

func containsString(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

func agentUnknown(name string) *failure.Error {
	return failure.New(failure.CodeAgentUnknown, "error.agent.unknown", map[string]string{"agent": name})
}

func agentNotDeclared(name string) *failure.Error {
	return failure.New(failure.CodeAgentNotDeclared, "error.agent.not_declared", map[string]string{"agent": name})
}

func agentActive(name string) *failure.Error {
	return failure.New(failure.CodeAgentActive, "error.agent.active", map[string]string{"agent": name})
}

func agentNotActive(name string) *failure.Error {
	return failure.New(failure.CodeAgentNotActive, "error.agent.not_active", map[string]string{"agent": name})
}

func invalidValue(flag, value string) *failure.Error {
	return failure.New(failure.CodeCLIInvalidValue, "error.cli.invalid_value",
		map[string]string{"flag": flag, "value": value})
}
