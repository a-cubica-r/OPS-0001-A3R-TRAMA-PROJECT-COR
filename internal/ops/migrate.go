package ops

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/failure"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/gitx"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/guard"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/materialize"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/migrate"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/store"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/urlnorm"
)

// Backup retention and naming.
const (
	BackupManifestFormat = 1
	backupKeep           = 5
	backupStampLayout    = "20060102-150405"
	backupDirName        = "backup"
)

var backupStampPattern = regexp.MustCompile(`^\d{8}-\d{6}$`)

// BackupFile maps one project-relative source to a file inside the backup.
type BackupFile struct {
	Source string `json:"source"`
	Backup string `json:"backup"`
}

// BackupManifest is the metadata written inside each backup folder.
type BackupManifest struct {
	Format    int          `json:"format"`
	CreatedAt string       `json:"createdAt"`
	Files     []BackupFile `json:"files"`
}

// Backup describes one created backup.
type Backup struct {
	Dir   string
	Files int
}

// CreateBackup copies state, manifest, knowledge and every cloned pointer into
// .trama/backup/<stamp>/ and keeps the five most recent own backups.
func CreateBackup(r gitx.Runner, root string, now time.Time) (Backup, error) {
	root, err := absoluteRoot(root)
	if err != nil {
		return Backup{}, err
	}
	base := filepath.Join(root, ".trama", backupDirName)
	if err := os.MkdirAll(base, 0o755); err != nil {
		return Backup{}, err
	}

	dir := ""
	for {
		candidate := filepath.Join(base, now.Format(backupStampLayout))
		if _, err := os.Stat(candidate); os.IsNotExist(err) {
			dir = candidate
			break
		}
		now = now.Add(time.Second)
	}
	if err := os.MkdirAll(filepath.Join(dir, "pointers"), 0o755); err != nil {
		return Backup{}, err
	}

	manifest := BackupManifest{Format: BackupManifestFormat, CreatedAt: now.Format(time.RFC3339)}
	add := func(source, backup string) error {
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(source)))
		if err != nil {
			if os.IsNotExist(err) {
				return nil
			}
			return err
		}
		if err := store.WriteRaw(filepath.Join(dir, filepath.FromSlash(backup)), data); err != nil {
			return err
		}
		manifest.Files = append(manifest.Files, BackupFile{Source: source, Backup: backup})
		return nil
	}

	for _, file := range []struct {
		source string
		backup string
	}{
		{".trama/state.json", "state.json"},
		{"loom/loom.json", "loom.json"},
		{"loom/knowledge/main/knowledge.json", "knowledge.json"},
	} {
		if err := add(file.source, file.backup); err != nil {
			return Backup{}, err
		}
	}

	for _, name := range manifestRepoNames(root) {
		source := "repos/" + name + "/.trama-loomref.json"
		if err := add(source, "pointers/"+name+".json"); err != nil {
			return Backup{}, err
		}
	}

	if err := store.WriteJSON(filepath.Join(dir, "manifest.json"), manifest); err != nil {
		return Backup{}, err
	}
	if err := pruneBackups(base); err != nil {
		return Backup{}, err
	}
	return Backup{Dir: dir, Files: len(manifest.Files)}, nil
}

// RestoreBackup copies every recorded file back. Pointers go through guard;
// project files use the atomic store.
func RestoreBackup(r gitx.Runner, root, dir string) error {
	root, err := absoluteRoot(root)
	if err != nil {
		return err
	}
	var manifest BackupManifest
	if err := store.ReadJSON(filepath.Join(dir, "manifest.json"), &manifest); err != nil {
		return err
	}
	for _, file := range manifest.Files {
		data, err := store.ReadRaw(filepath.Join(dir, filepath.FromSlash(file.Backup)))
		if err != nil {
			return err
		}
		source := filepath.Join(root, filepath.FromSlash(file.Source))
		if isPointerSource(file.Source) {
			g := guard.New(r, filepath.Dir(source))
			if err := g.RestorePointer(data); err != nil {
				return err
			}
			continue
		}
		if err := store.WriteRaw(source, data); err != nil {
			return err
		}
	}
	return nil
}

// manifestRepoNames reads the repo names without validating the manifest, so a
// backup works even while a migration is pending.
func manifestRepoNames(root string) []string {
	data, err := os.ReadFile(filepath.Join(root, "loom", "loom.json"))
	if err != nil {
		return nil
	}
	var manifest struct {
		Repos []struct {
			Name string `json:"name"`
		} `json:"repos"`
	}
	if json.Unmarshal(data, &manifest) != nil {
		return nil
	}
	names := make([]string, 0, len(manifest.Repos))
	for _, repo := range manifest.Repos {
		if repo.Name != "" {
			names = append(names, repo.Name)
		}
	}
	return names
}

// pruneBackups removes only folders that match the stamp pattern and contain a
// readable Trama backup manifest. Foreign folders are never touched.
func pruneBackups(base string) error {
	entries, err := os.ReadDir(base)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	var own []string
	for _, entry := range entries {
		if !entry.IsDir() || !backupStampPattern.MatchString(entry.Name()) {
			continue
		}
		var manifest BackupManifest
		if err := store.ReadJSON(filepath.Join(base, entry.Name(), "manifest.json"), &manifest); err != nil {
			continue
		}
		if manifest.Format > 0 {
			own = append(own, entry.Name())
		}
	}
	sort.Sort(sort.Reverse(sort.StringSlice(own)))
	for i := backupKeep; i < len(own); i++ {
		if err := os.RemoveAll(filepath.Join(base, own[i])); err != nil {
			return err
		}
	}
	return nil
}

func isPointerSource(source string) bool {
	return strings.HasPrefix(source, "repos/") && strings.HasSuffix(source, "/.trama-loomref.json")
}

// isPointerPath recognizes a pointer by name when the caller holds an absolute
// path (Pending reports absolute paths).
func isPointerPath(path string) bool {
	return filepath.Base(path) == ".trama-loomref.json"
}

// MigrateOptions are the inputs of project :migrate.
type MigrateOptions struct {
	Root        string
	DryRun      bool
	Interactive bool
	URLPolicy   urlnorm.Policy
	Now         time.Time
}

// MigrateFile is one file of the migration plan.
type MigrateFile struct {
	Kind string
	Path string
	From int
	To   int
}

// MigrateResult reports the plan, the backup and the re-materialization.
type MigrateResult struct {
	Backup       string
	Files        []MigrateFile
	Migrated     int
	UpToDate     bool
	Agents       int
	Entries      int
	Warnings     []materialize.Warning
	PushWarnings []Warning
	// NetworkPending reports that --dry-run skipped the remote check, which
	// will run when the migration is applied.
	NetworkPending bool
}

// MigrateProject backs up the project and applies every pending migration.
// It refuses a dirty or behind loom, and restores the backup on a write error.
func MigrateProject(r gitx.Runner, opts MigrateOptions) (MigrateResult, error) {
	root, err := absoluteRoot(opts.Root)
	if err != nil {
		return MigrateResult{}, err
	}
	loom := filepath.Join(root, "loom")

	loomURL, err := loomRemote(r, loom)
	if err != nil {
		return MigrateResult{}, err
	}
	dirty, err := loomDirty(r, loom)
	if err != nil {
		return MigrateResult{}, err
	}
	if dirty {
		return MigrateResult{}, failure.New(failure.CodeLoomDirty, "error.loom.dirty", nil)
	}
	if !opts.DryRun {
		if _, err := r.Run(context.Background(), loom, gitx.Opts{Network: true, Interactive: opts.Interactive},
			"fetch", "origin"); err != nil {
			return MigrateResult{}, err
		}
		branch, err := currentBranch(r, loom)
		if err != nil {
			return MigrateResult{}, err
		}
		if ref := remoteRef(r, loom, branch); ref != "" {
			if _, behind, err := aheadBehind(r, loom, ref); err != nil {
				return MigrateResult{}, err
			} else if behind > 0 {
				return MigrateResult{}, loomBehindError()
			}
		}
	}

	files, err := migrate.Default().PendingProject(root)
	if err != nil {
		return MigrateResult{}, err
	}
	var pending []migrate.FileStatus
	for _, file := range files {
		if file.Status == migrate.Newer {
			return MigrateResult{}, failure.New(failure.CodeFormatNewer, "error.format.newer", map[string]string{
				"file":      file.Path,
				"found":     itoa(file.Found),
				"supported": itoa(file.Supported),
			})
		}
		if file.Status == migrate.NeedsMigration {
			pending = append(pending, file)
		}
	}

	result := MigrateResult{}
	type change struct {
		file migrate.FileStatus
		data []byte
	}
	var changes []change
	for _, file := range pending {
		raw, err := store.ReadRaw(file.Path)
		if err != nil {
			return result, err
		}
		out, changed, err := migrate.Default().Run(file.Kind, raw)
		if err != nil {
			return result, err
		}
		if !changed {
			continue
		}
		if err := validateMigrated(out, file.Supported); err != nil {
			return result, err
		}
		changes = append(changes, change{file: file, data: out})
		result.Files = append(result.Files, MigrateFile{
			Kind: file.Kind, Path: file.Path, From: file.Found, To: file.Supported,
		})
	}
	if len(changes) == 0 {
		result.UpToDate = true
		return result, nil
	}
	result.Migrated = len(changes)
	if opts.DryRun {
		result.NetworkPending = true
		return result, nil
	}

	now := opts.Now
	if now.IsZero() {
		now = time.Now()
	}
	backup, err := CreateBackup(r, root, now)
	if err != nil {
		return result, err
	}
	result.Backup = backup.Dir
	fail := func() (MigrateResult, error) {
		_ = RestoreBackup(r, root, backup.Dir)
		return result, restoreFailure(backup.Dir)
	}

	for _, change := range changes {
		if isPointerPath(change.file.Path) {
			continue
		}
		if err := store.WriteRaw(change.file.Path, change.data); err != nil {
			return fail()
		}
	}

	type pointerCommit struct {
		guard *guard.Guard
	}
	var commits []pointerCommit
	for _, change := range changes {
		if !isPointerPath(change.file.Path) {
			continue
		}
		g := guard.New(r, filepath.Dir(change.file.Path))
		g.AllowPrompt(opts.Interactive)
		g.SetURLPolicy(opts.URLPolicy)
		changed, err := g.WriteMigratedPointer(change.data, loomURL)
		if err != nil {
			return fail()
		}
		if changed {
			commits = append(commits, pointerCommit{guard: g})
		}
	}
	for _, commit := range commits {
		if err := commit.guard.CommitPointer(guard.SubjectMigrate); err != nil {
			return fail()
		}
		pushed, reason, err := commit.guard.PushIfLocked()
		if err != nil {
			return fail()
		}
		if !pushed && reason != "" {
			result.PushWarnings = append(result.PushWarnings,
				Warning{Code: guard.WarningPushSkipped, Reason: reason})
		}
	}

	linked, err := LinkProject(r, ProjectLinkOptions{
		Root:                 root,
		Missing:              MissingAbort,
		URLPolicy:            opts.URLPolicy,
		SkipMissing:          true,
		TolerateMissingRepos: true,
	})
	if err != nil {
		return result, err
	}
	result.Agents = linked.Agents
	result.Entries = linked.Entries
	result.Warnings = linked.Warnings
	return result, nil
}

func validateMigrated(data []byte, supported int) error {
	var header struct {
		Format int `json:"format"`
	}
	if err := json.Unmarshal(data, &header); err != nil || header.Format != supported {
		return failure.New(failure.CodeFormatInvalid, "error.format.invalid",
			map[string]string{"file": "migration"})
	}
	return nil
}

func itoa(value int) string {
	return strconv.Itoa(value)
}

// restoreFailure is the recovery error wrapper of project :migrate.
func restoreFailure(backup string) *failure.Error {
	return failure.New(failure.CodeMigrateFailed, "error.migrate.failed",
		map[string]string{"backup": backup})
}
