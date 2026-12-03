package ops

import (
	"context"
	"path/filepath"
	"strings"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/failure"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/format"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/gitx"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/materialize"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/store"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/urlnorm"
)

// LoomPullOptions are the inputs of loom :pull.
type LoomPullOptions struct {
	Root        string
	Interactive bool
	MCP         MCPOptions
	URLPolicy   urlnorm.Policy
}

// LoomPullResult reports what loom :pull integrated and re-materialized.
type LoomPullResult struct {
	Branch       string
	Updated      bool
	UpToDate     bool
	Agents       int
	Entries      int
	NewRepos     []string
	RemovedRepos []string
	Warnings     []materialize.Warning
}

// PullLoom fast-forwards the loom and re-materializes the active agents. It
// never clones new repos and never discards a clone of a removed one.
func PullLoom(r gitx.Runner, opts LoomPullOptions) (LoomPullResult, error) {
	root, err := absoluteRoot(opts.Root)
	if err != nil {
		return LoomPullResult{}, err
	}
	loom := filepath.Join(root, "loom")
	if _, err := loomRemote(r, loom); err != nil {
		return LoomPullResult{}, err
	}

	oldManifest, err := readLoom(loom, opts.URLPolicy)
	if err != nil {
		return LoomPullResult{}, err
	}
	dirty, err := loomDirty(r, loom)
	if err != nil {
		return LoomPullResult{}, err
	}
	if dirty {
		return LoomPullResult{}, failure.New(failure.CodeLoomDirty, "error.loom.dirty", nil)
	}
	branch, err := currentBranch(r, loom)
	if err != nil {
		return LoomPullResult{}, err
	}
	result := LoomPullResult{Branch: branch}

	if _, err := r.Run(context.Background(), loom, gitx.Opts{Network: true, Interactive: opts.Interactive},
		"fetch", "origin"); err != nil {
		return result, err
	}

	ref := remoteRef(r, loom, branch)
	if ref == "" {
		result.UpToDate = true
		return result, nil
	}
	_, behind, err := aheadBehind(r, loom, ref)
	if err != nil {
		return result, err
	}
	if behind == 0 {
		result.UpToDate = true
		return result, nil
	}

	if err := validateRemoteFormats(r, loom, ref, opts.URLPolicy); err != nil {
		return result, err
	}
	if _, err := r.Run(context.Background(), loom, gitx.Opts{}, "merge", "--ff-only", ref); err != nil {
		return result, failure.New(failure.CodeLoomDiverged, "error.loom.diverged", nil)
	}
	result.Updated = true

	manifest, err := readLoom(loom, opts.URLPolicy)
	if err != nil {
		return result, err
	}
	names := make([]string, 0, len(manifest.Repos))
	for _, repo := range manifest.Repos {
		names = append(names, repo.Name)
	}
	result.NewRepos = missingRepos(root, addedRepos(oldManifest, names))
	removed := removedRepos(oldManifest, manifest)
	if len(removed) > 0 {
		if err := undoRemovedRepos(r, root, loom, removed); err != nil {
			return result, err
		}
		result.RemovedRepos = removed
	}

	linked, err := LinkProject(r, ProjectLinkOptions{
		Root:                 root,
		Missing:              MissingAbort,
		MCP:                  opts.MCP,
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

// loomDirty reports any tracked or untracked change in the loom.
func loomDirty(r gitx.Runner, loom string) (bool, error) {
	res, err := r.Run(context.Background(), loom, gitx.Opts{},
		"status", "--porcelain", "--untracked-files=all")
	if err != nil {
		return false, err
	}
	return strings.TrimSpace(res.Stdout) != "", nil
}

// validateRemoteFormats reads the manifest and knowledge from the remote ref
// before integrating anything, so a newer format leaves the tree untouched.
func validateRemoteFormats(r gitx.Runner, loom, ref string, policy urlnorm.Policy) error {
	data, err := gitShow(r, loom, ref, "loom.json")
	if err != nil {
		return err
	}
	var manifest format.Manifest
	if err := store.DecodeFormatted(data, "loom.json", format.SupportedManifestFormat, &manifest); err != nil {
		return err
	}
	if err := manifest.ValidateWith(policy); err != nil {
		return err
	}

	const knowledgeFile = "knowledge/main/knowledge.json"
	data, err = gitShow(r, loom, ref, knowledgeFile)
	if err != nil {
		return err
	}
	var knowledge format.Knowledge
	if err := store.DecodeFormatted(data, knowledgeFile, format.SupportedKnowledgeFormat, &knowledge); err != nil {
		return err
	}
	return knowledge.Validate()
}

// gitShow reads one file from a commit without touching the working tree.
func gitShow(r gitx.Runner, dir, ref, file string) ([]byte, error) {
	res, err := r.Run(context.Background(), dir, gitx.Opts{}, "show", ref+":"+file)
	if err != nil {
		return nil, failure.New(failure.CodeFormatInvalid, "error.format.invalid",
			map[string]string{"file": file})
	}
	return []byte(res.Stdout), nil
}

// addedRepos returns the names in names that were not in the old manifest.
func addedRepos(before format.Manifest, names []string) []string {
	known := make(map[string]bool, len(before.Repos))
	for _, repo := range before.Repos {
		known[repo.Name] = true
	}
	var added []string
	for _, name := range names {
		if !known[name] {
			added = append(added, name)
		}
	}
	return added
}

// removedRepos lists the names present before the pull and absent after it.
func removedRepos(before, after format.Manifest) []string {
	current := make(map[string]bool, len(after.Repos))
	for _, repo := range after.Repos {
		current[repo.Name] = true
	}
	var removed []string
	for _, repo := range before.Repos {
		if !current[repo.Name] {
			removed = append(removed, repo.Name)
		}
	}
	return removed
}

// undoRemovedRepos undoes only the materializations recorded for each removed
// repo; the clone is never deleted.
func undoRemovedRepos(r gitx.Runner, root, loom string, removed []string) error {
	st, err := loadState(root)
	if err != nil {
		return err
	}
	m := materialize.New(root, loom, r)
	for _, name := range removed {
		if _, err := m.UndoRepo(name, &st); err != nil {
			return err
		}
	}
	return saveState(root, st)
}
