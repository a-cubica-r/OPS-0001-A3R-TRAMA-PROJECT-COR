// Package ops implements the use cases. It does not print.
package ops

import (
	"context"
	"os"
	"path/filepath"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/failure"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/format"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/gitx"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/store"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/urlnorm"
)

// ProjectNewOptions are the inputs of project :new.
type ProjectNewOptions struct {
	Name       string
	Dir        string
	LoomRemote string
	Version    string
	URLPolicy  urlnorm.Policy
}

// ProjectNewResult reports where the project and its loom were created.
type ProjectNewResult struct {
	Root             string
	Loom             string
	RemoteConfigured bool
}

const agentsBase = `# Shared instructions

This loom holds the team's shared agent knowledge. Add the team's instructions here.
`

const gitignoreBase = `# Secrets
.env
.env.*
!.env.example
*.pem
*.key

# OS junk
.DS_Store
Thumbs.db
desktop.ini
`

// NewProject creates the project root, its local state and a new loom.
func NewProject(r gitx.Runner, opts ProjectNewOptions) (ProjectNewResult, error) {
	if !format.SafeName(opts.Name) {
		return ProjectNewResult{}, invalidName(opts.Name)
	}
	if opts.LoomRemote != "" {
		if _, err := urlnorm.NormalizeWith(opts.LoomRemote, opts.URLPolicy); err != nil {
			return ProjectNewResult{}, err
		}
	}

	base := opts.Dir
	if base == "" {
		base = "."
	}
	if err := checkProjectDestination(r, base); err != nil {
		return ProjectNewResult{}, err
	}
	root := filepath.Join(base, opts.Name)
	if err := prepareRoot(root); err != nil {
		return ProjectNewResult{}, err
	}

	loom := filepath.Join(root, "loom")
	const keep = ".gitkeep"
	loomDirs := []string{
		filepath.Join(loom, "skills"),
		filepath.Join(loom, "knowledge", "main", "context"),
		filepath.Join(loom, "knowledge", "main", "context", "imported"),
		filepath.Join(loom, "knowledge", "main", "commands"),
		filepath.Join(loom, "knowledge", "main", "agents"),
		filepath.Join(loom, "knowledge", "main", "mcp"),
		filepath.Join(loom, "knowledge", "main", "templates"),
		filepath.Join(loom, "knowledge", "main", "adapters", "claude"),
		filepath.Join(loom, "knowledge", "main", "adapters", "opencode"),
		filepath.Join(loom, "documents"),
		filepath.Join(loom, "tools"),
	}
	dirs := append([]string{
		filepath.Join(root, ".trama", "backup"),
		filepath.Join(root, "repos"),
	}, loomDirs...)
	for _, dir := range dirs {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return ProjectNewResult{}, err
		}
	}
	for _, dir := range loomDirs {
		if err := os.WriteFile(filepath.Join(dir, keep), nil, 0o644); err != nil {
			return ProjectNewResult{}, err
		}
	}

	manifest := format.Manifest{
		Format: 1,
		Name:   opts.Name,
		Repos:  []format.Repo{},
		Skills: map[string]format.Skill{},
	}
	if err := manifest.Validate(); err != nil {
		return ProjectNewResult{}, err
	}

	knowledge := format.Knowledge{
		Format: 1,
		Skills: []string{"*"},
		Agents: []string{"claude", "opencode"},
		Expose: format.Expose{Documents: []string{}, Tools: []string{}},
	}
	if err := knowledge.Validate(); err != nil {
		return ProjectNewResult{}, err
	}

	state := newState(opts.Version)
	if err := state.Validate(); err != nil {
		return ProjectNewResult{}, err
	}

	if err := store.WriteJSON(filepath.Join(loom, "loom.json"), manifest); err != nil {
		return ProjectNewResult{}, err
	}
	if err := store.WriteJSON(filepath.Join(loom, "knowledge", "main", "knowledge.json"), knowledge); err != nil {
		return ProjectNewResult{}, err
	}
	if err := store.WriteJSON(filepath.Join(root, ".trama", "state.json"), state); err != nil {
		return ProjectNewResult{}, err
	}
	if err := os.WriteFile(filepath.Join(loom, "knowledge", "main", "AGENTS.md"), []byte(agentsBase), 0o644); err != nil {
		return ProjectNewResult{}, err
	}
	if err := os.WriteFile(filepath.Join(loom, ".gitignore"), []byte(gitignoreBase), 0o644); err != nil {
		return ProjectNewResult{}, err
	}

	ctx := context.Background()
	if _, err := r.Run(ctx, loom, gitx.Opts{}, "init", "-b", "main"); err != nil {
		return ProjectNewResult{}, err
	}

	remoteConfigured := opts.LoomRemote != ""
	if remoteConfigured {
		if _, err := r.Run(ctx, loom, gitx.Opts{}, "remote", "add", "origin", "--", opts.LoomRemote); err != nil {
			return ProjectNewResult{}, err
		}
	}

	return ProjectNewResult{Root: root, Loom: loom, RemoteConfigured: remoteConfigured}, nil
}

// newState returns the fresh local state written by new and join.
func newState(createdWith string) format.State {
	if createdWith == "" {
		createdWith = "dev"
	}
	return format.State{
		Format:        1,
		CreatedWith:   createdWith,
		Agents:        map[string]format.AgentState{},
		Materialized:  []format.Materialized{},
		ExcludeBlocks: []format.ExcludeBlock{},
		MCPTrust:      map[string]string{},
		MCPDisabled:   []string{},
	}
}

// prepareRoot creates root or accepts it only when it is an empty directory.
func prepareRoot(root string) error {
	info, err := os.Stat(root)
	if err != nil {
		if os.IsNotExist(err) {
			return os.MkdirAll(root, 0o755)
		}
		return err
	}
	if !info.IsDir() {
		return dirNotEmptyError(root)
	}

	entries, err := os.ReadDir(root)
	if err != nil {
		return err
	}
	if len(entries) > 0 {
		return dirNotEmptyError(root)
	}
	return nil
}

func dirNotEmptyError(path string) *failure.Error {
	return failure.New(failure.CodeProjectDirNotEmpty, "error.project.dir_not_empty", map[string]string{"path": path})
}

func invalidName(name string) *failure.Error {
	return failure.New(failure.CodeProjectInvalidName, "error.project.invalid_name", map[string]string{"name": name})
}
