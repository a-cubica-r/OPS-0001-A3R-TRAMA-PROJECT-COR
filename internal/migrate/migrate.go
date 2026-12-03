// Package migrate applies the numbered format migrations of each file type.
//
// A Migration goes from N to N+1, so a chain applies in order until the
// supported format. The registry is data (a table per kind), empty in v1.
package migrate

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/failure"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/format"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/store"
)

// File kinds understood by the registry.
const (
	KindManifest  = "loom"
	KindKnowledge = "knowledge"
	KindPointer   = "pointer"
	KindState     = "state"
	KindConfig    = "config"
)

// Migration upgrades a document from From to From+1.
type Migration struct {
	From  int
	Apply func([]byte) ([]byte, error)
}

// Status is the result of Check or Pending.
type Status int

const (
	UpToDate Status = iota
	NeedsMigration
	Newer
)

// Registry holds the supported format and the migrations of each kind.
type Registry struct {
	supported  map[string]int
	migrations map[string]map[int]Migration
}

// NewRegistry returns a registry with the v1 formats and no migrations.
func NewRegistry() *Registry {
	return &Registry{
		supported: map[string]int{
			KindManifest:  format.SupportedManifestFormat,
			KindKnowledge: format.SupportedKnowledgeFormat,
			KindPointer:   format.SupportedPointerFormat,
			KindState:     format.SupportedStateFormat,
			KindConfig:    1, // config.SupportedFormat; kept here to avoid a cycle
		},
		migrations: map[string]map[int]Migration{},
	}
}

// SetSupported overrides the supported format of kind (tests inject new kinds).
func (r *Registry) SetSupported(kind string, supported int) {
	r.supported[kind] = supported
}

// Supported returns the supported format of kind, or zero when unknown.
func (r *Registry) Supported(kind string) int {
	return r.supported[kind]
}

// Add registers one migration for kind.
func (r *Registry) Add(kind string, migration Migration) error {
	if migration.From <= 0 || migration.Apply == nil {
		return fmt.Errorf("migrate: invalid migration from %d", migration.From)
	}
	if r.migrations[kind] == nil {
		r.migrations[kind] = map[int]Migration{}
	}
	if _, exists := r.migrations[kind][migration.From]; exists {
		return fmt.Errorf("migrate: duplicate migration for %s from %d", kind, migration.From)
	}
	r.migrations[kind][migration.From] = migration
	return nil
}

// Check reports whether found needs migrations, is current or is newer.
func (r *Registry) Check(kind string, found int) (Status, error) {
	supported, ok := r.supported[kind]
	if !ok {
		return 0, formatInvalid(kind)
	}
	if found <= 0 {
		return 0, formatInvalid(kind)
	}
	if found > supported {
		return 0, formatNewer(kind, found, supported)
	}
	if found < supported {
		return NeedsMigration, nil
	}
	return UpToDate, nil
}

// Run applies the migrations from the document's format up to the supported
// one. It reports whether the bytes changed.
func (r *Registry) Run(kind string, data []byte) ([]byte, bool, error) {
	supported, ok := r.supported[kind]
	if !ok {
		return nil, false, formatInvalid(kind)
	}

	var header struct {
		Format int `json:"format"`
	}
	if err := json.Unmarshal(data, &header); err != nil || header.Format <= 0 {
		return nil, false, formatInvalid(kind)
	}
	if header.Format > supported {
		return nil, false, formatNewer(kind, header.Format, supported)
	}

	out := data
	changed := false
	for current := header.Format; current < supported; current++ {
		migration, ok := r.migrations[kind][current]
		if !ok {
			return nil, false, missingMigration(kind, current)
		}
		next, err := migration.Apply(out)
		if err != nil {
			return nil, false, err
		}

		var nextHeader struct {
			Format int `json:"format"`
		}
		if err := json.Unmarshal(next, &nextHeader); err != nil || nextHeader.Format != current+1 {
			return nil, false, brokenMigration(kind, current)
		}

		out = next
		changed = true
	}

	return out, changed, nil
}

// RunFile migrates path and writes it atomically only when the bytes changed.
func (r *Registry) RunFile(kind, path string) (bool, error) {
	data, err := store.ReadRaw(path)
	if err != nil {
		return false, err
	}

	out, changed, err := r.Run(kind, data)
	if err != nil {
		return false, err
	}
	if !changed {
		return false, nil
	}

	if err := store.WriteRaw(path, out); err != nil {
		return false, err
	}
	return true, nil
}

var defaultRegistry = NewRegistry()

// Default returns the registry used by the package-level functions.
func Default() *Registry {
	return defaultRegistry
}

// SetDefault replaces the default registry and returns a restore function.
// Tests inject a registry with fictitious migrations; production never calls it.
func SetDefault(registry *Registry) func() {
	old := defaultRegistry
	defaultRegistry = registry
	return func() { defaultRegistry = old }
}

// Check uses the v1 registry.
func Check(kind string, found int) (Status, error) {
	return defaultRegistry.Check(kind, found)
}

// Run uses the v1 registry.
func Run(kind string, data []byte) ([]byte, bool, error) {
	return defaultRegistry.Run(kind, data)
}

// RunFile uses the v1 registry.
func RunFile(kind, path string) (bool, error) {
	return defaultRegistry.RunFile(kind, path)
}

// FileStatus is one file inspected by Pending.
type FileStatus struct {
	Kind      string
	Path      string
	Found     int
	Supported int
	Status    Status
}

// Pending inspects the state, manifest, knowledge, cloned-repo pointers and the
// optional global config. A missing pointer or config is skipped; a newer file
// is reported as Status Newer instead of an error.
func (r *Registry) Pending(root, configPath string) ([]FileStatus, error) {
	root, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}

	var files []FileStatus
	state, _, _, err := r.pendingFile(KindState, filepath.Join(root, ".trama", "state.json"), true)
	if err != nil {
		return nil, err
	}
	files = append(files, state)

	manifest, manifestData, _, err := r.pendingFile(KindManifest, filepath.Join(root, "loom", "loom.json"), true)
	if err != nil {
		return nil, err
	}
	files = append(files, manifest)

	knowledge, _, _, err := r.pendingFile(KindKnowledge,
		filepath.Join(root, "loom", "knowledge", "main", "knowledge.json"), true)
	if err != nil {
		return nil, err
	}
	files = append(files, knowledge)

	var header struct {
		Repos []struct {
			Name string `json:"name"`
		} `json:"repos"`
	}
	if len(manifestData) > 0 && json.Unmarshal(manifestData, &header) == nil {
		for _, repo := range header.Repos {
			dir := filepath.Join(root, "repos", repo.Name)
			if info, statErr := os.Stat(dir); statErr != nil || !info.IsDir() {
				continue
			}
			pointer, _, ok, err := r.pendingFile(KindPointer,
				filepath.Join(dir, ".trama-loomref.json"), false)
			if err != nil || !ok {
				continue
			}
			files = append(files, pointer)
		}
	}

	if configPath != "" {
		config, _, ok, err := r.pendingFile(KindConfig, configPath, false)
		if err == nil && ok {
			files = append(files, config)
		}
	}
	return files, nil
}

// PendingProject is Pending without the global configuration.
func (r *Registry) PendingProject(root string) ([]FileStatus, error) {
	return r.Pending(root, "")
}

func (r *Registry) pendingFile(kind, path string, required bool) (FileStatus, []byte, bool, error) {
	data, err := store.ReadRaw(path)
	if err != nil {
		if failure.Is(err, failure.CodeStoreNotFound) && !required {
			return FileStatus{}, nil, false, nil
		}
		return FileStatus{}, nil, false, err
	}

	var header struct {
		Format int `json:"format"`
	}
	if err := json.Unmarshal(data, &header); err != nil || header.Format <= 0 {
		return FileStatus{}, nil, false, formatInvalid(kind)
	}
	supported, ok := r.supported[kind]
	if !ok {
		return FileStatus{}, nil, false, formatInvalid(kind)
	}

	status := UpToDate
	switch {
	case header.Format > supported:
		status = Newer
	case header.Format < supported:
		status = NeedsMigration
	}
	return FileStatus{
		Kind: kind, Path: path, Found: header.Format, Supported: supported, Status: status,
	}, data, true, nil
}

// EnsureNoPending refuses a write command when a project file needs a
// migration, or when one is newer than this binary understands.
func EnsureNoPending(root string) error {
	files, err := Default().PendingProject(root)
	if err != nil {
		return err
	}
	for _, file := range files {
		if file.Status == Newer {
			return failure.New(failure.CodeFormatNewer, "error.format.newer", map[string]string{
				"file":      file.Path,
				"found":     strconv.Itoa(file.Found),
				"supported": strconv.Itoa(file.Supported),
			})
		}
	}
	var pending []string
	for _, file := range files {
		if file.Status == NeedsMigration {
			pending = append(pending, fmt.Sprintf("%s (%d->%d)", file.Path, file.Found, file.Supported))
		}
	}
	if len(pending) > 0 {
		return failure.New(failure.CodeMigratePending, "error.migrate.pending", map[string]string{
			"files": strings.Join(pending, ", "),
		})
	}
	return nil
}

func formatInvalid(kind string) *failure.Error {
	return failure.New(failure.CodeFormatInvalid, "error.format.invalid", map[string]string{"file": kind})
}

func formatNewer(kind string, found, supported int) *failure.Error {
	return failure.New(failure.CodeFormatNewer, "error.format.newer", map[string]string{
		"file":      kind,
		"found":     strconv.Itoa(found),
		"supported": strconv.Itoa(supported),
	})
}

func missingMigration(kind string, from int) *failure.Error {
	return failure.New(failure.CodeMigrateMissing, "error.migrate.missing", map[string]string{
		"kind": kind,
		"from": strconv.Itoa(from),
	})
}

func brokenMigration(kind string, from int) *failure.Error {
	return failure.New(failure.CodeMigrateBroken, "error.migrate.broken", map[string]string{
		"kind": kind,
		"from": strconv.Itoa(from),
	})
}
