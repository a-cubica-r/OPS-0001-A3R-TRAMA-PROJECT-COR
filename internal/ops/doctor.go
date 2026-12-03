package ops

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/driver"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/failure"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/format"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/gitx"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/guard"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/linkfs"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/materialize"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/mcp"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/migrate"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/urlnorm"
)

// Doctor finding codes.
const (
	DoctorRepoMissing       = "repo.missing"
	DoctorPointerMissing    = "pointer.missing"
	DoctorPointerForeign    = "pointer.foreign"
	DoctorPointerInvalid    = "pointer.invalid"
	DoctorTargetTracked     = "target.tracked"
	DoctorTargetUnexpected  = "target.unexpected"
	DoctorMigrationPending  = "migration.pending"
	DoctorDuplicateSkills   = "skills.duplicate"
	DoctorBuiltinOverridden = "builtin.overridden"
)

// DoctorOptions are the inputs of project :doctor.
type DoctorOptions struct {
	Root       string
	ConfigPath string
	URLPolicy  urlnorm.Policy
	Probe      func(driver.Probe) (string, error)
	// EnvPresent checks only presence; the value is never read into output.
	EnvPresent func(string) bool
	// EnvValue reads a value in memory to look for characters OpenCode may not
	// expand. It is only used by the W_MCP_VAR_CHARS check; the value is never
	// printed, stored or logged. Nil disables the check.
	EnvValue func(string) (string, bool)
	LookPath func(string) (string, error)
	GOOS     string
}

// DoctorFinding is one non-blocking diagnostic.
type DoctorFinding struct {
	Code   string
	Params map[string]string
}

// DoctorVersion is the version status of one active agent.
type DoctorVersion struct {
	Name   string
	Found  string
	Status string // ok, newer, older or unknown
}

// DoctorBuiltin is one embedded command and its state.
type DoctorBuiltin struct {
	Name       string
	Version    string
	Disabled   bool
	Overridden bool
}

// DoctorReport is the result of project :doctor.
type DoctorReport struct {
	LinkDir  bool
	LinkFile bool
	Versions []DoctorVersion
	Builtins []DoctorBuiltin
	Findings []DoctorFinding
}

// DefaultProbe runs the driver's version command without a shell, with a 10 s
// timeout.
func DefaultProbe(probe driver.Probe) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	out, err := exec.CommandContext(ctx, probe.Exe, probe.Args...).Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

// Doctor checks links, pointers, agent versions, agent files and migrations.
func Doctor(r gitx.Runner, opts DoctorOptions) (DoctorReport, error) {
	root, err := absoluteRoot(opts.Root)
	if err != nil {
		return DoctorReport{}, err
	}
	st, err := loadState(root)
	if err != nil {
		return DoctorReport{}, err
	}
	manifest, err := readLoom(filepath.Join(root, "loom"), opts.URLPolicy)
	if err != nil {
		return DoctorReport{}, err
	}

	dirLink, fileLink := linkfs.Capabilities(filepath.Join(root, ".trama"))
	report := DoctorReport{LinkDir: dirLink, LinkFile: fileLink}

	loomURL, _ := loomRemote(r, filepath.Join(root, "loom"))
	report.Findings = append(report.Findings, pointerFindings(r, root, manifest, loomURL, opts.URLPolicy)...)

	probe := opts.Probe
	if probe == nil {
		probe = DefaultProbe
	}
	for _, name := range sortedAgentNames(st) {
		found, status := "unknown", "unknown"
		if d, ok := driver.Lookup(name); ok {
			if output, err := probe(d.Version); err == nil {
				found, status = classifyVersion(output, d.Version.Tested)
			}
		}
		report.Versions = append(report.Versions, DoctorVersion{Name: name, Found: found, Status: status})
	}

	report.Findings = append(report.Findings, agentFileFindings(r, root, st, manifest)...)
	report.Findings = append(report.Findings, mcpDoctorFindings(root, st, manifest, opts)...)

	if builtins, err := ListBuiltins(root); err == nil {
		for _, item := range builtins {
			report.Builtins = append(report.Builtins, DoctorBuiltin{
				Name: item.Name, Version: item.Version, Disabled: item.Disabled, Overridden: item.Overridden,
			})
			if item.Overridden {
				report.Findings = append(report.Findings, DoctorFinding{Code: DoctorBuiltinOverridden,
					Params: map[string]string{"name": item.Name, "version": item.Version}})
			}
		}
	}

	files, err := migrate.Default().Pending(root, opts.ConfigPath)
	if err != nil {
		return DoctorReport{}, err
	}
	for _, file := range files {
		switch file.Status {
		case migrate.Newer:
			if file.Kind == migrate.KindConfig {
				continue // the global config is ignored, never blocking
			}
			return DoctorReport{}, failure.New(failure.CodeFormatNewer, "error.format.newer", map[string]string{
				"file":      file.Path,
				"found":     strconv.Itoa(file.Found),
				"supported": strconv.Itoa(file.Supported),
			})
		case migrate.NeedsMigration:
			report.Findings = append(report.Findings, DoctorFinding{Code: DoctorMigrationPending, Params: map[string]string{
				"kind":      file.Kind,
				"path":      file.Path,
				"found":     strconv.Itoa(file.Found),
				"supported": strconv.Itoa(file.Supported),
			}})
		}
	}

	if _, claude := st.Agents["claude"]; claude {
		if _, opencode := st.Agents["opencode"]; opencode {
			report.Findings = append(report.Findings, DoctorFinding{Code: DoctorDuplicateSkills})
		}
	}
	sort.SliceStable(report.Findings, func(i, j int) bool {
		if report.Findings[i].Code != report.Findings[j].Code {
			return report.Findings[i].Code < report.Findings[j].Code
		}
		return report.Findings[i].Params["path"] < report.Findings[j].Params["path"]
	})
	return report, nil
}

func pointerFindings(r gitx.Runner, root string, manifest format.Manifest, loomURL string, policy urlnorm.Policy) []DoctorFinding {
	var findings []DoctorFinding
	for _, repo := range manifest.Repos {
		dir := filepath.Join(root, "repos", repo.Name)
		if info, err := os.Stat(dir); err != nil || !info.IsDir() {
			findings = append(findings, DoctorFinding{Code: DoctorRepoMissing, Params: map[string]string{"repo": repo.Name}})
			continue
		}
		pointer, err := readRepoPointer(filepath.Join(dir, ".trama-loomref.json"), policy)
		if err != nil {
			code := DoctorPointerInvalid
			if failure.Is(err, failure.CodePointerMissing) {
				code = DoctorPointerMissing
			}
			findings = append(findings, DoctorFinding{Code: code, Params: map[string]string{"repo": repo.Name}})
			continue
		}
		if loomURL == "" || !sameURL(pointer.Loom, loomURL, policy) {
			findings = append(findings, DoctorFinding{Code: DoctorPointerForeign, Params: map[string]string{
				"repo": repo.Name,
				"loom": pointer.Loom,
			}})
		}
	}
	return findings
}

func agentFileFindings(r gitx.Runner, root string, st format.State, manifest format.Manifest) []DoctorFinding {
	var findings []DoctorFinding
	for _, repo := range manifest.Repos {
		dir := filepath.Join(root, "repos", repo.Name)
		if info, err := os.Stat(dir); err != nil || !info.IsDir() {
			continue
		}
		g := guard.New(r, dir)
		for name, state := range st.Agents {
			if state.Mode != "repo" || !agentCoversRepo(state.Repos, repo.Name) {
				continue
			}
			d, ok := driver.Lookup(name)
			if !ok {
				continue
			}
			for _, target := range []string{
				d.Targets["repo"][driver.Instructions],
				d.Targets["repo"][driver.Skills],
			} {
				findings = append(findings, inspectTarget(g, root, st, repo.Name, target)...)
			}
		}
	}
	return findings
}

// inspectTarget reports files under target that Trama does not own.
func inspectTarget(g *guard.Guard, root string, st format.State, repo, target string) []DoctorFinding {
	if target == "" {
		return nil
	}
	rel := "repos/" + repo + "/" + target
	abs := filepath.Join(root, filepath.FromSlash(rel))
	info, err := os.Lstat(abs)
	if err != nil {
		return nil
	}

	var paths []string
	if info.IsDir() {
		entries, err := os.ReadDir(abs)
		if err != nil {
			return nil
		}
		for _, entry := range entries {
			paths = append(paths, rel+"/"+entry.Name())
		}
	} else {
		paths = append(paths, rel)
	}

	var findings []DoctorFinding
	for _, path := range paths {
		if ownedByState(st, path) {
			continue
		}
		code := DoctorTargetUnexpected
		if g.Tracked(strings.TrimPrefix(path, "repos/"+repo+"/")) {
			code = DoctorTargetTracked
		}
		findings = append(findings, DoctorFinding{Code: code, Params: map[string]string{
			"repo": repo,
			"path": path,
		}})
	}
	return findings
}

func ownedByState(st format.State, target string) bool {
	for _, entry := range st.Materialized {
		if entry.Strategy == materialize.StrategyMkdir {
			if entry.Target == target {
				return true
			}
			continue
		}
		if entry.Target == target ||
			strings.HasPrefix(entry.Target, target+"/") ||
			strings.HasPrefix(target, entry.Target+"/") {
			return true
		}
	}
	return false
}

func agentCoversRepo(repos, name string) bool {
	if repos == "" || repos == "all" {
		return true
	}
	for _, repo := range strings.Split(repos, ",") {
		if repo == name {
			return true
		}
	}
	return false
}

func sameURL(a, b string, policy urlnorm.Policy) bool {
	na, errA := urlnorm.NormalizeWith(a, policy)
	nb, errB := urlnorm.NormalizeWith(b, policy)
	return errA == nil && errB == nil && na == nb
}

var versionPattern = regexp.MustCompile(`\d+(?:\.\d+){1,2}`)

// classifyVersion compares the version in output with the tested one.
func classifyVersion(output, tested string) (found, status string) {
	found = versionPattern.FindString(output)
	if found == "" {
		return "", "unknown"
	}
	switch compareVersion(found, tested) {
	case 0:
		return found, "ok"
	case 1:
		return found, "newer"
	default:
		return found, "older"
	}
}

func compareVersion(a, b string) int {
	pa := versionParts(a)
	pb := versionParts(b)
	for i := 0; i < 3; i++ {
		if pa[i] < pb[i] {
			return -1
		}
		if pa[i] > pb[i] {
			return 1
		}
	}
	return 0
}

func versionParts(version string) [3]int {
	var parts [3]int
	for i, part := range strings.Split(version, ".") {
		if i >= 3 {
			break
		}
		parts[i], _ = strconv.Atoi(part)
	}
	return parts
}

// mcpDoctorFindings checks the presence of every referenced variable and of the
// local executable. It never reads a value and never runs a command.
func mcpDoctorFindings(root string, st format.State, manifest format.Manifest, opts DoctorOptions) []DoctorFinding {
	_, warnings, err := loadMCP(root)
	if err != nil {
		return nil
	}
	var findings []DoctorFinding
	for _, warning := range warnings {
		findings = append(findings, DoctorFinding{Code: warning.Code, Params: warning.Params})
	}

	copyState := st
	agents := mcpAgentList(root, st, opts.URLPolicy)
	plan, _, err := buildMCPPlan(root, &copyState, manifest, agents, MCPOptions{GOOS: opts.GOOS})
	if err != nil {
		return findings
	}
	seen := map[string]bool{}
	var selected []mcp.Definition
	for _, def := range plan.Project {
		if !seen[def.Name] {
			seen[def.Name] = true
			selected = append(selected, def)
		}
	}
	for _, defs := range plan.ByRepo {
		for _, def := range defs {
			if !seen[def.Name] {
				seen[def.Name] = true
				selected = append(selected, def)
			}
		}
	}
	sort.Slice(selected, func(i, j int) bool { return selected[i].Name < selected[j].Name })

	present := opts.EnvPresent
	if present == nil {
		present = func(name string) bool {
			_, ok := os.LookupEnv(name)
			return ok
		}
	}
	find := opts.LookPath
	if find == nil {
		find = exec.LookPath
	}
	mcpFinding := false
	for _, def := range selected {
		for _, variable := range def.References() {
			if !present(variable) {
				mcpFinding = true
				findings = append(findings, DoctorFinding{Code: WMCPVarMissing,
					Params: map[string]string{"name": def.Name, "var": variable}})
				continue
			}
			if opts.EnvValue != nil && openCodeReaches(agents, manifest, def) {
				if value, ok := opts.EnvValue(variable); ok && hasVariableChars(value) {
					findings = append(findings, DoctorFinding{Code: WMCPVarChars,
						Params: map[string]string{"name": def.Name, "var": variable}})
				}
			}
		}
		if def.Type == mcp.TypeLocal {
			if _, err := find(def.Command); err != nil {
				mcpFinding = true
				findings = append(findings, DoctorFinding{Code: WMCPExeMissing,
					Params: map[string]string{"name": def.Name, "command": def.Command}})
			}
		}
	}
	goos := opts.GOOS
	if goos == "" {
		goos = runtime.GOOS
	}
	if mcpFinding && goos == "windows" {
		findings = append(findings, DoctorFinding{Code: DoctorMCPRestart})
	}
	return findings
}

// openCodeReaches reports whether an active OpenCode agent receives def.
func openCodeReaches(agents []mcpAgent, manifest format.Manifest, def mcp.Definition) bool {
	known := make(map[string]bool, len(manifest.Repos))
	for _, repo := range manifest.Repos {
		known[repo.Name] = true
	}
	for _, agent := range agents {
		if agent.Name != "opencode" {
			continue
		}
		if agent.Mode == "project" {
			if def.AppliesToAny(known) {
				return true
			}
			continue
		}
		for _, repo := range agent.Repos {
			if def.AppliesTo(repo) {
				return true
			}
		}
	}
	return false
}

// hasVariableChars reports the characters that OpenCode may not expand inside
// {env:NAME}. The value is examined and discarded; its length is never used.
func hasVariableChars(value string) bool {
	return strings.ContainsAny(value, "$ {}%")
}
