// Package guard is the only package that writes inside a code repository.
// In M1-B the allow-list is just .trama-loomref.json.
package guard

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/failure"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/format"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/gitx"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/linkfs"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/store"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/urlnorm"
)

const (
	pointerFile = ".trama-loomref.json"

	SubjectAdd      = "chore(trama): add loom pointer"
	SubjectRemove   = "chore(trama): remove loom pointer"
	SubjectMigrate  = "chore(trama): migrate loom pointer"
	SubjectRelocate = "chore(trama): relocate loom pointer"
	SubjectImport   = "chore(trama): remove agent files imported into the loom"

	ReasonNoUpstream     = "no-upstream"
	ReasonForeignCommits = "foreign-commits"

	WarningPushSkipped = "W_PUSH_SKIPPED"
)

// Guard writes the pointer inside one repository.
type Guard struct {
	runner      gitx.Runner
	dir         string
	interactive bool
	policy      urlnorm.Policy
	allowed     map[string]bool
}

// New returns a guard for the repository at dir.
func New(r gitx.Runner, dir string) *Guard {
	return &Guard{runner: r, dir: dir, allowed: map[string]bool{pointerFile: true}}
}

// SetURLPolicy changes the URL policy of pointer validation. Tests use it to
// allow local file:// loom URLs; production never calls it.
func (g *Guard) SetURLPolicy(policy urlnorm.Policy) {
	g.policy = policy
}

// AllowPrompt makes network commands inherit the terminal so git's credential
// helper can ask. It never affects writes.
func (g *Guard) AllowPrompt(interactive bool) {
	g.interactive = interactive
}

// WritePointer validates and writes the pointer atomically. It reports
// whether the pointer was written and whether a commit is still needed (for
// example, when a previous commit failed and left it uncommitted).
func (g *Guard) WritePointer(p format.Pointer) (bool, bool, error) {
	if err := p.ValidateWith(g.policy); err != nil {
		return false, false, err
	}
	if err := g.ensureNoReparse(); err != nil {
		return false, false, err
	}
	if err := g.ensureClean(); err != nil {
		return false, false, err
	}
	if err := g.ensureIdentity(); err != nil {
		return false, false, err
	}

	existing, ok, err := g.readPointer()
	if err != nil {
		return false, false, err
	}
	if ok {
		if !sameLoom(existing.Loom, p.Loom, g.policy) {
			return false, false, pointerForeignError(existing.Loom)
		}
		dirty, err := g.pointerDirty()
		if err != nil {
			return false, false, err
		}
		return false, dirty, nil
	}

	if err := store.WriteJSON(g.pointerPath(), p); err != nil {
		return false, false, err
	}
	return true, true, nil
}

// CommitPointer stages and commits only the pointer.
func (g *Guard) CommitPointer(subject string) error {
	if err := g.ensureClean(); err != nil {
		return err
	}
	if err := g.ensureIdentity(); err != nil {
		return err
	}
	return g.commit(subject)
}

// RemovePointer deletes the pointer only if it points to loom, and commits the
// removal when the pointer is already in HEAD. An uncommitted pointer is
// unstaged and deleted without a commit.
func (g *Guard) RemovePointer(loom string) (bool, error) {
	if err := g.ensureNoReparse(); err != nil {
		return false, err
	}
	if err := g.ensureClean(); err != nil {
		return false, err
	}

	existing, ok, err := g.readPointer()
	if err != nil {
		return false, err
	}
	if !ok {
		return false, nil
	}
	if !sameLoom(existing.Loom, loom, g.policy) {
		return false, pointerForeignError(existing.Loom)
	}

	inHead, err := g.pointerInHead()
	if err != nil {
		return false, err
	}
	if !inHead {
		inIndex, err := g.pointerInIndex()
		if err != nil {
			return false, err
		}
		if inIndex {
			if _, err := g.runner.Run(context.Background(), g.dir, gitx.Opts{}, "rm", "--cached", "--quiet", "--", pointerFile); err != nil {
				return false, err
			}
		}
		if err := os.Remove(g.pointerPath()); err != nil && !os.IsNotExist(err) {
			return false, err
		}
		return true, nil
	}

	if err := g.ensureIdentity(); err != nil {
		return false, err
	}
	if err := os.Remove(g.pointerPath()); err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, err
	}
	if err := g.commit(SubjectRemove); err != nil {
		return true, err
	}
	return true, nil
}

// PushIfLocked pushes only when the branch has an upstream and every unpushed
// commit carries Trama-Generated: true. It never forces.
func (g *Guard) PushIfLocked() (bool, string, error) {
	ctx := context.Background()

	branchRes, err := g.runner.Run(ctx, g.dir, gitx.Opts{}, "symbolic-ref", "--short", "HEAD")
	if err != nil || strings.TrimSpace(branchRes.Stdout) == "" {
		return false, ReasonNoUpstream, nil
	}
	branch := strings.TrimSpace(branchRes.Stdout)

	remoteRes, err := g.runner.Run(ctx, g.dir, gitx.Opts{}, "config", "branch."+branch+".remote")
	if err != nil || strings.TrimSpace(remoteRes.Stdout) == "" {
		return false, ReasonNoUpstream, nil
	}
	remote := strings.TrimSpace(remoteRes.Stdout)

	mergeRes, err := g.runner.Run(ctx, g.dir, gitx.Opts{}, "config", "branch."+branch+".merge")
	if err != nil || strings.TrimSpace(mergeRes.Stdout) == "" {
		return false, ReasonNoUpstream, nil
	}
	merge := strings.TrimSpace(mergeRes.Stdout)

	if _, err := g.runner.Run(ctx, g.dir, gitx.Opts{}, "rev-parse", "--abbrev-ref", "--symbolic-full-name", "@{u}"); err != nil {
		return false, ReasonNoUpstream, nil
	}

	countRes, err := g.runner.Run(ctx, g.dir, gitx.Opts{}, "rev-list", "--count", "@{u}..HEAD")
	if err != nil {
		return false, "", err
	}
	count, err := strconv.Atoi(strings.TrimSpace(countRes.Stdout))
	if err != nil {
		return false, "", err
	}
	if count == 0 {
		return false, "", nil
	}

	trailerRes, err := g.runner.Run(ctx, g.dir, gitx.Opts{}, "log",
		"--format=%(trailers:key=Trama-Generated,valueonly)", "@{u}..HEAD")
	if err != nil {
		return false, "", err
	}
	values := strings.Fields(trailerRes.Stdout)
	if len(values) != count {
		return false, ReasonForeignCommits, nil
	}
	for _, value := range values {
		if value != "true" {
			return false, ReasonForeignCommits, nil
		}
	}

	// Push only the current branch to its configured upstream. Never --force.
	if _, err := g.runner.Run(ctx, g.dir, gitx.Opts{Network: true, Interactive: g.interactive},
		"push", "--", remote, "HEAD:"+merge); err != nil {
		return false, "", err
	}
	return true, "", nil
}

// RestorePointer writes pointer bytes copied from a Trama backup, without
// committing. It is the recovery path of project :migrate.
func (g *Guard) RestorePointer(data []byte) error {
	var pointer struct {
		Format int    `json:"format"`
		Loom   string `json:"loom"`
	}
	if err := json.Unmarshal(data, &pointer); err != nil || pointer.Format <= 0 || pointer.Loom == "" {
		return pointerNotOursError()
	}
	if err := g.ensureNoReparse(); err != nil {
		return err
	}
	if err := store.WriteRaw(g.pointerPath(), data); err != nil {
		return err
	}
	// Keep the index in step when the restore happens inside a real repo. The
	// add is scoped to the pointer and best effort: a fixture may not be git.
	ctx := context.Background()
	if _, err := g.runner.Run(ctx, g.dir, gitx.Opts{}, "rev-parse", "--git-dir"); err == nil {
		_, _ = g.runner.Run(ctx, g.dir, gitx.Opts{}, "add", "--", pointerFile)
	}
	return nil
}

// WriteMigratedPointer writes pointer bytes produced by a migration, after
// checking that both the old and the new document belong to loom. It does not
// commit; the caller decides when to run the scoped commit.
func (g *Guard) WriteMigratedPointer(data []byte, loom string) (bool, error) {
	var next pointerHeader
	if err := json.Unmarshal(data, &next); err != nil || next.Format <= 0 || next.Loom == "" {
		return false, pointerNotOursError()
	}
	if !sameLoom(next.Loom, loom, g.policy) {
		return false, pointerForeignError(next.Loom)
	}
	if err := g.ensureNoReparse(); err != nil {
		return false, err
	}
	if err := g.ensureClean(); err != nil {
		return false, err
	}

	existingData, err := os.ReadFile(g.pointerPath())
	if err != nil {
		if os.IsNotExist(err) {
			return false, pointerNotOursError()
		}
		return false, err
	}
	var existing pointerHeader
	if err := json.Unmarshal(existingData, &existing); err != nil ||
		existing.Format <= 0 || existing.Loom == "" {
		return false, pointerNotOursError()
	}
	if !sameLoom(existing.Loom, loom, g.policy) {
		return false, pointerForeignError(existing.Loom)
	}
	if bytes.Equal(existingData, data) {
		return false, nil
	}
	if err := store.WriteRaw(g.pointerPath(), data); err != nil {
		return false, err
	}
	return true, nil
}

// pointerHeader is the minimal shape needed to check ownership while formats
// may be between migration steps.
type pointerHeader struct {
	Format int    `json:"format"`
	Loom   string `json:"loom"`
}

// RelocatePointer rewrites a pointer that points to oldLoom so it points to
// newLoom. A missing pointer is created, like repo :add. It is idempotent and
// does not commit; the caller runs the scoped commit. A pointer that belongs to
// any other loom is E_POINTER_FOREIGN.
func (g *Guard) RelocatePointer(oldLoom, newLoom string) (bool, error) {
	if err := g.ensureNoReparse(); err != nil {
		return false, err
	}
	if err := g.ensureClean(); err != nil {
		return false, err
	}
	existing, ok, err := g.readPointer()
	if err != nil {
		return false, err
	}
	if ok {
		if sameLoom(existing.Loom, newLoom, g.policy) {
			return false, nil
		}
		if !sameLoom(existing.Loom, oldLoom, g.policy) {
			return false, pointerForeignError(existing.Loom)
		}
	}
	if err := g.ensureIdentity(); err != nil {
		return false, err
	}
	next := existing
	next.Format = format.SupportedPointerFormat
	next.Loom = newLoom
	if err := store.WriteJSON(g.pointerPath(), next); err != nil {
		return false, err
	}
	return true, nil
}

// RemoveImported deletes exactly the confirmed, tracked paths with one scoped
// commit and pushes under the lock. Any other path is rejected.
func (g *Guard) RemoveImported(paths []string) (removed, pushed bool, reason string, err error) {
	if len(paths) == 0 {
		return false, false, "", nil
	}
	for _, p := range paths {
		if !safeRepoRel(p) {
			return false, false, "", failure.New(failure.CodeGuardPath, "error.guard.path",
				map[string]string{"path": p})
		}
	}
	if err := g.ensureNoReparse(); err != nil {
		return false, false, "", err
	}
	if err := g.ensureClean(); err != nil {
		return false, false, "", err
	}
	if err := g.ensureIdentity(); err != nil {
		return false, false, "", err
	}

	args := append([]string{"--literal-pathspecs", "rm", "--quiet", "--"}, paths...)
	if _, err := g.runner.Run(context.Background(), g.dir, gitx.Opts{}, args...); err != nil {
		return false, false, "", err
	}
	commitArgs := append([]string{"--literal-pathspecs", "commit", "--only", "-m", SubjectImport, "-m", "Trama-Generated: true", "--"}, paths...)
	if _, err := g.runner.Run(context.Background(), g.dir, gitx.Opts{}, commitArgs...); err != nil {
		summary := failureStderr(err)
		if restoreErr := g.restoreImported(paths); restoreErr != nil {
			command := "git --literal-pathspecs restore --source=HEAD --staged --worktree -- " + strings.Join(paths, " ")
			return false, false, "", failure.New(failure.CodeGitFailed, "error.git.restore_failed",
				map[string]string{"paths": strings.Join(paths, ", "), "command": command})
		}
		if g.hasCommitHook() {
			return false, false, "", hookError(summary)
		}
		return false, false, "", err
	}
	pushed, reason, err = g.PushIfLocked()
	if err != nil {
		return true, false, "", err
	}
	return true, pushed, reason, nil
}

// restoreImported reverts the deletions of a failed cleanup commit.
func (g *Guard) restoreImported(paths []string) error {
	args := append([]string{"--literal-pathspecs", "restore", "--source=HEAD", "--staged", "--worktree", "--"}, paths...)
	_, err := g.runner.Run(context.Background(), g.dir, gitx.Opts{}, args...)
	return err
}

func safeRepoRel(p string) bool {
	if p == "" || strings.HasPrefix(p, "/") || strings.HasPrefix(p, "\\") || strings.Contains(p, ":") {
		return false
	}
	clean := strings.ReplaceAll(p, "\\", "/")
	if clean == pointerFile || strings.HasPrefix(clean, ".git/") || clean == ".git" {
		return false
	}
	for _, segment := range strings.Split(clean, "/") {
		if segment == "" || segment == "." || segment == ".." {
			return false
		}
	}
	return true
}

func (g *Guard) pointerPath() string {
	return filepath.Join(g.dir, pointerFile)
}

func (g *Guard) commit(subject string) error {
	ctx := context.Background()

	if _, err := g.runner.Run(ctx, g.dir, gitx.Opts{}, "add", "--", pointerFile); err != nil {
		return err
	}
	_, err := g.runner.Run(ctx, g.dir, gitx.Opts{}, "commit", "--only",
		"-m", subject, "-m", "Trama-Generated: true", "--", pointerFile)
	if err != nil {
		summary := failureStderr(err)
		if g.hasCommitHook() {
			return hookError(summary)
		}
		return err
	}
	return nil
}

// hasCommitHook reports whether the effective hooks directory has an
// executable pre-commit or commit-msg hook. It respects core.hooksPath.
func (g *Guard) hasCommitHook() bool {
	res, err := g.runner.Run(context.Background(), g.dir, gitx.Opts{}, "rev-parse", "--git-path", "hooks")
	if err != nil {
		return false
	}
	dir := strings.TrimSpace(res.Stdout)
	if dir == "" {
		return false
	}
	if !filepath.IsAbs(dir) {
		dir = filepath.Join(g.dir, dir)
	}
	for _, name := range []string{"pre-commit", "commit-msg"} {
		info, err := os.Stat(filepath.Join(dir, name))
		if err == nil && isExecutable(info) {
			return true
		}
	}
	return false
}

func (g *Guard) pointerDirty() (bool, error) {
	res, err := g.runner.Run(context.Background(), g.dir, gitx.Opts{}, "status", "--porcelain", "--", pointerFile)
	if err != nil {
		return false, err
	}
	return strings.TrimSpace(res.Stdout) != "", nil
}

func (g *Guard) pointerInHead() (bool, error) {
	_, err := g.runner.Run(context.Background(), g.dir, gitx.Opts{}, "cat-file", "-e", "HEAD:"+pointerFile)
	return err == nil, nil
}

func (g *Guard) pointerInIndex() (bool, error) {
	_, err := g.runner.Run(context.Background(), g.dir, gitx.Opts{}, "ls-files", "--error-unmatch", "--", pointerFile)
	return err == nil, nil
}

func failureStderr(err error) string {
	var ferr *failure.Error
	if errors.As(err, &ferr) {
		return ferr.Params["stderr"]
	}
	return ""
}

func (g *Guard) ensureClean() error {
	state, err := gitx.State(g.runner, g.dir)
	if err != nil {
		return err
	}
	if state != gitx.Clean {
		return busyError(string(state))
	}
	return nil
}

func (g *Guard) ensureIdentity() error {
	ctx := context.Background()
	for _, key := range []string{"user.name", "user.email"} {
		res, err := g.runner.Run(ctx, g.dir, gitx.Opts{}, "config", "--get", key)
		if err != nil || strings.TrimSpace(res.Stdout) == "" {
			return identityError()
		}
	}
	return nil
}

func (g *Guard) ensureNoReparse() error {
	for _, path := range []string{g.dir, g.pointerPath()} {
		info, err := os.Lstat(path)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return err
		}
		if isReparse(info) {
			return guardPathError(path)
		}
	}
	return nil
}

func (g *Guard) readPointer() (format.Pointer, bool, error) {
	var p format.Pointer
	err := store.ReadFormatted(g.pointerPath(), format.SupportedPointerFormat, &p)
	if err != nil {
		if failure.Is(err, failure.CodeStoreNotFound) {
			return format.Pointer{}, false, nil
		}
		if failure.Is(err, failure.CodeFormatNewer) {
			return format.Pointer{}, false, err
		}
		return format.Pointer{}, false, pointerNotOursError()
	}
	if err := p.ValidateWith(g.policy); err != nil {
		if failure.Is(err, failure.CodeFormatNewer) {
			return format.Pointer{}, false, err
		}
		return format.Pointer{}, false, pointerNotOursError()
	}
	return p, true, nil
}

func sameLoom(a, b string, policy urlnorm.Policy) bool {
	na, err := urlnorm.NormalizeWith(a, policy)
	if err != nil {
		return false
	}
	nb, err := urlnorm.NormalizeWith(b, policy)
	if err != nil {
		return false
	}
	return na == nb
}

// TreeHash hashes the working tree (not .git and not the pointer). Tests use it
// to prove that user changes are untouched.
func TreeHash(dir string) (string, error) {
	type entry struct {
		name    string
		mode    string
		content string
	}

	var entries []entry
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		if rel == ".git" {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if rel == pointerFile {
			return nil
		}
		if d.IsDir() {
			return nil
		}

		info, err := os.Lstat(path)
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 || isReparse(info) {
			target, err := linkfs.LinkTarget(path)
			if err != nil {
				return err
			}
			entries = append(entries, entry{rel, info.Mode().String(), target})
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		entries = append(entries, entry{rel, info.Mode().String(), string(data)})
		return nil
	})
	if err != nil {
		return "", err
	}

	sort.Slice(entries, func(i, j int) bool { return entries[i].name < entries[j].name })

	h := sha256.New()
	for _, e := range entries {
		fmt.Fprintf(h, "%s\x00%s\x00%s\x00", e.name, e.mode, e.content)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func guardPathError(path string) *failure.Error {
	return failure.New(failure.CodeGuardPath, "error.guard.path", map[string]string{"path": path})
}

func busyError(state string) *failure.Error {
	return failure.New(failure.CodeRepoBusy, "error.repo.busy", map[string]string{"state": state})
}

func identityError() *failure.Error {
	return failure.New(failure.CodeGitIdentity, "error.git.identity", nil)
}

func hookError(stderr string) *failure.Error {
	return failure.New(failure.CodeGitHookFailed, "error.git.hook_failed", map[string]string{"stderr": stderr})
}

func pointerForeignError(loom string) *failure.Error {
	return failure.New(failure.CodePointerForeign, "error.pointer.foreign", map[string]string{"loom": loom})
}

func pointerNotOursError() *failure.Error {
	return failure.New(failure.CodePointerNotOurs, "error.pointer.not_ours", nil)
}

func pointerMissingError() *failure.Error {
	return failure.New(failure.CodePointerMissing, "error.pointer.missing", nil)
}
