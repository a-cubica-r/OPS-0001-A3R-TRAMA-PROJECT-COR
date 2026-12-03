// Package materialize turns a driver, a mode and the knowledge into a plan,
// applies it inside the project (through guard for code repositories) and
// undoes it from state.materialized.
package materialize

import (
	"encoding/json"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/builtin"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/canonical"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/driver"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/failure"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/format"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/gitx"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/guard"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/linkfs"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/mcp"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/store"
)

// Warning codes produced by materialization.
const (
	WTargetTracked    = "W_TARGET_TRACKED"
	WTargetExists     = "W_TARGET_EXISTS"
	WLocalEdit        = "W_LOCAL_EDIT"
	WStrategyFallback = "W_STRATEGY_FALLBACK"
	WCanonicalInvalid = "W_CANONICAL_INVALID"
)

// Skill finding/warning codes.
const (
	WSkillScripts     = "W_SKILL_SCRIPTS"
	WSkillLocalSource = "W_SKILL_LOCAL_SOURCE"
	WSkillLinkSkipped = "W_SKILL_LINK_SKIPPED"
)

// Kind values stored in state.materialized.
const (
	FileKind = "file"
	DirKind  = "dir"
)

// StrategyMkdir marks a parent folder created by Trama and recorded so Undo can
// remove it only while it is empty. It is bookkeeping, not a content strategy.
const StrategyMkdir = "mkdir"

const (
	excludeStart = "# >>> trama (managed, do not edit)"
	excludeEnd   = "# <<< trama"
)

// Warning is one non-blocking notice.
type Warning struct {
	Code   string
	Params map[string]string
}

// Entry is one planned materialization. Target is project-relative with slash
// separators; Content is only used by reference entries.
type Entry struct {
	Target   string
	Kind     string
	Strategy linkfs.Strategy
	Prefer   []linkfs.Strategy
	Agent    string
	Source   string
	Hash     string
	Content  []byte
	// MCP marks a generated file that also carries MCP servers; a tracked
	// target is never touched, even when Trama wrote it before.
	MCP bool
}

// Manager materializes for one project.
type Manager struct {
	Root             string
	LoomDir          string
	Runner           gitx.Runner
	DirLink          bool
	FileLink         bool
	BuiltinsDisabled map[string]bool
}

// MCPSelection is the set of MCP servers that reach one agent destination.
type MCPSelection struct {
	Definitions   []mcp.Definition
	OpenCodeMajor int
	GOOS          string
	LookPath      func(string) (string, error)
}

// New probes link capability inside the project and returns a manager.
func New(root, loom string, r gitx.Runner) *Manager {
	dirLink, fileLink := linkfs.Capabilities(filepath.Join(root, ".trama"))
	return &Manager{
		Root:     root,
		LoomDir:  loom,
		Runner:   r,
		DirLink:  dirLink,
		FileLink: fileLink,
	}
}

// Plan builds the entries for one driver, mode and destination. dest is a
// project-relative slash path ("repos/api") or "." for the project root.
func (m *Manager) Plan(d driver.Driver, mode, dest string, k format.Knowledge) ([]Entry, []Warning, error) {
	if mode != "repo" && mode != "project" {
		return nil, nil, fmt.Errorf("unknown agent mode %q", mode)
	}
	dest = cleanDest(dest)
	absDest := m.Root
	if dest != "." {
		absDest = filepath.Join(m.Root, filepath.FromSlash(dest))
	}

	var entries []Entry
	if target := d.Targets[mode][driver.Instructions]; target != "" {
		content, err := driver.RenderInstructions(d, mode, absDest, m.LoomDir, k)
		if err != nil {
			return nil, nil, err
		}
		entries = append(entries, Entry{
			Target:   joinRel(dest, target),
			Kind:     FileKind,
			Strategy: linkfs.Reference,
			Prefer:   []linkfs.Strategy{linkfs.Reference},
			Agent:    d.Name,
			Hash:     linkfs.HashBytes(content),
			Content:  content,
		})
	}

	if target := d.Targets[mode][driver.Skills]; target != "" {
		ids, err := driver.SelectedSkills(k, m.LoomDir)
		if err != nil {
			return nil, nil, err
		}
		for _, id := range ids {
			source := filepath.Join(m.LoomDir, "skills", id)
			if info, err := os.Stat(filepath.Join(source, "SKILL.md")); err != nil || info.IsDir() {
				return nil, nil, failure.New(failure.CodeSkillMissing, "error.skill.missing",
					map[string]string{"skill": id})
			}
			prefer := d.Prefer[driver.Skills]
			strategy := linkfs.Copy
			if len(prefer) > 0 {
				strategy = prefer[0]
			}
			entries = append(entries, Entry{
				Target:   joinRel(dest, path.Join(target, id)),
				Kind:     DirKind,
				Strategy: strategy,
				Prefer:   append([]linkfs.Strategy(nil), prefer...),
				Agent:    d.Name,
				Source:   source,
			})
		}
	}

	canonicalEntries, warnings, err := m.canonicalEntries(d, mode, dest)
	if err != nil {
		return nil, warnings, err
	}
	entries = append(entries, canonicalEntries...)
	adapterWarnings, err := m.addAdapterSettings(d, mode, dest, &entries)
	if err != nil {
		return nil, warnings, err
	}
	warnings = append(warnings, adapterWarnings...)
	return entries, warnings, nil
}

// PlanWithMCP is Plan plus the canonical MCP servers that reach this
// destination. It never runs an MCP command.
func (m *Manager) PlanWithMCP(d driver.Driver, mode, dest string, k format.Knowledge, sel MCPSelection) ([]Entry, []Warning, error) {
	entries, warnings, err := m.Plan(d, mode, dest, k)
	if err != nil {
		return nil, warnings, err
	}
	if len(sel.Definitions) == 0 {
		return entries, warnings, nil
	}
	return m.addMCP(entries, d, mode, dest, sel)
}

// addMCP appends the Claude .mcp.json entry or merges the mcp section into the
// OpenCode file Trama already generates.
func (m *Manager) addMCP(entries []Entry, d driver.Driver, mode, dest string, sel MCPSelection) ([]Entry, []Warning, error) {
	opt := mcp.Options{GOOS: sel.GOOS, LookPath: sel.LookPath, OpenCodeMajor: sel.OpenCodeMajor}
	switch d.Name {
	case "claude":
		content, err := mcp.RenderClaude(sel.Definitions, opt)
		if err != nil {
			return nil, nil, err
		}
		entries = append(entries, Entry{
			Target:   joinRel(dest, ".mcp.json"),
			Kind:     FileKind,
			Strategy: linkfs.Reference,
			Prefer:   []linkfs.Strategy{linkfs.Reference},
			Agent:    d.Name,
			Hash:     linkfs.HashBytes(content),
			Content:  content,
			MCP:      true,
		})
	case "opencode":
		target := joinRel(dest, d.Targets[mode][driver.Instructions])
		for i := range entries {
			if entries[i].Target != target {
				continue
			}
			section, err := mcp.RenderOpenCode(sel.Definitions, opt)
			if err != nil {
				return nil, nil, err
			}
			merged, err := mergeOpenCodeMCP(entries[i].Content, section)
			if err != nil {
				return nil, nil, err
			}
			entries[i].Content = merged
			entries[i].Hash = linkfs.HashBytes(merged)
			entries[i].MCP = true
			return entries, nil, nil
		}
	}
	return entries, nil, nil
}

// mergeOpenCodeMCP adds or replaces the mcp key of a generated opencode.json.
func mergeOpenCodeMCP(content []byte, section json.RawMessage) ([]byte, error) {
	var root map[string]json.RawMessage
	if err := json.Unmarshal(content, &root); err != nil {
		return nil, err
	}
	root["mcp"] = section
	data, err := json.MarshalIndent(root, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(data, '\n'), nil
}

// UndoMCP removes the .mcp.json files of one agent that are not in keep.
func (m *Manager) UndoMCP(agent string, keep map[string]bool, st *format.State) ([]Warning, error) {
	return m.undoWhere(st, func(entry format.Materialized) bool {
		return entry.Agent == agent && path.Base(entry.Target) == ".mcp.json" && !keep[entry.Target]
	})
}

// Prune removes the materializations of agent that are no longer planned. A
// target edited locally is kept with W_LOCAL_EDIT and keeps its state entry.
// Bookkeeping folders are removed only when nothing Trama owns still lives
// under them.
func (m *Manager) Prune(agent string, keep map[string]bool, st *format.State) ([]Warning, error) {
	var warnings []Warning
	guards := map[string]*guard.Guard{}
	updated := make([]format.Materialized, 0, len(st.Materialized))
	var dirs []format.Materialized

	for _, entry := range st.Materialized {
		if entry.Agent != agent {
			updated = append(updated, entry)
			continue
		}
		if entry.Strategy == StrategyMkdir {
			dirs = append(dirs, entry)
			continue
		}
		if keep[entry.Target] {
			updated = append(updated, entry)
			continue
		}
		got, err := m.removeEntry(entry, guards)
		warnings = append(warnings, got...)
		if err != nil {
			return warnings, err
		}
		if len(got) > 0 && got[0].Code == WLocalEdit {
			updated = append(updated, entry)
		}
	}

	sort.SliceStable(dirs, func(i, j int) bool {
		return strings.Count(dirs[i].Target, "/") > strings.Count(dirs[j].Target, "/")
	})
	for _, dir := range dirs {
		if materializationNeeded(updated, dir.Target) {
			updated = append(updated, dir)
			continue
		}
		if err := m.removeDirEntry(dir, guards); err != nil {
			return warnings, err
		}
	}

	st.Materialized = updated
	return warnings, m.syncExcludes(st)
}

// materializationNeeded reports whether a recorded folder is still a parent of
// one of the materializations Trama keeps.
func materializationNeeded(entries []format.Materialized, target string) bool {
	for _, entry := range entries {
		if entry.Target == target || strings.HasPrefix(entry.Target, target+"/") {
			return true
		}
	}
	return false
}

// canonicalEntries translates commands and subagents for one driver. Invalid
// canonical files are skipped with W_CANONICAL_INVALID.
func (m *Manager) canonicalEntries(d driver.Driver, mode, dest string) ([]Entry, []Warning, error) {
	var entries []Entry
	var warnings []Warning
	overridden := map[string]bool{}
	for _, piece := range []struct {
		name     driver.Piece
		subagent bool
	}{
		{driver.Commands, false},
		{driver.Agents, true},
	} {
		targetDir := d.Targets[mode][piece.name]
		if targetDir == "" {
			continue
		}
		base := filepath.Join(m.LoomDir, "knowledge", "main", string(piece.name))
		files, err := os.ReadDir(base)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return nil, warnings, err
		}
		for _, file := range files {
			if file.IsDir() || !strings.EqualFold(path.Ext(file.Name()), ".md") {
				continue
			}
			if strings.EqualFold(file.Name(), "README.md") {
				continue
			}
			if piece.name == driver.Commands {
				overridden[strings.ToLower(file.Name())] = true
				overridden[strings.ToLower(strings.TrimSuffix(file.Name(), path.Ext(file.Name())))] = true
			}
			name := strings.TrimSuffix(file.Name(), path.Ext(file.Name()))
			rel := path.Join("knowledge/main", string(piece.name), file.Name())
			data, err := os.ReadFile(filepath.Join(base, file.Name()))
			if err != nil {
				return nil, warnings, err
			}
			doc, err := canonical.Parse(data)
			if err != nil {
				warnings = append(warnings, Warning{Code: WCanonicalInvalid,
					Params: map[string]string{"path": rel}})
				continue
			}
			if doc.Name == "" {
				doc.Name = name
			}
			if !format.SafeName(doc.Name) {
				warnings = append(warnings, Warning{Code: WCanonicalInvalid,
					Params: map[string]string{"path": rel}})
				continue
			}

			content, err := doc.Render(d.Name, piece.subagent)
			if err != nil {
				return nil, warnings, err
			}
			override := filepath.Join(m.LoomDir, "knowledge", "main", "adapters", d.Role,
				string(piece.name), file.Name())
			if overrideData, err := os.ReadFile(override); err == nil {
				content = overrideData
			}

			entries = append(entries, Entry{
				Target:   joinRel(dest, path.Join(targetDir, file.Name())),
				Kind:     FileKind,
				Strategy: linkfs.Copy,
				Prefer:   []linkfs.Strategy{linkfs.Copy},
				Agent:    d.Name,
				Hash:     linkfs.HashBytes(content),
				Content:  content,
			})
		}
	}
	extra, extraWarnings, err := m.builtinEntries(d, mode, dest, overridden)
	if err != nil {
		return nil, warnings, err
	}
	entries = append(entries, extra...)
	warnings = append(warnings, extraWarnings...)
	return entries, warnings, nil
}

// builtinEntries appends the embedded commands that are not overridden by a
// loom file and not disabled by this member.
func (m *Manager) builtinEntries(d driver.Driver, mode, dest string, overridden map[string]bool) ([]Entry, []Warning, error) {
	targetDir := d.Targets[mode][driver.Commands]
	if targetDir == "" {
		return nil, nil, nil
	}
	commands, err := builtin.List()
	if err != nil {
		return nil, []Warning{{Code: WCanonicalInvalid, Params: map[string]string{"path": "builtin"}}}, nil
	}
	var entries []Entry
	for _, command := range commands {
		if m.BuiltinsDisabled[command.Name] || overridden[strings.ToLower(command.FileName)] {
			continue
		}
		content, err := command.Doc.Render(d.Name, false)
		if err != nil {
			return nil, nil, err
		}
		override := filepath.Join(m.LoomDir, "knowledge", "main", "adapters", d.Role,
			string(driver.Commands), command.FileName)
		if overrideData, err := os.ReadFile(override); err == nil {
			content = overrideData
		}
		entries = append(entries, Entry{
			Target:   joinRel(dest, path.Join(targetDir, command.FileName)),
			Kind:     FileKind,
			Strategy: linkfs.Copy,
			Prefer:   []linkfs.Strategy{linkfs.Copy},
			Agent:    d.Name,
			Hash:     linkfs.HashBytes(content),
			Content:  content,
		})
	}
	return entries, nil, nil
}

// Apply creates or refreshes the entries and records them in st.
func (m *Manager) Apply(agent string, entries []Entry, st *format.State) ([]Warning, error) {
	var warnings []Warning
	guards := map[string]*guard.Guard{}

	for _, entry := range entries {
		entry.Agent = agent
		got, err := m.applyEntry(entry, st, guards)
		warnings = append(warnings, got...)
		if err != nil {
			return warnings, err
		}
	}
	if err := m.syncExcludes(st); err != nil {
		return warnings, err
	}
	return warnings, nil
}

func (m *Manager) applyEntry(entry Entry, st *format.State, guards map[string]*guard.Guard) ([]Warning, error) {
	abs := m.abs(entry.Target)
	g, rel, repo, err := m.guardFor(entry.Target, guards)
	if err != nil {
		return nil, err
	}
	if g == nil {
		if err := m.ensureProjectPath(entry.Target); err != nil {
			return nil, err
		}
	}

	if entry.MCP && g != nil && g.Tracked(rel) {
		return []Warning{{Code: WTargetTracked, Params: map[string]string{"repo": repo, "path": entry.Target}}}, nil
	}

	index := materializedIndex(st, entry.Target)
	info, statErr := os.Lstat(abs)
	exists := statErr == nil
	if statErr != nil && !os.IsNotExist(statErr) {
		return nil, statErr
	}

	if exists {
		if index < 0 {
			if repo != "" && g.Tracked(rel) {
				return []Warning{{Code: WTargetTracked, Params: map[string]string{"repo": repo, "path": entry.Target}}}, nil
			}
			return []Warning{{Code: WTargetExists, Params: map[string]string{"path": entry.Target}}}, nil
		}

		existing := st.Materialized[index]
		strategy := linkfs.Strategy(existing.Strategy)

		switch strategy {
		case linkfs.Link:
			if !isLinkInfo(info) {
				return []Warning{{Code: WLocalEdit, Params: map[string]string{"path": entry.Target}}}, nil
			}
			target, err := linkfs.LinkTarget(abs)
			if err != nil || !samePath(target, entry.Source) {
				return []Warning{{Code: WLocalEdit, Params: map[string]string{"path": entry.Target}}}, nil
			}
			return nil, nil

		case linkfs.Copy, linkfs.Reference:
			current, err := linkfs.HashTree(abs)
			if err != nil {
				return []Warning{{Code: WLocalEdit, Params: map[string]string{"path": entry.Target}}}, nil
			}
			if current != existing.Hash {
				return []Warning{{Code: WLocalEdit, Params: map[string]string{"path": entry.Target}}}, nil
			}

			desired := entry.Hash
			if strategy == linkfs.Copy && entry.Source != "" {
				desired, err = linkfs.HashTree(entry.Source)
				if err != nil {
					return nil, err
				}
			}
			if current == desired {
				updateMaterialized(st, format.Materialized{
					Target: entry.Target, Kind: entry.Kind, Strategy: string(strategy),
					Agent: entry.Agent, Hash: current,
				})
				return nil, nil
			}

			if entry.Kind == DirKind {
				if err := removeTree(m.Root, entry.Target, g, rel); err != nil {
					return nil, err
				}
			} else if err := removeFile(m.Root, entry.Target, g, rel); err != nil {
				return nil, err
			}

		default:
			return []Warning{{Code: WLocalEdit, Params: map[string]string{"path": entry.Target}}}, nil
		}
	} else if index >= 0 {
		st.Materialized = append(st.Materialized[:index], st.Materialized[index+1:]...)
	}

	strategy, fallback, err := m.chooseStrategy(entry)
	if err != nil {
		return nil, err
	}
	var warnings []Warning
	if fallback {
		from := entry.Strategy
		if len(entry.Prefer) > 0 {
			from = entry.Prefer[0]
		}
		warnings = append(warnings, Warning{Code: WStrategyFallback, Params: map[string]string{
			"path": entry.Target,
			"from": string(from),
			"to":   string(strategy),
		}})
	}

	created := m.missingParents(entry.Target)
	hash, err := m.create(entry, strategy, g, rel)
	if err != nil {
		return warnings, err
	}
	updateMaterialized(st, format.Materialized{
		Target:   entry.Target,
		Kind:     entry.Kind,
		Strategy: string(strategy),
		Agent:    entry.Agent,
		Hash:     hash,
	})
	for _, parent := range created {
		updateMaterialized(st, format.Materialized{
			Target:   parent,
			Kind:     DirKind,
			Strategy: StrategyMkdir,
			Agent:    entry.Agent,
		})
	}
	return warnings, nil
}

// missingParents lists the parent folders of target that do not exist yet, from
// the shallowest to the deepest. They are recorded in state so Undo removes
// only folders Trama created, and only while they are empty.
func (m *Manager) missingParents(target string) []string {
	parts := strings.Split(target, "/")
	var missing []string
	current := m.Root
	for i := 0; i < len(parts)-1; i++ {
		current = filepath.Join(current, parts[i])
		if _, err := os.Lstat(current); err != nil && os.IsNotExist(err) {
			missing = append(missing, strings.Join(parts[:i+1], "/"))
		}
	}
	return missing
}

func (m *Manager) chooseStrategy(entry Entry) (linkfs.Strategy, bool, error) {
	prefer := entry.Prefer
	if len(prefer) == 0 {
		prefer = []linkfs.Strategy{entry.Strategy}
	}
	for i, strategy := range prefer {
		switch strategy {
		case linkfs.Link:
			if (entry.Kind == DirKind && m.DirLink) || (entry.Kind == FileKind && m.FileLink) {
				return linkfs.Link, i > 0, nil
			}
		case linkfs.Copy:
			return linkfs.Copy, i > 0, nil
		case linkfs.Reference:
			return linkfs.Reference, i > 0, nil
		}
	}
	return linkfs.Copy, true, nil
}

func (m *Manager) create(entry Entry, strategy linkfs.Strategy, g *guard.Guard, rel string) (string, error) {
	abs := m.abs(entry.Target)
	switch strategy {
	case linkfs.Reference:
		if err := m.write(abs, entry.Content); err != nil {
			return "", err
		}
		return entry.Hash, nil

	case linkfs.Link:
		if g != nil {
			if err := g.LinkDir(rel, entry.Source); err != nil {
				return "", err
			}
		} else {
			if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
				return "", err
			}
			if err := linkfs.LinkDir(entry.Source, abs); err != nil {
				return "", err
			}
		}
		return "", nil

	case linkfs.Copy:
		if entry.Source == "" {
			if err := m.write(abs, entry.Content); err != nil {
				return "", err
			}
			return entry.Hash, nil
		}
		if g != nil {
			return g.CopyTree(rel, entry.Source)
		}
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			return "", err
		}
		return linkfs.CopyTree(entry.Source, abs)

	default:
		return "", fmt.Errorf("unknown strategy %q", strategy)
	}
}

// Undo removes every entry of agent from disk and state. Edited copies and
// links that no longer look like ours are left in place with W_LOCAL_EDIT.
func (m *Manager) Undo(agent string, st *format.State) ([]Warning, error) {
	return m.undoWhere(st, func(entry format.Materialized) bool {
		return entry.Agent == agent
	})
}

// UndoRepo removes the entries materialized inside repos/<repo> and their
// bookkeeping, without touching the clone.
func (m *Manager) UndoRepo(repo string, st *format.State) ([]Warning, error) {
	prefix := "repos/" + repo + "/"
	return m.undoWhere(st, func(entry format.Materialized) bool {
		return entry.Target == "repos/"+repo || strings.HasPrefix(entry.Target, prefix)
	})
}

// UndoSkill removes every materialization of one skill id, wherever it lives.
func (m *Manager) UndoSkill(id string, st *format.State) ([]Warning, error) {
	suffix := "/skills/" + id
	return m.undoWhere(st, func(entry format.Materialized) bool {
		return entry.Target == "skills/"+id || strings.HasSuffix(entry.Target, suffix)
	})
}

func (m *Manager) undoWhere(st *format.State, match func(format.Materialized) bool) ([]Warning, error) {
	var warnings []Warning
	guards := map[string]*guard.Guard{}
	kept := make([]format.Materialized, 0, len(st.Materialized))
	var dirs []format.Materialized

	for _, entry := range st.Materialized {
		if !match(entry) {
			kept = append(kept, entry)
			continue
		}
		if entry.Strategy == StrategyMkdir {
			dirs = append(dirs, entry)
			continue
		}
		got, err := m.removeEntry(entry, guards)
		warnings = append(warnings, got...)
		if err != nil {
			return warnings, err
		}
	}

	sort.SliceStable(dirs, func(i, j int) bool {
		return strings.Count(dirs[i].Target, "/") > strings.Count(dirs[j].Target, "/")
	})
	for _, dir := range dirs {
		if err := m.removeDirEntry(dir, guards); err != nil {
			return warnings, err
		}
	}

	st.Materialized = kept
	if err := m.syncExcludes(st); err != nil {
		return warnings, err
	}
	return warnings, nil
}

func (m *Manager) removeEntry(entry format.Materialized, guards map[string]*guard.Guard) ([]Warning, error) {
	abs := m.abs(entry.Target)
	info, err := os.Lstat(abs)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	g, rel, _, err := m.guardFor(entry.Target, guards)
	if err != nil {
		return nil, err
	}
	if g == nil {
		if err := m.ensureProjectPath(entry.Target); err != nil {
			return nil, err
		}
	}

	switch linkfs.Strategy(entry.Strategy) {
	case linkfs.Link:
		if !isLinkInfo(info) {
			return []Warning{{Code: WLocalEdit, Params: map[string]string{"path": entry.Target}}}, nil
		}
		if g != nil {
			return nil, g.RemovePath(rel)
		}
		return nil, linkfs.RemoveLink(abs)

	case linkfs.Copy, linkfs.Reference:
		hash, err := linkfs.HashTree(abs)
		if err != nil || hash != entry.Hash {
			return []Warning{{Code: WLocalEdit, Params: map[string]string{"path": entry.Target}}}, nil
		}
		if entry.Kind == DirKind {
			return nil, removeTree(m.Root, entry.Target, g, rel)
		}
		return nil, removeFile(m.Root, entry.Target, g, rel)

	default:
		return []Warning{{Code: WLocalEdit, Params: map[string]string{"path": entry.Target}}}, nil
	}
}

// removeDirEntry deletes a folder recorded as created by Trama, but only when it
// is still a real, empty directory. A pre-existing folder is never recorded, so
// it is never touched.
func (m *Manager) removeDirEntry(entry format.Materialized, guards map[string]*guard.Guard) error {
	abs := m.abs(entry.Target)
	info, err := os.Lstat(abs)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if !info.IsDir() || isLinkInfo(info) {
		return nil
	}
	g, rel, _, err := m.guardFor(entry.Target, guards)
	if err != nil {
		return err
	}
	if g != nil {
		_, err := g.RemoveEmptyDir(rel)
		return err
	}
	if err := m.ensureProjectPath(entry.Target); err != nil {
		return err
	}
	entries, err := os.ReadDir(abs)
	if err != nil {
		return err
	}
	if len(entries) > 0 {
		return nil
	}
	if err := os.Remove(abs); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// guardFor returns the guard of the repo that owns target (nil for the project
// root) and the repo-relative path.
func (m *Manager) guardFor(target string, guards map[string]*guard.Guard) (*guard.Guard, string, string, error) {
	repo, rel, ok := splitRepo(target)
	if !ok {
		return nil, target, "", nil
	}
	g, exists := guards[repo]
	if !exists {
		g = guard.New(m.Runner, filepath.Join(m.Root, "repos", repo))
		guards[repo] = g
	}
	if err := g.AllowPaths(rel); err != nil {
		return nil, "", "", err
	}
	return g, rel, repo, nil
}

// syncExcludes rewrites the managed block of every repo that has, or had,
// materialized entries.
func (m *Manager) syncExcludes(st *format.State) error {
	repos := map[string]bool{}
	for _, entry := range st.Materialized {
		if repo, _, ok := splitRepo(entry.Target); ok {
			repos[repo] = true
		}
	}
	for _, block := range st.ExcludeBlocks {
		repos[block.Repo] = true
	}

	names := make([]string, 0, len(repos))
	for repo := range repos {
		names = append(names, repo)
	}
	sort.Strings(names)

	blocks := make([]format.ExcludeBlock, 0, len(names))
	for _, repo := range names {
		dir := filepath.Join(m.Root, "repos", repo)
		if info, err := os.Stat(dir); err != nil || !info.IsDir() {
			continue
		}
		lines := excludeLines(st, repo)
		g := guard.New(m.Runner, dir)
		excludePath, err := g.ExcludePath()
		if err != nil {
			return err
		}
		old, err := os.ReadFile(excludePath)
		if err != nil && !os.IsNotExist(err) {
			return err
		}
		updated := rewriteExclude(old, lines)
		if string(updated) != string(old) {
			if err := g.WriteExclude(updated); err != nil {
				return err
			}
		}
		if len(lines) > 0 {
			blocks = append(blocks, format.ExcludeBlock{Repo: repo, Lines: lines})
		}
	}
	st.ExcludeBlocks = blocks
	return nil
}

func excludeLines(st *format.State, repo string) []string {
	seen := map[string]bool{}
	for _, entry := range st.Materialized {
		owner, rel, ok := splitRepo(entry.Target)
		if !ok || owner != repo {
			continue
		}
		parts := strings.Split(rel, "/")
		if entry.Kind == DirKind || len(parts) > 1 {
			seen["/"+parts[0]+"/"] = true
		} else {
			seen["/"+parts[0]] = true
		}
	}
	lines := make([]string, 0, len(seen))
	for line := range seen {
		lines = append(lines, line)
	}
	sort.Strings(lines)
	return lines
}

// rewriteExclude replaces the managed block and preserves the rest of the file.
func rewriteExclude(old []byte, lines []string) []byte {
	text := string(old)
	if start := strings.Index(text, excludeStart+"\n"); start >= 0 {
		if end := strings.Index(text[start:], excludeEnd+"\n"); end >= 0 {
			before := text[:start]
			after := text[start+end+len(excludeEnd)+1:]
			before = strings.TrimSuffix(before, "\n")
			text = before + after
		}
	}
	if len(lines) == 0 {
		return []byte(text)
	}
	if text != "" && !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	if text != "" {
		text += "\n"
	}
	return []byte(text + excludeStart + "\n" + strings.Join(lines, "\n") + "\n" + excludeEnd + "\n")
}

// write creates parents and writes a file atomically.
func (m *Manager) write(abs string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		return err
	}
	return store.WriteRaw(abs, data)
}

func (m *Manager) abs(target string) string {
	return filepath.Join(m.Root, filepath.FromSlash(target))
}

// ensureProjectPath rejects a symlink or junction in the parent components of a
// project-mode target, so nothing is written outside the project.
func (m *Manager) ensureProjectPath(target string) error {
	parts := strings.Split(target, "/")
	current := m.Root
	for i, part := range parts {
		current = filepath.Join(current, part)
		info, err := os.Lstat(current)
		if err != nil {
			if os.IsNotExist(err) {
				return nil
			}
			return err
		}
		if i == len(parts)-1 {
			continue
		}
		if linkfs.IsLink(info) {
			return failure.New(failure.CodeGuardPath, "error.guard.path", map[string]string{"path": current})
		}
	}
	return nil
}

func removeFile(root, target string, g *guard.Guard, rel string) error {
	if g != nil {
		return g.RemovePath(rel)
	}
	abs := filepath.Join(root, filepath.FromSlash(target))
	err := os.Remove(abs)
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

func removeTree(root, target string, g *guard.Guard, rel string) error {
	if g != nil {
		return g.RemoveTree(rel)
	}
	abs := filepath.Join(root, filepath.FromSlash(target))
	return linkfs.RemoveTree(abs)
}

func splitRepo(target string) (repo, rel string, ok bool) {
	parts := strings.Split(target, "/")
	if len(parts) < 3 || parts[0] != "repos" || parts[1] == "" {
		return "", "", false
	}
	return parts[1], strings.Join(parts[2:], "/"), true
}

func cleanDest(dest string) string {
	dest = strings.TrimPrefix(path.Clean("/"+dest), "/")
	if dest == "" {
		return "."
	}
	return dest
}

func joinRel(dest, target string) string {
	if dest == "." {
		return path.Clean(target)
	}
	return path.Join(dest, target)
}

func materializedIndex(st *format.State, target string) int {
	for i := range st.Materialized {
		if st.Materialized[i].Target == target {
			return i
		}
	}
	return -1
}

func updateMaterialized(st *format.State, entry format.Materialized) {
	if i := materializedIndex(st, entry.Target); i >= 0 {
		st.Materialized[i] = entry
		return
	}
	st.Materialized = append(st.Materialized, entry)
}

func isLinkInfo(info os.FileInfo) bool {
	return linkfs.IsLink(info)
}

// samePath reports whether two paths point to the same file or directory.
func samePath(a, b string) bool {
	ia, errA := os.Stat(a)
	ib, errB := os.Stat(b)
	if errA == nil && errB == nil && os.SameFile(ia, ib) {
		return true
	}
	return filepath.Clean(a) == filepath.Clean(b)
}
