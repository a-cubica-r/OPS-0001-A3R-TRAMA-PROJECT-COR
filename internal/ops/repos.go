package ops

import (
	"context"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/failure"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/format"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/gitx"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/guard"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/store"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/urlnorm"
)

// WarningPublicRepoPrivateLoom is the G-7 heuristic notice: the repo answered
// without credentials and the loom did not.
const WarningPublicRepoPrivateLoom = "W_PUBLIC_REPO_PRIVATE_LOOM"

// Warning is a non-blocking notice produced by a repo use case.
type Warning struct {
	Code   string
	Reason string
	Params map[string]string
}

// RepoOptions are the inputs of repo :list, repo :remove and repo :fetch.
type RepoOptions struct {
	Root        string
	Name        string
	Interactive bool
	URLPolicy   urlnorm.Policy
	Only        []string // repo :fetch filter; empty means every manifest repo
}

// AddRepoOptions are the inputs of repo :add.
type AddRepoOptions struct {
	Root        string
	Name        string
	URL         string
	Interactive bool
	URLPolicy   urlnorm.Policy
}

// AddRepoResult reports the clone, its branch and any non-blocking notices.
type AddRepoResult struct {
	Name     string
	Path     string
	Branch   string
	Adopted  bool
	Warnings []Warning
}

// RepoStatus is one line of repo :list.
type RepoStatus struct {
	Name   string
	URL    string
	Branch string
	Clone  bool
}

// RemoveRepoResult reports what repo :remove did.
type RemoveRepoResult struct {
	Name           string
	Path           string
	CloneKept      bool
	PointerRemoved bool
	Warnings       []Warning
}

// FetchResult is one clone attempted by repo :fetch or project :join.
type FetchResult struct {
	Name   string
	Path   string
	Cloned bool
	Err    error
}

// AddRepo clones the repository into repos/, writes the pointer with a scoped
// commit, records it in the manifest and pushes only under the push lock. An
// existing clone of the same URL is adopted instead of cloned again.
func AddRepo(r gitx.Runner, opts AddRepoOptions) (AddRepoResult, error) {
	root, err := absoluteRoot(opts.Root)
	if err != nil {
		return AddRepoResult{}, err
	}
	manifest, loom, err := loadManifest(root, opts.URLPolicy)
	if err != nil {
		return AddRepoResult{}, err
	}

	normalized, err := urlnorm.NormalizeWith(opts.URL, opts.URLPolicy)
	if err != nil {
		return AddRepoResult{}, err
	}
	name := opts.Name
	if name == "" {
		name = path.Base(normalized)
	}
	if !format.SafeName(name) {
		return AddRepoResult{}, invalidRepoName(name)
	}
	if err := checkDuplicates(manifest, name, normalized, opts.URLPolicy); err != nil {
		return AddRepoResult{}, err
	}

	loomURL, err := loomRemote(r, loom)
	if err != nil {
		return AddRepoResult{}, err
	}

	dir := filepath.Join(root, "repos", name)
	adopted := false
	info, err := os.Stat(dir)
	switch {
	case err == nil && info.IsDir():
		if err := checkExistingClone(r, dir, name, normalized, opts.URLPolicy); err != nil {
			return AddRepoResult{}, err
		}
		adopted = true
	case err == nil:
		return AddRepoResult{}, repoExists(name)
	case os.IsNotExist(err):
		if err := ensureLoomIdentity(r, loom); err != nil {
			return AddRepoResult{}, err
		}
		if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
			return AddRepoResult{}, err
		}
		if err := cloneRepo(r, root, opts.URL, dir, opts.Interactive); err != nil {
			return AddRepoResult{}, err
		}
	default:
		return AddRepoResult{}, err
	}

	branch, err := currentBranch(r, dir)
	if err != nil {
		return AddRepoResult{}, err
	}

	g := guard.New(r, dir)
	g.AllowPrompt(opts.Interactive)
	g.SetURLPolicy(opts.URLPolicy)
	changed, needsCommit, err := g.WritePointer(format.Pointer{Format: 1, Loom: loomURL})
	if err != nil {
		return AddRepoResult{}, err
	}
	if changed || needsCommit {
		if err := g.CommitPointer(guard.SubjectAdd); err != nil {
			return AddRepoResult{}, err
		}
	}

	manifest.Repos = append(manifest.Repos, format.Repo{
		Name:      name,
		URL:       opts.URL,
		Branch:    branch,
		Knowledge: "main",
	})
	if err := manifest.ValidateWith(opts.URLPolicy); err != nil {
		return AddRepoResult{}, err
	}
	if err := store.WriteJSON(filepath.Join(loom, "loom.json"), manifest); err != nil {
		return AddRepoResult{}, err
	}

	result := AddRepoResult{Name: name, Path: dir, Branch: branch, Adopted: adopted}
	result.Warnings, err = appendPushWarning(result.Warnings, g)
	if err != nil {
		return result, err
	}

	if publicRepoPrivateLoom(r, root, opts.URL, loomURL) {
		result.Warnings = append(result.Warnings, Warning{Code: WarningPublicRepoPrivateLoom})
	}
	return result, nil
}

// ListRepos returns the manifest entries in order and whether each clone exists.
func ListRepos(opts RepoOptions) ([]RepoStatus, error) {
	root, err := absoluteRoot(opts.Root)
	if err != nil {
		return nil, err
	}
	manifest, _, err := loadManifest(root, opts.URLPolicy)
	if err != nil {
		return nil, err
	}

	repos := make([]RepoStatus, 0, len(manifest.Repos))
	for _, repo := range manifest.Repos {
		info, err := os.Stat(filepath.Join(root, "repos", repo.Name))
		repos = append(repos, RepoStatus{
			Name:   repo.Name,
			URL:    repo.URL,
			Branch: repo.Branch,
			Clone:  err == nil && info.IsDir(),
		})
	}
	return repos, nil
}

// RemoveRepo removes the pointer with a scoped commit and the manifest entry.
// It never deletes the clone; when the clone is missing it only edits the
// manifest.
func RemoveRepo(r gitx.Runner, opts RepoOptions) (RemoveRepoResult, error) {
	root, err := absoluteRoot(opts.Root)
	if err != nil {
		return RemoveRepoResult{}, err
	}
	manifest, loom, err := loadManifest(root, opts.URLPolicy)
	if err != nil {
		return RemoveRepoResult{}, err
	}

	index := -1
	for i := range manifest.Repos {
		if manifest.Repos[i].Name == opts.Name {
			index = i
			break
		}
	}
	if index < 0 {
		return RemoveRepoResult{}, repoNotFound(opts.Name)
	}

	dir := filepath.Join(root, "repos", opts.Name)
	result := RemoveRepoResult{Name: opts.Name, Path: dir}
	result.Warnings = append(result.Warnings, repoMCPWarnings(root, opts.Name)...)

	info, err := os.Stat(dir)
	switch {
	case err == nil && info.IsDir():
		loomURL, err := loomRemote(r, loom)
		if err != nil {
			return RemoveRepoResult{}, err
		}
		g := guard.New(r, dir)
		g.AllowPrompt(opts.Interactive)
		g.SetURLPolicy(opts.URLPolicy)
		changed, err := g.RemovePointer(loomURL)
		if err != nil {
			return RemoveRepoResult{}, err
		}
		result.PointerRemoved = changed
		result.CloneKept = true

		manifest.Repos = append(manifest.Repos[:index], manifest.Repos[index+1:]...)
		if err := manifest.ValidateWith(opts.URLPolicy); err != nil {
			return RemoveRepoResult{}, err
		}
		if err := store.WriteJSON(filepath.Join(loom, "loom.json"), manifest); err != nil {
			return RemoveRepoResult{}, err
		}

		result.Warnings, err = appendPushWarning(result.Warnings, g)
		if err != nil {
			return result, err
		}
		return result, nil
	case err == nil:
		return RemoveRepoResult{}, repoExists(opts.Name)
	case !os.IsNotExist(err):
		return RemoveRepoResult{}, err
	}

	manifest.Repos = append(manifest.Repos[:index], manifest.Repos[index+1:]...)
	if err := manifest.ValidateWith(opts.URLPolicy); err != nil {
		return RemoveRepoResult{}, err
	}
	if err := store.WriteJSON(filepath.Join(loom, "loom.json"), manifest); err != nil {
		return RemoveRepoResult{}, err
	}
	return result, nil
}

// FetchRepos clones every manifest repo whose folder is missing and reports
// each attempt. A failing clone does not stop the others.
func FetchRepos(r gitx.Runner, opts RepoOptions) ([]FetchResult, error) {
	root, err := absoluteRoot(opts.Root)
	if err != nil {
		return nil, err
	}
	manifest, _, err := loadManifest(root, opts.URLPolicy)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Join(root, "repos"), 0o755); err != nil {
		return nil, err
	}

	repos := manifest.Repos
	if len(opts.Only) > 0 {
		byName := make(map[string]format.Repo, len(manifest.Repos))
		for _, repo := range manifest.Repos {
			byName[repo.Name] = repo
		}
		selected := make([]format.Repo, 0, len(opts.Only))
		for _, name := range opts.Only {
			repo, ok := byName[name]
			if !ok {
				return nil, repoNotFound(name)
			}
			selected = append(selected, repo)
		}
		repos = selected
	}

	results := make([]FetchResult, 0, len(repos))
	for _, repo := range repos {
		dest := filepath.Join(root, "repos", repo.Name)
		info, err := os.Stat(dest)
		switch {
		case err == nil && info.IsDir():
			continue
		case err == nil:
			results = append(results, FetchResult{Name: repo.Name, Path: dest, Err: repoExists(repo.Name)})
			continue
		case !os.IsNotExist(err):
			results = append(results, FetchResult{Name: repo.Name, Path: dest, Err: err})
			continue
		}

		if err := cloneRepo(r, root, repo.URL, dest, opts.Interactive); err != nil {
			results = append(results, FetchResult{Name: repo.Name, Path: dest, Err: err})
			continue
		}
		results = append(results, FetchResult{Name: repo.Name, Path: dest, Cloned: true})
	}
	return results, nil
}

// appendPushWarning runs the push lock and records a skip as a warning.
func appendPushWarning(warnings []Warning, g *guard.Guard) ([]Warning, error) {
	pushed, reason, err := g.PushIfLocked()
	if err != nil {
		return warnings, err
	}
	if pushed || reason == "" {
		return warnings, nil
	}
	return append(warnings, Warning{Code: guard.WarningPushSkipped, Reason: reason}), nil
}

// absoluteRoot resolves the project root so every path and git call agrees.
func absoluteRoot(root string) (string, error) {
	if root == "" {
		root = "."
	}
	return filepath.Abs(root)
}

func loadManifest(root string, policy urlnorm.Policy) (format.Manifest, string, error) {
	loom := filepath.Join(root, "loom")
	manifest, err := readLoom(loom, policy)
	if err != nil {
		return format.Manifest{}, "", err
	}
	return manifest, loom, nil
}

// readLoom reads and validates the manifest of a loom checkout.
func readLoom(loom string, policy urlnorm.Policy) (format.Manifest, error) {
	var manifest format.Manifest
	if err := store.ReadFormatted(filepath.Join(loom, "loom.json"), format.SupportedManifestFormat, &manifest); err != nil {
		return format.Manifest{}, err
	}
	if err := manifest.ValidateWith(policy); err != nil {
		return format.Manifest{}, err
	}
	return manifest, nil
}

// cloneRepo runs git clone with the network limit and the terminal policy.
func cloneRepo(r gitx.Runner, workDir, rawURL, dest string, interactive bool) error {
	_, err := r.Run(context.Background(), workDir, gitx.Opts{Network: true, Interactive: interactive},
		"clone", "--", rawURL, dest)
	return err
}

func loomRemote(r gitx.Runner, loom string) (string, error) {
	res, err := r.Run(context.Background(), loom, gitx.Opts{}, "remote", "get-url", "origin")
	if err != nil {
		return "", loomNoRemoteError()
	}
	remote := strings.TrimSpace(res.Stdout)
	if remote == "" {
		return "", loomNoRemoteError()
	}
	return remote, nil
}

func checkDuplicates(manifest format.Manifest, name, normalized string, policy urlnorm.Policy) error {
	for _, repo := range manifest.Repos {
		if repo.Name == name {
			return repoExists(name)
		}
		other, err := urlnorm.NormalizeWith(repo.URL, policy)
		if err != nil {
			return err
		}
		if other == normalized {
			return repoExists(name)
		}
	}
	return nil
}

// checkExistingClone accepts an existing directory only when it is a git clone
// of the same normalized URL.
func checkExistingClone(r gitx.Runner, dir, name, normalized string, policy urlnorm.Policy) error {
	ctx := context.Background()
	if _, err := r.Run(ctx, dir, gitx.Opts{}, "rev-parse", "--git-dir"); err != nil {
		return repoExists(name)
	}
	res, err := r.Run(ctx, dir, gitx.Opts{}, "remote", "get-url", "origin")
	if err != nil {
		return repoExists(name)
	}
	existing, err := urlnorm.NormalizeWith(strings.TrimSpace(res.Stdout), policy)
	if err != nil || existing != normalized {
		return repoExists(name)
	}
	return nil
}

// ensureLoomIdentity fails before cloning when the effective git identity is
// missing, so a failed add leaves no clone behind.
func ensureLoomIdentity(r gitx.Runner, loom string) error {
	for _, key := range []string{"user.name", "user.email"} {
		res, err := r.Run(context.Background(), loom, gitx.Opts{}, "config", "--get", key)
		if err != nil || strings.TrimSpace(res.Stdout) == "" {
			return failure.New(failure.CodeGitIdentity, "error.git.identity", nil)
		}
	}
	return nil
}

func currentBranch(r gitx.Runner, dir string) (string, error) {
	res, err := r.Run(context.Background(), dir, gitx.Opts{}, "symbolic-ref", "--short", "HEAD")
	if err != nil {
		return "", err
	}
	branch := strings.TrimSpace(res.Stdout)
	if branch == "" {
		return "", failure.New(failure.CodeGitFailed, "error.git.failed", map[string]string{
			"stderr": "cannot determine the default branch",
		})
	}
	return branch, nil
}

// publicRepoPrivateLoom is the G-7 heuristic: it only probes https URLs, and
// only warns when both answers are known.
func publicRepoPrivateLoom(r gitx.Runner, dir, repoURL, loomURL string) bool {
	if !isHTTPS(repoURL) || !isHTTPS(loomURL) {
		return false
	}
	if !remoteIsPublic(r, dir, repoURL) {
		return false
	}
	return !remoteIsPublic(r, dir, loomURL)
}

func isHTTPS(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && strings.EqualFold(u.Scheme, "https") && u.Host != ""
}

// remoteIsPublic asks git for the remote refs with no credential helper and no
// terminal prompt. Any failure means "cannot determine".
func remoteIsPublic(r gitx.Runner, dir, raw string) bool {
	_, err := r.Run(context.Background(), dir, gitx.Opts{Network: true},
		"-c", "credential.helper=", "ls-remote", "--", raw)
	return err == nil
}

func repoExists(name string) *failure.Error {
	return failure.New(failure.CodeRepoExists, "error.repo.exists", map[string]string{"name": name})
}

func repoNotFound(name string) *failure.Error {
	return failure.New(failure.CodeRepoNotFound, "error.repo.not_found", map[string]string{"name": name})
}

func invalidRepoName(name string) *failure.Error {
	return failure.New(failure.CodeRepoInvalidName, "error.repo.invalid_name", map[string]string{"name": name})
}

func loomNoRemoteError() *failure.Error {
	return failure.New(failure.CodeLoomNoRemote, "error.loom.no_remote", nil)
}
