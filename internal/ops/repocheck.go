package ops

import (
	"context"
	"os"
	"path/filepath"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/format"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/gitx"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/store"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/urlnorm"
)

// Repo check states. They are part of the observable contract.
const (
	CheckOK          = "ok"
	CheckMissing     = "missing"
	CheckForeign     = "foreign"
	CheckInvalid     = "invalid"
	CheckUnreachable = "unreachable"
	CheckNoClone     = "no-clone"
)

// RepoCheckOptions are the inputs of repo :check.
type RepoCheckOptions struct {
	Root        string
	Interactive bool
	URLPolicy   urlnorm.Policy
}

// RepoCheckStatus is one row of repo :check.
type RepoCheckStatus struct {
	Name   string
	Branch string
	State  string
	Loom   string // pointer loom URL when State is foreign
}

// RepoCheckResult is the table of repo :check. OK is true when every state is
// ok or no-clone, which is also the CLI exit code rule.
type RepoCheckResult struct {
	Repos []RepoCheckStatus
	OK    bool
}

// CheckRepos reads each cloned repo's remote pointer without touching its
// working tree. A failed fetch only marks that repo unreachable.
func CheckRepos(r gitx.Runner, opts RepoCheckOptions) (RepoCheckResult, error) {
	root, err := absoluteRoot(opts.Root)
	if err != nil {
		return RepoCheckResult{}, err
	}
	manifest, loom, err := loadManifest(root, opts.URLPolicy)
	if err != nil {
		return RepoCheckResult{}, err
	}
	if len(manifest.Repos) == 0 {
		return RepoCheckResult{OK: true}, nil
	}

	loomURL, err := loomRemote(r, loom)
	if err != nil {
		return RepoCheckResult{}, err
	}
	normalizedLoom, err := urlnorm.NormalizeWith(loomURL, opts.URLPolicy)
	if err != nil {
		return RepoCheckResult{}, err
	}

	result := RepoCheckResult{OK: true}
	for _, repo := range manifest.Repos {
		status := RepoCheckStatus{Name: repo.Name, Branch: repo.Branch}
		dir := filepath.Join(root, "repos", repo.Name)
		if info, err := os.Stat(dir); err != nil || !info.IsDir() {
			status.State = CheckNoClone
			result.Repos = append(result.Repos, status)
			continue
		}

		status.State, status.Loom = checkRepoPointer(r, dir, repo, normalizedLoom, opts)
		if status.State != CheckOK && status.State != CheckNoClone {
			result.OK = false
		}
		result.Repos = append(result.Repos, status)
	}
	return result, nil
}

// checkRepoPointer fetches the manifest branch from the manifest URL into
// FETCH_HEAD and reads the pointer from there, leaving the worktree alone.
func checkRepoPointer(r gitx.Runner, dir string, repo format.Repo, normalizedLoom string, opts RepoCheckOptions) (string, string) {
	ctx := context.Background()
	if _, err := r.Run(ctx, dir, gitx.Opts{Network: true, Interactive: opts.Interactive},
		"fetch", "--", repo.URL, repo.Branch); err != nil {
		return CheckUnreachable, ""
	}

	const pointerFile = ".trama-loomref.json"
	if _, err := r.Run(ctx, dir, gitx.Opts{}, "cat-file", "-e", "FETCH_HEAD:"+pointerFile); err != nil {
		return CheckMissing, ""
	}
	res, err := r.Run(ctx, dir, gitx.Opts{}, "show", "FETCH_HEAD:"+pointerFile)
	if err != nil {
		return CheckInvalid, ""
	}

	var pointer format.Pointer
	if err := store.DecodeFormatted([]byte(res.Stdout), pointerFile, format.SupportedPointerFormat, &pointer); err != nil {
		return CheckInvalid, ""
	}
	if err := pointer.ValidateWith(opts.URLPolicy); err != nil {
		return CheckInvalid, ""
	}
	normalized, err := urlnorm.NormalizeWith(pointer.Loom, opts.URLPolicy)
	if err != nil || normalized != normalizedLoom {
		return CheckForeign, pointer.Loom
	}
	return CheckOK, ""
}
