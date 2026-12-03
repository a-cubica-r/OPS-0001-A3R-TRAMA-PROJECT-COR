package ops

import (
	"context"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/driver"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/format"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/gitx"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/linkfs"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/materialize"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/urlnorm"
)

// ProjectLinkOptions are the inputs of project :link.
type ProjectLinkOptions struct {
	Root        string
	Missing     string
	Interactive bool
	Confirm     func([]string) (bool, error)
	MCP         MCPOptions
	URLPolicy   urlnorm.Policy
	// SkipMissing is used by loom :pull: repos without a clone are reported in
	// NewRepos instead of aborting or being cloned.
	SkipMissing bool
	// TolerateMissingRepos drops agent repo selections that no longer exist in
	// the manifest, so a pull after an upstream removal still links the rest.
	TolerateMissingRepos bool
}

// ProjectLinkResult reports one re-materialization of every active agent.
type ProjectLinkResult struct {
	Agents   int
	Entries  int
	Warnings []materialize.Warning
	NewRepos []string
}

// ProjectUnlinkResult reports the undo of every active agent.
type ProjectUnlinkResult struct {
	Agents   int
	Warnings []materialize.Warning
}

// StatusRepo is one repository line of project :status.
type StatusRepo struct {
	Name    string
	Present bool
}

// StatusAgent summarizes the materializations of one active agent.
type StatusAgent struct {
	Name    string
	OK      int
	Missing int
	Edited  int
	Broken  int
}

// ProjectStatus is the offline picture returned by project :status.
type ProjectStatus struct {
	Branch string
	Dirty  bool
	Repos  []StatusRepo
	Agents []StatusAgent
}

// LinkProject re-materializes every active agent. It is idempotent.
func LinkProject(r gitx.Runner, opts ProjectLinkOptions) (ProjectLinkResult, error) {
	root, err := absoluteRoot(opts.Root)
	if err != nil {
		return ProjectLinkResult{}, err
	}
	st, err := loadState(root)
	if err != nil {
		return ProjectLinkResult{}, err
	}
	knowledge, err := loadKnowledge(root)
	if err != nil {
		return ProjectLinkResult{}, err
	}

	m := materialize.New(root, filepath.Join(root, "loom"), r)
	if len(st.BuiltinsDisabled) > 0 {
		m.BuiltinsDisabled = make(map[string]bool, len(st.BuiltinsDisabled))
		for _, name := range st.BuiltinsDisabled {
			m.BuiltinsDisabled[name] = true
		}
	}
	names := sortedAgentNames(st)

	type agentPlan struct {
		name    string
		driver  driver.Driver
		mode    string
		repos   []string
		agent   mcpAgent
		entries []materialize.Entry
	}
	plans := make([]agentPlan, 0, len(names))
	var required []string
	for _, name := range names {
		state := st.Agents[name]
		d, ok := driver.Lookup(name)
		if !ok {
			return ProjectLinkResult{}, agentUnknown(name)
		}
		plan := agentPlan{name: name, driver: d, mode: state.Mode}
		if state.Mode != "project" {
			var repos []string
			var err error
			if opts.TolerateMissingRepos {
				repos, err = resolveAgentReposTolerant(root, state.Repos, opts.URLPolicy)
			} else {
				_, repos, err = resolveAgentRepos(root, "repo", state.Repos, true, opts.URLPolicy)
			}
			if err != nil {
				return ProjectLinkResult{}, err
			}
			plan.repos = repos
			required = append(required, repos...)
		}
		plan.agent = mcpAgent{Name: name, Mode: state.Mode, Repos: plan.repos}
		plans = append(plans, plan)
	}
	manifest, err := readLoom(filepath.Join(root, "loom"), opts.URLPolicy)
	if err != nil {
		return ProjectLinkResult{}, err
	}
	mcpAgents := make([]mcpAgent, 0, len(plans))
	for _, plan := range plans {
		mcpAgents = append(mcpAgents, plan.agent)
	}
	mcpPlan, mcpWarnings, err := buildMCPPlan(root, &st, manifest, mcpAgents, opts.MCP)
	if err != nil {
		return ProjectLinkResult{}, err
	}

	var newRepos []string
	if opts.SkipMissing {
		absent := missingRepos(root, required)
		if len(absent) > 0 {
			newRepos = absent
			skip := make(map[string]bool, len(absent))
			for _, name := range absent {
				skip[name] = true
			}
			required = keepRepos(required, skip)
			for i := range plans {
				plans[i].repos = keepRepos(plans[i].repos, skip)
			}
		}
	} else if err := ensureClones(r, root, required, opts.Missing, opts.Interactive, opts.Confirm, opts.URLPolicy); err != nil {
		return ProjectLinkResult{}, err
	}

	var planWarnings []materialize.Warning
	planWarnings = append(planWarnings, mcpWarnings...)
	for i := range plans {
		var entries []materialize.Entry
		var plannedWarnings []materialize.Warning
		if plans[i].mode == "project" {
			entries, plannedWarnings, err = m.PlanWithMCP(plans[i].driver, "project", ".", knowledge,
				mcpPlan.selection(plans[i].agent, "", opts.MCP))
		} else {
			for _, repo := range plans[i].repos {
				planned, warnings, err := m.PlanWithMCP(plans[i].driver, "repo", "repos/"+repo, knowledge,
					mcpPlan.selection(plans[i].agent, repo, opts.MCP))
				if err != nil {
					return ProjectLinkResult{}, err
				}
				entries = append(entries, planned...)
				plannedWarnings = append(plannedWarnings, warnings...)
			}
		}
		if err != nil {
			return ProjectLinkResult{}, err
		}
		plans[i].entries = entries
		planWarnings = append(planWarnings, plannedWarnings...)
	}

	var warnings []materialize.Warning
	warnings = append(warnings, planWarnings...)
	for _, plan := range plans {
		got, err := m.Apply(plan.name, plan.entries, &st)
		warnings = append(warnings, got...)
		if err != nil {
			return ProjectLinkResult{Agents: len(names), Warnings: warnings}, err
		}
		keep := make(map[string]bool, len(plan.entries))
		for _, entry := range plan.entries {
			keep[entry.Target] = true
		}
		undoWarnings, err := m.Prune(plan.name, keep, &st)
		warnings = append(warnings, undoWarnings...)
		if err != nil {
			return ProjectLinkResult{Agents: len(names), Warnings: warnings}, err
		}
	}
	if err := saveState(root, st); err != nil {
		return ProjectLinkResult{}, err
	}
	entries := 0
	for _, entry := range st.Materialized {
		if entry.Strategy != materialize.StrategyMkdir {
			entries++
		}
	}
	return ProjectLinkResult{Agents: len(names), Entries: entries, Warnings: warnings, NewRepos: newRepos}, nil
}

// keepRepos returns repos without the skipped names, preserving order and
// removing duplicates.
func keepRepos(repos []string, skip map[string]bool) []string {
	kept := make([]string, 0, len(repos))
	seen := map[string]bool{}
	for _, name := range repos {
		if skip[name] || seen[name] {
			continue
		}
		seen[name] = true
		kept = append(kept, name)
	}
	return kept
}

// resolveAgentReposTolerant is resolveAgentRepos for loom :pull: selections that
// no longer exist in the manifest are dropped instead of failing.
func resolveAgentReposTolerant(root, repos string, policy urlnorm.Policy) ([]string, error) {
	manifest, err := readLoom(filepath.Join(root, "loom"), policy)
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(manifest.Repos))
	for _, repo := range manifest.Repos {
		names = append(names, repo.Name)
	}
	if repos == "" || repos == "all" {
		return names, nil
	}

	existing := make(map[string]bool, len(names))
	for _, name := range names {
		existing[name] = true
	}
	var selected []string
	seen := map[string]bool{}
	for _, part := range strings.Split(repos, ",") {
		name := strings.TrimSpace(part)
		if !format.SafeName(name) || seen[name] || !existing[name] {
			continue
		}
		seen[name] = true
		selected = append(selected, name)
	}
	return selected, nil
}

// UnlinkProject undoes every materialization and keeps state.agents.
func UnlinkProject(r gitx.Runner, root string) (ProjectUnlinkResult, error) {
	dir, err := absoluteRoot(root)
	if err != nil {
		return ProjectUnlinkResult{}, err
	}
	st, err := loadState(dir)
	if err != nil {
		return ProjectUnlinkResult{}, err
	}

	m := materialize.New(dir, filepath.Join(dir, "loom"), r)
	names := sortedAgentNames(st)
	var warnings []materialize.Warning
	for _, name := range names {
		got, err := m.Undo(name, &st)
		warnings = append(warnings, got...)
		if err != nil {
			return ProjectUnlinkResult{Agents: len(names), Warnings: warnings}, err
		}
	}
	if err := saveState(dir, st); err != nil {
		return ProjectUnlinkResult{}, err
	}
	return ProjectUnlinkResult{Agents: len(names), Warnings: warnings}, nil
}

// StatusProject reports the loom, the repos and every materialized entry.
func StatusProject(r gitx.Runner, root string, policy urlnorm.Policy) (ProjectStatus, error) {
	dir, err := absoluteRoot(root)
	if err != nil {
		return ProjectStatus{}, err
	}
	st, err := loadState(dir)
	if err != nil {
		return ProjectStatus{}, err
	}
	manifest, err := readLoom(filepath.Join(dir, "loom"), policy)
	if err != nil {
		return ProjectStatus{}, err
	}

	status := ProjectStatus{}
	loom := filepath.Join(dir, "loom")
	if res, err := r.Run(context.Background(), loom, gitx.Opts{}, "symbolic-ref", "--short", "HEAD"); err == nil {
		status.Branch = strings.TrimSpace(res.Stdout)
	}
	if res, err := r.Run(context.Background(), loom, gitx.Opts{}, "status", "--porcelain"); err == nil {
		status.Dirty = strings.TrimSpace(res.Stdout) != ""
	}

	for _, repo := range manifest.Repos {
		info, err := os.Stat(filepath.Join(dir, "repos", repo.Name))
		status.Repos = append(status.Repos, StatusRepo{
			Name:    repo.Name,
			Present: err == nil && info.IsDir(),
		})
	}

	for _, name := range sortedAgentNames(st) {
		summary := StatusAgent{Name: name}
		for _, entry := range st.Materialized {
			if entry.Agent != name || entry.Strategy == materialize.StrategyMkdir {
				continue
			}
			ok, missing, edited, broken := entryStatus(dir, entry)
			switch {
			case missing:
				summary.Missing++
			case broken:
				summary.Broken++
			case edited:
				summary.Edited++
			case ok:
				summary.OK++
			}
		}
		status.Agents = append(status.Agents, summary)
	}
	return status, nil
}

func planEntries(m *materialize.Manager, d driver.Driver, mode string, repos []string, knowledge format.Knowledge) ([]materialize.Entry, []materialize.Warning, error) {
	if mode == "project" {
		return m.Plan(d, "project", ".", knowledge)
	}
	var entries []materialize.Entry
	var warnings []materialize.Warning
	for _, name := range repos {
		planned, plannedWarnings, err := m.Plan(d, "repo", "repos/"+name, knowledge)
		if err != nil {
			return nil, warnings, err
		}
		entries = append(entries, planned...)
		warnings = append(warnings, plannedWarnings...)
	}
	return entries, warnings, nil
}

// entryStatus classifies one materialized entry: ok, missing, edited or a
// broken link.
func entryStatus(root string, entry format.Materialized) (ok, missing, edited, broken bool) {
	abs := filepath.Join(root, filepath.FromSlash(entry.Target))
	info, err := os.Lstat(abs)
	if err != nil {
		if os.IsNotExist(err) {
			return false, true, false, false
		}
		return false, false, true, false
	}

	if linkfs.Strategy(entry.Strategy) == linkfs.Link {
		if !linkfs.IsLink(info) {
			return false, false, true, false
		}
		target, err := linkfs.LinkTarget(abs)
		if err != nil {
			return false, false, true, false
		}
		if _, err := os.Stat(target); err != nil {
			return false, false, false, true
		}
		return true, false, false, false
	}

	hash, err := linkfs.HashTree(abs)
	if err != nil || hash != entry.Hash {
		return false, false, true, false
	}
	return true, false, false, false
}

func sortedAgentNames(st format.State) []string {
	names := make([]string, 0, len(st.Agents))
	for name := range st.Agents {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}
