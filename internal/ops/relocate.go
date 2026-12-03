package ops

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/failure"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/format"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/gitx"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/guard"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/store"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/urlnorm"
)

// WarningRelocateMissingClone reports the repos whose pointer could not be
// rewritten because they have no local clone.
const WarningRelocateMissingClone = "W_RELOCATE_MISSING_CLONE"

// LoomRelocateOptions are the inputs of loom :relocate.
type LoomRelocateOptions struct {
	Root        string
	URL         string
	From        string
	DryRun      bool
	Interactive bool
	URLPolicy   urlnorm.Policy
}

// LoomRelocateResult reports the new URL and the pointers that were rewritten
// (or would be, with --dry-run).
type LoomRelocateResult struct {
	URL      string
	From     string
	Repos    []string
	Missing  []string
	Changed  bool
	DryRun   bool
	Warnings []Warning
}

// RelocateLoom changes the loom origin and rewrites every repo pointer that
// pointed to the old URL. It never pushes the loom. The pending mark in the
// state lets an interrupted run resume with the same new URL.
func RelocateLoom(r gitx.Runner, opts LoomRelocateOptions) (LoomRelocateResult, error) {
	root, err := absoluteRoot(opts.Root)
	if err != nil {
		return LoomRelocateResult{}, err
	}
	manifest, loom, err := loadManifest(root, opts.URLPolicy)
	if err != nil {
		return LoomRelocateResult{}, err
	}
	if _, err := urlnorm.NormalizeWith(opts.URL, opts.URLPolicy); err != nil {
		return LoomRelocateResult{}, err
	}
	st, err := loadState(root)
	if err != nil {
		return LoomRelocateResult{}, err
	}
	current, err := loomRemote(r, loom)
	if err != nil {
		return LoomRelocateResult{}, err
	}

	if opts.From != "" {
		if _, err := urlnorm.NormalizeWith(opts.From, opts.URLPolicy); err != nil {
			return LoomRelocateResult{}, err
		}
	}
	oldURL := current
	if st.PendingRelocation != nil {
		if !sameURL(st.PendingRelocation.New, opts.URL, opts.URLPolicy) {
			return LoomRelocateResult{}, failure.New(failure.CodeRepoBusy, "error.repo.busy",
				map[string]string{"state": "pending-relocation"})
		}
		oldURL = st.PendingRelocation.Old
	} else if opts.From != "" {
		oldURL = opts.From
	}

	result := LoomRelocateResult{URL: opts.URL, From: oldURL, DryRun: opts.DryRun}
	type planned struct {
		repo string
		dir  string
	}
	var targets []planned
	for _, repo := range manifest.Repos {
		dir := filepath.Join(root, "repos", repo.Name)
		info, err := os.Stat(dir)
		if err != nil || !info.IsDir() {
			result.Missing = append(result.Missing, repo.Name)
			continue
		}
		state, err := gitx.State(r, dir)
		if err != nil {
			return result, err
		}
		if state != gitx.Clean {
			return result, failure.New(failure.CodeRepoBusy, "error.repo.busy",
				map[string]string{"state": string(state)})
		}
		pointer, err := readPointerFile(filepath.Join(dir, ".trama-loomref.json"), opts.URLPolicy)
		if err != nil {
			if failure.Is(err, failure.CodePointerMissing) {
				targets = append(targets, planned{repo: repo.Name, dir: dir})
				result.Repos = append(result.Repos, repo.Name)
				continue
			}
			return result, err
		}
		if sameURL(pointer.Loom, opts.URL, opts.URLPolicy) {
			continue
		}
		if !sameURL(pointer.Loom, oldURL, opts.URLPolicy) {
			return result, failure.New(failure.CodePointerForeign, "error.pointer.foreign",
				map[string]string{"loom": pointer.Loom})
		}
		targets = append(targets, planned{repo: repo.Name, dir: dir})
		result.Repos = append(result.Repos, repo.Name)
	}

	if len(result.Missing) > 0 {
		result.Warnings = append(result.Warnings, Warning{
			Code:   WarningRelocateMissingClone,
			Params: map[string]string{"repos": strings.Join(result.Missing, ", ")},
		})
	}
	if opts.DryRun {
		return result, nil
	}

	if !sameURL(current, opts.URL, opts.URLPolicy) && st.PendingRelocation == nil && !sameURL(oldURL, opts.URL, opts.URLPolicy) {
		st.PendingRelocation = &format.PendingRelocation{Old: oldURL, New: opts.URL}
		if err := saveState(root, st); err != nil {
			return result, err
		}
	}
	if !sameURL(current, opts.URL, opts.URLPolicy) {
		if _, err := r.Run(context.Background(), loom, gitx.Opts{Interactive: opts.Interactive},
			"remote", "set-url", "origin", opts.URL); err != nil {
			return result, err
		}
		result.Changed = true
	}
	for _, target := range targets {
		g := guard.New(r, target.dir)
		g.AllowPrompt(opts.Interactive)
		g.SetURLPolicy(opts.URLPolicy)
		changed, err := g.RelocatePointer(oldURL, opts.URL)
		if err != nil {
			return result, err
		}
		if !changed {
			continue
		}
		if err := g.CommitPointer(guard.SubjectRelocate); err != nil {
			return result, err
		}
		result.Changed = true
		pushed, reason, err := g.PushIfLocked()
		if err != nil {
			return result, err
		}
		if !pushed && reason != "" {
			result.Warnings = append(result.Warnings, Warning{Code: guard.WarningPushSkipped, Reason: reason})
		}
	}
	if st.PendingRelocation != nil {
		st.PendingRelocation = nil
		if err := saveState(root, st); err != nil {
			return result, err
		}
	}
	return result, nil
}

// RepoRelocateOptions are the inputs of repo :relocate.
type RepoRelocateOptions struct {
	Root      string
	Name      string
	URL       string
	URLPolicy urlnorm.Policy
}

// RepoRelocateResult reports the old and new URL and whether a clone moved.
type RepoRelocateResult struct {
	Name    string
	OldURL  string
	NewURL  string
	Clone   bool
	Changed bool
}

// RelocateRepo updates the manifest URL and the clone origin of one repo. It
// never touches the working tree.
func RelocateRepo(r gitx.Runner, opts RepoRelocateOptions) (RepoRelocateResult, error) {
	root, err := absoluteRoot(opts.Root)
	if err != nil {
		return RepoRelocateResult{}, err
	}
	manifest, loom, err := loadManifest(root, opts.URLPolicy)
	if err != nil {
		return RepoRelocateResult{}, err
	}
	index := -1
	for i := range manifest.Repos {
		if manifest.Repos[i].Name == opts.Name {
			index = i
			break
		}
	}
	if index < 0 {
		return RepoRelocateResult{}, repoNotFound(opts.Name)
	}
	normalized, err := urlnorm.NormalizeWith(opts.URL, opts.URLPolicy)
	if err != nil {
		return RepoRelocateResult{}, err
	}
	for i, repo := range manifest.Repos {
		other, err := urlnorm.NormalizeWith(repo.URL, opts.URLPolicy)
		if err != nil {
			return RepoRelocateResult{}, err
		}
		if other == normalized {
			if i == index {
				return RepoRelocateResult{}, repoExists(opts.Name)
			}
			return RepoRelocateResult{}, repoExists(repo.Name)
		}
	}

	result := RepoRelocateResult{Name: opts.Name, OldURL: manifest.Repos[index].URL, NewURL: opts.URL}
	dir := filepath.Join(root, "repos", opts.Name)
	if info, err := os.Stat(dir); err == nil && info.IsDir() {
		if _, err := r.Run(context.Background(), dir, gitx.Opts{},
			"remote", "set-url", "origin", opts.URL); err != nil {
			return result, err
		}
		result.Clone = true
	}
	manifest.Repos[index].URL = opts.URL
	if err := manifest.ValidateWith(opts.URLPolicy); err != nil {
		return result, err
	}
	if err := store.WriteJSON(filepath.Join(loom, "loom.json"), manifest); err != nil {
		return result, err
	}
	result.Changed = true
	return result, nil
}

// readPointerFile reads and validates a Trama pointer.
func readPointerFile(path string, policy urlnorm.Policy) (format.Pointer, error) {
	var pointer format.Pointer
	if err := store.ReadFormatted(path, format.SupportedPointerFormat, &pointer); err != nil {
		if failure.Is(err, failure.CodeStoreNotFound) {
			return format.Pointer{}, failure.New(failure.CodePointerMissing, "error.pointer.missing", nil)
		}
		if failure.Is(err, failure.CodeFormatNewer) {
			return format.Pointer{}, err
		}
		return format.Pointer{}, failure.New(failure.CodePointerNotOurs, "error.pointer.not_ours", nil)
	}
	if err := pointer.ValidateWith(policy); err != nil {
		if failure.Is(err, failure.CodeFormatNewer) {
			return format.Pointer{}, err
		}
		return format.Pointer{}, failure.New(failure.CodePointerNotOurs, "error.pointer.not_ours", nil)
	}
	return pointer, nil
}
