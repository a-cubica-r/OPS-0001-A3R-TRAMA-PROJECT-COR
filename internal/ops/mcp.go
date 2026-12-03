package ops

import (
	"os"
	"path"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/driver"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/failure"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/format"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/gitx"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/materialize"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/mcp"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/urlnorm"
)

// MCP warning and doctor finding codes of SPEC §17.
const (
	WMCPInvalid        = "W_MCP_INVALID"
	WMCPUntrusted      = "W_MCP_UNTRUSTED"
	WMCPUnknownRepo    = "W_MCP_UNKNOWN_REPO"
	WMCPVarMissing     = "W_MCP_VAR_MISSING"
	WMCPVarChars       = "W_MCP_VAR_CHARS"
	WMCPRepoReferenced = "W_MCP_REPO_REFERENCED"
	WMCPExeMissing     = "W_MCP_EXE_MISSING"
	DoctorMCPInvalid   = "mcp.invalid"
	DoctorMCPRestart   = "mcp.restart"
)

// MCPOptions are the decisions the caller injects: the trust prompt, the
// OpenCode layout detection and the Windows command resolution.
type MCPOptions struct {
	Confirm       mcp.Confirmer
	OpenCodeMajor int
	GOOS          string
	LookPath      func(string) (string, error)
}

type mcpAgent struct {
	Name  string
	Mode  string
	Repos []string
}

type mcpPlan struct {
	Project []mcp.Definition
	ByRepo  map[string][]mcp.Definition
}

func (p mcpPlan) selection(agent mcpAgent, repo string, opts MCPOptions) materialize.MCPSelection {
	defs := p.Project
	if agent.Mode != "project" {
		defs = p.ByRepo[repo]
	}
	return materialize.MCPSelection{
		Definitions:   defs,
		OpenCodeMajor: opts.OpenCodeMajor,
		GOOS:          opts.GOOS,
		LookPath:      opts.LookPath,
	}
}

// loadMCP reads every canonical definition and turns invalid files into
// warnings. It never fails because one definition is invalid.
func loadMCP(root string) ([]mcp.Definition, []materialize.Warning, error) {
	dir := filepath.Join(root, "loom", "knowledge", "main", "mcp")
	defs, invalid, err := mcp.Load(dir)
	if err != nil {
		return nil, nil, err
	}
	var warnings []materialize.Warning
	for _, item := range invalid {
		warnings = append(warnings, materialize.Warning{Code: WMCPInvalid,
			Params: map[string]string{"name": item.Name, "reason": item.Reason}})
	}
	return defs, warnings, nil
}

// buildMCPPlan applies selection, personal opt-out and trust. Trust is stored
// in state before the caller saves it. A local server without an injected
// confirmer is not trusted and is reported, never materialized.
func buildMCPPlan(root string, st *format.State, manifest format.Manifest, agents []mcpAgent, opts MCPOptions) (mcpPlan, []materialize.Warning, error) {
	defs, warnings, err := loadMCP(root)
	if err != nil {
		return mcpPlan{}, warnings, err
	}
	goos := opts.GOOS
	if goos == "" {
		goos = runtime.GOOS
	}
	loomDir := filepath.Join(root, "loom")
	kept := defs[:0]
	for _, def := range defs {
		if def.AppliesToOS(goos) {
			kept = append(kept, def)
		}
	}
	defs = kept

	known := make(map[string]bool, len(manifest.Repos))
	for _, repo := range manifest.Repos {
		known[repo.Name] = true
	}
	for _, def := range defs {
		for _, repo := range def.Repos {
			if repo != "*" && !known[repo] {
				warnings = append(warnings, materialize.Warning{Code: WMCPUnknownRepo,
					Params: map[string]string{"name": def.Name, "repo": repo}})
			}
		}
	}

	disabled := make(map[string]bool, len(st.MCPDisabled))
	for _, name := range st.MCPDisabled {
		disabled[name] = true
	}

	applies := func(def mcp.Definition, agent mcpAgent) bool {
		if agent.Mode == "project" {
			return def.AppliesToAny(known)
		}
		for _, repo := range agent.Repos {
			if def.AppliesTo(repo) {
				return true
			}
		}
		return false
	}

	var untrusted []string
	for i := range defs {
		def := defs[i]
		if disabled[def.Name] || def.Type != mcp.TypeLocal {
			continue
		}
		eligible := false
		for _, agent := range agents {
			if applies(def, agent) {
				eligible = true
				break
			}
		}
		if !eligible {
			continue
		}
		hash := mcp.TrustHash(def)
		if st.MCPTrust[def.Name] == hash {
			continue
		}
		trusted := false
		if opts.Confirm != nil {
			resolved := mcp.ResolveLoom(def, loomDir)
			ok, err := opts.Confirm(mcp.TrustRequest{
				Name:    def.Name,
				Command: resolved.Command,
				Args:    append([]string(nil), resolved.Args...),
				Vars:    def.References(),
			})
			if err != nil {
				return mcpPlan{}, warnings, err
			}
			trusted = ok
		}
		if trusted {
			if st.MCPTrust == nil {
				st.MCPTrust = map[string]string{}
			}
			st.MCPTrust[def.Name] = hash
			continue
		}
		untrusted = append(untrusted, def.Name)
	}
	sort.Strings(untrusted)
	if len(untrusted) > 0 {
		warnings = append(warnings, materialize.Warning{Code: WMCPUntrusted,
			Params: map[string]string{"names": strings.Join(untrusted, ", ")}})
	}

	plan := mcpPlan{ByRepo: map[string][]mcp.Definition{}}
	for _, def := range defs {
		if disabled[def.Name] {
			continue
		}
		if def.Type == mcp.TypeLocal && st.MCPTrust[def.Name] != mcp.TrustHash(def) {
			continue
		}
		for _, repo := range manifest.Repos {
			if def.AppliesTo(repo.Name) {
				plan.ByRepo[repo.Name] = append(plan.ByRepo[repo.Name], mcp.ResolveLoom(def, loomDir))
			}
		}
		if def.AppliesToAny(known) {
			plan.Project = append(plan.Project, mcp.ResolveLoom(def, loomDir))
		}
	}
	return plan, warnings, nil
}

// mcpKeepTargets returns the .mcp.json targets the plan wants to keep, so the
// materialization can remove stale ones.
func mcpKeepTargets(entries []materialize.Entry) map[string]bool {
	keep := map[string]bool{}
	for _, entry := range entries {
		if path.Base(entry.Target) == ".mcp.json" {
			keep[entry.Target] = true
		}
	}
	return keep
}

// MCPStatus is one row of mcp :list.
type MCPStatus struct {
	Name       string
	Type       string
	OS         []string
	Repos      []string
	Target     string
	References []string
	Trusted    bool
	Disabled   bool
	Agents     []string
}

// ListMCP describes every valid definition, its personal state and the active
// agents that receive it.
func ListMCP(root string, policy urlnorm.Policy) ([]MCPStatus, []materialize.Warning, error) {
	dir, err := absoluteRoot(root)
	if err != nil {
		return nil, nil, err
	}
	st, err := loadState(dir)
	if err != nil {
		return nil, nil, err
	}
	manifest, err := readLoom(filepath.Join(dir, "loom"), policy)
	if err != nil {
		return nil, nil, err
	}
	defs, warnings, err := loadMCP(dir)
	if err != nil {
		return nil, nil, err
	}

	known := make(map[string]bool, len(manifest.Repos))
	for _, repo := range manifest.Repos {
		known[repo.Name] = true
	}
	for _, def := range defs {
		for _, repo := range def.Repos {
			if repo != "*" && !known[repo] {
				warnings = append(warnings, materialize.Warning{Code: WMCPUnknownRepo,
					Params: map[string]string{"name": def.Name, "repo": repo}})
			}
		}
	}

	disabled := map[string]bool{}
	for _, name := range st.MCPDisabled {
		disabled[name] = true
	}
	agents := mcpAgentList(dir, st, policy)

	statuses := make([]MCPStatus, 0, len(defs))
	loomDir := filepath.Join(dir, "loom")
	for _, def := range defs {
		status := MCPStatus{
			Name:       def.Name,
			Type:       def.Type,
			OS:         append([]string(nil), def.OS...),
			Repos:      append([]string(nil), def.Repos...),
			References: def.References(),
			Trusted:    def.Type != mcp.TypeLocal || st.MCPTrust[def.Name] == mcp.TrustHash(def),
			Disabled:   disabled[def.Name],
		}
		resolved := mcp.ResolveLoom(def, loomDir)
		if def.Type == mcp.TypeLocal {
			status.Target = strings.Join(append([]string{resolved.Command}, resolved.Args...), " ")
		} else {
			status.Target = def.URL
		}
		if !status.Disabled && status.Trusted {
			for _, agent := range agents {
				reaches := false
				if agent.Mode == "project" {
					reaches = def.AppliesToAny(known)
				} else {
					for _, repo := range agent.Repos {
						if def.AppliesTo(repo) {
							reaches = true
							break
						}
					}
				}
				if reaches {
					status.Agents = append(status.Agents, agent.Name)
				}
			}
		}
		statuses = append(statuses, status)
	}
	return statuses, warnings, nil
}

// mcpAgentList resolves the active agents and their repos without failing on a
// missing repo.
func mcpAgentList(root string, st format.State, policy urlnorm.Policy) []mcpAgent {
	var agents []mcpAgent
	for _, name := range sortedAgentNames(st) {
		state := st.Agents[name]
		agent := mcpAgent{Name: name, Mode: state.Mode}
		if state.Mode != "project" {
			repos, err := resolveAgentReposTolerant(root, state.Repos, policy)
			if err != nil {
				continue
			}
			agent.Repos = repos
		}
		agents = append(agents, agent)
	}
	return agents
}

// MCPStateOptions are the inputs of mcp :disable and mcp :enable.
type MCPStateOptions struct {
	Root      string
	Name      string
	Enable    bool
	MCP       MCPOptions
	URLPolicy urlnorm.Policy
}

// MCPStateResult reports the opt-out change and the re-materialization.
type MCPStateResult struct {
	Name     string
	Disabled bool
	Agents   int
	Entries  int
	Warnings []materialize.Warning
}

// SetMCPEnabled records the personal opt-out or removes it and re-materializes
// every active agent.
func SetMCPEnabled(r gitx.Runner, opts MCPStateOptions) (MCPStateResult, error) {
	root, err := absoluteRoot(opts.Root)
	if err != nil {
		return MCPStateResult{}, err
	}
	defs, _, err := loadMCP(root)
	if err != nil {
		return MCPStateResult{}, err
	}
	found := false
	for _, def := range defs {
		if def.Name == opts.Name {
			found = true
			break
		}
	}
	if !found {
		return MCPStateResult{}, mcpUnknown(opts.Name)
	}

	st, err := loadState(root)
	if err != nil {
		return MCPStateResult{}, err
	}
	disabled := make(map[string]bool, len(st.MCPDisabled))
	for _, name := range st.MCPDisabled {
		disabled[name] = true
	}
	if opts.Enable {
		delete(disabled, opts.Name)
	} else {
		disabled[opts.Name] = true
	}
	st.MCPDisabled = make([]string, 0, len(disabled))
	for name := range disabled {
		st.MCPDisabled = append(st.MCPDisabled, name)
	}
	sort.Strings(st.MCPDisabled)
	if err := saveState(root, st); err != nil {
		return MCPStateResult{}, err
	}

	linked, err := LinkProject(r, ProjectLinkOptions{
		Root:      root,
		MCP:       opts.MCP,
		URLPolicy: opts.URLPolicy,
	})
	result := MCPStateResult{Name: opts.Name, Disabled: !opts.Enable}
	if err != nil {
		result.Warnings = linked.Warnings
		return result, err
	}
	result.Agents = linked.Agents
	result.Entries = linked.Entries
	result.Warnings = linked.Warnings
	return result, nil
}

// DetectOpenCodeMajor returns the major version of the installed OpenCode (1 for
// a 1.x), or 0 when it cannot be detected. Unknown versions use the V2 layout.
func DetectOpenCodeMajor(probe func(driver.Probe) (string, error)) int {
	if probe == nil {
		return 0
	}
	d, ok := driver.Lookup("opencode")
	if !ok {
		return 0
	}
	output, err := probe(d.Version)
	if err != nil {
		return 0
	}
	found := versionPattern.FindString(output)
	if found == "" {
		return 0
	}
	major, _ := strconv.Atoi(strings.SplitN(found, ".", 2)[0])
	return major
}

// mcpUnknown returns the E_MCP_UNKNOWN failure.
func mcpUnknown(name string) *failure.Error {
	return failure.New(failure.CodeMCPUnknown, "error.mcp.unknown", map[string]string{"name": name})
}

// mcpSecretSuspects returns the changed canonical definitions that carry a
// literal value in env or headers, or literal credentials in their URL.
func mcpSecretSuspects(loom string, changes []string) ([]string, error) {
	var suspects []string
	seen := map[string]bool{}
	for _, change := range changes {
		names := []string{change}
		if old, new, ok := strings.Cut(change, " -> "); ok {
			names = []string{old, new}
		}
		for _, name := range names {
			clean := filepath.ToSlash(name)
			if seen[clean] || !strings.HasPrefix(clean, "knowledge/main/mcp/") || path.Ext(clean) != ".json" {
				continue
			}
			seen[clean] = true
			data, err := os.ReadFile(filepath.Join(loom, filepath.FromSlash(clean)))
			if err != nil {
				if os.IsNotExist(err) {
					continue
				}
				return nil, err
			}
			if mcp.HasLiteralSecret(data) {
				suspects = append(suspects, name)
			}
		}
	}
	return suspects, nil
}

// repoMCPWarnings reports the definitions that name a repo being removed.
func repoMCPWarnings(root, repo string) []Warning {
	defs, _, err := loadMCP(root)
	if err != nil {
		return nil
	}
	var warnings []Warning
	for _, def := range defs {
		for _, name := range def.Repos {
			if name == repo {
				warnings = append(warnings, Warning{Code: WMCPRepoReferenced,
					Params: map[string]string{"name": def.Name, "repo": repo}})
				break
			}
		}
	}
	return warnings
}
