// Package format defines the JSON files of SPEC §4 and their validations.
package format

import (
	"path/filepath"
	"strconv"
	"strings"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/failure"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/urlnorm"
)

// Highest format understood for each file type. They are variables so tests can
// simulate a newer binary; production keeps the v1 values. The real format
// migrations live in internal/migrate.
var (
	SupportedManifestFormat  = 1
	SupportedKnowledgeFormat = 1
	SupportedPointerFormat   = 1
	SupportedStateFormat     = 1
)

// Manifest is loom.json (§4.1).
type Manifest struct {
	Format int              `json:"format"`
	Name   string           `json:"name"`
	Repos  []Repo           `json:"repos"`
	Skills map[string]Skill `json:"skills"`
}

// Repo is one entry of the manifest.
type Repo struct {
	Name      string `json:"name"`
	URL       string `json:"url"`
	Branch    string `json:"branch"`
	Knowledge string `json:"knowledge"`
}

// Skill is one entry of the manifest's skill pool.
type Skill struct {
	Source string `json:"source"`
	URL    string `json:"url,omitempty"`
	Path   string `json:"path,omitempty"`
	Ref    string `json:"ref,omitempty"`
	Commit string `json:"commit,omitempty"`
	Repo   string `json:"repo,omitempty"`
}

// Knowledge is knowledge.json (§4.2).
type Knowledge struct {
	Format int      `json:"format"`
	Skills []string `json:"skills"`
	Agents []string `json:"agents"`
	Expose Expose   `json:"expose"`
}

// Expose is the extra selection that a repo-mode agent sees.
type Expose struct {
	Documents []string `json:"documents"`
	Tools     []string `json:"tools"`
}

// Pointer is .trama-loomref.json (§4.3).
type Pointer struct {
	Format int    `json:"format"`
	Loom   string `json:"loom"`
}

// State is .trama/state.json (§4.4).
type State struct {
	Format            int                   `json:"format"`
	CreatedWith       string                `json:"createdWith"`
	Agents            map[string]AgentState `json:"agents"`
	Materialized      []Materialized        `json:"materialized"`
	ExcludeBlocks     []ExcludeBlock        `json:"excludeBlocks"`
	MCPTrust          map[string]string     `json:"mcpTrust,omitempty"`
	MCPDisabled       []string              `json:"mcpDisabled,omitempty"`
	BuiltinsDisabled  []string              `json:"builtinsDisabled,omitempty"`
	PendingRelocation *PendingRelocation    `json:"pendingRelocation,omitempty"`
}

// PendingRelocation is the resumable mark of loom :relocate. It is written
// before the origin changes and removed after every pointer is rewritten.
type PendingRelocation struct {
	Old string `json:"old"`
	New string `json:"new"`
}

// AgentState is one active agent in the state.
type AgentState struct {
	Mode  string `json:"mode"`
	Repos string `json:"repos,omitempty"`
}

// Materialized is one file created by Trama.
type Materialized struct {
	Target   string `json:"target"`
	Kind     string `json:"kind"`
	Strategy string `json:"strategy"`
	Agent    string `json:"agent"`
	Hash     string `json:"hash,omitempty"`
}

// ExcludeBlock is one block written to a repo's .git/info/exclude.
type ExcludeBlock struct {
	Repo  string   `json:"repo"`
	Lines []string `json:"lines"`
}

// Validate checks the manifest format, paths and duplicate repos.
func (m *Manifest) Validate() error {
	return m.ValidateWith(urlnorm.Policy{})
}

// ValidateWith is Validate with a URL policy. Tests that use local file
// remotes pass urlnorm.Policy{AllowFile: true}; production uses Validate.
func (m *Manifest) ValidateWith(policy urlnorm.Policy) error {
	const file = "loom.json"
	if err := validateFormat(file, m.Format, SupportedManifestFormat); err != nil {
		return err
	}
	if m.Name == "" {
		return formatInvalid(file)
	}

	names := map[string]bool{}
	urls := map[string]bool{}
	for i := range m.Repos {
		repo := &m.Repos[i]
		if !isSafeSegment(repo.Name) {
			return formatInvalid(file)
		}
		if names[repo.Name] {
			return formatInvalid(file)
		}
		names[repo.Name] = true

		normalized, err := urlnorm.NormalizeWith(repo.URL, policy)
		if err != nil {
			return err
		}
		if urls[normalized] {
			return formatInvalid(file)
		}
		urls[normalized] = true

		if repo.Knowledge != "" && repo.Knowledge != "main" {
			return formatInvalid(file)
		}
	}

	for id, skill := range m.Skills {
		if !isSafeSegment(id) {
			return formatInvalid(file)
		}
		switch skill.Source {
		case "git":
			if skill.URL == "" {
				return formatInvalid(file)
			}
			if _, err := urlnorm.NormalizeWith(skill.URL, policy); err != nil {
				return err
			}
			if skill.Path != "" && !isSafeRelative(skill.Path) {
				return formatInvalid(file)
			}
		case "path":
			if skill.Path == "" || hasControl(skill.Path) {
				return formatInvalid(file)
			}
			if !filepath.IsAbs(skill.Path) && !isSafeRelative(skill.Path) {
				return formatInvalid(file)
			}
		case "import":
			if skill.Repo != "" && !isSafeSegment(skill.Repo) {
				return formatInvalid(file)
			}
			if !isSafeRelative(skill.Path) {
				return formatInvalid(file)
			}
		default:
			return formatInvalid(file)
		}
		if skill.Path != "" && skill.Source == "git" && !isSafeRelative(skill.Path) {
			return formatInvalid(file)
		}
	}

	return nil
}

// Validate checks the knowledge format and selections.
func (k *Knowledge) Validate() error {
	const file = "knowledge.json"
	if err := validateFormat(file, k.Format, SupportedKnowledgeFormat); err != nil {
		return err
	}

	all := false
	seen := map[string]bool{}
	for _, id := range k.Skills {
		if id == "*" {
			all = true
			continue
		}
		if !isSafeSegment(id) || seen[id] {
			return formatInvalid(file)
		}
		seen[id] = true
	}
	if all && len(k.Skills) != 1 {
		return formatInvalid(file)
	}

	seenAgents := map[string]bool{}
	for _, agent := range k.Agents {
		if agent == "" || seenAgents[agent] {
			return formatInvalid(file)
		}
		seenAgents[agent] = true
	}

	for _, glob := range k.Expose.Documents {
		if !isSafeRelative(glob) {
			return formatInvalid(file)
		}
	}
	for _, glob := range k.Expose.Tools {
		if !isSafeRelative(glob) {
			return formatInvalid(file)
		}
	}

	return nil
}

// Validate checks the pointer format and loom URL.
func (p *Pointer) Validate() error {
	return p.ValidateWith(urlnorm.Policy{})
}

// ValidateWith is Validate with a URL policy. Tests that use local file
// remotes pass urlnorm.Policy{AllowFile: true}; production uses Validate.
func (p *Pointer) ValidateWith(policy urlnorm.Policy) error {
	const file = ".trama-loomref.json"
	if err := validateFormat(file, p.Format, SupportedPointerFormat); err != nil {
		return err
	}
	if p.Loom == "" {
		return formatInvalid(file)
	}
	if _, err := urlnorm.NormalizeWith(p.Loom, policy); err != nil {
		return err
	}
	return nil
}

// Validate checks the state format, agents, targets and exclude blocks.
func (s *State) Validate() error {
	const file = ".trama/state.json"
	if err := validateFormat(file, s.Format, SupportedStateFormat); err != nil {
		return err
	}
	if s.CreatedWith == "" {
		return formatInvalid(file)
	}

	for name, agent := range s.Agents {
		if name == "" {
			return formatInvalid(file)
		}
		switch agent.Mode {
		case "repo":
		case "project":
			if agent.Repos != "" {
				return formatInvalid(file)
			}
		default:
			return formatInvalid(file)
		}
		if agent.Repos != "" && agent.Repos != "all" {
			for _, repo := range strings.Split(agent.Repos, ",") {
				if !isSafeSegment(repo) {
					return formatInvalid(file)
				}
			}
		}
	}

	for _, materialized := range s.Materialized {
		if !isSafeRelative(materialized.Target) ||
			materialized.Kind == "" ||
			materialized.Strategy == "" ||
			materialized.Agent == "" {
			return formatInvalid(file)
		}
	}

	for _, block := range s.ExcludeBlocks {
		if !isSafeSegment(block.Repo) {
			return formatInvalid(file)
		}
	}

	for name, hash := range s.MCPTrust {
		if !isSafeSegment(name) || hash == "" {
			return formatInvalid(file)
		}
	}
	seenDisabled := map[string]bool{}
	for _, name := range s.MCPDisabled {
		if !isSafeSegment(name) || seenDisabled[name] {
			return formatInvalid(file)
		}
		seenDisabled[name] = true
	}
	seenBuiltins := map[string]bool{}
	for _, name := range s.BuiltinsDisabled {
		if !isSafeSegment(name) || seenBuiltins[name] {
			return formatInvalid(file)
		}
		seenBuiltins[name] = true
	}

	if s.PendingRelocation != nil {
		if s.PendingRelocation.Old == "" || s.PendingRelocation.New == "" ||
			hasControl(s.PendingRelocation.Old) || hasControl(s.PendingRelocation.New) {
			return formatInvalid(file)
		}
	}

	return nil
}

// validateFormat checks the format integer against the supported one.
func validateFormat(file string, found, supported int) error {
	if found > supported {
		return failure.New(failure.CodeFormatNewer, "error.format.newer", map[string]string{
			"file":      file,
			"found":     strconv.Itoa(found),
			"supported": strconv.Itoa(supported),
		})
	}
	if found <= 0 {
		return formatInvalid(file)
	}
	return nil
}

func formatInvalid(file string) *failure.Error {
	return failure.New(failure.CodeFormatInvalid, "error.format.invalid", map[string]string{"file": file})
}

// windowsReserved lists the device names Windows rejects as folder names.
var windowsReserved = map[string]bool{
	"con":  true,
	"prn":  true,
	"aux":  true,
	"nul":  true,
	"com1": true,
	"com2": true,
	"com3": true,
	"com4": true,
	"com5": true,
	"com6": true,
	"com7": true,
	"com8": true,
	"com9": true,
	"lpt1": true,
	"lpt2": true,
	"lpt3": true,
	"lpt4": true,
	"lpt5": true,
	"lpt6": true,
	"lpt7": true,
	"lpt8": true,
	"lpt9": true,
}

// SafeName reports whether name can be used as a single folder name.
func SafeName(name string) bool {
	return isSafeSegment(name)
}

// isSafeSegment reports whether s can be used as a folder name on Windows.
func isSafeSegment(s string) bool {
	if s == "" || s == "." || s == ".." || hasControl(s) {
		return false
	}
	if strings.HasSuffix(s, ".") || strings.HasSuffix(s, " ") {
		return false
	}
	if strings.ContainsAny(s, `/\:<>"|?*`) {
		return false
	}

	base := s
	if idx := strings.IndexByte(base, '.'); idx >= 0 {
		base = base[:idx]
	}
	return !windowsReserved[strings.ToLower(base)]
}

// isSafeRelative reports whether p is a relative path without empty, "." or
// ".." segments and without absolute (including drive) forms.
func isSafeRelative(p string) bool {
	if p == "" || strings.HasPrefix(p, "/") || strings.HasPrefix(p, "\\") {
		return false
	}

	p = strings.ReplaceAll(p, `\`, "/")
	for _, segment := range strings.Split(p, "/") {
		if segment == "" || segment == "." || segment == ".." ||
			hasControl(segment) || strings.Contains(segment, ":") {
			return false
		}
	}
	return true
}

// hasControl reports control characters. Spaces are valid in paths.
func hasControl(s string) bool {
	for _, r := range s {
		if r < 0x20 || r == 0x7F {
			return true
		}
	}
	return false
}
